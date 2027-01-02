package core

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// newIdle returns a service that does not run, so that a test decides when it looks.
func newIdle(t *testing.T, version string) *Service {
	t.Helper()
	n := newNode(t)
	return New(n.state, n.past, n.seen, n.local, n.authority, version, slog.New(slog.DiscardHandler))
}

func TestUpdates(t *testing.T) {
	n := newIdle(t, "v1.0.0")
	var asked atomic.Int32
	latest := "1.0.1"
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		_, _ = fmt.Fprintf(w, "Package: virtualfleet\nVersion: %s\n", latest)
	}))
	defer site.Close()
	n.ReleaseSite = site.URL
	n.updater.source = filepath.Join(t.TempDir(), "virtualfleet.sources")
	age := func(d time.Duration) {
		t.Helper()
		var seen seenRelease
		if err := n.store.Setting(t.Context(), updatesKey, &seen); err != nil {
			t.Fatal(err)
		}
		seen.CheckedAt, seen.TriedAt = seen.CheckedAt.Add(-d), seen.TriedAt.Add(-d)
		if err := n.store.SetSetting(t.Context(), updatesKey, seen); err != nil {
			t.Fatal(err)
		}
	}
	look := func(want int32) {
		t.Helper()
		if err := n.updater.lookIfDue(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := asked.Load(); got != want {
			t.Errorf("asked %d times, want %d", got, want)
		}
	}

	if u, err := n.Updates(t.Context()); err != nil || !u.Published || !u.Automatic || u.Latest != "" || u.Available || !u.CheckedAt.IsZero() {
		t.Errorf("before any look: %+v %v", u, err)
	}
	look(1)
	look(1) // once a day
	age(updatesEvery)
	look(2)
	u, err := n.Updates(t.Context())
	if err != nil || u.Latest != "1.0.1" || !u.Available || u.Repository || u.CheckedAt.IsZero() || u.Error != "" {
		t.Errorf("after a look: %+v %v", u, err)
	}

	// Nothing leaves the node once it is off, unless someone asks.
	if _, err := n.ChangeSettings(t.Context(), SettingsChange{CheckUpdates: new(false)}); err != nil {
		t.Fatal(err)
	}
	age(updatesEvery)
	look(2)
	for range 2 { // the second answer is still fresh
		if u, err := n.CheckUpdates(t.Context()); err != nil || u.Automatic || asked.Load() != 3 {
			t.Errorf("asked by hand: %+v %v, %d times", u, err, asked.Load())
		}
	}

	if err := os.WriteFile(n.updater.source, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for version, want := range map[string]Updates{
		"v1.0.1":  {Published: true},
		"91280a2": {}, // built by hand
	} {
		n.version = version
		if u, err := n.Updates(t.Context()); err != nil || u.Published != want.Published || u.Available || !u.Repository {
			t.Errorf("%s: %+v %v", version, u, err)
		}
	}
}

func TestUpdatesWithoutTheInternet(t *testing.T) {
	n := newIdle(t, "v1.0.0")
	if _, err := n.CheckUpdates(t.Context()); err != nil {
		t.Errorf("without a site: %v", err)
	}
	site := httptest.NewServer(http.NotFoundHandler())
	site.Close()
	n.ReleaseSite = site.URL
	known := seenRelease{Latest: "1.0.1", CheckedAt: time.Now().Add(-48 * time.Hour).UTC(), TriedAt: time.Now().Add(-48 * time.Hour).UTC()}
	if err := n.store.SetSetting(t.Context(), updatesKey, known); err != nil {
		t.Fatal(err)
	}
	u, err := n.CheckUpdates(t.Context())
	if err != nil || u.Error == "" || !u.Available || !u.CheckedAt.Equal(known.CheckedAt) {
		t.Errorf("what was known is lost: %+v %v", u, err)
	}
	var seen seenRelease
	if err := n.store.Setting(t.Context(), updatesKey, &seen); err != nil {
		t.Fatal(err)
	}
	for wait, want := range map[time.Duration]bool{time.Hour: false, updatesRetry: true, -time.Hour: true} {
		if got := seen.due(seen.TriedAt.Add(wait)); got != want {
			t.Errorf("due after %s: %t", wait, got)
		}
	}
}
