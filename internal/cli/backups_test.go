package cli

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/s3/s3test"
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

func TestBucketFromTheCommandLine(t *testing.T) {
	dir := t.TempDir()
	server := s3test.New(t)
	h := newHost(t)
	h.ok("add ctr web image=nginx")
	h.ctrs.Write("web", "precious")
	keys, wrong, key := filepath.Join(dir, "s3.keys"), filepath.Join(dir, "wrong.keys"), filepath.Join(dir, "backup.key")
	for name, text := range map[string]string{keys: s3test.AccessKey + "\n" + s3test.SecretKey + "\n", wrong: "one\n"} {
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	h.ok("backup-key " + key)
	where := "endpoint=" + server.URL + " bucket=" + s3test.Name + " prefix=vf"
	for line, says := range map[string]string{
		"add destination cloud " + where + " path=/mnt/nas":      "a directory of the node",
		"add destination cloud endpoint=" + server.URL:           "bucket=",
		"add destination cloud " + where + " keys-file=" + wrong: "two lines",
		"add destination cloud " + where:                         "access key",
		"add destination cloud " + where + " limit=fast":         "invalid number",
		"add schedule x for=all to=a,b,c":                        "one destination or two",
	} {
		if code, _, stderr := h.run("", line); code != ExitUsage || !strings.Contains(stderr, says) {
			t.Errorf("vfctl %s: exit %d %s", line, code, stderr)
		}
	}
	code, out, stderr := h.run("", "add destination cloud "+where+" keys-file="+keys+" limit=1000")
	if code != ExitOK || !strings.Contains(out, "could write, read and delete") || strings.Contains(out+stderr, s3test.SecretKey) {
		t.Fatalf("add destination: exit %d %s %s", code, out, stderr)
	}
	h.ok("add destination cloud " + where + " limit=900") // with the keys that it has
	if out := h.ok("list destination -o json"); !strings.Contains(out, `"upload_limit": 900`) || strings.Contains(out, s3test.SecretKey) || strings.Contains(out, s3test.AccessKey) {
		t.Errorf("list destination = %s", out)
	}
	h.ok("add destination nas path=" + dir)
	h.ok("add schedule nightly for=all to=nas,cloud")
	if out := h.ok("list schedule"); !strings.Contains(out, "nas,cloud") {
		t.Errorf("list schedule = %s", out)
	}
	found := backupID.FindStringSubmatch(h.ok("backup web to=cloud"))
	if found == nil {
		t.Fatal("the backup has no ID")
	}
	h.ctrs.Write("web", "ruined")
	h.ok("restore " + found[1] + " --yes")
	if got := h.ctrs.Data("web"); got != "precious" {
		t.Errorf("web holds %q", got)
	}

	if code, _, stderr := run(t, "", "fetch-state", filepath.Join(dir, "x"), "path="+dir); code != ExitUsage || !strings.Contains(stderr, "--key") {
		t.Errorf("without a key: exit %d %s", code, stderr)
	}
	// The node is lost: the state comes back from the storage alone.
	fetch := "fetch-state " + filepath.Join(dir, "virtualfleet.state") + " " + where + " keys-file=" + keys + " --key " + key
	if code, _, stderr := run(t, "", strings.Fields(fetch)...); code != ExitError || !strings.Contains(stderr, "no such state") {
		t.Errorf("without a state: exit %d %s", code, stderr)
	}
	h.ok("backup-state to=cloud")
	if code, out, stderr := run(t, "", strings.Fields(fetch)...); code != ExitOK || !strings.Contains(out, "vfctl restore-state") {
		t.Fatalf("fetch-state: exit %d %s %s", code, out, stderr)
	}
	back := filepath.Join(dir, "state")
	restore := "restore-state " + filepath.Join(dir, "virtualfleet.state") + " --yes --key " + key + " --state-dir " + back
	if code, _, stderr := run(t, "", strings.Fields(restore)...); code != ExitOK {
		t.Errorf("restore-state: exit %d %s", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(back, statefile.Database)); err != nil {
		t.Error(err)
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
