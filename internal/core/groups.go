package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/units"
)

const (
	maxLimitVCPU      = 100_000
	maxLimitInstances = 10_000
)

// Limits bound what the instances of a group ask for, together.
type Limits = store.Limits

// Group is a set of instances that share rules (ADR-0039).
type Group struct {
	store.Group
	Project   bool // it is the one of a project
	Instances int
	Running   int
	// Usage is what its instances ask for, whether they run or not. Unlimited
	// names those that a quota cannot count: they have no limit.
	Usage     Limits
	Unlimited []string
	// Networks are its own. Outside names the instances that are not there yet,
	// though it is isolated.
	Networks []GroupNetwork
	Outside  []string
}

// GroupNetwork is a network that only the instances of a group are on.
type GroupNetwork struct {
	Name string
	Kind instance.Kind
}

// GroupRequest asks for a new group, or changes one. What is nil does not change.
type GroupRequest struct {
	Name             string
	Description      *string
	ContainerNetwork *string
	VMNetwork        *string
	Pool             *string
	VCPU             *float64
	Memory           *int64
	Disk             *int64
	Instances        *int
	Isolated         *bool
	Internet         *bool

	Restart bool           // accepts that instances stop for a while, to change of network
	Timeout *time.Duration // before a stop is forced
}

func (s *Service) findGroup(ctx context.Context, name string) (store.Group, error) {
	list, err := s.store.Groups(ctx)
	if err != nil {
		return store.Group{}, err
	}
	i := slices.IndexFunc(list, func(g store.Group) bool { return g.Name == name })
	if i < 0 {
		return store.Group{}, instance.Errorf(instance.CodeNotFound, "no group is named %q: create it first", name)
	}
	return list[i], nil
}

// Groups lists the groups.
func (s *Service) Groups(ctx context.Context) ([]Group, error) {
	groups, err := s.store.Groups(ctx)
	if err != nil {
		return nil, err
	}
	v, err := s.look(ctx)
	if err != nil {
		return nil, err
	}
	nets, err := s.groupNetworks(ctx)
	if err != nil {
		return nil, err
	}
	projects, err := s.store.Projects(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Group, 0, len(groups))
	for _, g := range groups {
		one := Group{Group: g, Networks: nets.of(g.Name), Project: slices.ContainsFunc(projects, func(p store.Project) bool { return p.Name == g.Name })}
		var members []store.Instance
		for _, i := range v.instances {
			if i.Ownership != Managed || i.Group != g.Name {
				continue
			}
			members = append(members, *i.record)
			if i.runs() {
				one.Running++
			}
			if g.Config.Isolated && i.Parent == "" && !nets.holds(g, *i.record, v) {
				one.Outside = append(one.Outside, i.Name)
			}
			if i.Kind == instance.Container && i.Parent == "" && i.record.OriginID == "" && (i.record.Spec.VCPU == 0 || i.record.Spec.Memory == 0) {
				one.Unlimited = append(one.Unlimited, i.Name)
			}
		}
		one.Usage = usage(members)
		one.Instances = one.Usage.Instances
		out = append(out, one)
	}
	return out, nil
}

// Group describes one group.
func (s *Service) Group(ctx context.Context, name string) (Group, error) {
	list, err := s.Groups(ctx)
	if err != nil {
		return Group{}, err
	}
	i := slices.IndexFunc(list, func(g Group) bool { return g.Name == name })
	if i < 0 {
		return Group{}, instance.Errorf(instance.CodeNotFound, "no group is named %q", name)
	}
	return list[i], nil
}

// usage adds up what instances ask for. One that is inside another only counts as
// one: it lives on what the other has.
func usage(list []store.Instance) Limits {
	var out Limits
	for _, i := range list {
		out.Instances++
		if i.ParentID != "" {
			continue
		}
		out.VCPU += i.Spec.VCPU
		out.Memory += i.Spec.Memory
		out.Disk += disks(i.Kind, i.Spec)
	}
	return out
}

func disks(kind instance.Kind, spec instance.Spec) int64 {
	if kind != instance.VM {
		return 0 // docker cannot limit it
	}
	out := spec.Disk
	for _, d := range spec.Disks {
		out += d.Size
	}
	return out
}

