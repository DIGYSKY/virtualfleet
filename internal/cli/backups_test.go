package cli

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/statefile"
)

var backupID = regexp.MustCompile(`backup ([0-9a-f]{8}),`)

func TestBackupsFromTheCommandLine(t *testing.T) {
	dir := t.TempDir() // before the host: it goes once nothing writes in it any more
	h := newHost(t)
	h.ok("add ctr web image=nginx")
	h.ctrs.Write("web", "precious")
	if code, _, stderr := h.run("", "backup web"); code != ExitUsage || !strings.Contains(stderr, "add one first") {
		t.Errorf("without a destination: exit %d %s", code, stderr)
	}
	code, out, stderr := h.run("", "add destination nas path="+dir)
	if code != ExitOK || !strings.Contains(out, "can now go to nas") || !strings.Contains(stderr, "vfctl backup-key") {
		t.Errorf("add destination: exit %d %s %s", code, out, stderr)
	}
	key := filepath.Join(dir, "the.key")
	h.ok("backup-key " + key)
	if text, err := os.ReadFile(key); err != nil || !strings.HasPrefix(string(text), "AGE-SECRET-KEY-PQ-1") {
		t.Errorf("key = %v", err)
	}
	if code, _, _ := h.run("", "backup-key "+key); code == ExitOK {
		t.Error("a file was overwritten")
	}

	found := backupID.FindStringSubmatch(h.ok("backup web mode=stop"))
	if found == nil {
		t.Fatal("the backup has no ID")
	}
	id := found[1]
	if out := h.ok("list backup"); !strings.Contains(out, id) || !strings.Contains(out, "clean") || !strings.Contains(out, "manual") {
		t.Errorf("list backup = %s", out)
	}
	if out := h.ok("verify " + id); !strings.Contains(out, "is right") {
		t.Errorf("verify = %s", out)
	}
	h.ctrs.Write("web", "ruined")
	if out := h.ok("restore " + id + " --dry-run"); !strings.Contains(out, "save what it holds now") || !strings.Contains(out, "web would stop") {
		t.Errorf("plan = %s", out)
	}
	if code, _, _ := h.run("n\n", "restore "+id); code != ExitError || h.ctrs.Data("web") != "ruined" {
		t.Errorf("reply n: exit %d", code)
	}
	if out := h.ok("restore " + id + " --yes"); out != "web restored\n" || h.ctrs.Data("web") != "precious" {
		t.Errorf("restore = %s", out)
	}
	if out := h.ok("restore " + id + " as=web2 --yes"); out != "web2 created and started\n" || h.ctrs.Data("web2") != "precious" {
		t.Errorf("restore beside = %s", out)
	}
	h.ok("delete backup " + id + " --yes")
	if code, _, _ := h.run("", "restore "+id+" --yes"); code != ExitNotFound {
		t.Errorf("a deleted backup: exit %d", code)
	}

	h.ctrs.Fail(instance.Backup, errors.New("no luck"))
	if code, _, stderr := h.run("", "backup web"); code != ExitError || !strings.Contains(stderr, "no luck") {
		t.Errorf("failure: exit %d %s", code, stderr)
	}
}

func TestSchedulesFromTheCommandLine(t *testing.T) {
	dir := t.TempDir()
	h := newHost(t)
	h.ok("add ctr web image=nginx")
	h.ok("add ctr cache image=redis")
	h.ok("add destination nas path=" + dir)
	if out := h.ok("add schedule nightly for=all except=cache state=yes at=03:30 days=sat,sun keep=7,30d"); !strings.Contains(out, "03:30:00") {
		t.Errorf("add = %s", out)
	}
	if out := h.ok("list schedule"); !strings.Contains(out, "all,state but cache") || !strings.Contains(out, "03:30 sun,sat") && !strings.Contains(out, "03:30 sat,sun") || !strings.Contains(out, "7,30d") {
		t.Errorf("list = %s", out)
	}
	h.ok("run-schedule nightly")
	if out := h.ok("list destination"); !strings.Contains(out, "nightly") || !strings.Contains(out, "ready") {
		t.Errorf("list destination = %s", out)
	}
	if code, _, stderr := h.run("", "delete destination nas --yes"); code != ExitError || !strings.Contains(stderr, "nightly") {
		t.Errorf("used: exit %d %s", code, stderr)
	}
	h.ok("delete schedule nightly --yes")
	for line, says := range map[string]string{
		"add schedule x":                      "for= is missing",
		"add schedule x for=web at=25:00":     "time",
		"add schedule x for=web days=someday": "someday",
		"add schedule x for=web keep=0":       "invalid number",
		"add schedule x for=web state=maybe":  "yes or no",
		"add destination x":                   "path= is missing",
		"add destination x path=here":         "whole path",
		"backup web mode=fast":                "unknown mode",
	} {
		if code, _, stderr := h.run("", line); code != ExitUsage || !strings.Contains(stderr, says) {
			t.Errorf("vfctl %s: exit %d %s", line, code, stderr)
		}
	}
}

func TestStateFromTheCommandLine(t *testing.T) {
	dir := t.TempDir()
	h := newHost(t)
	h.ok("add ctr web image=nginx")
	file, key, back := filepath.Join(dir, "virtualfleet.state"), filepath.Join(dir, "key"), filepath.Join(dir, "state")
	if out := h.ok("backup-state " + file); !strings.Contains(out, file) {
		t.Errorf("backup-state = %s", out)
	}
	if code, _, stderr := h.run("", "backup-state "+file); code != ExitError || !strings.Contains(stderr, "exists") {
		t.Errorf("again: exit %d %s", code, stderr)
	}
	h.ok("backup-key " + key)
	command := "restore-state " + file + " --key " + key + " --state-dir " + back
	if code, _, stderr := run(t, "", "restore-state", file); code != ExitUsage || !strings.Contains(stderr, "--key") {
		t.Errorf("without a key: exit %d %s", code, stderr)
	}
	if code, _, _ := run(t, "n\n", strings.Fields(command)...); code != ExitError {
		t.Errorf("reply n: exit %d", code)
	}
	if code, out, stderr := run(t, "", strings.Fields(command+" --yes")...); code != ExitOK || !strings.Contains(out, "start the server") || strings.Contains(out, "what was there") {
		t.Errorf("restore-state: exit %d %s %s", code, out, stderr)
	}
	for _, name := range append(statefile.Names(), "backup.key") {
		if _, err := os.Stat(filepath.Join(back, name)); err != nil {
			t.Error(err)
		}
	}
}
