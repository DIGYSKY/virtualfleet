package cli

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/porttest"
)

func freePort(t *testing.T) string {
	t.Helper()
	return strconv.Itoa(int(porttest.Free(t)))
}

func TestTrafficFromTheCommandLine(t *testing.T) {
	porttest.HTTPS(t) // the port must be free, even for what only shows a change
	h := newHost(t)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "hello") }))
	defer site.Close()
	h.ctrs.SetAddress("127.0.0.1")
	_, sitePort, _ := net.SplitHostPort(site.Listener.Addr().String())
	port := freePort(t)
	h.ok("add ctr api image=x")

	add := "add entrypoint api-in listen=127.0.0.1:" + port + " target=api:" + sitePort + " algo=round-robin every=1s"
	if out := h.ok(add + " --dry-run"); !strings.Contains(out, "Nothing was changed") || !strings.Contains(out, "lead to api:"+sitePort) {
		t.Errorf("dry run = %s", out)
	}
	if out := h.ok(add); out != "api-in listens on http://127.0.0.1:"+port+", for api\n" {
		t.Errorf("add = %s", out)
	}
	if code, _, stderr := h.run("", add); code != ExitNameTaken {
		t.Errorf("twice: exit %d %s", code, stderr)
	}
	if out := h.ok("scale api replicas=2"); out != "api-replica-0 created and started\napi-replica-1 created and started\n" {
		t.Errorf("scale = %s", out)
	}
	if out := h.ok("scale api replicas=2"); out != "api already has 2 replicas\n" {
		t.Errorf("scale again = %s", out)
	}
	if out := h.ok("status api-replica-0"); !strings.Contains(out, "replica of  api") {
		t.Errorf("replica = %s", out)
	}
	if out := h.ok("list entrypoint"); !strings.Contains(out, "api-in") || !strings.Contains(out, "/3") {
		t.Errorf("list = %s", out)
	}
	if out := h.ok("set api-in health=/ok pause=api-replica-1 --socket " + h.socket); !strings.Contains(out, "api-in changed") {
		t.Errorf("set = %s", out)
	}
	out := h.ok("status entrypoint api-in")
	for _, want := range []string{"round-robin", "http /ok every 1s", "api-replica-1  paused", "total"} {
		if !strings.Contains(out, want) {
			t.Errorf("status = %s, want %s", out, want)
		}
	}
	h.ok("set entrypoint api-in resume=api-replica-1 allow=2001:db8:1::/48,203.0.113.7")
	if out := h.ok("status entrypoint api-in"); !strings.Contains(out, "only from     2001:db8:1::/48, 203.0.113.7") {
		t.Errorf("status = %s", out)
	}
	h.ok("set entrypoint api-in allow=none")
	if out := h.ok("status entrypoint api-in"); strings.Contains(out, "only from") {
		t.Errorf("status = %s", out)
	}
	secret := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(secret, []byte("open sesame\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out := h.ok("set entrypoint api-in listen=:443 tls=auto host=api.example.net password-file=" + secret + " --dry-run"); !strings.Contains(out, "ask visitors for a password") {
		t.Errorf("dry run = %s", out)
	}
	h.ok("history entrypoint api-in --period 1h")

	if out := h.ok("scale api max=4 for=30s"); !strings.Contains(out, "api keeps between 1 and 4 instances") {
		t.Errorf("automatic = %s", out)
	}
	out = h.ok("scale api")
	for _, want := range []string{"between 1 and 4", "conn>50 or cpu>70% for 30s", "under 70% of every threshold for 5m0s"} {
		if !strings.Contains(out, want) {
			t.Errorf("scaling = %s, want %s", out, want)
		}
	}
	if code, _, stderr := h.run("n\n", "delete entrypoint api-in"); code != ExitError || !strings.Contains(stderr, "stops listening on http://127.0.0.1:"+port) {
		t.Errorf("reply n: exit %d, %s", code, stderr)
	}
	if out := h.ok("delete entrypoint api-in --yes"); out != "api-in deleted\n" {
		t.Errorf("delete = %s", out)
	}
	if code, _, _ := h.run("", "status entrypoint api-in"); code != ExitNotFound {
		t.Errorf("after the deletion: exit %d", code)
	}
}

