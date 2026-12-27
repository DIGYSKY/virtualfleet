package core

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	subscriberBuffer = 256
	keptEvents       = 1000
	saveEvery        = time.Second
)

// hub sends events to whoever listens, and remembers the latest ones. The state
// only keeps these, a little later: it is not a log (ADR-0007).
type hub struct {
	mu          sync.Mutex
	unsaved     []store.Event
	wake        chan struct{} // there is something to save
	closed      bool
	subscribers map[chan Event]struct{}
	recent      []Event // oldest first
}

func newHub() *hub {
	return &hub{subscribers: map[chan Event]struct{}{}, wake: make(chan struct{}, 1)}
}

func (h *hub) publish(e Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if e.Kind == InstanceEvent && e.Action != instance.InsideChanged { // which says nothing to a person
		if len(h.recent) == keptEvents {
			h.recent = slices.Delete(h.recent, 0, keptEvents/10)
		}
		h.recent = append(h.recent, e)
		h.unsaved = append(h.unsaved, store.Event{Time: e.Time, Kind: e.Type, Instance: e.Instance, Action: e.Action})
		select {
		case h.wake <- struct{}{}:
		default:
		}
	}
	for c := range h.subscribers {
		select {
		case c <- e:
		default:
			// Too slow. Cutting it off tells it to start afresh, whereas
			// dropping one event would leave it wrong without knowing.
			h.remove(c)
		}
	}
}

// load reads the events from before the start.
func (h *hub) load(ctx context.Context, s store.Store) error {
	list, err := s.Events(ctx)
	if err != nil {
		return err
	}
	past := make([]Event, 0, len(list))
	for _, e := range list {
		past = append(past, Event{Time: e.Time, Kind: InstanceEvent, Action: e.Action, Instance: e.Instance, Type: e.Kind})
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.recent = append(past, h.recent...)
	h.recent = h.recent[max(0, len(h.recent)-keptEvents):]
	return nil
}

// save records the events that come until ctx ends, a few at a time.
func (h *hub) save(ctx context.Context, s store.Store, log *slog.Logger) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-h.wake:
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(saveEvery):
			h.flush(ctx, s, log)
		}
	}
}

func (h *hub) flush(ctx context.Context, s store.Store, log *slog.Logger) {
	h.mu.Lock()
	events := h.unsaved
	h.unsaved = nil
	h.mu.Unlock()
	if len(events) == 0 {
		return
	}
	if err := s.AddEvents(ctx, events, keptEvents); err != nil {
		log.Warn("some events will be missing after a restart", "count", len(events), "error", err)
	}
}

// remove must be called with the lock held.
func (h *hub) remove(c chan Event) {
	if _, ok := h.subscribers[c]; ok {
		delete(h.subscribers, c)
		close(c)
	}
}

func (h *hub) subscribe(ctx context.Context) <-chan Event {
	c := make(chan Event, subscriberBuffer)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		close(c)
		return c
	}
	h.subscribers[c] = struct{}{}
	context.AfterFunc(ctx, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.remove(c)
	})
	return c
}

func (h *hub) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for c := range h.subscribers {
		h.remove(c)
	}
}

// latest returns the last events of an instance, newest first.
func (h *hub) latest(kind instance.Kind, name string, limit int) []Event {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []Event
	for _, e := range slices.Backward(h.recent) {
		if len(out) == limit {
			break
		}
		if e.Instance == name && e.Type == kind {
			out = append(out, e)
		}
	}
	return out
}
