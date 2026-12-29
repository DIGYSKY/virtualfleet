package backup

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/s3/s3test"
)

func inBucket(t *testing.T) (Destination, *s3test.Server, Place, Key) {
	t.Helper()
	server := s3test.New(t)
	b := server.Bucket()
	b.Region = "" // the storage says it
	place, id, err := Prepare(t.Context(), Place{Bucket: &b}, "here", false)
	if err != nil || place.Bucket.Region != s3test.Region || id != "here" {
		t.Fatalf("%+v %q %v", place.Bucket, id, err)
	}
	d, err := At(t.Context(), place, "here")
	if err != nil {
		t.Fatal(err)
	}
	key, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	return d, server, place, key
}

func TestBucketGivesBackups(t *testing.T) {
	d, server, _, key := inBucket(t)
	if keys := server.Keys(); len(keys) != 1 { // the test file is gone
		t.Errorf("keys = %v", keys)
	}
	owner, id, other := newID(), newID(), newID()
	made := make2(t, d, key, owner, id, "some data")
	make2(t, d, key, owner, other, "other data")
	server.Set("vf/node/notes.txt", []byte("not ours"), 0)
	for _, name := range server.Keys() {
		if data := server.Object(name); bytes.Contains(data, []byte("some data")) || bytes.Contains(data, []byte("name-of-the-instance")) {
			t.Errorf("%s is in clear", name)
		}
	}
	a, err := d.Open(t.Context(), owner, id, key)
	if err != nil || a.Spec.Env["PASSWORD"] != "hidden" || a.Stored() != made.Stored() {
		t.Fatalf("%+v %v", a, err)
	}
	if err := a.Verify(t.Context(), nil); err != nil {
		t.Error(err)
	}
	found, unreadable, err := d.List(t.Context(), key)
	if err != nil || len(found) != 2 || unreadable != 0 {
		t.Errorf("List() = %v %d %v", found, unreadable, err)
	}
	if err := errors.Join(d.Delete(t.Context(), owner, id), d.Delete(t.Context(), owner, id)); err != nil {
		t.Fatal(err)
	}
	left := server.Keys()
	if len(left) != 5 || slices.ContainsFunc(left, func(s string) bool { return strings.Contains(s, id) }) {
		t.Errorf("left = %v", left)
	}
}

func TestBucketThatIsNotTheRightOne(t *testing.T) {
	d, server, place, key := inBucket(t)
	if _, again, err := Prepare(t.Context(), place, "other", false); err != nil || again != "here" {
		t.Errorf("Prepare() = %q %v", again, err)
	}
	if _, err := At(t.Context(), place, "other"); err == nil {
		t.Error("another destination was accepted")
	}
	server.Remove("vf/node/" + witness)
	if _, err := At(t.Context(), place, "here"); err == nil || !strings.Contains(err.Error(), "was the bucket emptied?") {
		t.Errorf("At() = %v", err)
	}
	owner, id := newID(), newID()
	make2(t, d, key, owner, id, "data")
	server.Close()
	start := time.Now()
	if _, err := At(t.Context(), place, "here"); instance.CodeOf(err) != instance.CodeUnavailable || time.Since(start) > 5*time.Second {
		t.Errorf("At() = %v after %s", err, time.Since(start))
	}
}

func TestBucketThatRefuses(t *testing.T) {
	for method, says := range map[string]string{"PUT": "cannot write there", "GET": "cannot read there", "DELETE": "cannot delete there"} {
		server := s3test.New(t)
		server.Fail(func(r *http.Request) (int, string, bool) {
			if r.Method == method && strings.Contains(r.URL.Path, "test") {
				return http.StatusForbidden, "AccessDenied", false
			}
			return 0, "", false
		})
		b := server.Bucket()
		_, _, err := Prepare(t.Context(), Place{Bucket: &b}, "here", false)
		if instance.CodeOf(err) != instance.CodeInvalid || !strings.Contains(err.Error(), says) || strings.Contains(err.Error(), b.SecretKey) {
			t.Errorf("%s: %v", method, err)
		}
	}
}

