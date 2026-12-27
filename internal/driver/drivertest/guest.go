package drivertest

import (
	"context"
	"io"
	"slices"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/job/jobtest"
)

// OnScript does the work of the scripts that run in the VMs, by name.
func (f *Fake) OnScript(do func(vm string, s jobtest.Script) (string, int)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.scripting = do
}

// Scripts returns those that ran, with the name of their VM first.
func (f *Fake) Scripts() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.scripts)
}

// Port implements driver.Guest.
func (f *Fake) Port(_ context.Context, m instance.Managed, _ string) (io.ReadWriteCloser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o := f.find(m)
	if o == nil {
		return nil, instance.Errorf(instance.CodeNotFound, "%s no longer exists", m.Name())
	}
	if o.State != instance.Running {
		return nil, instance.Errorf(instance.CodeInvalid, "%q is not running", m.Name())
	}
	g := f.guests[m.ID()]
	if g == nil {
		g = &jobtest.Guest{Run: func(s jobtest.Script) (string, int) {
			f.mu.Lock()
			do := f.scripting
			f.scripts = append(f.scripts, m.Name()+" "+s.File)
			f.mu.Unlock()
			if do == nil {
				return "", 0
			}
			return do(m.Name(), s)
		}}
		f.guests[m.ID()] = g
	}
	return g.Open(), nil
}
