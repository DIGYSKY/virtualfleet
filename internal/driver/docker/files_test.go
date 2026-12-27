package docker

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func TestArchive(t *testing.T) {
	dir := t.TempDir()
	for name, mode := range map[string]os.FileMode{"site/index.html": 0o600, "site/run.sh": 0o700, "site/.git/config": 0o600} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("/etc/shadow", filepath.Join(dir, "site/link")); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := archive(&out, []instance.File{
		{Path: "repository/site", From: filepath.Join(dir, "site")},
		{Path: "secrets/web/key", Text: "hunter2", UID: 12, GID: 13, Mode: 0o400},
		{Path: "secrets/web/other", From: filepath.Join(dir, "site/index.html"), Mode: 0o444},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for in := tar.NewReader(&out); ; {
		h, err := in.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%s %o %d:%d %d%s", h.Name, h.Mode, h.Uid, h.Gid, h.Size, h.Linkname))
	}
	want := []string{
		"repository/ 755 0:0 0", "repository/site/ 755 0:0 0", "repository/site/index.html 644 0:0 1", "repository/site/link 755 0:0 0/etc/shadow",
		"repository/site/run.sh 755 0:0 1", "secrets/ 755 0:0 0", "secrets/web/ 755 0:0 0", "secrets/web/key 400 12:13 7", "secrets/web/other 444 0:0 1",
	}
	if !slices.Equal(got, want) {
		t.Errorf("archive = %q", got)
	}
}
