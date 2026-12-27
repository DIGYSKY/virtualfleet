package core

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

func edit(change func(*instance.Spec)) func(instance.Spec) (instance.Spec, error) {
	return func(s instance.Spec) (instance.Spec, error) {
		change(&s)
		return s, nil
	}
}

func (n *node) createVM(name string) {
	n.t.Helper()
	op := n.wait(n.Create(n.t.Context(), CreateRequest{Name: name, Kind: instance.VM, Spec: instance.Spec{Image: "debian-13", Disk: 10 << 30}}))
	if op.Status != store.Succeeded {
		n.t.Fatalf("create: %+v", op)
	}
}

func (n *node) refuses(code instance.Code, words string, err error) {
	n.t.Helper()
	if instance.CodeOf(err) != code || !strings.Contains(err.Error(), words) {
		n.t.Errorf("error = %v (%s), want %s about %q", err, instance.CodeOf(err), code, words)
	}
}

func TestChangeAContainer(t *testing.T) {
	n := newNode(t)
	n.create("web")
	image := ChangeRequest{Name: "web", Edit: edit(func(s *instance.Spec) { s.Image, s.Description = "nginx:2", "the shop" })}
	plan, err := n.PlanChange(t.Context(), image)
	if err != nil || len(plan.Changes) != 2 || !slices.Equal(plan.Interrupts, []string{"web"}) {
		t.Errorf("plan = %+v %v", plan, err)
	}
	_, err = n.Change(t.Context(), image)
	n.refuses(instance.CodeRestart, "web", err)
	if got := n.ctrs.Get("web").Image; got != "nginx" {
		t.Errorf("the image changed without an agreement: %s", got)
	}
	image.Restart, image.Group = true, "shop"
	if op := n.wait(n.Change(t.Context(), image)); op.Status != store.Succeeded {
		t.Fatalf("change: %+v", op)
	}
	d := n.get("web")
	if d.Image != "nginx:2" || d.Description != "the shop" || d.Group != "shop" || d.Drift != "" || d.State != instance.Running {
		t.Errorf("after: %+v", d.Instance)
	}

	// What only VirtualFleet knows takes nobody's agreement.
	calls := len(n.ctrs.Calls())
	if op := n.wait(n.Change(t.Context(), ChangeRequest{Name: "web", Edit: edit(func(s *instance.Spec) { s.Tags = []string{"a"} })})); op.Status != store.Succeeded {
		t.Errorf("tags: %+v", op)
	}
	if len(n.ctrs.Calls()) != calls {
		t.Errorf("the engine was asked something: %v", n.ctrs.Calls()[calls:])
	}
	if op := n.wait(n.Change(t.Context(), ChangeRequest{Name: "web", Edit: edit(func(*instance.Spec) {})})); op.Status != store.Succeeded {
		t.Errorf("nothing: %+v", op)
	}
}

func TestAFailedChangeLeavesTheSettings(t *testing.T) {
	n := newNode(t)
	n.create("web")
	n.ctrs.Fail(instance.Change, errors.New("no such image"))
	op := n.wait(n.Change(t.Context(), ChangeRequest{
		Name: "web", Group: "shop", Restart: true, Edit: edit(func(s *instance.Spec) { s.Image = "nginx:2" }),
	}))
	if op.Status != store.Failed || !strings.Contains(op.Error, "no such image") {
		t.Errorf("operation = %+v", op)
	}
	if d := n.get("web"); d.Spec.Image != "nginx" || d.Group != "default" || d.Drift != "" {
		t.Errorf("after: %+v %+v", d.Instance, d.Spec)
	}
}

func TestAVMWaitsForItsNextStart(t *testing.T) {
	n := newNode(t)
	n.createVM("vm")
	more := ChangeRequest{Name: "vm", Edit: edit(func(s *instance.Spec) { s.Memory = 2 << 30 })}
	plan, err := n.PlanChange(t.Context(), more)
	if err != nil || len(plan.Interrupts) != 0 || !strings.Contains(strings.Join(plan.Actions, "\n"), "next start") {
		t.Errorf("plan = %+v %v", plan, err)
	}
	n.wait(n.Change(t.Context(), more))
	d := n.get("vm")
	if !d.Pending || d.Memory != 1<<30 || d.Drift != "" || d.Spec.Memory != 2<<30 {
		t.Errorf("pending: %+v", d.Instance)
	}
	more.Edit, more.Restart = edit(func(s *instance.Spec) { s.Memory = 3 << 30 }), true
	n.wait(n.Change(t.Context(), more))
	if d := n.get("vm"); d.Pending || d.Memory != 3<<30 {
		t.Errorf("restarted: %+v", d.Instance)
	}
}

