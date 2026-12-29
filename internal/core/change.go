package core

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/reconcile"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/units"
)

// ChangeRequest asks for other settings.
type ChangeRequest struct {
	Name string
	// Edit gives the new settings from the current ones.
	Edit func(instance.Spec) (instance.Spec, error)
	// Reset names the settings that go back to what a new instance has.
	Reset []string
	Group string // unchanged when empty
	// Password is a new one for the account of a VM. It is never stored.
	Password string
	// Restart accepts that running instances stop for a while.
	Restart bool
	Timeout *time.Duration // before a stop is forced

	rollout *instance.Rollout // for a new version of a program
	rules   *store.Group      // those that its group is about to have
	refresh bool              // its variables take the values that the secrets have now
}

// CloneRequest asks for a copy of an instance.
type CloneRequest struct {
	Source string
	Name   string
	Group  string // the one of the source when empty

	// For the copy of a group: the new one, and the names of the copies.
	into  *store.Group
	names map[string]string
}

// changePlan is a request that was checked.
type changePlan struct {
	target  Instance
	changes []instance.Changed
	steps   []store.Step
	actions []string
	stops   []string    // the running instances that stop for a while
	more    bool        // or maybe others: nobody can tell
	group   store.Group // the one that the target will be in
	view    view
	// warnings are what it is better to know before.
	warnings []string
}

// wanted is what the target will be.
func (p changePlan) wanted() instance.Spec {
	for _, step := range p.steps {
		if step.Spec != nil && step.Operation.InstanceID == p.target.ID {
			return *step.Spec
		}
	}
	return instance.Spec{}
}

// join adds what another plan does, without its words.
func (p *changePlan) join(one changePlan) {
	for _, name := range one.stops {
		if !slices.Contains(p.stops, name) {
			p.stops = append(p.stops, name)
		}
	}
	for _, step := range one.steps { // a container may use the network of one that changes too
		if !slices.ContainsFunc(p.steps, func(o store.Step) bool { return o.Operation.InstanceID == step.Operation.InstanceID }) {
			p.steps = append(p.steps, step)
		}
	}
	p.more = p.more || one.more
}

func (p changePlan) plan() Plan {
	return Plan{Actions: p.actions, Changes: p.changes, Interrupts: p.stops, Unlisted: p.more, Warnings: p.warnings}
}

// needsRestart refuses to stop what runs when nobody accepted it.
func (p changePlan) needsRestart() error {
	err := instance.Errorf(instance.CodeRestart, "this change stops %s for a while: ask for the restart to accept it", strings.Join(p.stops, ", "))
	err.Details = map[string]string{"instances": strings.Join(p.stops, ", ")}
	return err
}

// own finds an instance that VirtualFleet may write to, as the node sees it.
func (v view) own(name string) (Instance, error) {
	i, err := v.find(name, "")
	if err != nil {
		return i, err
	}
	if i.Ownership != Managed {
		return i, instance.Errorf(instance.CodeReadOnly, "%s %q was not created by VirtualFleet (%s): it is read-only", describeKind(i.Kind), i.Name, i.Ownership)
	}
	return i, nil
}

func (i Instance) runs() bool {
	return slices.Contains([]instance.State{instance.Running, instance.Paused, instance.Restarting}, i.actual)
}

