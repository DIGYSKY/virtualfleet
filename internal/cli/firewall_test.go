package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/nodeguard"
	"github.com/DIGYSKY/virtualfleet/internal/nodewall"
)

func (h *host) rules() string {
	h.t.Helper()
	a, err := h.wall.Wall(nodewall.Order{Op: nodewall.OpRead})
	if err != nil {
		h.t.Fatal(err)
	}
	var out []string
	for _, r := range a.State.Rules {
		out = append(out, r.String())
	}
	return strings.Join(out, "; ")
}

// kept forgets that the last change waits.
func (h *host) kept() {
	h.wall.Change(func(s *nodewall.State) { s.Trial = nil })
}

func TestFirewallFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	h.guard.SetExposure(nodeguard.State{Ports: []nodeguard.Port{{Protocol: "tcp", Port: 22, In4: nodeguard.Here, In6: nodeguard.Here, Program: "sshd", Unit: "ssh.service", Zone: nodeguard.Internet}}}, nil)
	h.wall.Set(nodewall.Config{Driver: "ufw", Logging: "low", Defaults: nodewall.Defaults{In: nodewall.Deny, Out: nodewall.Allow, Forward: nodewall.Deny, Published: nodewall.Allow}})
	h.wall.Change(func(s *nodewall.State) {
		s.Others = []nodewall.Others{{Owner: "docker", Table: "ip filter", Lines: []string{"a", "b"}}}
	})
	if out := h.ok("firewall"); !strings.Contains(out, "Firewall: ufw, off") || !strings.Contains(out, "2 more by docker, in the table ip filter") {
		t.Errorf("firewall = %s", out)
	}

	// What it would close comes first, and nobody is there to agree.
	code, _, stderr := h.run("", "firewall on")
	if code != ExitUsage || !strings.Contains(stderr, "It closes 22/tcp to everybody: the SSH of the node") || !strings.Contains(stderr, "--yes") {
		t.Errorf("on: exit %d, %s", code, stderr)
	}
	if out := h.ok("firewall on --dry-run"); !strings.Contains(out, "the SSH of the node") {
		t.Errorf("dry run = %s", out)
	}
	if code, _, stderr = h.run("n\n", "firewall on"); code != ExitError || !strings.Contains(stderr, "nothing changed") {
		t.Errorf("no: exit %d, %s", code, stderr)
	}

	out := h.ok("firewall allow 22/tcp from=192.168.1.0/24 comment=admin --yes")
	if !strings.Contains(out, "is undone in") || !strings.Contains(out, "another session") {
		t.Errorf("allow = %s", out)
	}
	if code, _, stderr = h.run("", "firewall deny 23 --yes"); code != ExitError || !strings.Contains(stderr, "waits for an answer") {
		t.Errorf("two at once: exit %d, %s", code, stderr)
	}
	// The session of the tests is older than the change.
	if code, _, stderr = h.run("", "firewall keep"); code != ExitError || !strings.Contains(stderr, "this session was open before the change") {
		t.Errorf("keep: exit %d, %s", code, stderr)
	}
	if out := h.ok("firewall undo"); out != "The firewall is as it was.\n" || h.rules() != "" {
		t.Errorf("undo = %s, rules %s", out, h.rules())
	}
	if code, _, stderr = h.run("", "firewall keep"); code != ExitError || !strings.Contains(stderr, "undone") {
		t.Errorf("keep too late: exit %d, %s", code, stderr)
	}
	h.kept()

	for _, step := range []struct{ line, want string }{
		{"firewall allow 22/tcp", "allow in port 22 proto tcp"},
		{"firewall deny from=9.9.9.9 at=1", "deny in from 9.9.9.9 only ipv4; allow in port 22 proto tcp"},
		{"firewall limit 8000-8010/udp on=eth0", "deny in from 9.9.9.9 only ipv4; allow in port 22 proto tcp; limit in on eth0 port 8000:8010 proto udp"},
		{"firewall move 3 1", "limit in on eth0 port 8000:8010 proto udp; deny in from 9.9.9.9 only ipv4; allow in port 22 proto tcp"},
		{"firewall set 2 from=10.0.0.0/8 action=reject", "limit in on eth0 port 8000:8010 proto udp; reject in from 10.0.0.0/8 only ipv4; allow in port 22 proto tcp"},
		{"firewall set 2 from=fd00::/8", "limit in on eth0 port 8000:8010 proto udp; reject in from fd00::/8 only ipv6; allow in port 22 proto tcp"},
		{"firewall disable 1 2", "limit in on eth0 port 8000:8010 proto udp (off); reject in from fd00::/8 only ipv6 (off); allow in port 22 proto tcp"},
		{"firewall enable 2", "limit in on eth0 port 8000:8010 proto udp (off); reject in from fd00::/8 only ipv6; allow in port 22 proto tcp"},
		{"firewall delete 1 2", "allow in port 22 proto tcp"},
	} {
		h.ok(step.line + " --yes")
		if got := h.rules(); got != step.want {
			t.Errorf("after %s:\n%s\nwant %s", step.line, got, step.want)
		}
		h.kept()
	}
	h.ok("firewall default in=reject published=deny log=medium --yes")
	h.kept()
	if out := h.ok("firewall"); !strings.Contains(out, "in reject, out allow, forward deny, published ports deny. Log: medium") || !strings.Contains(out, "22/tcp") {
		t.Errorf("firewall = %s", out)
	}
	if code, _, stderr = h.run("", "firewall redirect 80/tcp to=8080 --yes"); code != ExitUsage {
		t.Errorf("redirect with UFW: exit %d, %s", code, stderr)
	}
	h.ok("firewall use nftables --yes")
	h.kept()
	h.ok("firewall redirect 80/tcp to=8080 --yes")
	h.kept()
	if out := h.ok("firewall"); !strings.Contains(out, "Firewall: nftables") || !strings.Contains(out, "80/tcp") || !strings.Contains(out, "8080") {
		t.Errorf("firewall = %s", out)
	}
	h.ok("firewall unredirect 1 --yes")
	h.kept()

	for _, line := range []string{
		"firewall allow", "firewall allow 22 tcp", "firewall allow port=22 color=red", "firewall allow 70000/tcp", "firewall delete 7", "firewall set 1", "firewall move 1 0", "firewall default in", "firewall default on=deny", "firewall use", "firewall unredirect 1", "firewall nothing",
	} {
		if code, _, _ := h.run("", line+" --yes"); code != ExitUsage {
			t.Errorf("%s: exit %d", line, code)
		}
	}
	h.wall.SetLog([]nodewall.Refusal{{From: "203.0.113.9", To: "10.0.0.1", Protocol: "tcp", Port: 3306, Enter: "eth0"}})
	if out := h.ok("firewall log"); !strings.Contains(out, "3306/tcp") || !strings.Contains(out, "stopped") {
		t.Errorf("log = %s", out)
	}
}

