package drivertest

import (
	"context"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// SetAdoptable changes what Examine tells of an instance, by name.
func (f *Fake) SetAdoptable(name string, change func(*instance.Adoptable)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.adoptable[name] = change
}

// Examine implements driver.Driver.
func (f *Fake) Examine(_ context.Context, engineID string) (instance.Adoptable, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o := f.instances[engineID]
	if o == nil {
		return instance.Adoptable{}, instance.Errorf(instance.CodeNotFound, "%s no longer exists", engineID)
	}
	out := instance.Adoptable{
		Kind: f.kind, Spec: instance.Spec{Image: o.Image, VCPU: o.VCPU, Memory: o.Memory}, Project: o.Project,
		Origin: instance.Origin{EngineID: engineID, Name: o.Name, Running: o.State == instance.Running},
	}
	switch {
	case o.Marker != nil:
		out.ID = o.Marker.ID
	case f.kind == instance.VM:
		out.ID, out.Pause = engineID, time.Minute
	default:
		out.Recreated, out.Pause = true, 10*time.Second
	}
	if change := f.adoptable[o.Name]; change != nil {
		change(&out)
	}
	return out, f.down
}

// Adopt implements driver.Driver.
func (f *Fake) Adopt(ctx context.Context, m instance.Managed, a driver.Adoption) error {
	if err := f.begin(ctx, instance.Adopt, m); err != nil {
		return err
	}
	defer f.emit(m.Name(), "create")
	f.mu.Lock()
	defer f.mu.Unlock()
	marker := m.Marker()
	old := f.instances[a.Origin.EngineID]
	if old == nil {
		return instance.Errorf(instance.CodeNotFound, "%s no longer exists", a.Origin.Name)
	}
	if f.kind == instance.VM || old.Marker != nil {
		old.Name, old.Marker = m.Name(), &marker
		return nil
	}
	if f.find(m) == nil {
		created := *old
		created.EngineID, created.Name, created.Marker, created.Project = "e-"+m.ID(), m.Name(), &marker, ""
		f.instances[created.EngineID] = &created
		for _, holder := range f.instances {
			if a.Spec.ShareNetwork != "" && holder.Name == a.Spec.ShareNetwork {
				created.NetworkOf = holder.EngineID
			}
		}
		old.Name, old.State = m.Name()+"-vf-old", instance.Stopped
	}
	return nil
}

// Settle implements driver.Driver.
func (f *Fake) Settle(ctx context.Context, m instance.Managed, a driver.Adoption) error {
	if err := f.begin(ctx, instance.Settle, m); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if old := f.instances[a.Origin.EngineID]; old != nil && old.Marker == nil {
		delete(f.instances, a.Origin.EngineID)
	}
	return nil
}

// Release implements driver.Driver.
func (f *Fake) Release(ctx context.Context, m instance.Managed, a driver.Adoption) error {
	if err := f.begin(ctx, instance.Release, m); err != nil {
		return err
	}
	defer f.emit(a.Origin.Name, "start")
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.instances[a.Origin.EngineID] == nil {
		if f.find(m) == nil {
			return nil
		}
		return instance.ErrStays
	}
	if o := f.find(m); o != nil && o.EngineID != a.Origin.EngineID {
		delete(f.instances, o.EngineID)
	}
	old := f.instances[a.Origin.EngineID]
	old.Name, old.Marker, old.State = a.Origin.Name, nil, instance.Stopped
	if a.Origin.Running {
		old.State = instance.Running
	}
	return nil
}
