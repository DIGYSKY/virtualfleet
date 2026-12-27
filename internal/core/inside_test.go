package core

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// parent creates a VM that runs others, then something in it.
func (n *node) parent(children ...string) {
	n.t.Helper()
	n.wait(n.Create(n.t.Context(), CreateRequest{Name: "home", Kind: instance.VM, Group: "house", Spec: instance.Spec{
		Image: "debian-13", Memory: 4 << 30, Inside: []instance.Kind{instance.VM, instance.Container, instance.VM},
	}}))
	for _, name := range children {
		n.create(name)
	}
}

func (n *node) stateOf(name string) instance.State { return n.get(name).State }

func TestLifeInsideAVM(t *testing.T) {
	n := newNode(t)
	n.parent("mqtt") // on the node
	if op := n.create("home/mqtt"); op.Status != store.Succeeded {
		t.Fatalf("create: %+v", op)
	}
	d := n.get("home/mqtt")
	if d.State != instance.Running || d.Ownership != Managed || d.Within != "home" || d.Group != "house" || d.Drift != "" {
		t.Errorf("the child is %+v", d)
	}
	if n.innerCtrs.Get("mqtt") == nil || n.get("mqtt").Within != "" {
		t.Error("the engine inside must know the short name, and the node keep its own container")
	}
	parent := n.get("home")
	if s := parent.Spec; !s.Nested || !slices.Equal(s.Inside, []instance.Kind{instance.Container, instance.VM}) {
		t.Errorf("the settings of the parent are %+v", s)
	}
	if len(parent.Inside) != 2 || parent.Inside[0].Failure != "" || parent.Inside[0].Off {
		t.Errorf("the engines are %+v", parent.Inside)
	}
	_, err := n.Create(t.Context(), CreateRequest{Name: "home/mqtt", Kind: instance.Container, Spec: instance.Spec{Image: "x"}})
	n.refuses(instance.CodeNameTaken, "", err)
	n.act(instance.Stop, "home/mqtt")
	if n.stateOf("home/mqtt") != instance.Stopped || n.stateOf("mqtt") != instance.Running {
		t.Error("the wrong container was stopped")
	}
	if op := n.wait(n.Clone(t.Context(), CloneRequest{Source: "home/mqtt", Name: "home/mqtt-2"})); op.Status != store.Succeeded {
		t.Errorf("clone: %+v", op)
	}
	n.act(instance.Delete, "home/mqtt")
	if n.innerCtrs.Get("mqtt") != nil || n.ctrs.Get("mqtt") == nil || n.get("home/mqtt-2").Within != "home" {
		t.Error("the deletion or the copy went wrong")
	}
	n.act(instance.Delete, "home")
	if _, err := n.state.InstanceByName(t.Context(), "home/mqtt-2"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("the child outlived its parent: %v", err)
	}
}

func TestWhatCannotBeCreatedInside(t *testing.T) {
	n := newNode(t)
	n.parent("plain", "home/mqtt")
	n.vms.Put(instance.Observed{EngineID: "x", Name: "old", State: instance.Running})
	ctr, vm := instance.Container, instance.VM
	for _, c := range []struct {
		name  string
		kind  instance.Kind
		spec  instance.Spec
		code  instance.Code
		words string
	}{
		{"nobody/a", ctr, instance.Spec{}, instance.CodeNotFound, ""},
		{"/a", ctr, instance.Spec{}, instance.CodeInvalid, "missing"},
		{"home/", ctr, instance.Spec{}, instance.CodeInvalid, "missing"},
		{"home/A", ctr, instance.Spec{}, instance.CodeInvalid, "lowercase"},
		{"old/a", ctr, instance.Spec{}, instance.CodeReadOnly, ""},
		{"plain/a", ctr, instance.Spec{}, instance.CodeInvalid, "turn that on"},
		{"home/mqtt/a", ctr, instance.Spec{}, instance.CodeInvalid, "lowercase"},
		{"home/a", ctr, instance.Spec{Inside: []instance.Kind{ctr}}, instance.CodeInvalid, "one level"},
		{"home/a", vm, instance.Spec{Nested: true, Memory: 1 << 30}, instance.CodeInvalid, "one level"},
		{"home/a", vm, instance.Spec{Memory: 4 << 30}, instance.CodeInvalid, "less than that"},
		{"home/a", vm, instance.Spec{Memory: 1 << 30, Ports: []instance.Port{{Host: 80, Container: 80}}}, instance.CodeInvalid, "ports"},
		{"home/a", vm, instance.Spec{Memory: 1 << 30, USB: []string{"1a86:55d4"}}, instance.CodeInvalid, "devices"},
		{"b", ctr, instance.Spec{Inside: []instance.Kind{vm}}, instance.CodeInvalid, "cannot run VMs"},
		{"b", vm, instance.Spec{Inside: []instance.Kind{ctr}, OS: "windows"}, instance.CodeInvalid, "Linux"},
	} {
		c.spec.Image = "debian-13"
		_, err := n.PlanCreate(t.Context(), CreateRequest{Name: c.name, Kind: c.kind, Spec: c.spec})
		if instance.CodeOf(err) != c.code || !strings.Contains(err.Error(), c.words) {
			t.Errorf("%s %s: %v, want %s %q", c.kind, c.name, err, c.code, c.words)
		}
	}
	one := "home/mqtt"
	_, err := n.PlanScale(t.Context(), ScaleRequest{Name: one, Replicas: new(2)})
	n.refuses(instance.CodeInvalid, "replicas", err)
	n.wait(n.Create(t.Context(), CreateRequest{Name: "box", Kind: ctr, Spec: instance.Spec{Inside: []instance.Kind{ctr}}}))
	n.create("box/a")
	deep := "box/a"
	_, err = n.CreateEntrypoint(t.Context(), EntrypointRequest{Name: "in", Target: &deep})
	n.refuses(instance.CodeInvalid, "publish its port", err)
	_, err = n.Change(t.Context(), ChangeRequest{Name: "home", Restart: true, Edit: func(s instance.Spec) (instance.Spec, error) {
		s.Inside = nil
		return s, nil
	}})
	n.refuses(instance.CodeInvalid, "delete it before", err)
}

