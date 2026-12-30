package core

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestHeartbeat(t *testing.T) {
	var calls, status atomic.Int32
	status.Store(http.StatusOK)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(int(status.Load()))
		_, _ = io.WriteString(w, "ok")
	}))
	defer server.Close()
	n := newNode(t)
	change := func(c HeartbeatChange) error {
		_, err := n.ChangeSettings(t.Context(), SettingsChange{Heartbeat: &c})
		return err
	}
	read := func() Heartbeat {
		h, err := n.Heartbeat(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	if h := read(); h.Host != "" || h.EveryMinutes != 5 || calls.Load() != 0 {
		t.Fatalf("off by default: %+v, %d calls", h, calls.Load())
	}
	every, address := 1, server.URL+"/ping/s3cret"
	if err := change(HeartbeatChange{EveryMinutes: &every}); err == nil {
		t.Error("an interval without an address was kept")
	}
	status.Store(http.StatusNotFound)
	if err := change(HeartbeatChange{URL: &address}); err == nil || strings.Contains(err.Error(), "s3cret") || read().Host != "" {
		t.Errorf("an address that refuses was kept: %v", err)
	}
	status.Store(http.StatusOK)
	calls.Store(0)
	if err := change(HeartbeatChange{URL: &address, EveryMinutes: &every}); err != nil {
		t.Fatal(err)
	}
	h := read()
	if h.Host != strings.TrimPrefix(server.URL, "http://") || h.EveryMinutes != 1 || h.SentAt.IsZero() || calls.Load() != 1 {
		t.Errorf("kept = %+v, %d calls", h, calls.Load())
	}
	// The address is kept encrypted, and the next call waits for its time.
	if kept, err := n.store.Secret(t.Context(), heartbeatAddress); err != nil || kept != address {
		t.Errorf("secret = %q %v", kept, err)
	}
	left, err := n.heartbeat.turn(t.Context())
	if err != nil || left <= 0 || left > time.Minute || calls.Load() != 1 {
		t.Errorf("turn = %s %v, %d calls", left, err, calls.Load())
	}
	// A call that is refused shows in the settings, then goes away.
	late := func() {
		h := read()
		h.TriedAt = time.Now().Add(-2 * time.Minute)
		if err := n.store.SetSetting(t.Context(), heartbeatSetting, h); err != nil {
			t.Fatal(err)
		}
		if _, err := n.heartbeat.turn(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	status.Store(http.StatusInternalServerError)
	late()
	if h := read(); !strings.Contains(h.Error, "refuses the call") || strings.Contains(h.Error, "s3cret") || h.FailingSince.IsZero() {
		t.Errorf("failing = %+v", h)
	}
	status.Store(http.StatusOK)
	late()
	if h := read(); h.Error != "" || !h.FailingSince.IsZero() {
		t.Errorf("back = %+v", h)
	}
	// Stopping forgets the address.
	off := ""
	if err := change(HeartbeatChange{URL: &off}); err != nil {
		t.Fatal(err)
	}
	if kept, err := n.store.Secret(t.Context(), heartbeatAddress); err != nil || kept != "" || read().Host != "" || read().EveryMinutes != 1 {
		t.Errorf("off = %q %v %+v", kept, err, read())
	}
}