func TestBucketForgetsWhatWasInterrupted(t *testing.T) {
	d, server, _, key := inBucket(t)
	owner, kept, recent, old := newID(), newID(), newID(), newID()
	make2(t, d, key, owner, kept, "data")
	base := "vf/node/" + owner + "/"
	server.Set(base+recent+"/0-volume"+extension, []byte("x"), time.Hour)
	server.Set(base+old+"/0-volume"+extension, []byte("x"), 2*forgotten)
	server.Set("vf/node/some/other/file", []byte("x"), 2*forgotten)
	server.Forget(base+recent+"/1-volume"+extension, time.Hour)
	server.Forget(base+old+"/1-volume"+extension, 2*forgotten)
	server.Forget("vf/node/some/other/file", 2*forgotten)

	w, err := d.Begin(t.Context(), owner, newID(), key)
	if err != nil {
		t.Fatal(err)
	}
	keys := strings.Join(server.Keys(), "\n")
	if !strings.Contains(keys, kept) || !strings.Contains(keys, recent) || strings.Contains(keys, old) || !strings.Contains(keys, "some/other") || server.Pendings() != 2 {
		t.Errorf("%d uploads, left:\n%s", server.Pendings(), keys)
	}
	// Cut in the middle of a file.
	ctx, cancel := context.WithCancel(t.Context())
	err = w.Put(ctx, Part{Kind: Disk}, func(to io.Writer) error {
		cancel()
		_, err := io.WriteString(to, "never")
		return err
	})
	if err := errors.Join(w.Abandon(ctx)); err != nil {
		t.Error(err)
	}
	if !errors.Is(err, context.Canceled) || server.Pendings() != 2 {
		t.Errorf("%v, %d uploads", err, server.Pendings())
	}
	if _, err := d.Begin(t.Context(), owner, recent, key); err != nil { // the same one again
		t.Fatal(err)
	}
	if server.Pendings() != 1 || strings.Contains(strings.Join(server.Keys(), ""), recent) {
		t.Errorf("%d uploads, left %v", server.Pendings(), server.Keys())
	}
}

func TestStorageAwayIsNotDamage(t *testing.T) {
	d, server, _, key := inBucket(t)
	owner, id := newID(), newID()
	make2(t, d, key, owner, id, "data")
	a, err := d.Open(t.Context(), owner, id, key)
	if err != nil {
		t.Fatal(err)
	}
	b := a.at.(bucket) //nolint:forcetypeassert // see inBucket
	b.Client = b.Once()
	a.at = b
	server.Close()
	if err := a.Verify(t.Context(), nil); instance.CodeOf(err) != instance.CodeUnavailable || strings.Contains(err.Error(), "damaged") {
		t.Errorf("Verify() = %v", err)
	}
}

func TestCopy(t *testing.T) {
	from, dir, key := destination(t)
	owner, id, second := newID(), newID(), newID()
	data := strings.Repeat("some data ", 50_000)
	made := make2(t, from, key, owner, id, data)
	a, err := from.Open(t.Context(), owner, id, key)
	if err != nil {
		t.Fatal(err)
	}
	to, server, _, _ := inBucket(t)
	var written func() int64
	m, err := a.CopyTo(t.Context(), to, Copying{ID: second, Began: func(w func() int64) { written = w }})
	if err != nil || m.ID != second || written() != made.Parts[0].Size+made.Parts[1].Size {
		t.Fatalf("%+v %v", m, err)
	}
	back, err := to.Open(t.Context(), owner, second, key)
	if err != nil {
		t.Fatal(err)
	}
	if err := back.Verify(t.Context(), nil); err != nil || back.Name != made.Name || back.Stored() != made.Stored() {
		t.Errorf("%+v %v", back.Manifest, err)
	}

	full := errors.New("full")
	_, err = a.CopyTo(t.Context(), to, Copying{ID: newID(), Through: func(io.Writer) io.Writer { return failing{full} }})
	if !errors.Is(err, full) || errors.Is(err, ErrSource) {
		t.Errorf("a full destination = %v", err)
	}
	path := filepath.Join(dir, owner, id, "1-volume"+extension)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-5] ^= 1
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.CopyTo(t.Context(), to, Copying{ID: newID()}); !errors.Is(err, ErrSource) {
		t.Errorf("a damaged backup = %v", err)
	}
	if len(server.Keys()) != 4 || server.Pendings() != 0 {
		t.Errorf("left %v", server.Keys())
	}
}

type failing struct{ err error }

func (f failing) Write([]byte) (int, error) { return 0, f.err }
