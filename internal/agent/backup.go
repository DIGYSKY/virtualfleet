package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/host"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	// spareRoom is what a backup leaves on the disk where it goes: it may be the one
	// of the system.
	spareRoom  = 1 << 30
	roomEvery  = 256 << 20 // bytes between two looks at it
	putBackFor = 24 * time.Hour
)

// Vault is a destination of the node, with the key of its backups.
type Vault struct {
	Path string `json:"path"`
	ID   string `json:"id"` // what the directory must say
	Key  string `json:"key"`
}

func (v Vault) open() (backup.Destination, backup.Key, error) {
	key, err := backup.ParseKey(v.Key)
	if err != nil {
		return backup.Destination{}, key, err
	}
	at, err := backup.At(v.Path, v.ID)
	return at, key, err
}

// Archive is a backup in a destination.
type Archive struct {
	Vault Vault  `json:"vault"`
	Owner string `json:"owner"` // the ID of the instance
	ID    string `json:"id"`
}

func (a Archive) open() (*backup.Archive, error) {
	at, key, err := a.Vault.open()
	if err != nil {
		return nil, err
	}
	return at.Open(a.Owner, a.ID, key)
}

// BackupOrder asks for a backup of one instance.
type BackupOrder struct {
	ID          string              `json:"id"`
	Vault       Vault               `json:"vault"`
	Target      instance.Managed    `json:"target"`
	Group       string              `json:"group"`
	Spec        instance.Spec       `json:"spec"`
	Mode        instance.BackupMode `json:"mode"`
	Again       bool                `json:"again"`   // the server stopped during an earlier attempt
	Running     bool                `json:"running"` // whether it must run
	StopTimeout time.Duration       `json:"stop_timeout"`
	Drain       time.Duration       `json:"drain"`
	Version     string              `json:"version"`
	CreatedAt   time.Time           `json:"created_at"`
}

// Room is what is left in a destination.
type Room struct {
	Mount    string `json:"mount"`
	Free     int64  `json:"free"`
	Capacity int64  `json:"capacity"`
}

func (l *Local) saver(target instance.Managed) (driver.Saver, driver.Driver, error) {
	if target.Parent().ID() != "" {
		return nil, nil, instance.Errorf(instance.CodeInvalid, "%q runs inside another instance: save that one", target.Name())
	}
	d, err := l.driver(target.Kind())
	if err != nil {
		return nil, nil, err
	}
	s, ok := d.(driver.Saver)
	if !ok {
		return nil, nil, instance.Errorf(instance.CodeInvalid, "this node cannot save instances of type %s", target.Kind())
	}
	return s, d, nil
}

// PrepareVault implements Agent.
func (l *Local) PrepareVault(_ context.Context, path, id string) (string, error) {
	return backup.Prepare(path, id)
}

// VaultRoom implements Agent.
func (l *Local) VaultRoom(_ context.Context, v Vault) (Room, error) {
	if _, err := backup.At(v.Path, v.ID); err != nil {
		return Room{}, err
	}
	fs, err := l.Machine.Holding(v.Path)
	if errors.Is(err, host.ErrUnsupported) {
		return Room{}, nil
	}
	return Room{Mount: fs.Mount, Free: fs.Capacity - fs.Used, Capacity: fs.Capacity}, err
}

// checkRoom refuses to fill the disk of a destination.
func (l *Local) checkRoom(path string) error {
	fs, err := l.Machine.Holding(path)
	if errors.Is(err, host.ErrUnsupported) {
		return nil
	}
	if err != nil {
		return err
	}
	if free := fs.Capacity - fs.Used; free < spareRoom {
		return instance.Errorf(instance.CodeInvalid, "%s has %d MiB left: the backup stops before it is full", fs.Mount, free>>20)
	}
	return nil
}

// roomy looks at what is left while a backup goes on.
type roomy struct {
	to    io.Writer
	check func() error
	since int64
}

func (r *roomy) Write(p []byte) (int, error) {
	if r.since += int64(len(p)); r.since >= roomEvery {
		r.since = 0
		if err := r.check(); err != nil {
			return 0, err
		}
	}
	return r.to.Write(p)
}

