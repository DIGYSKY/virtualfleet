package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/DIGYSKY/virtualfleet/internal/accounts"
	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/api"
	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/certs"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/credentials"
	"github.com/DIGYSKY/virtualfleet/internal/dns/dnstest"
	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/driver/drivertest"
	"github.com/DIGYSKY/virtualfleet/internal/firewall/firewalltest"
	machine "github.com/DIGYSKY/virtualfleet/internal/host"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/metrics"
	"github.com/DIGYSKY/virtualfleet/internal/nodebridge"
	"github.com/DIGYSKY/virtualfleet/internal/nodebridge/nodebridgetest"
	"github.com/DIGYSKY/virtualfleet/internal/nodeguard"
	"github.com/DIGYSKY/virtualfleet/internal/nodeguard/nodeguardtest"
	"github.com/DIGYSKY/virtualfleet/internal/nodeupdate"
	"github.com/DIGYSKY/virtualfleet/internal/nodewall"
	"github.com/DIGYSKY/virtualfleet/internal/nodewall/nodewalltest"
	"github.com/DIGYSKY/virtualfleet/internal/server"
	"github.com/DIGYSKY/virtualfleet/internal/session"
	"github.com/DIGYSKY/virtualfleet/internal/sharing"
	"github.com/DIGYSKY/virtualfleet/internal/statefile"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/vault"
	"github.com/DIGYSKY/virtualfleet/internal/visits"
)

// host is a real server on engines in memory, used through the command line.
type host struct {
	t        *testing.T
	ctrs     *drivertest.Fake
	vms      *drivertest.Fake
	names    *dnstest.Host
	network  *nodebridgetest.Fake
	guard    *nodeguardtest.Fake
	wall     *nodewalltest.Fake
	firewall *firewalltest.Fake
	inner    *drivertest.Fake // the Docker inside every VM
	socket   string
	config   string    // to reach it over HTTPS
	reports  *[]string // the bodies that the site of the project got
	remote   http.Handler
	own      tls.Certificate
}

type address chan string

func (a address) Handle(_ context.Context, r slog.Record) error {
	r.Attrs(func(attr slog.Attr) bool {
		if r.Message == "listening" && attr.Key == "address" {
			a <- attr.Value.String()
		}
		return true
	})
	return nil
}
func (a address) Enabled(context.Context, slog.Level) bool { return true }
func (a address) WithAttrs([]slog.Attr) slog.Handler       { return a }
func (a address) WithGroup(string) slog.Handler            { return a }

// roomy hides how full the real node is: it would raise alerts.
type roomy struct {
	agent.Machine
	network *nodebridgetest.Fake
	guard   *nodeguardtest.Fake
	wall    *nodewalltest.Fake
}

func (r roomy) Bridges() (nodebridge.State, error) { return r.network.Bridges() }

func (r roomy) ChangeBridge(ctx context.Context, o nodebridge.Order) (nodebridge.Answer, error) {
	return r.network.ChangeBridge(ctx, o)
}

func (r roomy) Wall(_ context.Context, o nodewall.Order) (nodewall.Answer, error) {
	return r.wall.Wall(o)
}

func (r roomy) Exposure(ctx context.Context) (nodeguard.State, error) { return r.guard.Exposure(ctx) }

// Update hides the helper of the machine that runs the tests.
func (roomy) Update() (nodeupdate.State, error) { return nodeupdate.State{}, nil }

func (roomy) InstallUpdate(context.Context, string) error { return errors.ErrUnsupported }

func (roomy) Links() (instance.Links, error) {
	return instance.Links{Links: []instance.Link{{Name: "enp3s0", Addresses: []string{"192.168.1.20/24"}, Gateway: "192.168.1.1"}}, Ranges: []string{"192.168.1.0/24"}}, nil
}

func (roomy) Load() (instance.NodeLoad, error) {
	return instance.NodeLoad{}, machine.ErrUnsupported
}

func (roomy) PublicAddress(_ context.Context, v6 bool) (netip.Addr, error) {
	if v6 {
		return netip.Addr{}, machine.ErrNoRoute
	}
	return netip.MustParseAddr("203.0.113.7"), nil
}

func (roomy) LocalAddress(context.Context) (netip.Addr, bool) {
	return netip.MustParseAddr("192.168.1.20"), true
}

func (roomy) Reach(context.Context, string, uint16, []byte) (machine.Reach, error) {
	return machine.Reach{Addresses: []string{"203.0.113.7"}, Public: []string{"203.0.113.7"}, Local: "192.168.1.20", Found: machine.FoundRefused}, nil
}

