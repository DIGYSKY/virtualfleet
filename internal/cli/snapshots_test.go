package cli

import (
	"strings"
	"testing"
)

func TestSnapshotsFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	h.ok("add vm web image=debian-13")
	h.vms.Write("web", "good")
	code, out, stderr := h.run("", "snapshot web name=before")
	if code != ExitOK || out != "web kept as it is in a snapshot\n" || !strings.Contains(stderr, "vfctl revert web/before") {
		t.Errorf("snapshot: exit %d %s %s", code, out, stderr)
	}
	h.vms.Write("web", "ruined")
	if out := h.ok("list snapshot"); !strings.Contains(out, "web/before *") || !strings.Contains(out, "as after a power cut") {
		t.Errorf("list snapshot = %s", out)
	}
	if out := h.ok("revert web/before --dry-run"); !strings.Contains(out, "keep what it holds now") || !strings.Contains(out, "web would stop") {
		t.Errorf("plan = %s", out)
	}
	if code, _, _ := h.run("n\n", "revert web/before"); code != ExitError || h.vms.Data("web") != "ruined" {
		t.Errorf("reply n: exit %d", code)
	}
	if out := h.ok("revert web/before --yes"); out != "web is back to its snapshot\n" || h.vms.Data("web") != "good" {
		t.Errorf("revert = %s", out)
	}
	if code, _, stderr := h.run("", "delete snapshot web/before --yes"); code != ExitUsage || !strings.Contains(stderr, "delete them first (before-") {
		t.Errorf("a snapshot that others need: exit %d %s", code, stderr)
	}
	h.ok("revert web/before safety=no --yes")
	for command, want := range map[string]string{
		"revert before --yes":          "with its VM",
		"delete snapshot before --yes": "with its VM",
		"revert web/before safety=x":   "yes or no",
		"snapshot web memory=yes":      "memory",
	} {
		if code, _, stderr := h.run("", command); code != ExitUsage || !strings.Contains(stderr, want) {
			t.Errorf("%s: exit %d %s", command, code, stderr)
		}
	}
	if code, _, _ := h.run("", "revert web/other --yes"); code != ExitNotFound {
		t.Errorf("a snapshot that does not exist: exit %d", code)
	}
}
