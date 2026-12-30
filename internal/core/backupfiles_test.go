package core

import (
	"bytes"
	"io"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/driver/drivertest"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func TestOneFileOfABackup(t *testing.T) {
	n := newNode(t)
	n.destinationAt("nas")
	n.wait(n.Create(t.Context(), CreateRequest{Name: "web", Kind: instance.Container, Spec: instance.Spec{Image: "nginx", Mounts: []instance.Mount{{Source: "data", Target: "/data"}}}}))
	n.ctrs.Write("web", drivertest.Volume(map[string]string{"notes.txt": "precious", "docs/": "", "docs/a": "a"}))
	b := n.backup("web")

	files, err := n.BackupFiles(t.Context(), b.ID, "/data", false)
	if err != nil || files.State != agent.ListReady || files.Total != 2 || files.Items[1].Path != "/data/notes.txt" {
		t.Fatalf("files = %+v %v", files, err)
	}
	var out bytes.Buffer
	if err := n.ReadBackupFiles(t.Context(), b.ID, "/data/notes.txt", func(b Backup, name string, size int64) io.Writer {
		if b.Instance != "web" || name != "notes.txt" || size != 8 {
			t.Errorf("%s of %s, %d", name, b.Instance, size)
		}
		return &out
	}); err != nil || out.String() != "precious" {
		t.Errorf("it holds %q %v", out.String(), err)
	}

	now := map[string]string{"notes.txt": "ruined", "new.txt": "new"}
	n.ctrs.Write("web", drivertest.Volume(now))
	before := n.get("web")
	req := RestoreRequest{ID: b.ID, File: "/data/notes.txt"}
	plan, err := n.PlanRestoreBackup(t.Context(), req)
	if text := strings.Join(plan.Actions, "\n"); err != nil || len(plan.Interrupts) > 0 || !strings.Contains(text, "save what it holds now") || !strings.Contains(text, "put /data/notes.txt back in web") {
		t.Fatalf("plan = %+v %v", plan, err)
	}
	if !slices.ContainsFunc(plan.Warnings, func(w string) bool { return strings.Contains(w, "keeps running") }) {
		t.Errorf("warnings = %q", plan.Warnings)
	}
	n.wait(n.RestoreBackup(t.Context(), req))
	now["notes.txt"] = "precious"
	if got := n.ctrs.Held("web"); !maps.Equal(got, now) {
		t.Errorf("web holds %q", got)
	}
	if after := n.get("web"); after.State != instance.Running || !reflect.DeepEqual(after.Spec, before.Spec) {
		t.Errorf("web has changed: %s, %+v", after.State, after.Spec)
	}
	saved := slices.IndexFunc(n.backups(), func(b Backup) bool { return b.Reason == store.SafetyBackup })
	if saved < 0 || n.backups()[saved].Consistency == "clean" {
		t.Errorf("what was there was not saved, or the instance was stopped: %+v", n.backups())
	}

	n.sets("web", func(s *instance.Spec) { s.Protected = true })
	for _, c := range []struct {
		req  RestoreRequest
		code instance.Code
		text string
	}{
		{RestoreRequest{File: "/data/nothing"}, instance.CodeNotFound, "nothing at"},
		{RestoreRequest{File: "/etc/passwd"}, instance.CodeNotFound, "nothing at"},
		{RestoreRequest{File: "/data/docs", As: "new"}, instance.CodeInvalid, "back where it was"},
		{RestoreRequest{File: "/data/docs", Export: true}, instance.CodeInvalid, "back where it was"},
		{RestoreRequest{File: "/data/docs", NoSafety: true}, instance.CodeProtected, ""},
	} {
		c.req.ID = b.ID
		_, err := n.RestoreBackup(t.Context(), c.req)
		n.refuses(c.code, c.text, err)
	}
	n.sets("web", func(s *instance.Spec) { s.Protected = false })

	// The instance may be gone, and its files are still there.
	n.act(instance.Delete, "web")
	_, err = n.RestoreBackup(t.Context(), req)
	n.refuses(instance.CodeInvalid, "download the file", err)
	if _, err := n.BackupFiles(t.Context(), b.ID, "/", false); err != nil {
		t.Error(err)
	}
}
