package core

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/recipe"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
	"github.com/DIGYSKY/virtualfleet/internal/units"
)

const (
	defaultMachine = "debian-13"
	defaultKeptVMs = 1
	dataDisk       = "data" // the name of the disk that the versions share

	// TooMuch is in Release.Missing for a version whose script asks for more than what was accepted.
	TooMuch = "vm"
)

// machineOf names the VM of a version.
func machineOf(app string, number int) string { return app + "-v" + strconv.Itoa(number) }

// checkMachine reads the settings of the VMs of an app.
func checkMachine(m *store.Machine) error {
	m.Image, m.Network = strings.TrimSpace(m.Image), strings.TrimSpace(m.Network)
	if m.VCPU < 0 || m.Memory < 0 || m.Disk < 0 || m.Data < 0 {
		return invalid("the resources of a VM cannot be negative")
	}
	m.Port = 0 // the one of the app counts
	return nil
}

// asked gives what the VM of a version gets: what the settings of the app say, then
// what its script asks for, up to what was accepted.
func asked(c store.AppConfig, script recipe.Recipe) (recipe.Recipe, error) {
	out, most := c.Machine.Recipe, c.Accepted
	out.Image = cmp.Or(out.Image, script.Image, defaultMachine)
	out.Port = cmp.Or(c.Port, script.Port)
	var over []string
	size := func(what string, set, wants, most, usual int64, show func(int64) string) int64 {
		if set != 0 {
			return set
		}
		wants = cmp.Or(wants, usual)
		if most != 0 && wants > most {
			over = append(over, fmt.Sprintf("%s %s instead of %s", what, show(wants), show(most)))
		}
		return wants
	}
	out.VCPU = int(size("vcpu", int64(out.VCPU), int64(script.VCPU), int64(most.VCPU), defaultVMVCPU, func(n int64) string { return strconv.FormatInt(n, 10) }))
	out.Memory = size("mem", out.Memory, script.Memory, most.Memory, defaultVMMemory, units.FormatSize)
	out.Disk = size("disk", out.Disk, script.Disk, most.Disk, defaultVMDisk, units.FormatSize)
	out.Data = size("data", out.Data, script.Data, most.Data, 0, units.FormatSize)
	if len(over) > 0 {
		err := instance.Errorf(instance.CodeRightMissing, "%s asks for more than what you accepted: %s", c.Script, strings.Join(over, ", "))
		err.Details = map[string]string{"rights": TooMuch}
		return out, err
	}
	if out.Data != 0 {
		out.Data = max(out.Data, most.Data) // a disk never shrinks
	}
	return out, nil
}

// machineSpec gives the settings of the VM of a version.
func machineSpec(a store.App, r recipe.Recipe) instance.Spec {
	spec := instance.Spec{
		Image: r.Image, VCPU: float64(r.VCPU), Memory: r.Memory, Disk: r.Disk, Network: a.Config.Machine.Network, SSHKeys: slices.Clone(a.Config.Machine.SSHKeys),
		Hostname: a.Name, Runner: true,
	}
	if r.Data != 0 {
		spec.Disks = []*instance.Disk{{Name: dataDisk, Size: r.Data, Owner: a.ID}}
	}
	return spec
}

// hasData says whether a VM has the data disk of its app.
func hasData(a store.App, i store.Instance) bool {
	return slices.ContainsFunc(i.Spec.Disks, func(k *instance.Disk) bool { return k.Owner == a.ID })
}

func vmOf(a store.App, name string) (store.AppVM, bool) {
	i := slices.IndexFunc(a.Config.VMs, func(vm store.AppVM) bool { return vm.Name == name })
	if i < 0 {
		return store.AppVM{Name: name}, false
	}
	return a.Config.VMs[i], true
}

// keepVM records what is known of a VM.
func (d *deployer) keepVM(ctx context.Context, id string, vm store.AppVM) (store.App, error) {
	return d.edit(ctx, id, func(a *store.App) {
		a.Config.VMs = slices.DeleteFunc(a.Config.VMs, func(o store.AppVM) bool { return o.Name == vm.Name })
		a.Config.VMs = append(a.Config.VMs, vm)
	})
}

