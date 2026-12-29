package backup

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func newID() string { return uuid.NewV4().String() }

func destination(t *testing.T) (Destination, string, Key) {
	t.Helper()
	dir := t.TempDir()
	_, id, err := Prepare(t.Context(), Place{Path: dir}, "here", false)
	if err != nil {
		t.Fatal(err)
	}
	d, err := At(t.Context(), Place{Path: dir}, id)
	if err != nil {
		t.Fatal(err)
	}
	key, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	return d, dir, key
}

func make2(t *testing.T, d Destination, key Key, owner, id, data string) Manifest {
	t.Helper()
	w, err := d.Begin(t.Context(), owner, id, key)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a", "b"} {
		err := w.Put(t.Context(), Part{Kind: Volume, Name: name}, func(to io.Writer) error {
			_, err := io.WriteString(to, name+data)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	m, err := w.Finish(t.Context(), Manifest{ID: id, InstanceID: owner, Name: "name-of-the-instance", Kind: instance.Container, Spec: instance.Spec{Env: map[string]string{"PASSWORD": "hidden"}}})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestBackupComesBack(t *testing.T) {
	d, dir, key := destination(t)
	owner, id := newID(), newID()
	data := strings.Repeat("some data ", 100_000)
	made := make2(t, d, key, owner, id, data)
	if made.Stored() == 0 || made.Stored() > int64(len(data)) {
		t.Errorf("stored = %d", made.Stored())
	}
	a, err := d.Open(t.Context(), owner, id, key)
	if err != nil {
		t.Fatal(err)
	}
	if a.Spec.Env["PASSWORD"] != "hidden" || len(a.Parts) != 2 {
		t.Errorf("manifest = %+v", a.Manifest)
	}
	in, err := a.Part(t.Context(), a.Parts[1])
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(in)
	if err != nil || string(got) != "b"+data {
		t.Errorf("read %d bytes, %v", len(got), err)
	}
	_ = in.Close()
	var read int64
	if err := a.Verify(t.Context(), func(n int64) { read = n }); err != nil || read != made.Parts[0].Size+made.Parts[1].Size {
		t.Errorf("Verify() = %v after %d bytes", err, read)
	}
	// Nothing in clear, not even the name of the instance.
	err = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		if bytes.Contains(content, []byte("hidden")) || bytes.Contains(content, []byte("some data")) || bytes.Contains(content, []byte("name-of-the-instance")) {
			t.Errorf("%s is in clear", path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	found, unreadable, err := d.List(t.Context(), key)
	if err != nil || len(found) != 1 || unreadable != 0 {
		t.Errorf("List() = %v %d %v", found, unreadable, err)
	}
	if err := d.Delete(t.Context(), owner, id); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 { // the witness
		t.Errorf("left = %v", left)
	}
	if err := d.Delete(t.Context(), owner, id); err != nil {
		t.Errorf("deleting again: %v", err)
	}
}

func TestDamagedBackupIsRefused(t *testing.T) {
	for name, damage := range map[string]func(t *testing.T, dir string){
		"changed": func(t *testing.T, dir string) {
			path := filepath.Join(dir, "1-volume"+extension)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			data[len(data)-5] ^= 1
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"cut": func(t *testing.T, dir string) {
			if err := os.Truncate(filepath.Join(dir, "0-volume"+extension), 300); err != nil {
				t.Fatal(err)
			}
		},
		"missing": func(t *testing.T, dir string) {
			if err := os.Remove(filepath.Join(dir, "1-volume"+extension)); err != nil {
				t.Fatal(err)
			}
		},
		"exchanged": func(t *testing.T, dir string) { // each file is right, but not at its place
			a, b := filepath.Join(dir, "0-volume"+extension), filepath.Join(dir, "1-volume"+extension)
			if err := errors.Join(os.Rename(a, a+"x"), os.Rename(b, a), os.Rename(a+"x", b)); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			d, dir, key := destination(t)
			owner, id := newID(), newID()
			make2(t, d, key, owner, id, "data")
			damage(t, filepath.Join(dir, owner, id))
			a, err := d.Open(t.Context(), owner, id, key)
			if err != nil {
				t.Fatal(err)
			}
			if err := a.Verify(t.Context(), nil); err == nil {
				t.Error("the damage was not seen")
			}
		})
	}
}

func TestInterruptedBackupDoesNotCount(t *testing.T) {
	d, dir, key := destination(t)
	owner, id := newID(), newID()
	w, err := d.Begin(t.Context(), owner, id, key)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	err = w.Put(ctx, Part{Kind: Disk}, func(to io.Writer) error {
		cancel()
		_, err := io.WriteString(to, "never")
		return err
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Put() = %v", err)
	}
	if found, _, err := d.List(t.Context(), key); err != nil || len(found) != 0 {
		t.Errorf("List() = %v %v", found, err)
	}
	if _, err := d.Open(t.Context(), owner, id, key); instance.CodeOf(err) != instance.CodeNotFound {
		t.Errorf("Open() = %v", err)
	}
	make2(t, d, key, owner, id, "again") // the same one, after a restart
	if _, err := d.Begin(t.Context(), owner, id, key); err == nil {
		t.Error("a backup was replaced")
	}
	if err := w.Abandon(t.Context()); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Errorf("left = %v", left)
	}
}

func TestDestinationThatIsNotMounted(t *testing.T) {
	_, dir, _ := destination(t)
	if _, again, err := Prepare(t.Context(), Place{Path: dir}, "other", false); err != nil || again != "here" {
		t.Errorf("Prepare() = %q %v", again, err)
	}
	if _, err := At(t.Context(), Place{Path: dir}, "other"); err == nil {
		t.Error("another disk was accepted")
	}
	if err := os.Remove(filepath.Join(dir, witness)); err != nil {
		t.Fatal(err)
	}
	if _, err := At(t.Context(), Place{Path: dir}, "here"); !errors.Is(err, ErrNotMounted) {
		t.Errorf("At() = %v", err)
	}
	if _, _, err := Prepare(t.Context(), Place{Path: filepath.Join(dir, "missing")}, "x", false); err == nil {
		t.Error("a directory that does not exist was accepted")
	}
}

func TestAnotherKeyOpensNothing(t *testing.T) {
	d, _, key := destination(t)
	owner, id := newID(), newID()
	make2(t, d, key, owner, id, "data")
	other, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Open(t.Context(), owner, id, other); err == nil {
		t.Error("another key opened the backup")
	}
	if _, unreadable, err := d.List(t.Context(), other); err != nil || unreadable != 1 {
		t.Errorf("List() = %d %v", unreadable, err)
	}
	back, err := ParseKey("# created: today\n" + key.String() + "\n")
	if err != nil || back.Name() != key.Name() {
		t.Errorf("ParseKey() = %v", err)
	}
	if _, err := ParseKey("nothing"); err == nil {
		t.Error("a wrong key was accepted")
	}
}

func TestPathsStayInside(t *testing.T) {
	d, _, key := destination(t)
	for _, bad := range []string{"..", "../../etc", "", newID() + "/.."} {
		if _, err := d.Begin(t.Context(), bad, newID(), key); err == nil {
			t.Errorf("owner %q accepted", bad)
		}
		if err := d.Delete(t.Context(), newID(), bad); err == nil {
			t.Errorf("id %q accepted", bad)
		}
	}
}
