package core

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	maxSnapshots  = 20 // each one slows the disks a little
	snapshotsKept = 7 * day
)

// Snapshot is what a VM was at one moment.
type Snapshot struct {
	store.Snapshot
	Instance string
	Status   SnapshotStatus
	// Frozen says that the guest had written everything, and Off that it did not run.
	Frozen, Off bool
	Parent      string   // the name of the one before it
	Current     bool     // the VM goes on from this one
	NeededBy    []string // those to delete before it, by name
}

// SnapshotStatus says whether a snapshot can be used.
type SnapshotStatus string

// The statuses of a snapshot.
const (
	SnapshotReady SnapshotStatus = "ready"
	SnapshotBusy  SnapshotStatus = "busy" // being made or deleted
	SnapshotLost  SnapshotStatus = "lost" // its engine no longer has it
	// SnapshotUnknown is when the engine does not answer.
	SnapshotUnknown SnapshotStatus = "unknown"
)

// SnapshotRequest names a snapshot of an instance.
type SnapshotRequest struct {
	Instance string
	Name     string
	NoSafety bool // to go back without keeping what is there
	Restart  bool // the instance may stop
}

// Snapshots lists those of an instance, or of all without a name, newest first.
func (s *Service) Snapshots(ctx context.Context, name string) ([]Snapshot, error) {
	if name != "" {
		i, err := s.record(ctx, name)
		if err != nil {
			return nil, err
		}
		return s.snapshotsOf(ctx, i)
	}
	all, err := s.store.Snapshots(ctx, "")
	if err != nil {
		return nil, err
	}
	var out []Snapshot
	seen := map[string]bool{}
	for _, one := range all {
		if seen[one.InstanceID] {
			continue
		}
		seen[one.InstanceID] = true
		i, err := s.store.InstanceByID(ctx, one.InstanceID)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		list, err := s.snapshotsOf(ctx, i)
		if err != nil {
			return nil, err
		}
		out = append(out, list...)
	}
	slices.SortStableFunc(out, func(a, b Snapshot) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out, nil
}

// record finds an instance that VirtualFleet manages.
func (s *Service) record(ctx context.Context, name string) (store.Instance, error) {
	i, err := s.store.InstanceByName(ctx, name)
	if errors.Is(err, store.ErrNotFound) {
		return i, instance.Errorf(instance.CodeNotFound, "VirtualFleet manages no instance named %q", name)
	}
	return i, err
}

func (s *Service) snapshotsOf(ctx context.Context, i store.Instance) ([]Snapshot, error) {
	list, err := s.store.Snapshots(ctx, i.ID)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	open, err := s.store.Open(ctx)
	if err != nil {
		return nil, err
	}
	target, err := s.store.Managed(ctx, i.ID)
	if err != nil {
		return nil, err
	}
	seen, failure := s.agent.Snapshots(ctx, target)
	out := make([]Snapshot, 0, len(list))
	for _, one := range slices.Backward(list) {
		item := Snapshot{Snapshot: one, Instance: i.Name, Status: SnapshotLost}
		if at := slices.IndexFunc(seen, func(o instance.Snapshotted) bool { return o.ID == one.ID }); at >= 0 {
			item.Status, item.Frozen, item.Off = SnapshotReady, seen[at].Frozen, seen[at].Off
		} else if failure != nil && instance.CodeOf(failure) != instance.CodeNotFound {
			item.Status = SnapshotUnknown
		}
		for _, op := range open {
			making := op.Action != instance.Revert && op.Params.Snapshot == one.ID
			if making || op.Action == instance.Revert && op.Params.Safety == one.ID {
				item.Status = SnapshotBusy
			}
		}
		out = append(out, item)
	}
	tree(out, seen)
	return out, nil
}

// tree tells which snapshots cannot go yet. The files of one are merged with those of
// what came after: that needs a single thing after it, another one or the VM itself.
func tree(list []Snapshot, seen []instance.Snapshotted) {
	at := func(id string) int { return slices.IndexFunc(list, func(o Snapshot) bool { return o.ID == id }) }
	for _, one := range seen {
		i := at(one.ID)
		if i < 0 {
			continue
		}
		list[i].Current = one.Current
		var after []string
		for _, o := range seen {
			if j := at(o.ID); o.Parent == one.ID && j >= 0 {
				after = append(after, list[j].Name)
			}
		}
		if len(after) > 1 || len(after) == 1 && one.Current {
			list[i].NeededBy = after
		}
		if j := at(one.Parent); j >= 0 {
			list[i].Parent = list[j].Name
		}
	}
}

// snapshotTarget finds an instance and one of its snapshots.
func (s *Service) snapshotTarget(ctx context.Context, req SnapshotRequest) (store.Instance, Snapshot, []Snapshot, error) {
	i, err := s.record(ctx, req.Instance)
	if err != nil {
		return i, Snapshot{}, nil, err
	}
	list, err := s.snapshotsOf(ctx, i)
	if err != nil {
		return i, Snapshot{}, nil, err
	}
	at := slices.IndexFunc(list, func(o Snapshot) bool { return o.Name == req.Name })
	if at < 0 {
		return i, Snapshot{}, nil, instance.Errorf(instance.CodeNotFound, "%q has no snapshot named %q", i.Name, req.Name)
	}
	return i, list[at], list, nil
}

// checkSnapshotted says why an instance cannot have a snapshot.
func (s *Service) checkSnapshotted(ctx context.Context, i store.Instance, count int) error {
	if i.Kind != instance.VM {
		return invalid("only VMs have snapshots: make a backup of %q instead", i.Name)
	}
	if d := slices.IndexFunc(i.Spec.Disks, func(d *instance.Disk) bool { return d.Owner != "" }); d >= 0 {
		return invalid("the disk %s of %q goes from one version of its app to the next, and cannot go back: make a backup instead", i.Spec.Disks[d].Name, i.Name)
	}
	if count >= maxSnapshots {
		return invalid("%q has %d snapshots, which is the most: delete one first", i.Name, count)
	}
	target, err := s.store.Managed(ctx, i.ID)
	if err != nil {
		return err
	}
	return s.agent.CheckSnapshot(ctx, target)
}

// AddSnapshot keeps the disks of a VM as they are.
func (s *Service) AddSnapshot(ctx context.Context, req SnapshotRequest) (Operation, error) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	if err := checkName("snapshot", req.Name); err != nil {
		return Operation{}, err
	}
	i, err := s.record(ctx, req.Instance)
	if err != nil {
		return Operation{}, err
	}
	list, err := s.store.Snapshots(ctx, i.ID)
	if err != nil {
		return Operation{}, err
	}
	if err := s.checkSnapshotted(ctx, i, len(list)); err != nil {
		return Operation{}, err
	}
	added := store.Snapshot{ID: uuid.NewV7().String(), InstanceID: i.ID, Name: req.Name, Spec: i.Spec, CreatedAt: now}
	return s.beginSnapshot(ctx, &added, store.Step{Operation: newOperation(ctx, i, instance.Snapshot, store.Params{Snapshot: added.ID}, now)})
}

