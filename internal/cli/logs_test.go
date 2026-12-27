package cli

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func TestLogs(t *testing.T) {
	h := newHost(t)
	h.ok("add ctr web image=nginx")
	h.ctrs.Log("web", instance.Stdout, "one")
	h.ctrs.Log("web", instance.Stdout, "\x1b[31mtwo\x1b[0m\x1b[2J")
	h.ctrs.Log("web", instance.Stderr, "three")
	code, stdout, stderr := h.run("", "logs web")
	if code != ExitOK || stdout != "one\ntwo\n" || stderr != "three\n" {
		t.Errorf("logs = %d %q %q", code, stdout, stderr)
	}
	if out := h.ok("logs ctr web --lines 2"); out != "two\n" {
		t.Errorf("the last two = %q", out)
	}
	if out := h.ok("logs web --times"); !strings.HasPrefix(out, time.Now().Format("2006-")) || !strings.HasSuffix(out, " two\n") {
		t.Errorf("with the times = %q", out)
	}
	if out := h.ok("logs web --all"); strings.Count(out, "\n") != 3 || !strings.Contains(out, " stderr three") {
		t.Errorf("everything = %q", out)
	}
	for line, want := range map[string]int{
		"logs": ExitUsage, "logs none": ExitNotFound, "logs web -n 0": ExitUsage, "logs web --all -f": ExitUsage,
	} {
		if code, _, _ := h.run("", line); code != want {
			t.Errorf("%s: code %d, want %d", line, code, want)
		}
	}
}

type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestFollowLogs(t *testing.T) {
	h := newHost(t)
	h.ok("add ctr web image=nginx")
	h.ctrs.Log("web", instance.Stdout, "before")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	out, failures, ended := &safeBuffer{}, &safeBuffer{}, make(chan int, 1)
	go func() {
		ended <- Execute(ctx, []string{"logs", "web", "-f", "--socket", h.socket}, strings.NewReader(""), out, failures)
	}()
	wait := func(want string) {
		t.Helper()
		for limit := time.Now().Add(10 * time.Second); out.String() != want; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(limit) {
				t.Fatalf("got %q %q, want %q", out, failures, want)
			}
		}
	}
	wait("before\n")
	h.ctrs.Log("web", instance.Stdout, "after")
	wait("before\nafter\n")
	cancel() // Ctrl + C
	if code := <-ended; code != ExitOK || failures.String() != "" {
		t.Errorf("code %d, %q", code, failures)
	}
}

func TestCleanLine(t *testing.T) {
	for _, c := range []struct {
		text   string
		colors bool
		want   string
	}{
		{"plain\ttext é", false, "plain\ttext é"},
		{"\x1b[1;32mok\x1b[0m", false, "ok"},
		{"\x1b[1;32mok", true, "\x1b[1;32mok\x1b[0m"},
		{"\x1b[2J\x1b[H\x1b(Blogin: \x1b[?25h", true, "login: "},
		{"\x1b]0;title\x07a\x1b]52;c;aGk=\x1b\\b\x1bcc", true, "abc"},
		{"a\rb\x08\u009bc\x1b", true, "abc"},
	} {
		if got := cleanLine(c.text, c.colors); got != c.want {
			t.Errorf("%q (%t) = %q, want %q", c.text, c.colors, got, c.want)
		}
	}
}
