// Package reconcile carries out the recorded operations and notices when
// reality drifts from what was asked. It never corrects a drift: only an open
// operation gives it something to do (ADR-0009).
package reconcile

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	resyncInterval = 30 * time.Second // in case an event was lost
	settleDelay    = 200 * time.Millisecond
	maxParallel    = 4
	orderTimeout   = 30 * time.Minute // a large image on a slow link
	cleanupTimeout = 2 * time.Minute
	recoverTimeout = 24 * time.Hour // the size of a backup is not known
)

// NotTried begins the error of an operation that another one kept from starting.
const NotTried = "not tried, since "

// Notifier is told about what happens.
type Notifier interface {
	OperationChanged(op store.Operation)
	EngineEvent(e instance.Event)
	DriftChanged(i store.Instance, drift string)
}

// Reconciler works on one node.
type Reconciler struct {
	// BackupKey opens the backups. It must not change once Run has begun.
	BackupKey string

	store  store.Store
	agent  agent.Agent
	notify Notifier
	log    *slog.Logger

	// The state is the queue: these only say that it is worth a look.
	work  chan struct{}
	dirty chan struct{}

	mu    sync.Mutex
	stops map[string]context.CancelFunc // those in progress, by operation

	unavailableFor time.Duration // how long to wait for an engine that is down
	retryWait      time.Duration
}

// New returns a reconciler. Nothing happens before Run.
func New(s store.Store, a agent.Agent, n Notifier, log *slog.Logger) *Reconciler {
	return &Reconciler{
		store: s, agent: a, notify: n, log: log,
		work: make(chan struct{}, 1), dirty: make(chan struct{}, 1), stops: map[string]context.CancelFunc{},
		unavailableFor: 2 * time.Minute, retryWait: time.Second,
	}
}

// Wake makes the reconciler look for new operations.
func (r *Reconciler) Wake() { signal(r.work) }

// Reconsider starts a stop again, since its operation was changed meanwhile.
func (r *Reconciler) Reconsider(operationID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if cancel := r.stops[operationID]; cancel != nil {
		cancel()
	}
}

func signal(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default: // already signaled
	}
}

