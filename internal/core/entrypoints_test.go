package core

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/certs"
	"github.com/DIGYSKY/virtualfleet/internal/certs/certstest"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/porttest"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

// site makes every container answer as this handler does, and returns its port.
func (n *node) site(handler http.HandlerFunc) uint16 {
	n.t.Helper()
	server := httptest.NewServer(handler)
	n.t.Cleanup(server.Close)
	n.ctrs.SetAddress("127.0.0.1")
	return uint16(server.Listener.Addr().(*net.TCPAddr).Port) //nolint:gosec // a port
}

func hello(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "hello") }

func freePort(t *testing.T) uint16 {
	t.Helper()
	return porttest.Free(t)
}

// entry is a request for an HTTP entrypoint of this machine.
func entry(name, target string, port, targetPort uint16) EntrypointRequest {
	return EntrypointRequest{
		Name: name, Target: &target, TargetPort: &targetPort, Protocol: new(traffic.HTTP), Address: new("127.0.0.1"), Port: &port,
		Check: &traffic.Check{Kind: traffic.CheckTCP, Every: time.Second},
	}
}

func (n *node) open(req EntrypointRequest) Entrypoint {
	n.t.Helper()
	e, err := n.CreateEntrypoint(n.t.Context(), req)
	if err != nil {
		n.t.Fatal(err)
	}
	n.eventually("the entrypoint serves", func() bool { return n.entrypoint(e.Name).State == Serving })
	return n.entrypoint(e.Name)
}

func (n *node) entrypoint(name string) Entrypoint {
	n.t.Helper()
	e, err := n.Entrypoint(n.t.Context(), name)
	if err != nil {
		n.t.Fatal(err)
	}
	return e
}

func fetch(port uint16, host string) (int, string) {
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/", port), nil)
	if err != nil {
		return 0, err.Error()
	}
	req.Host = host
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer func() { _ = res.Body.Close() }()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(body)
}

func TestLifeOfAnEntrypoint(t *testing.T) {
	n := newNode(t)
	site, port := n.site(hello), freePort(t)
	n.create("web")
	e := n.open(entry("front", "web", port, site))
	r := e.Spec.Rules
	if e.Target != "web" || r.Algorithm != traffic.LeastConn || r.Over != traffic.Queue || r.Queue != 100 || e.Certificate != nil ||
		len(e.Instances) != 1 || e.Instances[0].Role != Receiving {
		t.Errorf("entrypoint = %+v", e)
	}
	for range 5 {
		if code, body := fetch(port, "any"); code != http.StatusOK || body != "hello" {
			t.Fatalf("answer = %d %s", code, body)
		}
	}
	n.eventually("the traffic is measured", func() bool {
		fetch(port, "any")
		live := n.entrypoint("front")
		return live.Traffic.Requests > 0 && live.Traffic.Latency != nil && live.Traffic.Out > 0 && live.Instances[0].Traffic.Requests > 0
	})

	_, err := n.ChangeEntrypoint(t.Context(), EntrypointRequest{Name: "front", Host: new("Shop.Example.org.")})
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := fetch(port, "shop.example.org"); code != http.StatusOK {
		t.Errorf("the domain answers %d", code)
	}
	if code, _ := fetch(port, "other.example.org"); code != http.StatusNotFound {
		t.Errorf("another domain answers %d", code)
	}

	n.act(instance.Stop, "web")
	n.eventually("nobody answers", func() bool { return n.entrypoint("front").State == Unavailable })
	if e := n.entrypoint("front"); e.Instances[0].Role != Down {
		t.Errorf("instances = %+v", e.Instances)
	}
	n.act(instance.Start, "web")
	n.eventually("it serves again", func() bool { return n.entrypoint("front").State == Serving })

	n.shutdown() // the entrypoint outlives a restart
	n.boot()
	n.eventually("it serves after a restart", func() bool { return n.entrypoint("front").State == Serving })

	if err := n.DeleteEntrypoint(t.Context(), "front"); err != nil {
		t.Fatal(err)
	}
	if code, _ := fetch(port, "shop.example.org"); code != 0 {
		t.Errorf("a deleted entrypoint answers %d", code)
	}
	if n.get("web").State != instance.Running {
		t.Error("the instance went away with its entrypoint")
	}
}

