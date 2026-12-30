//go:build integration

package core

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/porttest"
)

// Files come back in a container that runs, with their owner and their rights, and what is
// around them does not change.
func TestFilesOnRealDocker(t *testing.T) {
	porttest.HTTPS(t)
	y := newYard(t)
	y.destinationAt("nas")
	name := y.project + "-files"
	y.done(y.Create(t.Context(), CreateRequest{Name: name, Kind: instance.Container, Spec: instance.Spec{
		Image: "alpine:3.22", Command: []string{"sleep", "3600"}, Health: &instance.HealthCheck{Command: "true", Interval: 60},
		Mounts: []instance.Mount{{Source: name + "-a", Target: "/data"}, {Source: name + "-b", Target: "/data/under"}},
	}}))
	sh := func(script string) string { return y.in(name, script) }
	sh(`cd /data; mkdir -p docs/deep; echo one > docs/deep/a.txt; echo two > "docs/it's é.txt"; ln docs/deep/a.txt docs/twin; ln -s deep/a.txt docs/soft
		chown -R 1234:4321 docs; chmod 750 docs; chmod 600 docs/deep/a.txt; echo top > top.txt; echo b > under/b.txt; ln top.txt docs/outside`)
	b := y.backup(name)
	if h := y.get(name).Health; h == instance.Unhealthy { // the pause of a backup is no failure
		t.Errorf("after a backup: %s", h)
	}

	read := func(at string) string {
		var out bytes.Buffer
		if err := y.ReadBackupFiles(t.Context(), b.ID, at, func(Backup, string, int64) io.Writer { return &out }); err != nil {
			t.Errorf("%s: %v", at, err)
		}
		return out.String()
	}
	for at, want := range map[string]string{"/data/docs/it's é.txt": "two\n", "/data/docs/twin": "one\n", "/data/docs/outside": "top\n", "/data/under/b.txt": "b\n"} {
		if got := read(at); got != want {
			t.Errorf("%s holds %q", at, got)
		}
	}
	files, err := y.BackupFiles(t.Context(), b.ID, "/data", false)
	if err != nil || files.Total != 3 { // docs, under, top.txt
		t.Errorf("/data has %+v %v", files, err)
	}

	back := func(at string) { y.done(y.RestoreBackup(t.Context(), RestoreRequest{ID: b.ID, File: at})) }
	started := sh("stat -c %Y /proc/1")
	// A whole directory that is gone, whose owner and rights come back too.
	sh("cd /data; rm -r docs; echo new > new.txt; echo changed > top.txt")
	back("/data/docs/deep/a.txt")
	if got := sh(`cd /data; stat -c "%a %u:%g %n" docs docs/deep docs/deep/a.txt; cat docs/deep/a.txt; ls docs`); got != "750 1234:4321 docs\n755 1234:4321 docs/deep\n600 1234:4321 docs/deep/a.txt\none\ndeep" {
		t.Errorf("a file whose directories were gone:\n%s", got)
	}
	// One that is there keeps its own rights, and what was made since.
	sh("cd /data; chmod 700 docs; echo mine > docs/mine")
	back("/data/docs")
	if got := sh(`cd /data; stat -c %a docs; cat docs/mine docs/twin docs/soft docs/outside "docs/it's é.txt" top.txt new.txt; stat -c %h docs/twin`); got != "700\nmine\none\none\ntop\ntwo\nchanged\nnew\n2" {
		t.Errorf("a directory:\n%s", got)
	}
	sh("echo x > /data/under/b.txt")
	back("/data/under/b.txt")
	back("/data/top.txt")
	if got := sh("cat /data/under/b.txt /data/top.txt; stat -c %Y /proc/1"); got != "b\ntop\n"+started {
		t.Errorf("then: %q, started %s", got, started)
	}
	// What cannot take its place is refused, and says so.
	sh("cd /data; rm top.txt; mkdir top.txt")
	op, err := y.RestoreBackup(t.Context(), RestoreRequest{ID: b.ID, File: "/data/top.txt"})
	if err == nil {
		op, err = y.Operation(t.Context(), op.ID, 60e9)
	}
	if err != nil || op.Error == "" || !strings.Contains(op.Error, "What was there is in the backup") {
		t.Errorf("a file in the place of a directory: %q %v", op.Error, err)
	}
	t.Log(op.Error)
}
