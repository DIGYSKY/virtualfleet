package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStats(t *testing.T) {
	h := newHost(t)
	if out := h.ok("stats"); !strings.Contains(out, "are not shared") || !strings.Contains(out, `"vms": "0"`) || !strings.Contains(out, "vfctl stats on") {
		t.Errorf("stats: %s", out)
	}
	if out := h.ok("stats on"); !strings.Contains(out, "You agreed") || !strings.Contains(out, "built by hand") {
		t.Errorf("stats on: %s", out)
	}
	if out := h.ok("stats show -o json"); !strings.Contains(out, `"statistics": "on"`) || !strings.Contains(out, `"errors": false`) {
		t.Errorf("json: %s", out)
	}
	if out := h.ok("stats off"); !strings.Contains(out, "are not shared") {
		t.Errorf("stats off: %s", out)
	}
	if code, _, _ := h.run("", "stats maybe"); code != ExitUsage {
		t.Errorf("stats maybe: exit code %d", code)
	}
	if len(*h.reports) != 0 {
		t.Errorf("a version built by hand sent %q", *h.reports)
	}
}

func TestReport(t *testing.T) {
	h := newHost(t)
	file := filepath.Join(t.TempDir(), "problem.txt")
	if out := h.ok("report " + file); !strings.Contains(out, "Nothing has left") {
		t.Errorf("report: %s", out)
	}
	data, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(data), "cannot reach <domain>") {
		t.Fatalf("the draft: %s %v", data, err)
	}
	if code, _, _ := h.run("", "report "+file); code == ExitOK {
		t.Error("a report that someone completed was replaced")
	}
	if code, _, stderr := h.run("y\n", "report --send="+file); code == ExitOK || !strings.Contains(stderr, "what happened") {
		t.Errorf("an empty report: %d %s", code, stderr)
	}
	text := strings.Replace(string(data), reportAsk, "The restore of a VM never ends.", 1)
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := h.run("n\n", "report --send="+file); code == ExitOK || !strings.Contains(stderr, "never ends") || len(*h.reports) != 0 {
		t.Errorf("a refusal: %d %s %q", code, stderr, *h.reports)
	}
	if code, out, stderr := h.run("y\n", "report --email=dora@example.org --send="+file); code != ExitOK || !strings.Contains(out, "received") {
		t.Errorf("send: %d %s %s", code, out, stderr)
	}
	if got := *h.reports; len(got) != 1 || !strings.HasPrefix(got[0], "/api/rapports ") || !strings.Contains(got[0], `"message":"The restore of a VM never ends."`) || !strings.Contains(got[0], "dora@example.org") {
		t.Errorf("the site got %q", got)
	}
	for _, line := range []string{"report", "report --automatic=maybe", "report --email=a@b.fr " + file, "report --automatic=on " + file} {
		if code, _, _ := h.run("", line); code != ExitUsage {
			t.Errorf("%s: exit code %d", line, code)
		}
	}
	if out := h.ok("report --automatic=on"); !strings.Contains(out, "nil-pointer") {
		t.Errorf("automatic: %s", out)
	}
	if out := h.ok("report --automatic=off"); !strings.Contains(out, "not sent") {
		t.Errorf("automatic off: %s", out)
	}
}
