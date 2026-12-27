package cli

import (
	"strings"
	"testing"
)

func TestGroupsFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	h.ok("add group lab desc=tries max-mem=1G max-instances=3")
	h.ok("add ctr web image=x mem=512M group=lab")
	if out := h.ok("list group"); !strings.Contains(out, "1/3") || !strings.Contains(out, "512M/1G") || !strings.Contains(out, "tries") || !strings.Contains(out, "shared") {
		t.Errorf("list = %s", out)
	}
	if code, _, stderr := h.run("", "add ctr big image=x mem=2G group=lab"); code != ExitError || !strings.Contains(stderr, "quota of memory") {
		t.Errorf("quota: exit %d %s", code, stderr)
	}
	if out := h.ok("set group lab isolated=on --dry-run"); !strings.Contains(out, "move web to the network group-lab") || !strings.Contains(out, "web would stop") {
		t.Errorf("plan = %s", out)
	}
	if code, _, stderr := h.run("n\n", "set group lab isolated=on"); code == 0 || !strings.Contains(stderr, "move web") {
		t.Errorf("no agreement: exit %d %s", code, stderr)
	}
	if out := h.ok("set group lab isolated=on max-mem=none desc= --yes"); !strings.Contains(out, "group lab changed\nweb changed\n") {
		t.Errorf("set = %s", out)
	}
	if out := h.ok("list group"); !strings.Contains(out, "isolated") || strings.Contains(out, "/1G") || strings.Contains(out, "tries") {
		t.Errorf("list = %s", out)
	}
	for line, want := range map[string]string{
		"delete group lab --yes": "still has 1 instances", "add group lab": "already taken", "set group lab isolated=maybe": "on or off",
		"set group lab max-vcpu=many": "max-vcpu", "set group gone pool=none": "gone", "add group x --dry-run": "no plan",
	} {
		if code, _, stderr := h.run("", line); code == 0 || !strings.Contains(stderr, want) {
			t.Errorf("%s: exit %d %s", line, code, stderr)
		}
	}
	h.ok("delete web --yes")
	if out := h.ok("delete group lab --yes"); !strings.Contains(out, "lab deleted") {
		t.Errorf("delete = %s", out)
	}
}

func TestGroupActionsFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	h.ok("add group lab isolated=on")
	h.ok("add ctr lab-db image=x group=lab")
	h.ok("add ctr web image=x group=lab after=lab-db delay=1s")
	if code, _, stderr := h.run("n\n", "stop group lab"); code == 0 || !strings.Contains(stderr, "stop container web") {
		t.Errorf("no agreement: exit %d %s", code, stderr)
	}
	if out := h.ok("stop group lab --timeout 1s --yes"); !strings.Contains(out, "web stopped\nlab-db stopped\n") {
		t.Errorf("stop = %s", out)
	}
	if out := h.ok("stop group lab --yes"); !strings.Contains(out, "nothing to stop") {
		t.Errorf("stop = %s", out)
	}
	if out := h.ok("clone group lab essai --dry-run"); !strings.Contains(out, "create the group essai") || !strings.Contains(out, "copy container web to essai-web") {
		t.Errorf("plan = %s", out)
	}
	if out := h.ok("clone group lab essai"); !strings.Contains(out, "essai-db copied and started\nessai-web copied and started\n") {
		t.Errorf("clone = %s", out)
	}
	if out := h.ok("start group lab --dry-run"); !strings.Contains(out, "start container web, 1s after lab-db") {
		t.Errorf("plan = %s", out)
	}
	if out := h.ok("start group lab"); !strings.Contains(out, "lab-db started\nweb started\n") {
		t.Errorf("start = %s", out)
	}
	if out := h.ok("restart group lab --yes"); !strings.Contains(out, "lab-db restarted\nweb restarted\n") {
		t.Errorf("restart = %s", out)
	}
	if code, _, stderr := h.run("", "set lab-db after=web"); code == 0 || !strings.Contains(stderr, "nothing could start first") {
		t.Errorf("loop: exit %d %s", code, stderr)
	}
	if code, _, stderr := h.run("", "start group gone"); code == 0 || !strings.Contains(stderr, "gone") {
		t.Errorf("no group: exit %d %s", code, stderr)
	}
}
