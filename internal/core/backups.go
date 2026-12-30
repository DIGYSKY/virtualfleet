package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/s3"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// The backups keep copies of the instances in directories of the node (ADR-0035) or in
// S3 storages (ADR-0061).

const (
	keySavedKey = "backup_key_saved"
	// shortBackup is how much of the end of an ID is enough to name a backup.
	shortBackup = 8
	maxKeep     = 10_000
	day         = 24 * time.Hour
	// lookLimit is how long a list waits for a storage that does not answer.
	lookLimit = 5 * time.Second
)

// Destination is a directory or a bucket that receives backups, with what it has.
type Destination struct {
	store.Destination

	Room    agent.Room
	Problem string // why no backup can go there now
	Backups int    // that ended well
	Size    int64
	Used    []string // the schedules that need it
}

// Schedule is one that makes backups, with its names instead of the IDs.
type Schedule struct {
	store.Schedule

	Destination string
	CopyTo      string // a second destination, empty without one
	Instances   []string
	Except      []string
	NextRunAt   time.Time // zero when it is paused
	Failure     string    // why it could not run
}

// Backup is one of an instance, or of the state of VirtualFleet.
type Backup struct {
	store.Backup

	Destination string
	Schedule    string       // empty without one, or when it is gone
	Read        int64        // so far, while it runs
	Exists      bool         // its instance does
	Trial       *store.Trial // the last one of its instance, if this backup was used
}

// StateBackup says that this is the state of VirtualFleet.
func (b Backup) StateBackup() bool { return b.InstanceID == backup.StateOwner }

// BackupRequest asks for a backup now.
type BackupRequest struct {
	Name        string // of the instance, empty for the state of VirtualFleet
	State       bool
	Destination string // may be empty when there is only one
	Mode        instance.BackupMode
}

func (s *Service) vault(d store.Destination) agent.Vault {
	return agent.Vault{Place: d.Place(), ID: d.ID, Key: s.BackupKey}
}

// BackupKeySaved says whether someone took a copy of the key of the backups.
func (s *Service) BackupKeySaved(ctx context.Context) (bool, error) {
	saved := ""
	err := s.store.Setting(ctx, keySavedKey, &saved)
	name, bad := s.keyName()
	return saved == name && bad == nil, errors.Join(err, bad)
}

func (s *Service) keyName() (string, error) {
	key, err := backup.ParseKey(s.BackupKey)
	if err != nil {
		return "", err
	}
	return key.Name(), nil
}

// TakeBackupKey gives the key of the backups to someone who keeps it elsewhere.
func (s *Service) TakeBackupKey(ctx context.Context) (string, error) {
	name, err := s.keyName()
	if err != nil {
		return "", err
	}
	return s.BackupKey, s.store.SetSetting(ctx, keySavedKey, name)
}

// Destinations lists where the backups go.
func (s *Service) Destinations(ctx context.Context) ([]Destination, error) {
	list, err := s.store.Destinations(ctx)
	if err != nil {
		return nil, err
	}
	backups, err := s.store.Backups(ctx)
	if err != nil {
		return nil, err
	}
	schedules, err := s.store.Schedules(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Destination, len(list))
	quick, cancel := context.WithTimeout(ctx, lookLimit)
	defer cancel()
	var wg sync.WaitGroup
	for n, d := range list {
		one := &out[n]
		one.Destination = d
		wg.Go(func() {
			var err error
			if one.Room, err = s.agent.VaultRoom(quick, s.vault(d)); err != nil {
				one.Problem = err.Error()
			}
		})
		for _, b := range backups {
			if b.DestinationID == d.ID && b.Status == store.BackupSucceeded {
				one.Backups, one.Size = one.Backups+1, one.Size+b.Size
			}
		}
		for _, schedule := range schedules {
			if sendsTo(schedule, d.ID) {
				one.Used = append(one.Used, schedule.Name)
			}
		}
	}
	wg.Wait()
	return out, nil
}

