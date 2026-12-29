package core

import (
	"net"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

// echo makes every container send back what it gets in UDP, and returns its port.
func (n *node) echo() uint16 {
	n.t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		n.t.Fatal(err)
	}
	n.t.Cleanup(func() { _ = conn.Close() })
	n.ctrs.SetAddress("127.0.0.1")
	go func() {
		data := make([]byte, 2048)
		for {
			size, from, err := conn.ReadFrom(data)
			if err != nil {
				return
			}
			if size > 0 { // the health check is empty
				_, _ = conn.WriteTo(data[:size], from)
			}
		}
	}()
	return uint16(conn.LocalAddr().(*net.UDPAddr).Port) //nolint:gosec // a port
}

// say sends a word to a port of this machine and returns what comes back.
func say(port uint16, word string) string {
	conn, err := net.Dial("udp", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port))))
	if err != nil {
		return ""
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	_, _ = conn.Write([]byte(word))
	data := make([]byte, 2048)
	size, _ := conn.Read(data)
	return string(data[:size])
}

func inUDP(name, target string, port, targetPort uint16) EntrypointRequest {
	req := entry(name, target, port, targetPort)
	req.Protocol, req.Check = new(traffic.UDP), nil
	return req
}

func TestLifeOfAUDPEntrypoint(t *testing.T) {
	n := newNode(t)
	site, inside, port := n.site(hello), n.echo(), freePort(t)
	n.create("web")
	e := n.open(inUDP("dns", "web", port, inside))
	if r := e.Spec.Rules; r.Algorithm != traffic.Sticky || r.Check.Kind != traffic.CheckUDP || len(e.Instances) != 1 || e.Instances[0].Role != Receiving {
		t.Errorf("entrypoint = %+v", e)
	}
	n.eventually("the traffic is measured", func() bool {
		got, live := say(port, "hello"), n.entrypoint("dns").Traffic
		return got == "hello" && live.Requests > 0 && live.Active > 0 && live.In > 0 && live.Out > 0 && live.Latency != nil
	})

	// The same number in TCP is another port.
	n.open(entry("front", "web", port, site))
	if code, _ := fetch(port, "any"); code != 200 {
		t.Errorf("the page answers %d", code)
	}
	if _, err := n.CreateEntrypoint(t.Context(), inUDP("again", "web", port, inside)); instance.CodeOf(err) != instance.CodePortInUse || !strings.Contains(err.Error(), "dns") {
		t.Errorf("a UDP port with two entrypoints: %v", err)
	}
	publish := func(name, protocol string, host uint16) error {
		_, err := n.PlanCreate(t.Context(), CreateRequest{Name: name, Kind: instance.Container, Spec: instance.Spec{
			Image: "x", Ports: []instance.Port{{Host: host, Container: 53, Protocol: protocol}},
		}})
		return err
	}
	if err := publish("other", "udp", port); instance.CodeOf(err) != instance.CodePortInUse {
		t.Errorf("a container on the UDP port of an entrypoint: %v", err)
	}
	if err := n.DeleteEntrypoint(t.Context(), "front"); err != nil {
		t.Fatal(err)
	}
	if err := publish("other", "tcp", port); err != nil {
		t.Errorf("a container on the same port in TCP: %v", err)
	}

	n.shutdown() // the entrypoint outlives a restart
	n.boot()
	n.eventually("it answers after a restart", func() bool { return say(port, "back") == "back" })

	// The check follows the protocol, unless one is given.
	e, err := n.ChangeEntrypoint(t.Context(), EntrypointRequest{Name: "dns", Protocol: new(traffic.TCP), TargetPort: &site})
	if err != nil || e.Spec.Rules.Check.Kind != traffic.CheckTCP {
		t.Errorf("in TCP: %+v %v", e.Spec.Rules, err)
	}
	e, err = n.ChangeEntrypoint(t.Context(), EntrypointRequest{Name: "dns", Protocol: new(traffic.UDP), TargetPort: &inside})
	if err != nil || e.Spec.Rules.Check.Kind != traffic.CheckUDP {
		t.Errorf("back in UDP: %+v %v", e.Spec.Rules, err)
	}
	n.eventually("it answers again", func() bool { return say(port, "again") == "again" })
	if err := n.DeleteEntrypoint(t.Context(), "dns"); err != nil {
		t.Fatal(err)
	}
	if conn, err := net.ListenPacket("udp", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port)))); err != nil {
		t.Errorf("the port is not given back: %v", err)
	} else {
		_ = conn.Close()
	}
}

