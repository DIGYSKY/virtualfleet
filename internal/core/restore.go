package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// RestoreRequest gives the data of a backup back.
type RestoreRequest struct {
	ID string // of the backup
	// As is the name of a new instance. When it is empty, the data goes back to where
	// it comes from, or to a new instance of the same name when that one is gone.
	As    string
	Group string // of a new instance, the one of the backup when empty
	// NoSafety replaces the data without saving first what is there.
	NoSafety bool
	Restart  bool // accept that what runs stops for a while
	// Export only loads the export of the backup, in the database of the instance that it
	// comes from, or of another one, Into. That one keeps its settings.
	Export bool
	Into   string
	// File only puts this file, or this directory, back where it was in the instance.
	File string
}

// restorePlan is a restore that was checked.
type restorePlan struct {
	backup   Backup
	target   store.Instance
	group    store.Group
	beside   bool
	params   store.Params
	spec     instance.Spec
	safety   *store.Backup // nil without one
	sharers  []Instance    // that use the network of the target
	actions  []string
	stops    []string
	warnings []string
}

func (p restorePlan) plan() Plan {
	return Plan{Actions: p.actions, Interrupts: p.stops, Warnings: p.warnings}
}

// PlanRestoreBackup says what RestoreBackup would do (C-05).
func (s *Service) PlanRestoreBackup(ctx context.Context, req RestoreRequest) (Plan, error) {
	p, err := s.planRestore(ctx, req)
	return p.plan(), err
}