// admit makes sure that groups have room for instances, new or changed, and the
// secrets that they use, then records them. Nothing else can take these meanwhile.
func (s *Service) admit(ctx context.Context, list []store.Instance, record func() error) error {
	s.groupLock.Lock()
	defer s.groupLock.Unlock()
	if err := s.checkRoom(ctx, list); err != nil {
		return err
	}
	for _, i := range list {
		for _, wanted := range []map[string]string{i.Spec.EnvSecrets, i.Spec.FileSecrets} {
			if err := s.checkSecrets(ctx, i.Group, wanted); err != nil {
				return err
			}
		}
	}
	return record()
}

// checkRoom refuses what would go over a quota. A group that is over it already
// may shrink, or change something else.
func (s *Service) checkRoom(ctx context.Context, list []store.Instance) error {
	all, err := s.store.Instances(ctx)
	if err != nil {
		return err
	}
	var names []string
	for _, i := range list {
		if !slices.Contains(names, i.Group) {
			names = append(names, i.Group)
		}
	}
	for _, name := range names {
		g, err := s.findGroup(ctx, name)
		if err != nil {
			return err
		}
		if err := checkQuota(g.Name, g.Config.Limits, all, list); err != nil {
			return err
		}
	}
	return nil
}

func checkQuota(name string, limits Limits, all, list []store.Instance) error {
	if limits == (Limits{}) {
		return nil
	}
	within := func(from []store.Instance) []store.Instance {
		return slices.DeleteFunc(slices.Clone(from), func(i store.Instance) bool { return i.Group != name })
	}
	after := slices.DeleteFunc(slices.Clone(all), func(i store.Instance) bool {
		return slices.ContainsFunc(list, func(o store.Instance) bool { return o.ID == i.ID })
	})
	for _, i := range within(list) {
		was := slices.IndexFunc(all, func(o store.Instance) bool { return o.ID == i.ID && o.Group == name })
		if err := checkLimited(name, limits, i, was < 0 || all[was].Spec.VCPU > 0, was < 0 || all[was].Spec.Memory > 0); err != nil {
			return err
		}
		after = append(after, i)
	}
	had, wants := usage(within(all)), usage(within(after))
	refuse := func(what string, most, used string) error {
		err := instance.Errorf(instance.CodeQuota, "the quota of %s of the group %q is %s, and this would make %s", what, name, most, used)
		err.Details = map[string]string{"group": name, "quota": what, "limit": most, "wanted": used}
		return err
	}
	switch {
	case limits.Instances > 0 && wants.Instances > limits.Instances && wants.Instances > had.Instances:
		return refuse("instances", fmt.Sprint(limits.Instances), fmt.Sprint(wants.Instances))
	case limits.VCPU > 0 && wants.VCPU > limits.VCPU+1e-6 && wants.VCPU > had.VCPU:
		return refuse("vcpu", units.FormatCPU(limits.VCPU), units.FormatCPU(wants.VCPU))
	case limits.Memory > 0 && wants.Memory > limits.Memory && wants.Memory > had.Memory:
		return refuse("memory", units.FormatSize(limits.Memory), units.FormatSize(wants.Memory))
	case limits.Disk > 0 && wants.Disk > limits.Disk && wants.Disk > had.Disk:
		return refuse("disk", units.FormatSize(limits.Disk), units.FormatSize(wants.Disk))
	}
	return nil
}

// checkLimited refuses a container that a quota cannot count, unless it was so.
func checkLimited(name string, limits Limits, i store.Instance, vcpu, memory bool) error {
	if i.Kind != instance.Container || i.ParentID != "" {
		return nil
	}
	missing := ""
	switch {
	case limits.VCPU > 0 && i.Spec.VCPU == 0 && vcpu:
		missing = "vcpu"
	case limits.Memory > 0 && i.Spec.Memory == 0 && memory:
		missing = "memory"
	default:
		return nil
	}
	err := instance.Errorf(instance.CodeQuota, "the group %q has a quota of %s: give %q a limit of its own", name, missing, i.Name)
	err.Details = map[string]string{"group": name, "quota": missing, "instance": i.Name}
	return err
}

func checkLimits(l Limits) error {
	switch {
	case math.IsNaN(l.VCPU) || l.VCPU < 0 || l.VCPU > maxLimitVCPU:
		return invalid("the quota of vcpu must be between 0, for none, and %d", maxLimitVCPU)
	case l.Memory < 0 || l.Disk < 0:
		return invalid("a quota cannot be negative: use 0 for none")
	case l.Instances < 0 || l.Instances > maxLimitInstances:
		return invalid("the quota of instances must be between 0, for none, and %d", maxLimitInstances)
	}
	return nil
}

