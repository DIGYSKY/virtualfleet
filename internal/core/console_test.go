package core

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func (n *node) console(name string, mode instance.ConsoleMode) *Console {
	n.t.Helper()
	c, err := n.Console(n.t.Context(), ConsoleRequest{Name: name, ConsoleOptions: instance.ConsoleOptions{Mode: mode}})
	if err != nil {
		n.t.Fatal(err)
	}
	n.t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestConsoleOfAContainer(t *testing.T) {
	n := newNode(t)
	n.create("web")
	c := n.console("web", "")
	go func() { _, _ = c.Write([]byte("ls")) }()
	got := make([]byte, 10)
	if size, err := c.Read(got); err != nil || string(got[:size]) != "ls" {
		t.Errorf("read %q, %v", got[:size], err)
	}
	_, _ = c.Write([]byte("exit"))
	if _, err := c.Read(got); !errors.Is(err, io.EOF) || c.Cause() != nil {
		t.Errorf("after exit: %v, cause %v", err, c.Cause())
	}
	if err := errors.Join(c.Close(), c.Close()); err != nil {
		t.Error(err)
	}
	if calls := n.ctrs.Calls(); !slices.Contains(calls, "console web shell") || calls[len(calls)-1] != "hang up web" {
		t.Errorf("calls = %v", calls)
	}
}

// Whoever has a console may change everything: it obeys the rule of the writes.
func TestConsoleNeedsAManagedInstanceThatRuns(t *testing.T) {
	n := newNode(t)
	n.create("web")
	n.act(instance.Stop, "web")
	n.ctrs.Put(instance.Observed{EngineID: "x", Name: "other", State: instance.Running})
	for name, want := range map[string]instance.Code{
		"web": instance.CodeInvalid, "other": instance.CodeReadOnly, "none": instance.CodeNotFound,
	} {
		if _, err := n.Console(t.Context(), ConsoleRequest{Name: name}); instance.CodeOf(err) != want {
			t.Errorf("%s: %v, want %s", name, err, want)
		}
	}
	if slices.Contains(n.ctrs.Calls(), "console other shell") {
		t.Error("the engine was asked for a console on an external container")
	}
}

func TestSerialConsoleOnlyHasRoomForOne(t *testing.T) {
	n := newNode(t)
	n.wait(n.Create(t.Context(), CreateRequest{Name: "vm", Kind: instance.VM, Spec: instance.Spec{
		Image: "debian-13", VCPU: 1, Memory: 1 << 30, Disk: 10 << 30, SSHKeys: []string{"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIL0000000000000000000000000000000000000000000 a"},
	}}))
	first, screen := n.console("vm", instance.Serial), n.console("vm", instance.Screen)
	second := n.console("vm", instance.Serial)
	if <-first.Ended(); !errors.Is(first.Cause(), ErrTaken) {
		t.Errorf("first: %v", first.Cause())
	}
	if screen.Cause() != nil || second.Cause() != nil {
		t.Errorf("screen: %v, second: %v", screen.Cause(), second.Cause())
	}
}

func TestConsolesEndWithTheServer(t *testing.T) {
	n := newNode(t)
	n.create("web")
	c := n.console("web", "")
	closed := make(chan error, 1)
	go func() {
		<-c.Ended()
		closed <- c.Cause()
		_ = c.Close()
	}()
	n.CloseStreams()
	n.stop()
	<-n.runner // waits for Close
	if err := <-closed; !errors.Is(err, ErrStopping) {
		t.Errorf("cause = %v", err)
	}
	if calls := n.ctrs.Calls(); calls[len(calls)-1] != "hang up web" {
		t.Errorf("the shell is still there: %v", calls)
	}
}

type silent struct{}

func (silent) Read([]byte) (int, error)    { return 0, io.EOF }
func (silent) Write(p []byte) (int, error) { return len(p), nil }
func (silent) Resize(int, int) error       { return nil }
func (silent) Close() error                { return nil }

func TestIdleConsole(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var l consoles
		c := l.open(context.Background(), silent{}, 30*time.Minute, "")
		defer func() { _ = c.Close() }()
		time.Sleep(20 * time.Minute)
		_, _ = c.Write([]byte("a"))
		_, _ = c.Pass([]byte("a screen asks for its next image"))
		time.Sleep(29*time.Minute - 1)
		synctest.Wait()
		select {
		case <-c.Idle:
			t.Fatal("told too early")
		default:
		}
		time.Sleep(time.Nanosecond)
		if left := <-c.Idle; left != time.Minute {
			t.Errorf("%s left", left)
		}
		time.Sleep(30 * time.Second)
		c.Touch()
		time.Sleep(29 * time.Minute)
		<-c.Idle
		time.Sleep(time.Minute)
		synctest.Wait()
		if !errors.Is(c.Cause(), ErrIdle) {
			t.Errorf("cause = %v", c.Cause())
		}
	})
}
