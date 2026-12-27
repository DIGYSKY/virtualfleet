package job

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// machine runs the program of the VM on this one, at the end of a socket that
// stays open like a virtual serial port.
type machine struct {
	t      *testing.T
	dir    string
	near   net.Conn
	far    *os.File
	guest  *exec.Cmd
	visits atomic.Int32
}

func newMachine(t *testing.T) *machine {
	t.Helper()
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3")
	}
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	near := os.NewFile(uintptr(pair[0]), "near")
	m := &machine{t: t, dir: t.TempDir(), far: os.NewFile(uintptr(pair[1]), "far")}
	m.near, err = net.FileConn(near)
	if err != nil {
		t.Fatal(err)
	}
	_ = near.Close()
	// The Mac has no timeout command, and the guest must not wait for cloud-init.
	m.write("bin/timeout", "#!/bin/sh\nshift 2\nexec \"$@\"\n")
	m.write("boot", "first")
	code := strings.NewReplacer(
		"os.open(find_port(), os.O_RDWR)", "3", "/proc/sys/kernel/random/boot_id", m.path("boot"), "/var/lib/virtualfleet/jobs", m.path("jobs"),
		`shutil.which("cloud-init")`, "None",
	).Replace(Guest())
	m.write("guest", code)
	m.boot()
	t.Cleanup(func() {
		m.kill()
		_ = m.near.Close()
		_ = m.far.Close()
	})
	return m
}

func (m *machine) path(name string) string { return filepath.Join(m.dir, name) }

func (m *machine) write(name, text string) {
	m.t.Helper()
	if err := os.MkdirAll(filepath.Dir(m.path(name)), 0o700); err != nil {
		m.t.Fatal(err)
	}
	if err := os.WriteFile(m.path(name), []byte(text), 0o700); err != nil { //nolint:gosec // a program
		m.t.Fatal(err)
	}
}

func (m *machine) boot() {
	m.t.Helper()
	m.guest = exec.Command("python3", "-I", m.path("guest"))
	m.guest.ExtraFiles, m.guest.Stdout, m.guest.Stderr = []*os.File{m.far}, os.Stderr, os.Stderr
	if err := m.guest.Start(); err != nil {
		m.t.Fatal(err)
	}
}

func (m *machine) kill() {
	_ = m.guest.Process.Kill()
	_ = m.guest.Wait()
}

// visitor leaves the socket open: only its own reads stop.
type visitor struct {
	net.Conn
	closed chan struct{}
	once   sync.Once
}

func (v *visitor) Read(p []byte) (int, error) {
	for {
		select {
		case <-v.closed:
			return 0, io.EOF
		default:
		}
		_ = v.SetReadDeadline(time.Now().Add(20 * time.Millisecond))
		if n, err := v.Conn.Read(p); n > 0 || !errors.Is(err, os.ErrDeadlineExceeded) {
			return n, err
		}
	}
}

func (v *visitor) Close() error {
	v.once.Do(func() { close(v.closed) }) // the end of the context may close it too
	return nil
}

func (m *machine) runner() Runner {
	return Runner{
		Patience: 10 * time.Second, Beat: 50 * time.Millisecond, Pause: 10 * time.Millisecond,
		Open: func(context.Context) (io.ReadWriteCloser, error) {
			m.visits.Add(1)
			return &visitor{Conn: m.near, closed: make(chan struct{})}, nil
		},
	}
}

func (m *machine) job(id, script string) Job {
	return Job{ID: id, Script: script, Timeout: time.Minute, Env: map[string]string{"PATH": m.path("bin") + ":/usr/bin:/bin", "SECRET": "s3cret"}}
}

func TestRun(t *testing.T) {
	m := newMachine(t)
	for _, c := range []struct {
		name, script string
		want         []string
		code         int
	}{
		{"good", "echo one; echo two >&2; printf three", []string{"one", "two", "three"}, 0},
		{"with-an-interpreter", "#!/usr/bin/env python3\nimport os; print(os.environ['SECRET'][:2])", []string{"s3"}, 0},
		{"progress", `printf '10%%\r50%%\r100%%\n'`, []string{"100%"}, 0},
		{"bad", "echo before; exit 3", []string{"before"}, 3},
	} {
		var got []string
		err := m.runner().Run(t.Context(), m.job(c.name, c.script), func(line string) { got = append(got, line) })
		var failed *Failed
		if errors.As(err, &failed) != (c.code != 0) || failed != nil && failed.Code != c.code || err != nil && failed == nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, not %q", c.name, got, c.want)
		}
	}
	found, err := exec.Command("grep", "-r", "s3cret", m.path("jobs")).Output()
	if len(found) > 0 {
		t.Errorf("the secret is on the disk: %s %v", found, err)
	}
}

