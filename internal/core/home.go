package core

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// A project may have a VM of its own, its home, where everything that it deploys
// is built and runs (ADR-0031).

const (
	homeSuffix = "-vm"
	homeImage  = "debian-13" // its Docker is recent enough to build images

	defaultHomeVCPU   = 2
	defaultHomeMemory = 4 << 30
	defaultHomeDisk   = 40 << 30

	firstWait = 20 * time.Minute // it installs Docker and libvirt
	homeWait  = 3 * time.Minute
)

// HomeRequest asks for the VM of a project. What is zero has its usual value.
type HomeRequest struct {
	VCPU    int
	Memory  int64
	Disk    int64
	SSHKeys []string
}

// home is where an app runs: the VM of its project, or the node.
type home struct {
	vm store.Instance   // zero on the node
	in instance.Managed // idem
}

// name gives the full name of what the engine there calls by a short one.
func (h home) name(short string) string {
	if h.vm.ID == "" {
		return short
	}
	return instance.JoinName(h.vm.Name, short)
}

// runs says why the instances of a kind cannot be there, if they cannot.
func (h home) runs(kind instance.Kind) error {
	switch {
	case h.vm.ID == "" || slices.Contains(h.vm.Spec.Inside, kind):
		return nil
	case kind == instance.VM:
		return invalid("%q, the VM of the project, cannot run others: this node did not allow nested virtualization when it was created. Put this app in a project without a VM of its own", h.vm.Name)
	}
	return invalid("%q, the VM of the project, no longer runs containers: turn that on again in its settings", h.vm.Name)
}

func shortName(full string) string {
	_, name := instance.SplitName(full)
	return name
}

// homeOf finds where an app runs.
func (s *Service) homeOf(ctx context.Context, a store.App) (home, error) {
	return s.homeAt(ctx, a.Project, a.ProjectVM)
}

func (s *Service) homeAt(ctx context.Context, project, id string) (home, error) {
	if id == "" {
		return home{}, nil
	}
	i, err := s.store.InstanceByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return home{}, instance.Errorf(instance.CodeNotFound, "the VM of the project %q is gone", project)
	}
	if err != nil {
		return home{}, err
	}
	in, err := s.store.Managed(ctx, id)
	return home{vm: i, in: in}, err
}

// homes lists the VMs of the projects that run, after the node itself.
func (s *Service) homes(ctx context.Context) ([]home, error) {
	projects, err := s.store.Projects(ctx)
	if err != nil {
		return nil, err
	}
	v, err := s.look(ctx)
	if err != nil {
		return nil, err
	}
	out := []home{{}}
	for _, p := range projects {
		i := slices.IndexFunc(v.instances, func(i Instance) bool { return i.ID != "" && i.ID == p.VMID })
		if i < 0 || v.answers(v.instances[i], instance.Container) != nil {
			continue
		}
		h, err := s.homeAt(ctx, p.Name, p.VMID)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, nil
}

// createHome makes the VM of a project. It runs VMs too, if the node lets it.
func (s *Service) createHome(ctx context.Context, project string, req HomeRequest) (string, error) {
	if req.VCPU < 0 || req.Memory < 0 || req.Disk < 0 {
		return "", invalid("the resources of a VM cannot be negative")
	}
	spec := instance.Spec{
		Image: homeImage, VCPU: float64(req.VCPU), Memory: req.Memory, Disk: req.Disk, SSHKeys: req.SSHKeys,
		Inside: []instance.Kind{instance.Container, instance.VM}, Description: "Everything that the project " + project + " deploys",
	}
	if spec.VCPU == 0 {
		spec.VCPU = defaultHomeVCPU
	}
	if spec.Memory == 0 {
		spec.Memory = defaultHomeMemory
	}
	if spec.Disk == 0 {
		spec.Disk = defaultHomeDisk
	}
	create := CreateRequest{Name: project + homeSuffix, Kind: instance.VM, Group: project, Spec: spec}
	if _, err := s.checkCreate(ctx, create); err != nil {
		alone := create
		alone.Spec.Inside = []instance.Kind{instance.Container}
		if _, again := s.checkCreate(ctx, alone); again != nil {
			return "", err
		}
		create = alone
	}
	op, err := s.Create(ctx, create)
	return op.InstanceID, err
}

// checkDelete refuses to delete an instance that must stay.
func (s *Service) checkDelete(ctx context.Context, i store.Instance) error {
	if err := checkProtected(i); err != nil {
		return err
	}
	projects, err := s.store.Projects(ctx)
	if err != nil {
		return err
	}
	for _, p := range projects {
		if p.VMID == i.ID {
			return instance.Errorf(instance.CodeInUse, "%q is the VM of the project %q, and goes away with it: delete the project", i.Name, p.Name)
		}
	}
	return nil
}

// checkLeaveHome refuses to delete the VM of a project with something that VirtualFleet
// manages in it, or that is protected.
func (s *Service) checkLeaveHome(ctx context.Context, h home) error {
	if h.vm.ID == "" {
		return nil
	}
	if err := checkProtected(h.vm); err != nil {
		return err
	}
	v, err := s.look(ctx)
	if err != nil {
		return err
	}
	for _, i := range v.children(h.vm.ID) {
		if i.Ownership == Managed {
			return instance.Errorf(instance.CodeInUse, "%q still runs in the VM of the project: delete it first", i.Name)
		}
	}
	return nil
}

// atHome waits until the engine that an app needs answers in the VM of its project,
// which may just have been created.
func (d *deployer) atHome(ctx context.Context, h home, kind instance.Kind, out *journal) error {
	if h.vm.ID == "" {
		return nil
	}
	told, end := false, time.Now().Add(homeWait)
	if first := h.vm.CreatedAt.Add(firstWait); first.After(end) {
		end = first
	}
	for {
		v, err := d.service.look(ctx)
		if err != nil {
			return err
		}
		i, err := v.own(h.vm.Name)
		if err != nil {
			return err
		}
		h.vm = *i.record
		if err := h.runs(kind); err != nil {
			return err
		}
		switch {
		case i.record.Wanted == instance.Stopped:
			return instance.Errorf(instance.CodeUnavailable, "%q, the VM of the project, is stopped: start it first", h.vm.Name)
		case i.actual == instance.Absent && !i.changing:
			return instance.Errorf(instance.CodeUnavailable, "%q, the VM of the project, does not exist: its creation failed, or someone deleted it without VirtualFleet", h.vm.Name)
		}
		err = v.answers(i, kind)
		if err == nil {
			return nil
		}
		if time.Now().After(end) {
			return err
		}
		if !told {
			told = true
			out.say("=> wait for the VM of the project, " + h.vm.Name + ". Its first start installs what it needs")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(busyPoll):
		}
	}
}