// sendsTo says whether a schedule has backups go to a destination.
func sendsTo(schedule store.Schedule, id string) bool {
	return schedule.DestinationID == id || schedule.CopyToID == id
}

// destination finds one by name. It is the only one without a name.
func (s *Service) destination(ctx context.Context, name string) (store.Destination, error) {
	list, err := s.store.Destinations(ctx)
	if err != nil {
		return store.Destination{}, err
	}
	switch {
	case len(list) == 0:
		return store.Destination{}, invalid("there is no destination for the backups yet: add one first")
	case name == "" && len(list) == 1:
		return list[0], nil
	case name == "":
		return store.Destination{}, invalid("there are several destinations: say which one")
	}
	i := slices.IndexFunc(list, func(d store.Destination) bool { return d.Name == name })
	if i < 0 {
		return store.Destination{}, instance.Errorf(instance.CodeNotFound, "there is no destination named %q", name)
	}
	return list[i], nil
}

// DestinationRequest describes a destination: a directory of the node, or a bucket.
type DestinationRequest struct {
	Name   string
	Path   string
	Bucket *s3.Bucket
}

// AddDestination makes a directory or a bucket ready for backups. Those that it already
// has come back in the list. The keys and the address of a bucket that is a destination
// already may change: without new keys, it keeps its own.
func (s *Service) AddDestination(ctx context.Context, req DestinationRequest) (Destination, []string, error) {
	var none Destination
	if err := checkName("name", req.Name); err != nil {
		return none, nil, err
	}
	list, err := s.store.Destinations(ctx)
	if err != nil {
		return none, nil, err
	}
	d := store.Destination{Name: req.Name, CreatedAt: time.Now().UTC().Truncate(time.Millisecond)}
	at := slices.IndexFunc(list, func(o store.Destination) bool { return o.Name == req.Name })
	known := at >= 0 && list[at].Bucket != nil && req.Bucket != nil
	if at >= 0 && !known {
		return none, nil, instance.Errorf(instance.CodeNameTaken, "there is already a destination named %q", req.Name)
	}
	if known {
		d = list[at]
		if req.Bucket.AccessKey == "" && req.Bucket.SecretKey == "" {
			bucket := *req.Bucket
			bucket.AccessKey, bucket.SecretKey = d.Bucket.AccessKey, d.Bucket.SecretKey
			req.Bucket = &bucket
		}
	}
	place, err := checkPlace(req)
	if err != nil {
		return none, nil, err
	}
	for n, o := range list {
		if o.Path == place.Path && n != at {
			return none, nil, instance.Errorf(instance.CodeNameTaken, "%s is already the destination %q", place.Path, o.Name)
		}
	}
	id := uuid.NewV4().String()
	if known {
		id = d.ID
	}
	place, id, err = s.agent.PrepareVault(ctx, place, id, known && place.Path != d.Path)
	if err != nil {
		return none, nil, err
	}
	if known && id != d.ID {
		return none, nil, invalid("%s has the backups of another destination", place.Path)
	}
	for n, o := range list {
		if o.ID == id && n != at {
			return none, nil, instance.Errorf(instance.CodeNameTaken, "%s is already the destination %q", place.Path, o.Name)
		}
	}
	d.ID, d.Path, d.Bucket = id, place.Path, place.Bucket
	save := s.store.AddDestination
	if known {
		save = s.store.ChangeDestination
	}
	switch err := save(ctx, d); {
	case errors.Is(err, store.ErrNameTaken):
		return none, nil, instance.Errorf(instance.CodeNameTaken, "there is already a destination named %q", req.Name)
	case err != nil:
		return none, nil, err
	}
	out := Destination{Destination: d}
	var notes []string
	if out.Room, err = s.agent.VaultRoom(ctx, s.vault(d)); err != nil {
		return out, nil, err
	}
	if out.Room.Mount == "/" {
		notes = append(notes, "this directory is on the disk of the system: a backup there is lost with it")
	}
	if d.Bucket != nil && strings.HasPrefix(d.Bucket.Endpoint, "http:") {
		notes = append(notes, "this storage is reached without TLS: the backups are encrypted before they leave, but someone on the way could count them or damage them")
	}
	found, unreadable, err := s.ScanDestination(ctx, req.Name)
	if err != nil {
		notes = append(notes, "the backups that are already there could not be read: "+err.Error())
	}
	if found > 0 {
		notes = append(notes, fmt.Sprintf("it already had %d backups, which are in the list again", found))
	}
	if unreadable > 0 {
		notes = append(notes, fmt.Sprintf("%d backups there cannot be read: they are damaged, or another key encrypted them", unreadable))
	}
	out.Backups = found
	s.changedBackups("destination added")
	return out, notes, nil
}

