package proxy

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

const (
	maxWait   = 30 * time.Second // in the queue
	startTime = 30 * time.Second // after which an instance that does not answer is failing
)

var (
	errNobody = errors.New("no instance is available")
	errFull   = errors.New("every instance is full")
)

// meter counts what goes through an entrypoint or an instance. All but the
// bytes is protected by the lock of the pool.
type meter struct {
	in, out  atomic.Uint64
	counters traffic.Counters
	active   int
	waiting  int
	changed  time.Time // when active or waiting last did
}

// settle adds up the time spent since the last change.
func (m *meter) settle(now time.Time) {
	if !m.changed.IsZero() {
		elapsed := now.Sub(m.changed).Seconds()
		m.counters.ActiveSeconds += float64(m.active) * elapsed
		m.counters.WaitingSeconds += float64(m.waiting) * elapsed
	}
	m.changed = now
}

func (m *meter) read(now time.Time) traffic.Counters {
	m.settle(now)
	c := m.counters
	c.In, c.Out = m.in.Load(), m.out.Load()
	return c
}

func (m *meter) add(o outcome) {
	m.counters.Requests++
	if o.failed {
		m.counters.Errors++
	}
	if o.rejected {
		m.counters.Rejected++
	}
	if o.latency > 0 {
		m.counters.Latency.Add(o.latency)
	}
}

// outcome is how a request ended.
type outcome struct {
	failed, rejected bool
	latency          time.Duration // 0 without an answer
}

// backend is one instance behind an entrypoint.
type backend struct {
	traffic.Backend
	token    string // names the instance in a cookie
	health   traffic.Health
	failure  string
	since    time.Time // when it came, or started again
	draining bool
	credit   int // of the weighted algorithm
	meter    meter

	recheck chan struct{}
	stop    context.CancelFunc // ends its health check
}

func (b *backend) available() bool { return b.health == traffic.Ready && !b.draining && !b.Paused }

// pool shares the requests of an entrypoint between its instances.
type pool struct {
	mu       sync.Mutex
	rules    traffic.Rules
	backends []*backend
	last     int // position of the last one chosen
	waiters  []*waiter
	meter    meter
	patience time.Time // until when a visitor waits for the first check
}

type waiter struct {
	key   string
	tried []*backend
	turn  chan turn // holds one
}

type turn struct {
	backend *backend
	err     error
}

func tokenOf(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:8])
}