// planChange checks a change of settings. It changes nothing.
func (s *Service) planChange(ctx context.Context, req ChangeRequest) (changePlan, error) {
	v, err := s.look(ctx)
	if err != nil {
		return changePlan{}, err
	}
	target, err := v.own(req.Name)
	out := changePlan{target: target, view: v}
	switch {
	case err != nil:
		return out, err
	case target.record.OriginID != "":
		return out, invalid("%q is a replica: change %q instead, and its replicas follow", target.Name, target.Origin)
	case target.parentOff:
		return out, instance.Errorf(instance.CodeUnavailable, "%q does not run: start it first", target.Within)
	case target.State == instance.Unknown:
		return out, instance.Errorf(instance.CodeUnavailable, "%s does not answer", instance.EngineOf(target.Kind))
	case target.actual == instance.Absent:
		return out, instance.Errorf(instance.CodeNotFound, "the %s of %q no longer exists: restore it first", describeKind(target.Kind), target.Name)
	}
	before := target.record.Spec.Clone()
	tidy(&before)
	after, err := req.Edit(before.Clone())
	if err != nil {
		return out, err
	}
	if target.Kind == instance.Container && len(before.Inside) > 0 && len(after.Inside) == 0 {
		// Docker inside came with every right on the node: only who asks keeps them.
		plain := before.Clone()
		plain.Privileged = false
		if plain, err = req.Edit(plain); err != nil {
			return out, err
		}
		after.Privileged = plain.Privileged
	}
	reset(target.Kind, &after, req.Reset)
	if err := keepOwners(before, &after); err != nil {
		return out, err
	}
	after.PasswordHash = before.PasswordHash
	if req.Password != "" {
		if after.PasswordHash, err = hashPassword(target.Kind, req.Password); err != nil {
			return out, err
		}
	}
	fillInside(target.Kind, target.Name, &after)
	if out.group, err = s.regroup(ctx, v, target, &req, before, &after); err != nil {
		return out, err
	}
	if err := s.settleReserved(ctx, target, before, &after); err != nil {
		return out, err
	}
	if target.Kind == instance.Container { // another group has other secrets
		if err := s.giveSecrets(ctx, cmp.Or(req.Group, target.Group), before, &after, req.refresh || req.Group != ""); err != nil {
			return out, err
		}
	}
	if err := checkChanged(target.Kind, before, &after); err != nil {
		return out, err
	}
	out.changes = instance.Compare(target.Kind, before, after)
	if err := s.checkChanges(ctx, v, target, out.group, before, after, out.changes); err != nil {
		return out, err
	}
	if target.Kind == instance.Container && instance.Touches(out.changes, "ports") {
		if out.warnings, err = s.checkContainerPorts(ctx, v, target.ID, target.Parent, before.Ports, after.Ports); err != nil {
			return out, err
		}
	}
	if instance.Touches(out.changes, "memory") {
		var had int64
		if target.runs() {
			had = before.Memory
		}
		out.warnings = append(out.warnings, s.memoryWarning(v, target.Name, target.Parent, had, after.Memory)...)
	}
	if target.Kind == instance.VM && target.Parent == "" && instance.Touches(out.changes, "firewall", "network", "nics") {
		out.warnings = append(out.warnings, s.exposure(ctx, target.Name, after)...)
	}
	hidePassword(out.changes)
	out.changes = hideSecrets(out.changes, before, after)
	if len(out.changes) == 0 && req.Group == "" {
		out.actions = []string{"nothing: this is already so"}
		return out, nil
	}
	if err := s.stepsOfChange(ctx, &out, req, v, after); err != nil {
		return out, err
	}
	return out, s.checkRoom(ctx, out.changed(v))
}

// regroup finds the group that an instance is in, or goes to, and gives it the
// network that this takes.
func (s *Service) regroup(ctx context.Context, v view, target Instance, req *ChangeRequest, before instance.Spec, after *instance.Spec) (store.Group, error) {
	if req.Group == target.Group {
		req.Group = ""
	}
	if req.Group != "" {
		if err := checkName("group", req.Group); err != nil {
			return store.Group{}, err
		}
	}
	var g store.Group
	if req.rules != nil {
		g = *req.rules
	} else {
		var err error
		if g, err = s.findGroup(ctx, cmp.Or(req.Group, target.Group)); err != nil {
			return g, err
		}
	}
	nets, err := s.groupNetworks(ctx)
	if err != nil {
		return g, err
	}
	return g, nets.move(g, target, before, after, v)
}

// changed lists the instances as a plan makes them.
func (p changePlan) changed(v view) []store.Instance {
	var out []store.Instance
	for _, step := range p.steps {
		n := slices.IndexFunc(v.instances, func(i Instance) bool { return i.ID == step.Operation.InstanceID })
		if n < 0 || step.Spec == nil {
			continue
		}
		i := *v.instances[n].record
		i.Spec, i.Group = *step.Spec, cmp.Or(step.Group, i.Group)
		out = append(out, i)
	}
	return out
}

// keepOwners makes sure that a disk stays the one of its app: nobody chooses that.
func keepOwners(before instance.Spec, after *instance.Spec) error {
	for i, d := range after.Disks {
		if d == nil {
			continue
		}
		owner := ""
		if j := slices.IndexFunc(before.Disks, func(o *instance.Disk) bool { return o.Name == d.Name }); j >= 0 {
			owner = before.Disks[j].Owner
		}
		if d.Owner != "" && d.Owner != owner {
			return invalid("the disk %s cannot be given to an app", d.Name)
		}
		if d.Owner != owner {
			after.Disks[i] = new(*d)
			after.Disks[i].Owner = owner
		}
	}
	return nil
}

const passwordSetting = "password"

// hidePassword keeps the hashes out of what is said of a change.
func hidePassword(changes []instance.Changed) {
	for i, c := range changes {
		if c.Setting == "password_hash" {
			changes[i] = instance.Changed{Setting: passwordSetting, Effect: c.Effect}
		}
	}
}

