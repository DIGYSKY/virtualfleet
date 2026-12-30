package core

import (
	"net"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/job/jobtest"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// listen gives a port of this machine that answers, as the one of a VM would.
func listen(t *testing.T) (port string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // it answers at once
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	_, port, _ = net.SplitHostPort(l.Addr().String())
	return port
}

func script(header string) map[string]string {
	return map[string]string{"deploy-vm.sh": "#!/bin/sh\n# vf: " + header + "\necho hello\n"}
}

// scripted deploys a script, in an app named web.
func (n *node) scripted(f *sourcetest.Forge, header string, req AppRequest) App {
	n.t.Helper()
	n.vms.SetAddress("127.0.0.1")
	f.Repository("web", script(header))
	if _, err := n.CreateProject(n.t.Context(), ProjectRequest{Name: "shop"}); err != nil {
		n.t.Fatal(err)
	}
	req.Project, req.Name, req.Repository, req.Script, req.Trigger = "shop", "web", new(f.URL+"/web"), new("deploy-vm.sh"), new(store.Manual)
	if _, err := n.CreateApp(n.t.Context(), req); err != nil {
		n.t.Fatal(err)
	}
	return n.settled("web", 1)
}

// machines lists the VMs, with what they do.
func (n *node) machines() string {
	n.t.Helper()
	list, err := n.Instances(n.t.Context(), Filter{})
	if err != nil {
		n.t.Fatal(err)
	}
	var out []string
	for _, i := range list.Items {
		if i.Kind == instance.VM {
			out = append(out, i.Name+" "+string(i.State))
		}
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

func TestScriptGetsANewVMForEachVersion(t *testing.T) {
	n, f, port := newNode(t), sourcetest.New(t), listen(t)
	var ran []jobtest.Script
	n.vms.OnScript(func(_ string, s jobtest.Script) (string, int) {
		ran = append(ran, s)
		return "installing\nthe key is hunter2\n", 0
	})
	a := n.scripted(f, "image=debian-13 vcpu=2 mem=2G disk=20G port="+port, AppRequest{
		Domain: "shop.example.org", Args: map[string]*string{"MODE": new("live")}, Secrets: map[string]*string{"KEY": new("hunter2")},
	})
	if a.Live == nil || a.Live.Error != "" || a.Keep != 1 || a.Instance == nil || a.Instance.Name != "web-v1" {
		t.Fatalf("app = %+v, latest = %+v, log:\n%s", a, a.Latest, n.log(1))
	}
	if env := ran[0].Env; env["MODE"] != "live" || env["KEY"] != "hunter2" || env["VF_VERSION"] != "1" || env["VF_PORT"] != port || env["VF_COMMIT"] != a.Live.Commit.Hash {
		t.Errorf("env = %v", env)
	}
	if spec := n.get("web-v1").Spec; spec.VCPU != 2 || spec.Memory != 2<<30 || spec.Disk != 20<<30 || spec.Image != "debian-13" || !spec.Runner {
		t.Errorf("spec = %+v", spec)
	}
	if log := n.log(1); strings.Contains(log, "hunter2") || !strings.Contains(log, "installing") || !strings.HasSuffix(log, "=> online") {
		t.Errorf("log:\n%s", log)
	}
	e, err := n.Entrypoint(t.Context(), "web")
	if err != nil || strconv.Itoa(int(e.Spec.TargetPort)) != port || e.Target != "web-v1" {
		t.Errorf("entrypoint = %+v %v", e, err)
	}

	// The next one takes over, and the first stays, stopped.
	next := listen(t)
	f.Commit("web", "second", script("vcpu=1 mem=1G port="+next))
	if r := n.release(n.Deploy(t.Context(), "web", "", false)); r.Status != store.ReleaseLive {
		t.Fatalf("release = %+v, log:\n%s", r, n.log(2))
	}
	if got := n.machines(); got != "web-v1 stopped, web-v2 running" {
		t.Errorf("machines = %s", got)
	}
	if e, err = n.Entrypoint(t.Context(), "web"); err != nil || strconv.Itoa(int(e.Spec.TargetPort)) != next || e.Target != "web-v2" {
		t.Errorf("entrypoint = %+v %v", e, err)
	}

	// Going back starts the first again, without its script.
	if r := n.release(n.Restore(t.Context(), "web", 1)); r.Status != store.ReleaseLive || r.Image != "web-v1" {
		t.Fatalf("release = %+v, log:\n%s", r, n.log(3))
	}
	if got := n.machines(); got != "web-v1 running, web-v2 stopped" || len(ran) != 2 {
		t.Errorf("machines = %s, scripts = %d", got, len(ran))
	}
	if e, err = n.Entrypoint(t.Context(), "web"); err != nil || strconv.Itoa(int(e.Spec.TargetPort)) != port {
		t.Errorf("entrypoint = %+v %v", e, err)
	}

	// Only one earlier version keeps its VM.
	n.release(n.Deploy(t.Context(), "web", "", false))
	n.eventually("the end of the older VM", func() bool { return n.machines() == "web-v1 stopped, web-v4 running" })

	if _, err := n.DeleteApp(t.Context(), "web", false); err != nil {
		t.Fatal(err)
	}
	n.eventually("the end of the VMs", func() bool { return n.machines() == "" })
}

func TestScriptThatFailsLeavesTheVersionOnline(t *testing.T) {
	n, f, port := newNode(t), sourcetest.New(t), listen(t)
	code := 0
	n.vms.OnScript(func(string, jobtest.Script) (string, int) { return "", code })
	header := "data=20G port=" + port
	n.scripted(f, header, AppRequest{})
	volumes := func() []Volume {
		list, _, err := n.Volumes(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return list
	}
	if list := volumes(); len(list) != 1 || list[0].MadeFor != "web" || list[0].Ownership != Managed {
		t.Fatalf("volumes = %+v, log:\n%s", list, n.log(1))
	}

	code = 3
	f.Commit("web", "second", script(header+" vcpu=1"))
	if r := n.release(n.Deploy(t.Context(), "web", "", false)); r.Status != store.ReleaseFailed || !strings.Contains(r.Error, "3") {
		t.Errorf("release = %+v", r)
	}
	if got := n.machines(); got != "web-v1 running" {
		t.Errorf("machines = %s, log:\n%s", got, n.log(2))
	}

	// Nothing answers on the port.
	code, n.deployer.ready = 0, 10*time.Millisecond
	f.Commit("web", "third", script("data=20G port=1"))
	if r := n.release(n.Deploy(t.Context(), "web", "", false)); r.Status != store.ReleaseFailed || !strings.Contains(r.Error, "nothing answers on the port 1") {
		t.Errorf("release = %+v", r)
	}
	if got := n.machines(); got != "web-v1 running" {
		t.Errorf("machines = %s, log:\n%s", got, n.log(3))
	}

	// The data disk goes from one to the next, and away with the last.
	n.deployer.ready = readyWait
	f.Commit("web", "fourth", script(header+" vcpu=1"))
	if r := n.release(n.Deploy(t.Context(), "web", "", false)); r.Status != store.ReleaseLive {
		t.Fatalf("release = %+v", r)
	}
	if got := n.machines(); got != "web-v1 stopped, web-v4 running" || len(volumes()) != 1 {
		t.Errorf("machines = %s, volumes = %+v", got, volumes())
	}
	plan, err := n.PlanDeleteApp(t.Context(), "web", false)
	if err != nil || !slices.ContainsFunc(plan.Actions, func(a string) bool { return strings.HasPrefix(a, "delete the data disk ") }) {
		t.Errorf("plan = %+v %v", plan, err)
	}
	if _, err := n.DeleteApp(t.Context(), "web", false); err != nil {
		t.Fatal(err)
	}
	n.eventually("the end of the data", func() bool { return n.machines() == "" && len(volumes()) == 0 })
}

func TestScriptThatAsksForMoreWaitsForSomeone(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.scripted(f, "mem=1G", AppRequest{Machine: func(m *store.Machine) { m.VCPU = 2 }})
	f.Commit("web", "second", script("mem=8G vcpu=16"))
	r := n.release(n.Deploy(t.Context(), "web", "", false))
	if r.Status != store.ReleaseFailed || !slices.Equal(r.Missing, []string{TooMuch}) || !strings.Contains(r.Error, "mem 8G instead of 1G") || strings.Contains(r.Error, "vcpu") {
		t.Fatalf("release = %+v", r)
	}
	if r := n.release(n.Deploy(t.Context(), "web", "", true)); r.Status != store.ReleaseLive {
		t.Fatalf("release = %+v", r)
	}
	if spec := n.get("web-v3").Spec; spec.VCPU != 2 || spec.Memory != 8<<30 {
		t.Errorf("spec = %+v", spec)
	}
	if r := n.release(n.Deploy(t.Context(), "web", "", false)); r.Status != store.ReleaseLive {
		t.Errorf("the next one: %+v", r)
	}
}

func TestScriptGoesOnAfterARestart(t *testing.T) {
	n, f, port := newNode(t), sourcetest.New(t), listen(t)
	begun, end := make(chan struct{}, 2), make(chan struct{})
	n.vms.OnScript(func(string, jobtest.Script) (string, int) {
		begun <- struct{}{}
		<-end
		return "done\n", 0
	})
	n.vms.SetAddress("127.0.0.1")
	f.Repository("web", script("data=1G port="+port))
	if _, err := n.CreateProject(t.Context(), ProjectRequest{Name: "shop"}); err != nil {
		t.Fatal(err)
	}
	_, err := n.CreateApp(t.Context(), AppRequest{
		Project: "shop", Name: "web", Repository: new(f.URL + "/web"), Script: new("deploy-vm.sh"), Trigger: new(store.Manual),
	})
	if err != nil {
		t.Fatal(err)
	}
	<-begun
	n.shutdown()
	close(end)
	n.boot()
	if a := n.settled("web", 1); a.Live == nil {
		t.Errorf("latest = %+v, log:\n%s", a.Latest, n.log(1))
	}
	if got := n.machines(); got != "web-v1 running" {
		t.Errorf("machines = %s", got)
	}
}

func TestScriptIsCanceled(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	hang := make(chan struct{})
	defer close(hang)
	n.scripted(f, "data=1G", AppRequest{})
	begun := make(chan struct{}, 1)
	n.vms.OnScript(func(string, jobtest.Script) (string, int) { begun <- struct{}{}; <-hang; return "", 0 })
	f.Commit("web", "second", script("data=1G vcpu=1"))
	r, err := n.Deploy(t.Context(), "web", "", false)
	if err != nil {
		t.Fatal(err)
	}
	<-begun
	if _, err := n.CancelRelease(t.Context(), "web", r.Number); err != nil {
		t.Fatal(err)
	}
	if r = n.release(r, nil); r.Status != store.ReleaseCanceled {
		t.Errorf("release = %+v", r)
	}
	if got := n.machines(); got != "web-v1 running" {
		t.Errorf("machines = %s, log:\n%s", got, n.log(2))
	}
}

func TestScriptSettings(t *testing.T) {
	n := newNode(t)
	if _, err := n.CreateProject(t.Context(), ProjectRequest{Name: "shop"}); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*AppRequest){
		"a Dockerfile too":        func(r *AppRequest) { r.Dockerfile = new("Dockerfile") },
		"settings of a container": func(r *AppRequest) { r.Spec.Env = map[string]string{"A": "b"} },
		"a VM without a script":   func(r *AppRequest) { r.Script, r.Machine = nil, func(m *store.Machine) { m.VCPU = 2 } },
		"negative memory":         func(r *AppRequest) { r.Machine = func(m *store.Machine) { m.Memory = -1 } },
		"an unknown image":        func(r *AppRequest) { r.Machine = func(m *store.Machine) { m.Image = "nothing-1" } },
		"outside the code":        func(r *AppRequest) { r.Script = new("../deploy-vm.sh") },
	} {
		req := AppRequest{Project: "shop", Name: "web", Repository: new("https://example.org/web"), Script: new("deploy-vm.sh")}
		change(&req)
		if _, err := n.CreateApp(t.Context(), req); instance.CodeOf(err) != instance.CodeInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := n.Create(t.Context(), CreateRequest{Name: "c", Kind: instance.Container, Spec: instance.Spec{Image: "nginx", Runner: true}}); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("a runner in a container: %v", err)
	}
}

// Nobody knows how much disk the VM needs before its script is read.
func TestScriptForASmallDisk(t *testing.T) {
	n, f, port := newNode(t), sourcetest.New(t), listen(t)
	n.vms.SetPools(instance.Pool{Name: "virtualfleet", Default: true, Active: true, Available: 8 * gib})
	if a := n.scripted(f, "disk=6G port="+port, AppRequest{}); a.Live == nil {
		t.Fatalf("6G of 8G: %+v", a)
	}
	large := func(m *store.Machine) { m.Disk = 9 * gib }
	req := AppRequest{Project: "shop", Name: "large", Repository: new(f.URL + "/web"), Script: new("deploy-vm.sh"), Machine: large}
	if _, err := n.CreateApp(t.Context(), req); instance.CodeOf(err) != instance.CodeNoSpace {
		t.Errorf("9G of 8G: %v", err)
	}
	f.Commit("web", "more", script("disk=9G port="+port))
	if _, err := n.Deploy(t.Context(), "web", "", true); err != nil {
		t.Fatal(err)
	}
	if a := n.settled("web", 2); a.Latest.Status != store.ReleaseFailed || !strings.Contains(a.Latest.Error, "only has 8G left") {
		t.Errorf("9G of 8G, in the script: %+v", a.Latest)
	}
}