// act carries out an action on an instance, and waits for its end.
func (d *deployer) act(ctx context.Context, name string, action instance.Action) error {
	op, err := d.patiently(ctx, func() (Operation, error) {
		return d.service.Act(ctx, ActionRequest{Name: name, Action: action})
	})
	if err == nil {
		err = d.finish(ctx, op.ID)
	}
	return err
}

// putMachine makes the VM of a version, or takes back the one that it had, and
// moves the entrypoints to it. A restart of the server begins it again: what is
// already done then changes nothing. commit says that it is too late to cancel.
func (d *deployer) putMachine(ctx context.Context, a store.App, r *Release, out *journal, commit func() error) (store.Instance, store.App, error) {
	s := d.service
	var none store.Instance
	data, err := s.store.Bundle(ctx, r.ID)
	if err != nil {
		return none, a, err
	}
	var script recipe.Recipe
	if len(data) == 0 {
		return none, a, invalid("this version has lost what its script asks for: deploy it again")
	}
	if err := json.Unmarshal(data, &script); err != nil {
		return none, a, err
	}
	old, err := s.store.InstanceByID(ctx, a.InstanceID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return none, a, err
	}
	h, err := s.homeOf(ctx, a)
	if err != nil {
		return none, a, err
	}

	vm, _ := vmOf(a, r.Image)
	i, err := s.store.InstanceByID(ctx, vm.InstanceID)
	if errors.Is(err, store.ErrNotFound) {
		wants, err := asked(a.Config, script)
		if err != nil {
			return none, a, err
		}
		vm = store.AppVM{Name: r.Image, Port: wants.Port}
		if a, err = d.edit(ctx, a.ID, func(a *store.App) {
			most := &a.Config.Accepted
			most.VCPU, most.Memory, most.Disk, most.Data = max(most.VCPU, wants.VCPU), max(most.Memory, wants.Memory), max(most.Disk, wants.Disk), max(most.Data, wants.Data)
		}); err != nil {
			return none, a, err
		}
		if a, err = d.hold(ctx, a, old, wants.Data != 0, out); err != nil {
			return none, a, err
		}
		out.say(fmt.Sprintf("=> create the VM %s: %s, %d vcpu, %s of memory, a disk of %s", vm.Name, wants.Image, wants.VCPU, units.FormatSize(wants.Memory), units.FormatSize(wants.Disk)))
		if wants.Data != 0 {
			out.say(fmt.Sprintf("=> with the data disk of the app (%s) in %s", units.FormatSize(wants.Data), agent.DataDir))
		}
		op, err := d.patiently(ctx, func() (Operation, error) {
			if i, there := d.leftover(ctx, a, h.name(vm.Name)); there {
				return Operation{InstanceID: i.ID}, nil
			}
			return s.Create(ctx, CreateRequest{Name: h.name(vm.Name), Kind: instance.VM, Group: a.Project, Spec: machineSpec(a, wants)})
		})
		if err != nil {
			return none, a, err
		}
		vm.InstanceID, r.Operation = op.InstanceID, op.ID
		if a, err = d.keepVM(ctx, a.ID, vm); err != nil {
			if errors.Is(err, store.ErrNotFound) { // deleted meanwhile, without this VM
				err = errors.Join(err, d.act(context.WithoutCancel(ctx), h.name(vm.Name), instance.Delete))
			}
			return none, a, err
		}
		if err := d.update(ctx, a, *r); err != nil {
			return none, a, err
		}
		if i, err = s.store.InstanceByID(ctx, vm.InstanceID); err != nil {
			return none, a, err
		}
	} else if err != nil {
		return none, a, err
	} else if vm.Ready {
		if old.ID != i.ID { // else, it went online just before the server restarted
			if a, err = d.hold(ctx, a, old, hasData(a, i), out); err != nil {
				return none, a, err
			}
		}
		out.say("=> start the VM " + vm.Name + " again")
		if err := d.act(ctx, i.Name, instance.Start); err != nil {
			return none, a, err
		}
	} else {
		out.say("=> the server has restarted: here is what the script printed, from its start")
	}
	if !vm.Ready {
		if r.Operation != "" {
			if err := d.finish(ctx, r.Operation); err != nil {
				return none, a, err
			}
		}
		if err := d.setUp(ctx, a, *r, i, vm, out); err != nil {
			return none, a, err
		}
	}
	if vm.Port != 0 {
		out.say(fmt.Sprintf("=> wait for an answer on the port %d", vm.Port))
		if err := d.answers(ctx, i, h.in, vm.Port); err != nil {
			return none, a, err
		}
	}

	if err := commit(); err != nil {
		return none, a, err
	}
	before, _ := vmOf(a, shortName(old.Name))
	if old.ID != "" && old.ID != i.ID {
		if err := d.move(ctx, old, i, before.Port, vm.Port); err != nil {
			return none, a, err
		}
	}
	vm.Ready = true
	if a, err = d.keepVM(ctx, a.ID, vm); err != nil {
		return none, a, err
	}
	if old.ID != i.ID && a.Config.Held == "" {
		if a, err = d.hold(ctx, a, old, true, out); err != nil {
			if ctx.Err() != nil {
				return none, a, err
			}
			out.say("WARNING: " + describe(err))
		}
	}
	a, err = d.edit(ctx, a.ID, func(a *store.App) { a.InstanceID, a.Config.Held = i.ID, "" })
	return i, a, err
}

