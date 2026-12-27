package drivertest

import (
	"context"
	"slices"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

var _ driver.Snapshotter = VMs{}

// VMs is a Fake whose instances have snapshots, like those of libvirt.
type VMs struct{ *Fake }

type keptState struct {
	instance.Snapshotted
	data string
}

// CheckSnapshot implements driver.Snapshotter.
func (f VMs) CheckSnapshot(_ context.Context, m instance.Managed) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.find(m) == nil {
		return instance.Errorf(instance.CodeNotFound, "%s no longer exists", m.Name())
	}
	return f.fail["check-snapshot"]
}

// Snapshot implements driver.Snapshotter.
func (f VMs) Snapshot(ctx context.Context, m instance.Managed, id string) error {
	if err := f.begin(ctx, instance.Snapshot, m); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.keptAt(m, id) >= 0 {
		return nil
	}
	is := instance.Snapshotted{ID: id, Parent: f.now[m.ID()], Off: f.find(m).State != instance.Running}
	f.kept[m.ID()] = append(f.kept[m.ID()], keptState{is, f.data[m.Name()]})
	f.now[m.ID()] = id
	return nil
}

func (f VMs) keptAt(m instance.Managed, id string) int {
	return slices.IndexFunc(f.kept[m.ID()], func(k keptState) bool { return k.ID == id })
}

// Snapshots implements driver.Snapshotter.
func (f VMs) Snapshots(_ context.Context, m instance.Managed) ([]instance.Snapshotted, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.fail["snapshots"]; err != nil {
		return nil, err
	}
	var out []instance.Snapshotted
	for _, k := range f.kept[m.ID()] {
		k.Current = k.ID == f.now[m.ID()]
		out = append(out, k.Snapshotted)
	}
	return out, nil
}

// Revert implements driver.Snapshotter.
func (f VMs) Revert(ctx context.Context, m instance.Managed, id string) error {
	if err := f.begin(ctx, instance.Revert, m); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	i := f.keptAt(m, id)
	if i < 0 {
		return instance.Errorf(instance.CodeNotFound, "no such snapshot")
	}
	if f.find(m).State == instance.Running {
		return instance.Errorf(instance.CodeRestart, "%s runs", m.Name())
	}
	f.data[m.Name()], f.now[m.ID()] = f.kept[m.ID()][i].data, id
	return nil
}

// CheckDropSnapshot implements driver.Snapshotter.
func (f VMs) CheckDropSnapshot(context.Context, instance.Managed, string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.fail["check-drop-snapshot"]
}

// DropSnapshot implements driver.Snapshotter.
func (f VMs) DropSnapshot(ctx context.Context, m instance.Managed, id string) error {
	if err := f.begin(ctx, instance.DropSnapshot, m); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	i := f.keptAt(m, id)
	if i < 0 {
		return nil
	}
	list, parent := f.kept[m.ID()], f.kept[m.ID()][i].Parent
	after := 0
	for n := range list {
		if list[n].Parent == id {
			after++
			list[n].Parent = parent
		}
	}
	if f.now[m.ID()] == id {
		f.now[m.ID()] = parent
		after++
	}
	if after > 1 {
		return instance.Errorf(instance.CodeInvalid, "libvirt cannot merge this snapshot")
	}
	f.kept[m.ID()] = slices.Delete(list, i, i+1)
	return nil
}
