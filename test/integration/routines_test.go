//go:build integration

package integration

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/cli"
	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func TestDockerRunsAScriptInAContainerOfItsOwn(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	d := newDocker(t)
	run := func(w driver.Work) (int, string, error) {
		t.Helper()
		var lines []string
		code, err := d.Work(ctx, w, func(line string) { lines = append(lines, line) })
		return code, strings.Join(lines, "\n"), err
	}
	drop := func(id string) {
		t.Helper()
		if err := d.DropWork(context.WithoutCancel(ctx), id); err != nil {
			t.Error(err)
		}
	}
	id := unique("work")
	defer drop(id)
	w := driver.Work{ID: id, Image: testImage, Script: "echo \"hello $WHO\"\nls /run/virtualfleet 2>/dev/null\necho oops >&2\nexit 3\n", Env: map[string]string{"WHO": "dora"}}
	for range 2 { // asking again gives the same lines, without running it again
		code, out, err := run(w)
		if err != nil || code != 3 || !strings.Contains(out, "hello dora") || !strings.Contains(out, "oops") {
			t.Fatalf("Work() = %d, %q, %v", code, out, err)
		}
	}
	if there, err := d.Works(ctx); err != nil || !slices.Contains(there, id) {
		t.Errorf("Works() = %v, %v", there, err)
	}
	if all, err := d.List(ctx); err != nil || slices.ContainsFunc(all, func(o instance.Observed) bool { return strings.Contains(o.Name, id) }) {
		t.Errorf("a script must not be seen as an instance: %v", err)
	}
	drop(id)
	if out := dockerCLI(t, "ps", "-aq", "--filter", "label=virtualfleet.work="+id); out != "" {
		t.Errorf("the container is still there: %s", out)
	}

	interpreter := unique("work")
	defer drop(interpreter)
	if code, out, err := run(driver.Work{ID: interpreter, Image: testImage, Script: "#!/bin/ash\necho from ash\n"}); err != nil || code != 0 || out != "from ash" {
		t.Errorf("with an interpreter: %d, %q, %v", code, out, err)
	}
	absent := unique("work")
	defer drop(absent)
	if code, out, err := run(driver.Work{ID: absent, Image: testImage, Script: "#!/usr/bin/python3\n"}); err != nil || code != 127 || !strings.Contains(out, "does not have a program") {
		t.Errorf("without its interpreter: %d, %q, %v", code, out, err)
	}
	greedy := unique("work")
	defer drop(greedy)
	if code, _, err := run(driver.Work{ID: greedy, Image: testImage, Script: "x=0123456789abcdef; while true; do x=$x$x; done"}); err == nil && code == 0 {
		t.Error("a script took all the memory that it wanted")
	}

	slow := unique("work")
	defer drop(slow)
	short, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	if _, err := d.Work(short, driver.Work{ID: slow, Image: testImage, Script: "sleep 600"}, func(string) {}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("cancelled: %v", err)
	}
}

// Everything goes through the command line, as someone would do it.
func TestRoutines(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	_, vfctl := commands(ctx, t)
	name := unique("routine")
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
	dir := t.TempDir()
	script := func(file, text string) string {
		path := filepath.Join(dir, file)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return "file=" + path
	}
	vfctl("add", "ctr", name, "image="+testImage, `cmd=sh -c "trap exit TERM; sleep 600 & wait"`)

	// It stops the instance, but cannot delete it, make another one or write a routine.
	vfctl("add", "routine", "night", script("night", `# vf-input TARGET: What to stop
# vf-secret TOKEN: Secret
echo "$VF_ROUTINE $VF_CAUSE $TOKEN"
vfctl list | grep "$TARGET"
vfctl stop "$TARGET" || exit 10
vfctl delete "$TARGET" --yes && exit 11
vfctl add ctr other image=busybox:1.37 && exit 12
vfctl run-routine night && exit 13
vfctl list secret && exit 14
ln -s /etc/passwd /run/virtualfleet/link && exit 15
echo the end
`), "role=operator", "value.TARGET="+name, "value.TOKEN=hunter2-hunter2")
	out := vfctl("run-routine", "night")
	if !strings.Contains(out, "night demand ") || !strings.Contains(out, "the end") || strings.Contains(out, "hunter2") {
		t.Errorf("run-routine = %s", out)
	}
	if state := dockerCLI(t, "inspect", "-f", "{{.State.Status}}", name); state != "exited" {
		t.Errorf("the instance is %s", state)
	}
	if out := vfctl("audit"); !strings.Contains(out, "night") {
		t.Errorf("the audit does not name the routine: %s", out)
	}
	vfctl("set", "routine", "night", script("reader", "vfctl list >/dev/null && echo it reads\nvfctl start "+name+" && exit 11\nexit 0\n"), "role=viewer")
	if out := vfctl("run-routine", "night"); !strings.Contains(out, "it reads") {
		t.Errorf("as a viewer: %s", out)
	}

	// Inside an instance, there is no vfctl.
	vfctl("start", name)
	vfctl("add", "routine", "inside", script("inside", "hostname\ncommand -v vfctl\nls /run/virtualfleet\necho done here\n"), "in="+name)
	if out := vfctl("run-routine", "inside"); !strings.Contains(out, "done here") || strings.Contains(out, "bin/vfctl") || strings.Contains(out, "virtualfleet.sock") {
		t.Errorf("inside: %s", out)
	}

	noWorkLeft(ctx, t)
	vfctl("delete", name, "--yes")
}

// noWorkLeft waits for the containers of the scripts to go: they do right after their end.
func noWorkLeft(ctx context.Context, t *testing.T) {
	t.Helper()
	left := ""
	for range 40 {
		if left = dockerCLI(t, "ps", "-aq", "--filter", "label=virtualfleet.work"); left == "" || ctx.Err() != nil {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if left != "" {
		t.Errorf("containers are left: %s", left)
	}
}

func TestRoutineRestart(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	dir := t.TempDir()
	file := filepath.Join(dir, "script")
	if err := os.WriteFile(file, []byte("echo before\nsleep 6\nvfctl list >/dev/null && echo after\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	vfctl := func(args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if code := cli.Execute(ctx, append([]string{"--socket", filepath.Join(dir, "a.sock")}, args...), strings.NewReader(""), &out, &out); code != cli.ExitOK {
			t.Fatalf("vfctl %s exited with %d: %s", strings.Join(args, " "), code, out.String())
		}
		return out.String()
	}
	_, stop := serve(t, dir)
	vfctl("add", "routine", "long", "file="+file, "role=viewer")
	vfctl("run-routine", "long", "--no-wait")
	for dockerCLI(t, "ps", "-q", "--filter", "label=virtualfleet.work") == "" {
		if ctx.Err() != nil {
			t.Fatal("the script never started")
		}
		time.Sleep(100 * time.Millisecond)
	}
	stop()
	serve(t, dir)
	// It follows the script, whose door is open again.
	if out := vfctl("routine-log", "long"); strings.Count(out, "after") != 1 || !strings.Contains(out, "=> done") {
		t.Errorf("log = %s", out)
	}
	noWorkLeft(ctx, t)
}
