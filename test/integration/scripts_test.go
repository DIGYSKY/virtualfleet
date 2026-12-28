//go:build integration

package integration

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
)

// The second script fails the first time that it runs in the VM.
func TestScriptsOfANewVM(t *testing.T) {
	together(t, needs{minutes: 1, memory: 1024})
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Minute)
	defer cancel()
	c, vfctl := commands(ctx, t)
	name := unique("scripts")
	dropVM(t, name)
	dir := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	vfctl("add", "script", "first", "file="+write("first", "# vf-input WHO: Who\n# vf-secret TOKEN: Secret\necho \"$(id -un) greets $WHO in $VF_VM with $TOKEN\"\n"))
	vfctl("add", "script", "second", "file="+write("second", "#!/bin/sh\nif ! [ -e /root/again ]; then touch /root/again; echo not yet; exit 3; fi\necho at last\n"))
	vfctl("add", "script", "third", "file="+write("third", "[ -e /root/again ] && echo the end\n"))
	vfctl("add", "vm", name, "image=debian-13", "mem=1G", "disk=4G", "script=first", "script=second", "script=third",
		"value.WHO=dora", "value-file.TOKEN="+write("token", "hunter2-hunter2"))

	statuses := func() string {
		resp, err := c.GetInstanceWithResponse(ctx, name, &apiv1.GetInstanceParams{})
		if err != nil || resp.JSON200 == nil {
			t.Fatalf("instance: %v", err)
		}
		var out []string
		for _, r := range resp.JSON200.Scripts {
			out = append(out, string(r.Status))
		}
		return strings.Join(out, " ")
	}
	for statuses() != "succeeded failed skipped" {
		select {
		case <-ctx.Done():
			t.Fatalf("the scripts are %s", statuses())
		case <-time.After(time.Second):
		}
	}
	if out := vfctl("script-log", name, "first"); !strings.Contains(out, "root greets dora in "+name+" with ") || strings.Contains(out, "hunter2") {
		t.Errorf("log = %s", out)
	}
	if out := vfctl("retry-scripts", name); !strings.Contains(out, "at last") || !strings.Contains(out, "the end") || strings.Contains(out, "dora") {
		t.Errorf("retry = %s", out)
	}
	if got := statuses(); got != "succeeded succeeded succeeded" {
		t.Errorf("the scripts are %s", got)
	}
	vfctl("delete", name, "--yes")
}