// Backup implements Agent.
func (l *Local) Backup(ctx context.Context, o BackupOrder, progress func(bytes int64)) (backup.Manifest, error) {
	var none backup.Manifest
	s, _, err := l.saver(o.Target)
	if err != nil {
		return none, err
	}
	at, key, err := o.Vault.open()
	if err != nil {
		return none, err
	}
	if o.Again { // it may have ended just before the server stopped
		if a, err := at.Open(o.Target.ID(), o.ID, key); err == nil {
			_, err := s.Save(ctx, o.Target, driver.Saving{ID: o.ID, Spec: o.Spec, Mode: o.Mode, Again: true, Running: o.Running, Timeout: o.StopTimeout})
			return a.Manifest, err
		}
	}
	if err := l.checkRoom(o.Vault.Path); err != nil {
		return none, err
	}
	w, err := at.Begin(o.Target.ID(), o.ID, key)
	if err != nil {
		return none, err
	}
	if o.Mode == instance.StopMode && o.Target.Kind() == instance.Container && o.Drain > 0 {
		l.proxy.Drain(ctx, o.Target.ID(), o.Drain)
		defer l.proxy.Resume(o.Target.ID())
	}
	stop := follow(ctx, w.Written, progress)
	saved, err := s.Save(ctx, o.Target, driver.Saving{
		ID: o.ID, Spec: o.Spec, Mode: o.Mode, Again: o.Again, Running: o.Running, Timeout: o.StopTimeout,
		Put: func(part backup.Part, fill func(io.Writer) error) error {
			return w.Put(ctx, part, func(to io.Writer) error {
				return fill(&roomy{to: to, check: func() error { return l.checkRoom(o.Vault.Path) }})
			})
		},
	})
	stop()
	var m backup.Manifest
	if err == nil {
		m, err = w.Finish(backup.Manifest{
			ID: o.ID, CreatedAt: o.CreatedAt, Version: o.Version, InstanceID: o.Target.ID(), Name: o.Target.Name(), Kind: o.Target.Kind(), Group: o.Group,
			Spec: o.Spec, Consistency: saved.Consistency, Warnings: saved.Warnings,
		})
	}
	if err != nil {
		return none, errors.Join(err, w.Abandon())
	}
	return m, nil
}

// follow tells every second how far something went.
func follow(ctx context.Context, read func() int64, tell func(int64)) (stop func()) {
	if tell == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
				tell(read())
			}
		}
	}()
	return func() { cancel(); <-done }
}

// StoreState implements Agent.
func (l *Local) StoreState(ctx context.Context, v Vault, m backup.Manifest, fill func(io.Writer) error) (backup.Manifest, error) {
	at, key, err := v.open()
	if err != nil {
		return m, err
	}
	if err := l.checkRoom(v.Path); err != nil {
		return m, err
	}
	w, err := at.Begin(backup.StateOwner, m.ID, key)
	if err != nil {
		return m, err
	}
	if err = w.Put(ctx, backup.Part{Kind: backup.State}, fill); err == nil {
		m, err = w.Finish(m)
	}
	if err != nil {
		return m, errors.Join(err, w.Abandon())
	}
	return m, nil
}

// Archives implements Agent.
func (l *Local) Archives(ctx context.Context, v Vault) ([]backup.Manifest, int, error) {
	at, key, err := v.open()
	if err != nil {
		return nil, 0, err
	}
	return at.List(ctx, key)
}

// ReadArchive implements Agent.
func (l *Local) ReadArchive(_ context.Context, a Archive) (backup.Manifest, error) {
	opened, err := a.open()
	if err != nil {
		return backup.Manifest{}, err
	}
	return opened.Manifest, nil
}

// VerifyArchive implements Agent.
func (l *Local) VerifyArchive(ctx context.Context, a Archive) error {
	opened, err := a.open()
	if err != nil {
		return err
	}
	return opened.Verify(ctx, nil)
}

// DeleteArchive implements Agent.
func (l *Local) DeleteArchive(_ context.Context, a Archive) error {
	at, _, err := a.Vault.open()
	if err != nil {
		return err
	}
	return at.Delete(a.Owner, a.ID)
}