// acquire takes a place on an instance, which release gives back. It waits when
// they are all full and the rules say so. key is what the Sticky algorithm
// follows, tried the instances that have just refused this request.
func (p *pool) acquire(ctx context.Context, key string, tried []*backend) (*backend, error) {
	p.warm(ctx)
	p.mu.Lock()
	b, err := p.pick(key, tried)
	if !errors.Is(err, errFull) || p.rules.Over != traffic.Queue || len(p.waiters) >= p.rules.Queue {
		if err == nil {
			p.occupy(b)
		}
		p.mu.Unlock()
		return b, err
	}
	w := &waiter{key: key, tried: tried, turn: make(chan turn, 1)}
	p.waiters = append(p.waiters, w)
	p.meter.settle(time.Now())
	p.meter.waiting++
	p.mu.Unlock()

	timer := time.NewTimer(maxWait)
	defer timer.Stop()
	select {
	case t := <-w.turn:
		return t.backend, t.err
	case <-timer.C:
		err = errFull
	case <-ctx.Done():
		err = ctx.Err()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if i := slices.Index(p.waiters, w); i >= 0 {
		p.unqueue(i)
		return nil, err
	}
	// Its turn came at the same moment.
	if t := <-w.turn; t.backend != nil {
		p.leave(t.backend)
	}
	return nil, err
}

// The methods below must be called with the lock held.

func (p *pool) usable() bool { return slices.ContainsFunc(p.backends, (*backend).available) }

func (p *pool) checking() bool {
	return slices.ContainsFunc(p.backends, func(b *backend) bool {
		return b.health == traffic.Checking && b.failure == "" && !b.draining && !b.Paused
	})
}

func (p *pool) unqueue(i int) {
	p.meter.settle(time.Now())
	p.meter.waiting--
	p.waiters = slices.Delete(p.waiters, i, i+1)
}

func (p *pool) occupy(b *backend) {
	now := time.Now()
	for _, m := range []*meter{&b.meter, &p.meter} {
		m.settle(now)
		m.active++
	}
}

// leave frees a place, which may be the turn of another request.
func (p *pool) leave(b *backend) {
	now := time.Now()
	for _, m := range []*meter{&b.meter, &p.meter} {
		m.settle(now)
		m.active--
	}
	p.advance()
}

// advance serves those who wait, in order.
func (p *pool) advance() {
	for i := 0; i < len(p.waiters); {
		w := p.waiters[i]
		b, err := p.pick(w.key, w.tried)
		if errors.Is(err, errFull) {
			if p.rules.Algorithm != traffic.Sticky {
				return // full for this one, full for all
			}
			i++
			continue
		}
		p.unqueue(i)
		if err == nil {
			p.occupy(b)
		}
		w.turn <- turn{b, err}
	}
}

func (p *pool) full(b *backend) bool {
	return p.rules.MaxActive > 0 && b.meter.active >= p.rules.MaxActive
}

// pick chooses an instance, without taking the place.
func (p *pool) pick(key string, tried []*backend) (*backend, error) {
	var up, free []*backend
	for i := range p.backends { // from the one after the last, so that equals take turns
		b := p.backends[(p.last+1+i)%len(p.backends)]
		if !b.available() || slices.Contains(tried, b) {
			continue
		}
		up = append(up, b)
		if !p.full(b) {
			free = append(free, b)
		}
	}
	if len(up) == 0 {
		return nil, errNobody
	}
	if p.rules.Algorithm == traffic.Sticky && key != "" {
		if b := follow(key, up); b != nil {
			if p.full(b) {
				return nil, errFull
			}
			return b, nil
		}
	}
	if len(free) == 0 {
		return nil, errFull
	}
	var chosen *backend
	switch p.rules.Algorithm {
	case traffic.RoundRobin:
		chosen = free[0]
	case traffic.Weighted:
		// The smooth weighted round robin of nginx.
		total := 0
		for _, b := range free {
			b.credit += b.Weight
			total += b.Weight
			if chosen == nil || b.credit > chosen.credit {
				chosen = b
			}
		}
		chosen.credit -= total
	default:
		chosen = slices.MinFunc(free, func(a, b *backend) int { return a.meter.active - b.meter.active })
	}
	p.last = slices.Index(p.backends, chosen)
	return chosen, nil
}

const addressKey = "address:" // before a source address, which is no cookie

// follow finds the instance of a visitor. A cookie names it. An address is
// ranked with each instance, so that few visitors move when one comes or goes.
func follow(key string, up []*backend) *backend {
	if len(key) < len(addressKey) || key[:len(addressKey)] != addressKey {
		i := slices.IndexFunc(up, func(b *backend) bool { return b.token == key })
		if i < 0 {
			return nil
		}
		return up[i]
	}
	var best *backend
	var highest uint64
	for _, b := range up {
		sum := sha256.Sum256([]byte(b.token + key))
		if score := binary.BigEndian.Uint64(sum[:]); best == nil || score > highest {
			best, highest = b, score
		}
	}
	return best
}

// release gives back the place of a request, with its outcome.
func (p *pool) release(b *backend, o outcome) {
	p.mu.Lock()
	defer p.mu.Unlock()
	b.meter.add(o)
	p.meter.add(o)
	p.leave(b)
}

// abandon gives back the place of a request that another instance will get.
func (p *pool) abandon(b *backend) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.leave(b)
}

// refused counts a request that no instance got.
func (p *pool) refused(o outcome) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.meter.add(o)
}

// failed takes out an instance that does not accept connections, until its next
// health check.
func (p *pool) failed(b *backend, reason error) {
	p.setHealth(b, traffic.Failing, reason.Error())
	select {
	case b.recheck <- struct{}{}:
	default:
	}
}

func (p *pool) setHealth(b *backend, h traffic.Health, failure string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if h == traffic.Failing && b.health == traffic.Checking && time.Since(b.since) < startTime {
		h = traffic.Checking
	}
	b.health, b.failure = h, failure
	p.advance()
}

func (p *pool) healthOf(b *backend) traffic.Health {
	p.mu.Lock()
	defer p.mu.Unlock()
	return b.health
}

func (p *pool) reading(now time.Time) traffic.Reading {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := traffic.Reading{Time: now.UTC(), Active: p.meter.active, Waiting: p.meter.waiting, Counters: p.meter.read(now)}
	for _, b := range p.backends {
		out.Backends = append(out.Backends, traffic.BackendReading{
			ID: b.ID, Health: b.health, Failure: b.failure, Draining: b.draining, Active: b.meter.active, Counters: b.meter.read(now),
		})
	}
	return out
}