func pause(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// Run works until ctx ends. Operations it leaves unfinished, or that a crash
// interrupted, are resumed by the next Run (ENF-11).
func (r *Reconciler) Run(ctx context.Context) {
	var wg sync.WaitGroup
	wg.Go(func() { r.agent.Watch(ctx, func() { signal(r.dirty) }, r.onEvent) })
	wg.Go(func() { r.observeLoop(ctx) })
	r.operationLoop(ctx)
	wg.Wait()
}

func (r *Reconciler) onEvent(e instance.Event) {
	r.notify.EngineEvent(e)
	signal(r.dirty)
}

func (r *Reconciler) operationLoop(ctx context.Context) {
	tick := time.NewTicker(resyncInterval)
	defer tick.Stop()
	var wg sync.WaitGroup
	defer wg.Wait()
	done := make(chan string)
	active := map[string]bool{}
	due := map[string]time.Time{} // when the operations that wait for a while may start

	for {
		open, err := r.store.Open(ctx)
		if err != nil && ctx.Err() == nil {
			r.log.Error("cannot read the open operations", "error", err)
		}
		next := resyncInterval
		for _, op := range open {
			if op.Action == instance.Backup { // the core carries it out: it changes nothing here
				continue
			}
			if active[op.ID] || len(active) >= maxParallel || slices.ContainsFunc(open, func(o store.Operation) bool {
				return slices.Contains(op.Params.After, o.ID)
			}) {
				continue
			}
			if op.Params.Delay > 0 && op.Status == store.Pending {
				if due[op.ID].IsZero() {
					due[op.ID] = time.Now().Add(r.delay(ctx, op))
				}
				if left := time.Until(due[op.ID]); left > 0 {
					next = min(next, left)
					continue
				}
				delete(due, op.ID)
			}
			active[op.ID] = true
			wg.Go(func() {
				r.execute(ctx, op)
				select {
				case done <- op.ID:
				case <-ctx.Done():
				}
			})
		}
		select {
		case <-ctx.Done():
			return
		case id := <-done:
			delete(active, id)
		case <-r.work:
		case <-tick.C:
		case <-time.After(next):
		}
	}
}

// delay says how long an operation still has to wait, once those before it have
// ended. It takes none of the places of those that work.
func (r *Reconciler) delay(ctx context.Context, op store.Operation) time.Duration {
	since := op.CreatedAt
	for _, id := range op.Params.After {
		if previous, err := r.store.Operation(ctx, id); err == nil && previous.FinishedAt.After(since) {
			since = previous.FinishedAt
		}
	}
	all := time.Duration(op.Params.Delay) * time.Second
	return min(all, time.Until(since.Add(all))) // the clock of a node may jump after it starts
}

func (r *Reconciler) execute(ctx context.Context, op store.Operation) {
	log := r.log.With("operation", op.ID, "action", op.Action, "instance", op.Instance)
	// The outcome must be recorded even while the server is stopping.
	record := context.WithoutCancel(ctx)

	if op.Status == store.Running {
		log.Info("resuming an interrupted operation")
	} else if err := r.store.SetRunning(record, op.ID); err != nil {
		log.Error("cannot update the operation", "error", err)
		pause(ctx, r.retryWait)
		return // it stays open and will be tried again
	}
	op.Status = store.Running
	r.notify.OperationChanged(op)

	err := r.apply(ctx, op)
	if err != nil && ctx.Err() != nil {
		log.Info("interrupted, will resume at the next start")
		return
	}
	stays := errors.Is(err, instance.ErrStays)
	if stays {
		log.Warn("what this instance replaced is gone: it stays")
		err = nil
	}
	forget := !stays && (op.Action == instance.Delete || op.Action == instance.Release) && err == nil
	failure := ""
	if err != nil {
		failure = err.Error()
		log.Warn("operation failed", "error", err)
		if op.Action == instance.Create || op.Action == instance.Clone {
			// A creation that failed leaves nothing behind, not even its name.
			if cleanupErr := r.cleanUp(record, op); cleanupErr != nil {
				failure += fmt.Sprintf(" (and the cleanup failed: %s)", cleanupErr)
			} else {
				forget = true
			}
		}
	}
	if op.Action == instance.Snapshot && err != nil || op.Action == instance.DropSnapshot && err == nil {
		if err := r.store.DeleteSnapshot(record, op.Params.Snapshot); err != nil {
			log.Error("cannot forget the snapshot", "error", err)
			pause(ctx, r.retryWait)
			return
		}
	}
	if err := r.store.Finish(record, op.ID, failure, forget); err != nil {
		log.Error("cannot record the end of the operation", "error", err)
		pause(ctx, r.retryWait)
		return
	}
	if failure == "" {
		log.Info("operation done")
	}
	if final, err := r.store.Operation(record, op.ID); err == nil {
		r.notify.OperationChanged(final)
	}
	signal(r.dirty)
}

func (r *Reconciler) apply(ctx context.Context, op store.Operation) error {
	if op.Action == instance.Delete && op.Params.Forget {
		return nil
	}
	target, err := r.store.Managed(ctx, op.InstanceID)
	if err != nil {
		return err
	}
	i, err := r.store.InstanceByID(ctx, op.InstanceID)
	if err != nil {
		return err
	}
	if err := r.checkPrevious(ctx, op); err != nil {
		return err
	}
	order := agent.Order{
		Action: op.Action, Target: target, StopTimeout: driver.DefaultStopTimeout, Drain: driver.DefaultDrainTimeout,
		KeepVolumes: op.Params.KeepVolumes, Force: op.Params.Force, Reattach: op.Params.Reattach, Renew: op.Params.Renew, Restart: op.Params.Restart, Rollout: op.Params.Rollout,
		Spec: i.Spec, Before: i.Spec, Running: i.Wanted == instance.Running,
	}
	if op.Params.DropData != "" {
		owners, err := r.store.Owners(ctx)
		if err != nil {
			return err
		}
		order.Data = owners[op.Params.DropData].Managed
	}
	if order.Volumes, err = r.volumes(ctx, op.Action, target, i.Spec); err != nil {
		return err
	}
	order.Snapshot = op.Params.Snapshot
	if op.Action == instance.Revert {
		order.SnapshotFirst = op.Params.Safety
	}
	if op.Params.Origin != nil {
		order.Origin = *op.Params.Origin
	}
	if i.Previous != nil {
		order.Before = *i.Previous
	}
	if i.Spec.StopTimeout > 0 {
		order.StopTimeout = time.Duration(i.Spec.StopTimeout) * time.Second
	}
	if op.Params.StopTimeout != nil {
		order.StopTimeout = *op.Params.StopTimeout
		order.Drain = min(order.Drain, order.StopTimeout)
	}
	limit := orderTimeout
	if op.Params.Snapshot != "" {
		limit = recoverTimeout // deleting one copies what it kept
	}
	if op.Params.Backup != "" {
		limit = recoverTimeout
		if err := r.fromBackup(ctx, op, i, &order); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, limit+order.StopTimeout) // so that a stop can be forced
	defer cancel()
	if op.Action == instance.Clone {
		source, err := r.store.InstanceByID(ctx, op.Params.Source)
		if err != nil {
			return fmt.Errorf("find the original: %w", err)
		}
		if order.Source, err = r.store.Managed(ctx, source.ID); err != nil {
			return err
		}
		order.Before = source.Spec
	}

	// After a reboot, VirtualFleet may be up before the engines are.
	giveUp := time.Now().Add(r.unavailableFor)
	for {
		var err error
		if op.Action == instance.Stop {
			err = r.stop(ctx, op, order)
		} else {
			err = r.agent.Apply(ctx, order)
		}
		if instance.CodeOf(err) != instance.CodeUnavailable || time.Now().After(giveUp) {
			return err
		}
		if pause(ctx, r.retryWait); ctx.Err() != nil {
			return err
		}
	}
}

// volumes finds those of an instance that no instance owns.
func (r *Reconciler) volumes(ctx context.Context, action instance.Action, target instance.Managed, spec instance.Spec) ([]agent.Volume, error) {
	if target.Kind() != instance.Container || target.Parent().ID() != "" ||
		!slices.Contains([]instance.Action{instance.Create, instance.Clone, instance.Change, instance.Restore, instance.Recover}, action) {
		return nil, nil
	}
	known, err := r.store.Volumes(ctx)
	if err != nil {
		return nil, err
	}
	var out []agent.Volume
	for _, v := range known {
		if slices.ContainsFunc(spec.Mounts, func(m instance.Mount) bool { return m.Source == v.Name }) {
			m, err := r.store.ManagedVolume(ctx, v.ID)
			if err != nil {
				return nil, err
			}
			out = append(out, agent.Volume{Target: m, Place: v.VolumePlace})
		}
	}
	return out, nil
}

// fromBackup completes the order of an operation that reads a backup.
func (r *Reconciler) fromBackup(ctx context.Context, op store.Operation, i store.Instance, order *agent.Order) error {
	from, err := r.archive(ctx, op.Params.Backup)
	if err != nil {
		return err
	}
	order.ID, order.Archive, order.Renamed, order.Group = op.ID, &from, op.Params.Renamed, i.Group
	order.Export, order.File = op.Params.Export, op.Params.File
	if op.Params.Safety == "" {
		return nil
	}
	safety, err := r.archive(ctx, op.Params.Safety)
	order.Safety = &safety
	return err
}

func (r *Reconciler) archive(ctx context.Context, id string) (agent.Archive, error) {
	b, err := r.store.Backup(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return agent.Archive{}, instance.Errorf(instance.CodeNotFound, "the backup %s has just been deleted", id)
	}
	if err != nil {
		return agent.Archive{}, err
	}
	list, err := r.store.Destinations(ctx)
	if err != nil {
		return agent.Archive{}, err
	}
	n := slices.IndexFunc(list, func(d store.Destination) bool { return d.ID == b.DestinationID })
	if n < 0 {
		return agent.Archive{}, instance.Errorf(instance.CodeNotFound, "the destination of the backup %s has just been deleted", id)
	}
	return agent.Archive{Vault: agent.Vault{Place: list[n].Place(), ID: list[n].ID, Key: r.BackupKey}, Owner: b.InstanceID, ID: b.ID}, nil
}

// stop waits for a clean stop, until someone wants to force it.
func (r *Reconciler) stop(ctx context.Context, op store.Operation, order agent.Order) error {
	for {
		attempt, cancel := context.WithCancel(ctx)
		r.mu.Lock()
		r.stops[op.ID] = cancel // before reading, so that no change is missed
		r.mu.Unlock()
		current, err := r.store.Operation(ctx, op.ID)
		if err == nil {
			if t := current.Params.StopTimeout; t != nil {
				order.StopTimeout, order.Drain = *t, min(order.Drain, *t)
			}
			err = r.agent.Apply(attempt, order)
		}
		r.mu.Lock()
		delete(r.stops, op.ID)
		again := err != nil && attempt.Err() != nil && ctx.Err() == nil
		r.mu.Unlock()
		cancel()
		if !again {
			return err
		}
	}
}

// checkPrevious stops at the first failure what cannot do without it. In a series
// of changes, the
// replicas must not get settings that their origin could not take.
func (r *Reconciler) checkPrevious(ctx context.Context, op store.Operation) error {
	for _, id := range op.Params.Needs {
		previous, err := r.store.Operation(ctx, id)
		if err == nil && previous.Status == store.Failed {
			return fmt.Errorf(NotTried+"the %s of %s failed", previous.Action, previous.Instance)
		}
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
	}
	if op.Action != instance.Change && op.Action != instance.Restore {
		return nil
	}
	for _, id := range op.Params.After {
		previous, err := r.store.Operation(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			continue // so old that it was forgotten
		}
		if err != nil {
			return err
		}
		if previous.Status == store.Failed && op.Action == instance.Change {
			return fmt.Errorf(NotTried+"the change of %s failed", previous.Instance)
		}
	}
	return nil
}

func (r *Reconciler) cleanUp(ctx context.Context, op store.Operation) error {
	ctx, cancel := context.WithTimeout(ctx, cleanupTimeout)
	defer cancel()
	target, err := r.store.Managed(ctx, op.InstanceID)
	if err != nil {
		return err
	}
	return r.agent.Apply(ctx, agent.Order{Action: instance.Delete, Target: target})
}

func (r *Reconciler) observeLoop(ctx context.Context) {
	tick := time.NewTicker(resyncInterval)
	defer tick.Stop()
	for {
		if err := r.observe(ctx); err != nil && ctx.Err() == nil {
			r.log.Error("cannot compare the instances with the engines", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-r.dirty:
			// Events come in bursts: one look is enough for all of them.
			pause(ctx, settleDelay)
		case <-tick.C:
		}
	}
}

// observe updates the drift of the instances that no operation is changing.
func (r *Reconciler) observe(ctx context.Context) error {
	busy := map[string]bool{}
	markBusy := func() error {
		open, err := r.store.Open(ctx)
		for _, op := range open {
			busy[op.InstanceID] = true
		}
		if err != nil {
			return err
		}
		adoptions, err := r.store.OpenAdoptions(ctx)
		for _, a := range adoptions {
			for _, item := range a.Items {
				busy[item.InstanceID] = true
			}
		}
		return err
	}
	// Before and after: an operation may start or end during the inventory.
	if err := markBusy(); err != nil {
		return err
	}
	parents, err := r.store.Parents(ctx)
	if err != nil {
		return err
	}
	inventory := r.agent.Inventory(ctx, parents)
	managed, err := r.store.Instances(ctx)
	if err != nil {
		return err
	}
	if err := markBusy(); err != nil {
		return err
	}
	actual := map[string]*instance.Observed{}
	for pos, i := range Match(managed, inventory.Instances) {
		actual[i.ID] = &inventory.Instances[pos]
	}
	for _, i := range managed {
		if !inventory.Tells(i.ParentID, i.Kind) || busy[i.ID] || busy[i.ParentID] {
			continue
		}
		drift := Drift(i, actual[i.ID])
		if drift == i.Drift {
			continue
		}
		if err := r.store.SetDrift(ctx, i.ID, drift); err != nil {
			return err
		}
		if drift != "" {
			r.log.Warn("instance drifted", "instance", i.Name, "drift", drift)
		} else {
			r.log.Info("instance no longer drifts", "instance", i.Name)
		}
		r.notify.DriftChanged(i, drift)
	}
	return nil
}