func TestWhetherTheInternetComesIn(t *testing.T) {
	h := newHost(t)
	h.ctrs.SetAddress("127.0.0.1")
	h.ok("add ctr api image=x")
	port := freePort(t)
	h.ok("add entrypoint api-in proto=http listen=:" + port + " host=api.example.net target=api:80")
	want := "not confirmed: your router must send the port " + port + " to 192.168.1.20"
	for range 100 {
		if strings.Contains(h.ok("status entrypoint api-in"), want) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Errorf("status = %s, want %s", h.ok("status entrypoint api-in"), want)
}

func TestWrongTrafficCommands(t *testing.T) {
	h := newHost(t)
	h.ctrs.Put(instance.Observed{EngineID: "e", Name: "movies", State: instance.Running})
	h.ok("add ctr db image=x volume=data:/data")
	port := freePort(t)
	for _, tt := range []struct {
		line string
		code int
		says string
	}{
		{"add entrypoint in", ExitUsage, "target"},
		{"add entrypoint in target=db:80 nope=1", ExitUsage, "use target, proto"},
		{"add entrypoint in target=db:80 algo=", ExitUsage, "algo has no value"},
		{"add entrypoint in target=db:80 algo=sticky algo=sticky", ExitUsage, "twice"},
		{"add entrypoint in target=db:http", ExitUsage, "not a whole number"},
		{"add entrypoint in target=db:80 allow=here", ExitUsage, "neither an IP address"},
		{"add entrypoint in target=db:80 password-file=" + os.DevNull, ExitUsage, "is empty"},
		{"add entrypoint in target=db:80 tls=maybe", ExitUsage, "auto or off"},
		{"add entrypoint in target=db:80 redirect=maybe", ExitUsage, "on or off"},
		{"add entrypoint in target=db:80 redirect=on", ExitUsage, "only an HTTPS entrypoint"},
		{"add entrypoint in target=db:80 cert=" + os.DevNull, ExitUsage, "is empty"},
		{"add entrypoint in target=db:80 proto=https tls=off", ExitUsage, "tls=off"},
		{"add entrypoint in target=db:80 every=0.5s", ExitUsage, "10s"},
		{"add entrypoint in target=db:80 rule=minconn=3", ExitUsage, "maxconn"},
		{"add entrypoint in target=db:80 listen=:443", ExitUsage, "needs a domain"}, // HTTPS is meant
		{"add entrypoint in target=movies:80 listen=:" + port, ExitForbidden, "not created by VirtualFleet"},
		{"add entrypoint in target=db:53 proto=udp listen=:" + port + " host=a.org", ExitUsage, "a UDP entrypoint cannot be sorted by domain"},
		{"add entrypoint in target=db:53 proto=udp listen=:" + port + " health=/ok", ExitUsage, "not a page"},
		{"add entrypoint in target=db:53 proto=tcp listen=:" + port + " health=udp", ExitUsage, "only a UDP entrypoint"},
		{"add entrypoint in target=db:80 -- run", ExitUsage, "no command"},
		{"set in host=a.org", ExitNotFound, `"in"`},
		{"set in", ExitUsage, ""},
		{"renew in", ExitNotFound, `"in"`},
		{"scale db replicas=1", ExitError, "--force"},
		{"scale db replicas=1 min=1", ExitUsage, "fixed number"},
		{"scale db min=1", ExitUsage, "max= is missing"},
		{"scale db max=3 when=conn>50 or=1", ExitUsage, "or"},
		{"scale db max=3 when=cpu>5ms", ExitUsage, "not measured in ms"},
		{"scale db max=3 when=cpu", ExitUsage, "not a condition"},
		{"scale movies replicas=1", ExitForbidden, "read-only"},
		{"scale none", ExitNotFound, "none"},
	} {
		code, stdout, stderr := h.run("", tt.line)
		if code != tt.code || !strings.Contains(stderr, tt.says) || stdout != "" {
			t.Errorf("vfctl %s: exit %d (want %d), stdout %q, stderr %q", tt.line, code, tt.code, stdout, stderr)
		}
	}
	h.ok("scale db replicas=1 --force")
}

func TestWhatAnEntrypointMeans(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"cert", "key"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("the "+name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(existing *apiv1.Entrypoint, args ...string) entry {
		t.Helper()
		var e entry
		if err := apply(entrySettings, &e, args); err != nil {
			t.Fatal(err)
		}
		if err := e.finish(existing); err != nil {
			t.Fatal(err)
		}
		return e
	}
	if e := read(nil, "proto=http", "listen=:443", "host=a.org"); *e.Protocol != apiv1.EntrypointProtocolHttps || *e.Address != "" {
		t.Errorf("the port of HTTPS: %+v", e)
	}
	if e := read(nil, "proto=http", "listen=443", "tls=off"); *e.Protocol != apiv1.EntrypointProtocolHttp {
		t.Errorf("without TLS: %+v", e)
	}
	e := read(nil, "cert="+filepath.Join(dir, "cert"), "key="+filepath.Join(dir, "key"), "weight=3:2", "rule=maxconn=5 over=reject queue=7")
	if *e.Protocol != apiv1.EntrypointProtocolHttps || e.Certificate.Chain != "the cert" || e.Certificate.Key != "the key" ||
		*e.OriginWeight != 3 || *e.ReplicaWeight != 2 || *e.MaxActive != 5 || *e.Over != apiv1.Reject || *e.Queue != 7 {
		t.Errorf("with a certificate: %+v", e)
	}
	if e := read(nil, "proto=udp", "listen=192.0.2.4:53", "every=5s"); *e.Protocol != apiv1.EntrypointProtocolUdp || *e.Address != "192.0.2.4" ||
		*e.Check != (apiv1.HealthCheck{Kind: apiv1.HealthCheckKindUdp, Every: 5}) {
		t.Errorf("in UDP: %+v", e)
	}
	if e := read(nil, "proto=udp", "health=tcp"); e.Check.Kind != apiv1.HealthCheckKindTcp {
		t.Errorf("in UDP, checked in TCP: %+v", e.Check)
	}
	existing := &apiv1.Entrypoint{Check: apiv1.HealthCheck{Kind: apiv1.HealthCheckKindHttp, Path: "/ok", Every: 5}}
	if e := read(existing, "every=9s"); *e.Check != (apiv1.HealthCheck{Kind: apiv1.HealthCheckKindHttp, Path: "/ok", Every: 9}) || e.Protocol != nil {
		t.Errorf("another delay: %+v", e.Check)
	}
	if e := read(existing, "health=tcp", "host="); *e.Check != (apiv1.HealthCheck{Kind: apiv1.HealthCheckKindTcp, Every: 5}) || *e.Host != "" {
		t.Errorf("another check: %+v", e.Check)
	}
}

func TestParseWhen(t *testing.T) {
	list, all, err := parseWhen("conn>50 and cpu>70% and lat>200ms")
	if err != nil || !all || len(list) != 3 || list[2] != (apiv1.Threshold{Measure: apiv1.MeasureLat, Value: 200}) {
		t.Errorf("got %+v %v %v", list, all, err)
	}
	for _, bad := range []string{"", "conn>50 or", "conn>50 or cpu>70% and in>3", "conn>50 cpu>70%", "conn<5", "cpu>70M", "conn>1.2.3"} {
		if _, _, err := parseWhen(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}