func (r roomy) Holding(path string) (machine.Filesystem, error) {
	fs, err := r.Machine.Holding(path)
	fs.Used = 0
	return fs, err
}

func newHost(t *testing.T) *host {
	t.Helper()
	return newHostWith(t, &dnstest.NewOVH(t, "example.org").Host)
}

// newHostWith uses this DNS provider.
func newHostWith(t *testing.T, names *dnstest.Host) *host {
	t.Helper()
	dir, err := os.MkdirTemp("", "virtualfleet") // short enough for a socket on macOS
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	h := &host{t: t, network: new(nodebridgetest.Fake), guard: new(nodeguardtest.Fake), wall: new(nodewalltest.Fake), firewall: new(firewalltest.Fake), ctrs: drivertest.New(instance.Container), vms: drivertest.New(instance.VM), inner: drivertest.New(instance.Container), socket: filepath.Join(dir, "a.sock")}
	state, err := store.Open(t.Context(), filepath.Join(dir, statefile.Database), func(sealed bool) (*vault.Vault, error) {
		return credentials.Vault(dir, sealed)
	})
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := credentials.Certificate(dir)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.DiscardHandler)
	history, _, err := metrics.Open(t.Context(), filepath.Join(dir, "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	seen, _, err := visits.Open(t.Context(), filepath.Join(dir, "v.db"))
	if err != nil {
		t.Fatal(err)
	}
	local := agent.NewLocal(log, h.ctrs, drivertest.VMs{Fake: h.vms})
	local.Machine, local.Firewall = roomy{local.Machine, h.network, h.guard, h.wall}, h.firewall.Firewall()
	local.Inner = map[instance.Kind]func(agent.Dial) (driver.Driver, error){
		instance.Container: func(agent.Dial) (driver.Driver, error) { return h.inner, nil },
	}
	local.Builds = filepath.Join(dir, "builds")
	service := core.New(state, history, seen, local, certs.Authority{}, "test", log)
	h.names = names
	h.reports = new([]string)
	project := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*h.reports = append(*h.reports, r.URL.Path+" "+string(body))
	}))
	t.Cleanup(project.Close)
	service.ReportSite, service.Journal = project.URL, new(sharing.Journal)
	_, _ = service.Journal.Write([]byte("cannot reach nas.example.org"))
	service.UseDNS(names.Provider, names.Resolver())
	service.ReleaseLogs, service.StateDir = filepath.Join(dir, "releases"), dir
	if service.BackupKey, err = credentials.BackupKey(dir, false); err != nil {
		t.Fatal(err)
	}
	if _, err := credentials.Token(dir); err != nil {
		t.Fatal(err)
	}
	logins, err := session.New(t.Context(), state)
	if err != nil {
		t.Fatal(err)
	}
	keeper := accounts.New(state, "secret", log)
	handler := api.New(service, keeper, logins, log)
	h.remote, h.own = api.Protect(keeper, logins, handler), certificate
	listening := make(address, 1)
	daemon := server.New(server.Config{
		Socket: h.socket, Local: api.Local(server.PeerUser, keeper, logins, handler), Listen: "127.0.0.1:0", Certificate: certificate,
		Remote: h.remote, OnShutdown: service.CloseStreams, Logger: slog.New(listening),
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{}, 2)
	go func() { service.Run(ctx); done <- struct{}{} }()
	go func() { _ = daemon.Run(ctx); done <- struct{}{} }()
	t.Cleanup(func() {
		cancel()
		<-done
		<-done
		local.Close(context.Background()) // the next test, or another package, may want the port 443
		_ = state.Close()
		_ = history.Close()
		_ = seen.Close()
	})
	select {
	case a := <-listening:
		h.config = filepath.Join(dir, "config.toml")
		content := fmt.Sprintf("server = %q\ntoken = \"secret\"\nfingerprint = \"%x\"\n", a, sha256.Sum256(certificate.Certificate[0]))
		if err := os.WriteFile(h.config, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the server did not start")
	}
	for range 200 {
		if _, err := os.Stat(h.socket); err == nil {
			return h
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the socket never appeared")
	return nil
}

func run(t *testing.T, stdin string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errs bytes.Buffer
	code = Execute(t.Context(), args, strings.NewReader(stdin), &out, &errs)
	return code, out.String(), errs.String()
}

// run adds the socket before "--", if any.
func (h *host) run(stdin string, line string) (code int, stdout, stderr string) {
	h.t.Helper()
	args := strings.Fields(line)
	at := slices.Index(args, "--")
	if at < 0 {
		at = len(args)
	}
	return run(h.t, stdin, slices.Insert(args, at, "--socket", h.socket)...)
}

func (h *host) ok(line string) string {
	h.t.Helper()
	code, stdout, stderr := h.run("", line)
	if code != ExitOK {
		h.t.Fatalf("vfctl %s: exit %d, %s", line, code, stderr)
	}
	return stdout
}

// The fourth acceptance criterion, for both types.
func TestLifecycleFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	h.ok("add group lab")
	for kind, engine := range map[string]*drivertest.Fake{"ctr": h.ctrs, "vm": h.vms} {
		name := kind + "1"
		for _, step := range []struct {
			line, says string
			state      instance.State
		}{
			{"add " + kind + " " + name + " image=x mem=512M vcpu=2 group=lab", "created and started", instance.Running},
			{"stop " + name + " --timeout 5s", "stopped", instance.Stopped},
			{"start " + kind + " " + name, "started", instance.Running},
			{"restart " + name, "restarted", instance.Running},
		} {
			if out := h.ok(step.line); out != name+" "+step.says+"\n" {
				t.Errorf("vfctl %s printed %q", step.line, out)
			}
			if got := engine.Get(name); got == nil || got.State != step.state {
				t.Errorf("after vfctl %s: %+v", step.line, got)
			}
		}
		if out := h.ok("list --type " + kind + " --group lab"); !strings.Contains(out, name) || !strings.Contains(out, "512M") {
			t.Errorf("list = %s", out)
		}
		if out := h.ok("status " + name); !strings.Contains(out, "managed") || !strings.Contains(out, "restart  succeeded") {
			t.Errorf("status = %s", out)
		}
		if out := h.ok("delete " + name + " --yes"); out != name+" deleted\n" || engine.Get(name) != nil {
			t.Errorf("delete printed %q", out)
		}
	}
}

func TestExitCodes(t *testing.T) {
	h := newHost(t)
	h.ctrs.Put(instance.Observed{EngineID: "e", Name: "movies", State: instance.Running})
	h.vms.Put(instance.Observed{EngineID: "v", Name: "twin"})
	h.ctrs.Put(instance.Observed{EngineID: "c", Name: "twin"})
	h.ok("add ctr web image=x")
	for _, tt := range []struct {
		line string
		code int
		says string
	}{
		{"add ctr web image=x", ExitNameTaken, `the name "web" is already taken by a managed container`},
		{"add vm web image=x", ExitNameTaken, "already taken"},
		{"add vm movies image=x", ExitNameTaken, "external container"},
		{"add ctr web image=x --dry-run", ExitNameTaken, "already taken"},
		{"add ctr Web image=x", ExitUsage, "lowercase"},
		{"add ctr b", ExitUsage, "image is missing"},
		{"add pod b image=x", ExitUsage, `unknown type "pod"`},
		{"add ctr b image=x disk=3G", ExitUsage, `unknown parameter "disk" for ctr`},
		{"add ctr b image=x extra", ExitUsage, "key=value"},
		{"add ctr -- b image=x", ExitUsage, "required"},
		{"status nope", ExitNotFound, `no instance is named "nope"`},
		{"start nope", ExitNotFound, "nope"},
		{"status twin", ExitUsage, "give the type"},
		{"stop movies", ExitForbidden, "read-only"},
		{"delete movies --yes", ExitForbidden, "read-only"},
		{"delete movies", ExitForbidden, "read-only"},
		{"stop web --timeout soon", ExitUsage, "30s"},
		{"list -o xml", ExitUsage, "text, json or yaml"},
		{"list network --type vm", ExitUsage, "--type"},
		{"list nothing", ExitUsage, "nothing"},
	} {
		code, stdout, stderr := h.run("", tt.line)
		if code != tt.code || !strings.Contains(stderr, tt.says) || stdout != "" {
			t.Errorf("vfctl %s: exit %d (want %d), stdout %q, stderr %q", tt.line, code, tt.code, stdout, stderr)
		}
	}
	h.ctrs.Fail(instance.Stop, errors.New("boom"))
	if code, _, stderr := h.run("", "stop web"); code != ExitError || !strings.Contains(stderr, "boom") {
		t.Errorf("failed operation: exit %d, %s", code, stderr)
	}
	if calls := h.ctrs.Calls(); slices.ContainsFunc(calls, func(c string) bool { return strings.HasSuffix(c, "movies") }) {
		t.Errorf("an external instance was touched: %v", calls)
	}
}

func TestDeleteAsksFirst(t *testing.T) {
	h := newHost(t)
	h.ok("add ctr web image=x")
	for _, tt := range []struct {
		stdin string
		code  int
	}{{"", ExitUsage}, {"n\n", ExitError}, {"\n", ExitError}} {
		code, _, stderr := h.run(tt.stdin, "delete web")
		if code != tt.code || !strings.Contains(stderr, "delete volume web-data") || h.ctrs.Get("web") == nil {
			t.Errorf("reply %q: exit %d, %s", tt.stdin, code, stderr)
		}
	}
	if _, _, stderr := h.run("n\n", "delete web --keep-volumes"); !strings.Contains(stderr, "keep volume web-data") {
		t.Errorf("with --keep-volumes: %s", stderr)
	}
	if code, _, stderr := h.run("y\n", "delete web"); code != ExitOK || h.ctrs.Get("web") != nil {
		t.Errorf("reply y: exit %d, %s", code, stderr)
	}
}

func TestInsideAVM(t *testing.T) {
	h := newHost(t)
	h.ok("add vm home image=debian-13 mem=4G inside=ctr")
	h.ok("add ctr home/mqtt image=postgres:18")
	if out := h.ok("list"); !strings.Contains(out, "home/mqtt") {
		t.Errorf("list: %s", out)
	}
	if out := h.ok("status home/mqtt"); !strings.Contains(out, "runs in") {
		t.Errorf("status: %s", out)
	}
	if out := h.ok("status home"); !strings.Contains(out, "docker, ready") {
		t.Errorf("status of the VM: %s", out)
	}
	if out := h.ok("setup-script home"); !strings.HasPrefix(out, "#!/bin/sh") {
		t.Errorf("setup-script: %.80s", out)
	}
	for _, verb := range []string{"stop", "restart"} {
		code, _, stderr := h.run("n\n", verb+" home")
		if code == ExitOK || !strings.Contains(stderr, "home/mqtt") || h.vms.Get("home").State != instance.Running {
			t.Errorf("%s went on without a yes: %d %s", verb, code, stderr)
		}
	}
	h.ok("stop home/mqtt") // nothing else stops: no question
	h.ok("stop home")
	h.ok("start home")
	h.ok("start home/mqtt")
	h.ok("stop home --yes")
	if out := h.ok("status home"); !strings.Contains(out, "docker, stopped with it") {
		t.Errorf("status of the stopped VM: %s", out)
	}
	h.ok("start home")
	h.ok("delete home/mqtt --yes")
	h.inner.SetDown(errors.New("gone"))
	if code, _, stderr := h.run("n\n", "stop home"); code == ExitOK || !strings.Contains(stderr, "nobody can list it") {
		t.Errorf("nobody knows what else runs in it: %d %s", code, stderr)
	}
	h.inner.SetDown(nil)
	h.ok("add ctr home/mqtt image=postgres:18")
	h.inner.SetDown(errors.New("gone"))
	if code, _, _ := h.run("", "delete home/mqtt --yes"); code == ExitOK {
		t.Error("deleted without its engine")
	}
	h.ok("delete home/mqtt --forget --yes")
	if code, _, stderr := h.run("", "setup-script nobody"); code == ExitOK || stderr == "" {
		t.Error("a script for nobody")
	}
}

func TestSeveralAtOnce(t *testing.T) {
	h := newHost(t)
	for _, name := range []string{"web", "api", "db"} {
		h.ok("add ctr " + name + " image=x")
	}
	state := func(name string) instance.State { return h.ctrs.Get(name).State }

	// A wrong name, a no and nobody to answer: nothing stops.
	for _, tt := range []struct {
		stdin, line string
		code        int
		says        string
	}{
		{"y\n", "stop web nope", ExitNotFound, "nope"},
		{"n\n", "stop web api", ExitError, "canceled"},
		{"", "restart web api", ExitUsage, "--yes"},
	} {
		code, _, stderr := h.run(tt.stdin, tt.line)
		if code != tt.code || !strings.Contains(stderr, tt.says) || state("web") != instance.Running {
			t.Errorf("vfctl %s: exit %d, %s", tt.line, code, stderr)
		}
	}
	if out := h.ok("stop web api --dry-run"); !strings.Contains(out, "web") || !strings.Contains(out, "api") || state("web") != instance.Running {
		t.Errorf("dry run = %s", out)
	}

	code, out, stderr := h.run("y\n", "stop ctr web api web")
	if code != ExitOK || out != "web stopped\napi stopped\n" || state("web") != instance.Stopped || state("db") != instance.Running {
		t.Errorf("stop: exit %d, %q, %s", code, out, stderr)
	}
	if !strings.Contains(stderr, "web") || !strings.Contains(stderr, "api") || strings.Contains(stderr, "db") {
		t.Errorf("the question does not name them: %s", stderr)
	}
	if out := h.ok("start web api"); out != "web started\napi started\n" { // no question
		t.Errorf("start = %q", out)
	}
	var list struct {
		Schema string
		Items  []apiv1.Operation
	}
	if err := json.Unmarshal([]byte(h.ok("restart web api --yes -o json")), &list); err != nil || list.Schema != "v1" || len(list.Items) != 2 || list.Items[1].Status != "succeeded" {
		t.Errorf("json = %+v %v", list, err)
	}

	// One fails, and the others go on.
	h.ctrs.Fail(instance.Stop, errors.New("boom"))
	code, out, stderr = h.run("", "stop web api db --yes")
	if code != ExitError || !strings.Contains(stderr, "stop of web failed") || !strings.Contains(stderr, "stop of db failed") || !strings.Contains(stderr, "boom") {
		t.Errorf("failure: exit %d, %q, %s", code, out, stderr)
	}
}

func TestSeveralWithWhatRunsInside(t *testing.T) {
	h := newHost(t)
	h.ok("add vm home image=debian-13 mem=4G inside=ctr")
	h.ok("add ctr home/mqtt image=postgres:18")
	h.ok("add ctr web image=x")
	code, out, stderr := h.run("y\n", "stop home/mqtt home web")
	if code != ExitOK || out != "home stopped\nweb stopped\n" || !strings.Contains(stderr, "home/mqtt") {
		t.Errorf("exit %d, %q, %s", code, out, stderr)
	}
}

func TestDryRunAndNoWait(t *testing.T) {
	h := newHost(t)
	if out := h.ok("add ctr web image=x --dry-run"); !strings.Contains(out, "create container web from image x") {
		t.Errorf("dry run = %s", out)
	}
	if calls := h.ctrs.Calls(); len(calls) != 0 {
		t.Errorf("a dry run reached the engine: %v", calls)
	}
	h.ok("add ctr first image=x") // it makes the network of both
	release := h.ctrs.Block()
	if out := h.ok("add ctr web image=x --no-wait"); !strings.Contains(out, "create of web requested, operation ") {
		t.Errorf("no wait = %s", out)
	}
	if code, _, _ := h.run("", "stop web"); code != ExitError { // another operation is in progress
		t.Errorf("exit = %d", code)
	}
	release()
}

func TestMachineOutput(t *testing.T) {
	h := newHost(t)
	h.ok("add ctr 1web image=x --help") // help wins, nothing is created
	h.ok("add ctr web image=x mem=1G")
	var fromJSON, fromYAML struct {
		Schema string
		Items  []apiv1.Instance
	}
	if err := json.Unmarshal([]byte(h.ok("list -o json")), &fromJSON); err != nil {
		t.Fatal(err)
	}
	if fromJSON.Schema != "v1" || len(fromJSON.Items) != 1 || fromJSON.Items[0].Memory != 1<<30 {
		t.Errorf("json = %+v", fromJSON)
	}
	text := h.ok("list --output yaml")
	if err := yaml.Unmarshal([]byte(text), &fromYAML); err != nil || len(fromYAML.Items) != 1 || !strings.Contains(text, "memory: 1073741824\n") {
		t.Errorf("yaml = %s %v", text, err)
	}
	var op struct{ Schema, Status string }
	if err := json.Unmarshal([]byte(h.ok("stop web -o json")), &op); err != nil || op.Status != "succeeded" {
		t.Errorf("operation = %+v %v", op, err)
	}
	h.vms.SetDown(errors.New("no libvirt"))
	code, stdout, stderr := h.run("", "list -o json")
	if code != ExitOK || !strings.Contains(stderr, "incomplete, libvirt: no libvirt") || !json.Valid([]byte(stdout)) {
		t.Errorf("with an engine down: %d %s %s", code, stdout, stderr)
	}
}

func TestDriftIsVisible(t *testing.T) {
	h := newHost(t)
	h.ok("add ctr web image=x")
	h.ctrs.Alter("web", func(o *instance.Observed) { o.State = instance.Stopped })
	time.Sleep(2 * time.Millisecond) // what an operation has just changed is no drift
	if out := h.ok("list"); !strings.Contains(out, "stopped (!)") {
		t.Errorf("list = %s", out)
	}
	if out := h.ok("status web"); !strings.Contains(out, "stopped instead of running") {
		t.Errorf("status = %s", out)
	}
}

func TestNodeAndResources(t *testing.T) {
	h := newHost(t)
	if out := h.ok("status"); !strings.Contains(out, "docker") || !strings.Contains(out, "libvirt") {
		t.Errorf("status = %s", out)
	}
	if out := h.ok("list network"); strings.Count(out, "external") != 2 {
		t.Errorf("networks = %s", out)
	}
	h.ok("list volume")
}

func TestLoad(t *testing.T) {
	h := newHost(t)
	h.ctrs.Use("small", instance.Load{Memory: 1 << 20, Counters: instance.Counters{Network: &instance.Transfer{}}})
	h.vms.Use("large", instance.Load{Memory: 3 << 30})
	h.ctrs.Put(instance.Observed{EngineID: "c", Name: "small", State: instance.Running, Memory: 2 << 20})
	h.vms.Put(instance.Observed{EngineID: "v", Name: "large", State: instance.Running})
	var out string
	for deadline := time.Now().Add(20 * time.Second); !strings.Contains(out, "large"); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("top = %s", out)
		}
		out = h.ok("top")
	}
	if strings.Index(out, "large") > strings.Index(out, "small") || !strings.Contains(out, "3G") {
		t.Errorf("top = %s", out)
	}
	if out := h.ok("history small --period 1h"); !strings.Contains(out, "MEMORY (PEAK)") || !strings.Contains(out, "1M (1M)") {
		t.Errorf("history = %s", out)
	}
	if out := h.ok("history ctr small -o json"); !strings.Contains(out, `"metric": "memory"`) || !strings.Contains(out, "null") {
		t.Errorf("history = %s", out)
	}
	h.ok("history")
	for line, want := range map[string]int{
		"top --sort name": ExitUsage, "history --period 2h": ExitUsage, "history small --storage /": ExitUsage,
		"history --storage /none": ExitNotFound, "history none": ExitNotFound,
	} {
		if code, _, stderr := h.run("", line); code != want {
			t.Errorf("vfctl %s: exit %d, want %d: %s", line, code, want, stderr)
		}
	}
}