func (s *Service) beginSnapshot(ctx context.Context, added *store.Snapshot, step store.Step) (Operation, error) {
	op := step.Operation
	if err := s.checkNotCopied(ctx, op.InstanceID, op.Instance); err != nil {
		return Operation{}, err
	}
	switch err := s.store.BeginSnapshot(ctx, added, step); {
	case errors.Is(err, store.ErrNameTaken):
		return Operation{}, instance.Errorf(instance.CodeNameTaken, "%q already has a snapshot named %q", op.Instance, added.Name)
	case errors.Is(err, store.ErrBusy), errors.Is(err, store.ErrAdopting):
		return Operation{}, busy(err, op.Instance)
	case errors.Is(err, store.ErrNotFound):
		return Operation{}, instance.Errorf(instance.CodeNotFound, "%q has just been deleted", op.Instance)
	case err != nil:
		return Operation{}, err
	}
	s.recorded(op)
	return op, nil
}

// revertPlan is what going back to a snapshot takes.
type revertPlan struct {
	Plan
	target store.Instance
	spec   instance.Spec
	to     Snapshot
	first  *store.Snapshot
}

// PlanRevert tells what RevertSnapshot would do.
func (s *Service) PlanRevert(ctx context.Context, req SnapshotRequest) (Plan, error) {
	p, err := s.planRevert(ctx, req)
	return p.Plan, err
}

