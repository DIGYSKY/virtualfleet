package core

import (
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/porttest"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

func (n *node) group(req GroupRequest) Group {
	n.t.Helper()
	g, err := n.CreateGroup(n.t.Context(), req)
	if err != nil {
		n.t.Fatal(err)
	}
	return g
}

func (n *node) describe(name string) Group {
	n.t.Helper()
	g, err := n.Group(n.t.Context(), name)
	if err != nil {
		n.t.Fatal(err)
	}
	return g
}

// regroup changes a group and waits for its instances.
func (n *node) rule(req GroupRequest) Group {
	n.t.Helper()
	req.Restart = true
	_, operations, err := n.ChangeGroup(n.t.Context(), req)
	if err != nil {
		n.t.Fatal(err)
	}
	for _, op := range operations {
		if op = n.wait(op, nil); op.Status != store.Succeeded {
			n.t.Fatalf("operation = %+v", op)
		}
	}
	return n.describe(req.Name)
}

func (n *node) put(name, group string, spec instance.Spec) error {
	n.t.Helper()
	fill(&spec.Image, "nginx")
	op, err := n.Create(n.t.Context(), CreateRequest{Name: name, Group: group, Kind: instance.Container, Spec: spec})
	if err == nil {
		if op = n.wait(op, nil); op.Status != store.Succeeded {
			n.t.Fatalf("create %s: %+v", name, op)
		}
	}
	return err
}

func (n *node) networkOf(name string) string {
	n.t.Helper()
	return n.get(name).Spec.Network
}

func (n *node) hasNetwork(name string) bool {
	n.t.Helper()
	list, err := n.Networks(n.t.Context())
	if err != nil {
		n.t.Fatal(err)
	}
	return slices.ContainsFunc(list.Items, func(o Network) bool { return o.Name == name })
}

func TestGroupsExistBeforeTheyServe(t *testing.T) {
	n := newNode(t)
	n.refuses(instance.CodeNotFound, "lab", n.put("web", "lab", instance.Spec{}))
	n.group(GroupRequest{Name: "lab", Description: new("to try things")})
	if err := n.put("web", "lab", instance.Spec{}); err != nil {
		t.Fatal(err)
	}
	_, err := n.CreateGroup(t.Context(), GroupRequest{Name: "lab"})
	n.refuses(instance.CodeNameTaken, "lab", err)
	_, err = n.CreateGroup(t.Context(), GroupRequest{Name: "Lab"})
	n.refuses(instance.CodeInvalid, "Lab", err)
	if g := n.describe("lab"); g.Instances != 1 || g.Running != 1 || g.Description != "to try things" || g.Project {
		t.Errorf("group = %+v", g)
	}

	n.refuses(instance.CodeInUse, "1 instances", n.DeleteGroup(t.Context(), "lab"))
	n.refuses(instance.CodeInvalid, "default", n.DeleteGroup(t.Context(), "default"))
	n.refuses(instance.CodeNotFound, "gone", n.DeleteGroup(t.Context(), "gone"))
	n.act(instance.Delete, "web")
	if err := n.DeleteGroup(t.Context(), "lab"); err != nil {
		t.Error(err)
	}
}

func TestAProjectHasItsGroup(t *testing.T) {
	n := newNode(t)
	for _, name := range []string{"press", "forum"} {
		if _, err := n.CreateProject(t.Context(), ProjectRequest{Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	if g := n.describe("press"); !g.Project {
		t.Errorf("group = %+v", g)
	}
	n.refuses(instance.CodeInUse, "project", n.DeleteGroup(t.Context(), "press"))
	n.rule(GroupRequest{Name: "forum", Instances: new(3)})
	for _, name := range []string{"press", "forum"} {
		if err := n.DeleteProject(t.Context(), name); err != nil {
			t.Fatal(err)
		}
	}
	_, err := n.Group(t.Context(), "press")
	n.refuses(instance.CodeNotFound, "press", err)
	if g := n.describe("forum"); g.Project { // someone gave it rules
		t.Errorf("group = %+v", g)
	}
}

// The network of a new project is its own when it asks for it, and goes with it.
func TestIsolatedProject(t *testing.T) {
	n := newNode(t)
	project := func(name string, isolated bool) Project {
		t.Helper()
		p, err := n.CreateProject(t.Context(), ProjectRequest{Name: name, Isolated: isolated})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if p := project("press", true); !p.Isolated {
		t.Errorf("project = %+v", p)
	}
	if err := n.put("web", "press", instance.Spec{}); err != nil {
		t.Fatal(err)
	}
	if got := n.networkOf("web"); got != "group-press" {
		t.Errorf("network = %q", got)
	}

	// A group that was there keeps its rules, both ways.
	n.group(GroupRequest{Name: "open"})
	n.group(GroupRequest{Name: "closed", Isolated: new(true)})
	if p := project("open", true); p.Isolated {
		t.Errorf("project = %+v", p)
	}
	if p := project("closed", false); !p.Isolated {
		t.Errorf("project = %+v", p)
	}
	n.rule(GroupRequest{Name: "open", Isolated: new(true)})
	if p, err := n.Project(t.Context(), "open"); err != nil || !p.Isolated {
		t.Errorf("once isolated: %+v %v", p, err)
	}

	// An entrypoint that lets a group in holds it, not its isolation.
	n.create("site")
	target, port := n.site(hello), freePort(t)
	front := entry("front", "site", port, target)
	front.From = &[]string{"open"}
	if _, err := n.CreateEntrypoint(t.Context(), front); err != nil {
		t.Fatal(err)
	}
	n.act(instance.Delete, "web")
	for _, name := range []string{"press", "open"} {
		if err := n.DeleteProject(t.Context(), name); err != nil {
			t.Fatal(err)
		}
	}
	_, err := n.Group(t.Context(), "press")
	n.refuses(instance.CodeNotFound, "press", err)
	n.eventually("its network is gone", func() bool { return !n.hasNetwork("group-press") })
	if g := n.describe("open"); g.Project {
		t.Errorf("group = %+v", g)
	}
}

func TestQuotas(t *testing.T) {
	n := newNode(t)
	n.group(GroupRequest{Name: "lab", VCPU: new(2.0), Memory: new(int64(1 << 30)), Instances: new(4)})
	small := instance.Spec{VCPU: 0.5, Memory: 256 << 20}
	n.refuses(instance.CodeQuota, "limit of its own", n.put("web", "lab", instance.Spec{Memory: 8 << 20}))
	n.refuses(instance.CodeQuota, "2.5", n.put("web", "lab", instance.Spec{VCPU: 2.5, Memory: 8 << 20}))
	if err := n.put("web", "lab", small); err != nil {
		t.Fatal(err)
	}

	grow := ChangeRequest{Name: "web", Restart: true, Edit: edit(func(s *instance.Spec) { s.Memory = 2 << 30 })}
	_, err := n.PlanChange(t.Context(), grow)
	n.refuses(instance.CodeQuota, "memory", err)
	_, err = n.Change(t.Context(), grow)
	n.refuses(instance.CodeQuota, "memory", err)

	_, err = n.PlanScale(t.Context(), ScaleRequest{Name: "web", Replicas: new(4)})
	n.refuses(instance.CodeQuota, "instances", err)
	n.scale(ScaleRequest{Name: "web", Replicas: new(3)})
	if g := n.describe("lab"); g.Usage != (Limits{VCPU: 2, Memory: 1 << 30, Instances: 4}) {
		t.Errorf("usage = %+v", g.Usage)
	}
	// Each replica grows too.
	grow.Edit = edit(func(s *instance.Spec) { s.Memory = 300 << 20 })
	_, err = n.Change(t.Context(), grow)
	n.refuses(instance.CodeQuota, "memory", err)

	// Under what it has already, a group may only shrink.
	n.rule(GroupRequest{Name: "lab", VCPU: new(0.0), Memory: new(int64(512 << 20)), Instances: new(0)})
	grow.Edit = edit(func(s *instance.Spec) { s.Memory = 200 << 20 })
	if op := n.wait(n.Change(t.Context(), grow)); op.Status != store.Succeeded {
		t.Errorf("shrink: %+v", op)
	}
	n.refuses(instance.CodeQuota, "memory", n.put("more", "lab", instance.Spec{VCPU: 0.1, Memory: 8 << 20}))

	// What moves in counts as well.
	n.create("free")
	_, err = n.Change(t.Context(), ChangeRequest{Name: "free", Group: "lab", Edit: edit(func(*instance.Spec) {})})
	n.refuses(instance.CodeQuota, "limit of its own", err)
	for _, wrong := range []GroupRequest{{VCPU: new(-1.0)}, {Memory: new(int64(-1))}, {Instances: new(-1)}, {Instances: new(1 << 20)}} {
		wrong.Name = "lab"
		_, err := n.PlanGroup(t.Context(), wrong)
		n.refuses(instance.CodeInvalid, "quota", err)
	}
}

func TestTheUsualNetworkAndPool(t *testing.T) {
	n := newNode(t)
	n.network(NetworkRequest{Name: "back", Kind: instance.Container, Spec: instance.NetworkSpec{Kind: instance.NAT}})
	_, err := n.CreateGroup(t.Context(), GroupRequest{Name: "lab", ContainerNetwork: new("nowhere")})
	n.refuses(instance.CodeInvalid, "nowhere", err)
	_, err = n.CreateGroup(t.Context(), GroupRequest{Name: "lab", Pool: new("nowhere")})
	n.refuses(instance.CodeInvalid, "nowhere", err)
	n.group(GroupRequest{Name: "lab", ContainerNetwork: new("back")})
	for name, network := range map[string]string{"web": "", "alone": "none"} {
		if err := n.put(name, "lab", instance.Spec{Network: network}); err != nil {
			t.Fatal(err)
		}
	}
	if a, b := n.networkOf("web"), n.networkOf("alone"); a != "back" || b != "none" {
		t.Errorf("networks = %q %q", a, b)
	}
	n.rule(GroupRequest{Name: "lab", ContainerNetwork: new("")})
	if a := n.networkOf("web"); a != "back" {
		t.Errorf("an instance changed with its group: %q", a)
	}
}

func TestTheNetworkOfEverybody(t *testing.T) {
	n := newNode(t)
	if _, err := n.PlanCreate(t.Context(), CreateRequest{Name: "web", Kind: instance.Container, Spec: instance.Spec{Image: "nginx"}}); err != nil || n.hasNetwork(commonNetwork) {
		t.Fatalf("a plan made the network, or %v", err)
	}
	n.refuses(instance.CodeInvalid, "does not exist yet", n.put("web", "", instance.Spec{IP: "10.84.0.9"}))
	for name, spec := range map[string]instance.Spec{"web": {}, "db": {}, "old": {Network: "bridge"}, "alone": {Network: "none"}} {
		if err := n.put(name, "", spec); err != nil {
			t.Fatal(err)
		}
	}
	if err := n.put("sidecar", "", instance.Spec{ShareNetwork: "web"}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"web": commonNetwork, "db": commonNetwork, "old": "bridge", "alone": "none", "sidecar": ""} {
		if got := n.networkOf(name); got != want {
			t.Errorf("%s is on %q, not on %q", name, got, want)
		}
	}
	made, err := n.Service.network(t.Context(), commonNetwork, instance.Container)
	if err != nil || made.Ownership != Managed || made.Kind != instance.NAT || !slices.Equal(made.Subnets, []string{"10.84.16.0/20"}) {
		t.Errorf("network = %+v %v", made, err)
	}

	// It can go once nothing uses it, and comes back when it is needed.
	n.act(instance.Delete, "sidecar")
	n.act(instance.Delete, "web")
	n.act(instance.Delete, "db")
	if err := n.DeleteNetwork(t.Context(), commonNetwork, instance.Container); err != nil {
		t.Fatal(err)
	}
	if err := n.put("web", "", instance.Spec{}); err != nil || !n.hasNetwork(commonNetwork) {
		t.Errorf("no network again: %v", err)
	}
}

func TestABackupStaysOnTheNetworkOfDocker(t *testing.T) {
	for _, c := range []struct{ was, group, want string }{
		{"", "", ""},
		{"", "back", "back"},
		{"group-gone", "", commonNetwork},
		{"mine", "back", "mine"},
	} {
		g := store.Group{Name: "lab", Config: store.GroupConfig{ContainerNetwork: c.group}}
		spec := instance.Spec{Network: c.was}
		if err := (groupNetworks{}).bringBack(g, instance.Container, "web", &spec, view{}); err != nil || spec.Network != c.want {
			t.Errorf("from %q, in a group on %q: %q %v", c.was, c.group, spec.Network, err)
		}
	}
}

func TestIsolatedGroups(t *testing.T) {
	n := newNode(t)
	_, err := n.CreateGroup(t.Context(), GroupRequest{Name: "lab", Internet: new(false)})
	n.refuses(instance.CodeInvalid, "isolated", err)
	_, err = n.PlanGroup(t.Context(), GroupRequest{Name: "default", Isolated: new(true)})
	n.refuses(instance.CodeInvalid, "default", err)
	n.group(GroupRequest{Name: "lab", Isolated: new(true)})
	n.group(GroupRequest{Name: "shed"})
	if n.hasNetwork("group-lab") {
		t.Error("a network without any instance")
	}
	for name, group := range map[string]string{"web": "lab", "db": "lab", "other": "shed"} {
		if err := n.put(name, group, instance.Spec{}); err != nil {
			t.Fatal(err)
		}
	}
	if got := n.networkOf("web") + " " + n.networkOf("other"); got != "group-lab virtualfleet" {
		t.Errorf("networks = %q", got)
	}

	// Nothing crosses the border.
	n.refuses(instance.CodeInvalid, `only for the group "lab"`, n.put("spy", "shed", instance.Spec{Network: "group-lab"}))
	n.refuses(instance.CodeInvalid, "cannot share", n.put("spy", "shed", instance.Spec{ShareNetwork: "web"}))
	n.refuses(instance.CodeInvalid, "cannot share", n.put("spy", "lab", instance.Spec{ShareNetwork: "other"}))
	n.refuses(instance.CodeInvalid, "isolated", n.put("spy", "lab", instance.Spec{Network: "host"}))
	_, err = n.PlanChange(t.Context(), ChangeRequest{Name: "web", Edit: edit(func(s *instance.Spec) { s.Network = "host" })})
	n.refuses(instance.CodeInvalid, "isolated", err)
	_, err = n.PlanGroup(t.Context(), GroupRequest{Name: "shed", ContainerNetwork: new("group-lab")})
	n.refuses(instance.CodeInvalid, "lab", err)

	// An instance goes from a network to the other with its group.
	move := func(name, group string) {
		t.Helper()
		op := n.wait(n.Change(t.Context(), ChangeRequest{Name: name, Group: group, Restart: true, Edit: edit(func(*instance.Spec) {})}))
		if op.Status != store.Succeeded {
			t.Fatalf("move: %+v", op)
		}
	}
	move("db", "shed")
	move("other", "lab")
	if got := n.networkOf("db") + " " + n.networkOf("other"); got != "virtualfleet group-lab" {
		t.Errorf("networks = %q", got)
	}

	// Without the Internet, it is another network. The first one goes away.
	plan, err := n.PlanGroup(t.Context(), GroupRequest{Name: "lab", Internet: new(false)})
	if err != nil || len(plan.Interrupts) != 2 || !strings.Contains(strings.Join(plan.Actions, "\n"), "move web to the network group-lab-offline") {
		t.Errorf("plan = %+v %v", plan, err)
	}
	_, _, err = n.ChangeGroup(t.Context(), GroupRequest{Name: "lab", Internet: new(false)})
	n.refuses(instance.CodeRestart, "web", err)
	g := n.rule(GroupRequest{Name: "lab", Internet: new(false)})
	if len(g.Outside) > 0 || n.networkOf("web") != "group-lab-offline" {
		t.Errorf("group = %+v", g)
	}
	n.eventually("the first network goes away", func() bool { return !n.hasNetwork("group-lab") })

	n.rule(GroupRequest{Name: "lab", Isolated: new(false)})
	if got := n.networkOf("web"); got != commonNetwork {
		t.Errorf("network = %q", got)
	}
	n.eventually("the last network goes away", func() bool { return !n.hasNetwork("group-lab-offline") })
}

func TestIsolateAGroupThatLives(t *testing.T) {
	n := newNode(t)
	n.group(GroupRequest{Name: "lab"})
	for name, spec := range map[string]instance.Spec{"vpn": {}, "alone": {Network: "none"}} {
		if err := n.put(name, "lab", spec); err != nil {
			t.Fatal(err)
		}
	}
	if err := n.put("media", "lab", instance.Spec{ShareNetwork: "vpn"}); err != nil {
		t.Fatal(err)
	}
	g := n.rule(GroupRequest{Name: "lab", Isolated: new(true)})
	if len(g.Outside) > 0 || n.networkOf("vpn") != "group-lab" || n.networkOf("alone") != "none" || n.get("media").Spec.ShareNetwork != "vpn" {
		t.Errorf("group = %+v", g)
	}
	if s := n.get("media").State; s != instance.Running {
		t.Errorf("media is %s", s)
	}
	// Those that share a network stay together.
	_, err := n.PlanChange(t.Context(), ChangeRequest{Name: "vpn", Group: "default", Edit: edit(func(*instance.Spec) {})})
	n.refuses(instance.CodeInvalid, "media", err)
	n.act(instance.Delete, "media")
	n.act(instance.Delete, "vpn")
	n.act(instance.Delete, "alone")
	if err := n.DeleteGroup(t.Context(), "lab"); err != nil {
		t.Fatal(err)
	}
	if n.hasNetwork("group-lab") {
		t.Error("the network stays without its group")
	}
}

func TestAdoptionRespectsTheGroup(t *testing.T) {
	n := newNode(t)
	n.group(GroupRequest{Name: "closed", Isolated: new(true)})
	n.group(GroupRequest{Name: "full", VCPU: new(1.0)})
	n.ctrs.Put(instance.Observed{Kind: instance.Container, Name: "old", EngineID: "o", State: instance.Stopped})
	for group, words := range map[string]string{"closed": "isolated", "full": "limit"} {
		plan, err := n.PlanAdoption(t.Context(), AdoptionRequest{Group: group, Instances: []AdoptionChoice{{Name: "old"}}})
		if err != nil || len(plan.Problems) != 1 || plan.Problems[0].Code != ProblemGroup || !strings.Contains(plan.Problems[0].Message, words) {
			t.Errorf("%s: %+v %v", group, plan.Problems, err)
		}
	}
}

func TestAnEntrypointForAGroup(t *testing.T) {
	n := newNode(t)
	n.group(GroupRequest{Name: "lab", Isolated: new(true)})
	n.group(GroupRequest{Name: "shed"})
	n.create("db")
	request := EntrypointRequest{Name: "db-in", Target: new("db"), TargetPort: new(uint16(5432)), Protocol: new(traffic.TCP), Port: new(porttest.Free(t)), From: &[]string{"shed"}}
	_, err := n.CreateEntrypoint(t.Context(), request)
	n.refuses(instance.CodeInvalid, "not isolated", err)
	request.From = &[]string{"nowhere"}
	_, err = n.CreateEntrypoint(t.Context(), request)
	n.refuses(instance.CodeNotFound, "nowhere", err)
	request.From = &[]string{"lab", "lab"}
	if e, err := n.CreateEntrypoint(t.Context(), request); err != nil || !slices.Equal(e.Spec.From, []string{"lab"}) {
		t.Fatalf("entrypoint = %+v %v", e.Spec, err)
	}
	read := func() traffic.Route {
		v, err := n.Service.look(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		own := router{service: n.Service} // the one of the server writes to itself meanwhile
		routes, err := own.routes(t.Context(), v)
		if err != nil || len(routes) != 1 {
			t.Fatalf("routes = %+v %v", routes, err)
		}
		return routes[0]
	}
	if r := read(); !r.Restricted || len(r.From) != 0 {
		t.Errorf("without a network: %+v", r)
	}
	if err := n.put("web", "lab", instance.Spec{}); err != nil {
		t.Fatal(err)
	}
	if r := read(); !r.Restricted || len(r.From) != 1 || r.From[0].Bits() != 24 {
		t.Errorf("route = %+v", r)
	}

	_, err = n.PlanGroup(t.Context(), GroupRequest{Name: "lab", Isolated: new(false)})
	n.refuses(instance.CodeInUse, "db-in", err)
	n.act(instance.Delete, "web")
	n.refuses(instance.CodeInUse, "db-in", n.DeleteGroup(t.Context(), "lab"))
	if _, err := n.ChangeEntrypoint(t.Context(), EntrypointRequest{Name: "db-in", From: &[]string{}}); err != nil {
		t.Fatal(err)
	}
	if r := read(); r.Restricted {
		t.Errorf("route = %+v", r)
	}
}

func TestABackupComesBackInItsGroup(t *testing.T) {
	n := newNode(t)
	n.destinationAt("nas")
	n.group(GroupRequest{Name: "lab"})
	if err := n.put("web", "lab", instance.Spec{}); err != nil {
		t.Fatal(err)
	}
	b := n.backup("web")

	// The group was isolated since: neither the copy nor the original leaves it.
	n.rule(GroupRequest{Name: "lab", Isolated: new(true)})
	n.wait(n.RestoreBackup(t.Context(), RestoreRequest{ID: b.ID, As: "web2"}))
	n.wait(n.RestoreBackup(t.Context(), RestoreRequest{ID: b.ID, Restart: true}))
	for _, name := range []string{"web", "web2"} {
		if got := n.networkOf(name); got != "group-lab" {
			t.Errorf("%s is on %q", name, got)
		}
	}
	n.idle("web")

	// A quota counts what comes back.
	n.rule(GroupRequest{Name: "lab", Instances: new(2)})
	_, err := n.PlanRestoreBackup(t.Context(), RestoreRequest{ID: b.ID, As: "web3"})
	n.refuses(instance.CodeQuota, "lab", err)

	// Without its group, it comes back in the usual one, on a network that exists.
	inside := n.backup("web")
	n.act(instance.Delete, "web")
	n.act(instance.Delete, "web2")
	if err := n.DeleteGroup(t.Context(), "lab"); err != nil {
		t.Fatal(err)
	}
	plan, err := n.PlanRestoreBackup(t.Context(), RestoreRequest{ID: inside.ID})
	if err != nil || len(plan.Warnings) == 0 || !strings.Contains(plan.Warnings[0], "lab") {
		t.Errorf("plan = %+v %v", plan, err)
	}
	n.wait(n.RestoreBackup(t.Context(), RestoreRequest{ID: inside.ID}))
	if got := n.get("web"); got.Group != instance.DefaultGroup || got.Spec.Network != commonNetwork || got.State != instance.Running {
		t.Errorf("made again = %+v", got)
	}
	_, err = n.PlanRestoreBackup(t.Context(), RestoreRequest{ID: b.ID, As: "web4", Group: "nowhere"})
	n.refuses(instance.CodeNotFound, "nowhere", err)
}
