package s3_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/s3"
	"github.com/DIGYSKY/virtualfleet/internal/s3/s3test"
)

func content(n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = byte(i * 7 >> 3)
	}
	return out
}

func write(t *testing.T, c *s3.Client, name string, data []byte, piece int) error {
	t.Helper()
	u := s3.CreateInPieces(t.Context(), c, name, piece)
	if _, err := io.Copy(u, bytes.NewReader(data)); err != nil {
		return errors.Join(err, u.Abandon(context.WithoutCancel(t.Context())))
	}
	if err := u.Commit(t.Context()); err != nil {
		return errors.Join(err, u.Abandon(context.WithoutCancel(t.Context())))
	}
	return nil
}

func read(t *testing.T, c *s3.Client, name string) ([]byte, error) {
	t.Helper()
	in, err := c.Open(t.Context(), name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = in.Close() }()
	return io.ReadAll(in)
}

func TestFilesComeBack(t *testing.T) {
	server := s3test.New(t)
	c := s3.Fast(server.Bucket())
	for _, size := range []int{0, 10, 1000, 1001, 3000, 3500} {
		name := fmt.Sprintf("dir/file-%d", size)
		if err := write(t, c, name, content(size), 1000); err != nil {
			t.Fatal(err)
		}
		if got, err := read(t, c, name); err != nil || !bytes.Equal(got, content(size)) {
			t.Errorf("%d bytes gave %d, %v", size, len(got), err)
		}
	}
	list, err := c.List(t.Context(), "dir/")
	if err != nil || len(list) != 6 || list[1].Name != "dir/file-10" || list[1].Size != 10 || time.Since(list[1].Modified) > time.Minute {
		t.Errorf("list = %+v %v", list, err)
	}
	if server.Pendings() != 0 || server.Keys()[0] != "vf/node/dir/file-0" {
		t.Errorf("%d uploads, %v", server.Pendings(), server.Keys())
	}
	if err := errors.Join(c.Delete(t.Context(), "dir/file-10"), c.Delete(t.Context(), "dir/file-10")); err != nil {
		t.Error(err)
	}
	if there, err := c.Has(t.Context(), "dir/file-10"); there || err != nil {
		t.Errorf("still there: %v %v", there, err)
	}
	if _, err := read(t, c, "dir/file-10"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file that is gone = %v", err)
	}
}

func TestTriesAgain(t *testing.T) {
	server := s3test.New(t)
	n := 0
	server.Fail(func(*http.Request) (int, string, bool) {
		n++
		return map[int]int{0: http.StatusServiceUnavailable}[n%3], "SlowDown", n%3 == 1
	})
	c := s3.Fast(server.Bucket())
	if err := write(t, c, "file", content(5500), 1000); err != nil {
		t.Fatal(err)
	}
	if got, err := read(t, c, "file"); err != nil || !bytes.Equal(got, content(5500)) {
		t.Errorf("%d bytes, %v", len(got), err)
	}
}

// A line that is cut again and again, in the middle of the answers.
func TestReadGoesOn(t *testing.T) {
	server := s3test.New(t)
	data := content(200_000)
	server.Set("vf/node/file", data, 0)
	cuts := 0
	server.Config.Handler = cutting(server.Config.Handler, &cuts)
	if got, err := read(t, s3.Fast(server.Bucket()), "file"); err != nil || !bytes.Equal(got, data) || cuts < 3 {
		t.Errorf("%d bytes after %d cuts, %v", len(got), cuts, err)
	}
}

type cutter struct {
	http.ResponseWriter

	left int
}

func (c *cutter) Write(p []byte) (int, error) {
	if len(p) > c.left {
		_, _ = c.ResponseWriter.Write(p[:c.left])
		_ = http.NewResponseController(c.ResponseWriter).Flush()
		panic(http.ErrAbortHandler)
	}
	return c.ResponseWriter.Write(p)
}

func cutting(next http.Handler, cuts *int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && *cuts < 3 {
			*cuts++
			w = &cutter{w, 50_000}
		}
		next.ServeHTTP(w, r)
	})
}

func TestFailedUploadLeavesNothing(t *testing.T) {
	server := s3test.New(t)
	server.Fail(func(r *http.Request) (int, string, bool) {
		if r.URL.Query().Get("partNumber") == "3" {
			return http.StatusForbidden, "QuotaExceeded", false
		}
		return 0, "", false
	})
	err := write(t, s3.Fast(server.Bucket()), "file", content(5500), 1000)
	if err == nil || !strings.Contains(err.Error(), "has no room left: the test said so") || server.Pendings() != 0 || len(server.Keys()) != 0 {
		t.Errorf("%v, %d uploads, %v", err, server.Pendings(), server.Keys())
	}
}