// checkPlace says where a destination keeps its files.
func checkPlace(req DestinationRequest) (backup.Place, error) {
	switch {
	case req.Bucket != nil && req.Path != "":
		return backup.Place{}, invalid("a destination is a directory of the node or an S3 storage, not both")
	case req.Bucket != nil:
		bucket, err := s3.Check(*req.Bucket)
		return backup.Place{Path: bucket.String(), Bucket: &bucket}, err
	case !filepath.IsAbs(req.Path) || filepath.Clean(req.Path) == "/":
		return backup.Place{}, invalid("give the whole path of a directory of the node, like /mnt/backups")
	}
	return backup.Place{Path: filepath.Clean(req.Path)}, nil
}

func (s *Service) changedBackups(action string) {
	s.hub.publish(Event{Time: time.Now().UTC(), Kind: BackupEvent, Action: action})
}

// PlanDeleteDestination says what DeleteDestination would do (C-05).
func (s *Service) PlanDeleteDestination(ctx context.Context, name string) (Plan, error) {
	d, err := s.destination(ctx, cmp.Or(name, " "))
	if err != nil {
		return Plan{}, err
	}
	if err := s.freeDestination(ctx, d); err != nil {
		return Plan{}, err
	}
	backups, err := s.store.Backups(ctx)
	n := 0
	for _, b := range backups {
		if b.DestinationID == d.ID && b.Status == store.BackupSucceeded {
			n++
		}
	}
	again := "adding this directory again brings them back"
	if d.Bucket != nil {
		again = "adding this bucket again, with its keys, brings them back"
	}
	return Plan{Actions: []string{
		fmt.Sprintf("forget the destination %s, with its %d backups", d.Name, n), "leave their files in " + d.Path + ": " + again,
	}}, err
}

func (s *Service) freeDestination(ctx context.Context, d store.Destination) error {
	schedules, err := s.store.Schedules(ctx)
	if err != nil {
		return err
	}
	for _, schedule := range schedules {
		if sendsTo(schedule, d.ID) {
			return instance.Errorf(instance.CodeInUse, "the schedule %q saves there: delete it or change it first", schedule.Name)
		}
	}
	return nil
}

// DeleteDestination forgets a destination, and leaves its files.
func (s *Service) DeleteDestination(ctx context.Context, name string) error {
	d, err := s.destination(ctx, cmp.Or(name, " "))
	if err != nil {
		return err
	}
	if err := s.freeDestination(ctx, d); err != nil {
		return err
	}
	if err := s.notRestoring(ctx, func(b store.Backup) bool { return b.DestinationID == d.ID }); err != nil {
		return err
	}
	if err := s.store.DeleteDestination(ctx, d.ID); errors.Is(err, store.ErrBusy) {
		return instance.Errorf(instance.CodeBusy, "a backup goes to %q: wait for its end, or cancel it", name)
	} else if err != nil {
		return err
	}
	s.changedBackups("destination deleted")
	return nil
}

