package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	keeperCheck  = 30 * time.Second
	busyAgain    = 10 * time.Second
	busyGiveUp   = time.Hour      // before a backup gives up on an instance that is always busy
	backupLimit  = 24 * time.Hour // for one instance
	engineWait   = 2 * time.Minute
	failuresKept = 30 * day
	safetyKept   = 7 * day
	updateKept   = 30 * day // it may take time to see what an update broke
)

var errCancelled = errors.New("cancelled")

// keeper makes the backups one at a time, and deletes the old ones. The state is its
// queue: a restart of the server changes nothing.
type keeper struct {
	service *Service
	log     *slog.Logger
	work    chan struct{} // for the backups
	tidy    chan struct{} // for the rest

	// schedules is held while the schedules change, or begin their backups.
	schedules sync.Mutex

	mu        sync.Mutex
	current   string // the backup being made
	read      int64
	stop      context.CancelCauseFunc
	cancelled map[string]bool
	tried     map[string]time.Time // since when a busy instance is waited for, by backup
	failures  map[string]string    // why a schedule cannot run, by ID
	verifying map[string]bool
	verifies  chan string
}

func newKeeper(s *Service, log *slog.Logger) *keeper {
	return &keeper{
		service: s, log: log, work: make(chan struct{}, 1), tidy: make(chan struct{}, 1), cancelled: map[string]bool{},
		tried: map[string]time.Time{}, failures: map[string]string{}, verifying: map[string]bool{}, verifies: make(chan string, 100),
	}
}

func (k *keeper) wake() {
	signal(k.work)
	signal(k.tidy)
}

func (k *keeper) progress(id string) int64 {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.current != id {
		return 0
	}
	return k.read
}

func (k *keeper) failure(schedule string) string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.failures[schedule]
}

