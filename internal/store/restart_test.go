package store

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func TestSessions(t *testing.T) {
	s, _ := temporary(t)
	ctx, now := t.Context(), time.Now()
	must(t, s.CreateAccount(ctx, Account{ID: "a", Name: "camille", Role: access.Viewer, Password: "x", CreatedAt: now}, "", false))
	must(t, s.AddSession(ctx, Session{Hash: "old", ExpiresAt: now.Add(-time.Second)}, now.Add(-time.Hour)))
	must(t, s.AddSession(ctx, Session{Hash: "token", Epoch: -5, ExpiresAt: now.Add(time.Hour)}, now))
	must(t, s.AddSession(ctx, Session{Hash: "mine", AccountID: "a", Epoch: 1, ExpiresAt: now.Add(time.Hour)}, now))
	if err := s.AddSession(ctx, Session{Hash: "x", AccountID: "gone", ExpiresAt: now.Add(time.Hour)}, now); !errors.Is(err, ErrNotFound) {
		t.Errorf("a session of nobody: %v", err)
	}
	must(t, s.RenewSession(ctx, "mine", 2))
	must(t, s.RenewSession(ctx, "closed", 2))
	list, err := s.Sessions(ctx, now.Add(-time.Hour)) // the expired one is really gone
	if err != nil || len(list) != 2 {
		t.Fatalf("sessions = %+v %v", list, err)
	}
	for _, one := range list {
		if one.Hash == "mine" && (one.AccountID != "a" || one.Epoch != 2) || one.Hash == "token" && (one.AccountID != "" || one.Epoch != -5) {
			t.Errorf("session = %+v", one)
		}
	}
	must(t, s.DeleteSession(ctx, "token"))
	must(t, s.DeleteSession(ctx, "token"))
	must(t, s.DeleteAccount(ctx, "a"))
	if list, err := s.Sessions(ctx, now); err != nil || len(list) != 0 {
		t.Errorf("what is left = %+v %v", list, err)
	}
}

func TestEventsAreLimited(t *testing.T) {
	s, _ := temporary(t)
	at := time.Now().UTC().Truncate(time.Millisecond)
	for n := range 4 {
		must(t, s.AddEvents(t.Context(), []Event{
			{Time: at, Kind: instance.VM, Instance: "vm", Action: fmt.Sprintf("a%d", n)}, {Time: at, Kind: instance.VM, Instance: "vm", Action: fmt.Sprintf("b%d", n)},
		}, 3))
	}
	list, err := s.Events(t.Context())
	if err != nil || len(list) != 3 || list[0] != (Event{Time: at, Kind: instance.VM, Instance: "vm", Action: "b2"}) || list[2].Action != "b3" {
		t.Errorf("events = %+v %v", list, err)
	}
}
