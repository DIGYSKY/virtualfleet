package core

import (
	"net"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func TestPortsOfContainers(t *testing.T) {
	n := newNode(t)
	add := func(name string, ports ...instance.Port) (Operation, error) {
		return n.Create(t.Context(), CreateRequest{Name: name, Kind: instance.Container, Spec: instance.Spec{Image: "nginx", Ports: ports}})
	}
	local := func(port uint16) instance.Port {
		return instance.Port{HostIP: "127.0.0.1", Host: port, Container: 80, Protocol: "tcp"}
	}
	n.wait(add("web", local(18431)))
	calls := len(n.ctrs.Calls())

	_, err := add("other", instance.Port{Host: 18431, Container: 8080})
	n.refuses(instance.CodePortInUse, "used by web", err)
	_, err = n.PlanCreate(t.Context(), CreateRequest{Name: "other", Kind: instance.Container, Spec: instance.Spec{Image: "nginx", Ports: []instance.Port{local(18431)}}})
	n.refuses(instance.CodePortInUse, "used by web", err)
	if got := n.ctrs.Calls(); len(got) != calls {
		t.Errorf("the engine was asked for something: %v", got[calls:])
	}
	n.wait(add("dns", instance.Port{Host: 18431, Container: 53, Protocol: "udp"})) // another port
	n.wait(add("any", instance.Port{Container: 80}, instance.Port{Container: 81})) // chosen by docker

	n.ctrs.Put(instance.Observed{EngineID: "x", Name: "alien", State: instance.Running, Ports: []instance.Port{{Host: 18432, Container: 80, Protocol: "tcp"}}})
	n.eventually("the other container is seen", func() bool { _, err := n.Instance(t.Context(), "alien", ""); return err == nil })
	_, err = add("other", local(18432))
	n.refuses(instance.CodePortInUse, "used by alien", err)

	// A change is checked too, but not against itself.
	ports := func(name string, list ...instance.Port) (Operation, error) {
		return n.Change(t.Context(), ChangeRequest{Name: name, Restart: true, Edit: edit(func(s *instance.Spec) { s.Ports = list })})
	}
	_, err = ports("any", local(18431))
	n.refuses(instance.CodePortInUse, "used by web", err)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	held := local(uint16(listener.Addr().(*net.TCPAddr).Port)) //nolint:gosec // a port
	if op := n.wait(ports("web", local(18431), local(18433))); op.Status != store.Succeeded {
		t.Errorf("change = %+v", op)
	}
	if n.agent.PortUse(t.Context(), "tcp", held.HostIP, held.Host, true).Holder != "" { // not told on every system
		_, err = ports("any", held)
		n.refuses(instance.CodePortInUse, "already used", err)
	}

	// Two that never run together may share one.
	n.act(instance.Stop, "web")
	op, err := add("spare", local(18431))
	if n.wait(op, err); len(op.Warnings) != 1 || !strings.Contains(op.Warnings[0], "web also publishes the port 18431") {
		t.Errorf("warnings = %q", op.Warnings)
	}
}

func TestMemoryWarnings(t *testing.T) {
	n := newNode(t)
	<-n.monitor.ready
	node := func(used int64) {
		n.monitor.mu.Lock()
		n.monitor.latest.Node = &NodeLoad{Memory: used << 30, MemoryTotal: 16 << 30}
		n.monitor.mu.Unlock()
	}
	plan := func(memory int64) string {
		t.Helper()
		node(10)
		p, err := n.PlanCreate(t.Context(), CreateRequest{Name: "big", Kind: instance.Container, Spec: instance.Spec{Image: "nginx", Memory: memory << 30}})
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(p.Warnings, "; ")
	}
	for memory, want := range map[int64]string{
		0: "", 6: "", 7: "big may use 7G of memory, but only 6G is left on the node", 32: "big may use 32G of memory, but the node only has 16G",
	} {
		if got := plan(memory); got != want {
			t.Errorf("%dG: %q, want %q", memory, got, want)
		}
	}
	n.create("web")
	node(10)
	p, err := n.PlanChange(t.Context(), ChangeRequest{Name: "web", Edit: edit(func(s *instance.Spec) { s.Memory = 20 << 30 })})
	if err != nil || len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "web may use 20G") {
		t.Errorf("plan = %+v %v", p, err)
	}
	if got := n.memoryWarning(view{}, "web", "", 8<<30, 12<<30); got != nil {
		t.Errorf("4G more: %q", got) // only what it adds counts
	}
}