func TestEntrypointsShareAPortByDomain(t *testing.T) {
	n := newNode(t)
	site, port := n.site(hello), freePort(t)
	n.create("web")
	one, two := entry("one", "web", port, site), entry("two", "web", port, site)
	one.Host = new("one.example.org")
	n.open(one)
	two.Host = one.Host
	_, err := n.CreateEntrypoint(t.Context(), two)
	if instance.CodeOf(err) != instance.CodeDomainInUse || !strings.Contains(err.Error(), `"one"`) {
		t.Errorf("a domain with two entrypoints: %v", err)
	}
	two.Host, two.Protocol = nil, new(traffic.TCP)
	if _, err = n.CreateEntrypoint(t.Context(), two); instance.CodeOf(err) != instance.CodePortInUse {
		t.Errorf("a port with two protocols: %v", err)
	}
	two.Protocol = new(traffic.HTTP)
	n.open(two) // gets every other domain
	for _, host := range []string{"one.example.org", "else.example.org"} {
		if code, _ := fetch(port, host); code != http.StatusOK {
			t.Errorf("%s answers %d", host, code)
		}
	}
	if _, err := n.CreateEntrypoint(t.Context(), one); instance.CodeOf(err) != instance.CodeNameTaken {
		t.Errorf("a name taken twice: %v", err)
	}
	if _, err := n.CreateEntrypoint(t.Context(), entry("three", "web", site, site)); instance.CodeOf(err) != instance.CodePortInUse {
		t.Errorf("the port of another program: %v", err)
	}
}

func selfSigned(t *testing.T, host string) traffic.KeyPair {
	t.Helper()
	public, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	model := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{host}, NotAfter: time.Now().Add(100 * 24 * time.Hour)}
	chain, err := x509.CreateCertificate(rand.Reader, model, model, public, key)
	if err != nil {
		t.Fatal(err)
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return traffic.KeyPair{
		Chain: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: chain}),
		Key:   pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private}),
	}
}

