package core

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/certs"
	"github.com/DIGYSKY/virtualfleet/internal/credentials"
	"github.com/DIGYSKY/virtualfleet/internal/dns/dnstest"
	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/driver/drivertest"
	"github.com/DIGYSKY/virtualfleet/internal/firewall/firewalltest"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/metrics"
	"github.com/DIGYSKY/virtualfleet/internal/proxy"
	"github.com/DIGYSKY/virtualfleet/internal/statefile"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/vault"
	"github.com/DIGYSKY/virtualfleet/internal/visits"
)

// node is a whole server, on engines that live in memory.
type node struct {
	*Service
	t         *testing.T
	ctrs      *drivertest.Fake
	vms       *drivertest.Fake
	innerCtrs *drivertest.Fake // the engines inside the instances, for a test with one parent
	innerVMs  *drivertest.Fake
	path      string
	state     *store.SQLite
	past      *metrics.Store
	seen      *visits.Store
	host      *fakeMachine
	nft       firewalltest.Fake
	local     *agent.Local
	authority certs.Authority
	face      uint16 // the port of the web interface
	web       uint16 // the usual port of HTTP: the real one may be taken
	own       proxy.Interface
	names     *dnstest.Host // none unless a test sets it before boot
	shelves   string        // the directory of the destinations, which goes after the node
	engine    driver.Driver // replaces ctrs, from the next boot
	carrier   execute       // replaces the engines for the routines, from the next boot
	stop      context.CancelFunc
	runner    chan struct{}
}