func (s *Service) planRevert(ctx context.Context, req SnapshotRequest) (revertPlan, error) {
	i, to, list, err := s.snapshotTarget(ctx, req)
	out := revertPlan{target: i, to: to}
	if err != nil {
		return out, err
	}
	switch {
	case to.Status == SnapshotLost:
		return out, instance.Errorf(instance.CodeNotFound, "libvirt no longer has the snapshot %q: there is nothing to go back to", to.Name)
	case to.Status == SnapshotUnknown:
		return out, instance.Errorf(instance.CodeUnavailable, "%s does not answer", instance.EngineOf(i.Kind))
	case to.Status == SnapshotBusy:
		return out, instance.Errorf(instance.CodeBusy, "the snapshot %q is being made or deleted", to.Name)
	case req.NoSafety && i.Spec.Protected:
		return out, instance.Errorf(instance.CodeProtected, "%q is protected: what it holds must be kept first", i.Name)
	}
	v, err := s.look(ctx)
	if err != nil {
		return out, err
	}
	seen, err := v.own(i.Name)
	if err != nil {
		return out, err
	}
	if seen.actual == instance.Absent {
		return out, instance.Errorf(instance.CodeNotFound, "the VM of %q no longer exists", i.Name)
	}
	out.spec = to.Spec.Clone()
	// These are about the instance, not about what it holds.
	out.spec.Description, out.spec.Tags, out.spec.Protected = i.Spec.Description, i.Spec.Tags, i.Spec.Protected
	keepReserved(i.Spec, &out.spec)
	if err := s.checkVMPorts(ctx, v, i.ID, out.spec.Ports); err != nil {
		return out, err
	}

	if seen.runs() {
		out.Actions, out.Interrupts = append(out.Actions, "stop the VM "+i.Name), append(out.Interrupts, i.Name)
		lines, inside, more := v.touched(seen, instance.Restart)
		out.Actions, out.Interrupts, out.Unlisted = append(out.Actions, lines...), append(out.Interrupts, inside...), more
	}
	if req.NoSafety {
		out.Warnings = append(out.Warnings, fmt.Sprintf("what %s wrote since %s will be lost for good", i.Name, to.CreatedAt.Format(time.RFC3339)))
	} else {
		if err := s.checkSnapshotted(ctx, i, len(list)); err != nil {
			return out, err
		}
		now := time.Now().UTC().Truncate(time.Millisecond)
		out.first = &store.Snapshot{
			ID: uuid.NewV7().String(), InstanceID: i.ID, Name: "before-" + now.Local().Format("20060102-150405"), Spec: i.Spec, Auto: true,
			CreatedAt: now, ExpiresAt: now.Add(snapshotsKept),
		}
		out.Actions = append(out.Actions, fmt.Sprintf("keep what it holds now in another snapshot, for %d days", int(snapshotsKept/day)))
	}
	out.Actions = append(out.Actions, fmt.Sprintf("give it back its disks and its settings of %s", to.CreatedAt.Format(time.RFC3339)))
	if i.Wanted == instance.Running {
		out.Actions = append(out.Actions, "start the VM "+i.Name)
	}
	out.Changes = instance.Compare(i.Kind, i.Spec, out.spec)
	hidePassword(out.Changes)
	for _, d := range i.Spec.Disks {
		if !slices.ContainsFunc(out.spec.Disks, func(o *instance.Disk) bool { return o.Name == d.Name }) {
			out.Warnings = append(out.Warnings, fmt.Sprintf("the disk %s was added since: it leaves %s, and its volume stays in the storage", d.Name, i.Name))
		}
	}
	return out, nil
}

// RevertSnapshot gives a VM the disks and the settings that it had.
func (s *Service) RevertSnapshot(ctx context.Context, req SnapshotRequest) (Operation, error) {
	p, err := s.planRevert(ctx, req)
	if err != nil {
		return Operation{}, err
	}
	if len(p.Interrupts) > 0 && !req.Restart {
		return Operation{}, changePlan{stops: p.Interrupts, more: p.Unlisted}.needsRestart()
	}
	params := store.Params{Snapshot: p.to.ID}
	if p.first != nil {
		params.Safety = p.first.ID
	}
	op, err := s.beginSnapshot(ctx, p.first, store.Step{
		Operation: newOperation(ctx, p.target, instance.Revert, params, time.Now().UTC().Truncate(time.Millisecond)), Spec: &p.spec,
	})
	op.Warnings = p.Warnings
	return op, err
}