// first returns the code of the first answer, without following it, or 0.
func first(port uint16) int {
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/", port), nil)
	if err != nil {
		return 0
	}
	req.Host = "shop.example.org"
	resp, err := (&http.Transport{DisableKeepAlives: true}).RoundTrip(req)
	if err != nil {
		return 0
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

func TestRedirectToHTTPS(t *testing.T) {
	porttest.HTTPS(t)
	n := newNode(t)
	site, plain := n.site(hello), n.web
	n.create("web")
	pair := selfSigned(t, "shop.example.org")
	secure := func(name string) EntrypointRequest {
		req := entry(name, "web", freePort(t), site)
		req.Protocol, req.Host, req.Keys = new(traffic.HTTPS), new("shop.example.org"), &pair
		return req
	}
	req := secure("front")
	if e := n.open(req); e.Spec.Redirect { // an unusual port: nothing says that the visitors come from HTTP
		t.Error("redirected without being asked")
	}
	usual := secure("usual")
	usual.Port = new(uint16(443))
	if plan, err := n.PlanEntrypoint(t.Context(), usual); err == nil && !strings.Contains(strings.Join(plan.Actions, " "), "redirect port") {
		t.Errorf("plan = %+v", plan)
	}
	reason := func() string {
		t.Helper()
		checks, err := n.CheckEntrypoint(t.Context(), EntrypointRequest{Name: "front", Redirect: new(true)})
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(checks, func(c CheckResult) bool { return c.Subject == "redirect" })
		return checks[i].Reason
	}
	if r := reason(); r != "redirect_ready" {
		t.Errorf("check = %s", r)
	}
	if _, err := n.ChangeEntrypoint(t.Context(), EntrypointRequest{Name: "front", Redirect: new(true)}); err != nil {
		t.Fatal(err)
	}
	sent := func() bool { return first(plain) == http.StatusPermanentRedirect }
	n.eventually("the visitors are sent to HTTPS", sent)
	if e := n.entrypoint("front"); !e.Spec.Redirect || e.RedirectProblem != "" {
		t.Errorf("entrypoint = %+v", e)
	}
	_, err := n.Create(t.Context(), CreateRequest{Name: "other", Kind: instance.Container, Spec: instance.Spec{
		Image: "nginx", Ports: []instance.Port{{Host: plain, Container: 80, Protocol: "tcp"}},
	}})
	if instance.CodeOf(err) != instance.CodePortInUse || !strings.Contains(err.Error(), "redirect=off") {
		t.Errorf("a container on the port of the redirect: %v", err)
	}

	// An entrypoint in HTTP for the same domain comes first.
	own := entry("own", "web", plain, site)
	own.Host = new("shop.example.org")
	n.open(own)
	n.eventually("the redirect says why it stopped", func() bool { return n.entrypoint("front").RedirectProblem != "" })
	if r := reason(); r != "redirect_answered" {
		t.Errorf("check = %s", r)
	}
	if err := n.DeleteEntrypoint(t.Context(), "own"); err != nil {
		t.Fatal(err)
	}
	n.eventually("the redirect is back", sent)
	if _, err := n.ChangeEntrypoint(t.Context(), EntrypointRequest{Name: "front", Protocol: new(traffic.HTTP)}); err != nil {
		t.Fatal(err)
	}
	if n.entrypoint("front").Spec.Redirect {
		t.Error("the redirect stays without HTTPS")
	}
	n.eventually("the port is free", func() bool { return first(plain) == 0 })
	if _, err := n.ChangeEntrypoint(t.Context(), EntrypointRequest{Name: "front", Redirect: new(true)}); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("a redirect to HTTP: %v", err)
	}

	busy, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", plain))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = busy.Close() }()
	last := secure("last")
	last.Redirect = new(true)
	n.open(last) // it works, but not its redirect
	n.eventually("the problem is known", func() bool { return n.entrypoint("last").RedirectProblem != "" })
}

func TestAVMBehindAnEntrypoint(t *testing.T) {
	n := newNode(t)
	site, port := n.site(hello), freePort(t)
	n.vms.SetAddress("127.0.0.1")
	n.createVM("home")
	checks, err := n.CheckEntrypoint(t.Context(), entry("", "home", port, site))
	if err != nil || len(checks) != 2 || checks[1].Reason != "target_answers" {
		t.Errorf("checks = %+v %v", checks, err)
	}
	e := n.open(entry("front", "home", port, site))
	if e.Target != "home" || len(e.Instances) != 1 || e.Instances[0].Role != Receiving {
		t.Errorf("entrypoint = %+v", e)
	}
	if code, body := fetch(port, "any"); code != http.StatusOK || body != "hello" {
		t.Errorf("answer = %d %s", code, body)
	}
	n.act(instance.Stop, "home")
	n.eventually("nobody answers", func() bool { return n.entrypoint("front").State == Unavailable })
	plan, err := n.PlanAction(t.Context(), ActionRequest{Name: "home", Action: instance.Delete})
	if err != nil || !strings.Contains(strings.Join(plan.Actions, " "), "front") {
		t.Errorf("plan = %+v %v", plan, err)
	}
	n.act(instance.Delete, "home")
	if _, err := n.Entrypoint(t.Context(), "front"); instance.CodeOf(err) != instance.CodeNotFound {
		t.Errorf("the entrypoint stays: %v", err)
	}
}

func TestWrongEntrypoints(t *testing.T) {
	n := newNode(t)
	n.create("web")
	n.wait(n.Create(t.Context(), CreateRequest{Name: "db", Kind: instance.VM, Spec: instance.Spec{Image: "debian"}}))
	n.ctrs.Put(instance.Observed{EngineID: "x", Name: "theirs", State: instance.Running})
	port := freePort(t)
	for name, c := range map[string]struct {
		change func(*EntrypointRequest)
		code   instance.Code
		says   string
	}{
		"name":            {func(r *EntrypointRequest) { r.Name = "No" }, instance.CodeInvalid, "name"},
		"no target":       {func(r *EntrypointRequest) { r.Target = nil }, instance.CodeInvalid, "target"},
		"unknown target":  {func(r *EntrypointRequest) { r.Target = new("none") }, instance.CodeNotFound, "none"},
		"no port of a VM": {func(r *EntrypointRequest) { r.Target, r.TargetPort = new("db"), nil }, instance.CodeInvalid, "of the VM, such as target=db:80"},
		"replicas of a VM": {func(r *EntrypointRequest) {
			r.Target, r.Scale = new("db"), &ScaleRequest{Replicas: new(2)}
		}, instance.CodeInvalid, "only containers have replicas"},
		"external":     {func(r *EntrypointRequest) { r.Target = new("theirs") }, instance.CodeReadOnly, "not created"},
		"no port":      {func(r *EntrypointRequest) { r.TargetPort = nil }, instance.CodeInvalid, "target=web:80"},
		"protocol":     {func(r *EntrypointRequest) { r.Protocol = new(traffic.Protocol("sctp")) }, instance.CodeInvalid, "sctp"},
		"address":      {func(r *EntrypointRequest) { r.Address = new("here") }, instance.CodeInvalid, "here"},
		"domain":       {func(r *EntrypointRequest) { r.Host = new("a_b.org") }, instance.CodeInvalid, "a_b.org"},
		"domain is IP": {func(r *EntrypointRequest) { r.Host = new("10.0.0.1") }, instance.CodeInvalid, "10.0.0.1"},
		"domain in TCP": {func(r *EntrypointRequest) {
			r.Protocol, r.Host = new(traffic.TCP), new("a.org")
		}, instance.CodeInvalid, "TCP"},
		"auto without domain": {func(r *EntrypointRequest) { r.Protocol = new(traffic.HTTPS) }, instance.CodeInvalid, "needs a domain"},
		"auto for a local name": {func(r *EntrypointRequest) {
			r.Protocol, r.Host = new(traffic.HTTPS), new("nas")
		}, instance.CodeInvalid, "nas"},
		"no certificate": {func(r *EntrypointRequest) {
			r.Protocol, r.AutoCertificate = new(traffic.HTTPS), new(false)
		}, instance.CodeInvalid, "needs a certificate"},
		"wrong certificate": {func(r *EntrypointRequest) {
			r.Protocol, r.Keys = new(traffic.HTTPS), &traffic.KeyPair{Chain: []byte("a"), Key: []byte("b")}
		}, instance.CodeInvalid, "PEM"},
		"certificate in HTTP": {func(r *EntrypointRequest) { r.AutoCertificate = new(true) }, instance.CodeInvalid, "HTTPS"},
		"algorithm":           {func(r *EntrypointRequest) { r.Algorithm = new(traffic.Algorithm("best")) }, instance.CodeInvalid, "best"},
		"weight":              {func(r *EntrypointRequest) { r.OriginWeight = new(1000) }, instance.CodeInvalid, "weight"},
		"limit":               {func(r *EntrypointRequest) { r.MaxActive = new(-1) }, instance.CodeInvalid, "limit"},
		"over":                {func(r *EntrypointRequest) { r.Over = new(traffic.Over("cry")) }, instance.CodeInvalid, "cry"},
		"queue":               {func(r *EntrypointRequest) { r.Queue = new(-1) }, instance.CodeInvalid, "queue"},
		"check":               {func(r *EntrypointRequest) { r.Check = &traffic.Check{Kind: "ping"} }, instance.CodeInvalid, "ping"},
		"check too often":     {func(r *EntrypointRequest) { r.Check = &traffic.Check{Every: 1} }, instance.CodeInvalid, "every second"},
		"check path":          {func(r *EntrypointRequest) { r.Check = &traffic.Check{Kind: traffic.CheckHTTP, Path: "x"} }, instance.CodeInvalid, "/health"},
		"HTTP check in TCP": {func(r *EntrypointRequest) {
			r.Protocol, r.Check = new(traffic.TCP), &traffic.Check{Kind: traffic.CheckHTTP}
		}, instance.CodeInvalid, "TCP"},
		"scaling": {func(r *EntrypointRequest) { r.Scale = &ScaleRequest{Replicas: new(500)} }, instance.CodeInvalid, "replicas"},
	} {
		req := entry("front", "web", port, 80)
		c.change(&req)
		_, err := n.PlanEntrypoint(t.Context(), req)
		if instance.CodeOf(err) != c.code || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := n.Entrypoint(t.Context(), "front"); instance.CodeOf(err) != instance.CodeNotFound {
		t.Errorf("a plan changed something: %v", err)
	}
}

func TestReplicas(t *testing.T) {
	n := newNode(t)
	site, port := n.site(hello), freePort(t)
	n.wait(n.Create(t.Context(), CreateRequest{Name: "web", Kind: instance.Container, Group: "shop", Spec: instance.Spec{
		Image: "nginx", Ports: []instance.Port{{Host: 8080, Container: 80, Protocol: "tcp"}},
	}}))
	n.open(entry("front", "web", port, site))

	n.scale(ScaleRequest{Name: "web", Replicas: new(3)})
	s, err := n.Scaling(t.Context(), "web")
	if want := []string{"web", "web-replica-0", "web-replica-1", "web-replica-2"}; err != nil || !slices.Equal(s.Instances, want) || s.Auto != nil {
		t.Errorf("scaling = %+v %v", s, err)
	}
	replica := n.get("web-replica-1")
	if replica.Origin != "web" || replica.Group != "shop" || replica.Image != "nginx" || len(replica.record.Spec.Ports) != 0 {
		t.Errorf("replica = %+v %+v", replica.Instance, replica.record)
	}
	n.eventually("four instances serve", func() bool {
		return !slices.ContainsFunc(n.entrypoint("front").Instances, func(i EntrypointInstance) bool { return i.Role != Receiving })
	})

	n.act(instance.Delete, "web-replica-1") // its number is free again (N-05)
	n.scale(ScaleRequest{Name: "web", Replicas: new(3)})
	n.get("web-replica-1")
	n.scale(ScaleRequest{Name: "web", Replicas: new(1)}) // the last ones go first
	if s, _ := n.Scaling(t.Context(), "web"); !slices.Equal(s.Instances, []string{"web", "web-replica-0"}) {
		t.Errorf("after the removal: %+v", s)
	}

	e, err := n.PauseInstance(t.Context(), "front", "web", true)
	if err != nil || e.Instances[0].Role != Paused || !e.Instances[0].Paused {
		t.Errorf("after the pause: %+v %v", e.Instances, err)
	}
	if _, err := n.PauseInstance(t.Context(), "front", "web-replica-0", true); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("nobody is left: %v", err)
	}
	if code, _ := fetch(port, ""); code != http.StatusOK {
		t.Errorf("the replica answers %d", code)
	}
	if e, err = n.PauseInstance(t.Context(), "front", "web", false); err != nil || e.Instances[0].Paused {
		t.Errorf("after the return: %+v %v", e.Instances, err)
	}

	for name, c := range map[string]struct {
		req  ScaleRequest
		code instance.Code
	}{
		"nothing asked": {ScaleRequest{Name: "web"}, instance.CodeInvalid},
		"too many":      {ScaleRequest{Name: "web", Replicas: new(50)}, instance.CodeInvalid},
		"negative":      {ScaleRequest{Name: "web", Replicas: new(-1)}, instance.CodeInvalid},
		"a replica":     {ScaleRequest{Name: "web-replica-0", Replicas: new(1)}, instance.CodeInvalid},
		"unknown":       {ScaleRequest{Name: "none", Replicas: new(1)}, instance.CodeNotFound},
		"an origin behind an entrypoint must not be a replica": {ScaleRequest{Name: "web-replica-0", Auto: &store.Scaling{}}, instance.CodeInvalid},
	} {
		if _, err := n.PlanScale(t.Context(), c.req); instance.CodeOf(err) != c.code {
			t.Errorf("%s: %v", name, err)
		}
	}

	plan, err := n.PlanAction(t.Context(), ActionRequest{Name: "web", Action: instance.Delete})
	if text := strings.Join(plan.Actions, "\n"); err != nil || !strings.Contains(text, "web-replica-0") || !strings.Contains(text, "entrypoint front") {
		t.Errorf("plan = %s %v", text, err)
	}
	n.act(instance.Delete, "web")
	calls := n.ctrs.Calls()
	if last := calls[len(calls)-4:]; !slices.Equal(last, []string{"stop web-replica-0", "delete web-replica-0", "stop web", "delete web"}) {
		t.Errorf("last calls = %v", last)
	}
	if list, err := n.Entrypoints(t.Context()); err != nil || len(list.Items) != 0 {
		t.Errorf("entrypoints = %+v %v", list, err)
	}
}

// scale waits for the end of the change.
func (n *node) scale(req ScaleRequest) {
	n.t.Helper()
	_, operations, err := n.Scale(n.t.Context(), req)
	if err != nil {
		n.t.Fatal(err)
	}
	for _, op := range operations {
		if op := n.wait(op, nil); op.Status != store.Succeeded {
			n.t.Fatalf("operation = %+v", op)
		}
	}
}

func TestReplicasThatWouldShareFiles(t *testing.T) {
	n := newNode(t)
	n.wait(n.Create(t.Context(), CreateRequest{Name: "db", Kind: instance.Container, Spec: instance.Spec{
		Image: "postgres", Mounts: []instance.Mount{{Source: "data", Target: "/var/lib/data"}, {Source: "conf", Target: "/etc/x", ReadOnly: true}},
	}}))
	req := ScaleRequest{Name: "db", Replicas: new(1)}
	_, _, err := n.Scale(t.Context(), req)
	var refusal *instance.Error
	if !errors.As(err, &refusal) || refusal.Code != instance.CodeLocalState || refusal.Details["volumes"] != "/var/lib/data" {
		t.Fatalf("error = %v", err)
	}
	req.Force = true
	n.scale(req)
	n.scale(ScaleRequest{Name: "db", Replicas: new(0)}) // going back needs no force
	if s, err := n.Scaling(t.Context(), "db"); err != nil || len(s.Instances) != 1 || !slices.Equal(s.LocalState, []string{"/var/lib/data"}) {
		t.Errorf("scaling = %+v %v", s, err)
	}
}

func TestAutomaticCertificate(t *testing.T) {
	n := newNode(t)
	n.shutdown()
	site, port := n.site(hello), freePort(t)
	n.authority = certstest.New(t, int(port))
	n.boot()
	n.create("web")
	req := entry("front", "web", port, site)
	req.Protocol, req.Host = new(traffic.HTTPS), new("shop"+certstest.Domain)
	plan, err := n.PlanEntrypoint(t.Context(), req)
	if err != nil || !strings.Contains(strings.Join(plan.Actions, " "), "certificate") {
		t.Errorf("plan = %+v %v", plan, err)
	}
	n.open(req)
	n.eventually("the certificate is there", func() bool { return n.entrypoint("front").Certificate.State == CertificateValid })
	first := n.serial(port, *req.Host)
	c := n.entrypoint("front").Certificate
	if !c.Auto || !strings.HasPrefix(c.Issuer, "Pebble") || time.Until(c.NotAfter) < 80*24*time.Hour || c.Reason != "" {
		t.Errorf("certificate = %+v", c)
	}

	n.eventually("the certificate is asked for", func() bool {
		_, err := n.RenewCertificate(t.Context(), "front")
		if err != nil && instance.CodeOf(err) != instance.CodeBusy { // the first one is there a little before its end
			t.Fatal(err)
		}
		return err == nil
	})
	n.eventually("the certificate is another", func() bool {
		if failure := n.refusal("front"); failure != nil {
			t.Fatalf("the authority refused: %v", failure)
		}
		return n.serial(port, *req.Host) != first
	})

	_, err = n.ChangeEntrypoint(t.Context(), EntrypointRequest{Name: "front", Host: new("shop.example.net")})
	if err != nil {
		t.Fatal(err)
	}
	n.eventually("the authority refuses", func() bool { return n.entrypoint("front").Certificate.State == CertificateFailed })
	c = n.entrypoint("front").Certificate
	if c.Reason != certs.Domain || c.Failure == "" || time.Until(c.NextTry) < 14*time.Minute || !c.NotAfter.IsZero() {
		t.Errorf("certificate = %+v", c)
	}
}

func TestFromEverybodyToThisNodeOnly(t *testing.T) {
	n := newNode(t)
	site := n.site(hello)
	n.create("web")
	n.open(entry("front", "web", freePort(t), site))
	change := func(req EntrypointRequest) Entrypoint {
		t.Helper()
		req.Name = "front"
		if _, err := n.ChangeEntrypoint(t.Context(), req); err != nil {
			t.Fatal(err)
		}
		return n.entrypoint("front")
	}
	public := change(EntrypointRequest{
		Protocol: new(traffic.HTTPS), Address: new(""), Port: new(freePort(t)), Host: new("shop.example.org"), AutoCertificate: new(true), Redirect: new(false),
	})
	if public.Spec.Address != "" || !public.Spec.AutoCertificate || public.Certificate == nil {
		t.Errorf("for everybody: %+v", public.Spec)
	}
	port := freePort(t)
	private := change(EntrypointRequest{Protocol: new(traffic.HTTP), Address: new("127.0.0.1"), Port: &port, Host: new("")})
	if private.Spec.Address != "127.0.0.1" || private.Spec.AutoCertificate || private.Certificate != nil {
		t.Errorf("for this node: %+v", private.Spec)
	}
	n.eventually("it answers without a domain", func() bool { code, _ := fetch(port, "localhost"); return code == http.StatusOK })
}

// A certificate of the user goes on serving until the automatic one is there, even if
// the authority refuses.
func TestFromAnOwnCertificateToAnAutomaticOne(t *testing.T) {
	n := newNode(t)
	n.shutdown()
	site, port := n.site(hello), freePort(t)
	n.authority = certstest.New(t, int(port))
	n.boot()
	n.create("web")
	known, unknown := "shop"+certstest.Domain, "shop.example.net" // the authority does not find the second one
	for name, host := range map[string]string{"known": known, "unknown": unknown} {
		req := entry(name, "web", port, site)
		req.Protocol, req.Host, req.Keys = new(traffic.HTTPS), &host, new(selfSigned(t, host))
		n.open(req)
	}
	for _, name := range []string{"unknown", "known"} {
		if _, err := n.ChangeEntrypoint(t.Context(), EntrypointRequest{Name: name, AutoCertificate: new(true)}); err != nil {
			t.Fatal(err)
		}
	}
	if n.serial(port, unknown) != "1" {
		t.Error("the certificate of the user is gone before another one is there")
	}
	n.eventually("the authority refuses", func() bool { return n.entrypoint("unknown").Certificate.State == CertificateFailed })
	if c := n.entrypoint("unknown").Certificate; !c.Auto || c.Reason != certs.Domain || c.NotAfter.IsZero() || time.Until(c.NextTry) < 14*time.Minute {
		t.Errorf("certificate = %+v", c)
	}
	n.eventually("the automatic certificate is there", func() bool { return n.entrypoint("known").Certificate.State == CertificateValid })
	// It is served a moment after it is recorded.
	n.eventually("the automatic certificate is served", func() bool { got := n.serial(port, known); return got != "1" && got != "" })

	n.shutdown()
	n.boot()
	n.eventually("the site is back", func() bool { return n.serial(port, unknown) == "1" })
	n.eventually("it asks again after a restart", func() bool { return n.entrypoint("unknown").Certificate.State == CertificateFailed })

	own := selfSigned(t, unknown)
	if _, err := n.ChangeEntrypoint(t.Context(), EntrypointRequest{Name: "unknown", Keys: &own}); err != nil {
		t.Fatal(err)
	}
	if c := n.entrypoint("unknown").Certificate; c.Auto || c.State != CertificateValid || c.Failure != "" {
		t.Errorf("certificate = %+v", c)
	}
}

// refusal is why the last certificate asked for did not come. One that is still
// valid hides it.
func (n *node) refusal(name string) error {
	id := n.entrypoint(name).ID
	n.certifier.mu.Lock()
	defer n.certifier.mu.Unlock()
	if a := n.certifier.attempts[id]; a != nil && a.failure != nil {
		return a.failure
	}
	return nil
}

func (n *node) serial(port uint16, host string) string {
	c, err := tls.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port))), &tls.Config{ServerName: host, InsecureSkipVerify: true}) //nolint:gosec // a test
	if err != nil {
		return ""
	}
	defer func() { _ = c.Close() }()
	leaf := c.ConnectionState().PeerCertificates[0]
	return leaf.SerialNumber.String()
}