// leftover finds the VM of a version that the server had just asked for when it
// stopped.
func (d *deployer) leftover(ctx context.Context, a store.App, name string) (store.Instance, bool) {
	i, err := d.service.store.InstanceByName(ctx, name)
	return i, err == nil && i.Kind == instance.VM && i.Group == a.Project && i.Spec.Runner && i.Spec.Hostname == a.Name
}

// hold stops the VM online, which starts again if the next one fails.
func (d *deployer) hold(ctx context.Context, a store.App, old store.Instance, needed bool, out *journal) (store.App, error) {
	if !needed || old.ID == "" || old.Wanted == instance.Stopped {
		return a, nil
	}
	a, err := d.edit(ctx, a.ID, func(a *store.App) { a.Config.Held = old.ID }) // first, to start it again whatever happens
	if err != nil {
		return a, err
	}
	out.say("=> stop the VM " + old.Name)
	return a, d.act(ctx, old.Name, instance.Stop)
}

// setUp runs the script of the app in a new VM.
func (d *deployer) setUp(ctx context.Context, a store.App, r Release, i store.Instance, vm store.AppVM, out *journal) error {
	s, c := d.service, a.Config
	from, err := s.open(ctx, c)
	if err != nil {
		return err
	}
	target, err := s.store.Managed(ctx, i.ID)
	if err != nil {
		return err
	}
	secrets, err := s.secretVariables(ctx, a)
	if err != nil {
		return err
	}
	env := maps.Clone(c.Args)
	if env == nil {
		env = map[string]string{}
	}
	maps.Copy(env, map[string]string{
		"VF_APP": a.Name, "VF_VERSION": strconv.Itoa(r.Number), "VF_COMMIT": r.Commit.Hash, "VF_BRANCH": r.Branch, "VF_TAG": r.Tag,
	})
	if vm.Port != 0 {
		env["VF_PORT"] = strconv.Itoa(int(vm.Port))
	}
	order := agent.RunOrder{ID: r.ID, Repository: from, Commit: r.Commit.Hash, File: c.Script, Env: env, Secrets: secrets}
	if hasData(a, i) {
		order.Data, env["VF_DATA"] = dataDisk, agent.DataDir
	}
	return s.agent.Run(ctx, target, order, out.say)
}

// answers waits until something listens on a port of a VM.
func (d *deployer) answers(ctx context.Context, i store.Instance, in instance.Managed, port uint16) error {
	why := "it has no address"
	for end := time.Now().Add(d.ready); ; {
		v, err := d.service.look(ctx)
		if err != nil {
			return err
		}
		found, err := v.find(i.Name, i.Kind)
		if err != nil {
			return err
		}
		if address := addressOf(found); address != "" {
			why = d.service.agent.Probe(ctx, traffic.Check{Kind: traffic.CheckTCP}, in, net.JoinHostPort(address, strconv.Itoa(int(port))), "")
			if why == "" {
				return nil
			}
		}
		if time.Now().After(end) {
			return invalid("the script is done, but nothing answers on the port %d of the VM: %s", port, why)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(busyPoll):
		}
	}
}

