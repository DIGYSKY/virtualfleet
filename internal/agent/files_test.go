package agent

import (
	"bytes"
	"io"
	"maps"
	"path"
	"slices"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/driver/drivertest"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

var house = map[string]string{
	"a.txt": "first a", "docs/": "", "docs/deep/": "", "docs/deep/b.txt": "b", "docs/it's \"odd\" é.txt": "odd",
	"docs/link": "-> ../a.txt", "docs/same.txt": "=> a.txt", "docs/twin.txt": "=> a.txt", "docsother.txt": "no", "zoo/": "",
}

func (s *scene) browse(t *testing.T, a Archive, at string) []string {
	t.Helper()
	got, err := s.BrowseArchive(t.Context(), a, at, false)
	if err != nil || got.State != ListReady {
		t.Fatalf("%s: %+v %v", at, got, err)
	}
	var out []string
	for _, f := range got.Items {
		out = append(out, string(f.Kind)+":"+f.Path)
	}
	return out
}

func (s *scene) read(t *testing.T, a Archive, at string) (name, content string, err error) {
	t.Helper()
	var out bytes.Buffer
	err = s.ReadFiles(t.Context(), a, at, func(n string, _ int64) io.Writer { name = n; return &out })
	return name, out.String(), err
}

func (s *scene) refuses(t *testing.T, code instance.Code, err error, what string) {
	t.Helper()
	if instance.CodeOf(err) != code {
		t.Errorf("%s: %v, want %s", what, err, code)
	}
}

// lookAround checks what can be found in a backup of house.
func (s *scene) lookAround(t *testing.T, a Archive) {
	t.Helper()
	for at, want := range map[string][]string{
		"":           {"d:/data"},
		"/":          {"d:/data"},
		"/data":      {"d:/data/docs", "d:/data/zoo", ":/data/a.txt", ":/data/docsother.txt"},
		"/data/zoo":  nil,
		"data/docs/": {"d:/data/docs/deep", ":/data/docs/it's \"odd\" é.txt", "l:/data/docs/link", "h:/data/docs/same.txt", "h:/data/docs/twin.txt"},
	} {
		if got := s.browse(t, a, at); !slices.Equal(got, want) {
			t.Errorf("%q has %q", at, got)
		}
	}
	for at, code := range map[string]instance.Code{"/etc": instance.CodeNotFound, "/data/nothing": instance.CodeNotFound, "/data/../data/a.txt": instance.CodeInvalid} {
		_, err := s.BrowseArchive(t.Context(), a, at, false)
		s.refuses(t, code, err, "browse "+at)
	}
	for at, want := range map[string]string{"/data/a.txt": "first a", "/data/docs/it's \"odd\" é.txt": "odd", "/data/docs/twin.txt": "first a"} {
		if name, content, err := s.read(t, a, at); err != nil || name != path.Base(at) || content != want {
			t.Errorf("%s: %q %q %v", at, name, content, err)
		}
	}
	for at, code := range map[string]instance.Code{"/data/docs/link": instance.CodeInvalid, "/data/no": instance.CodeNotFound, "/etc/passwd": instance.CodeNotFound} {
		name, _, err := s.read(t, a, at)
		if s.refuses(t, code, err, "read "+at); name != "" {
			t.Errorf("%s: an answer had begun", at)
		}
	}
	name, archive, err := s.read(t, a, "/data/docs")
	want := map[string]string{
		"docs/": "", "docs/deep/": "", "docs/deep/b.txt": "b", "docs/it's \"odd\" é.txt": "odd", "docs/link": "-> ../a.txt",
		"docs/same.txt": "first a", "docs/twin.txt": "=> docs/same.txt",
	}
	if got := drivertest.Unpack(archive); err != nil || name != "docs.tar" || !maps.Equal(got, want) {
		t.Errorf("%s: %q %v", name, got, err)
	}
	if name, archive, err := s.read(t, a, "/data"); err != nil || name != "data.tar" || len(drivertest.Unpack(archive)) != len(house)+1 {
		t.Errorf("all: %s %q %v", name, drivertest.Unpack(archive), err)
	}
}

func TestFilesOfABackup(t *testing.T) {
	everywhere(t, func(t *testing.T, s *scene) {
		s.engine.Write("web", drivertest.Volume(house))
		a := s.save(t)
		if m, err := s.ReadArchive(t.Context(), a); err != nil || !m.Has(backup.Files) {
			t.Fatalf("the backup has no list: %+v %v", m.Parts, err)
		}
		if err := s.VerifyArchive(t.Context(), a); err != nil {
			t.Error(err)
		}
		s.lookAround(t, a)
	})
}

// A backup of an earlier version has no list: nothing is read before someone asks.
func TestFilesOfAnOldBackup(t *testing.T) {
	everywhere(t, func(t *testing.T, s *scene) {
		s.engine.Write("web", drivertest.Volume(house))
		a := s.archive()
		at, key, err := s.vault.open(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		w, err := at.Begin(t.Context(), a.Owner, a.ID, key)
		if err != nil {
			t.Fatal(err)
		}
		if err := w.Put(t.Context(), backup.Part{Kind: backup.Volume, Name: "data", Path: "/data"}, func(to io.Writer) error {
			_, err := io.WriteString(to, s.engine.Data("web"))
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Finish(t.Context(), backup.Manifest{ID: a.ID, InstanceID: a.Owner, Name: "web", Kind: instance.Container, Spec: s.spec}); err != nil {
			t.Fatal(err)
		}

		got, err := s.BrowseArchive(t.Context(), a, "/", false)
		if err != nil || got.State != ListUnread || got.Size == 0 || len(got.Items) > 0 {
			t.Fatalf("before: %+v %v", got, err)
		}
		_, _, err = s.read(t, a, "/data/a.txt")
		s.refuses(t, instance.CodeInvalid, err, "read before the list")
		if got, err = s.BrowseArchive(t.Context(), a, "/", true); err != nil {
			t.Fatal(err)
		}
		for deadline := time.Now().Add(10 * time.Second); got.State != ListReady; time.Sleep(10 * time.Millisecond) {
			if got, err = s.BrowseArchive(t.Context(), a, "/", false); err != nil || time.Now().After(deadline) {
				t.Fatalf("reading: %+v %v", got, err)
			}
		}
		s.lookAround(t, a)
	})
}

func (s *scene) place(from Archive, at string) Order {
	o := s.order(from)
	o.File, o.Before = at, s.spec
	return o
}

func TestPutFilesBack(t *testing.T) {
	everywhere(t, func(t *testing.T, s *scene) {
		s.engine.Write("web", drivertest.Volume(house))
		a := s.save(t)
		now := map[string]string{"a.txt": "second a", "new.txt": "new", "docs/": "", "docs/mine.txt": "mine"}
		s.engine.Write("web", drivertest.Volume(now))

		o := s.place(a, "/data/docs/deep/b.txt")
		if err := s.CheckRecover(t.Context(), o); err != nil {
			t.Fatal(err)
		}
		s.apply(t, o)
		want := maps.Clone(now)
		want["docs/deep/"], want["docs/deep/b.txt"] = "", "b"
		if got := s.engine.Held("web"); !maps.Equal(got, want) {
			t.Errorf("a file: %q", got)
		}
		if s.engine.Get("web").State != instance.Running {
			t.Error("the container was stopped")
		}
		if m, err := s.ReadArchive(t.Context(), *o.Safety); err != nil || !m.Has(backup.Files) {
			t.Errorf("what was there was not saved: %v", err)
		}

		s.apply(t, s.place(a, "/data/docs"))
		want["docs/it's \"odd\" é.txt"], want["docs/link"], want["docs/same.txt"], want["docs/twin.txt"] = "odd", "-> ../a.txt", "first a", "=> docs/same.txt"
		if got := s.engine.Held("web"); !maps.Equal(got, want) {
			t.Errorf("a directory: %q", got)
		}

		for at, code := range map[string]instance.Code{"/data/nothing": instance.CodeNotFound, "/etc/passwd": instance.CodeNotFound, "/data/docs/link": instance.CodeInvalid} {
			s.refuses(t, code, s.CheckRecover(t.Context(), s.place(a, at)), at)
		}
	})
}

// What one volume has under the path of another one cannot be seen in the container.
func TestVolumeUnderAnother(t *testing.T) {
	parts := []backup.Part{{Kind: backup.Volume, Path: "/"}, {Kind: backup.Volume, Path: "/srv"}, {Kind: backup.Volume, Path: "/srv/www"}, {Kind: backup.Export}}
	for at, want := range map[string]string{"/a": "/ a", "/srv": "/srv ", "/srv/x": "/srv x", "/srv/www/i.html": "/srv/www i.html", "/srvother": "/ srvother"} {
		v, inside, found := volumeOf(parts, at)
		if got := v.Path + " " + inside; !found || got != want {
			t.Errorf("%s is in %q", at, got)
		}
	}
	if _, _, found := volumeOf(parts[1:], "/etc"); found {
		t.Error("/etc is in no volume")
	}
}

func TestListsAreForgotten(t *testing.T) {
	s := newScene(t)
	s.engine.Write("web", drivertest.Volume(house))
	for range keptLists + 3 {
		s.browse(t, s.save(t), "/data")
	}
	if n := len(s.lists.byID); n > keptLists {
		t.Errorf("%d lists are kept", n)
	}
}