// checkGuest makes sure that a VM can be told who may enter it.
func (s *Service) checkGuest(ctx context.Context, target Instance) error {
	if target.actual != instance.Running {
		return invalid("the VM %q must run: its guest agent changes who may enter it", target.Name)
	}
	in, err := s.within(ctx, target.Parent)
	if err != nil {
		return err
	}
	details, err := s.agent.Describe(ctx, in, target.Kind, target.EngineID)
	if err != nil {
		return err
	}
	if details.Agent != instance.AgentReady {
		return instance.NoAgent(target.Name, details.Agent)
	}
	if target.record.Spec.User == "" && details.User == "" {
		return invalid("VirtualFleet does not know the account of the image of %q: change its access from its console", target.Name)
	}
	return nil
}

// checkChanged checks the settings after a change. An adopted instance may break
// a rule since the beginning: that keeps none of the others from changing.
func checkChanged(kind instance.Kind, before instance.Spec, after *instance.Spec) error {
	err := checkSpec(kind, after)
	if err == nil {
		return nil
	}
	was := before.Clone()
	if already := checkSpec(kind, &was); already != nil && already.Error() == err.Error() {
		return nil
	}
	return err
}

func (s *Service) checkChanges(ctx context.Context, v view, target Instance, g store.Group, before, after instance.Spec, changes []instance.Changed) error {
	for _, c := range changes {
		if c.Effect == instance.Fixed {
			return invalid("%s only counts when a VM is created: it cannot change", apiName(c.Setting))
		}
	}
	if target.Parent != "" {
		p := slices.IndexFunc(v.instances, func(p Instance) bool { return p.ID == target.Parent })
		if err := checkNested(v.instances[p], target.Kind, after); err != nil {
			return err
		}
	}
	if err := v.keepsChildren(target, after); err != nil {
		return err
	}
	if instance.Touches(changes, "after", "delay", "share_network") {
		i := *target.record
		i.Spec = after
		if err := v.checkOrder(i, before.After); err != nil {
			return err
		}
	}
	if target.Kind == instance.Container && len(after.Inside) > 0 && len(before.Inside) == 0 {
		scalings, err := s.store.Scalings(ctx)
		if err != nil {
			return err
		}
		if _, auto := scalings[target.ID]; auto || len(v.group(target.ID)) > 1 {
			return invalid("%q has replicas: each would have a Docker of its own, over the same data", target.Name)
		}
	}
	if after.Disk < before.Disk {
		return invalid("a disk can only grow: it is %s now", units.FormatSize(before.Disk))
	}
	for _, d := range before.Disks {
		i := slices.IndexFunc(after.Disks, func(o *instance.Disk) bool { return o.Name == d.Name })
		if i < 0 {
			if err := s.checkNoSnapshots(ctx, target.ID, target.Name, "remove a disk"); err != nil {
				return err
			}
		}
		if i >= 0 && (after.Disks[i].Size < d.Size || after.Disks[i].Pool != d.Pool) {
			return invalid("the disk %s can only grow, in the same pool", d.Name)
		}
	}
	if target.Kind == instance.VM && instance.Touches(changes, "firewall", "network", "nics") {
		if err := s.checkFirewall(ctx, target.Parent, after); err != nil {
			return err
		}
	}
	if target.Kind == instance.VM && instance.Touches(changes, "ports") {
		if err := s.checkVMPorts(ctx, v, target.ID, after.Ports); err != nil {
			return err
		}
	}
	if instance.OnlyKnown(target.Kind, changes) {
		return nil
	}
	if instance.Touches(changes, "reserved_ip") {
		if err := v.checkAddress(target.ID, target.Parent, after); err != nil {
			return err
		}
	}
	if target.Kind == instance.VM && instance.Touches(changes, instance.AccessSettings...) {
		if err := s.checkGuest(ctx, target); err != nil {
			return err
		}
	}
	valid := after
	if target.Kind == instance.VM { // what it was created from no longer matters
		valid.Source, valid.Image = instance.SourceNetwork, ""
		if len(target.MACs) > 0 { // who has the address that it reserves
			valid.MAC = target.MACs[0]
		}
	}
	in, err := s.within(ctx, target.Parent)
	if err != nil {
		return err
	}
	if target.Parent == "" {
		if valid, err = s.existing(ctx, g, target.Kind, valid); err != nil {
			return err
		}
	}
	if err := s.agent.Validate(ctx, in, target.Kind, valid, &before); err != nil || target.Parent != "" {
		return err // the storage that VirtualFleet knows is the one of the node
	}
	return s.checkSpace(ctx, target.Kind, before, after)
}

