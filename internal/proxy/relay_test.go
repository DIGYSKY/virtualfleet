package proxy

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

func TestCrowd(t *testing.T) {
	var c crowd
	leave := c.enter()
	gone := c.turn()
	c.enter()() // a late one changes nothing
	select {
	case <-gone:
		t.Fatal("an early request is still there")
	default:
	}
	leave()
	select {
	case <-gone:
	case <-time.After(time.Second):
		t.Fatal("nobody is left")
	}
}

// While a long request ends, the others are still served.
func TestLinger(t *testing.T) {
	p := start(t)
	hold, began := make(chan struct{}), make(chan struct{})
	r := webRoute(freePort(t), site(t, "a", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/long" {
			close(began)
			<-hold
		}
		_, _ = io.WriteString(w, "a")
	}))
	p.Set([]traffic.Route{r})
	ready(t, p, 1)
	long := make(chan int, 1)
	go func() {
		resp, err := http.Get("http://" + address(r) + "/long") //nolint:noctx // a test
		if err != nil {
			long <- 0
			return
		}
		_ = resp.Body.Close()
		long <- resp.StatusCode
	}()
	<-began
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() { p.linger(ctx); close(done) }()
	time.Sleep(50 * time.Millisecond)
	if _, status := get(t, http.DefaultClient, "http://"+address(r)); status != http.StatusOK {
		t.Fatalf("a visitor got %d", status)
	}
	select {
	case <-done:
		t.Fatal("it did not wait for the long request")
	default:
	}
	close(hold)
	if status := <-long; status != http.StatusOK {
		t.Fatalf("the long request got %d", status)
	}
	<-done
}

// The first visitor after a start waits for the first check.
func TestWarmUp(t *testing.T) {
	p := start(t)
	r := webRoute(freePort(t), site(t, "a", nil))
	p.Set([]traffic.Route{r})
	if _, status := get(t, http.DefaultClient, "http://"+address(r)); status != http.StatusOK {
		t.Fatalf("the first visitor got %d", status)
	}
}

// A visitor who waited during a restart is served as soon as the port opens.
func TestListenKnowsItsRoutes(t *testing.T) {
	p := New(slog.New(slog.DiscardHandler))
	r := p.newRoute(traffic.Route{ID: "one", Host: "example.org", Protocol: traffic.HTTP})
	open, err := p.listen("127.0.0.1:0", &wish{protocol: traffic.HTTP, routes: []*route{r}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = open.server.Close() })
	if got, _, _ := open.route("example.org", "127.0.0.1"); got != r {
		t.Fatal("the port opened before it knew its routes")
	}
}

// A visitor accepted just before the end has an answer.
func TestEndAnswersWhoWasAccepted(t *testing.T) {
	p := New(slog.New(slog.DiscardHandler))
	open, err := p.listen("127.0.0.1:0", &wish{protocol: traffic.HTTP})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.Dial("tcp", open.listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		open.hall.mu.Lock()
		n := len(open.hall.waiting)
		open.hall.mu.Unlock()
		if n == 1 {
			break
		}
		if time.Now().After(end) {
			t.Fatal("not accepted")
		}
	}
	p.end(open)
	time.Sleep(50 * time.Millisecond)
	if _, err := io.WriteString(conn, "GET / HTTP/1.1\r\nHost: example.org\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	answer := make([]byte, 12)
	if _, err := io.ReadFull(conn, answer); err != nil || string(answer) != "HTTP/1.1 404" {
		t.Fatalf("%q, %v", answer, err)
	}
	p.ending.Wait()
}