// EF-136: what stops with a parent is told before, whoever manages it.
func TestPlansTellWhatRunsInside(t *testing.T) {
	n := newNode(t)
	n.parent("home/mqtt", "home/idle")
	n.act(instance.Stop, "home/idle")
	n.innerCtrs.Put(instance.Observed{EngineID: "x", Name: "legacy", State: instance.Running})
	for action, want := range map[instance.Action][]string{
		instance.Start:   {"start VM home"},
		instance.Stop:    {"stop VM home", "stop container home/legacy, which runs inside it, and which VirtualFleet does not manage", "stop container home/mqtt, which runs inside it"},
		instance.Restart: {"restart VM home", "restart container home/legacy, which runs inside it, and which VirtualFleet does not manage", "restart container home/mqtt, which runs inside it"},
		instance.Delete: {
			"delete VM home", "delete container home/idle, which runs inside it",
			"delete container home/legacy, which runs inside it, and which VirtualFleet does not manage", "delete container home/mqtt, which runs inside it", "delete volume home-data",
		},
	} {
		p, err := n.PlanAction(t.Context(), ActionRequest{Name: "home", Action: action})
		if err != nil || !slices.Equal(p.Actions, want) || action != instance.Start && len(p.Interrupts) != 2 {
			t.Errorf("%s: %q %q %v", action, p.Actions, p.Interrupts, err)
		}
	}
	nest := func(s instance.Spec) (instance.Spec, error) { s.VCPU = 2; return s, nil }
	p, err := n.PlanChange(t.Context(), ChangeRequest{Name: "home", Edit: nest, Restart: true})
	if err != nil || !slices.Equal(p.Interrupts, []string{"home", "home/legacy", "home/mqtt"}) {
		t.Errorf("a change stops %v %v", p.Interrupts, err)
	}
	n.wait(n.Change(t.Context(), ChangeRequest{Name: "home/mqtt", Edit: func(s instance.Spec) (instance.Spec, error) { s.Protected = true; return s, nil }}))
	_, err = n.Act(t.Context(), ActionRequest{Name: "home", Action: instance.Delete})
	n.refuses(instance.CodeProtected, "home/mqtt", err)
}

// EF-137: what was in the VM before is only shown.
func TestWhatWasInsideIsReadOnly(t *testing.T) {
	n := newNode(t)
	n.parent("web")
	i, err := n.state.InstanceByName(t.Context(), "web")
	if err != nil {
		t.Fatal(err)
	}
	n.innerCtrs.Put(instance.Observed{EngineID: "x", Name: "legacy", State: instance.Running})
	// Whoever controls the VM may copy a marker: it must not count.
	n.innerCtrs.Put(instance.Observed{EngineID: "y", Name: "web", State: instance.Stopped, Marker: &instance.Marker{ID: i.ID}})
	if d := n.get("home/legacy"); d.Ownership != External || d.Within != "home" {
		t.Errorf("the external container is %+v", d)
	}
	if d := n.get("web"); d.State != instance.Running || d.Drift != "" {
		t.Errorf("a container of the VM passed for the one of the node: %+v", d)
	}
	if d := n.get("home/web"); d.Ownership != Orphan {
		t.Errorf("the impostor is %+v", d)
	}
	_, err = n.Act(t.Context(), ActionRequest{Name: "home/legacy", Action: instance.Stop})
	n.refuses(instance.CodeReadOnly, "", err)
	_, err = n.PlanAdoption(t.Context(), AdoptionRequest{Instances: []AdoptionChoice{{Name: "home/legacy"}}})
	n.refuses(instance.CodeInvalid, "only adopts", err)
}