func TestWhoEntersAVM(t *testing.T) {
	const key = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIL0000000000000000000000000000000000000000000 noa"
	n := newNode(t)
	n.createVM("vm")
	n.create("web")
	request := func(name string) ChangeRequest {
		return ChangeRequest{Name: name, Password: "a long secret", Edit: edit(func(s *instance.Spec) { s.SSHKeys = []string{key} })}
	}
	plan, err := n.PlanChange(t.Context(), request("vm"))
	said, _ := json.Marshal(plan)
	if err != nil || len(plan.Interrupts) != 0 || len(plan.Changes) != 2 || strings.Contains(string(said), "$2a$") || strings.Contains(string(said), "secret") ||
		!strings.Contains(plan.Actions[0], "at once") {
		t.Errorf("plan = %s %v", said, err)
	}
	if op := n.wait(n.Change(t.Context(), request("vm"))); op.Status != store.Succeeded {
		t.Fatalf("change: %+v", op)
	}
	d := n.get("vm")
	if !slices.Equal(d.Spec.SSHKeys, []string{key}) || !d.PasswordLogin || d.Pending || d.Drift != "" {
		t.Errorf("after: %+v %+v", d.Instance, d.Spec)
	}
	if bcrypt.CompareHashAndPassword([]byte(d.Spec.PasswordHash), []byte("a long secret")) != nil {
		t.Error("another password was kept")
	}

	for _, agent := range []instance.GuestAgent{instance.AgentSilent, instance.AgentNone} {
		n.vms.SetAgent(agent)
		_, err = n.Change(t.Context(), ChangeRequest{Name: "vm", Password: "another one", Edit: edit(func(*instance.Spec) {})})
		n.refuses(instance.CodeNoAgent, "qemu-guest-agent", err)
	}
	n.vms.SetAgent(instance.AgentReady)
	_, err = n.PlanChange(t.Context(), ChangeRequest{Name: "vm", Password: "short", Edit: edit(func(*instance.Spec) {})})
	n.refuses(instance.CodeInvalid, "8", err)
	_, err = n.PlanChange(t.Context(), ChangeRequest{Name: "web", Password: "a long secret", Edit: edit(func(*instance.Spec) {})})
	n.refuses(instance.CodeInvalid, "VM", err)
	n.act(instance.Stop, "vm")
	_, err = n.PlanChange(t.Context(), ChangeRequest{Name: "vm", Password: "a long secret", Edit: edit(func(*instance.Spec) {})})
	n.refuses(instance.CodeInvalid, "must run", err)
}

func TestWrongChanges(t *testing.T) {
	n := newNode(t)
	n.createVM("vm")
	n.create("web")
	n.ctrs.Put(instance.Observed{EngineID: "x", Name: "movies"})
	for _, tt := range []struct {
		name   string
		change func(*instance.Spec)
		code   instance.Code
		words  string
	}{
		{"vm", func(s *instance.Spec) { s.User = "me" }, instance.CodeInvalid, "user only counts"},
		{"vm", func(s *instance.Spec) { s.Disk = 1 << 30 }, instance.CodeInvalid, "only grow"},
		{"vm", func(s *instance.Spec) { s.Env = map[string]string{"A": "1"} }, instance.CodeInvalid, "env only applies"},
		{"vm", func(s *instance.Spec) { s.Mounts = []instance.Mount{{Source: "a", Target: "/a"}} }, instance.CodeInvalid, "volumes only applies"},
		{"web", func(s *instance.Spec) { s.Image = "" }, instance.CodeInvalid, "image is missing"},
		{"movies", func(*instance.Spec) {}, instance.CodeReadOnly, "read-only"},
		{"nobody", func(*instance.Spec) {}, instance.CodeNotFound, "nobody"},
	} {
		_, err := n.Change(t.Context(), ChangeRequest{Name: tt.name, Restart: true, Edit: edit(tt.change)})
		n.refuses(tt.code, tt.words, err)
	}
	_, err := n.Change(t.Context(), ChangeRequest{Name: "web", Group: "No", Edit: edit(func(*instance.Spec) {})})
	n.refuses(instance.CodeInvalid, "group", err)
}