// RestoreBackup makes an instance of a backup, or gives its data back to the one that it
// comes from.
func (s *Service) RestoreBackup(ctx context.Context, req RestoreRequest) (Operation, error) {
	p, err := s.planRestore(ctx, req)
	if err != nil {
		return Operation{}, err
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	if err := s.ensureNetwork(ctx, p.group, p.target.Kind, p.spec); err != nil {
		return Operation{}, err
	}
	if p.beside {
		i := p.target
		i.CreatedAt = now
		op, err := s.create(ctx, i, newOperation(ctx, i, instance.Create, p.params, now))
		op.Warnings = p.warnings
		return op, err
	}
	if len(p.stops) > 0 && !req.Restart {
		return Operation{}, changePlan{stops: p.stops}.needsRestart()
	}

	s.keeper.schedules.Lock() // the backup to make first must not be judged before its operation exists
	defer s.keeper.schedules.Unlock()
	op := newOperation(ctx, p.target, instance.Recover, p.params, now)
	if p.safety != nil {
		p.safety.OperationID, p.safety.CreatedAt = op.ID, now
		if err := s.store.AddBackups(ctx, *p.safety); err != nil {
			return Operation{}, err
		}
	}
	steps := []store.Step{{Operation: op, Spec: &p.spec}}
	if req.Export || req.File != "" {
		steps[0].Spec = nil
	}
	for _, i := range p.sharers {
		next := newOperation(ctx, *i.record, instance.Restore, store.Params{Reattach: true, Restart: i.runs(), After: []string{op.ID}}, now)
		steps = append(steps, store.Step{Operation: next})
	}
	if op, err = s.begin(ctx, steps); err != nil {
		if p.safety != nil {
			err = errors.Join(err, s.store.DeleteBackup(context.WithoutCancel(ctx), p.safety.ID))
		}
		return Operation{}, err
	}
	op.Warnings = p.warnings
	return op, nil
}

func (s *Service) planRestore(ctx context.Context, req RestoreRequest) (restorePlan, error) {
	var out restorePlan
	b, err := s.Backup(ctx, req.ID)
	if err != nil {
		return out, err
	}
	out.backup = b
	switch {
	case b.StateBackup():
		return out, invalid("this is the state of VirtualFleet: restore it with \"vfctl restore-state\", while the server is stopped")
	case b.Status != store.BackupSucceeded:
		return out, invalid("this backup did not end well: there is nothing to restore")
	case req.File != "":
		return out, s.planFile(ctx, &out, req)
	case req.Export:
		return out, s.planLoad(ctx, &out, req)
	case req.Into != "":
		return out, invalid("only an export goes into another instance that exists: ask for the export, or give the name of a new instance")
	}
	from, err := s.archive(ctx, b.Backup)
	if err != nil {
		return out, err
	}
	m, err := s.agent.ReadArchive(ctx, from)
	if err != nil {
		return out, err
	}
	v, err := s.look(ctx)
	if err != nil {
		return out, err
	}
	out.params.Backup = b.ID
	if b.Error != "" {
		out.warnings = append(out.warnings, "the last check of this backup failed: "+b.Error)
	}
	current, err := s.store.InstanceByID(ctx, b.InstanceID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		req.As = cmp.Or(req.As, m.Name)
		return out, s.planBeside(ctx, &out, req, m, v)
	case err != nil:
		return out, err
	case req.As != "" && req.As != current.Name:
		return out, s.planBeside(ctx, &out, req, m, v)
	}
	if req.Group != "" && req.Group != current.Group {
		return out, invalid("a restore in place leaves %q in its group: move it afterwards", current.Name)
	}
	return out, s.planInPlace(ctx, &out, req, m, v, current, from)
}

// withDisks adds the disks that the settings do not tell: those that an adopted VM
// had, which the copy owns.
func withDisks(spec instance.Spec, m backup.Manifest) instance.Spec {
	out := spec.Clone()
	for _, p := range m.Parts {
		if p.Kind == backup.Disk && p.Name != "" && !slices.ContainsFunc(out.Disks, func(d *instance.Disk) bool { return d.Name == p.Name }) {
			out.Disks = append(out.Disks, &instance.Disk{Name: p.Name, Size: p.Capacity})
		}
	}
	return out
}

// planBeside makes another instance of a backup.
func (s *Service) planBeside(ctx context.Context, out *restorePlan, req RestoreRequest, m backup.Manifest, v view) error {
	out.beside = true
	r := CreateRequest{Name: req.As, Kind: m.Kind, Group: cmp.Or(req.Group, m.Group), Spec: withDisks(m.Spec, m)}
	if parent, _ := instance.SplitName(r.Name); parent != "" {
		return invalid("a backup is restored on the node, not inside %q: give a name without a slash", parent)
	}
	if err := checkInstanceName(r.Name); err != nil {
		return err
	}
	var err error
	if out.group, err = s.findGroup(ctx, r.Group); instance.CodeOf(err) == instance.CodeNotFound && req.Group == "" {
		out.warnings = append(out.warnings, fmt.Sprintf("the group %s no longer exists: %s goes in the group %s", r.Group, r.Name, instance.DefaultGroup))
		r.Group = instance.DefaultGroup
		out.group, err = s.findGroup(ctx, r.Group)
	}
	if err != nil {
		return err
	}
	secrets, err := s.currentSecrets(ctx, r.Group, &r.Spec)
	if err != nil {
		return err
	}
	out.warnings = append(out.warnings, secrets...)
	nets, err := s.groupNetworks(ctx)
	if err != nil {
		return err
	}
	network := vmNetwork(r.Spec)
	if err := nets.bringBack(out.group, r.Kind, r.Name, &r.Spec, v); err != nil {
		return err
	}
	if vmNetwork(r.Spec) != network {
		r.Spec.ReservedIP = ""
	}
	if r.Kind == instance.Container && len(r.Spec.NICs) > 0 {
		list, _ := s.agent.Networks(ctx)
		r.Spec.NICs = slices.DeleteFunc(r.Spec.NICs, func(name string) bool {
			gone := !slices.ContainsFunc(list, func(n instance.Network) bool { return n.Engine == instance.Docker && n.Name == name })
			if gone {
				out.warnings = append(out.warnings, fmt.Sprintf("the network %s no longer exists: %s comes back without it", name, r.Name))
			}
			return gone
		})
	}
	for _, i := range v.instances {
		if i.Name == r.Name {
			return nameTaken(i, s.agent.Info(ctx).Node)
		}
	}
	// It takes the place of the one that is gone, or lives next to it.
	alone := !out.backup.Exists && r.Name == m.Name
	kept := r.Spec.Clone()
	notes := unshare(&r)
	if alone {
		notes = nil
		for _, d := range kept.Disks {
			d.Owner = "" // the app made another one since
		}
		if err := s.freshVolumes(ctx, r, &kept); err != nil {
			return err
		}
		r.Spec = kept
	} else if err := s.freshVolumes(ctx, r, &r.Spec); err != nil {
		return err
	}
	for n, mount := range m.Spec.Mounts {
		if m.Kind == instance.Container && r.Spec.Mounts[n].Source != mount.Source {
			if out.params.Renamed == nil {
				out.params.Renamed = map[string]string{}
			}
			out.params.Renamed[mount.Source] = r.Spec.Mounts[n].Source
		}
	}

	ports := r.Spec.Ports
	if m.Kind == instance.VM {
		err = s.checkVMPorts(ctx, v, "", ports)
	} else {
		var more []string
		more, err = s.checkContainerPorts(ctx, v, "", "", nil, ports)
		out.warnings = append(out.warnings, more...)
	}
	if err != nil {
		return err
	}
	there, err := s.existing(ctx, out.group, m.Kind, r.Spec)
	if err != nil {
		return err
	}
	err = s.agent.Validate(ctx, instance.Managed{}, m.Kind, withoutSource(m.Kind, there), nil)
	if there.ReservedIP != "" && (err != nil || v.checkAddress("", "", there) != nil) {
		// Someone may have its address since: that is no reason to lose the rest.
		out.warnings = append(out.warnings, fmt.Sprintf("the address %s can no longer be reserved: the network chooses the one of %s", there.ReservedIP, r.Name))
		there.ReservedIP, r.Spec.ReservedIP = "", ""
		err = s.agent.Validate(ctx, instance.Managed{}, m.Kind, withoutSource(m.Kind, there), nil)
	}
	if err != nil {
		return err
	}
	if err := s.checkSpace(ctx, m.Kind, instance.Spec{}, withoutSource(m.Kind, r.Spec)); err != nil {
		return err
	}
	out.warnings = append(out.warnings, s.memoryWarning(v, r.Name, "", 0, r.Spec.Memory)...)
	out.warnings = append(out.warnings, m.Warnings...)
	kind := describeKind(m.Kind)
	out.actions = append([]string{fmt.Sprintf("create %s %s in the group %s, from the backup of %s made on %s", kind, r.Name, r.Group, m.Name, m.CreatedAt.Format(time.RFC3339))}, notes...)
	out.actions = append(out.actions, fmt.Sprintf("start %s %s", kind, r.Name))
	out.target = store.Instance{ID: uuid.NewV4().String(), Kind: m.Kind, Name: r.Name, Group: r.Group, Spec: r.Spec, Wanted: instance.Running}
	out.spec = r.Spec
	return s.checkRoom(ctx, []store.Instance{out.target})
}

// withoutSource leaves out where the disk of a VM came from: the backup has it.
func withoutSource(kind instance.Kind, spec instance.Spec) instance.Spec {
	if kind == instance.VM {
		spec.Source, spec.Image = instance.SourceNetwork, ""
	}
	return spec
}

// freshVolumes makes sure that a new container gets no volume that exists.
func (s *Service) freshVolumes(ctx context.Context, renamed CreateRequest, spec *instance.Spec) error {
	if renamed.Kind != instance.Container {
		return nil
	}
	existing, failures := s.agent.Volumes(ctx, instance.Managed{})
	if failure := failures[instance.Docker]; failure != "" && len(spec.Mounts) > 0 {
		return instance.Errorf(instance.CodeUnavailable, "the volumes of docker cannot be listed: %s", failure)
	}
	there := func(name string) bool {
		return slices.ContainsFunc(existing, func(e instance.Volume) bool { return e.Engine == instance.Docker && e.Name == name })
	}
	for n := range spec.Mounts {
		if there(spec.Mounts[n].Source) { // kept when the instance was deleted
			spec.Mounts[n].Source = renamed.Spec.Mounts[n].Source
		}
		if there(spec.Mounts[n].Source) {
			return instance.Errorf(instance.CodeNameTaken, "docker already has a volume named %q: choose another name for the instance", spec.Mounts[n].Source)
		}
	}
	return nil
}

// planInPlace gives its data back to an instance.
func (s *Service) planInPlace(ctx context.Context, out *restorePlan, req RestoreRequest, m backup.Manifest, v view, i store.Instance, from agent.Archive) error {
	at := slices.IndexFunc(v.instances, func(o Instance) bool { return o.ID == i.ID })
	if at < 0 {
		return instance.Errorf(instance.CodeNotFound, "%q has just been deleted", i.Name)
	}
	seen := v.instances[at]
	switch {
	case seen.State == instance.Unknown:
		return instance.Errorf(instance.CodeUnavailable, "%s does not answer", instance.EngineOf(i.Kind))
	case len(v.group(i.ID)) > 1:
		return invalid("%q has replicas, which would keep running on the data being replaced: bring it back to one instance first, or restore the backup under another name", i.Name)
	case req.NoSafety && i.Spec.Protected:
		return instance.Errorf(instance.CodeProtected, "%q is protected: what it holds must be saved first", i.Name)
	}
	if err := s.checkNoSnapshots(ctx, i.ID, i.Name, "restore it in place"); err != nil {
		return err
	}
	spec := withDisks(m.Spec, m)
	// These are about the instance, not about what it holds.
	spec.Description, spec.Tags, spec.Protected = i.Spec.Description, i.Spec.Tags, i.Spec.Protected
	// So is where it stands among the others.
	spec.After, spec.Delay = i.Spec.After, i.Spec.Delay
	// An older backup does not turn off what was chosen since.
	spec.BackupExport, spec.BackupExportTimeout = i.Spec.BackupExport, i.Spec.BackupExportTimeout

	var err error
	if out.group, err = s.findGroup(ctx, i.Group); err != nil {
		return err
	}
	secrets, err := s.currentSecrets(ctx, i.Group, &spec)
	if err != nil {
		return err
	}
	out.warnings = append(out.warnings, secrets...)
	nets, err := s.groupNetworks(ctx)
	if err != nil {
		return err
	}
	if err := nets.bringBack(out.group, i.Kind, i.Name, &spec, v); err != nil {
		return err
	}
	keepReserved(i.Spec, &spec)
	if i.Kind == instance.VM {
		err = s.checkVMPorts(ctx, v, i.ID, spec.Ports)
	} else {
		var more []string
		more, err = s.checkContainerPorts(ctx, v, i.ID, "", i.Spec.Ports, spec.Ports)
		out.warnings = append(out.warnings, more...)
	}
	if err != nil {
		return err
	}
	before := i.Spec.Clone()
	there, err := s.existing(ctx, out.group, i.Kind, spec)
	if err != nil {
		return err
	}
	if err := s.agent.Validate(ctx, instance.Managed{}, i.Kind, withoutSource(i.Kind, there), &before); err != nil {
		return err
	}
	target, err := s.store.Managed(ctx, i.ID)
	if err != nil {
		return err
	}
	if err := s.agent.CheckRecover(ctx, agent.Order{
		ID: uuid.NewV7().String(), Action: instance.Recover, Target: target, Spec: spec, Before: before, Group: i.Group, Archive: &from,
		Running: i.Wanted == instance.Running, StopTimeout: driver.DefaultStopTimeout,
	}); err != nil {
		return err
	}
	for _, o := range v.sharers([]Instance{seen}) {
		if o.Ownership != Managed {
			return instance.Errorf(instance.CodeReadOnly,
				"the container %q uses the network of %q, and would lose it: VirtualFleet did not create it, so it cannot start it again", o.Name, i.Name)
		}
		out.sharers = append(out.sharers, o)
	}
	if err := s.warnApp(ctx, out, i); err != nil {
		return err
	}

	kind := describeKind(i.Kind)
	if seen.runs() {
		out.actions, out.stops = append(out.actions, fmt.Sprintf("stop %s %s", kind, i.Name)), append(out.stops, i.Name)
		lines, inside, _ := v.touched(seen, instance.Restart)
		out.actions, out.stops = append(out.actions, lines...), append(out.stops, inside...)
	}
	if !req.NoSafety && seen.actual == instance.Absent {
		out.warnings = append(out.warnings, fmt.Sprintf("the %s of %s no longer exists: there is nothing to save first", kind, i.Name))
	} else {
		far, err := s.planSafety(ctx, out, req, i, instance.StopMode)
		if err != nil {
			return err
		}
		if far {
			out.warnings = append(out.warnings, fmt.Sprintf("%s stays stopped until what it holds now has reached the S3 storage", i.Name))
		}
	}
	out.actions = append(out.actions, fmt.Sprintf("replace its data and its settings by those of the backup made on %s", m.CreatedAt.Format(time.RFC3339)))
	for _, o := range out.sharers {
		out.actions = append(out.actions, fmt.Sprintf("recreate %s, which uses its network", o.Name))
		if o.runs() {
			out.stops = append(out.stops, o.Name)
		}
	}
	if i.Wanted == instance.Running {
		out.actions = append(out.actions, fmt.Sprintf("start %s %s", kind, i.Name))
	}
	out.warnings = append(out.warnings, m.Warnings...)
	out.target, out.spec = i, spec
	return nil
}

// planSafety asks for a backup of what a restore is about to replace, unless nobody wants
// it. It says whether that one goes to an S3 storage.
func (s *Service) planSafety(ctx context.Context, out *restorePlan, req RestoreRequest, i store.Instance, mode instance.BackupMode) (far bool, err error) {
	if req.NoSafety {
		out.warnings = append(out.warnings, fmt.Sprintf("what %s holds now will be lost for good", i.Name))
		return false, nil
	}
	to, far, err := s.safetyPlace(ctx, out.backup.DestinationID)
	if err != nil {
		return false, err
	}
	b := newBackup(i, to, mode, time.Now().UTC().Truncate(time.Millisecond))
	b.Reason = store.SafetyBackup
	out.safety, out.params.Safety = &b, b.ID
	out.actions = append(out.actions, fmt.Sprintf("save what it holds now, for %d days", int(safetyKept/day)))
	return far, nil
}

// safetyPlace chooses where to save what a restore is about to replace: with the backup,
// or in a directory of the node when that one is far, since the instance waits.
func (s *Service) safetyPlace(ctx context.Context, from string) (id string, far bool, err error) {
	list, err := s.store.Destinations(ctx)
	if err != nil {
		return "", false, err
	}
	at := slices.IndexFunc(list, func(d store.Destination) bool { return d.ID == from })
	if at < 0 || list[at].Bucket == nil {
		return from, false, nil
	}
	for _, d := range list {
		if d.Bucket != nil {
			continue
		}
		if _, err := s.agent.VaultRoom(ctx, s.vault(d)); err == nil {
			return d.ID, false, nil
		}
	}
	return from, true, nil
}

// warnApp tells that the program of an app goes back too.
func (s *Service) warnApp(ctx context.Context, out *restorePlan, i store.Instance) error {
	apps, err := s.store.Apps(ctx)
	if err != nil {
		return err
	}
	for _, a := range apps {
		mine := a.InstanceID == i.ID
		for _, service := range a.Config.Services {
			mine = mine || service.InstanceID == i.ID
		}
		if mine {
			out.warnings = append(out.warnings, fmt.Sprintf("%s runs the app %s, which goes back to the version of the backup until it is deployed again", i.Name, a.Name))
		}
	}
	return nil
}