// ScanDestination reads what a destination holds, and lists what was forgotten.
func (s *Service) ScanDestination(ctx context.Context, name string) (found, unreadable int, err error) {
	d, err := s.destination(ctx, name)
	if err != nil {
		return 0, 0, err
	}
	list, unreadable, err := s.agent.Archives(ctx, s.vault(d))
	if err != nil {
		return 0, 0, err
	}
	known, err := s.store.Backups(ctx)
	if err != nil {
		return 0, 0, err
	}
	var added []store.Backup
	for _, m := range list {
		if slices.ContainsFunc(known, func(b store.Backup) bool { return b.ID == m.ID }) {
			continue
		}
		b := store.Backup{
			ID: m.ID, InstanceID: m.InstanceID, Instance: m.Name, Kind: m.Kind, Group: m.Group, DestinationID: d.ID, Series: seriesOf(m.InstanceID, m.Spec),
			Reason: store.ManualBackup, CreatedAt: m.CreatedAt,
		}
		added = append(added, completed(b, m))
	}
	if len(added) > 0 {
		if err := s.store.AddBackups(ctx, added...); err != nil {
			return 0, unreadable, err
		}
		s.changedBackups("found")
	}
	return len(added), unreadable, nil
}

// completed gives what a manifest says to a backup that ended well.
func completed(b store.Backup, m backup.Manifest) store.Backup {
	b.Status, b.Error, b.Size, b.Consistency, b.Warnings = store.BackupSucceeded, "", m.Stored(), m.Consistency, m.Warnings
	b.Export = m.Export
	if b.FinishedAt.IsZero() {
		b.FinishedAt = m.CreatedAt
	}
	return b
}

// seriesOf names the data of an instance. Those of an app outlive its VMs.
func seriesOf(id string, spec instance.Spec) string {
	for _, d := range spec.Disks {
		if d.Owner != "" {
			return d.Owner
		}
	}
	return id
}

// BackupFilter chooses backups. Empty fields accept everything.
type BackupFilter struct {
	Instance    string
	Destination string
	Schedule    string
}

// Backups lists the backups, newest first.
func (s *Service) Backups(ctx context.Context, f BackupFilter) ([]Backup, error) {
	list, err := s.store.Backups(ctx)
	if err != nil {
		return nil, err
	}
	all, err := s.describeBackups(ctx, list)
	return slices.DeleteFunc(all, func(b Backup) bool {
		return f.Instance != "" && b.Instance != f.Instance || f.Destination != "" && b.Destination != f.Destination || f.Schedule != "" && b.Schedule != f.Schedule
	}), err
}

func (s *Service) describeBackups(ctx context.Context, list []store.Backup) ([]Backup, error) {
	destinations, err := s.store.Destinations(ctx)
	if err != nil {
		return nil, err
	}
	schedules, err := s.store.Schedules(ctx)
	if err != nil {
		return nil, err
	}
	instances, err := s.store.Instances(ctx)
	if err != nil {
		return nil, err
	}
	trials, err := s.store.Trials(ctx)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, d := range destinations {
		names[d.ID] = d.Name
	}
	for _, schedule := range schedules {
		names[schedule.ID] = schedule.Name
	}
	exists := map[string]string{}
	for _, i := range instances {
		exists[i.ID] = i.Name
	}
	out := make([]Backup, 0, len(list))
	for _, b := range list {
		one := Backup{Backup: b, Destination: names[b.DestinationID], Schedule: names[b.ScheduleID]}
		if name, there := exists[b.InstanceID]; there {
			one.Exists, one.Instance = true, name // it may have another one since
		}
		if b.Status == store.BackupRunning {
			one.Read = s.keeper.progress(b.ID)
		}
		if i := slices.IndexFunc(trials, func(t store.Trial) bool { return t.BackupID == b.ID }); i >= 0 {
			one.Trial = &trials[i]
		}
		out = append(out, one)
	}
	return out, nil
}

// Backup finds a backup by its ID, or by the end of it.
func (s *Service) Backup(ctx context.Context, id string) (Backup, error) {
	list, err := s.store.Backups(ctx)
	if err != nil {
		return Backup{}, err
	}
	list = slices.DeleteFunc(list, func(b store.Backup) bool {
		return b.ID != id && (len(id) < shortBackup || !strings.HasSuffix(b.ID, id))
	})
	switch len(list) {
	case 0:
		return Backup{}, instance.Errorf(instance.CodeNotFound, "there is no backup %q", id)
	case 1:
	default:
		return Backup{}, instance.Errorf(instance.CodeAmbiguous, "several backups end with %q: give the whole ID", id)
	}
	out, err := s.describeBackups(ctx, list)
	if err != nil {
		return Backup{}, err
	}
	return out[0], nil
}

