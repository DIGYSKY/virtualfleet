package cli

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func TestAdoptFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	h.ctrs.Put(instance.Observed{EngineID: "v", Name: "vpn_1", State: instance.Running})
	h.ctrs.Put(instance.Observed{EngineID: "m", Name: "media", State: instance.Running, NetworkOf: "v"})
	if out := h.ok("adopt"); out != "No adoption yet\n" {
		t.Errorf("no adoption = %s", out)
	}
	if code, out, stderr := h.run("", "adopt media"); code != ExitError || !strings.Contains(out, "vpn_1") || !strings.Contains(stderr, "cannot start yet") {
		t.Errorf("alone: exit %d %s %s", code, out, stderr)
	}
	h.ok("add group home")
	out := h.ok("adopt media vpn_1:tunnel group=home")
	if !strings.Contains(out, "Nothing was changed") || strings.Index(out, "called tunnel") > strings.Index(out, "on the network of tunnel") {
		t.Errorf("plan = %s", out)
	}

	h.ctrs.Fail(instance.Adopt, errors.New("no answer"))
	code, _, stderr := h.run("", "adopt media ctr/vpn_1:tunnel group=home --apply")
	found := regexp.MustCompile(`--undo (\S+)`).FindStringSubmatch(stderr)
	if code != ExitError || found == nil || !strings.Contains(stderr, "no answer") {
		t.Fatalf("failure: exit %d %s", code, stderr)
	}
	if out := h.ok("adopt --undo " + found[1]); !strings.Contains(out, "back as it was") {
		t.Errorf("undo = %s", out)
	}
	h.ctrs.Fail(instance.Adopt, nil)
	if out := h.ok("adopt media vpn_1:tunnel group=home --apply"); !strings.Contains(out, "VirtualFleet now manages 2 more instances, in the group home") {
		t.Errorf("apply = %s", out)
	}
	if out := h.ok("list"); !strings.Contains(out, "tunnel") || strings.Contains(out, "vpn_1") {
		t.Errorf("list = %s", out)
	}
	if out := h.ok("adopt"); !strings.Contains(out, "undone") || !strings.Contains(out, "done") {
		t.Errorf("adoptions = %s", out)
	}
	for _, wrong := range []string{"adopt x: --apply", "adopt group=a", "adopt pod/x", "adopt --apply", "adopt x --undo 1"} {
		if code, _, _ := h.run("", wrong); code != ExitUsage {
			t.Errorf("%s: exit %d", wrong, code)
		}
	}
}