// checkDrop says why a snapshot cannot be deleted.
func (s *Service) checkDrop(ctx context.Context, i store.Instance, one Snapshot) error {
	switch {
	case one.Status == SnapshotBusy:
		return instance.Errorf(instance.CodeBusy, "the snapshot %q is being made or deleted", one.Name)
	case one.Status == SnapshotUnknown:
		return instance.Errorf(instance.CodeUnavailable, "%s does not answer", instance.EngineOf(i.Kind))
	case len(one.NeededBy) > 0 && one.Current:
		return invalid("%q went back to the snapshot %q, and others came after it: delete them first (%s)", i.Name, one.Name, strings.Join(one.NeededBy, ", "))
	case len(one.NeededBy) > 0:
		return invalid("several snapshots of %q come from %q: delete all but one of them first (%s)", i.Name, one.Name, strings.Join(one.NeededBy, ", "))
	}
	target, err := s.store.Managed(ctx, i.ID)
	if err != nil {
		return err
	}
	return s.agent.CheckDropSnapshot(ctx, target, one.ID)
}

// PlanDeleteSnapshot tells what DeleteSnapshot would do.
func (s *Service) PlanDeleteSnapshot(ctx context.Context, req SnapshotRequest) (Plan, error) {
	i, one, _, err := s.snapshotTarget(ctx, req)
	if err == nil {
		err = s.checkDrop(ctx, i, one)
	}
	if err != nil {
		return Plan{}, err
	}
	return Plan{Actions: []string{fmt.Sprintf("delete the snapshot %s of %s, which keeps what it holds now", one.Name, i.Name)}}, nil
}

// DeleteSnapshot makes it impossible to go back to one. The VM does not change.
func (s *Service) DeleteSnapshot(ctx context.Context, req SnapshotRequest) (Operation, error) {
	i, one, _, err := s.snapshotTarget(ctx, req)
	if err == nil {
		err = s.checkDrop(ctx, i, one)
	}
	if err != nil {
		return Operation{}, err
	}
	return s.dropSnapshot(ctx, i, one.ID)
}

func (s *Service) dropSnapshot(ctx context.Context, i store.Instance, id string) (Operation, error) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	return s.beginSnapshot(ctx, nil, store.Step{Operation: newOperation(ctx, i, instance.DropSnapshot, store.Params{Snapshot: id}, now)})
}

// checkNoSnapshots protects the files that the snapshots of an instance need.
func (s *Service) checkNoSnapshots(ctx context.Context, id, name, what string) error {
	list, err := s.store.Snapshots(ctx, id)
	if err != nil || len(list) == 0 {
		return err
	}
	return invalid("%q has snapshots, which need its disks as they are: delete them first (%d) to %s", name, len(list), what)
}

// retireSnapshots deletes those made before going back to another one: after a while,
// or at once if they were never made.
func (k *keeper) retireSnapshots(ctx context.Context) error {
	s := k.service
	all, err := s.store.Snapshots(ctx, "")
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, one := range all {
		if !one.Auto || seen[one.InstanceID] {
			continue
		}
		seen[one.InstanceID] = true
		i, err := s.store.InstanceByID(ctx, one.InstanceID)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		list, err := s.snapshotsOf(ctx, i)
		if err != nil {
			return err
		}
		for _, o := range list {
			switch {
			case o.Auto && o.Status == SnapshotLost:
				if err := s.store.DeleteSnapshot(ctx, o.ID); err != nil {
					return err
				}
			case o.Auto && o.Status == SnapshotReady && time.Now().After(o.ExpiresAt) && s.checkDrop(ctx, i, o) == nil:
				if _, err := s.dropSnapshot(ctx, i, o.ID); err != nil && instance.CodeOf(err) != instance.CodeBusy {
					return err
				}
			}
		}
	}
	return nil
}
