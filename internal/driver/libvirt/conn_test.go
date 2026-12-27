package libvirt

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	golibvirt "github.com/digitalocean/go-libvirt"
)

func TestUnavailableNamesEverySocket(t *testing.T) {
	c := NewConn("/nonexistent/one", "/nonexistent/two")
	_, err := c.Domains(t.Context())
	if !errors.Is(err, ErrUnavailable) || !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Domains() = %v, want ErrUnavailable and its cause", err)
	}
	if err := c.Watch(t.Context(), func() {}, func(LifecycleEvent) {}); !errors.Is(err, ErrUnavailable) {
		t.Errorf("Watch() = %v, want ErrUnavailable", err)
	}
	if err := c.Close(); err != nil {
		t.Errorf("Close() = %v on a connection never opened", err)
	}
}

// shortPath is for a socket: t.TempDir is too long on macOS.
func shortPath(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "virtualfleet")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return filepath.Join(dir, "s")
}

// A daemon that accepts the connection but never answers must not block us.
func TestCallStopsWithItsContext(t *testing.T) {
	path := shortPath(t)
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := NewConn(path).Version(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Version() = %v, want a deadline error", err)
	}
}

// A daemon that waits for another, such as polkit, must not keep VirtualFleet from stopping.
func TestCloseDoesNotWaitForTheDaemon(t *testing.T) {
	path := shortPath(t)
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	accepted := make(chan net.Conn, 10)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			accepted <- conn // and never an answer
		}
	}()
	c := NewConn(path)
	ctx, cancel := context.WithCancel(t.Context())
	for range 5 {
		go func() { _, _ = c.Version(ctx) }()
	}
	<-accepted
	cancel()
	closed := make(chan struct{})
	go func() { _ = c.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Error("the connection does not close")
	}
}

// Close may come once the daemon has accepted, but before we know the connection.
func TestCloseWhileDialing(t *testing.T) {
	ours, theirs := net.Pipe()
	defer func() { _ = theirs.Close() }()
	dialing, dialed := make(chan struct{}), make(chan struct{})
	c := &Conn{dials: []dialer{func(context.Context) (net.Conn, error) {
		close(dialing)
		<-dialed
		return ours, nil
	}}}
	go func() { _, _ = c.Version(t.Context()) }()
	<-dialing
	closed := make(chan struct{})
	go func() { _ = c.Close(); close(closed) }()
	for asked := false; !asked; time.Sleep(time.Millisecond) {
		c.openingLock.Lock()
		asked = c.closes > 0
		c.openingLock.Unlock()
	}
	close(dialed)
	select {
	case <-closed:
	case <-time.After(10 * time.Second):
		t.Error("the connection does not close")
	}
}

func TestFormatUUID(t *testing.T) {
	u := golibvirt.UUID{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef, 0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef}
	if got, want := formatUUID(u), "01234567-89ab-cdef-0123-456789abcdef"; got != want {
		t.Errorf("formatUUID() = %s, want %s", got, want)
	}
}