// stepsOfChange lists the operations: the instance, then its replicas and the
// containers that use its network, one at a time.
func (s *Service) stepsOfChange(ctx context.Context, p *changePlan, req ChangeRequest, v view, after instance.Spec) error {
	now := time.Now().UTC().Truncate(time.Millisecond)
	effect := instance.Heaviest(p.changes)
	previous := ""
	add := func(i Instance, action instance.Action, params store.Params, step store.Step, stops bool) {
		params.StopTimeout, params.Restart = req.Timeout, stops && i.runs()
		if previous != "" {
			params.After = []string{previous}
		}
		step.Operation = newOperation(ctx, *i.record, action, params, now)
		previous = step.Operation.ID
		p.steps = append(p.steps, step)
	}
	for _, c := range p.changes {
		p.actions = append(p.actions, describeChange(c))
	}
	if req.Group != "" {
		p.actions = append(p.actions, fmt.Sprintf("move %s from the group %s to %s", p.target.Name, p.target.Group, req.Group))
	}

	group := slices.DeleteFunc(v.group(p.target.ID), func(i Instance) bool { return i.doing == instance.Delete })
	stops := effect == instance.Recreate || effect == instance.Reboot && req.Restart
	for _, i := range group {
		spec := after
		if i.ID != p.target.ID {
			spec = replicaSpec(after)
			p.actions = append(p.actions, fmt.Sprintf("change its replica %s too", i.Name))
		}
		if stops && i.runs() {
			p.stops = append(p.stops, i.Name)
			lines, inside, more := v.touched(i, instance.Restart)
			p.actions, p.stops, p.more = append(p.actions, lines...), append(p.stops, inside...), p.more || more
		}
		add(i, instance.Change, store.Params{Rollout: req.rollout}, store.Step{Spec: &spec, Group: req.Group}, stops)
	}
	if effect == instance.Reboot && p.target.runs() && !req.Restart {
		p.actions = append(p.actions, fmt.Sprintf("wait for the next start of %s to apply the rest", p.target.Name))
	}
	if effect != instance.Recreate {
		return nil
	}
	for _, i := range v.sharers(group) {
		if i.Ownership != Managed {
			return instance.Errorf(instance.CodeReadOnly,
				"the container %q uses the network of %q, and would lose it: VirtualFleet did not create it, so it cannot start it again", i.Name, p.target.Name)
		}
		p.actions = append(p.actions, fmt.Sprintf("recreate %s, which uses its network", i.Name))
		if i.runs() {
			p.stops = append(p.stops, i.Name)
		}
		add(i, instance.Restore, store.Params{Reattach: true}, store.Step{}, true)
	}
	return nil
}

// sharers lists the containers that use the network of others.
func (v view) sharers(holders []Instance) []Instance {
	var out []Instance
	for _, i := range v.instances {
		if i.NetworkOf != "" && slices.ContainsFunc(holders, func(h Instance) bool { return h.Parent == i.Parent && h.EngineID == i.NetworkOf }) {
			out = append(out, i)
		}
	}
	return out
}

// replicaSpec is what a replica has of its origin. A port of the node only has
// room for one, and a fixed address too: the traffic comes through the entrypoint.
func replicaSpec(origin instance.Spec) instance.Spec {
	origin.Ports, origin.IP, origin.IP6, origin.Protected = nil, "", "", false
	return origin
}

// sizes are the settings counted in bytes.
var sizes = []string{"memory", "memory_min", "disk", "swap", "shared_memory", "log_size"}

func describeChange(c instance.Changed) string {
	show := func(raw json.RawMessage) string {
		if raw == nil {
			return "the default"
		}
		if n, err := strconv.ParseInt(string(raw), 10, 64); err == nil && slices.Contains(sizes, c.Setting) {
			return units.FormatSize(n)
		}
		return strings.Trim(string(raw), `"`)
	}
	when := map[instance.Effect]string{
		instance.Live: "at once", instance.Reboot: "when it starts again",
		instance.Recreate: "in a new container: the files outside its volumes are lost",
	}[c.Effect]
	if slices.Contains(instance.AccessSettings, c.Setting) || c.Setting == passwordSetting {
		what := "the password of the account"
		if c.Setting != passwordSetting {
			what = "the SSH keys of the account"
		}
		return fmt.Sprintf("change %s, %s", what, when)
	}
	if c.Setting == "env" || c.Setting == "cloud_config" { // long, and often secret
		return fmt.Sprintf("change %s, %s", apiName(c.Setting), when)
	}
	return fmt.Sprintf("change %s from %s to %s, %s", apiName(c.Setting), show(c.Before), show(c.After), when)
}