func TestSaysWhatIsWrong(t *testing.T) {
	server := s3test.New(t)
	for name, c := range map[string]struct {
		change func(*s3.Bucket)
		says   string
	}{
		"key":    {func(b *s3.Bucket) { b.AccessKey = "GKother" }, "does not know this access key"},
		"secret": {func(b *s3.Bucket) { b.SecretKey = "wrong" }, "check the secret key"},
		"region": {func(b *s3.Bucket) { b.Region = "mars" }, `the region of this bucket is "garage", not "mars"`},
		"bucket": {func(b *s3.Bucket) { b.Name = "other" }, `has no bucket named "other"`},
		"server": {func(b *s3.Bucket) { b.Endpoint = "http://127.0.0.1:1" }, "cannot reach http://127.0.0.1:1"},
	} {
		b := server.Bucket()
		c.change(&b)
		err := s3.Fast(b).Put(t.Context(), "file", nil)
		if err == nil || !strings.Contains(err.Error(), c.says) || strings.Contains(err.Error(), b.SecretKey) {
			t.Errorf("%s: %v", name, err)
		}
		if wrong := instance.CodeOf(err); (wrong == instance.CodeUnavailable) != (name == "server") {
			t.Errorf("%s: code %s", name, wrong)
		}
	}
	b := server.Bucket()
	b.Region = ""
	if region, err := s3.Fast(b).Region(t.Context()); err != nil || region != s3test.Region {
		t.Errorf("region = %q %v", region, err)
	}
}

func TestLimit(t *testing.T) {
	server := s3test.New(t)
	b := server.Bucket()
	b.UploadLimit = 4 // half a megabyte each second
	start := time.Now()
	if err := s3.Fast(b).Put(t.Context(), "file", content(300_000)); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took < 450*time.Millisecond || took > 5*time.Second {
		t.Errorf("it took %s", took)
	}
}

func TestStalledRequestEnds(t *testing.T) {
	stop := make(chan struct{})
	server := s3test.New(t)
	server.Config.Handler = http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-stop })
	defer close(stop)
	_, err := s3.Impatient(server.Bucket(), 100*time.Millisecond).Has(t.Context(), "file")
	if err == nil || !strings.Contains(err.Error(), "nothing moves") {
		t.Errorf("err = %v", err)
	}
}

func TestCheck(t *testing.T) {
	good := s3.Bucket{Endpoint: "S3.example.org:443/", Name: "backups", Prefix: "/a/b/", AccessKey: "id", SecretKey: "hidden"}
	got, err := s3.Check(good)
	if err != nil || got.Endpoint != "https://s3.example.org" || got.String() != "s3://s3.example.org/backups/a/b" {
		t.Errorf("%s %v", got, err)
	}
	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		if text := fmt.Sprintf(format, struct{ B *s3.Bucket }{&got}) + fmt.Sprintf(format, got); strings.Contains(text, "hidden") {
			t.Errorf("%s shows the secret key: %s", format, text)
		}
	}
	if text, err := json.Marshal(got); err != nil || !strings.Contains(string(text), "hidden") {
		t.Errorf("the state would lose the key: %v", err)
	}
	for name, change := range map[string]func(*s3.Bucket){
		"no address":      func(b *s3.Bucket) { b.Endpoint = "" },
		"password":        func(b *s3.Bucket) { b.Endpoint = "https://me:hidden@s3.example.org" },
		"bucket in it":    func(b *s3.Bucket) { b.Endpoint = "https://s3.example.org/backups" },
		"scheme":          func(b *s3.Bucket) { b.Endpoint = "ftp://s3.example.org" },
		"bucket":          func(b *s3.Bucket) { b.Name = "a/b" },
		"directory":       func(b *s3.Bucket) { b.Prefix = "a/../b" },
		"empty directory": func(b *s3.Bucket) { b.Prefix = "a//b" },
		"no key":          func(b *s3.Bucket) { b.SecretKey = "" },
		"limit":           func(b *s3.Bucket) { b.UploadLimit = -1 },
	} {
		b := good
		change(&b)
		if _, err := s3.Check(b); err == nil || strings.Contains(err.Error(), "hidden") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