func TestReplicasFollowTheirOrigin(t *testing.T) {
	n := newNode(t)
	n.wait(n.Create(t.Context(), CreateRequest{Name: "site", Kind: instance.Container, Spec: instance.Spec{
		Image: "nginx", Ports: []instance.Port{{Host: 8080, Container: 80}},
	}}))
	if _, operations, err := n.Scale(t.Context(), ScaleRequest{Name: "site", Replicas: new(2)}); err != nil {
		t.Fatal(err)
	} else {
		for _, op := range operations {
			n.wait(op, nil)
		}
	}
	_, err := n.Change(t.Context(), ChangeRequest{Name: "site-replica-0", Edit: edit(func(*instance.Spec) {})})
	n.refuses(instance.CodeInvalid, "replica", err)
	n.wait(n.Change(t.Context(), ChangeRequest{Name: "site", Restart: true, Edit: edit(func(s *instance.Spec) { s.Image = "nginx:2" })}))
	n.eventually("the replicas follow", func() bool {
		a, b := n.get("site-replica-0"), n.get("site-replica-1")
		return a.Image == "nginx:2" && b.Image == "nginx:2" && len(a.Spec.Ports) == 0
	})

	// The replicas keep what works when their origin could not change.
	n.ctrs.Fail(instance.Change, errors.New("no such image"))
	n.wait(n.Change(t.Context(), ChangeRequest{Name: "site", Restart: true, Edit: edit(func(s *instance.Spec) { s.Image = "nginx:3" })}))
	n.eventually("every operation ends", func() bool {
		open, err := n.state.Open(t.Context())
		return err == nil && len(open) == 0
	})
	calls := strings.Count(strings.Join(n.ctrs.Calls(), "\n"), "change site-replica-0")
	if d := n.get("site-replica-0"); d.Spec.Image != "nginx:2" || calls != 1 {
		t.Errorf("replica: %+v, %d changes", d.Spec, calls)
	}
}

func TestContainersThatShareANetworkFollow(t *testing.T) {
	n := newNode(t)
	n.create("vpn")
	n.wait(n.Create(t.Context(), CreateRequest{Name: "media", Kind: instance.Container, Spec: instance.Spec{Image: "jellyfin", ShareNetwork: "vpn"}}))
	vpn := n.ctrs.Get("vpn").EngineID
	n.ctrs.Alter("media", func(o *instance.Observed) { o.NetworkOf = vpn })
	req := ChangeRequest{Name: "vpn", Restart: true, Edit: edit(func(s *instance.Spec) { s.Image = "vpn:2" })}
	plan, err := n.PlanChange(t.Context(), req)
	if err != nil || !slices.Equal(plan.Interrupts, []string{"vpn", "media"}) {
		t.Errorf("plan = %+v %v", plan, err)
	}
	n.wait(n.Change(t.Context(), req))
	n.eventually("media is recreated", func() bool { return slices.Contains(n.ctrs.Calls(), "change media") })
	n.eventually("media runs", func() bool { return n.get("media").State == instance.Running })

	n.act(instance.Restart, "vpn")
	n.eventually("media restarts too", func() bool {
		return n.get("media").State == instance.Running && slices.Contains(n.ctrs.Calls(), "stop media")
	})

	// A stop cuts the network of media until both start again.
	n.act(instance.Stop, "vpn")
	stops := func() int { return strings.Count(strings.Join(n.ctrs.Calls(), "\n"), "stop media") }
	before := stops()
	n.act(instance.Start, "vpn")
	n.eventually("media restarts after the start", func() bool { return stops() == before+1 && n.get("media").State == instance.Running })
	n.act(instance.Start, "vpn")
	if stops() != before+1 {
		t.Error("media restarted although the network never stopped")
	}

	n.ctrs.Put(instance.Observed{EngineID: "other", Name: "torrent", State: instance.Running, NetworkOf: vpn})
	req.Edit = edit(func(s *instance.Spec) { s.Image = "vpn:3" })
	_, err = n.Change(t.Context(), req)
	n.refuses(instance.CodeReadOnly, "torrent", err)
}