func newNode(t *testing.T) *node {
	t.Helper()
	n := &node{
		t: t, path: filepath.Join(t.TempDir(), statefile.Database), shelves: t.TempDir(),
		ctrs: drivertest.New(instance.Container), vms: drivertest.New(instance.VM),
		innerCtrs: drivertest.New(instance.Container), innerVMs: drivertest.New(instance.VM), host: &fakeMachine{}, web: freePort(t),
	}
	for _, name := range credentials.Files() { // the command line makes them
		if name != credentials.SecretFile {
			if err := os.WriteFile(filepath.Join(filepath.Dir(n.path), name), []byte(name), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	n.boot()
	t.Cleanup(n.shutdown)
	for _, name := range []string{"home", "house", "shop"} {
		if _, err := n.CreateGroup(t.Context(), GroupRequest{Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	return n
}

// boot starts the server on the same state and engines as before.
func (n *node) boot() {
	n.t.Helper()
	state, err := store.Open(context.Background(), n.path, func(sealed bool) (*vault.Vault, error) {
		return credentials.Vault(filepath.Dir(n.path), sealed)
	})
	if err != nil {
		n.t.Fatal(err)
	}
	log := slog.New(slog.DiscardHandler)
	n.state = state
	if n.past, _, err = metrics.Open(context.Background(), n.path+".metrics"); err != nil {
		n.t.Fatal(err)
	}
	if n.seen, _, err = visits.Open(context.Background(), n.path+".visits"); err != nil {
		n.t.Fatal(err)
	}
	var containers driver.Driver = n.ctrs
	if n.engine != nil {
		containers = n.engine
	}
	local := agent.NewLocal(log, containers, drivertest.VMs{Fake: n.vms})
	local.Machine, local.Firewall = n.host, n.nft.Firewall()
	local.Inner = map[instance.Kind]func(agent.Dial) (driver.Driver, error){
		instance.Container: func(agent.Dial) (driver.Driver, error) { return n.innerCtrs, nil },
		instance.VM:        func(agent.Dial) (driver.Driver, error) { return n.innerVMs, nil },
	}
	local.Builds = n.path + ".builds"
	local.TrialSteady, local.TrialBegins = 20*time.Millisecond, 60*time.Millisecond
	n.local = local
	n.Service = New(state, n.past, n.seen, local, n.authority, "test", log)
	if n.names != nil {
		n.UseDNS(n.names.Provider, n.names.Resolver())
	}
	n.watcher.pause = 10 * time.Millisecond
	n.ReleaseLogs, n.StateDir = n.path+".releases", filepath.Dir(n.path)
	if n.BackupKey, err = credentials.BackupKey(n.StateDir, false); err != nil {
		n.t.Fatal(err)
	}
	n.router.webPort = n.web
	n.sampleEvery, n.interfacePort = 50*time.Millisecond, n.face
	local.SetInterface(n.own)
	if n.carrier != nil {
		n.routines.execute = n.carrier
	}
	ctx, cancel := context.WithCancel(context.Background())
	n.stop, n.runner = cancel, make(chan struct{})
	go func() {
		defer close(n.runner)
		n.Run(ctx)
	}()
}

func (n *node) shutdown() {
	n.stop()
	<-n.runner
	n.local.Close(context.Background())
	_ = n.state.Close()
	_ = n.past.Close()
	_ = n.seen.Close()
}

func (n *node) wait(op Operation, err error) Operation {
	n.t.Helper()
	if err != nil {
		n.t.Fatal(err)
	}
	op, err = n.Operation(n.t.Context(), op.ID, 10*time.Second)
	if err != nil || !op.Done() {
		n.t.Fatalf("operation = %+v %v", op, err)
	}
	return op
}

func (n *node) create(name string) Operation {
	n.t.Helper()
	return n.wait(n.Create(n.t.Context(), CreateRequest{Name: name, Kind: instance.Container, Spec: instance.Spec{Image: "nginx"}}))
}

func (n *node) act(action instance.Action, name string) Operation {
	n.t.Helper()
	return n.wait(n.Act(n.t.Context(), ActionRequest{Name: name, Action: action}))
}

func (n *node) get(name string) InstanceDetails {
	n.t.Helper()
	d, err := n.Instance(n.t.Context(), name, "")
	if err != nil {
		n.t.Fatal(err)
	}
	return d
}

func (n *node) eventually(what string, check func() bool) {
	n.t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if check() {
			return
		}
	}
	n.t.Fatalf("never happened: %s", what)
}

func TestLifeOfAnInstance(t *testing.T) {
	n := newNode(t)
	if op := n.create("web"); op.Status != store.Succeeded {
		t.Fatalf("create: %+v", op)
	}
	d := n.get("web")
	if d.State != instance.Running || d.Ownership != Managed || d.Group != "default" || d.Wanted != instance.Running || len(d.Operations) != 1 {
		t.Errorf("after the creation: %+v", d)
	}
	n.act(instance.Stop, "web")
	if d := n.get("web"); d.State != instance.Stopped || d.Wanted != instance.Stopped || d.Drift != "" {
		t.Errorf("after the stop: %+v", d)
	}
	n.act(instance.Restart, "web")
	if d := n.get("web"); d.State != instance.Running {
		t.Errorf("after the restart: %+v", d)
	}
	n.act(instance.Delete, "web")
	if _, err := n.Instance(t.Context(), "web", ""); instance.CodeOf(err) != instance.CodeNotFound {
		t.Errorf("after the deletion: %v", err)
	}
	if op := n.create("web"); op.Status != store.Succeeded { // the name is free again
		t.Errorf("second creation: %+v", op)
	}
}

func TestAPasswordIsNeverStored(t *testing.T) {
	const password = "correct horse"
	n := newNode(t)
	op := n.wait(n.Create(t.Context(), CreateRequest{Name: "vm", Kind: instance.VM, Password: password, Spec: instance.Spec{Image: "debian-13"}}))
	if op.Status != store.Succeeded {
		t.Fatalf("create: %+v", op)
	}
	i, err := n.state.InstanceByName(t.Context(), "vm")
	if err != nil {
		t.Fatal(err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(i.Spec.PasswordHash), []byte(password)); err != nil {
		t.Errorf("hash %q: %v", i.Spec.PasswordHash, err)
	}
	files, err := filepath.Glob(n.path + "*")
	if err != nil || len(files) == 0 {
		t.Fatalf("files = %v %v", files, err)
	}
	for _, file := range files {
		if data, err := os.ReadFile(file); err != nil || strings.Contains(string(data), password) {
			t.Errorf("%s holds the password, or cannot be read: %v", file, err)
		}
	}
}

// N-01 and N-02: one name for all types, external instances included.
func TestDuplicateNamesAreRefusedWithoutSideEffect(t *testing.T) {
	n := newNode(t)
	n.create("web")
	n.vms.Put(instance.Observed{EngineID: "x", Name: "old-vm", State: instance.Running})
	n.ctrs.Put(instance.Observed{EngineID: "o", Name: "lost", State: instance.Running, Marker: &instance.Marker{ID: "forgotten"}})
	before := n.ctrs.Calls()
	for name, ownership := range map[string]string{"web": "managed", "old-vm": "external", "lost": "orphan"} {
		for _, kind := range []instance.Kind{instance.Container, instance.VM} {
			req := CreateRequest{Name: name, Kind: kind, Spec: instance.Spec{Image: "x"}}
			for _, err := range []error{
				func() error { _, err := n.Create(t.Context(), req); return err }(),
				func() error { _, err := n.PlanCreate(t.Context(), req); return err }(),
			} {
				var e *instance.Error
				if !errors.As(err, &e) || e.Code != instance.CodeNameTaken || e.Details["ownership"] != ownership ||
					e.Details["node"] == "" || !strings.HasSuffix(e.Message, " on node "+strconv.Quote(e.Details["node"])) {
					t.Errorf("%s %s: %v", kind, name, err)
				}
			}
		}
	}
	if after := n.ctrs.Calls(); !slices.Equal(before, after) || len(n.vms.Calls()) != 0 {
		t.Errorf("a refused creation reached an engine: %v %v", after, n.vms.Calls())
	}
}

func TestSimultaneousCreationsGiveOneWinner(t *testing.T) {
	n := newNode(t)
	results := make(chan error, 10)
	for range cap(results) {
		go func() {
			_, err := n.Create(t.Context(), CreateRequest{Name: "web", Kind: instance.Container, Spec: instance.Spec{Image: "nginx"}})
			results <- err
		}()
	}
	wins := 0
	for range cap(results) {
		if err := <-results; err == nil {
			wins++
		} else if instance.CodeOf(err) != instance.CodeNameTaken {
			t.Errorf("unexpected error: %v", err)
		}
	}
	if wins != 1 {
		t.Errorf("%d creations succeeded, want 1", wins)
	}
}

// EF-31: whatever is asked, external and orphan instances receive no write.
func TestExternalInstancesAreReadOnly(t *testing.T) {
	n := newNode(t)
	n.ctrs.Put(instance.Observed{EngineID: "e1", Name: "movies", State: instance.Running, Project: "media"})
	n.ctrs.Put(instance.Observed{EngineID: "e2", Name: "lost", State: instance.Running, Marker: &instance.Marker{ID: "forgotten"}})
	for _, name := range []string{"movies", "lost"} {
		for _, action := range []instance.Action{instance.Start, instance.Stop, instance.Restart, instance.Delete} {
			if _, err := n.Act(t.Context(), ActionRequest{Name: name, Action: action}); instance.CodeOf(err) != instance.CodeReadOnly {
				t.Errorf("%s %s: %v, want read_only", action, name, err)
			}
			if _, err := n.PlanAction(t.Context(), ActionRequest{Name: name, Action: action}); instance.CodeOf(err) != instance.CodeReadOnly {
				t.Errorf("plan %s %s: %v, want read_only", action, name, err)
			}
		}
	}
	if calls := n.ctrs.Calls(); len(calls) != 0 {
		t.Errorf("writes reached the engine: %v", calls)
	}
	if d := n.get("movies"); d.Ownership != External || d.Project != "media" || d.Drift != "" {
		t.Errorf("movies = %+v", d)
	}
}

func TestAmbiguousExternalNames(t *testing.T) {
	n := newNode(t)
	n.ctrs.Put(instance.Observed{EngineID: "c", Name: "db"})
	n.vms.Put(instance.Observed{EngineID: "v", Name: "db"})
	if _, err := n.Instance(t.Context(), "db", ""); instance.CodeOf(err) != instance.CodeAmbiguous {
		t.Errorf("without a type: %v", err)
	}
	if d, err := n.Instance(t.Context(), "db", instance.VM); err != nil || d.EngineID != "v" {
		t.Errorf("with a type: %+v %v", d, err)
	}
}

func TestFailedCreationLeavesNothing(t *testing.T) {
	n := newNode(t)
	n.ctrs.Fail(instance.Start, errors.New("port already in use"))
	op := n.create("web")
	if op.Status != store.Failed || !strings.Contains(op.Error, "port already in use") {
		t.Errorf("operation = %+v", op)
	}
	if n.ctrs.Get("web") != nil {
		t.Error("the container is still there")
	}
	n.ctrs.Fail(instance.Start, nil)
	if op := n.create("web"); op.Status != store.Succeeded {
		t.Errorf("the name is not free again: %+v", op)
	}
}

func TestOneOperationAtATime(t *testing.T) {
	n := newNode(t)
	n.create("web")
	release := n.ctrs.Block()
	op, err := n.Act(t.Context(), ActionRequest{Name: "web", Action: instance.Stop})
	if err != nil {
		t.Fatal(err)
	}
	if d := n.get("web"); d.State != instance.Stopping {
		t.Errorf("state during the stop = %s", d.State)
	}
	if _, err := n.Act(t.Context(), ActionRequest{Name: "web", Action: instance.Start}); instance.CodeOf(err) != instance.CodeBusy {
		t.Errorf("second operation: %v, want busy", err)
	}
	if got, err := n.Operation(t.Context(), op.ID, 0); err != nil || got.Done() {
		t.Errorf("Operation() without waiting = %+v %v", got, err)
	}
	release()
	n.wait(op, nil)
}

// ADR-0009: a drift is shown, recorded, and never corrected.
func TestDriftIsReportedNotCorrected(t *testing.T) {
	n := newNode(t)
	n.create("web")
	before := n.ctrs.Calls()

	n.ctrs.Alter("web", func(o *instance.Observed) { o.State = instance.Stopped })
	n.eventually("drift after a manual stop", func() bool { return n.get("web").Drift == "stopped instead of running" })
	n.ctrs.Alter("web", func(o *instance.Observed) { o.State = instance.Running })
	n.eventually("end of the drift", func() bool { return n.get("web").Drift == "" })
	n.ctrs.Alter("web", func(o *instance.Observed) { o.State = instance.Stopped })
	before = append(before, "start web")
	n.act(instance.Start, "web")
	if d := n.get("web"); d.Drift != "" { // at once, not at the next comparison
		t.Errorf("drift right after a start = %q", d.Drift)
	}
	n.ctrs.Remove("web")
	n.eventually("drift after a manual deletion", func() bool { return n.get("web").Drift == "missing from docker" })
	if d := n.get("web"); d.State != instance.Absent {
		t.Errorf("state = %s, want absent", d.State)
	}
	if after := n.ctrs.Calls(); !slices.Equal(before, after) {
		t.Errorf("VirtualFleet reacted to a drift: %v", after[len(before):])
	}
	if op := n.act(instance.Delete, "web"); op.Status != store.Succeeded { // the way out
		t.Errorf("deleting a missing instance: %+v", op)
	}
}

// ENF-11: stopping the server in the middle of an operation loses nothing.
func TestInterruptedOperationsResume(t *testing.T) {
	n := newNode(t)
	n.create("web")
	release := n.ctrs.Block()
	op, err := n.Act(t.Context(), ActionRequest{Name: "web", Action: instance.Stop})
	if err != nil {
		t.Fatal(err)
	}
	n.eventually("the stop reaches the engine", func() bool { return slices.Contains(n.ctrs.Calls(), "stop web") })
	n.shutdown()
	if n.ctrs.Get("web").State != instance.Running {
		t.Fatal("the stop went through, the test proves nothing")
	}
	release()
	n.boot()
	if got := n.wait(op, nil); got.Status != store.Succeeded || n.ctrs.Get("web").State != instance.Stopped {
		t.Errorf("after the restart: %+v", got)
	}
}

func TestOperationsWaitForAnEngineThatIsDown(t *testing.T) {
	n := newNode(t)
	n.create("web")
	n.ctrs.SetDown(instance.Errorf(instance.CodeUnavailable, "docker does not answer"))
	d := n.get("web")
	if d.State != instance.Unknown || d.Drift != "" {
		t.Errorf("instance while the engine is down: %+v", d)
	}
	list, err := n.Instances(t.Context(), Filter{})
	if err != nil || len(list.Items) != 1 || len(list.Warnings) != 1 {
		t.Errorf("list = %+v %v, want the instance and a warning", list, err)
	}
	if _, err := n.Create(t.Context(), CreateRequest{Name: "b", Kind: instance.Container, Spec: instance.Spec{Image: "x"}}); instance.CodeOf(err) != instance.CodeUnavailable {
		t.Errorf("creation while the engine is down: %v", err)
	}
	op, err := n.Act(t.Context(), ActionRequest{Name: "web", Action: instance.Stop})
	if err != nil {
		t.Fatal(err)
	}
	n.eventually("a first attempt", func() bool { return slices.Contains(n.ctrs.Calls(), "stop web") })
	n.ctrs.SetDown(nil)
	if got := n.wait(op, nil); got.Status != store.Succeeded {
		t.Errorf("operation = %+v", got)
	}
}

// A node made for containers only has no libvirt, which is not a failure until a VM needs it.
func TestAnEngineThatIsNotInstalled(t *testing.T) {
	n := newNode(t)
	n.create("web")
	n.vms.SetMissing(errors.New("libvirt is not available"))
	warned := func() map[string]int {
		t.Helper()
		instances, err := n.Instances(t.Context(), Filter{})
		networks, err2 := n.Networks(t.Context())
		_, volumes, err3 := n.Volumes(t.Context())
		_, images, err4 := n.StoredImages(t.Context())
		entrypoints, err5 := n.Entrypoints(t.Context())
		security, err6 := n.Security(t.Context())
		if err := errors.Join(err, err2, err3, err4, err5, err6); err != nil {
			t.Fatal(err)
		}
		return map[string]int{
			"instances": len(instances.Warnings), "networks": len(networks.Warnings), "volumes": len(volumes),
			"images": len(images), "entrypoints": len(entrypoints.Warnings), "security": len(security.Warnings),
		}
	}
	for what, count := range warned() {
		if count != 0 {
			t.Errorf("%s: %d warnings about an engine that is not there", what, count)
		}
	}
	engines := n.Node(t.Context()).Engines
	if i := slices.IndexFunc(engines, func(e instance.EngineStatus) bool { return e.Engine == instance.Libvirt }); i < 0 || engines[i].Installed || engines[i].Available {
		t.Errorf("engines = %+v", engines)
	}

	n.ctrs.SetMissing(errors.New("docker is not available"))
	for what, count := range warned() {
		if count != 1 {
			t.Errorf("%s: %d warnings, want the one of the engine that web needs", what, count)
		}
	}
}

func TestFilterAndOrder(t *testing.T) {
	n := newNode(t)
	n.create("web")
	n.ctrs.Put(instance.Observed{EngineID: "e", Name: "alpha"})
	n.vms.Put(instance.Observed{EngineID: "v", Name: "vm1"})
	for want, f := range map[string]Filter{
		"alpha web vm1": {}, "alpha web": {Kind: instance.Container}, "alpha vm1": {Ownership: External}, "web": {Group: "default"},
	} {
		list, err := n.Instances(t.Context(), f)
		var names []string
		for _, i := range list.Items {
			names = append(names, i.Name)
		}
		expected := strings.Fields(want)
		slices.Sort(expected)
		if err != nil || !slices.Equal(names, expected) {
			t.Errorf("filter %+v = %v %v, want %v", f, names, err, expected)
		}
	}
}

func TestPlansChangeNothing(t *testing.T) {
	n := newNode(t)
	n.create("web")
	before := n.ctrs.Calls()
	if _, err := n.PlanCreate(t.Context(), CreateRequest{Name: "b", Kind: instance.Container, Spec: instance.Spec{Image: "x"}}); err != nil {
		t.Error(err)
	}
	plan, err := n.PlanAction(t.Context(), ActionRequest{Name: "web", Action: instance.Delete})
	if err != nil || !slices.Equal(plan.Actions, []string{"delete container web", "delete volume web-data"}) || !slices.Equal(plan.Volumes, []string{"web-data"}) {
		t.Errorf("plan = %v %v", plan, err)
	}
	if after := n.ctrs.Calls(); !slices.Equal(before, after) {
		t.Errorf("a plan reached the engine: %v", after)
	}
	if list, _ := n.Instances(t.Context(), Filter{}); len(list.Items) != 1 {
		t.Errorf("a plan was recorded: %+v", list)
	}
}

func TestSubscribersSeeOperationsAndAreReleasedOnStop(t *testing.T) {
	n := newNode(t)
	n.eventually("the engine is watched", n.ctrs.Watched)
	events := n.Subscribe(t.Context())
	n.create("web")
	missing := []string{"create pending", "start", "create succeeded"} // the engine tells its own when it wants
	for late := time.After(10 * time.Second); len(missing) > 0; {
		select {
		case e := <-events:
			missing = slices.DeleteFunc(missing, func(action string) bool { return action == e.Action })
		case <-late:
			t.Fatalf("never seen: %v", missing)
		}
	}
	n.CloseStreams()
	select {
	case <-func() chan struct{} {
		done := make(chan struct{})
		go func() {
			for range events { //nolint:revive // draining
			}
			close(done)
		}()
		return done
	}():
	case <-time.After(5 * time.Second):
		t.Error("the subscription is still open")
	}
}

func TestEventsSurviveARestart(t *testing.T) {
	n := newNode(t)
	n.create("web")
	n.notifier().EngineEvent(instance.Event{Kind: instance.Container, Name: "web", Action: "oom", Time: time.Now()})
	n.shutdown()
	n.boot()
	for range 100 {
		if e := n.get("web").Events; len(e) > 0 {
			if e[0].Action != "oom" || e[0].Kind != InstanceEvent || e[0].Type != instance.Container {
				t.Errorf("events = %+v", e)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("the events are lost")
}

func TestSlowSubscribersAreCutOff(t *testing.T) {
	h := newHub()
	events := h.subscribe(t.Context())
	for range subscriberBuffer + 1 {
		h.publish(Event{Kind: InstanceEvent})
	}
	count := 0
	for range events {
		count++
	}
	if count != subscriberBuffer {
		t.Errorf("received %d events before the cut, want %d", count, subscriberBuffer)
	}
}