func TestAParentThatDoesNotAnswer(t *testing.T) {
	n := newNode(t)
	n.parent("home/mqtt")
	n.innerCtrs.SetDown(errors.New("no route"))
	if d := n.get("home/mqtt"); d.State != instance.Unknown || d.Drift != "" {
		t.Errorf("without its engine: %+v", d)
	}
	list, err := n.Instances(t.Context(), Filter{})
	if err != nil || !slices.Equal(list.Warnings, []string{"docker in home: no route"}) {
		t.Errorf("warnings = %q %v", list.Warnings, err)
	}
	_, err = n.Act(t.Context(), ActionRequest{Name: "home/mqtt", Action: instance.Stop})
	n.refuses(instance.CodeUnavailable, "no route", err)
	p, err := n.PlanAction(t.Context(), ActionRequest{Name: "home", Action: instance.Delete})
	if err != nil || !strings.Contains(strings.Join(p.Actions, "\n"), "nobody can list it") || !p.Unlisted {
		t.Errorf("plan = %q %v", p.Actions, err)
	}
	n.innerCtrs.SetDown(nil)
	n.act(instance.Stop, "home")
	d := n.get("home/mqtt")
	if d.State != instance.Stopped || d.Drift != "" || d.Wanted != instance.Running {
		t.Errorf("in a stopped VM: %+v", d)
	}
	if e := n.get("home").Inside; !e[0].Off {
		t.Errorf("engines = %+v", e)
	}
	_, err = n.Act(t.Context(), ActionRequest{Name: "home/mqtt", Action: instance.Restart})
	n.refuses(instance.CodeUnavailable, "start it first", err)
	n.look()
	n.none("the VM was stopped on purpose")
}

// An engine that is gone for good must not keep its instances in the state.
func TestForget(t *testing.T) {
	n := newNode(t)
	n.parent("web", "home/mqtt")
	forget := func(name string) ActionRequest {
		return ActionRequest{Name: name, Action: instance.Delete, Forget: true}
	}
	for _, name := range []string{"web", "home", "home/mqtt"} {
		_, err := n.PlanAction(t.Context(), forget(name))
		n.refuses(instance.CodeInvalid, "deleted for good", err)
		_, err = n.Act(t.Context(), forget(name))
		n.refuses(instance.CodeInvalid, "deleted for good", err)
	}
	n.innerCtrs.SetDown(errors.New("gone"))
	p, err := n.PlanAction(t.Context(), forget("home/mqtt"))
	if err != nil || !slices.Equal(p.Actions, []string{"forget container home/mqtt: docker does not answer in home, so nothing is deleted there"}) {
		t.Errorf("plan = %q %v", p.Actions, err)
	}
	if op := n.wait(n.Act(t.Context(), forget("home/mqtt"))); op.Status != store.Succeeded {
		t.Errorf("forgotten: %+v", op)
	}
	if _, err := n.state.InstanceByName(t.Context(), "home/mqtt"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("still in the state: %v", err)
	}
	n.innerCtrs.SetDown(nil)
	if d := n.get("home/mqtt"); d.Ownership != Orphan {
		t.Errorf("what is still there is %+v", d)
	}
}

