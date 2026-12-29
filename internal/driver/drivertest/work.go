package drivertest

import (
	"context"
	"maps"
	"slices"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

var _ driver.Worker = (*Fake)(nil)

// Command is one that ran in a container.
type Command struct {
	In   string // the name of the container, empty when it was made for the script
	Work driver.Work
	Args []string
	Env  map[string]string
	Say  func(line string)
}

// OnCommand does the work of the scripts that run in the containers.
func (f *Fake) OnCommand(do func(ctx context.Context, c Command) (int, error)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.commanding = do
}

func (f *Fake) command(ctx context.Context, c Command) (int, error) {
	f.mu.Lock()
	do, down := f.commanding, f.down
	f.mu.Unlock()
	if down != nil || do == nil {
		return 0, down
	}
	return do(ctx, c)
}

// Work implements driver.Worker.
func (f *Fake) Work(ctx context.Context, w driver.Work, log func(line string)) (int, error) {
	f.mu.Lock()
	if f.down == nil {
		if f.works == nil {
			f.works = map[string]bool{}
		}
		f.works[w.ID] = true
	}
	f.mu.Unlock()
	return f.command(ctx, Command{Work: w, Env: w.Env, Say: log})
}

// DropWork implements driver.Worker.
func (f *Fake) DropWork(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down == nil {
		delete(f.works, id)
	}
	return f.down
}

// Works implements driver.Worker.
func (f *Fake) Works(context.Context) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Sorted(maps.Keys(f.works)), f.down
}

// Exec implements driver.Worker.
func (f *Fake) Exec(ctx context.Context, m instance.Managed, command []string, env map[string]string, log func(line string)) (int, error) {
	f.mu.Lock()
	o := f.find(m)
	f.mu.Unlock()
	switch {
	case o == nil:
		return 0, instance.Errorf(instance.CodeNotFound, "%s no longer exists", m.Name())
	case o.State != instance.Running:
		return 0, instance.Errorf(instance.CodeInvalid, "%q is not running", m.Name())
	}
	return f.command(ctx, Command{In: m.Name(), Args: command, Env: env, Say: log})
}