func TestAlertsAndSettings(t *testing.T) {
	h := newHost(t)
	if out := h.ok("list alert"); !strings.Contains(out, "Nothing to report") {
		t.Errorf("alerts = %s", out)
	}
	h.ctrs.Put(instance.Observed{
		EngineID: "c", Name: "web", State: instance.Stopped, LastExit: &instance.Exit{Code: 137, OutOfMemory: true, At: time.Now()},
	})
	var out string
	for deadline := time.Now().Add(20 * time.Second); !strings.Contains(out, "web stopped unexpectedly: out of memory"); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("alerts = %s", out)
		}
		out = h.ok("list alert")
	}
	id := strings.Fields(strings.Split(out, "\n")[1])[0]
	h.ok("ack " + id)
	if out := h.ok("list alert"); !strings.Contains(out, "yes") {
		t.Errorf("alerts = %s", out)
	}
	h.ok("ack --undo " + id)
	if out := h.ok("list alert -o json"); strings.Contains(out, "seen_at") || !strings.Contains(out, `"reason": "out_of_memory"`) {
		t.Errorf("alerts = %s", out)
	}

	out = h.ok("settings storage-alert=70% memory-alert-after=10m drift-alert=off certificate-alert=off history=2y")
	for _, want := range []string{"70%", "90%", "10m", "off", "730d"} {
		if !strings.Contains(out, want) {
			t.Errorf("settings = %s, want %s", out, want)
		}
	}
	if again := h.ok("settings"); again != out {
		t.Errorf("settings = %s, want %s", again, out)
	}
	if !strings.Contains(out, "domain") || strings.Contains(out, "cert ") {
		t.Errorf("settings = %s", out)
	}
	if _, _, stderr := h.run("", "settings domain=nas tls=auto"); !strings.Contains(stderr, "full domain") {
		t.Errorf("a domain that nobody certifies: %s", stderr)
	}
	if _, _, stderr := h.run("", "settings internet=on"); !strings.Contains(stderr, "double authentication") {
		t.Errorf("open without an administrator who has the double authentication: %s", stderr)
	}
	if out := h.ok("settings internet=off"); !strings.Contains(out, "internet") {
		t.Errorf("settings = %s", out)
	}
	h.ok("settings domain=")
	for line, want := range map[string]int{
		"settings internet=yes": ExitUsage, "settings tls=off": ExitUsage, "settings cert=/none": ExitUsage, "settings tls=virtualfleet": ExitUsage,
		"ack": ExitUsage, "ack none": ExitNotFound, "settings storage-alert": ExitUsage, "settings nope=1": ExitUsage,
		"settings drift-alert=yes": ExitUsage, "settings memory-alert-after=90s": ExitUsage, "settings history=long": ExitUsage,
		"settings storage-alert=100": ExitUsage,
	} {
		if code, _, stderr := h.run("", line); code != want {
			t.Errorf("vfctl %s: exit %d, want %d: %s", line, code, want, stderr)
		}
	}
}