// What an instance uses inside another is not what the node has under this name.
func TestResourcesInside(t *testing.T) {
	n := newNode(t)
	n.parent()
	spec := instance.Spec{Image: "postgres:18", Mounts: []instance.Mount{{Source: "data", Target: "/data"}}}
	n.wait(n.Create(t.Context(), CreateRequest{Name: "home/db", Kind: instance.Container, Spec: spec}))
	n.ctrs.SetVolumes(instance.Volume{Engine: instance.Docker, Name: "data"})
	volumes, _, err := n.Volumes(t.Context())
	i := slices.IndexFunc(volumes, func(v Volume) bool { return v.Name == "data" && v.Engine == instance.Docker })
	if err != nil || i < 0 || len(volumes[i].UsedBy) > 0 {
		t.Errorf("volumes = %+v %v", volumes, err)
	}
	networks, err := n.Networks(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, network := range networks.Items {
		for _, m := range network.Members {
			if m.Name == "home/db" {
				t.Errorf("it is on the network %s of the node", network.Name)
			}
		}
	}
}

// dockerd stops its containers before the VM goes down: nothing went wrong.
func TestNoAlertWhileAParentStops(t *testing.T) {
	n := newNode(t)
	n.parent("home/mqtt")
	n.quiet()
	n.look()
	if _, err := n.Act(t.Context(), ActionRequest{Name: "home", Action: instance.Stop}); err != nil {
		t.Fatal(err)
	}
	n.innerCtrs.Alter("mqtt", func(o *instance.Observed) { o.State = instance.Stopped })
	n.look()
	n.none("the VM is stopping")
}

func TestDockerInDocker(t *testing.T) {
	n := newNode(t)
	n.wait(n.Create(t.Context(), CreateRequest{Name: "ci", Kind: instance.Container, Spec: instance.Spec{Inside: []instance.Kind{instance.Container}}}))
	s := n.get("ci").Spec
	if !s.Privileged || s.Image != dockerInDocker || len(s.Mounts) != 1 || s.Mounts[0] != (instance.Mount{Source: "ci-docker", Target: "/var/lib/docker"}) {
		t.Errorf("settings = %+v", s)
	}
	n.create("ci/job")
	if n.get("ci/job").Within != "ci" {
		t.Error("the job is elsewhere")
	}
	inside := func(kinds ...instance.Kind) func(instance.Spec) (instance.Spec, error) {
		return func(s instance.Spec) (instance.Spec, error) { s.Inside = kinds; return s, nil }
	}
	n.create("plain")
	n.wait(n.Change(t.Context(), ChangeRequest{Name: "plain", Restart: true, Edit: inside(instance.Container)}))
	if !n.get("plain").Spec.Privileged {
		t.Error("Docker cannot run in it")
	}
	n.wait(n.Change(t.Context(), ChangeRequest{Name: "plain", Restart: true, Edit: inside()}))
	if n.get("plain").Spec.Privileged {
		t.Error("it kept every right on the node")
	}
	n.wait(n.Change(t.Context(), ChangeRequest{Name: "plain", Restart: true, Edit: inside(instance.Container)}))
	n.wait(n.Change(t.Context(), ChangeRequest{Name: "plain", Restart: true, Edit: func(s instance.Spec) (instance.Spec, error) {
		s.Inside, s.Privileged = nil, true
		return s, nil
	}}))
	if !n.get("plain").Spec.Privileged {
		t.Error("it lost the rights that someone asked for")
	}
	n.scale(ScaleRequest{Name: "plain", Replicas: new(1), Force: true})
	_, err := n.PlanChange(t.Context(), ChangeRequest{Name: "plain", Restart: true, Edit: inside(instance.Container)})
	n.refuses(instance.CodeInvalid, "replicas", err)

	_, err = n.PlanScale(t.Context(), ScaleRequest{Name: "ci", Replicas: new(1)})
	n.refuses(instance.CodeInvalid, "Docker of its own", err)
	operator := access.With(t.Context(), access.Actor{Kind: access.Account, Name: "dora", Role: access.Operator})
	_, err = n.Console(operator, ConsoleRequest{Name: "ci"})
	n.refuses(instance.CodeForbidden, "administrator", err)
	if c, err := n.Console(operator, ConsoleRequest{Name: "ci/job"}); err != nil {
		t.Error(err)
	} else {
		_ = c.Close()
	}
}

func TestDriftInside(t *testing.T) {
	n := newNode(t)
	n.parent("home/mqtt")
	n.innerCtrs.Alter("mqtt", func(o *instance.Observed) { o.State = instance.Stopped })
	n.eventually("the drift", func() bool { return n.get("home/mqtt").Drift == "stopped instead of running" })
	n.innerCtrs.Alter("mqtt", func(o *instance.Observed) { o.Name, o.State = "broker", instance.Running })
	if _, err := n.SettleDrift(t.Context(), DriftRequest{Name: "home/mqtt", Accept: true}); err != nil {
		t.Fatal(err)
	}
	if d := n.get("home/broker"); d.Ownership != Managed || d.Drift != "" {
		t.Errorf("accepted: %+v", d)
	}
	n.innerCtrs.Remove("broker")
	if op, err := n.SettleDrift(t.Context(), DriftRequest{Name: "home/broker"}); err != nil {
		t.Fatal(err)
	} else if n.wait(*op, nil); n.stateOf("home/broker") != instance.Running {
		t.Error("the container was not created again")
	}
}
