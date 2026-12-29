// Package session keeps the browsers that are logged in, and ends the requests
// in progress of whoever loses their rights.
package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// CookieName is locked by its prefix to HTTPS, this host and every path.
const CookieName = "__Host-virtualfleet"

const (
	lifetime    = 12 * time.Hour
	idle        = 2 * time.Hour // without any request, nor one in progress such as the events
	maxSessions = 1000
	// maxBound is how many requests an account or a token can have in progress. An open
	// tab holds a few.
	maxBound = 200
)

var (
	// ErrChanged means that the rights of someone may have changed: see Bind.
	ErrChanged = errors.New("the rights have changed")
	// ErrTooMany means that an account has too many requests in progress.
	ErrTooMany = errors.New("too many requests in progress")
)

// Store keeps the sessions across a restart, without what is in their cookies.
type Store interface {
	Sessions(ctx context.Context, now time.Time) ([]store.Session, error)
	AddSession(ctx context.Context, s store.Session, now time.Time) error
	RenewSession(ctx context.Context, hash string, epoch int64) error
	DeleteSession(ctx context.Context, hash string) error
}

// Sessions keeps who is logged in.
type Sessions struct {
	store Store
	mu    sync.Mutex
	open  map[string]*Session // by the hash of the content of the cookie
	bound map[*binding]struct{}
	cuts  int // how many times Cut was called
}

// Who is who opened a session: an account, or the administration token when
// AccountID is empty.
type Who struct {
	AccountID string
	// Epoch is the one of the account, or of the token, at the login. The session
	// is worth nothing once it has another one.
	Epoch int64
}

// Session is one logged-in browser.
type Session struct {
	Who
	Expires time.Time

	hash  string
	used  time.Time       // the last time
	busy  int             // requests in progress
	ended context.Context // canceled when the session is closed or expires
	end   context.CancelFunc
}

type binding struct {
	ids    []string // of the account and of the token
	cancel context.CancelFunc
}

// New returns the sessions that were open when the server stopped.
func New(ctx context.Context, from Store) (*Sessions, error) {
	s := &Sessions{store: from, open: map[string]*Session{}, bound: map[*binding]struct{}{}}
	list, err := from.Sessions(ctx, time.Now())
	if err != nil {
		return nil, err
	}
	for _, kept := range list {
		s.open[kept.Hash] = begin(kept.Hash, Who{AccountID: kept.AccountID, Epoch: kept.Epoch}, kept.ExpiresAt)
	}
	return s, nil
}

func begin(hash string, who Who, expires time.Time) *Session {
	s := &Session{Who: who, Expires: expires, hash: hash, used: time.Now()}
	s.ended, s.end = context.WithDeadline(context.Background(), expires)
	return s
}

func hashOf(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// Open starts a session and gives its cookie to w. It closes the one that the
// request had.
func (s *Sessions) Open(w http.ResponseWriter, r *http.Request, who Who) (Session, error) {
	ctx, now, secret := context.WithoutCancel(r.Context()), time.Now(), rand.Text()
	opened := begin(hashOf(secret), who, now.Add(lifetime))
	err := s.store.AddSession(ctx, store.Session{Hash: opened.hash, AccountID: who.AccountID, Epoch: who.Epoch, ExpiresAt: opened.Expires}, now)
	if err != nil {
		opened.end()
		return Session{}, err
	}
	for _, hash := range s.replace(r, opened) {
		if err := s.store.DeleteSession(ctx, hash); err != nil {
			return Session{}, err
		}
	}
	http.SetCookie(w, cookie(secret, int(lifetime.Seconds())))
	return *opened, nil
}

// replace adds a session and returns the ones that it closed.
func (s *Sessions) replace(r *http.Request, opened *Session) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	closed := s.forget(r)
	var oldest *Session
	for hash, other := range s.open {
		if other.ended.Err() != nil {
			other.end()
			delete(s.open, hash)
		} else if oldest == nil || other.Expires.Before(oldest.Expires) {
			oldest = other
		}
	}
	if len(s.open) >= maxSessions {
		oldest.end()
		delete(s.open, oldest.hash)
		closed = append(closed, oldest.hash)
	}
	s.open[opened.hash] = opened
	return closed
}