func (k *keeper) run(ctx context.Context) {
	if err := k.recoverRows(ctx); err != nil && ctx.Err() == nil {
		k.log.Error("cannot read the backups that were under way", "error", err)
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	wg.Go(func() { k.verifyAll(ctx) })
	wg.Go(func() {
		for {
			for _, step := range []func(context.Context) error{k.runSchedules, k.settleSafeties, k.retire, k.retireSnapshots} {
				if err := step(ctx); err != nil && ctx.Err() == nil {
					k.log.Error("cannot look after the backups", "error", err)
				}
			}
			waitFor(ctx, k.tidy, keeperCheck)
			if ctx.Err() != nil {
				return
			}
		}
	})
	for ctx.Err() == nil {
		more, err := k.next(ctx)
		if err != nil && ctx.Err() == nil {
			k.log.Error("cannot make a backup for now", "error", err)
		}
		if !more || err != nil {
			waitFor(ctx, k.work, busyAgain)
		}
	}
}

func waitFor(ctx context.Context, wake <-chan struct{}, limit time.Duration) {
	select {
	case <-ctx.Done():
	case <-wake:
	case <-time.After(limit):
	}
}

// recoverRows ends the operations whose backup had ended just before the server
// stopped.
func (k *keeper) recoverRows(ctx context.Context) error {
	open, err := k.service.store.Open(ctx)
	if err != nil {
		return err
	}
	list, err := k.service.store.Backups(ctx)
	if err != nil {
		return err
	}
	for _, op := range open {
		if op.Action != instance.Backup {
			continue
		}
		i := slices.IndexFunc(list, func(b store.Backup) bool { return b.OperationID == op.ID })
		if i >= 0 && !list[i].Done() {
			continue // it goes on
		}
		failure := "the server stopped"
		if i >= 0 {
			failure = list[i].Error
		}
		if err := k.finish(ctx, op, failure); err != nil {
			return err
		}
	}
	return nil
}

func (k *keeper) finish(ctx context.Context, op store.Operation, failure string) error {
	ctx = context.WithoutCancel(ctx)
	if err := k.service.store.Finish(ctx, op.ID, failure, false); err != nil {
		return err
	}
	if final, err := k.service.store.Operation(ctx, op.ID); err == nil {
		k.service.recorded(final)
	}
	return nil
}

// next makes the backup whose turn has come, if any. An instance that is busy lets
// the others go first.
func (k *keeper) next(ctx context.Context) (more bool, err error) {
	list, err := k.service.store.Backups(ctx)
	if err != nil {
		return false, err
	}
	list = slices.DeleteFunc(list, func(b store.Backup) bool { return b.Done() || b.Reason == store.SafetyBackup })
	slices.SortStableFunc(list, func(a, b store.Backup) int { // interrupted, then oldest
		if a.Status != b.Status {
			if a.Status == store.BackupRunning {
				return -1
			}
			return 1
		}
		return a.CreatedAt.Compare(b.CreatedAt)
	})
	k.mu.Lock()
	for id := range k.tried {
		if !slices.ContainsFunc(list, func(b store.Backup) bool { return b.ID == id }) {
			delete(k.tried, id)
		}
	}
	k.mu.Unlock()
	for _, b := range list {
		if done, err := k.carryOut(ctx, b); done || err != nil {
			return true, err
		}
	}
	return false, nil
}

// carryOut makes one backup. It returns false when its instance is busy.
func (k *keeper) carryOut(ctx context.Context, b store.Backup) (bool, error) {
	s := k.service
	k.mu.Lock()
	if k.cancelled[b.ID] { // just before its turn
		k.mu.Unlock()
		return false, nil
	}
	attempt, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	k.current, k.read, k.stop = b.ID, 0, cancel
	k.mu.Unlock()
	defer func() {
		k.mu.Lock()
		k.current, k.stop = "", nil
		delete(k.cancelled, b.ID)
		k.mu.Unlock()
	}()

	again := b.Status == store.BackupRunning
	var op *store.Operation
	var target store.Instance
	if b.InstanceID != backup.StateOwner {
		var err error
		target, err = s.store.InstanceByID(ctx, b.InstanceID)
		if errors.Is(err, store.ErrNotFound) {
			return true, k.record(ctx, b, nil, backup.Manifest{}, errors.New("this instance was deleted before its turn"))
		}
		if err != nil {
			return false, err
		}
		b.Instance, b.Group = target.Name, target.Group
		if op, err = k.begin(ctx, b, target); err != nil {
			if instance.CodeOf(err) != instance.CodeBusy {
				return false, err
			}
			return k.patient(ctx, b, err)
		}
		b.OperationID = op.ID
	}
	b.Status = store.BackupRunning
	if err := s.store.UpdateBackup(ctx, b); err != nil {
		if errors.Is(err, store.ErrNotFound) && op != nil { // cancelled meanwhile
			return true, k.finish(ctx, *op, errCancelled.Error())
		}
		return false, err
	}
	s.publishBackup(b)
	if op != nil {
		if err := s.store.SetRunning(ctx, op.ID); err != nil {
			return false, err
		}
		op.Status = store.Running
		s.notifier().OperationChanged(*op)
	}

	m, err := k.save(attempt, b, target, again)
	if ctx.Err() != nil {
		return false, ctx.Err() // it goes on at the next start
	}
	if err != nil && errors.Is(context.Cause(attempt), errCancelled) {
		err = errCancelled
	}
	return true, k.record(ctx, b, op, m, err)
}

// patient waits for an instance that is busy, up to a point.
func (k *keeper) patient(ctx context.Context, b store.Backup, busy error) (bool, error) {
	k.mu.Lock()
	since, known := k.tried[b.ID]
	if !known {
		since = time.Now()
		k.tried[b.ID] = since
	}
	k.mu.Unlock()
	if time.Since(since) < busyGiveUp {
		return false, nil
	}
	return true, k.record(ctx, b, nil, backup.Manifest{}, busy)
}

// begin locks an instance for the time of its backup.
func (k *keeper) begin(ctx context.Context, b store.Backup, i store.Instance) (*store.Operation, error) {
	s := k.service
	if b.OperationID != "" {
		if op, err := s.store.Operation(ctx, b.OperationID); err == nil && !op.Done() {
			return &op, nil
		}
	}
	if err := s.checkNotCopied(ctx, i.ID, i.Name); err != nil {
		return nil, err
	}
	op := newOperation(ctx, i, instance.Backup, store.Params{}, time.Now().UTC().Truncate(time.Millisecond))
	if err := s.store.Begin(ctx, op, ""); errors.Is(err, store.ErrBusy) {
		return nil, busy(err, i.Name)
	} else if err != nil {
		return nil, err
	}
	return &op, nil
}

func (k *keeper) save(ctx context.Context, b store.Backup, i store.Instance, again bool) (backup.Manifest, error) {
	s := k.service
	from, err := s.archive(ctx, b)
	if err != nil {
		return backup.Manifest{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, backupLimit)
	defer cancel()
	if b.InstanceID == backup.StateOwner {
		return s.agent.StoreState(ctx, from.Vault, backup.Manifest{
			ID: b.ID, CreatedAt: b.CreatedAt, Version: s.version, InstanceID: b.InstanceID, Name: b.Instance, Consistency: backup.Clean,
		}, func(to io.Writer) error { return s.WriteState(ctx, to) })
	}
	target, err := s.store.Managed(ctx, i.ID)
	if err != nil {
		return backup.Manifest{}, err
	}
	order := agent.BackupOrder{
		ID: b.ID, Vault: from.Vault, Target: target, Group: i.Group, Spec: i.Spec, Mode: b.Mode, Again: again, Running: i.Wanted == instance.Running,
		StopTimeout: driver.DefaultStopTimeout, Drain: driver.DefaultDrainTimeout, Version: s.version, CreatedAt: time.Now().UTC().Truncate(time.Millisecond),
	}
	if i.Spec.StopTimeout > 0 {
		order.StopTimeout = time.Duration(i.Spec.StopTimeout) * time.Second
	}
	for end := time.Now().Add(engineWait); ; { // after a reboot, the engines may come later
		m, err := s.agent.Backup(ctx, order, func(read int64) {
			k.mu.Lock()
			k.read = read
			k.mu.Unlock()
		})
		if instance.CodeOf(err) != instance.CodeUnavailable || time.Now().After(end) {
			return m, err
		}
		waitFor(ctx, nil, time.Second)
	}
}

// record keeps the outcome of a backup. One that was cancelled leaves nothing.
func (k *keeper) record(ctx context.Context, b store.Backup, op *store.Operation, m backup.Manifest, failure error) error {
	s := k.service
	ctx = context.WithoutCancel(ctx)
	now := time.Now().UTC().Truncate(time.Millisecond)
	text := ""
	var err error
	switch {
	case failure == nil:
		b.CreatedAt, b.FinishedAt = m.CreatedAt, now
		b = completed(b, m)
		err = s.store.UpdateBackup(ctx, b)
	case errors.Is(failure, errCancelled):
		text = errCancelled.Error()
		err = s.store.DeleteBackup(ctx, b.ID)
	default:
		text = describe(failure)
		b.Status, b.Error, b.FinishedAt = store.BackupFailed, text, now
		k.log.Warn("backup failed", "backup", b.ID, "instance", b.Instance, "error", failure)
		err = s.store.UpdateBackup(ctx, b)
	}
	if errors.Is(err, store.ErrNotFound) {
		err = nil
	}
	if op != nil {
		err = errors.Join(err, k.finish(ctx, *op, text))
	}
	s.publishBackup(b)
	if err == nil && b.Done() {
		s.routines.happened(ctx, ofBackup(b))
	}
	s.monitor.wake()
	signal(k.tidy)
	return err
}

// cancel ends a backup, or takes it out of the queue.
func (k *keeper) cancel(ctx context.Context, id string) error {
	k.mu.Lock()
	if k.current == id {
		if k.stop != nil {
			k.stop(errCancelled)
		}
		k.mu.Unlock()
		return nil
	}
	k.cancelled[id] = true
	k.mu.Unlock()
	defer func() {
		k.mu.Lock()
		delete(k.cancelled, id)
		k.mu.Unlock()
	}()
	err := k.service.store.DeleteBackup(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	k.service.changedBackups("cancelled")
	return err
}

// runSchedules begins the backups whose time has come, even if the server was off
// then. While a destination does not answer, it tries again.
func (k *keeper) runSchedules(ctx context.Context) error {
	k.schedules.Lock()
	defer k.schedules.Unlock()
	list, err := k.service.store.Schedules(ctx)
	if err != nil {
		return err
	}
	now := time.Now()
	failures := map[string]string{}
	for _, schedule := range list {
		due := lastRun(schedule.Config, now)
		if schedule.Config.Paused || due.IsZero() || !due.After(schedule.LastRunAt) || !due.After(schedule.Config.Since) {
			continue
		}
		if _, err := k.enqueue(ctx, schedule, now.UTC()); err != nil {
			failures[schedule.ID] = err.Error()
		}
	}
	k.mu.Lock()
	changed := len(k.failures) != len(failures)
	k.failures = failures
	k.mu.Unlock()
	if changed {
		k.service.monitor.wake()
	}
	return nil
}

// enqueue records the backups of a schedule. at is zero when someone asked for them.
func (k *keeper) enqueue(ctx context.Context, schedule store.Schedule, at time.Time) (int, error) {
	s := k.service
	from, err := s.archive(ctx, store.Backup{DestinationID: schedule.DestinationID})
	if err != nil {
		return 0, err
	}
	if _, err := s.agent.VaultRoom(ctx, from.Vault); err != nil {
		return 0, err
	}
	instances, err := s.store.Instances(ctx)
	if err != nil {
		return 0, err
	}
	known, err := s.store.Backups(ctx)
	if err != nil {
		return 0, err
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	var list []store.Backup
	add := func(b store.Backup) {
		if slices.ContainsFunc(known, func(o store.Backup) bool { return o.ScheduleID == schedule.ID && o.Series == b.Series && !o.Done() }) {
			return // the one before is not over
		}
		b.ScheduleID, b.Reason = schedule.ID, store.ScheduledBackup
		list = append(list, b)
	}
	c := schedule.Config
	if c.State {
		add(stateBackup(schedule.DestinationID, now))
	}
	for _, i := range instances {
		wanted := c.All && !slices.Contains(c.Except, i.ID) || slices.Contains(c.Groups, i.Group) || slices.Contains(c.Instances, i.ID)
		if wanted && i.ParentID == "" && i.OriginID == "" {
			add(newBackup(i, schedule.DestinationID, c.Mode, now))
		}
	}
	if err := s.store.RunSchedule(ctx, schedule.ID, at, list...); err != nil {
		return 0, err
	}
	if len(list) > 0 {
		signal(k.work)
		s.changedBackups("waiting")
	}
	return len(list), nil
}

// settleSafeties records how the backups that come before a restore ended.
func (k *keeper) settleSafeties(ctx context.Context) error {
	s := k.service
	list, err := s.store.Backups(ctx)
	if err != nil {
		return err
	}
	for _, b := range list {
		if b.Reason != store.SafetyBackup || b.Done() {
			continue
		}
		op, err := s.store.Operation(ctx, b.OperationID)
		if err == nil && !op.Done() {
			continue
		}
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		from, err := s.archive(ctx, b)
		if err != nil {
			return err
		}
		m, err := s.agent.ReadArchive(ctx, from)
		switch {
		case err == nil:
			b.CreatedAt, b.ExpiresAt = m.CreatedAt, time.Now().UTC().Truncate(time.Millisecond).Add(safetyKept)
			err = s.store.UpdateBackup(ctx, completed(b, m))
		case instance.CodeOf(err) == instance.CodeNotFound: // it stopped before
			err = s.store.DeleteBackup(ctx, b.ID)
		}
		if err != nil {
			return err
		}
		s.publishBackup(b)
	}
	return nil
}

// retire deletes the backups that nothing keeps any more.
func (k *keeper) retire(ctx context.Context) error {
	s := k.service
	k.schedules.Lock() // a schedule may be about to keep more
	defer k.schedules.Unlock()
	list, err := s.store.Backups(ctx)
	if err != nil {
		return err
	}
	schedules, err := s.store.Schedules(ctx)
	if err != nil {
		return err
	}
	for _, b := range outdated(list, schedules, time.Now()) {
		if s.notRestoring(ctx, func(o store.Backup) bool { return o.ID == b.ID }) != nil || k.isVerifying(b.ID) {
			continue
		}
		if err := s.dropBackup(ctx, b); err != nil {
			k.log.Warn("cannot delete an old backup for now", "backup", b.ID, "instance", b.Instance, "error", err)
			return ctx.Err() // its destination may be away: later
		}
		k.log.Info("old backup deleted", "backup", b.ID, "instance", b.Instance)
	}
	return nil
}

// outdated chooses the backups to delete. list goes from the newest to the oldest. A
// schedule never loses its last good backup of something.
func outdated(list []store.Backup, schedules []store.Schedule, now time.Time) []store.Backup {
	var out []store.Backup
	type key struct{ schedule, series string }
	good := map[key]int{}
	for _, b := range list {
		switch {
		case !b.Done():
			continue
		case b.Status == store.BackupFailed:
			if now.Sub(b.FinishedAt) > failuresKept {
				out = append(out, b)
			}
			continue
		case !b.ExpiresAt.IsZero():
			if now.After(b.ExpiresAt) {
				out = append(out, b)
			}
			continue
		}
		i := slices.IndexFunc(schedules, func(o store.Schedule) bool { return b.ScheduleID != "" && o.ID == b.ScheduleID })
		if i < 0 || b.Error != "" { // a damaged one does not count, and someone should look at it
			continue
		}
		c, at := schedules[i].Config, key{b.ScheduleID, b.Series}
		rank := good[at]
		good[at]++
		if rank == 0 || c.Keep == 0 && c.KeepDays == 0 || rank < c.Keep || now.Sub(b.CreatedAt) < time.Duration(c.KeepDays)*day {
			continue
		}
		out = append(out, b)
	}
	return out
}

func (k *keeper) isVerifying(id string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.verifying[id]
}

func (k *keeper) verify(id string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.verifying[id] {
		return
	}
	select {
	case k.verifies <- id:
		k.verifying[id] = true
	default: // so many wait already
	}
}

func (k *keeper) verifyAll(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case id := <-k.verifies:
			if err := k.verifyOne(ctx, id); err != nil && ctx.Err() == nil {
				k.log.Error("cannot check a backup", "backup", id, "error", err)
			}
			k.mu.Lock()
			delete(k.verifying, id)
			k.mu.Unlock()
			k.service.changedBackups("checked")
		}
	}
}

func (k *keeper) verifyOne(ctx context.Context, id string) error {
	s := k.service
	b, err := s.store.Backup(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	from, err := s.archive(ctx, b)
	if err != nil {
		return err
	}
	if _, err := s.agent.VaultRoom(ctx, from.Vault); err != nil {
		return fmt.Errorf("the destination does not answer: %w", err) // this says nothing of the backup
	}
	err = s.agent.VerifyArchive(ctx, from)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	b.VerifiedAt, b.Error = time.Now().UTC().Truncate(time.Millisecond), ""
	if err != nil {
		b.Error = describe(err)
	}
	s.monitor.wake()
	return s.store.UpdateBackup(ctx, b)
}
