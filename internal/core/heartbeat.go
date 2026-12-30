package core

import (
	"context"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/notify"
)

const (
	heartbeatSetting = "heartbeat"
	heartbeatAddress = "heartbeat-url" // a secret

	defaultHeartbeatMinutes = 5
	heartbeatIdle           = time.Hour // nothing to send: a change wakes it
)

// Heartbeat is a sign of life that a node sends to a monitor outside of it, which
// tells when it stops: a node that is off cannot tell anything.
type Heartbeat struct {
	Host         string    `json:"host"` // of the address: empty when there is none
	EveryMinutes int       `json:"every_minutes"`
	SentAt       time.Time `json:"sent_at,omitzero"` // the last one that went through
	TriedAt      time.Time `json:"tried_at,omitzero"`
	Error        string    `json:"error,omitempty"` // of the last one
	FailingSince time.Time `json:"failing_since,omitzero"`
}

// HeartbeatChange holds the new values. What is nil does not change.
type HeartbeatChange struct {
	URL          *string // empty to stop
	EveryMinutes *int
}

type heartbeat struct {
	service *Service
	log     *slog.Logger
	wake    chan struct{}
	lock    sync.Mutex // on the address and what is remembered
	ping    func(context.Context, string) error
}

func newHeartbeat(s *Service, log *slog.Logger) *heartbeat {
	return &heartbeat{service: s, log: log, wake: make(chan struct{}, 1), ping: notify.Ping}
}

// Heartbeat tells where the sign of life goes, and how it went.
func (s *Service) Heartbeat(ctx context.Context) (Heartbeat, error) {
	out := Heartbeat{EveryMinutes: defaultHeartbeatMinutes}
	err := s.store.Setting(ctx, heartbeatSetting, &out)
	return out, err
}

// changeHeartbeat keeps a new address once a first call went through.
func (s *Service) changeHeartbeat(ctx context.Context, change HeartbeatChange) error {
	h := s.heartbeat
	h.lock.Lock()
	defer h.lock.Unlock()
	state, err := s.Heartbeat(ctx)
	if err != nil {
		return err
	}
	kept, err := s.store.Secret(ctx, heartbeatAddress)
	if err != nil {
		return err
	}
	if n := change.EveryMinutes; n != nil {
		if *n < 1 || *n > maxMinutes {
			return invalid("the interval of the sign of life must be between 1 and %d minutes", maxMinutes)
		}
		state.EveryMinutes = *n
	}
	address := kept
	if change.URL != nil {
		address = strings.TrimSpace(*change.URL)
	}
	switch {
	case address == "" && change.URL == nil:
		return invalid("give the address to call first")
	case address == "":
		state = Heartbeat{EveryMinutes: state.EveryMinutes}
	case address != kept:
		if len(address) > maxCredential {
			return invalid("this address is too long")
		}
		if err := notify.CheckPing(address); err != nil {
			return invalid("%s", err)
		}
		if err := h.ping(ctx, address); err != nil {
			return invalid("nothing is kept: %s", err)
		}
		now := time.Now().UTC()
		state = Heartbeat{EveryMinutes: state.EveryMinutes, SentAt: now, TriedAt: now}
		u, err := url.Parse(address) // CheckPing has read it
		if err != nil {
			return err
		}
		state.Host = u.Host
	}
	if address != kept {
		if err := s.store.SetSecret(ctx, heartbeatAddress, address); err != nil {
			return err
		}
	}
	if err := s.store.SetSetting(ctx, heartbeatSetting, state); err != nil {
		return err
	}
	signal(h.wake)
	return nil
}

func (h *heartbeat) run(ctx context.Context) {
	for ctx.Err() == nil {
		wait, err := h.turn(ctx)
		if err != nil && ctx.Err() == nil {
			h.log.Error("cannot send the sign of life for now", "error", err)
			wait = senderCheck
		}
		waitFor(ctx, h.wake, wait)
	}
}

// due reads what there is to do: the address, and how long to wait before calling it.
func (h *heartbeat) due(ctx context.Context, now time.Time) (string, Heartbeat, time.Duration, error) {
	h.lock.Lock()
	defer h.lock.Unlock()
	state, err := h.service.Heartbeat(ctx)
	if err != nil {
		return "", state, 0, err
	}
	address, err := h.service.store.Secret(ctx, heartbeatAddress)
	if err != nil || address == "" {
		return "", state, heartbeatIdle, err
	}
	every := time.Duration(state.EveryMinutes) * time.Minute
	if state.TriedAt.After(now) { // the clock went back
		return address, state, 0, nil
	}
	return address, state, max(every-now.Sub(state.TriedAt), 0), nil
}

// turn calls the address when it is time, and says when to look again.
func (h *heartbeat) turn(ctx context.Context) (time.Duration, error) {
	address, state, left, err := h.due(ctx, time.Now().UTC())
	if err != nil || left > 0 {
		return left, err
	}
	failure := h.ping(ctx, address)
	if ctx.Err() != nil {
		return heartbeatIdle, nil // stopping
	}
	h.lock.Lock()
	defer h.lock.Unlock()
	// The address may have changed while it was called: this result is not about it.
	if now, err := h.service.store.Secret(ctx, heartbeatAddress); err != nil || now != address {
		return 0, err
	}
	if state, err = h.service.Heartbeat(ctx); err != nil {
		return 0, err
	}
	before := state.Error
	state.TriedAt = time.Now().UTC()
	if failure == nil {
		state.SentAt, state.Error, state.FailingSince = state.TriedAt, "", time.Time{}
	} else {
		state.Error = failure.Error()
		if state.FailingSince.IsZero() {
			state.FailingSince = state.TriedAt
		}
	}
	if err := h.service.store.SetSetting(ctx, heartbeatSetting, state); err != nil {
		return 0, err
	}
	if state.Error != before { // not at every call
		if failure != nil {
			h.log.Warn("the sign of life did not go through", "error", failure)
		} else {
			h.log.Info("the sign of life goes through again")
		}
		h.service.publish(SettingsEvent, "changed")
	}
	return time.Duration(state.EveryMinutes) * time.Minute, nil
}
