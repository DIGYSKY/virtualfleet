package core

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	maxAfter = 50
	maxDelay = 3600 // in seconds

	bootKey      = "boot" // the setting that says for which start of the node the VMs were started
	bootRetry    = 5 * time.Second
	bootPatience = 5 * time.Minute // for docker, when a VM waits for a container
)

// needs names the instances that one starts after: those it says, and the one whose
// network it uses.
func needs(i store.Instance) []string {
	if i.Spec.ShareNetwork == "" {
		return i.Spec.After
	}
	holder := i.Spec.ShareNetwork
	if parent, _ := instance.SplitName(i.Name); parent != "" {
		holder = instance.JoinName(parent, holder)
	}
	return append(slices.Clone(i.Spec.After), holder)
}

// inOrder sorts instances so that each one comes after those it needs, and by name
// otherwise. What is not in the list does not count.
func inOrder(list []store.Instance) []store.Instance {
	list = slices.Clone(list)
	slices.SortFunc(list, func(a, b store.Instance) int { return strings.Compare(a.Name, b.Name) })
	out := make([]store.Instance, 0, len(list))
	seen := map[string]bool{}
	var visit func(i store.Instance)
	visit = func(i store.Instance) {
		if seen[i.Name] {
			return
		}
		seen[i.Name] = true
		for _, name := range slices.Sorted(slices.Values(needs(i))) {
			if at := slices.IndexFunc(list, func(o store.Instance) bool { return o.Name == name }); at >= 0 {
				visit(list[at])
			}
		}
		out = append(out, i)
	}
	for _, i := range list {
		visit(i)
	}
	return out
}

// checkOrder checks what an instance starts after. before is what it already waits
// for: some of these may be gone since.
func (v view) checkOrder(i store.Instance, before []string) error {
	spec := i.Spec
	if spec.Delay > maxDelay {
		return invalid("delay must be at most %d seconds", maxDelay)
	}
	if len(spec.After) > maxAfter {
		return invalid("an instance starts after %d others at most", maxAfter)
	}
	known := map[string]store.Instance{}
	for _, o := range v.instances {
		if o.Ownership == Managed {
			known[o.Name] = *o.record
		}
	}
	for at, name := range spec.After {
		if name == i.Name {
			return invalid("%q cannot start after itself", name)
		}
		if slices.Contains(spec.After[:at], name) {
			return invalid("%q is given twice in what %q starts after", name, i.Name)
		}
		if _, there := known[name]; !there && !slices.Contains(before, name) {
			return invalid("%q cannot start after %q: VirtualFleet manages no instance of this name", i.Name, name)
		}
	}
	known[i.Name] = i
	seen := map[string]bool{}
	var back func(name string, path []string) []string
	back = func(name string, path []string) []string {
		for _, next := range needs(known[name]) {
			if next == i.Name {
				return append(path, next)
			}
			if _, there := known[next]; !there || seen[next] {
				continue
			}
			seen[next] = true
			if loop := back(next, append(slices.Clone(path), next)); loop != nil {
				return loop
			}
		}
		return nil
	}
	if loop := back(i.Name, []string{i.Name}); loop != nil {
		return invalid("nothing could start first: %s", strings.Join(loop, " starts after "))
	}
	return nil
}

// untilReady is how long to wait for a container that others need.
func untilReady(i store.Instance) *instance.Rollout {
	if i.Kind != instance.Container {
		return nil
	}
	wait := int(readyWait.Seconds())
	if h := i.Spec.Health; h != nil {
		wait = max(wait, h.StartPeriod+max(h.Retries, 1)*(h.Interval+h.Timeout))
	}
	return &instance.Rollout{Wait: wait, MayEnd: true}
}

// chain makes the operations that start instances, or copies, in order. params says
// what else each one takes.
func chain(ctx context.Context, list []store.Instance, action instance.Action, params func(i store.Instance) store.Params, now time.Time) []Operation {
	list = inOrder(list)
	made := map[string]string{} // the operations, by instance
	out := make([]Operation, 0, len(list))
	for _, i := range list {
		p := params(i)
		for _, name := range needs(i) {
			if id := made[name]; id != "" && !slices.Contains(p.Needs, id) {
				p.Needs = append(p.Needs, id)
			}
		}
		p.After = append(p.After, p.Needs...)
		if slices.ContainsFunc(list, func(o store.Instance) bool { return slices.Contains(needs(o), i.Name) }) {
			p.Rollout = untilReady(i)
		}
		op := newOperation(ctx, i, action, p, now)
		made[i.Name] = op.ID
		out = append(out, op)
	}
	return out
}

// GroupActionRequest starts, stops or restarts the instances of a group.
type GroupActionRequest struct {
	Name    string
	Action  instance.Action
	Timeout *time.Duration // before a stop is forced
}

// members lists the managed instances of a group, but those that are in another one
// of it: they follow it.
func (v view) members(group string) []Instance {
	var out []Instance
	for _, i := range v.instances {
		if i.Ownership != Managed || i.Group != group {
			continue
		}
		if i.Parent != "" && slices.ContainsFunc(v.instances, func(p Instance) bool { return p.ID == i.Parent && p.Group == group }) {
			continue
		}
		out = append(out, i)
	}
	return out
}