// What the program of the firewall wrote stays what it is.
func TestForeignRulesFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	c := nodewall.Config{Driver: "ufw", Logging: "low", Defaults: nodewall.Defaults{In: nodewall.Deny, Out: nodewall.Allow, Forward: nodewall.Deny, Published: nodewall.Allow}, Rules: []nodewall.Rule{{Foreign: "allow vrrp any 0.0.0.0/0 any 0.0.0.0/0 in"}}}
	h.wall.Set(c)
	if out := h.ok("firewall"); !strings.Contains(out, "rule of ufw") || !strings.Contains(out, "allow vrrp") {
		t.Errorf("firewall = %s", out)
	}
	for _, line := range []string{"firewall set 1 comment=x --yes", "firewall disable 1 --yes"} {
		if code, _, stderr := h.run("", line); code != ExitUsage || !strings.Contains(stderr, "delete") {
			t.Errorf("%s: exit %d, %s", line, code, stderr)
		}
	}
	if _, _, stderr := h.run("", "firewall use nftables --yes"); !strings.Contains(stderr, "It cannot have this rule: allow vrrp") {
		t.Errorf("use = %s", stderr)
	}
	a, _ := h.wall.Wall(nodewall.Order{Op: nodewall.OpRead})
	if a.State.Driver != "nftables" || slices.ContainsFunc(a.State.Rules, func(r nodewall.Rule) bool { return r.Foreign != "" }) {
		t.Errorf("%+v", a.State.Config)
	}
}