// draftGroup applies a request to a group, and checks it.
func (s *Service) draftGroup(ctx context.Context, g *store.Group, req GroupRequest) error {
	before := g.Config
	if req.Description != nil {
		description, err := checkDescription(*req.Description)
		if err != nil {
			return err
		}
		g.Description = description
	}
	c := &g.Config
	set(&c.ContainerNetwork, req.ContainerNetwork)
	set(&c.VMNetwork, req.VMNetwork)
	set(&c.Pool, req.Pool)
	set(&c.Limits.VCPU, req.VCPU)
	set(&c.Limits.Memory, req.Memory)
	set(&c.Limits.Disk, req.Disk)
	set(&c.Limits.Instances, req.Instances)
	set(&c.Isolated, req.Isolated)
	if req.Internet != nil {
		c.Offline = !*req.Internet
	}
	if err := checkLimits(c.Limits); err != nil {
		return err
	}
	switch {
	case c.Previews && !c.Isolated:
		return invalid("the group %q is for the previews of a project: it stays isolated", g.Name)
	case c.Isolated && g.Name == instance.DefaultGroup:
		return invalid("the group %q cannot be isolated: its network is the one of everybody", g.Name)
	case c.Isolated && req.Isolated != nil && !before.Isolated: // its own networks take their place
		c.ContainerNetwork, c.VMNetwork = "", ""
	case c.Isolated && (c.ContainerNetwork != "" || c.VMNetwork != ""):
		return invalid("the group %q is isolated: its instances are on a network of its own, and no other", g.Name)
	case c.Offline && !c.Isolated && req.Internet != nil:
		return invalid("only an isolated group can go without the Internet")
	}
	if !c.Isolated {
		c.Offline = false
	}
	if err := s.checkUsualNetwork(ctx, g.Name, instance.Container, before.ContainerNetwork, c.ContainerNetwork); err != nil {
		return err
	}
	if err := s.checkUsualNetwork(ctx, g.Name, instance.VM, before.VMNetwork, c.VMNetwork); err != nil {
		return err
	}
	return s.checkUsualPool(ctx, before.Pool, c.Pool)
}

func (s *Service) checkUsualNetwork(ctx context.Context, group string, kind instance.Kind, before, name string) error {
	if name == "" || name == before {
		return nil
	}
	list, failures := s.agent.Networks(ctx)
	engine := instance.EngineOf(kind)
	if failure, down := failures[engine]; down {
		return instance.Errorf(instance.CodeUnavailable, "%s: %s", engine, failure)
	}
	if !slices.ContainsFunc(list, func(n instance.Network) bool { return n.Engine == engine && n.Name == name }) {
		return invalid("%s has no network named %q", engine, name)
	}
	nets, err := s.groupNetworks(ctx)
	if err != nil {
		return err
	}
	return nets.checkForeign(group, kind, name)
}