// Of returns the session of a request, if it is still open.
func (s *Sessions) Of(r *http.Request) (Session, bool) {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return Session{}, false
	}
	s.mu.Lock()
	found := s.open[hashOf(c.Value)]
	if found == nil || found.ended.Err() != nil {
		s.mu.Unlock()
		return Session{}, false
	}
	if found.busy == 0 && time.Since(found.used) > idle {
		s.forget(r)
		s.mu.Unlock()
		// Without this, it would come back with a restart. It is closed either way.
		_ = s.store.DeleteSession(context.WithoutCancel(r.Context()), found.hash)
		return Session{}, false
	}
	found.used = time.Now()
	out := *found
	s.mu.Unlock()
	return out, true
}

// Renew keeps a session open although the epoch of its account has changed.
func (s *Sessions) Renew(ctx context.Context, current Session, epoch int64) error {
	s.mu.Lock()
	if found := s.open[current.hash]; found != nil {
		found.Epoch = epoch
	}
	s.mu.Unlock()
	return s.store.RenewSession(context.WithoutCancel(ctx), current.hash, epoch)
}

// Close ends the session of a request and removes its cookie. It tells whether
// there was one.
func (s *Sessions) Close(w http.ResponseWriter, r *http.Request) (bool, error) {
	s.mu.Lock()
	closed := s.forget(r)
	s.mu.Unlock()
	http.SetCookie(w, cookie("", -1))
	for _, hash := range closed {
		if err := s.store.DeleteSession(context.WithoutCancel(r.Context()), hash); err != nil {
			return true, err // it would come back with a restart
		}
	}
	return len(closed) > 0, nil
}

// forget must be called with the lock held. It returns what it closed.
func (s *Sessions) forget(r *http.Request) []string {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return nil
	}
	hash := hashOf(c.Value)
	if s.open[hash] == nil {
		return nil
	}
	s.open[hash].end()
	delete(s.open, hash)
	return []string{hash}
}

// Cuts counts the calls to Cut: see Bind.
func (s *Sessions) Cuts() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cuts
}

// Bind returns a context that also ends when Cut is called for one of the ids,
// and with the session, if there is one. An event stream or a console thus never
// outlives the rights it was opened with. The caller must read Cuts before these
// rights: Bind answers ErrChanged when they may have changed since. The first id is the
// one whose requests are limited.
func (s *Sessions) Bind(ctx context.Context, cuts int, current *Session, ids ...string) (context.Context, context.CancelFunc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cuts != cuts {
		return nil, nil, ErrChanged
	}
	if len(ids) > 0 {
		bound := 0
		for b := range s.bound {
			if slices.Contains(b.ids, ids[0]) {
				bound++
			}
		}
		if bound >= maxBound {
			return nil, nil, ErrTooMany
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	b := &binding{ids: ids, cancel: cancel}
	s.bound[b] = struct{}{}
	stop := func() bool { return true }
	var kept *Session
	if current != nil {
		stop = context.AfterFunc(current.ended, cancel)
		if kept = s.open[current.hash]; kept != nil {
			kept.busy++
		}
	}
	return ctx, func() {
		stop()
		cancel()
		s.mu.Lock()
		defer s.mu.Unlock()
		if _, still := s.bound[b]; still && kept != nil {
			kept.busy--
			kept.used = time.Now()
		}
		delete(s.bound, b)
	}, nil
}

// Cut ends the requests in progress that are bound to an account or a token.
func (s *Sessions) Cut(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cuts++
	for b := range s.bound {
		if slices.Contains(b.ids, id) {
			b.cancel()
		}
	}
}

func cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name: CookieName, Value: value, Path: "/", MaxAge: maxAge,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	}
}
