package agent

import (
	"context"
	"errors"
	"fmt"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func (l *Local) snapshotter(target instance.Managed) (driver.Snapshotter, error) {
	if target.Parent().ID() != "" {
		return nil, instance.Errorf(instance.CodeInvalid, "%q runs inside another instance: make a snapshot of that one", target.Name())
	}
	d, err := l.driver(target.Kind())
	if err != nil {
		return nil, err
	}
	s, ok := d.(driver.Snapshotter)
	if !ok {
		return nil, instance.Errorf(instance.CodeInvalid, "only VMs have snapshots: make a backup of %q instead", target.Name())
	}
	return s, nil
}

// CheckSnapshot implements Agent.
func (l *Local) CheckSnapshot(ctx context.Context, target instance.Managed) error {
	s, err := l.snapshotter(target)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	return s.CheckSnapshot(ctx, target)
}

// CheckDropSnapshot implements Agent.
func (l *Local) CheckDropSnapshot(ctx context.Context, target instance.Managed, id string) error {
	s, err := l.snapshotter(target)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	return s.CheckDropSnapshot(ctx, target, id)
}

// Snapshots implements Agent.
func (l *Local) Snapshots(ctx context.Context, target instance.Managed) ([]instance.Snapshotted, error) {
	s, err := l.snapshotter(target)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	return s.Snapshots(ctx, target)
}

// takeSnapshot leaves none behind when it fails: nobody would know it.
func takeSnapshot(ctx context.Context, s driver.Snapshotter, target instance.Managed, id string) error {
	err := s.Snapshot(ctx, target, id)
	if err == nil || errors.Is(ctx.Err(), context.Canceled) { // when the server stops, it tries again later
		return err
	}
	clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), readTimeout)
	defer cancel()
	return errors.Join(err, s.DropSnapshot(clean, target, id))
}

func (l *Local) snapshot(ctx context.Context, d driver.Driver, o Order, change driver.Change) error {
	s, err := l.snapshotter(o.Target)
	if err != nil {
		return err
	}
	switch {
	case o.Snapshot == "":
		return errors.New("no snapshot was given")
	case o.Action == instance.Snapshot:
		return takeSnapshot(ctx, s, o.Target, o.Snapshot)
	case o.Action == instance.DropSnapshot:
		return s.DropSnapshot(ctx, o.Target, o.Snapshot)
	}

	defer l.proxy.Resume(o.Target.ID())
	if o.Drain > 0 {
		l.proxy.Drain(ctx, o.Target.ID(), o.Drain)
	}
	// Whatever happens next, it runs again, on the disks that it then has.
	restart := func(err error) error {
		if !o.Running || ctx.Err() != nil {
			return err
		}
		return errors.Join(err, d.Start(ctx, o.Target))
	}
	if err := d.Stop(ctx, o.Target, o.StopTimeout); err != nil {
		return restart(err)
	}
	if o.SnapshotFirst != "" {
		if err := takeSnapshot(ctx, s, o.Target, o.SnapshotFirst); err != nil {
			return restart(fmt.Errorf("nothing was changed, since what is there could not be kept first: %w", err))
		}
	}
	if err := s.Revert(ctx, o.Target, o.Snapshot); err != nil {
		return restart(err)
	}
	// The engine also went back to the settings of that time. Some are kept.
	change.Force, change.Restart = true, false
	return restart(d.Change(ctx, o.Target, change))
}
