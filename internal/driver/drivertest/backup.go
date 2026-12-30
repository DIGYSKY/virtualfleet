package drivertest

import (
	"context"
	"errors"
	"io"
	"slices"

	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

var _ driver.Saver = (*Fake)(nil)

// Write changes what an instance holds.
func (f *Fake) Write(name, data string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.data[name] = data
}

// Data gives what an instance holds.
func (f *Fake) Data(name string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.data[name]
}

// FailLoad makes the next restores fail, after the data were lost if damaged says so.
func (f *Fake) FailLoad(times int, damaged bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.badLoads, f.damaged = times, damaged
}

func (f *Fake) part() backup.Part {
	if f.kind == instance.VM {
		return backup.Part{Kind: backup.Disk, Capacity: 1 << 30}
	}
	return backup.Part{Kind: backup.Volume, Name: "data", Path: "/data"}
}

// Saving says whether an instance is being read.
func (f *Fake) Saving() bool { return f.saving.Load() }

// Save implements driver.Saver.
func (f *Fake) Save(ctx context.Context, m instance.Managed, s driver.Saving) (driver.Saved, error) {
	if err := f.begin(ctx, instance.Backup, m); err != nil {
		return driver.Saved{}, err
	}
	if s.Put == nil {
		return driver.Saved{}, nil
	}
	f.mu.Lock()
	o, data := f.find(m), f.data[m.Name()]
	f.mu.Unlock()
	if o == nil {
		return driver.Saved{}, instance.Errorf(instance.CodeNotFound, "%s no longer exists", m.Name())
	}
	quality := backup.Crash
	if s.Mode == instance.StopMode || o.State != instance.Running {
		quality = backup.Clean
	}
	f.saving.Store(true)
	defer f.saving.Store(false)
	return driver.Saved{Consistency: quality}, s.Put(f.part(), func(to io.Writer) error {
		_, err := io.WriteString(to, data)
		return err
	})
}

// CheckLoad implements driver.Saver.
func (f *Fake) CheckLoad(_ context.Context, m instance.Managed, l driver.Loading) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.ContainsFunc(l.Parts, func(p backup.Part) bool { return p.Kind == f.part().Kind }) {
		return instance.Errorf(instance.CodeInvalid, "this backup has no data")
	}
	return errors.Join(m.Check(), f.fail["check"])
}

// Load implements driver.Saver.
func (f *Fake) Load(ctx context.Context, m instance.Managed, l driver.Loading) error {
	if l.Fresh {
		if err := f.Create(ctx, m, l.After); err != nil {
			return err
		}
	} else if err := f.begin(ctx, instance.Recover, m); err != nil {
		return err
	}
	in, err := l.Open(l.Parts[slices.IndexFunc(l.Parts, func(p backup.Part) bool { return p.Kind == f.part().Kind })])
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	data, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	f.mu.Lock()
	o := f.find(m)
	switch {
	case o != nil && o.State == instance.Running:
		err = instance.Errorf(instance.CodeRestart, "%s runs", m.Name())
	case f.badLoads > 0:
		f.badLoads--
		err = errors.New("this load fails")
		if f.damaged {
			delete(f.instances, o.EngineID)
			delete(f.data, m.Name())
			err = errors.Join(driver.ErrDamaged, err)
		}
	}
	f.mu.Unlock()
	if err != nil {
		return err
	}
	if o == nil {
		if err := f.Create(ctx, m, l.After); err != nil {
			return err
		}
	}
	f.mu.Lock()
	o = f.find(m)
	o.Image, o.VCPU, o.Memory, o.Settings = l.After.Image, l.After.VCPU, l.After.Memory, f.settings(l.After)
	f.data[m.Name()] = string(data)
	f.mu.Unlock()
	if !l.Running {
		return nil
	}
	return f.Start(ctx, m)
}