func TestChecksBeforeACreation(t *testing.T) {
	n := newNode(t)
	site, port := n.site(hello), freePort(t)
	n.wait(n.Create(t.Context(), CreateRequest{Name: "web", Kind: instance.Container, Spec: instance.Spec{
		Image: "nginx", Mounts: []instance.Mount{{Source: "data", Target: "/data"}},
	}}))
	reasons := func(req EntrypointRequest) string {
		t.Helper()
		req.Name = ""
		list, err := n.CheckEntrypoint(t.Context(), req)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, c := range list {
			out = append(out, c.Reason)
		}
		return strings.Join(out, " ")
	}
	req := entry("front", "web", port, site)
	if got := reasons(req); got != "port_free target_answers local_state" {
		t.Errorf("a good one: %s", got)
	}
	req.Host = new("localhost")
	if got := reasons(req); got != "port_free domain_here target_answers local_state" {
		t.Errorf("a domain of this machine: %s", got)
	}
	n.open(req)
	if got := reasons(req); got != "port_shared domain_taken target_answers local_state" {
		t.Errorf("a domain taken: %s", got)
	}
	bad := entry("bad", "web", site, freePort(t))
	if got := reasons(bad); got != "port_taken target_silent local_state" {
		t.Errorf("a bad one: %s", got)
	}
	bad = entry("bad", "web", freePort(t), site)
	bad.Check = &traffic.Check{Kind: traffic.CheckHTTP, Path: "/"}
	n.act(instance.Stop, "web")
	if got := reasons(bad); got != "port_free target_stopped local_state" {
		t.Errorf("a stopped target: %s", got)
	}
}