// planGroupAction says what a group action does, and in which order. It changes
// nothing.
func (s *Service) planGroupAction(ctx context.Context, req GroupActionRequest) ([]store.Step, Plan, error) {
	if _, err := s.findGroup(ctx, req.Name); err != nil {
		return nil, Plan{}, err
	}
	v, err := s.look(ctx)
	if err != nil {
		return nil, Plan{}, err
	}
	seen := map[string]Instance{}
	var list []store.Instance
	for _, i := range v.members(req.Name) {
		switch unknown := i.actual == instance.Unknown; {
		case req.Action == instance.Start && i.runs(),
			req.Action == instance.Restart && !i.runs() && !unknown,
			req.Action == instance.Stop && !i.runs() && !unknown && (i.actual == instance.Absent || i.record.Wanted == instance.Stopped):
			continue
		}
		if err := s.reachable(ctx, *i.record); err != nil {
			return nil, Plan{}, err
		}
		if err := s.checkNotCopied(ctx, i.ID, i.Name); err != nil {
			return nil, Plan{}, err
		}
		seen[i.ID] = i
		list = append(list, *i.record)
	}
	var plan Plan
	var steps []store.Step
	now := time.Now().UTC().Truncate(time.Millisecond)
	switch req.Action {
	case instance.Start:
		for _, op := range chain(ctx, list, req.Action, func(i store.Instance) store.Params { return store.Params{Delay: i.Spec.Delay} }, now) {
			steps = append(steps, store.Step{Operation: op, Wanted: instance.Running})
		}
	case instance.Restart:
		previous := ""
		for _, op := range chain(ctx, list, req.Action, func(store.Instance) store.Params { return store.Params{StopTimeout: req.Timeout} }, now) {
			if previous != "" && !slices.Contains(op.Params.After, previous) {
				op.Params.After = append(op.Params.After, previous)
			}
			previous = op.ID
			steps = append(steps, store.Step{Operation: op, Wanted: instance.Running})
		}
	case instance.Stop:
		made := map[string]string{}
		for _, i := range slices.Backward(inOrder(list)) {
			p := store.Params{StopTimeout: req.Timeout}
			for _, o := range list {
				if id := made[o.Name]; id != "" && slices.Contains(needs(o), i.Name) {
					p.After = append(p.After, id)
				}
			}
			op := newOperation(ctx, i, req.Action, p, now)
			made[i.Name] = op.ID
			steps = append(steps, store.Step{Operation: op, Wanted: instance.Stopped})
		}
	default:
		return nil, Plan{}, invalid("unknown action %q", req.Action)
	}
	for at := range steps {
		op := &steps[at].Operation
		i := seen[op.InstanceID]
		plan.Actions = append(plan.Actions, describeStep(*op, steps))
		if req.Action != instance.Start && len(i.record.Spec.Inside) > 0 {
			lines, stops, unlisted := v.touched(i, req.Action)
			plan.Actions, plan.Interrupts, plan.Unlisted = append(plan.Actions, lines...), append(plan.Interrupts, stops...), plan.Unlisted || unlisted
		}
	}
	if req.Action == instance.Stop {
		return steps, plan, nil
	}
	// Those that use the network of one of them lose it, wherever they are.
	for _, step := range slices.Clone(steps) {
		holder := seen[step.Operation.InstanceID]
		sharers, err := s.managedSharers(ctx, *holder.record, req.Action)
		if err != nil {
			return nil, Plan{}, err
		}
		for _, o := range sharers {
			if _, already := seen[o.ID]; already {
				continue
			}
			seen[o.ID] = o
			next := newOperation(ctx, *o.record, instance.Restart, store.Params{StopTimeout: req.Timeout, After: []string{step.Operation.ID}}, now)
			steps = append(steps, store.Step{Operation: next})
			plan.Actions = append(plan.Actions, fmt.Sprintf("restart container %s, which uses the network of %s", o.Name, holder.Name))
		}
	}
	return steps, plan, nil
}

// describeStep says what an operation does, and what it waits for.
func describeStep(op Operation, among []store.Step) string {
	out := fmt.Sprintf("%s %s %s", op.Action, describeKind(op.Kind), op.Instance)
	var names []string
	for _, step := range among {
		if slices.Contains(op.Params.After, step.Operation.ID) {
			names = append(names, step.Operation.Instance)
		}
	}
	wait := time.Duration(op.Params.Delay) * time.Second
	switch {
	case len(names) > 0 && wait > 0:
		return fmt.Sprintf("%s, %s after %s", out, wait, strings.Join(names, " and "))
	case len(names) > 0:
		return out + ", after " + strings.Join(names, " and ")
	case wait > 0:
		return fmt.Sprintf("%s, after %s", out, wait)
	}
	return out
}

