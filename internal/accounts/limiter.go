package accounts

import (
	"net/netip"
	"sync"
	"time"
)

const (
	maxFailures = 5
	blockedFor  = 15 * time.Minute
	maxKnown    = 10_000
)

// limiter counts the failed logins, of an address or of an account. An attempt
// is reserved before it is made: trying many at once does not help.
type limiter struct {
	mu    sync.Mutex
	known map[string]*failures
}

type failures struct {
	count    int
	underWay int
	until    time.Time // when the count is forgotten, moved by each failure
}

func newLimiter() *limiter { return &limiter{known: map[string]*failures{}} }

// attempt is one login under way. It ends with fail or with undo, and only the
// first of them counts.
type attempt struct {
	limiter *limiter
	of      *failures
	ended   bool
}

// try reserves an attempt. When there is none left, it says until when.
func (l *limiter) try(key string) (*attempt, time.Time, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	f := l.known[key]
	if f != nil && now.After(f.until) {
		f.count = 0
	}
	if f == nil {
		l.makeRoom(now)
		f = &failures{until: now}
		l.known[key] = f
	}
	if f.count >= maxFailures {
		return nil, f.until, false
	}
	if f.count+f.underWay >= maxFailures {
		return nil, now.Add(blockedFor), false // until the others end, at worst
	}
	f.underWay++
	return &attempt{limiter: l, of: f}, time.Time{}, true
}

func (l *limiter) makeRoom(now time.Time) {
	if len(l.known) < maxKnown {
		return
	}
	for key, f := range l.known {
		if f.underWay == 0 && now.After(f.until) {
			delete(l.known, key)
		}
	}
	for key, f := range l.known { // never those that are blocked, if possible
		if len(l.known) < maxKnown {
			return
		}
		if f.count < maxFailures {
			delete(l.known, key)
		}
	}
	for key := range l.known {
		if len(l.known) < maxKnown {
			return
		}
		delete(l.known, key)
	}
}

// undo gives the attempt back: nothing wrong was typed. The failures before
// stay, or someone could log in with their own account between two guesses at
// another.
func (a *attempt) undo() { a.end(false) }

// fail counts the attempt.
func (a *attempt) fail() { a.end(true) }

func (a *attempt) end(failed bool) {
	a.limiter.mu.Lock()
	defer a.limiter.mu.Unlock()
	if a.ended {
		return
	}
	a.ended = true
	a.of.underWay--
	if failed {
		a.of.count++
		a.of.until = time.Now().Add(blockedFor)
	}
}

// last tells whether the next attempt will be refused.
func (a *attempt) last() bool {
	a.limiter.mu.Lock()
	defer a.limiter.mu.Unlock()
	return a.of.count >= maxFailures
}

// network is what someone can hardly change: an IPv4 address, or the first half
// of an IPv6 one.
func network(address string) string {
	ip, err := netip.ParseAddr(address)
	if err != nil {
		return address
	}
	ip = ip.Unmap()
	if ip.Is4() {
		return ip.String()
	}
	const half = 64
	prefix, err := ip.WithZone("").Prefix(half)
	if err != nil {
		return address
	}
	return prefix.String()
}
