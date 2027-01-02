package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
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

// Vault is a destination, with the key of its backups.
type Vault struct {
	backup.Place

	ID  string `json:"id"` // what the place must say
	Key string `json:"key"`
}

func (v Vault) open(ctx context.Context) (backup.Destination, backup.Key, error) {
	key, err := backup.ParseKey(v.Key)
	if err != nil {
		return backup.Destination{}, key, err
	}
	at, err := backup.At(ctx, v.Place, v.ID)
	return at, key, err
}

// Archive is a backup in a destination.
type Archive struct {
	Vault Vault  `json:"vault"`
	Owner string `json:"owner"` // the ID of the instance
	ID    string `json:"id"`
}

func (a Archive) open(ctx context.Context) (*backup.Archive, error) {
	at, key, err := a.Vault.open(ctx)
	if err != nil {
		return nil, err
	}
	return at.Open(ctx, a.Owner, a.ID, key)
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

// Room is what is left in a destination. An S3 storage does not tell it.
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
func (l *Local) PrepareVault(ctx context.Context, place backup.Place, id string, known bool) (backup.Place, string, error) {
	return backup.Prepare(ctx, place, id, known)
}

// VaultRoom implements Agent.
func (l *Local) VaultRoom(ctx context.Context, v Vault) (Room, error) {
	if _, err := backup.At(ctx, v.Place, v.ID); err != nil || v.Far() {
		return Room{}, err
	}
	fs, err := l.Machine.Holding(v.Path)
	if errors.Is(err, host.ErrUnsupported) {
		return Room{}, nil
	}
	return Room{Mount: fs.Mount, Free: fs.Capacity - fs.Used, Capacity: fs.Capacity}, err
}

// checkRoom refuses to fill the disk that holds a directory.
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

// guard stops what is written to a place before its disk is full. An S3 storage says
// itself when it is.
func (l *Local) guard(place backup.Place) func(io.Writer) io.Writer {
	return func(to io.Writer) io.Writer {
		if place.Far() {
			return to
		}
		return &roomy{to: to, check: func() error { return l.checkRoom(place.Path) }}
	}
}

func (l *Local) checkPlace(place backup.Place) error {
	if place.Far() {
		return nil
	}
	return l.checkRoom(place.Path)
}

// transfer makes a directory of the node for a backup on its way.
func (l *Local) transfer() (dir string, done func(), err error) {
	if l.Transfers != "" {
		if err := os.MkdirAll(l.Transfers, 0o700); err != nil {
			return "", nil, err
		}
	}
	dir, err = os.MkdirTemp(l.Transfers, "backup-")
	return dir, func() {
		if err := os.RemoveAll(dir); err != nil {
			l.log.Warn("cannot delete what is left of a transfer", "directory", dir, "error", err)
		}
	}, err
}

// Backup implements Agent.
func (l *Local) Backup(ctx context.Context, o BackupOrder, progress func(bytes int64)) (backup.Manifest, error) {
	var none backup.Manifest
	s, _, err := l.saver(o.Target)
	if err != nil {
		return none, err
	}
	at, key, err := o.Vault.open(ctx)
	if err != nil {
		return none, err
	}
	if o.Again { // it may have ended just before the server stopped
		if a, err := at.Open(ctx, o.Target.ID(), o.ID, key); err == nil {
			_, err := s.Save(ctx, o.Target, driver.Saving{ID: o.ID, Spec: o.Spec, Mode: o.Mode, Again: true, Running: o.Running, Timeout: o.StopTimeout})
			return a.Manifest, err
		}
	}
	// A container waits while its data are read, and a network may be slow: they stay on
	// the node until it runs again.
	if !o.Vault.Far() || o.Target.Kind() != instance.Container || o.Mode == instance.LiveMode {
		return l.saveTo(ctx, s, o, at, o.Vault.Place, key, progress)
	}
	dir, done, err := l.transfer()
	if err != nil {
		return none, err
	}
	defer done()
	near := backup.Temporary(dir)
	if _, err := l.saveTo(ctx, s, o, near, backup.Place{Path: dir}, key, progress); err != nil {
		if l.checkRoom(dir) != nil {
			err = fmt.Errorf("%w. It has to stay on this node until it is sent: with the mode live, it leaves at once", err)
		}
		return none, err
	}
	a, err := near.Open(ctx, o.Target.ID(), o.ID, key)
	if err != nil {
		return none, err
	}
	return l.send(ctx, a, at, o.Vault.Place, o.ID, progress)
}

// saveTo reads an instance into a destination.
func (l *Local) saveTo(
	ctx context.Context, s driver.Saver, o BackupOrder, at backup.Destination, place backup.Place, key backup.Key, progress func(int64),
) (backup.Manifest, error) {
	var none backup.Manifest
	if err := l.checkPlace(place); err != nil {
		return none, err
	}
	w, err := at.Begin(ctx, o.Target.ID(), o.ID, key)
	if err != nil {
		return none, err
	}
	if o.Mode == instance.StopMode && o.Target.Kind() == instance.Container && o.Drain > 0 {
		l.proxy.Drain(ctx, o.Target.ID(), o.Drain)
		defer l.proxy.Resume(o.Target.ID())
	}
	guard := l.guard(place)
	stop := follow(ctx, w.Written, progress)
	put := func(part backup.Part, fill func(io.Writer) error) error {
		return w.Put(ctx, part, func(to io.Writer) error { return fill(guard(to)) })
	}
	list := l.newList(o, key)
	defer list.close()
	putVolume := func(part backup.Part, fill func(io.Writer) error) error {
		if part.Kind == backup.Volume {
			fill = list.follow(part, fill)
		}
		return put(part, fill)
	}
	var exported *backup.Exported
	var saved driver.Saved
	exports := o.Spec.Exports() && o.Target.Kind() == instance.Container
	if exports && o.Running { // before anything stops
		if o.Again { // an earlier attempt may have left it paused, or stopped
			_, err = s.Save(ctx, o.Target, driver.Saving{ID: o.ID, Spec: o.Spec, Mode: o.Mode, Again: true, Running: true, Timeout: o.StopTimeout})
		}
		if err == nil {
			exported, err = l.export(ctx, o, put)
		}
	}
	if err == nil {
		saved, err = s.Save(ctx, o.Target, driver.Saving{
			ID: o.ID, Spec: o.Spec, Mode: o.Mode, Again: o.Again, Running: o.Running, Timeout: o.StopTimeout, Put: putVolume,
		})
	}
	if err == nil {
		err = list.keep(put)
	}
	switch {
	case exported != nil && exported.Error != "":
		saved.Warnings = append(saved.Warnings, "the export failed: "+exported.Error)
	case exported != nil && exported.NoUsers != "":
		saved.Warnings = append(saved.Warnings, "the export does not have the users of the database: "+exported.NoUsers)
	case exports && exported == nil:
		saved.Warnings = append(saved.Warnings, "there is no export: "+o.Target.Name()+" was stopped")
	}
	stop()
	var m backup.Manifest
	if err == nil {
		m, err = w.Finish(ctx, backup.Manifest{
			ID: o.ID, CreatedAt: o.CreatedAt, Version: o.Version, InstanceID: o.Target.ID(), Name: o.Target.Name(), Kind: o.Target.Kind(), Group: o.Group,
			Spec: o.Spec, Consistency: saved.Consistency, Warnings: saved.Warnings, Export: exported,
		})
	}
	if err != nil {
		return none, errors.Join(err, w.Abandon(ctx))
	}
	return m, nil
}

// send copies a backup to another place, and tells how far it went.
func (l *Local) send(ctx context.Context, a *backup.Archive, to backup.Destination, place backup.Place, id string, progress func(int64)) (backup.Manifest, error) {
	if err := l.checkPlace(place); err != nil {
		return backup.Manifest{}, err
	}
	stop := func() {}
	m, err := a.CopyTo(ctx, to, backup.Copying{ID: id, Through: l.guard(place), Began: func(written func() int64) { stop = follow(ctx, written, progress) }})
	stop()
	return m, err
}

// CopyArchive implements Agent.
func (l *Local) CopyArchive(ctx context.Context, from Archive, to Vault, id string, progress func(bytes int64)) (backup.Manifest, error) {
	at, key, err := to.open(ctx)
	if err != nil {
		return backup.Manifest{}, err
	}
	if a, err := at.Open(ctx, from.Owner, id, key); err == nil { // it ended just before the server stopped
		return a.Manifest, nil
	}
	a, err := from.open(ctx)
	if err != nil {
		return backup.Manifest{}, fmt.Errorf("%w: %w", backup.ErrSource, err)
	}
	return l.send(ctx, a, at, to.Place, id, progress)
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
	at, key, err := v.open(ctx)
	if err != nil {
		return m, err
	}
	if err := l.checkPlace(v.Place); err != nil {
		return m, err
	}
	w, err := at.Begin(ctx, backup.StateOwner, m.ID, key)
	if err != nil {
		return m, err
	}
	if err = w.Put(ctx, backup.Part{Kind: backup.State}, fill); err == nil {
		m, err = w.Finish(ctx, m)
	}
	if err != nil {
		return m, errors.Join(err, w.Abandon(ctx))
	}
	return m, nil
}

// Archives implements Agent.
func (l *Local) Archives(ctx context.Context, v Vault) ([]backup.Manifest, int, error) {
	at, key, err := v.open(ctx)
	if err != nil {
		return nil, 0, err
	}
	return at.List(ctx, key)
}

// ReadArchive implements Agent.
func (l *Local) ReadArchive(ctx context.Context, a Archive) (backup.Manifest, error) {
	opened, err := a.open(ctx)
	if err != nil {
		return backup.Manifest{}, err
	}
	return opened.Manifest, nil
}

// VerifyArchive implements Agent.
func (l *Local) VerifyArchive(ctx context.Context, a Archive) error {
	opened, err := a.open(ctx)
	if err != nil {
		return err
	}
	return opened.Verify(ctx, nil)
}

// DeleteArchive implements Agent.
func (l *Local) DeleteArchive(ctx context.Context, a Archive) error {
	at, _, err := a.Vault.open(ctx)
	if err != nil {
		return err
	}
	return at.Delete(ctx, a.Owner, a.ID)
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
	a, err := o.Archive.open(ctx)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	if o.File != "" {
		return l.checkPlacing(ctx, a, o)
	}
	return s.CheckLoad(ctx, o.Target, loading(ctx, a, o))
}

// fetch reads a backup to its end, and keeps the one of an S3 storage on the node when
// there is room: the network may fail when it is too late to go back.
func (l *Local) fetch(ctx context.Context, from Archive) (*backup.Archive, func(), error) {
	a, err := from.open(ctx)
	if err != nil {
		return nil, nil, err
	}
	if !from.Vault.Far() {
		return a, func() {}, a.Verify(ctx, nil)
	}
	dir, done, err := l.transfer()
	if err != nil {
		return nil, nil, err
	}
	fs, err := l.Machine.Holding(dir)
	if err != nil && !errors.Is(err, host.ErrUnsupported) {
		done()
		return nil, nil, err
	}
	if err == nil && fs.Capacity-fs.Used < a.Stored()+spareRoom {
		done()
		return a, func() {}, a.Verify(ctx, nil)
	}
	near := backup.Temporary(dir)
	key, err := backup.ParseKey(from.Vault.Key)
	if err == nil {
		_, err = l.send(ctx, a, near, backup.Place{Path: dir}, from.ID, nil)
	}
	if err == nil {
		a, err = near.Open(ctx, from.Owner, from.ID, key)
	}
	if err != nil {
		done()
		return nil, nil, err
	}
	return a, done, nil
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
	a, done, err := l.fetch(ctx, *o.Archive)
	if err != nil {
		return err
	}
	defer done()
	load := loading(ctx, a, o)
	switch {
	case o.Export:
		return l.loadExport(ctx, s, d, a, o)
	case o.File != "":
		return l.placeFiles(ctx, a, o)
	}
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
		if err := l.saveBefore(ctx, o, instance.StopMode); err != nil {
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
func (l *Local) saveBefore(ctx context.Context, o Order, mode instance.BackupMode) error {
	_, err := o.Safety.open(ctx)
	if err == nil {
		return nil
	}
	if instance.CodeOf(err) != instance.CodeNotFound {
		return err
	}
	_, err = l.Backup(ctx, BackupOrder{
		ID: o.Safety.ID, Vault: o.Safety.Vault, Target: o.Target, Group: o.Group, Spec: o.Before, Mode: mode, Again: true, Running: o.Running && mode == instance.PauseMode,
		StopTimeout: o.StopTimeout, CreatedAt: time.Now().UTC().Truncate(time.Millisecond),
	}, nil)
	return err
}

// putBack undoes a restore that failed after it had begun to replace the data.
func (l *Local) putBack(ctx context.Context, s driver.Saver, o Order) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), putBackFor)
	defer cancel()
	a, err := o.Safety.open(ctx)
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