func TestRemoteServer(t *testing.T) {
	h := newHost(t)
	if code, _, stderr := run(t, "", "add", "ctr", "web", "image=x", "--config", h.config); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	good, err := os.ReadFile(h.config)
	if err != nil {
		t.Fatal(err)
	}
	for name, tt := range map[string]struct {
		content string
		mode    os.FileMode
		code    int
		says    string
	}{
		"bad token":         {strings.Replace(string(good), "secret", "guess", 1), 0o600, ExitForbidden, "token"},
		"other certificate": {string(good[:len(good)-66]) + strings.Repeat("0", 64) + "\"\n", 0o600, ExitError, "fingerprint"},
		"readable by all":   {string(good), 0o644, ExitError, "chmod 600"},
		"typo":              {string(good) + "tokn = \"x\"\n", 0o600, ExitError, "tokn"},
		"empty":             {"", 0o600, ExitError, "must set server and token"},
	} {
		path := filepath.Join(t.TempDir(), "c.toml")
		if err := os.WriteFile(path, []byte(tt.content), tt.mode); err != nil {
			t.Fatal(err)
		}
		if code, _, stderr := run(t, "", "list", "--config", path); code != tt.code || !strings.Contains(stderr, tt.says) {
			t.Errorf("%s: exit %d, %s", name, code, stderr)
		}
	}
	if code, _, stderr := run(t, "", "list", "--socket", "/nonexistent/a.sock"); code != ExitError || !strings.Contains(stderr, "vfctl serve") {
		t.Errorf("no server: exit %d, %s", code, stderr)
	}
}