func (s *Service) checkUsualPool(ctx context.Context, before, name string) error {
	if name == "" || name == before {
		return nil
	}
	pools, err := s.Pools(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(pools, func(p Pool) bool { return p.Name == name }) {
		return invalid("no storage pool is named %q", name)
	}
	return nil
}

// CreateGroup makes a group without any instance.
func (s *Service) CreateGroup(ctx context.Context, req GroupRequest) (Group, error) {
	if err := checkName("group", req.Name); err != nil {
		return Group{}, err
	}
	g := store.Group{Name: req.Name, CreatedAt: time.Now().UTC().Truncate(time.Millisecond)}
	if err := s.draftGroup(ctx, &g, req); err != nil {
		return Group{}, err
	}
	if err := s.store.CreateGroup(ctx, g, nil); errors.Is(err, store.ErrNameTaken) {
		return Group{}, groupTaken(g.Name)
	} else if err != nil {
		return Group{}, err
	}
	s.publishGroup("created", g.Name)
	return Group{Group: g}, nil
}

func groupTaken(name string) error {
	return instance.Errorf(instance.CodeNameTaken, "the name %q is already taken by a group", name)
}

func (s *Service) publishGroup(action, name string) {
	s.hub.publish(Event{Time: time.Now().UTC(), Kind: GroupEvent, Action: action, Group: name})
}

// DeleteGroup deletes a group that has no instance and no secret left, with its
// networks.
func (s *Service) DeleteGroup(ctx context.Context, name string) error {
	g, err := s.Group(ctx, name)
	switch {
	case err != nil:
		return err
	case name == instance.DefaultGroup:
		return invalid("the group %q is always there: it is the one of the instances that name none", name)
	case g.Project:
		return instance.Errorf(instance.CodeInUse, "%q is the group of a project: delete the project", name)
	case g.Instances > 0:
		return instance.Errorf(instance.CodeInUse, "the group %q still has %d instances: delete them, or move them to another group", name, g.Instances)
	}
	secrets, err := s.secretsOf(ctx, name)
	if err != nil {
		return err
	}
	if len(secrets) > 0 {
		return instance.Errorf(instance.CodeInUse, "the group %q still has secrets: delete %s first", name, strings.Join(slices.Sorted(maps.Keys(secrets)), ", "))
	}
	if err := s.checkUnused(ctx, name); err != nil {
		return err
	}
	s.groupLock.Lock() // no instance may come in
	defer s.groupLock.Unlock()
	if err := s.dropGroup(ctx, name); errors.Is(err, store.ErrNotEmpty) {
		return instance.Errorf(instance.CodeInUse, "the group %q has just got an instance, or a secret", name)
	} else if err != nil {
		return err
	}
	return nil
}

func (s *Service) dropGroup(ctx context.Context, name string) error {
	if err := s.store.DeleteGroup(ctx, name); err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	s.collectGroupNetworks(ctx)
	s.publishGroup("deleted", name)
	return nil
}

// forgetEmptyGroup deletes the group of a project that is gone, unless it is of
// some use, or keeps secrets. Its isolation is not one: the project came with it.
func (s *Service) forgetEmptyGroup(ctx context.Context, name string) error {
	g, err := s.findGroup(ctx, name)
	g.Config.Isolated = false
	if err != nil || g.Description != "" || g.Config != (store.GroupConfig{}) || s.checkUnused(ctx, name) != nil {
		return nil //nolint:nilerr // it stays, or it is gone already
	}
	s.groupLock.Lock()
	defer s.groupLock.Unlock()
	if err := s.dropGroup(ctx, name); err != nil && !errors.Is(err, store.ErrNotEmpty) {
		return err
	}
	return nil
}

// planGroup checks a change of a group. It changes nothing.
func (s *Service) planGroup(ctx context.Context, req GroupRequest) (before, after store.Group, p changePlan, err error) {
	if before, err = s.findGroup(ctx, req.Name); err != nil {
		return before, after, p, err
	}
	after = before
	if err = s.draftGroup(ctx, &after, req); err != nil {
		return before, after, p, err
	}
	if before.Config.Isolated && !after.Config.Isolated {
		if err = s.checkUnused(ctx, req.Name); err != nil {
			return before, after, p, err
		}
	}
	p.actions = describeGroup(before, after)
	if before.Config.Isolated == after.Config.Isolated && before.Config.Offline == after.Config.Offline {
		return before, after, p, nil
	}
	v, err := s.look(ctx)
	if err != nil {
		return before, after, p, err
	}
	for _, i := range v.instances {
		if i.Ownership != Managed || i.Group != req.Name || i.Parent != "" || i.record.OriginID != "" {
			continue
		}
		one, err := s.planChange(ctx, ChangeRequest{
			Name: i.Name, Edit: func(spec instance.Spec) (instance.Spec, error) { return spec, nil }, Restart: true, Timeout: req.Timeout, rules: &after,
		})
		if err != nil {
			return before, after, p, fmt.Errorf("%s: %w", i.Name, err)
		}
		if len(one.steps) == 0 {
			continue
		}
		p.actions = append(p.actions, fmt.Sprintf("move %s to the network %s", i.Name, cmp.Or(one.steps[0].Spec.Network, "of everybody")))
		p.actions = append(p.actions, one.actions[len(one.changes):]...)
		p.join(one)
	}
	return before, after, p, nil
}

func describeGroup(before, after store.Group) []string {
	var out []string
	say := func(changed bool, format string, args ...any) {
		if changed {
			out = append(out, fmt.Sprintf(format, args...))
		}
	}
	a, b := before.Config, after.Config
	say(before.Description != after.Description, "describe the group %s", after.Name)
	for _, n := range []struct{ what, before, after string }{
		{"put the new containers of %s on the network %s", a.ContainerNetwork, b.ContainerNetwork},
		{"put the new VMs of %s on the network %s", a.VMNetwork, b.VMNetwork},
		{"put the disks of the new VMs of %s in the pool %s", a.Pool, b.Pool},
	} {
		say(n.before != n.after, n.what, after.Name, cmp.Or(n.after, "of everybody"))
	}
	if a.Limits != b.Limits {
		out = append(out, fmt.Sprintf("limit the group %s to %s", after.Name, describeLimits(b.Limits)))
	}
	switch {
	case b.Isolated && (!a.Isolated || a.Offline != b.Offline):
		way := "with access to the Internet"
		if b.Offline {
			way = "without access to the Internet"
		}
		out = append(out, fmt.Sprintf("give the group %s a network of its own, %s: the other instances will not reach it", after.Name, way))
	case a.Isolated && !b.Isolated:
		out = append(out, fmt.Sprintf("take away the network of the group %s: every instance will reach it", after.Name))
	}
	return out
}

func describeLimits(l Limits) string {
	var out []string
	if l.Instances > 0 {
		out = append(out, fmt.Sprintf("%d instances", l.Instances))
	}
	if l.VCPU > 0 {
		out = append(out, units.FormatCPU(l.VCPU)+" vcpu")
	}
	if l.Memory > 0 {
		out = append(out, units.FormatSize(l.Memory)+" of memory")
	}
	if l.Disk > 0 {
		out = append(out, units.FormatSize(l.Disk)+" of disk")
	}
	if len(out) == 0 {
		return "nothing"
	}
	return strings.Join(out, ", ")
}

// PlanGroup says what ChangeGroup would do.
func (s *Service) PlanGroup(ctx context.Context, req GroupRequest) (Plan, error) {
	_, _, p, err := s.planGroup(ctx, req)
	if err == nil && len(p.actions) == 0 {
		p.actions = []string{"nothing: this is already so"}
	}
	return p.plan(), err
}

// putGroup records a group with the networks that its instances go to. Nothing may
// think meanwhile that these are of no use.
func (s *Service) putGroup(ctx context.Context, g store.Group, steps []store.Step) error {
	s.groupLock.Lock()
	defer s.groupLock.Unlock()
	for _, step := range steps {
		if step.Spec == nil {
			continue
		}
		if err := s.ensureNetwork(ctx, g, step.Operation.Kind, *step.Spec); err != nil {
			return err
		}
	}
	return s.store.UpdateGroup(ctx, g, steps...)
}

// ChangeGroup changes the rules of a group. The operations are those of the
// instances that change of network.
func (s *Service) ChangeGroup(ctx context.Context, req GroupRequest) (Group, []Operation, error) {
	s.scaler.lock.Lock() // no replica may appear meanwhile on the old network
	defer s.scaler.lock.Unlock()
	_, after, p, err := s.planGroup(ctx, req)
	if err != nil {
		return Group{}, nil, err
	}
	if len(p.stops) > 0 && !req.Restart {
		return Group{}, nil, p.needsRestart()
	}
	for _, step := range p.steps {
		if err := s.checkNotCopied(ctx, step.Operation.InstanceID, step.Operation.Instance); err != nil {
			return Group{}, nil, err
		}
	}
	switch err := s.putGroup(ctx, after, p.steps); {
	case errors.Is(err, store.ErrBusy) || errors.Is(err, store.ErrAdopting):
		signal(s.groupWork)
		return Group{}, nil, instance.Errorf(instance.CodeBusy, "another operation is in progress on an instance of the group %q", req.Name)
	case errors.Is(err, store.ErrNotFound):
		return Group{}, nil, instance.Errorf(instance.CodeNotFound, "the group %q, or one of its instances, has just been deleted", req.Name)
	case err != nil:
		return Group{}, nil, err
	}
	operations := make([]Operation, len(p.steps))
	for i, step := range p.steps {
		operations[i] = step.Operation
		s.recorded(step.Operation)
	}
	signal(s.groupWork)
	s.publishGroup("changed", req.Name)
	out, err := s.Group(ctx, req.Name)
	return out, operations, err
}