// PlanChange says what Change would do.
func (s *Service) PlanChange(ctx context.Context, req ChangeRequest) (Plan, error) {
	p, err := s.planChange(ctx, req)
	return p.plan(), err
}

// Change gives other settings to an instance, and to its replicas. The operation
// is the one of the instance itself.
func (s *Service) Change(ctx context.Context, req ChangeRequest) (Operation, error) {
	s.scaler.lock.Lock() // no replica may appear meanwhile with the old settings
	defer s.scaler.lock.Unlock()
	p, err := s.planChange(ctx, req)
	if err != nil {
		return Operation{}, err
	}
	if len(p.stops) > 0 && !req.Restart {
		return Operation{}, p.needsRestart()
	}
	if len(p.steps) == 0 { // nothing to do, which is worth an answer like the others
		p.steps = []store.Step{{Operation: newOperation(ctx, *p.target.record, instance.Change, store.Params{}, time.Now().UTC().Truncate(time.Millisecond))}}
	}
	if err := s.ensureNetwork(ctx, p.group, p.target.Kind, p.wanted()); err != nil {
		return Operation{}, err
	}
	var op Operation
	err = s.admit(ctx, p.changed(p.view), func() error {
		op, err = s.begin(ctx, p.steps)
		return err
	})
	op.Warnings = p.warnings
	return op, err
}

// begin records several operations, and returns the first one.
func (s *Service) begin(ctx context.Context, steps []store.Step) (Operation, error) {
	for _, step := range steps {
		if err := s.checkNotCopied(ctx, step.Operation.InstanceID, step.Operation.Instance); err != nil {
			return Operation{}, err
		}
	}
	first := steps[0].Operation
	switch err := s.store.BeginAll(ctx, steps...); {
	case errors.Is(err, store.ErrAdopting):
		return Operation{}, busy(err, first.Instance)
	case errors.Is(err, store.ErrBusy):
		return Operation{}, instance.Errorf(instance.CodeBusy, "another operation is in progress on %q, or on what depends on it", first.Instance)
	case errors.Is(err, store.ErrNotFound):
		return Operation{}, instance.Errorf(instance.CodeNotFound, "%q has just been deleted", first.Instance)
	case err != nil:
		return Operation{}, err
	}
	for _, step := range steps {
		s.recorded(step.Operation)
	}
	return first, nil
}

// checkNotCopied protects the disks of an instance while they are copied.
func (s *Service) checkNotCopied(ctx context.Context, id, name string) error {
	open, err := s.store.Open(ctx)
	if err != nil {
		return err
	}
	for _, op := range open {
		if op.Action == instance.Clone && op.Params.Source == id {
			return instance.Errorf(instance.CodeBusy, "%q is being copied to %q", name, op.Instance)
		}
	}
	return nil
}