func TestCompletion(t *testing.T) {
	h := newHost(t)
	h.ctrs.Put(instance.Observed{EngineID: "e", Name: "movies"})
	h.ok("add ctr web image=x")
	for _, tt := range []struct {
		args          []string
		wants, avoids string
	}{
		{[]string{"stop", "--socket", h.socket, ""}, "web\tctr, running", "movies"},
		{[]string{"stop", "--socket", h.socket, "api", ""}, "web\tctr, running", "movies"},
		{[]string{"stop", "--socket", h.socket, "web", ""}, ":4", "web\t"},
		{[]string{"status", "--socket", h.socket, ""}, "movies", "zzz"},
		{[]string{"add", "vm", "x", ""}, "disk=", "volume="},
		{[]string{"add", ""}, "ctr", "web"},
	} {
		_, out, _ := run(t, "", append([]string{"__complete"}, tt.args...)...)
		if !strings.Contains(out, tt.wants) || strings.Contains(out, tt.avoids) {
			t.Errorf("complete %v = %q", tt.args, out)
		}
	}
	for _, shell := range []string{"bash", "zsh", "fish"} {
		if code, out, _ := run(t, "", "completion", shell); code != ExitOK || out == "" {
			t.Errorf("completion %s: exit %d", shell, code)
		}
	}
}

