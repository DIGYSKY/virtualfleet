package core

import (
	"context"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// follow sends the text of each line, then closes the channel at the end.
func (n *node) follow(ctx context.Context, name string, tail int) <-chan string {
	n.t.Helper()
	lines, err := n.Logs(ctx, LogRequest{Name: name, LogOptions: instance.LogOptions{Tail: tail, Follow: true}})
	if err != nil {
		n.t.Fatal(err)
	}
	out := make(chan string)
	go func() {
		defer close(out)
		for line, err := range lines {
			if err != nil {
				out <- "error: " + err.Error()
				return
			}
			out <- line.Text
		}
	}()
	return out
}

func (n *node) expect(lines <-chan string, want ...string) {
	n.t.Helper()
	for _, w := range want {
		select {
		case got, ok := <-lines:
			if !ok || got != w {
				n.t.Fatalf("got %q (open: %t), want %q", got, ok, w)
			}
		case <-time.After(5 * time.Second):
			n.t.Fatalf("%q never came", w)
		}
	}
}

func (n *node) expectEnd(lines <-chan string) {
	n.t.Helper()
	select {
	case got, ok := <-lines:
		if ok {
			n.t.Fatalf("got %q, want the end", got)
		}
	case <-time.After(5 * time.Second):
		n.t.Fatal("the logs never ended")
	}
}

func TestLogsGoOnThroughARestart(t *testing.T) {
	n := newNode(t)
	n.create("web")
	for _, text := range []string{"one", "two", "three"} {
		n.ctrs.Log("web", instance.Stdout, text)
	}
	lines := n.follow(t.Context(), "web", 2)
	n.expect(lines, "two", "three")
	n.ctrs.Log("web", instance.Stdout, "four")
	n.expect(lines, "four")
	n.act(instance.Stop, "web")
	n.ctrs.Log("web", instance.Stdout, "last words")
	n.act(instance.Start, "web")
	n.ctrs.Log("web", instance.Stdout, "back")
	n.expect(lines, "last words", "back")

	n.ctrs.Remove("web")
	n.expectEnd(lines)
}

func TestLogsEndWithTheirReader(t *testing.T) {
	n := newNode(t)
	n.create("web")
	ctx, cancel := context.WithCancel(t.Context())
	lines := n.follow(ctx, "web", 10)
	n.ctrs.Log("web", instance.Stdout, "one")
	n.expect(lines, "one")
	cancel()
	n.expectEnd(lines)

	lines = n.follow(t.Context(), "web", 10)
	n.expect(lines, "one")
	n.CloseStreams() // the server stops
	n.expectEnd(lines)
}

func TestLogsOfWhatIsMissing(t *testing.T) {
	n := newNode(t)
	n.create("web")
	n.ctrs.Remove("web")
	for _, name := range []string{"web", "nobody"} {
		if _, err := n.Logs(t.Context(), LogRequest{Name: name}); instance.CodeOf(err) != instance.CodeNotFound {
			t.Errorf("%s: %v", name, err)
		}
	}
}
