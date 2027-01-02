package proxy

import (
	"context"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
)

const (
	// lastRequests is what the requests that came just before a restart have left, once
	// nobody is accepted any more: the visitors that wait are waiting for them.
	lastRequests = 3 * time.Second
	// warmUp is how long the first visitors after a start wait for the first check of an
	// instance.
	warmUp = 5 * time.Second
	glance = 20 * time.Millisecond
	// greeting is how long a visitor who has just been accepted has to say what they want.
	greeting = time.Second
)

// crowd counts the requests in progress, and tells apart those that were there when
// the server started to stop.
type crowd struct {
	mu    sync.Mutex
	late  bool // from now on, a request is a late one
	early int
	gone  chan struct{} // closed once late and no early one is left
}

func (c *crowd) enter() (leave func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.late {
		return func() {}
	}
	c.early++
	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.early--
		if c.late && c.early == 0 {
			close(c.gone)
		}
	}
}

// turn makes late all that comes next, and returns what closes after the others.
func (c *crowd) turn() <-chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.late {
		c.late, c.gone = true, make(chan struct{})
		if c.early == 0 {
			close(c.gone)
		}
	}
	return c.gone
}

func (p *Proxy) counted(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer p.crowd.enter()()
		next(w, r)
	})
}

// hall holds the connections accepted that have not asked for anything yet. The
// server of Go closes them without an answer once it stops.
type hall struct {
	mu      sync.Mutex
	waiting map[net.Conn]struct{}
}

type connKey struct{}

func withConn(ctx context.Context, conn net.Conn) context.Context {
	return context.WithValue(access.OpeningNow(ctx), connKey{}, conn)
}

func (h *hall) watch(conn net.Conn, state http.ConnState) {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch state {
	case http.StateNew:
		if h.waiting == nil {
			h.waiting = map[net.Conn]struct{}{}
		}
		h.waiting[conn] = struct{}{}
	case http.StateClosed, http.StateHijacked:
		delete(h.waiting, conn)
	}
}

// leave notes that a connection has reached a handler, which the server waits for.
func (h *hall) leave(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if conn, ok := r.Context().Value(connKey{}).(net.Conn); ok {
			h.mu.Lock()
			delete(h.waiting, conn)
			h.mu.Unlock()
		}
		next(w, r)
	}
}

// empty waits until nobody is left, for a time.
func (h *hall) empty(limit time.Duration) {
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(glance) {
		h.mu.Lock()
		left := len(h.waiting)
		h.mu.Unlock()
		if left == 0 {
			return
		}
	}
}

// linger goes on serving everybody until the long requests are over, when the
// listeners outlive this process: only then does it stop accepting. Otherwise one
// download would make every other visitor wait.
func (p *Proxy) linger(ctx context.Context) {
	end := time.Now().Add(lastRequests)
	if until, ok := ctx.Deadline(); ok {
		end = until
	}
	ctx, cancel := context.WithDeadline(ctx, end.Add(-lastRequests))
	defer cancel()
	select {
	case <-p.crowd.turn():
	case <-ctx.Done():
	}
}

// warm lets the first visitors after a start wait for the first check, instead of
// telling them that the site is not available.
func (p *pool) warm(ctx context.Context) {
	for ctx.Err() == nil {
		p.mu.Lock()
		hope := time.Now().Before(p.patience) && !p.usable() && p.checking()
		p.mu.Unlock()
		if !hope {
			return
		}
		select {
		case <-ctx.Done():
		case <-time.After(glance):
		}
	}
}