// PlanGroupAction says what ActOnGroup would do.
func (s *Service) PlanGroupAction(ctx context.Context, req GroupActionRequest) (Plan, error) {
	steps, plan, err := s.planGroupAction(ctx, req)
	if err == nil && len(steps) == 0 {
		plan.Actions = []string{"nothing: this is already so"}
	}
	return plan, err
}

// ActOnGroup starts, stops or restarts the instances of a group: all of them, or
// none when one is busy. It returns no operation when there is nothing to do.
func (s *Service) ActOnGroup(ctx context.Context, req GroupActionRequest) ([]Operation, error) {
	s.scaler.lock.Lock() // no replica may appear meanwhile
	defer s.scaler.lock.Unlock()
	steps, _, err := s.planGroupAction(ctx, req)
	if err != nil {
		return nil, err
	}
	return s.launch(ctx, req.Name, steps)
}

// launch records the operations of a group together.
func (s *Service) launch(ctx context.Context, group string, steps []store.Step) ([]Operation, error) {
	switch err := s.store.BeginAll(ctx, steps...); {
	case errors.Is(err, store.ErrBusy) || errors.Is(err, store.ErrAdopting):
		return nil, instance.Errorf(instance.CodeBusy, "another operation is in progress on an instance of the group %q: nothing was done", group)
	case errors.Is(err, store.ErrNotFound):
		return nil, instance.Errorf(instance.CodeNotFound, "an instance of the group %q has just been deleted: nothing was done", group)
	case err != nil:
		return nil, err
	}
	out := make([]Operation, len(steps))
	for at, step := range steps {
		out[at] = step.Operation
		s.recorded(step.Operation)
	}
	return out, nil
}

// startWithNode starts the VMs that wait for others, or for a while, once after each
// start of the node: libvirt leaves them stopped (EF-127).
func (s *Service) startWithNode(ctx context.Context) {
	boot := s.agent.Boot(ctx)
	if boot == "" {
		return
	}
	var last string
	if err := s.store.Setting(ctx, bootKey, &last); err != nil {
		s.monitor.log.Error("cannot tell whether the node has just started", "error", err)
		return
	}
	if last == boot {
		return
	}
	for began := time.Now(); ; {
		err := s.startOrdered(ctx, time.Since(began) > bootPatience)
		if err == nil {
			err = s.store.SetSetting(ctx, bootKey, boot)
		}
		if err == nil || ctx.Err() != nil {
			return
		}
		s.monitor.log.Warn("cannot start the VMs that wait for others yet", "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(bootRetry):
		}
	}
}

// startOrdered starts the VMs that libvirt does not. hurry gives up on the containers
// that they wait for.
func (s *Service) startOrdered(ctx context.Context, hurry bool) error {
	concerned := func(i store.Instance) bool {
		return i.Kind == instance.VM && i.ParentID == "" && i.Wanted == instance.Running && instance.On(i.Spec.Autostart) && i.Spec.Ordered()
	}
	all, err := s.store.Instances(ctx)
	if err != nil || !slices.ContainsFunc(all, concerned) {
		return err
	}
	v, err := s.look(ctx)
	if err != nil {
		return err
	}
	if failure, down := v.failures[instance.Libvirt]; down {
		return instance.Errorf(instance.CodeUnavailable, "%s: %s", instance.Libvirt, failure)
	}
	var list []store.Instance
	for _, i := range v.instances {
		if i.Ownership == Managed && i.doing == "" && i.actual == instance.Stopped && concerned(*i.record) {
			list = append(list, *i.record)
		}
	}
	waited := map[string]bool{} // the containers that docker starts by itself
	for _, i := range slices.Clone(list) {
		for _, name := range i.Spec.After {
			at := slices.IndexFunc(v.instances, func(o Instance) bool { return o.Name == name && o.Ownership == Managed })
			if at < 0 || waited[name] {
				continue
			}
			o := v.instances[at]
			if o.Kind != instance.Container || o.Parent != "" || o.record.Wanted != instance.Running || o.doing != "" {
				continue
			}
			if failure, down := v.failures[instance.Docker]; down {
				if !hurry {
					return instance.Errorf(instance.CodeUnavailable, "%s waits for %s, and %s does not answer: %s", i.Name, name, instance.Docker, failure)
				}
				continue
			}
			if o.runs() || o.record.Spec.Restart != "no" {
				waited[name] = true
				list = append(list, *o.record)
			}
		}
	}
	if len(list) == 0 {
		return nil
	}
	var steps []store.Step
	for _, op := range chain(ctx, list, instance.Start, func(i store.Instance) store.Params {
		if waited[i.Name] {
			return store.Params{}
		}
		return store.Params{Delay: i.Spec.Delay}
	}, time.Now().UTC().Truncate(time.Millisecond)) {
		op.Params.Needs = nil // a failure does not leave the others stopped
		steps = append(steps, store.Step{Operation: op, Wanted: instance.Running})
	}
	if err := s.store.BeginAll(ctx, steps...); err != nil {
		return err
	}
	for _, step := range steps {
		s.recorded(step.Operation)
	}
	return nil
}
