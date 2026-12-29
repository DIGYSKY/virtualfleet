package cli

import (
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/nodebridge"
)

func TestBridgesFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	if out := h.ok("add bridge enp3s0 --dry-run"); !strings.Contains(out, "put enp3s0 in a new bridge, vfbr0") || !strings.Contains(out, "after 2 minutes") {
		t.Errorf("dry run = %s", out)
	}
	if code, _, _ := h.run("n\n", "add bridge enp3s0"); code != ExitError {
		t.Errorf("no at once: exit %d", code)
	}
	if code, out, stderr := h.run("y\nn\n", "add bridge enp3s0"); code != ExitOK || !strings.Contains(out, "as it was") || !strings.Contains(stderr, "Keep this change?") {
		t.Errorf("no at the end: exit %d %s %s", code, out, stderr)
	}
	if code, out, stderr := h.run("y\ny\n", "add bridge enp3s0"); code != ExitOK || !strings.HasPrefix(out, "vfbr0 holds enp3s0") {
		t.Errorf("exit %d %s %s", code, out, stderr)
	}
	if out := h.ok("list bridge"); !strings.Contains(out, "systemd-networkd") {
		t.Errorf("list = %s", out)
	}
	if code, _, stderr := h.run("", "keep-bridge"); code != ExitError || !strings.Contains(stderr, "no change of the network waits") {
		t.Errorf("nothing to keep: exit %d %s", code, stderr)
	}
	// --yes starts the change, and does not keep it.
	if code, _, stderr := h.run("", "delete bridge vfbr0 --yes"); code != ExitOK || !strings.Contains(stderr, "vfctl keep-bridge") {
		t.Errorf("exit %d %s", code, stderr)
	}
	if code, out, stderr := h.run("", "list bridge"); code != ExitOK || !strings.Contains(out, "vfbr0") || !strings.Contains(stderr, "undone in") {
		t.Errorf("exit %d %s %s", code, out, stderr)
	}
	h.ok("undo-bridge")
	h.ok("delete bridge vfbr0 --yes")
	if out := h.ok("keep-bridge"); out != "vfbr0 deleted\n" {
		t.Errorf("keep = %s", out)
	}
}

func TestABridgeThatDoesNotWork(t *testing.T) {
	h := newHost(t)
	h.network.Set(nodebridge.State{Trial: &nodebridge.Trial{Action: nodebridge.Create, Bridge: "vfbr0", Card: "enp3s0", Phase: nodebridge.Undone, Reason: "the router no longer answers"}})
	if code, _, stderr := h.run("", "keep-bridge"); code != ExitError || !strings.Contains(stderr, "undone, the router no longer answers") {
		t.Errorf("exit %d %s", code, stderr)
	}
	h.network.Fail(instance.Errorf(instance.CodeInvalid, "enp3s0 is in use by a VLAN"))
	if code, _, stderr := h.run("", "add bridge enp3s0 --yes"); code == ExitOK || !strings.Contains(stderr, "in use by a VLAN") {
		t.Errorf("exit %d %s", code, stderr)
	}
}

func TestABridgeBehindAFirewall(t *testing.T) {
	h := newHost(t)
	h.firewall.Others("iifname \"enp3s0\" drop\n")
	if code, _, stderr := h.run("", "add bridge enp3s0 --yes"); code == ExitOK || !strings.Contains(stderr, "firewall=ignore") {
		t.Errorf("exit %d %s", code, stderr)
	}
	if code, _, stderr := h.run("y\nn\n", "add bridge enp3s0"); code != ExitOK || !strings.Contains(stderr, "Warning: the firewall") {
		t.Errorf("exit %d %s", code, stderr)
	}
	h.ok("add bridge enp3s0 firewall=ignore --yes")
}