// planClone checks a copy. It changes nothing.
func (s *Service) planClone(ctx context.Context, req CloneRequest) (Instance, CreateRequest, []string, error) {
	var none CreateRequest
	v, err := s.look(ctx)
	if err != nil {
		return Instance{}, none, nil, err
	}
	source, err := v.own(req.Source)
	switch {
	case err != nil:
		return source, none, nil, err
	case source.record.OriginID != "":
		return source, none, nil, invalid("%q is a replica: copy %q instead", source.Name, source.Origin)
	case source.actual != instance.Stopped:
		err := instance.Errorf(instance.CodeRestart, "%q is not stopped: what it writes during the copy would be damaged. Stop it first", source.Name)
		err.Details = map[string]string{"instances": source.Name}
		return source, none, nil, err
	}
	out := CreateRequest{Name: req.Name, Kind: source.Kind, Group: req.Group, Spec: source.record.Spec.Clone()}
	fill(&out.Group, source.Group)
	if err := checkInstanceName(out.Name); err != nil {
		return source, none, nil, err
	}
	if parent, _ := instance.SplitName(out.Name); parent != source.Within {
		if source.Within == "" {
			return source, none, nil, invalid("a copy stays where the original is: give it a name of the node, without a slash")
		}
		return source, none, nil, invalid("a copy stays where the original is: call it %s", instance.JoinName(source.Within, "…"))
	}
	if source.Parent != "" {
		p := slices.IndexFunc(v.instances, func(p Instance) bool { return p.ID == source.Parent })
		if err := v.answers(v.instances[p], source.Kind); err != nil {
			return source, none, nil, err
		}
		out.parentID = source.Parent
	}
	if err := checkName("group", out.Group); err != nil {
		return source, none, nil, err
	}
	if req.into != nil {
		out.group = *req.into
	} else if out.group, err = s.findGroup(ctx, out.Group); err != nil {
		return source, none, nil, err
	}
	for _, i := range v.instances {
		if i.Name == out.Name {
			return source, none, nil, nameTaken(i, s.agent.Info(ctx).Node)
		}
	}
	notes := unshare(&out)
	secrets := out.Group
	if req.into != nil { // which gets a copy of them
		secrets = source.Group
	}
	if err := s.giveSecrets(ctx, secrets, instance.Spec{}, &out.Spec, true); err != nil {
		return source, none, nil, err
	}
	nets, err := s.groupNetworks(ctx)
	if err == nil && req.names[out.Spec.ShareNetwork] == "" { // or the one that it shares comes too
		err = nets.settle(out.group, source, source.record.Spec, &out.Spec, v)
	}
	if err == nil && req.into != nil {
		follow(&out, source, req.names)
	} else if err == nil {
		err = s.checkRoom(ctx, []store.Instance{out.record()})
	}
	if err != nil {
		return source, none, nil, err
	}
	if source.Kind == instance.Container && source.Parent == "" {
		existing, _ := s.agent.Volumes(ctx, instance.Managed{})
		for _, m := range out.Spec.Mounts {
			if slices.ContainsFunc(existing, func(e instance.Volume) bool { return e.Engine == instance.Docker && e.Name == m.Source }) {
				return source, none, nil, instance.Errorf(instance.CodeNameTaken, "docker already has a volume named %q: choose another name for the copy", m.Source)
			}
		}
	}
	if source.Parent == "" {
		if err := s.checkSpace(ctx, source.Kind, instance.Spec{}, out.Spec); err != nil {
			return source, none, nil, err
		}
	}
	if len(source.record.Spec.Inside) > 0 {
		notes = append(notes, "copy what runs inside it too, which VirtualFleet will show without managing it")
	}
	out.warnings = s.memoryWarning(v, out.Name, out.parentID, 0, out.Spec.Memory)
	kind := describeKind(source.Kind)
	actions := append([]string{fmt.Sprintf("copy %s %s to %s, in the group %s", kind, source.Name, out.Name, out.Group)}, notes...)
	return source, out, append(actions, fmt.Sprintf("start %s %s", kind, out.Name)), nil
}

// unshare changes what two instances cannot both have, and tells it.
func unshare(req *CreateRequest) []string {
	var notes []string
	spec := &req.Spec
	spec.Protected = false
	spec.Aliases = nil
	if spec.Hostname != "" {
		spec.Hostname = ""
		notes = append(notes, "name its system after it")
	}
	for i, d := range spec.Disks {
		if d.Owner != "" {
			spec.Disks[i] = new(*d)
			spec.Disks[i].Owner = ""
			notes = append(notes, "give it a copy of the data disk of the app")
		}
	}
	if spec.IP != "" || spec.IP6 != "" {
		spec.IP, spec.Gateway, spec.IP6, spec.Gateway6 = "", "", "", ""
		notes = append(notes, "let the network choose its address")
	} else if spec.ReservedIP != "" {
		notes = append(notes, "leave the reserved address to the original")
	}
	spec.ReservedIP = ""
	if req.Kind == instance.VM {
		spec.MAC = ""
		if len(spec.PCI)+len(spec.USB) > 0 {
			spec.PCI, spec.USB = nil, nil
			notes = append(notes, "leave the devices of the node to the original")
		}
		if len(spec.Ports) > 0 {
			spec.Ports = nil
			notes = append(notes, "leave the ports of the node to the original")
		}
		return notes
	}
	for i := range spec.Ports {
		if spec.Ports[i].Host != 0 {
			spec.Ports[i].Host = 0
			notes = append(notes, fmt.Sprintf("let docker choose the port of the node that leads to %d", spec.Ports[i].Container))
		}
	}
	for i, m := range spec.Mounts {
		if path.IsAbs(m.Source) {
			notes = append(notes, fmt.Sprintf("share the directory %s with the original", m.Source))
			continue
		}
		_, name := instance.SplitName(req.Name)
		spec.Mounts[i].Source = name + "-" + m.Source
		notes = append(notes, fmt.Sprintf("copy the volume %s to %s", m.Source, spec.Mounts[i].Source))
	}
	return notes
}

// PlanClone says what Clone would do.
func (s *Service) PlanClone(ctx context.Context, req CloneRequest) (Plan, error) {
	_, copied, actions, err := s.planClone(ctx, req)
	return Plan{Actions: actions, Warnings: copied.warnings}, err
}