func TestRunOnce(t *testing.T) {
	m := newMachine(t)
	job := m.job("once", "echo run >> "+m.path("runs")+"; echo done")
	for range 2 {
		var got []string
		if err := m.runner().Run(t.Context(), job, func(line string) { got = append(got, line) }); err != nil || !slices.Equal(got, []string{"done"}) {
			t.Fatal(got, err)
		}
	}
	if data, _ := os.ReadFile(m.path("runs")); string(data) != "run\n" {
		t.Errorf("it ran twice: %q", data)
	}
}

// The archive is larger than what may be on its way at once.
func TestFiles(t *testing.T) {
	m := newMachine(t)
	noise := make([]byte, 5*window)
	_, _ = rand.Read(noise)
	job := m.job("files", "")
	job.File, job.Directory = "deploy/deploy-vm.sh", m.path("code")
	job.Files = func(_ context.Context, w io.Writer) error {
		packed := gzip.NewWriter(w)
		out := tar.NewWriter(packed)
		for name, data := range map[string][]byte{"noise": noise, "deploy/deploy-vm.sh": []byte("cmp ../noise " + m.path("noise") + " && pwd")} {
			if err := out.WriteHeader(&tar.Header{Name: name, Size: int64(len(data)), Mode: 0o644}); err != nil {
				return err
			}
			if _, err := out.Write(data); err != nil {
				return err
			}
		}
		return errors.Join(out.Close(), packed.Close())
	}
	m.write("noise", string(noise))
	var got []string
	if err := m.runner().Run(t.Context(), job, func(line string) { got = append(got, line) }); err != nil {
		t.Fatal(got, err)
	}
	if len(got) != 1 || !strings.HasSuffix(got[0], "/code/deploy") {
		t.Errorf("%q", got)
	}

	broken := errors.New("no such commit")
	job.ID, job.Files = "no-files", func(context.Context, io.Writer) error { return broken }
	if err := m.runner().Run(t.Context(), job, func(string) {}); !errors.Is(err, broken) {
		t.Errorf("%v", err)
	}
}

// VirtualFleet leaves in the middle, then its program in the VM is restarted too.
func TestComeBack(t *testing.T) {
	m := newMachine(t)
	job := m.job("long", "echo start; while [ ! -e "+m.path("go")+" ]; do sleep 0.05; done; echo end")
	started := make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	var once bytes.Buffer
	go func() {
		<-started
		cancel()
	}()
	err := m.runner().Run(ctx, job, func(line string) { once.WriteString(line); close(started) })
	if !errors.Is(err, context.Canceled) || once.String() != "start" {
		t.Fatal(once.String(), err)
	}
	m.kill()
	m.boot()
	var got []string
	err = m.runner().Run(t.Context(), job, func(line string) {
		if got = append(got, line); line == "start" {
			m.kill()
			m.boot()
			m.write("go", "")
		}
	})
	if err != nil || !slices.Equal(got, []string{"start", "end"}) {
		t.Fatal(got, err)
	}
}

func TestRestartedVM(t *testing.T) {
	m := newMachine(t)
	err := m.runner().Run(t.Context(), m.job("cut", "echo start; sleep 5"), func(string) {
		m.kill()
		m.write("boot", "second")
		m.boot()
	})
	var failed *Failed
	if !errors.As(err, &failed) || !strings.Contains(failed.Reason, "restarted") {
		t.Fatal(err)
	}
}

func TestSilentVM(t *testing.T) {
	m := newMachine(t)
	m.kill()
	r := m.runner()
	r.Patience = 200 * time.Millisecond
	if err := r.Run(t.Context(), m.job("never", "true"), func(string) {}); err == nil || !strings.Contains(err.Error(), "has not answered") {
		t.Fatal(err)
	}
	m.boot() // for the end of the test
}