// loading prepares what a driver needs to read a backup.
func loading(ctx context.Context, a *backup.Archive, o Order) driver.Loading {
	return driver.Loading{
		ID: o.ID, Before: o.Before, After: o.Spec, Fresh: o.Action == instance.Create, Running: o.Running, Parts: a.Parts, Names: o.Renamed,
		Open: func(p backup.Part) (io.ReadCloser, error) { return a.Part(ctx, p) },
	}
}

// CheckRecover implements Agent.
func (l *Local) CheckRecover(ctx context.Context, o Order) error {
	s, _, err := l.saver(o.Target)
	if err != nil {
		return err
	}
	if o.Archive == nil {
		return errors.New("no backup was given")
	}
	a, err := o.Archive.open()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	return s.CheckLoad(ctx, o.Target, loading(ctx, a, o))
}

// recover gives the data of a backup to an instance: a new one, or the one that they
// come from. Before anything is lost, the backup has been read to its end, and what
// the instance holds has been saved too.
func (l *Local) recover(ctx context.Context, o Order) error {
	s, d, err := l.saver(o.Target)
	if err != nil {
		return err
	}
	if o.Archive == nil {
		return errors.New("no backup was given")
	}
	a, err := o.Archive.open()
	if err != nil {
		return err
	}
	if err := a.Verify(ctx, nil); err != nil {
		return err
	}
	load := loading(ctx, a, o)
	if err := s.CheckLoad(ctx, o.Target, load); err != nil {
		return err
	}
	if load.Fresh {
		return s.Load(ctx, o.Target, load)
	}

	if o.Drain > 0 {
		l.proxy.Drain(ctx, o.Target.ID(), o.Drain)
	}
	defer l.proxy.Resume(o.Target.ID())
	restart := func(err error) error {
		if !o.Running || ctx.Err() != nil { // or the next attempt goes on from there
			return err
		}
		return errors.Join(err, d.Start(ctx, o.Target))
	}
	err = d.Stop(ctx, o.Target, o.StopTimeout)
	gone := instance.CodeOf(err) == instance.CodeNotFound
	if err != nil && !gone {
		return restart(err)
	}
	if o.Safety != nil && !gone {
		if err := l.saveBefore(ctx, o); err != nil {
			return restart(fmt.Errorf("nothing was replaced, since what is there could not be saved first: %w", err))
		}
	}
	err = s.Load(ctx, o.Target, load)
	if err == nil || ctx.Err() != nil {
		return err
	}
	if !errors.Is(err, driver.ErrDamaged) {
		return restart(err)
	}
	if o.Safety == nil {
		return fmt.Errorf("%w. Restore it again, or restore another backup", err)
	}
	return errors.Join(err, l.putBack(ctx, s, o))
}

// saveBefore keeps what an instance holds before a restore. One that was made by an
// attempt that was interrupted is better: the instance may already have lost
// something.
func (l *Local) saveBefore(ctx context.Context, o Order) error {
	_, err := o.Safety.open()
	if err == nil {
		return nil
	}
	if instance.CodeOf(err) != instance.CodeNotFound {
		return err
	}
	_, err = l.Backup(ctx, BackupOrder{
		ID: o.Safety.ID, Vault: o.Safety.Vault, Target: o.Target, Group: o.Group, Spec: o.Before, Mode: instance.StopMode, Again: true,
		StopTimeout: o.StopTimeout, CreatedAt: time.Now().UTC().Truncate(time.Millisecond),
	}, nil)
	return err
}

// putBack undoes a restore that failed after it had begun to replace the data.
func (l *Local) putBack(ctx context.Context, s driver.Saver, o Order) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), putBackFor)
	defer cancel()
	a, err := o.Safety.open()
	if err == nil {
		back := loading(ctx, a, o)
		back.Before, back.After, back.Names = o.Before, o.Before, nil
		err = s.Load(ctx, o.Target, back)
	}
	if err != nil {
		return fmt.Errorf("and what was there could not be put back: %w. It is in the backup %s", err, o.Safety.ID)
	}
	return errors.New("what was there has been put back")
}