// Clone records an independent copy of an instance, which will be started.
func (s *Service) Clone(ctx context.Context, req CloneRequest) (Operation, error) {
	source, copied, _, err := s.planClone(ctx, req)
	if err != nil {
		return Operation{}, err
	}
	if source.doing != "" {
		return Operation{}, busy(err, source.Name)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	i := copied.record()
	i.ID, i.CreatedAt = uuid.NewV4().String(), now
	if err := s.ensureNetwork(ctx, copied.group, i.Kind, i.Spec); err != nil {
		return Operation{}, err
	}
	op, err := s.create(ctx, i, newOperation(ctx, i, instance.Clone, store.Params{Source: source.ID}, now))
	op.Warnings = copied.warnings
	return op, err
}

// create records a new instance. The UNIQUE constraint settles the race between
// two creations.
func (s *Service) create(ctx context.Context, i store.Instance, op Operation, runs ...store.Run) (Operation, error) {
	err := s.admit(ctx, []store.Instance{i}, func() error { return s.store.Create(ctx, i, op, runs...) })
	if errors.Is(err, store.ErrNameTaken) {
		return Operation{}, instance.Errorf(instance.CodeNameTaken, "the name %q has just been taken", i.Name)
	} else if parent, _ := instance.SplitName(i.Name); parent != "" && errors.Is(err, store.ErrBusy) {
		return Operation{}, busy(err, parent)
	} else if parent != "" && errors.Is(err, store.ErrNotFound) {
		return Operation{}, instance.Errorf(instance.CodeNotFound, "%q has just been deleted", parent)
	} else if err != nil {
		return Operation{}, err
	}
	s.recorded(op)
	return op, nil
}

// DriftRequest settles the difference between an instance and what was asked.
type DriftRequest struct {
	Name   string
	Kind   instance.Kind
	Accept bool // keep what is, instead of restoring what was asked
}

// planDrift checks how to settle a drift (EF-35). It changes nothing.
func (s *Service) planDrift(ctx context.Context, req DriftRequest) (changePlan, store.Instance, error) {
	v, err := s.look(ctx)
	if err != nil {
		return changePlan{}, store.Instance{}, err
	}
	target, err := v.own(req.Name)
	if err == nil && target.changing && target.doing == "" { // an operation ended while we looked
		time.Sleep(2 * time.Millisecond) // more than the precision of the state
		if v, err = s.look(ctx); err != nil {
			return changePlan{}, store.Instance{}, err
		}
		target, err = v.own(req.Name)
	}
	out := changePlan{target: target}
	if err != nil {
		return out, store.Instance{}, err
	}
	i := *target.record
	switch {
	case target.changing:
		return out, i, busy(err, target.Name)
	case target.Drift == "":
		return out, i, invalid("%q is as it was asked: there is nothing to settle", target.Name)
	}
	if err := s.reachable(ctx, i); err != nil {
		return out, i, err
	}
	lost := target.actual == instance.Absent
	if req.Accept {
		if lost {
			return out, i, invalid("%q no longer exists in %s: restore it, or delete it here too", target.Name, instance.EngineOf(target.Kind))
		}
		if name := target.observed.Name; name != i.Name {
			if err := checkInstanceName(name); err != nil {
				return out, i, err
			}
		}
		return out, s.accepted(&out, i, target), nil
	}
	settings := lost || reconcile.SettingsDrift(i, target.observed)
	verb := "restore"
	if lost {
		verb = "create again"
	}
	if settings {
		action := fmt.Sprintf("%s %s with its settings", verb, target.Name)
		if target.Kind == instance.Container && !lost {
			action += ", in a new container: the files outside its volumes are lost"
		}
		out.actions = append(out.actions, action)
		if !lost {
			out.changes = undone(i, target.observed)
			out.actions = append(out.actions, differences("put back", reconcile.Actual(i, target.observed), i.Spec, out.changes)...)
		}
		if target.runs() {
			lines, inside, more := v.touched(target, instance.Restart)
			out.actions, out.stops, out.more = append(out.actions, lines...), append([]string{target.Name}, inside...), more
		}
	}
	if children := v.children(target.ID); lost && target.Kind == instance.VM && len(children) > 0 {
		out.actions = append(out.actions, "what ran inside it is lost with its disk: it will be missing")
	}
	out.actions = append(out.actions, map[bool]string{true: "start ", false: "stop "}[i.Wanted == instance.Running]+target.Name)
	now := time.Now().UTC().Truncate(time.Millisecond)
	first := newOperation(ctx, i, instance.Restore, store.Params{Force: settings, Restart: target.runs()}, now)
	out.steps = []store.Step{{Operation: first}}
	if !settings || target.Kind != instance.Container || lost {
		return out, i, nil
	}
	after := first.ID
	for _, other := range v.sharers([]Instance{target}) {
		if other.Ownership != Managed {
			return out, i, instance.Errorf(instance.CodeReadOnly,
				"the container %q uses the network of %q, and would lose it: VirtualFleet did not create it, so it cannot start it again", other.Name, target.Name)
		}
		out.actions = append(out.actions, fmt.Sprintf("recreate %s, which uses its network", other.Name))
		op := newOperation(ctx, *other.record, instance.Restore, store.Params{Reattach: true, Restart: other.runs(), After: []string{after}}, now)
		out.steps, after = append(out.steps, store.Step{Operation: op}), op.ID
		if other.runs() {
			out.stops = append(out.stops, other.Name)
		}
	}
	return out, i, nil
}

// undone lists what goes back to what was asked. A container is always replaced.
func undone(i store.Instance, o instance.Observed) []instance.Changed {
	now := reconcile.Actual(i, o)
	out := instance.Compare(i.Kind, now, i.Spec)
	out = hideSecrets(out, now, i.Spec)
	if o.Name != i.Name {
		out = append(out, instance.Changed{Setting: "name", Before: quoted(o.Name), After: quoted(i.Name)})
	}
	for n := range out {
		out[n].Effect = map[bool]instance.Effect{true: instance.Recreate, false: instance.Reboot}[i.Kind == instance.Container]
	}
	return out
}

// differences says in words what a drift changed, from one spec to another.
func differences(verb string, from, to instance.Spec, changes []instance.Changed) []string {
	var out []string
	for _, c := range changes {
		switch c.Setting {
		case "name":
		case "env": // the names only: the values may be secret
			out = append(out, fmt.Sprintf("%s the variables %s", verb, strings.Join(reconcile.DifferentVariables(from, to), ", ")))
		case "mounts":
			out = append(out, fmt.Sprintf("%s volumes %s, not %s", verb, reconcile.Describe(to, c.Setting), reconcile.Describe(from, c.Setting)))
		default:
			out = append(out, fmt.Sprintf("%s %s %s, not %s", verb, c.Setting, reconcile.Describe(to, c.Setting), reconcile.Describe(from, c.Setting)))
		}
	}
	return out
}

func quoted(s string) json.RawMessage {
	out, err := json.Marshal(s)
	if err != nil {
		panic(err) // a text
	}
	return out
}

// accepted makes what was asked match what the engine has.
func (s *Service) accepted(p *changePlan, i store.Instance, target Instance) store.Instance {
	o := target.observed
	note := func(format string, args ...any) { p.actions = append(p.actions, fmt.Sprintf(format, args...)) }
	if o.Name != i.Name {
		note("call it %s", o.Name)
		i.Name = o.Name
	}
	now := reconcile.Actual(i, o)
	for name := range now.EnvSecrets {
		if value, there := now.Env[name]; !there || value != i.Spec.Env[name] { // it has another value now
			delete(now.EnvSecrets, name)
			note("no longer take %s from a secret", name)
		}
	}
	p.changes = append(p.changes, instance.Compare(i.Kind, i.Spec, now)...)
	p.changes = hideSecrets(p.changes, i.Spec, now)
	for n := range p.changes {
		p.changes[n].Effect = instance.Live // it is so already
	}
	p.actions = append(p.actions, differences("keep", i.Spec, now, p.changes)...)
	i.Spec = now
	if reconcile.StateDrifts(i, target.actual) {
		wanted := instance.Stopped
		if target.runs() {
			wanted = instance.Running
		}
		note("keep it %s", wanted)
		i.Wanted = wanted
	}
	i.Drift = ""
	return i
}

// PlanDrift says what SettleDrift would do.
func (s *Service) PlanDrift(ctx context.Context, req DriftRequest) (Plan, error) {
	p, _, err := s.planDrift(ctx, req)
	return p.plan(), err
}

// SettleDrift accepts what changed outside VirtualFleet, or restores what was asked.
// There is no operation when only the state had to change.
func (s *Service) SettleDrift(ctx context.Context, req DriftRequest) (*Operation, error) {
	p, i, err := s.planDrift(ctx, req)
	if err != nil {
		return nil, err
	}
	if !req.Accept {
		op, err := s.begin(ctx, p.steps)
		return &op, err
	}
	switch err := s.store.Update(ctx, i); {
	case errors.Is(err, store.ErrBusy):
		return nil, busy(err, req.Name)
	case errors.Is(err, store.ErrNameTaken):
		return nil, instance.Errorf(instance.CodeNameTaken, "another instance is already called %q", i.Name)
	case err != nil:
		return nil, err
	}
	s.notifier().DriftChanged(i, "")
	s.router.wake()
	return nil, nil //nolint:nilnil // no operation is an answer
}
