package core

import (
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/nodeguard"
	"github.com/DIGYSKY/virtualfleet/internal/nodewall"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func wallOf(rules ...nodewall.Rule) nodewall.Config {
	return nodewall.Config{Driver: "nftables", Enabled: true, Logging: "off", Defaults: nodewall.Defaults{In: nodewall.Deny, Out: nodewall.Allow, Forward: nodewall.Deny, Published: nodewall.Allow}, Rules: rules}
}

func TestWallPlan(t *testing.T) {
	const here, sent = nodeguard.Here, nodeguard.Sent
	ports := []ExposedPort{
		{Port: nodeguard.Port{Protocol: "tcp", Port: 5432, In4: here, In6: here, Program: "postgres", Zone: nodeguard.Internet}},
		{Port: nodeguard.Port{Protocol: "tcp", Port: 8080, In4: sent, In6: sent, To: "172.17.0.2:80", Program: "docker-proxy", Zone: nodeguard.Internet}, Instance: "web"},
		// Its network has no IPv6: a program of Docker answers there.
		{Port: nodeguard.Port{Protocol: "tcp", Port: 8081, In4: sent, In6: here, To: "172.17.0.3:80", Program: "docker-proxy", Zone: nodeguard.Internet}, Instance: "old"},
		{Port: nodeguard.Port{Protocol: "tcp", Port: 443, In4: here, Program: "vfctl", Zone: nodeguard.Internet}, Entrypoints: []string{"site", "shop"}},
		{Port: nodeguard.Port{Protocol: "tcp", Port: 7443, In6: here, Program: "vfctl", Zone: nodeguard.Internet}, Interface: true},
		{Port: nodeguard.Port{Protocol: "tcp", Port: 2222, In4: here, In6: here, Program: "sshd", Zone: nodeguard.Internet}},
		{Port: nodeguard.Port{Protocol: "udp", Port: 53, Addresses: []string{"127.0.0.53"}, Program: "systemd-resolved", Zone: nodeguard.Node}},
	}
	tell := func(p WallPlan) string {
		out := fmt.Sprintf("%t %t", p.Session, p.Outgoing)
		for _, c := range p.Closes {
			out += fmt.Sprintf("; %s %s %d %v %t", c.Role, c.Name, c.Port, c.Families, c.Partly)
		}
		return out
	}
	off := wallOf()
	off.Enabled = false
	me := WallVisitor{Address: netip.MustParseAddr("203.0.113.9"), Port: 7443}
	lan := nodewall.Rule{Action: nodewall.Allow, Direction: nodewall.In, Protocol: "tcp", Ports: "2222", From: "192.168.1.0/24", Family: nodewall.IPv4}
	strict := wallOf(lan)
	strict.Defaults.Out, strict.Defaults.Published = nodewall.Deny, nodewall.Deny
	for name, one := range map[string]struct {
		before, after nodewall.Config
		visitor       WallVisitor
		want          string
	}{
		"nothing changes":  {wallOf(), wallOf(), me, "false false"},
		"it is turned on":  {off, wallOf(lan), me, "true false; ssh  2222 [ipv4 ipv6] true; interface  7443 [ipv6] false; entrypoint site, shop 443 [ipv4] false; instance old 8081 [ipv6] false; program postgres 5432 [ipv4 ipv6] false"},
		"from the socket":  {off, wallOf(lan), WallVisitor{}, "false false; ssh  2222 [ipv4 ipv6] true; interface  7443 [ipv6] false; entrypoint site, shop 443 [ipv4] false; instance old 8081 [ipv6] false; program postgres 5432 [ipv4 ipv6] false"},
		"stricter":         {wallOf(lan), strict, me, "false true; instance web 8080 [ipv4 ipv6] false; instance old 8081 [ipv4] false"},
		"it is turned off": {strict, off, me, "false false"},
	} {
		if got := tell(wallPlan(one.before, one.after, ports, one.visitor)); got != one.want {
			t.Errorf("%s:\n%s\nwant %s", name, got, one.want)
		}
	}
}

func (n *node) walls() nodewall.State {
	n.t.Helper()
	s, err := n.NodeWall(n.t.Context())
	if err != nil {
		n.t.Fatal(err)
	}
	return s
}

func codeOf(err error) instance.Code {
	var e *instance.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestNodeWallIsTriedThenKept(t *testing.T) {
	n := newNode(t)
	ctx := t.Context()
	n.host.wall.Set(wallOf())
	next := wallOf(nodewall.Rule{Action: nodewall.Allow, Direction: nodewall.In, Protocol: "tcp", Ports: "443, 80"})
	if _, err := n.ChangeNodeWall(ctx, next, "old"); codeOf(err) != instance.CodeOutdated {
		t.Errorf("rules that changed meanwhile: %v", err)
	}
	if _, err := n.ChangeNodeWall(ctx, wallOf(nodewall.Rule{Action: "drop"}), n.walls().Revision); codeOf(err) != instance.CodeInvalid {
		t.Errorf("a rule that is not one: %v", err)
	}
	s, err := n.ChangeNodeWall(ctx, next, n.walls().Revision)
	if err != nil || s.Rules[0].Ports != "80,443" {
		t.Fatalf("%v %+v", err, s.Rules)
	}
	id := s.Trial.ID
	if _, err := n.ChangeNodeWall(ctx, next, s.Revision); codeOf(err) != instance.CodeBusy {
		t.Errorf("two at once: %v", err)
	}
	for _, opened := range []time.Time{{}, s.Trial.Applied, s.Trial.Applied.Add(-time.Hour)} {
		if _, err := n.SettleNodeWall(ctx, id, true, opened); !errors.Is(err, ErrOldConnection) {
			t.Errorf("a connection of %s: %v", opened, err)
		}
	}
	if _, err := n.SettleNodeWall(ctx, "another", true, time.Now()); codeOf(err) != instance.CodeNotFound {
		t.Errorf("another change: %v", err)
	}
	if s, err = n.SettleNodeWall(ctx, id, true, s.Trial.Applied.Add(time.Millisecond)); err != nil || s.Trial != nil || !s.Managed {
		t.Errorf("%v %+v", err, s)
	}

	s, _ = n.ChangeNodeWall(ctx, wallOf(), s.Revision)
	if s, err = n.SettleNodeWall(ctx, s.Trial.ID, false, time.Time{}); err != nil || len(s.Rules) != 1 {
		t.Errorf("%v %+v", err, s.Rules)
	}

	n.host.wall.Change(func(s *nodewall.State) { s.Blocker = "firewalld" })
	if _, err := n.ChangeNodeWall(ctx, next, n.walls().Revision); err == nil || !strings.Contains(err.Error(), "firewalld") {
		t.Errorf("firewalld: %v", err)
	}
	n.host.wall.Change(func(s *nodewall.State) { s.Blocker = ""; s.Drivers[1].Installed = false })
	if _, err := n.ChangeNodeWall(ctx, next, n.walls().Revision); err == nil || !strings.Contains(err.Error(), "install the package nftables") {
		t.Errorf("without nftables: %v", err)
	}
}

func TestTheNodeUndoesAChange(t *testing.T) {
	n := newNode(t)
	n.host.wall.Set(wallOf())
	entries := func() []store.AuditEntry {
		page, err := n.store.Audit(t.Context(), store.AuditFilter{Actions: []string{undoFirewall}, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		return page.Items
	}
	n.followWall(t.Context())
	trial := nodewall.Trial{ID: "t1", Phase: nodewall.Waiting, Started: time.Now()}
	set := func(change func(*nodewall.Trial)) {
		change(&trial)
		copied := trial
		n.host.wall.Change(func(s *nodewall.State) { s.Trial = &copied })
		n.followWall(t.Context())
	}
	set(func(*nodewall.Trial) {})
	set(func(t *nodewall.Trial) { t.Phase, t.Cause = nodewall.Undone, nodewall.Canceled })
	if got := entries(); len(got) != 0 {
		t.Fatalf("nothing to say: %+v", got)
	}
	set(func(t *nodewall.Trial) { t.Cause, t.Reason = nodewall.Expired, "nobody confirmed in time" })
	n.followWall(t.Context())
	n.lookout.undone = time.Time{} // the server restarts
	n.followWall(t.Context())
	if got := entries(); len(got) != 1 || got[0].Actor.Kind != access.VirtualFleet || got[0].Message != "nobody confirmed in time" {
		t.Errorf("entries = %+v", got)
	}
	set(func(t *nodewall.Trial) { t.Started, t.Phase = time.Now().Add(time.Second), nodewall.Broken })
	if got := entries(); len(got) != 2 || got[0].Result != store.AuditFailed {
		t.Errorf("entries = %+v", got)
	}
}
