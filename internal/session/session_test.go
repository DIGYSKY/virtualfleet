package session

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// memory is a state that outlives the sessions of a test.
type memory map[string]store.Session

func (m memory) Sessions(context.Context, time.Time) ([]store.Session, error) {
	return slices.Collect(maps.Values(m)), nil
}

func (m memory) AddSession(_ context.Context, s store.Session, _ time.Time) error {
	m[s.Hash] = s
	return nil
}

func (m memory) RenewSession(_ context.Context, hash string, epoch int64) error {
	if s, ok := m[hash]; ok {
		s.Epoch = epoch
		m[hash] = s
	}
	return nil
}

func (m memory) DeleteSession(_ context.Context, hash string) error {
	delete(m, hash)
	return nil
}

func restarted(t *testing.T, m memory) *Sessions {
	t.Helper()
	s, err := New(t.Context(), m)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func empty(t *testing.T) *Sessions { return restarted(t, memory{}) }

func TestSessionsSurviveARestart(t *testing.T) {
	state := memory{}
	before := restarted(t, state)
	mine, closed := open(t, before, Who{AccountID: "a", Epoch: 1}), open(t, before, Who{AccountID: "b"})
	current, _ := before.Of(mine)
	if err := before.Renew(t.Context(), current, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := before.Close(httptest.NewRecorder(), closed); err != nil {
		t.Fatal(err)
	}
	cookie, _ := mine.Cookie(CookieName)
	if said := fmt.Sprint(state); len(state) != 1 || strings.Contains(said, cookie.Value) {
		t.Errorf("the state holds %s", said)
	}
	after := restarted(t, state)
	if now, ok := after.Of(mine); !ok || now.AccountID != "a" || now.Epoch != 2 || !now.Expires.Equal(current.Expires) {
		t.Errorf("session = %+v %t", now, ok)
	}
	if _, ok := after.Of(closed); ok {
		t.Error("a closed session came back")
	}
	// The hash is not a way in.
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.AddCookie(&http.Cookie{Name: CookieName, Value: hashOf(cookie.Value)})
	if _, ok := after.Of(r); ok {
		t.Error("the content of the state opens a session")
	}
}

func open(t *testing.T, s *Sessions, who Who) *http.Request {
	t.Helper()
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	if _, err := s.Open(w, r, who); err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Cookie", CookieName+"="+w.Result().Cookies()[0].Value) //nolint:bodyclose // a recorder
	return r
}

func bind(t *testing.T, s *Sessions, current *Session, ids ...string) context.Context {
	t.Helper()
	ctx, done, err := s.Bind(t.Context(), s.Cuts(), current, ids...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(done)
	return ctx
}

func TestSessionsExpire(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := empty(t)
		r := open(t, s, Who{AccountID: "a", Epoch: 2})
		current, ok := s.Of(r)
		if !ok || current.AccountID != "a" || current.Epoch != 2 {
			t.Fatalf("the session is not open: %+v", current)
		}
		bound := bind(t, s, &current)
		time.Sleep(lifetime - time.Second)
		if _, ok := s.Of(r); !ok || bound.Err() != nil {
			t.Error("the session ended too early")
		}
		time.Sleep(2 * time.Second)
		if _, ok := s.Of(r); ok || bound.Err() == nil {
			t.Error("the session outlived its lifetime")
		}
	})
}

func TestSessionsAreLimited(t *testing.T) {
	s := empty(t)
	first := open(t, s, Who{})
	for range maxSessions - 1 {
		open(t, s, Who{})
	}
	if _, ok := s.Of(first); !ok {
		t.Error("the first session was closed too early")
	}
	last := open(t, s, Who{})
	if _, ok := s.Of(last); !ok || len(s.open) != maxSessions {
		t.Errorf("%d sessions, the last one open: %t", len(s.open), ok)
	}
	if _, ok := s.Of(first); ok {
		t.Error("the oldest session is not the one that was closed")
	}
	for _, other := range s.open {
		other.end()
	}
}

func TestANewLoginReplacesTheSession(t *testing.T) {
	s := empty(t)
	r := open(t, s, Who{AccountID: "a"})
	old, _ := s.Of(r)
	if _, err := s.Open(httptest.NewRecorder(), r, Who{AccountID: "b"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Of(r); ok || old.ended.Err() == nil || len(s.open) != 1 {
		t.Errorf("the old session is still open, %d in all", len(s.open))
	}
}

func TestRenew(t *testing.T) {
	s := empty(t)
	r := open(t, s, Who{AccountID: "a", Epoch: 1})
	current, _ := s.Of(r)
	if err := s.Renew(t.Context(), current, 2); err != nil {
		t.Error(err)
	}
	if now, ok := s.Of(r); !ok || now.Epoch != 2 {
		t.Errorf("session = %+v", now)
	}
	if closed, err := s.Close(httptest.NewRecorder(), r); !closed || err != nil {
		t.Errorf("close: %t %v", closed, err)
	}
	if err := s.Renew(t.Context(), current, 3); err != nil { // too late, but harmless
		t.Error(err)
	}
	if _, ok := s.Of(r); ok {
		t.Error("the session came back")
	}
}

func TestCutEndsTheRequestsInProgress(t *testing.T) {
	s := empty(t)
	mine, token, other := bind(t, s, nil, "account"), bind(t, s, nil, "token", "account"), bind(t, s, nil, "other")
	before := s.Cuts()
	s.Cut("account")
	if mine.Err() == nil || token.Err() == nil || other.Err() != nil {
		t.Errorf("after the cut: %v %v %v", mine.Err(), token.Err(), other.Err())
	}
	// What was read before the cut may be out of date.
	if _, _, err := s.Bind(t.Context(), before, nil, "account"); !errors.Is(err, ErrChanged) {
		t.Errorf("a request was bound with rights read before the cut: %v", err)
	}
	_, done, err := s.Bind(t.Context(), s.Cuts(), nil)
	if err != nil {
		t.Fatal(err)
	}
	n := len(s.bound)
	if done(); len(s.bound) != n-1 {
		t.Error("a request that ended is still known")
	}
}

func TestASessionThatNobodyUsesEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := memory{}
		s := restarted(t, m)
		r := open(t, s, Who{AccountID: "a"})
		time.Sleep(idle - time.Minute)
		current, ok := s.Of(r)
		if !ok {
			t.Fatal("it ended too early")
		}
		_, done, err := s.Bind(t.Context(), s.Cuts(), &current, "a") // an open page
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * idle)
		if _, ok := s.Of(r); !ok {
			t.Error("it ended under an open page")
		}
		done()
		done() // harmless
		time.Sleep(idle - time.Minute)
		if _, ok := s.Of(r); !ok {
			t.Error("the time does not start when the page closes")
		}
		time.Sleep(idle + time.Minute)
		if _, ok := s.Of(r); ok || len(m) != 0 {
			t.Errorf("it is still open, %d kept", len(m))
		}
	})
}

func TestAnAccountHasSoManyRequests(t *testing.T) {
	s := empty(t)
	for range maxBound - 1 {
		bind(t, s, nil, "a")
	}
	_, done, err := s.Bind(t.Context(), s.Cuts(), nil, "a", "token")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Bind(t.Context(), s.Cuts(), nil, "a"); !errors.Is(err, ErrTooMany) {
		t.Errorf("one more: %v", err)
	}
	bind(t, s, nil, "b", "a") // someone else
	bind(t, s, nil)           // the administration token
	done()
	if _, _, err := s.Bind(t.Context(), s.Cuts(), nil, "c"); err != nil {
		t.Error(err)
	}
}