func TestProtectedInstancesAreNotDeleted(t *testing.T) {
	n := newNode(t)
	n.create("web")
	n.wait(n.Change(t.Context(), ChangeRequest{Name: "web", Edit: edit(func(s *instance.Spec) { s.Protected = true })}))
	_, err := n.PlanAction(t.Context(), ActionRequest{Name: "web", Action: instance.Delete})
	n.refuses(instance.CodeProtected, "web", err)
	_, err = n.Act(t.Context(), ActionRequest{Name: "web", Action: instance.Delete})
	n.refuses(instance.CodeProtected, "web", err)
	n.wait(n.Change(t.Context(), ChangeRequest{Name: "web", Edit: edit(func(s *instance.Spec) { s.Protected = false })}))
	if op := n.act(instance.Delete, "web"); op.Status != store.Succeeded {
		t.Errorf("delete: %+v", op)
	}
}

func TestClone(t *testing.T) {
	n := newNode(t)
	n.wait(n.Create(t.Context(), CreateRequest{Name: "web", Kind: instance.Container, Group: "shop", Spec: instance.Spec{
		Image: "nginx", Protected: true, Network: "lan", IP: "10.0.0.5", Ports: []instance.Port{{Host: 8080, Container: 80}},
		Mounts: []instance.Mount{{Source: "data", Target: "/data"}, {Source: "/srv", Target: "/srv"}},
	}}))
	_, err := n.Clone(t.Context(), CloneRequest{Source: "web", Name: "copy"})
	n.refuses(instance.CodeRestart, "stop", err)
	n.act(instance.Stop, "web")
	plan, err := n.PlanClone(t.Context(), CloneRequest{Source: "web", Name: "copy"})
	if text := strings.Join(plan.Actions, "\n"); err != nil || !strings.Contains(text, "copy-data") || !strings.Contains(text, "share the directory /srv") {
		t.Errorf("plan = %v %v", plan.Actions, err)
	}
	_, err = n.Clone(t.Context(), CloneRequest{Source: "web", Name: "web"})
	n.refuses(instance.CodeNameTaken, "web", err)

	release := n.ctrs.Block()
	op, err := n.Clone(t.Context(), CloneRequest{Source: "web", Name: "copy"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = n.Act(t.Context(), ActionRequest{Name: "web", Action: instance.Start})
	n.refuses(instance.CodeBusy, "copied", err)
	_, err = n.Change(t.Context(), ChangeRequest{Name: "web", Restart: true, Edit: edit(func(s *instance.Spec) { s.Image = "x" })})
	n.refuses(instance.CodeBusy, "copied", err)
	release()
	if op = n.wait(op, nil); op.Status != store.Succeeded {
		t.Fatalf("clone: %+v", op)
	}
	d := n.get("copy")
	if d.State != instance.Running || d.Group != "shop" || d.Protected || d.Spec.IP != "" || d.Spec.Ports[0].Host != 0 || d.Spec.Mounts[0].Source != "copy-data" {
		t.Errorf("copy: %+v %+v", d.Instance, d.Spec)
	}
	if s := n.get("web").Spec; s.IP == "" || s.Mounts[0].Source != "data" || !s.Protected {
		t.Errorf("the original changed: %+v", s)
	}
}

func TestAFailedCloneLeavesNothing(t *testing.T) {
	n := newNode(t)
	n.create("web")
	n.act(instance.Stop, "web")
	n.ctrs.Fail(instance.Clone, errors.New("disk full"))
	if op := n.wait(n.Clone(t.Context(), CloneRequest{Source: "web", Name: "copy"})); op.Status != store.Failed {
		t.Errorf("clone: %+v", op)
	}
	if _, err := n.Instance(t.Context(), "copy", ""); instance.CodeOf(err) != instance.CodeNotFound {
		t.Errorf("the copy is still there: %v", err)
	}
	if op := n.act(instance.Start, "web"); op.Status != store.Succeeded {
		t.Errorf("the original is stuck: %+v", op)
	}
}

func TestSettleADrift(t *testing.T) {
	n := newNode(t)
	n.wait(n.Create(t.Context(), CreateRequest{Name: "web", Kind: instance.Container, Spec: instance.Spec{Image: "nginx", Memory: 1 << 30}}))
	_, err := n.SettleDrift(t.Context(), DriftRequest{Name: "web"})
	n.refuses(instance.CodeInvalid, "nothing to settle", err)

	n.ctrs.Alter("web", func(o *instance.Observed) { o.Memory = 2 << 30 })
	if op, err := n.SettleDrift(t.Context(), DriftRequest{Name: "web", Accept: true}); op != nil || err != nil {
		t.Errorf("accept: %+v %v", op, err)
	}
	if d := n.get("web"); d.Drift != "" || d.Spec.Memory != 2<<30 {
		t.Errorf("accepted: %+v %+v", d.Instance, d.Spec)
	}

	n.ctrs.Alter("web", func(o *instance.Observed) { o.Memory, o.State = 3<<30, instance.Stopped })
	plan, err := n.PlanDrift(t.Context(), DriftRequest{Name: "web"})
	if err != nil || len(plan.Changes) != 1 || plan.Changes[0].Setting != "memory" || plan.Changes[0].Effect != instance.Recreate || len(plan.Interrupts) != 0 {
		t.Errorf("plan: %+v %v", plan, err)
	}
	op, err := n.SettleDrift(t.Context(), DriftRequest{Name: "web"})
	if err != nil {
		t.Fatal(err)
	}
	n.wait(*op, nil)
	if d := n.get("web"); d.Drift != "" || d.Memory != 2<<30 || d.State != instance.Running {
		t.Errorf("restored: %+v", d.Instance)
	}

	n.ctrs.Remove("web")
	_, err = n.SettleDrift(t.Context(), DriftRequest{Name: "web", Accept: true})
	n.refuses(instance.CodeInvalid, "no longer exists", err)
	if op, err = n.SettleDrift(t.Context(), DriftRequest{Name: "web"}); err != nil {
		t.Fatal(err)
	}
	if done := n.wait(*op, nil); done.Status != store.Succeeded || n.get("web").State != instance.Running {
		t.Errorf("created again: %+v %+v", done, n.get("web").Instance)
	}
}

func TestSettleOtherSettings(t *testing.T) {
	n := newNode(t)
	n.wait(n.Create(t.Context(), CreateRequest{Name: "web", Kind: instance.Container, Spec: instance.Spec{
		Image: "nginx:1", Env: map[string]string{"TOKEN": "s3cret"}, Ports: []instance.Port{{Host: 8080, Container: 80}},
	}}))
	if d := n.get("web"); d.Drift != "" {
		t.Fatalf("it drifts from the start: %s", d.Drift)
	}
	alter := func(image string) {
		n.ctrs.Alter("web", func(o *instance.Observed) {
			o.Settings.Spec.Image, o.Settings.Spec.Env = image, map[string]string{"TOKEN": "0ther", "NEW": "x"}
			o.Settings.Spec.Mounts = []instance.Mount{{Source: "/etc", Target: "/host"}}
		})
	}
	alter("nginx:2")
	for accept, want := range map[bool]string{
		true:  "keep the variables NEW, TOKEN|keep image nginx:2, not nginx:1|keep volumes /etc:/host, not none",
		false: "put back the variables NEW, TOKEN|put back image nginx:1, not nginx:2|put back volumes none, not /etc:/host",
	} {
		plan, err := n.PlanDrift(t.Context(), DriftRequest{Name: "web", Accept: accept})
		if got := strings.Join(plan.Actions, "|"); err != nil || !strings.Contains(got, want) || strings.Contains(got, "s3cret") || strings.Contains(got, "0ther") {
			t.Errorf("plan: %s %v", got, err)
		}
		if len(plan.Changes) != 3 {
			t.Errorf("changes: %+v", plan.Changes)
		}
	}
	op, err := n.SettleDrift(t.Context(), DriftRequest{Name: "web"})
	if err != nil {
		t.Fatal(err)
	}
	n.wait(*op, nil)
	if d := n.get("web"); d.Drift != "" || d.Spec.Image != "nginx:1" || d.Spec.Env["TOKEN"] != "s3cret" {
		t.Errorf("restored: %q %+v", d.Drift, d.Spec)
	}
	alter("nginx:3")
	if _, err := n.SettleDrift(t.Context(), DriftRequest{Name: "web", Accept: true}); err != nil {
		t.Fatal(err)
	}
	if d := n.get("web"); d.Drift != "" || d.Spec.Image != "nginx:3" || len(d.Spec.Env) != 2 || len(d.Spec.Mounts) != 1 || len(d.Spec.Ports) != 1 {
		t.Errorf("accepted: %q %+v", d.Drift, d.Spec)
	}
}

func TestPortsOfAVM(t *testing.T) {
	n := newNode(t)
	n.vms.SetAddress("192.0.2.7")
	n.createVM("vm")
	set := func(ports ...instance.Port) error {
		op, err := n.Change(t.Context(), ChangeRequest{Name: "vm", Edit: edit(func(s *instance.Spec) { s.Ports = ports })})
		if err == nil {
			n.wait(op, nil)
		}
		return err
	}
	if err := set(instance.Port{HostIP: "127.0.0.1", Host: 18423, Container: 80}); err != nil {
		t.Fatal(err)
	}
	look := func() ([]traffic.Route, error) {
		n.router.syncing.Lock()
		defer n.router.syncing.Unlock()
		v, err := n.Service.look(t.Context())
		if err != nil {
			return nil, err
		}
		return n.router.routes(t.Context(), v)
	}
	routes, err := look()
	if err != nil || len(routes) != 1 || routes[0].Port != 18423 || len(routes[0].Backends) != 1 || routes[0].Backends[0].Address != "192.0.2.7:80" {
		t.Errorf("routes = %+v %v", routes, err)
	}
	if d := n.get("vm"); len(d.Ports) != 1 || d.Pending {
		t.Errorf("ports: %+v", d.Instance)
	}
	n.createVM("other")
	_, err = n.Change(t.Context(), ChangeRequest{Name: "other", Edit: edit(func(s *instance.Spec) { s.Ports = []instance.Port{{Host: 18423, Container: 22}} })})
	n.refuses(instance.CodePortInUse, "vm", err)
	n.refuses(instance.CodeInvalid, "twice", set(instance.Port{Host: 18424, Container: 1}, instance.Port{Host: 18424, Container: 2}))
	n.vms.SetDown(errors.New("libvirt restarts"))
	if routes, err = look(); err != nil || len(routes[0].Backends) != 1 {
		t.Errorf("the port closed with libvirt: %+v %v", routes, err)
	}
	n.vms.SetDown(nil)
	n.refuses(instance.CodeInvalid, "tcp", set(instance.Port{Host: 53, Container: 53, Protocol: "udp"}))
}

func TestBackToTheDefaults(t *testing.T) {
	n := newNode(t)
	n.wait(n.Create(t.Context(), CreateRequest{
		Name: "web", Kind: instance.Container,
		Spec: instance.Spec{Image: "nginx", NoNewPrivileges: new(false), LogSize: 1 << 20, LogFiles: 1},
	}))
	op, err := n.Change(t.Context(), ChangeRequest{
		Name: "web", Restart: true, Reset: []string{"no_new_privileges", "log_size", "log_files", "description"},
		Edit: edit(func(s *instance.Spec) { s.NoNewPrivileges, s.LogSize, s.LogFiles = nil, 0, 0 }),
	})
	n.wait(op, err)
	spec := n.get("web").record.Spec
	if spec.NoNewPrivileges == nil || !*spec.NoNewPrivileges || spec.LogSize != defaultLogSize || spec.LogFiles != defaultLogFiles {
		t.Errorf("spec: %+v", spec)
	}
}

func TestUnusualSpecs(t *testing.T) {
	vm := instance.Spec{Image: "debian-13", VCPU: 2, Memory: 1 << 30, Disk: 1 << 30, Firmware: "uefi"}
	for words, change := range map[string]func(*instance.Spec){
		"vcpu must":              func(s *instance.Spec) { s.VCPU = 1e6 },
		"whole number":           func(s *instance.Spec) { s.VCPU = 1.5 },
		"even number":            func(s *instance.Spec) { s.VCPU, s.CPUTopology = 3, "threads" },
		"percentage":             func(s *instance.Spec) { s.CPULimit = 200 },
		"negative":               func(s *instance.Spec) { s.DiskIOPS = -1 },
		"memory_min":             func(s *instance.Spec) { s.MemoryMin = 2 << 30 },
		"UEFI":                   func(s *instance.Spec) { s.SecureBoot, s.Firmware = true, "bios" },
		"TPM":                    func(s *instance.Spec) { s.TPM, s.Firmware = true, "" },
		"address and its":        func(s *instance.Spec) { s.IP = "10.0.0.1" },
		"gateway":                func(s *instance.Spec) { s.IP, s.Gateway = "10.0.0.1/24", "10.1.0.1" },
		"MAC":                    func(s *instance.Spec) { s.MAC = "01:00:00:00:00:00" },
		"cpuset":                 func(s *instance.Spec) { s.CPUSet = "a" },
		"time zone":              func(s *instance.Spec) { s.Timezone = "../../etc" },
		"package":                func(s *instance.Spec) { s.Packages = []string{"-y"} },
		"PCI":                    func(s *instance.Spec) { s.PCI = []string{"1"} },
		"USB":                    func(s *instance.Spec) { s.USB = []string{"1"} },
		"screen":                 func(s *instance.Spec) { s.Video = "none" },
		"unknown disk_bus":       func(s *instance.Spec) { s.DiskBus = "ide" },
		"no image":               func(s *instance.Spec) { s.Source = instance.SourceNetwork },
		"ready-made":             func(s *instance.Spec) { s.Source, s.User = instance.SourceISO, "me" },
		"disk name":              func(s *instance.Spec) { s.Disks = []*instance.Disk{{Name: "../x", Size: 1}} },
		"tag":                    func(s *instance.Spec) { s.Tags = []string{"a", "a"} },
		"control character":      func(s *instance.Spec) { s.Description = "a\x1b" },
		"hostname":               func(s *instance.Spec) { s.Hostname = "a b" },
		"DNS":                    func(s *instance.Spec) { s.DNS = []string{"dns.example"} },
		"mtu":                    func(s *instance.Spec) { s.MTU = 1 },
		"configuration is empty": func(s *instance.Spec) { s.CloudConfig = "#cloud-config\n---\n" },
		"cloud":                  func(s *instance.Spec) { s.CloudConfig = "users: [{name: root}]" },
	} {
		spec := vm.Clone()
		change(&spec)
		if err := checkSpec(instance.VM, &spec); err == nil || !strings.Contains(err.Error(), words) {
			t.Errorf("%s: %v", words, err)
		}
	}
	for words, change := range map[string]func(*instance.Spec){
		"own ports":     func(s *instance.Spec) { s.ShareNetwork, s.Ports = "vpn", []instance.Port{{Container: 1}} },
		"fixed address": func(s *instance.Spec) { s.IP = "172.17.0.9" },
		"capability":    func(s *instance.Spec) { s.Capabilities = []string{"net admin"} },
		"device":        func(s *instance.Spec) { s.Devices = []string{"/etc/shadow"} },
		"directory":     func(s *instance.Spec) { s.Directory = "app" },
		"health check":  func(s *instance.Spec) { s.Health = &instance.HealthCheck{Interval: 3} },
		"swap needs":    func(s *instance.Spec) { s.Swap = new(int64(0)) },
		"log_files":     func(s *instance.Spec) { s.LogSize, s.LogFiles = 0, 3 },
		"invalid user":  func(s *instance.Spec) { s.User = "a b" },
		"only applies":  func(s *instance.Spec) { s.TPM = true },
	} {
		spec := instance.Spec{Image: "nginx"}
		change(&spec)
		if err := checkSpec(instance.Container, &spec); err == nil || !strings.Contains(err.Error(), words) {
			t.Errorf("%s: %v", words, err)
		}
	}

	full := vm.Clone()
	full.CPUModel, full.Balloon, full.Upgrade = "host", new(true), new(false)
	full.Disks = []*instance.Disk{{Size: 1}, {Name: "disk2", Size: 2}, {Size: 3}}
	if err := checkSpec(instance.VM, &full); err != nil || full.CPUModel != "" || full.Balloon != nil || full.Upgrade != nil ||
		full.Disks[0].Name != "disk3" || full.Disks[2].Name != "disk4" {
		t.Errorf("tidied: %+v %v", full, err)
	}
	// The lists of what belongs to each kind must cover every setting they name.
	fields := map[string]bool{}
	for name := range (instance.Spec{Env: map[string]string{"a": "b"}, Disk: 1}).Fields() {
		fields[name] = true
	}
	if !slices.Contains(onlyIn[instance.Container], "env") || !fields["env"] || !fields["disk"] {
		t.Error("the names of the settings changed")
	}
}
