package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/driver/drivertest"
)

func TestRoutinesFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	h.ctrs.OnCommand(func(ctx context.Context, c drivertest.Command) (int, error) {
		switch {
		case c.Env["FAIL"] == "yes":
			c.Say("no room")
			return 7, nil
		case c.Env["WAIT"] == "yes":
			<-ctx.Done()
			return 0, ctx.Err()
		}
		c.Say("with " + c.Env["TOKEN"] + " in " + c.In)
		return 0, nil
	})
	dir := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	file := write("tidy.sh", "# vf-input FAIL=no\n# vf-input WAIT=no\n# vf-secret TOKEN: Opens it\necho")
	token := write("token", "hunter2\n")
	if out := h.ok("add routine tidy about=Tidies file=" + file + " value-file.TOKEN=" + token + " at=03:00 days=sun,mon on=alert-opened,backup-failed alerts=stopped only=web"); out !=
		"tidy runs at 03:00 sun,mon and on alert-opened,backup-failed (stopped) of web, in a container of its own, made of debian:stable-slim\n" {
		t.Errorf("add = %s", out)
	}
	if out := h.ok("run-routine tidy"); !strings.Contains(out, "with ") || strings.Contains(out, "hunter2") || !strings.Contains(out, "=> done") {
		t.Errorf("run = %s", out)
	}
	h.ok("add ctr web image=nginx")
	if out := h.ok("set routine tidy in=web value.FAIL=yes every=6h days=all on=none alerts=none only=none"); out != "tidy runs every 6h from 03:00, in web\n" {
		t.Errorf("set = %s", out)
	}
	if code, out, stderr := h.run("", "run-routine tidy"); code != ExitError || !strings.Contains(out, "no room") || !strings.Contains(stderr, "the execution 2 of tidy is failed") {
		t.Errorf("run: exit %d %s %s", code, out, stderr)
	}
	if out := h.ok("status routine tidy"); !strings.Contains(out, "TOKEN=(secret)") || !strings.Contains(out, "FAIL=yes") || !strings.Contains(out, "failed") ||
		!strings.Contains(out, "succeeded") || !strings.Contains(out, "Tidies") || !strings.HasSuffix(out, "echo\n") {
		t.Errorf("status = %s", out)
	}
	if out := h.ok("routine-log tidy 1"); !strings.Contains(out, "=> done") {
		t.Errorf("log = %s", out)
	}
	h.ok("set routine tidy value.FAIL=no value.WAIT=yes paused=yes at=none every=none in=none role=viewer")
	if out := h.ok("list routine"); !strings.Contains(out, "on demand") || !strings.Contains(out, "paused") || !strings.Contains(out, "failed") {
		t.Errorf("list = %s", out)
	}
	h.ok("set routine tidy role=none") // the tests have no door
	h.ok("run-routine tidy --no-wait")
	h.ok("cancel-routine tidy")
	if code, _, stderr := h.run("", "routine-log tidy"); code != ExitError || !strings.Contains(stderr, "is canceled") {
		t.Errorf("log: exit %d %s", code, stderr)
	}
	for line, want := range map[string]string{
		"add routine x":                                            "file=",
		"add routine x file=" + file:                               "a value for TOKEN",
		"add routine x file=" + file + " on=rain":                  "unknown event",
		"add routine x file=" + file + " every=10s":                "minutes or hours",
		"add routine x file=" + file + " days=sun":                 "goes with at=",
		"add routine x file=" + file + " days=x":                   "unknown day",
		"add routine x file=" + file + " role=admin value.TOKEN=a": "nothing more",
		"add routine x file=" + file + " --dry-run":                "has no plan",
		"set routine none paused=yes":                              "none",
		"set routine tidy in=other":                                "other",
		"routine-log tidy x":                                       "not the number",
		"routine-log tidy 99":                                      "99",
		"run-routine none":                                         "none",
	} {
		if code, _, stderr := h.run("", line); code == ExitOK || !strings.Contains(stderr, want) {
			t.Errorf("%s: exit %d %s", line, code, stderr)
		}
	}
	if out := h.ok("delete routine tidy --yes"); out != "tidy deleted\n" {
		t.Errorf("delete = %s", out)
	}
}