func TestParams(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "id.pub")
	private := filepath.Join(dir, "id")
	secret, empty := filepath.Join(dir, "secret"), filepath.Join(dir, "empty")
	if err := errors.Join(os.WriteFile(key, []byte("# mine\nssh-ed25519 AAAA me\n"), 0o600),
		os.WriteFile(secret, []byte(" correct horse \r\n"), 0o600), os.WriteFile(empty, []byte("\n"), 0o600),
		os.WriteFile(private, []byte("-----BEGIN OPENSSH PRIVATE KEY-----\n"), 0o600)); err != nil {
		t.Fatal(err)
	}
	ctr := apiv1.InstanceCreate{Type: apiv1.TypeContainer}
	if err := applyParams(&ctr, []string{
		"image=nginx", "vcpu=0.5", "mem=64M", "env.A=b=c", "env.EMPTY=", "volume=data:/data", "volume=/srv:/srv:ro",
		"port=80", "port=8080:80", "port=127.0.0.1:53:5353/udp", "port=[::1]:1:2", "restart=no",
	}); err != nil {
		t.Fatal(err)
	}
	if got := ports(ctr.Ports); got != "80,8080:80,127.0.0.1:53:5353/udp,[::1]:1:2" {
		t.Errorf("ports = %s", got)
	}
	if ctr.Env["A"] != "b=c" || len(ctr.Env) != 2 || ctr.Memory != 64<<20 || !ctr.Volumes[1].ReadOnly || ctr.Volumes[0].ReadOnly {
		t.Errorf("request = %+v", ctr)
	}
	files := []string{filepath.Join(dir, ".env"), filepath.Join(dir, "more.env"), filepath.Join(dir, "bad.env")}
	for i, text := range []string{"A=1\nB='two words' # yes\nC=3\n", "C=4\n", "A=1\nnope\n"} {
		if err := os.WriteFile(files[i], []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ctr = apiv1.InstanceCreate{Type: apiv1.TypeContainer}
	if err := applyParams(&ctr, []string{"env.A=typed", "env-file=" + files[0], "env-file=" + files[1]}); err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"A": "typed", "B": "two words", "C": "4"}; !maps.Equal(ctr.Env, want) {
		t.Errorf("variables = %v", ctr.Env)
	}
	for file, want := range map[string]string{files[2]: "line 2", empty: "has no variable", "": "give the name", "/nonexistent": "no such file"} {
		if err := applyParams(&apiv1.InstanceCreate{Type: apiv1.TypeContainer}, []string{"env-file=" + file}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("env-file=%s: %v", file, err)
		}
	}
	if got, err := readChange(apiv1.TypeContainer, fields{}, []string{"env-file=" + files[0], "env.OLD-="}); err != nil ||
		!reflect.DeepEqual(got, fields{"env": map[string]any{"A": "1", "B": "two words", "C": "3", "OLD": nil}}) {
		t.Errorf("change = %v %v", got, err)
	}
	vm := apiv1.InstanceCreate{Type: apiv1.TypeVM}
	if err := applyParams(&vm, []string{"disk=20G", "ssh-key=" + key, "ssh-key=ssh-rsa BBBB you", "password-file=" + secret}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(vm.SshKeys, []string{"ssh-ed25519 AAAA me", "ssh-rsa BBBB you"}) || vm.Disk != 20<<30 || vm.Password != " correct horse " {
		t.Errorf("request = %+v", vm)
	}
	for _, bad := range []string{
		"mem=lots", "vcpu=two", "port=0", "port=a:80", "port=:80:80", "port=70000", "port=80:", "volume=/a", "volume=a:/a:rx", "volume=:/a", "image=", "nope=1",
	} {
		if err := applyParams(&apiv1.InstanceCreate{Type: apiv1.TypeContainer}, []string{bad}); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	for _, bad := range [][]string{{"mem=1G", "mem=2G"}, {"ssh-key=" + private}, {"ssh-key=/nonexistent"}, {"volume=a:/a"}, {"password=secret"}, {"password-file=" + empty}} {
		if err := applyParams(&apiv1.InstanceCreate{Type: apiv1.TypeVM}, bad); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestExternalNamesCannotDriveTheTerminal(t *testing.T) {
	h := newHost(t)
	h.vms.Put(instance.Observed{EngineID: "v", Name: "evil\x1b[2J"})
	if out := h.ok("list"); strings.Contains(out, "\x1b") || !strings.Contains(out, "evil?[2J") {
		t.Errorf("list = %q", out)
	}
}

func TestPortsAlreadyTaken(t *testing.T) {
	h := newHost(t)
	h.ok("add ctr web image=nginx port=127.0.0.1:18441:80")
	if code, _, stderr := h.run("", "add ctr other image=nginx port=127.0.0.1:18441:80 --dry-run"); code == 0 || !strings.Contains(stderr, "port 18441 is already used by web") {
		t.Errorf("exit %d: %s", code, stderr)
	}
	h.ok("stop web --yes")
	const warning = "Warning: web also publishes the port 18441"
	if out := h.ok("add ctr other image=nginx port=127.0.0.1:18441:80 --dry-run"); !strings.Contains(out, warning) {
		t.Errorf("plan = %s", out)
	}
	if code, _, stderr := h.run("", "add ctr other image=nginx port=127.0.0.1:18441:80"); code != 0 || !strings.Contains(stderr, warning) {
		t.Errorf("exit %d: %s", code, stderr)
	}
}
