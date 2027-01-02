package cli

import (
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/nodeguard"
)

func TestSecurityFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	h.guard.SetExposure(nodeguard.State{
		Firewall: nodeguard.Firewall{Manager: nodeguard.UFW, V4: nodeguard.Closed, V6: nodeguard.Open},
		Ports: []nodeguard.Port{
			{Protocol: "tcp", Port: 5432, Addresses: []string{"0.0.0.0", "::"}, Program: "postgres", Unit: "postgresql@17-main.service", Zone: nodeguard.Internet},
			{Protocol: "tcp", Port: 9100, Addresses: []string{"0.0.0.0"}, Program: "node_exporter", Zone: nodeguard.Node, Filtered: true},
			{Protocol: "udp", Port: 53, Addresses: []string{"127.0.0.53"}, Program: "systemd-resolved", Zone: nodeguard.Node},
		},
	}, nil)
	out := h.ok("security")
	for _, want := range []string{
		"the database PostgreSQL of postgres can be reached from the Internet, on 5432/tcp", "Make it listen on 127.0.0.1", "postgres (postgresql@17-main.service)",
		"the node (filtered)", "1 more only answer to the node", "ufw refuses what no rule allows in IPv4, lets everything in in IPv6", "a router or a provider",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is missing from:\n%s", want, out)
		}
	}
	if strings.Contains(out, "systemd-resolved") || !strings.Contains(h.ok("security --all"), "systemd-resolved") {
		t.Errorf("security = %s", out)
	}
	id := strings.Fields(out)[1]
	if code, _, stderr := h.run("", "accept-risk "+id); code != ExitUsage {
		t.Errorf("without a reason: exit %d %s", code, stderr)
	}
	if out := h.ok("accept-risk " + id + " reason=lab"); !strings.HasPrefix(out, "Accepted: the database PostgreSQL") {
		t.Errorf("accept = %s", out)
	}
	if out := h.ok("security"); !strings.HasPrefix(out, "Nothing to correct.\n\nAccepted:\n  "+id) || !strings.Contains(out, ": lab") {
		t.Errorf("security = %s", out)
	}
	if out := h.ok("reopen-risk " + id); !strings.HasPrefix(out, "To correct again: ") {
		t.Errorf("reopen = %s", out)
	}
	if out := h.ok("settings security-alert=off"); !strings.Contains(out, "security-alert") {
		t.Errorf("settings = %s", out)
	}
}
