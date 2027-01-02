package core

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	relinkCheck  = 30 * time.Second // in case an event was lost
	relinkSettle = 500 * time.Millisecond
)

// relinker gives their network back to the containers that use the one of another,
// when that one restarted without VirtualFleet: Docker leaves them with a network that
// no longer leads anywhere. It corrects no drift: what must not run stays stopped.
type relinker struct {
	service *Service
	look    func(context.Context) (view, error)
	log     *slog.Logger
	work    chan struct{}
	// done is the start of the other container that each instance was last restarted for:
	// once is enough, whatever became of it.
	done map[string]int64
}

// cut is a container that lost the network of another one.
type cut struct {
	action  instance.Action
	holder  string
	started int64 // when the other one did
}

func (r *relinker) run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := r.relink(ctx); err != nil && ctx.Err() == nil {
			r.log.Error("cannot look after the containers that share a network", "error", err)
		}
		waitFor(ctx, r.work, relinkCheck)
		waitFor(ctx, nil, relinkSettle) // events come in bursts
	}
}

func (r *relinker) relink(ctx context.Context) error {
	all, err := r.service.store.Instances(ctx)
	if err != nil || !slices.ContainsFunc(all, func(i store.Instance) bool { return i.Spec.ShareNetwork != "" }) {
		return err
	}
	before, _, err := r.lost(ctx)
	if err != nil || len(before) == 0 {
		return err
	}
	// The containers are not all seen at the same moment: one that was stopped just before
	// the other started can still look like it runs. Seen again, it no longer does.
	now, instances, err := r.lost(ctx)
	// Asked once the view is taken: what an update did must not be in it.
	if err != nil || r.service.Updating(ctx) {
		return err
	}
	for _, i := range instances {
		c, ok := now[i.ID]
		if !ok || before[i.ID] != c {
			continue
		}
		if err := r.service.checkNotCopied(ctx, i.ID, i.Name); err != nil {
			continue // the end of the copy wakes the relinker
		}
		step := store.Step{Operation: newOperation(ctx, *i.record, c.action, store.Params{}, time.Now().UTC().Truncate(time.Millisecond))}
		switch err := r.service.store.BeginAll(ctx, step); {
		case errors.Is(err, store.ErrBusy) || errors.Is(err, store.ErrAdopting) || errors.Is(err, store.ErrNotFound):
			continue
		case err != nil:
			return err
		}
		r.done[i.ID] = c.started
		r.log.Info("the container that holds the network of another one restarted", "instance", i.Name, "holder", c.holder, "action", c.action)
		r.service.recorded(step.Operation)
	}
	return nil
}

// lost lists the containers to give their network back to, by ID, and all the instances.
func (r *relinker) lost(ctx context.Context) (map[string]cut, []Instance, error) {
	v, err := r.look(ctx)
	if err != nil {
		return nil, nil, err
	}
	out := map[string]cut{}
	for _, i := range v.instances {
		holder, action := v.cutOff(i)
		if started := holder.StartedAt.UnixNano(); action != "" && r.done[i.ID] != started {
			out[i.ID] = cut{action, holder.Name, started}
		}
	}
	return out, v.instances, nil
}

// cutOff says what gives its network back to a container, if it lost it, and which
// container holds it. Docker only starts one while its holder runs: the one that started
// before its holder did still has the network of the previous run.
func (v view) cutOff(i Instance) (Instance, instance.Action) {
	if i.Ownership != Managed || i.changing || i.NetworkOf == "" {
		return Instance{}, ""
	}
	at := slices.IndexFunc(v.instances, func(h Instance) bool { return h.Parent == i.Parent && h.Kind == i.Kind && h.EngineID == i.NetworkOf })
	if at < 0 {
		return Instance{}, ""
	}
	holder := v.instances[at]
	// A VPN has no network to give before it is ready.
	if holder.changing || holder.actual != instance.Running || holder.Health == instance.Starting || holder.StartedAt.IsZero() {
		return holder, ""
	}
	switch {
	case i.actual == instance.Running && !i.StartedAt.IsZero() && i.StartedAt.Before(holder.StartedAt):
		return holder, instance.Restart
	case i.actual == instance.Stopped && i.NoNetwork && i.record.Wanted == instance.Running:
		return holder, instance.Start
	}
	return holder, ""
}