// StartBackup asks for a backup now. It waits for its turn.
func (s *Service) StartBackup(ctx context.Context, req BackupRequest) (Backup, error) {
	return s.startBackup(ctx, req, store.ManualBackup)
}

func (s *Service) startBackup(ctx context.Context, req BackupRequest, reason store.BackupReason) (Backup, error) {
	d, err := s.destination(ctx, req.Destination)
	if err != nil {
		return Backup{}, err
	}
	if _, err := s.agent.VaultRoom(ctx, s.vault(d)); err != nil {
		return Backup{}, instance.Errorf(instance.CodeInvalid, "the destination %q cannot receive anything: %s", d.Name, err)
	}
	if err := checkMode(req.Mode); err != nil {
		return Backup{}, err
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	b := stateBackup(d.ID, now)
	if !req.State {
		i, err := s.checkAction(ctx, ActionRequest{Name: req.Name})
		if err != nil {
			return Backup{}, err
		}
		if err := s.savable(ctx, i); err != nil {
			return Backup{}, err
		}
		b = newBackup(i, d.ID, req.Mode, now)
	} else if req.Mode != "" {
		return Backup{}, invalid("the state of VirtualFleet has no mode: nothing stops")
	}
	if b.Reason = reason; reason == store.UpdateBackup {
		b.ExpiresAt = now.Add(updateKept)
	}
	if err := s.store.AddBackups(ctx, b); err != nil {
		return Backup{}, err
	}
	s.keeper.wake()
	s.publishBackup(b)
	out, err := s.describeBackups(ctx, []store.Backup{b})
	if err != nil {
		return Backup{}, err
	}
	return out[0], nil
}

func checkMode(mode instance.BackupMode) error {
	if !slices.Contains([]instance.BackupMode{"", instance.PauseMode, instance.StopMode, instance.LiveMode}, mode) {
		return invalid("unknown mode %q: use pause, stop or live", mode)
	}
	return nil
}

func newBackup(i store.Instance, destination string, mode instance.BackupMode, now time.Time) store.Backup {
	return store.Backup{
		ID: uuid.NewV7().String(), InstanceID: i.ID, Instance: i.Name, Kind: i.Kind, Group: i.Group, DestinationID: destination, Mode: mode,
		Series: seriesOf(i.ID, i.Spec), Status: store.BackupWaiting, CreatedAt: now,
	}
}

func stateBackup(destination string, now time.Time) store.Backup {
	return store.Backup{
		ID: uuid.NewV7().String(), InstanceID: backup.StateOwner, Instance: "virtualfleet", DestinationID: destination, Series: backup.StateOwner,
		Status: store.BackupWaiting, CreatedAt: now,
	}
}

// savable refuses the instances that have no backup of their own.
func (s *Service) savable(ctx context.Context, i store.Instance) error {
	if i.ParentID != "" {
		parent, _ := instance.SplitName(i.Name)
		return invalid("%q runs inside %q: save %q, which holds it", i.Name, parent, parent)
	}
	if i.OriginID != "" {
		origin, err := s.store.InstanceByID(ctx, i.OriginID)
		if err != nil {
			return err
		}
		return invalid("%q is a replica: save %q instead", i.Name, origin.Name)
	}
	return nil
}

func (s *Service) publishBackup(b store.Backup) {
	s.hub.publish(Event{Time: time.Now().UTC(), Kind: BackupEvent, Action: string(b.Status), Instance: b.Instance, Type: b.Kind})
}

// PlanDeleteBackup says what DeleteBackup would do (C-05).
func (s *Service) PlanDeleteBackup(ctx context.Context, id string) (Plan, error) {
	b, err := s.Backup(ctx, id)
	if err != nil {
		return Plan{}, err
	}
	if !b.Done() {
		return Plan{Actions: []string{fmt.Sprintf("cancel the backup of %s", b.Instance)}}, nil
	}
	plan := Plan{Actions: []string{fmt.Sprintf("delete the backup of %s made on %s, from %s", b.Instance, b.CreatedAt.Format(time.RFC3339), b.Destination)}}
	list, err := s.store.Backups(ctx)
	if err != nil {
		return Plan{}, err
	}
	other := slices.ContainsFunc(list, func(o store.Backup) bool {
		return o.ID != b.ID && o.Series == b.Series && o.Status == store.BackupSucceeded
	})
	if b.Status == store.BackupSucceeded && !other {
		plan.Warnings = append(plan.Warnings, fmt.Sprintf("this is the only backup of %s", b.Instance))
	}
	return plan, nil
}

// DeleteBackup deletes a backup, or cancels the one that has not ended.
func (s *Service) DeleteBackup(ctx context.Context, id string) error {
	b, err := s.Backup(ctx, id)
	if err != nil {
		return err
	}
	if err := s.notRestoring(ctx, func(o store.Backup) bool { return o.ID == b.ID }); err != nil {
		return err
	}
	if !b.Done() {
		return s.keeper.cancel(ctx, b.ID)
	}
	return s.dropBackup(ctx, b.Backup)
}

func (s *Service) dropBackup(ctx context.Context, b store.Backup) error {
	if b.Status == store.BackupSucceeded {
		from, err := s.archive(ctx, b)
		if err != nil {
			return err
		}
		if err := s.agent.DeleteArchive(ctx, from); err != nil {
			return fmt.Errorf("delete the backup of %s: %w", b.Instance, err)
		}
	}
	if err := s.store.DeleteBackup(ctx, b.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	s.changedBackups("deleted")
	return nil
}

func (s *Service) archive(ctx context.Context, b store.Backup) (agent.Archive, error) {
	list, err := s.store.Destinations(ctx)
	if err != nil {
		return agent.Archive{}, err
	}
	i := slices.IndexFunc(list, func(d store.Destination) bool { return d.ID == b.DestinationID })
	if i < 0 {
		return agent.Archive{}, instance.Errorf(instance.CodeNotFound, "the destination of this backup is gone")
	}
	return agent.Archive{Vault: s.vault(list[i]), Owner: b.InstanceID, ID: b.ID}, nil
}

// notRestoring refuses to touch a backup that an operation reads or makes.
func (s *Service) notRestoring(ctx context.Context, which func(store.Backup) bool) error {
	open, err := s.store.Open(ctx)
	if err != nil {
		return err
	}
	for _, op := range open {
		for _, id := range []string{op.Params.Backup, op.Params.Safety} {
			if id == "" {
				continue
			}
			b, err := s.store.Backup(ctx, id)
			if errors.Is(err, store.ErrNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			if which(b) {
				return instance.Errorf(instance.CodeBusy, "%q is being restored from this backup: wait for the end", op.Instance)
			}
		}
	}
	return nil
}

// VerifyBackup reads a backup again, in the background. The backup then says when it
// was found right, or what is wrong.
func (s *Service) VerifyBackup(ctx context.Context, id string) (Backup, error) {
	b, err := s.Backup(ctx, id)
	if err != nil {
		return b, err
	}
	if b.Status != store.BackupSucceeded {
		return b, invalid("this backup did not end well: there is nothing to check")
	}
	s.keeper.verify(b.ID)
	return b, nil
}

// Schedules lists what makes backups at fixed times.
func (s *Service) Schedules(ctx context.Context) ([]Schedule, error) {
	list, err := s.store.Schedules(ctx)
	if err != nil {
		return nil, err
	}
	instances, err := s.store.Instances(ctx)
	if err != nil {
		return nil, err
	}
	destinations, err := s.store.Destinations(ctx)
	if err != nil {
		return nil, err
	}
	names := func(ids []string) []string {
		out := []string{}
		for _, i := range instances {
			if slices.Contains(ids, i.ID) {
				out = append(out, i.Name)
			}
		}
		return out // those that are gone are left out
	}
	out := make([]Schedule, 0, len(list))
	for _, one := range list {
		described := Schedule{Schedule: one, Instances: names(one.Config.Instances), Except: names(one.Config.Except), Failure: s.keeper.failure(one.ID)}
		for _, d := range destinations {
			switch d.ID {
			case one.DestinationID:
				described.Destination = d.Name
			case one.CopyToID:
				described.CopyTo = d.Name
			}
		}
		if !one.Config.Paused {
			described.NextRunAt = nextRun(one.Config, time.Now())
		}
		out = append(out, described)
	}
	return out, nil
}

// ScheduleRequest describes a schedule. The instances are given by name.
type ScheduleRequest struct {
	Name        string
	Destination string
	CopyTo      string // a second destination, empty without one
	Instances   []string
	Except      []string
	Config      store.ScheduleConfig
}

// PutSchedule adds a schedule, or replaces the one of the same name.
func (s *Service) PutSchedule(ctx context.Context, req ScheduleRequest) (Schedule, error) {
	schedule, err := s.checkSchedule(ctx, req)
	if err != nil {
		return Schedule{}, err
	}
	s.keeper.schedules.Lock() // against the one that runs them
	defer s.keeper.schedules.Unlock()
	known, err := s.store.Schedules(ctx)
	if err != nil {
		return Schedule{}, err
	}
	if i := slices.IndexFunc(known, func(o store.Schedule) bool { return o.Name == req.Name }); i >= 0 {
		schedule.ID, schedule.CreatedAt, schedule.LastRunAt = known[i].ID, known[i].CreatedAt, known[i].LastRunAt
	}
	if err := s.store.PutSchedule(ctx, schedule); err != nil {
		return Schedule{}, err
	}
	s.changedBackups("schedule changed")
	return s.schedule(ctx, req.Name)
}

func (s *Service) schedule(ctx context.Context, name string) (Schedule, error) {
	list, err := s.Schedules(ctx)
	if err != nil {
		return Schedule{}, err
	}
	i := slices.IndexFunc(list, func(o Schedule) bool { return o.Name == name })
	if i < 0 {
		return Schedule{}, instance.Errorf(instance.CodeNotFound, "there is no schedule named %q", name)
	}
	return list[i], nil
}

func (s *Service) checkSchedule(ctx context.Context, req ScheduleRequest) (store.Schedule, error) {
	var none store.Schedule
	if err := checkName("name", req.Name); err != nil {
		return none, err
	}
	d, err := s.destination(ctx, req.Destination)
	if err != nil {
		return none, err
	}
	var second store.Destination
	if req.CopyTo != "" {
		if second, err = s.destination(ctx, req.CopyTo); err != nil {
			return none, err
		}
		if second.ID == d.ID {
			return none, invalid("the second destination is the first one: choose another, or none")
		}
	}
	c := req.Config
	switch {
	case !c.All && len(c.Groups)+len(req.Instances) == 0 && !c.State:
		return none, invalid("say what to save: instances, groups, everything or the state of VirtualFleet")
	case !c.All && len(req.Except) > 0:
		return none, invalid("exceptions only go with everything")
	case c.All && len(c.Groups)+len(req.Instances) > 0:
		return none, invalid("everything already has these instances and these groups")
	case c.Minute < 0 || c.Minute >= minutesADay:
		return none, invalid("the time goes from 00:00 to 23:59")
	case c.Keep < 0 || c.KeepDays < 0 || c.Keep > maxKeep || c.KeepDays > maxKeep:
		return none, invalid("keep between 0 and %d backups or days", maxKeep)
	}
	if err := checkMode(c.Mode); err != nil {
		return none, err
	}
	for _, group := range c.Groups {
		if err := checkName("group", group); err != nil {
			return none, err
		}
	}
	for _, d := range c.Days {
		if d < time.Sunday || d > time.Saturday {
			return none, invalid("unknown day %d", d)
		}
	}
	slices.Sort(c.Days)
	c.Days = slices.Compact(c.Days)
	c.Instances, c.Except = nil, nil
	for _, list := range []struct {
		names []string
		ids   *[]string
	}{{req.Instances, &c.Instances}, {req.Except, &c.Except}} {
		for _, name := range list.names {
			i, err := s.checkAction(ctx, ActionRequest{Name: name})
			if err != nil {
				return none, err
			}
			if err := s.savable(ctx, i); err != nil {
				return none, err
			}
			if !slices.Contains(*list.ids, i.ID) {
				*list.ids = append(*list.ids, i.ID)
			}
		}
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	c.Since = now
	return store.Schedule{ID: uuid.NewV4().String(), Name: req.Name, DestinationID: d.ID, CopyToID: second.ID, Config: c, CreatedAt: now}, nil
}

// PlanDeleteSchedule says what DeleteSchedule would do (C-05).
func (s *Service) PlanDeleteSchedule(ctx context.Context, name string) (Plan, error) {
	schedule, err := s.schedule(ctx, name)
	if err != nil {
		return Plan{}, err
	}
	list, err := s.store.Backups(ctx)
	n := 0
	for _, b := range list {
		if b.ScheduleID == schedule.ID && b.Status == store.BackupSucceeded {
			n++
		}
	}
	return Plan{Actions: []string{
		"delete the schedule " + name, fmt.Sprintf("keep its %d backups: VirtualFleet will no longer delete the oldest ones", n),
	}}, err
}

// DeleteSchedule deletes a schedule, and keeps its backups.
func (s *Service) DeleteSchedule(ctx context.Context, name string) error {
	schedule, err := s.schedule(ctx, name)
	if err != nil {
		return err
	}
	s.keeper.schedules.Lock()
	defer s.keeper.schedules.Unlock()
	if err := s.store.DeleteSchedule(ctx, schedule.ID); err != nil {
		return err
	}
	s.changedBackups("schedule deleted")
	s.monitor.wake()
	return nil
}

// RunSchedule makes the backups of a schedule now.
func (s *Service) RunSchedule(ctx context.Context, name string) (int, error) {
	schedule, err := s.schedule(ctx, name)
	if err != nil {
		return 0, err
	}
	s.keeper.schedules.Lock()
	defer s.keeper.schedules.Unlock()
	n, err := s.keeper.enqueue(ctx, schedule.Schedule, time.Time{})
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, invalid("this schedule has nothing to save now")
	}
	s.keeper.wake()
	return n, nil
}

// lastRun gives the last time that a schedule should have run, and nextRun the next
// one. The day and the time are those of the node.
func lastRun(c store.ScheduleConfig, now time.Time) time.Time { return runAround(c, now, -1) }
func nextRun(c store.ScheduleConfig, now time.Time) time.Time { return runAround(c, now, 1) }

func runAround(c store.ScheduleConfig, now time.Time, direction int) time.Time {
	return timeAround(store.Timing{Minute: c.Minute, Days: c.Days}, now, direction)
}

// timeAround gives the time that comes just before now, or just after.
func timeAround(t store.Timing, now time.Time, direction int) time.Time {
	now = now.In(time.Local) //nolint:gosmopolitan // that is what people mean
	minutes := []int{t.Minute}
	for t.Every > 0 && minutes[len(minutes)-1]+t.Every < minutesADay {
		minutes = append(minutes, minutes[len(minutes)-1]+t.Every)
	}
	if direction < 0 {
		slices.Reverse(minutes)
	}
	for n := 0; n <= 7; n++ {
		for _, minute := range minutes {
			at := time.Date(now.Year(), now.Month(), now.Day()+n*direction, minute/60, minute%60, 0, 0, now.Location())
			if len(t.Days) > 0 && !slices.Contains(t.Days, at.Weekday()) {
				continue
			}
			if direction < 0 && !at.After(now) || direction > 0 && at.After(now) {
				return at.UTC()
			}
		}
	}
	return time.Time{}
}