// move leads the entrypoints of a VM to another one.
func (d *deployer) move(ctx context.Context, from, to store.Instance, was, is uint16) error {
	list, err := d.service.store.Entrypoints(ctx)
	if err != nil {
		return err
	}
	for _, e := range list {
		if e.TargetID != from.ID {
			continue
		}
		req := EntrypointRequest{Name: e.Name, Target: &to.Name}
		if e.Spec.TargetPort == was && is != 0 {
			req.TargetPort = &is
		}
		if _, err := d.service.ChangeEntrypoint(ctx, req); err != nil {
			return of(e.Name, err)
		}
	}
	return nil
}

// goBack leaves things as they were before a version that did not work.
func (d *deployer) goBack(ctx context.Context, a store.App, r Release, out *journal) {
	s := d.service
	a, err := d.app(ctx, a.ID)
	if err != nil {
		return
	}
	warn := func(err error) {
		if err != nil && ctx.Err() == nil {
			out.say("WARNING: " + describe(err))
		}
	}
	old, err := s.store.InstanceByID(ctx, a.InstanceID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		warn(err)
		return
	}
	if vm, there := vmOf(a, r.Image); there && vm.InstanceID != a.InstanceID {
		i, err := s.store.InstanceByID(ctx, vm.InstanceID)
		if err == nil && old.ID != "" {
			before, _ := vmOf(a, shortName(old.Name))
			if err := d.move(ctx, i, old, vm.Port, before.Port); err != nil {
				warn(err)
				return // deleting the VM would delete its entrypoints
			}
		}
		switch {
		case errors.Is(err, store.ErrNotFound):
		case err != nil:
			warn(err)
		case vm.Ready:
			out.say("=> stop the VM " + vm.Name)
			warn(d.act(ctx, i.Name, instance.Stop))
		default:
			out.say("=> delete the VM " + vm.Name)
			warn(d.dropVM(ctx, a, vm))
		}
	}
	if a.Config.Held != "" && a.Config.Held == old.ID {
		out.say("=> start the VM " + old.Name + " again")
		err := d.act(ctx, old.Name, instance.Start)
		warn(err)
		if err != nil {
			return
		}
		_, err = d.edit(ctx, a.ID, func(a *store.App) { a.Config.Held = "" })
		warn(err)
	}
}

// dropVM deletes the VM of a version, but not the data disk of its app.
func (d *deployer) dropVM(ctx context.Context, a store.App, vm store.AppVM) error {
	i, err := d.service.store.InstanceByID(ctx, vm.InstanceID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	if err == nil {
		if err := d.act(ctx, i.Name, instance.Delete); err != nil {
			return err
		}
	}
	_, err = d.edit(ctx, a.ID, func(a *store.App) {
		a.Config.VMs = slices.DeleteFunc(a.Config.VMs, func(o store.AppVM) bool { return o.Name == vm.Name })
	})
	return err
}

// collectVMs deletes the VMs of the versions that are no longer kept.
func (d *deployer) collectVMs(ctx context.Context, apps []store.App, wanted map[string]bool) {
	for _, a := range apps {
		for _, vm := range a.Config.VMs {
			if wanted[vm.Name] || vm.InstanceID == a.InstanceID {
				continue
			}
			if err := d.dropVM(ctx, a, vm); err != nil && ctx.Err() == nil {
				d.log.Warn("the VM of an earlier version stays for now", "vm", vm.Name, "error", err)
			}
		}
	}
}

// dataOwner gives the right to delete the data disk of an app.
func dataOwner(owners map[string]store.Owner, a store.App, h home) instance.Managed {
	if h.vm.ID == "" {
		return owners[a.ID].Managed
	}
	return owners[a.ID].Managed.In(h.in)
}

// dataOf finds the data disk of an app.
func (s *Service) dataOf(ctx context.Context, a store.App) (instance.Volume, bool) {
	if a.Config.Script == "" {
		return instance.Volume{}, false
	}
	h, err := s.homeOf(ctx, a)
	if err != nil {
		return instance.Volume{}, false
	}
	list, _ := s.agent.Volumes(ctx, h.in)
	i := slices.IndexFunc(list, func(v instance.Volume) bool { return v.Engine == instance.Libvirt && v.Owner == a.ID })
	if i < 0 {
		return instance.Volume{}, false
	}
	return list[i], true
}