// The addresses that may come in are the same as elsewhere (ADR-0056).
func TestAddressesOfAUDPEntrypoint(t *testing.T) {
	n := newNode(t)
	inside, port := n.echo(), freePort(t)
	n.create("web")
	req := inUDP("dns", "web", port, inside)
	req.Allow = &[]string{"203.0.113.7"}
	n.open(req)
	if got := say(port, "stranger"); got != "" {
		t.Errorf("another address got %q", got)
	}
	allow := func(list ...string) {
		t.Helper()
		if _, err := n.ChangeEntrypoint(t.Context(), EntrypointRequest{Name: "dns", Allow: &list}); err != nil {
			t.Fatal(err)
		}
	}
	allow("127.0.0.1")
	n.eventually("an allowed address comes in", func() bool { return say(port, "friend") == "friend" })
	allow("203.0.113.7")
	n.eventually("it no longer does", func() bool { return say(port, "friend") == "" })
	allow()
	n.eventually("everybody comes in", func() bool { return say(port, "all") == "all" })
	_, err := n.ChangeEntrypoint(t.Context(), EntrypointRequest{Name: "dns", Password: new("open sesame")})
	n.refuses(instance.CodeInvalid, "HTTPS", err)
}

func TestChecksOfAUDPEntrypoint(t *testing.T) {
	n := newNode(t)
	inside, port := n.echo(), freePort(t)
	n.create("web")
	reasons := func(req EntrypointRequest) []string {
		t.Helper()
		checks, err := n.CheckEntrypoint(t.Context(), req)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, c := range checks {
			out = append(out, c.Reason)
		}
		return out
	}
	if got := reasons(inUDP("", "web", port, inside)); !slices.Equal(got, []string{"port_free", "target_listens"}) {
		t.Errorf("checks = %v", got)
	}
	silent := inUDP("", "web", port, freePort(t)) // nothing listens there
	if got := reasons(silent); !slices.Contains(got, "target_silent") {
		t.Errorf("checks of a closed port = %v", got)
	}
	both := inUDP("", "web", port, inside) // it does not listen in TCP
	both.Check = &traffic.Check{Kind: traffic.CheckTCP}
	if got := reasons(both); !slices.Contains(got, "target_silent") {
		t.Errorf("checks in TCP = %v", got)
	}

	busy, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = busy.Close() }()
	taken := inUDP("", "web", uint16(busy.LocalAddr().(*net.UDPAddr).Port), inside) //nolint:gosec // a port
	if got := reasons(taken); got[0] != "port_taken" {
		t.Errorf("checks of a taken port = %v", got)
	}

	for name, change := range map[string]func(*EntrypointRequest){
		"by domain":   func(r *EntrypointRequest) { r.Host = new("a.org") },
		"with a page": func(r *EntrypointRequest) { r.Check = &traffic.Check{Kind: traffic.CheckHTTP} },
		"TCP with UDP": func(r *EntrypointRequest) {
			r.Protocol, r.Check = new(traffic.TCP), &traffic.Check{Kind: traffic.CheckUDP}
		},
	} {
		req := inUDP("wrong", "web", port, inside)
		change(&req)
		if _, err := n.CreateEntrypoint(t.Context(), req); instance.CodeOf(err) != instance.CodeInvalid || !strings.Contains(err.Error(), "UDP") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The node reaches what runs in a VM through a door made for TCP.
func TestNoUDPInsideAVM(t *testing.T) {
	n := newNode(t)
	n.parent()
	if op := n.create("home/dns"); op.Status != store.Succeeded {
		t.Fatalf("create: %+v", op)
	}
	_, err := n.CreateEntrypoint(t.Context(), inUDP("dns", "home/dns", freePort(t), 53))
	n.refuses(instance.CodeInvalid, `publish its port in "home"`, err)
}
