package core

import (
	"context"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/nodeupdate"
	"github.com/DIGYSKY/virtualfleet/internal/release"
	"github.com/DIGYSKY/virtualfleet/internal/version"
)

const (
	updatesKey = "updates"

	updatesEvery = 24 * time.Hour
	updatesRetry = 6 * time.Hour // after a failure
	updatesCheck = 10 * time.Minute
	// updatesFresh is how long an answer is good enough for someone who asks again.
	updatesFresh = 10 * time.Second
)

// Updates tells which version runs, and whether a newer one was published.
type Updates struct {
	Version, Commit string
	Published       bool   // else it was built by hand, and cannot be compared
	Latest          string // empty until it is known
	Available       bool
	Repository      bool // apt follows the repository of VirtualFleet on this node
	Automatic       bool
	CheckedAt       time.Time // when Latest was read
	Error           string    // why the last look failed
	Installable     bool      // this node can install it by itself
	Attempt         *nodeupdate.Attempt
}

// seenRelease is what the last looks gave.
type seenRelease struct {
	Latest    string    `json:"latest"`
	CheckedAt time.Time `json:"checked_at"`
	TriedAt   time.Time `json:"tried_at"`
	Error     string    `json:"error"`
}

func (s seenRelease) due(now time.Time) bool {
	wait := updatesEvery
	if s.Error != "" {
		wait = updatesRetry
	}
	// A clock that was ahead must not stop the looks.
	return now.Sub(s.TriedAt) >= wait || s.TriedAt.After(now)
}

// updater looks for new versions of VirtualFleet, and follows their installation.
type updater struct {
	service *Service
	log     *slog.Logger
	source  string // the file that makes apt follow the repository
	early   chan struct{}
	lock    sync.Mutex // one look at a time

	asked    atomic.Bool   // someone is asking for an installation
	begun    chan struct{} // one has begun
	recorded time.Time     // the end of the last one that the audit log knows
}

func newUpdater(s *Service, log *slog.Logger) *updater {
	return &updater{service: s, log: log, source: release.SourceFile, early: make(chan struct{}, 1), begun: make(chan struct{}, 1)}
}

func (u *updater) run(ctx context.Context) {
	if u.service.ReleaseSite == "" {
		return
	}
	for ctx.Err() == nil {
		if err := u.lookIfDue(ctx); err != nil && ctx.Err() == nil {
			u.log.Error("cannot remember the last version of VirtualFleet", "error", err)
		}
		waitFor(ctx, u.early, updatesCheck)
	}
}

func (u *updater) lookIfDue(ctx context.Context) error {
	settings, err := u.service.Settings(ctx)
	if err != nil || !settings.CheckUpdates {
		return err
	}
	return u.look(ctx, seenRelease.due)
}

// look asks for the last version, if what is known already makes it necessary.
func (u *updater) look(ctx context.Context, necessary func(seenRelease, time.Time) bool) error {
	u.lock.Lock()
	defer u.lock.Unlock()
	var seen seenRelease
	if err := u.service.store.Setting(ctx, updatesKey, &seen); err != nil {
		return err
	}
	now := time.Now().UTC()
	if !necessary(seen, now) {
		return nil
	}
	latest, err := release.Latest(ctx, u.service.ReleaseSite)
	if ctx.Err() != nil {
		return ctx.Err() // nobody waits any more: this says nothing about the site
	}
	seen.TriedAt, seen.Error = now, ""
	if err != nil {
		seen.Error = err.Error()
		u.log.Info("cannot look for a new version of VirtualFleet", "error", err)
	} else {
		seen.Latest, seen.CheckedAt = latest, now
	}
	return u.service.store.SetSetting(ctx, updatesKey, seen)
}

// Updates returns what is known, without asking anyone.
func (s *Service) Updates(ctx context.Context) (Updates, error) {
	settings, err := s.Settings(ctx)
	if err != nil {
		return Updates{}, err
	}
	var seen seenRelease
	if err := s.store.Setting(ctx, updatesKey, &seen); err != nil {
		return Updates{}, err
	}
	_, missing := os.Stat(s.updater.source)
	node, err := s.agent.NodeUpdate(ctx)
	if err != nil { // the rest still counts
		s.updater.log.Error("cannot read the state of the last update", "error", err)
	}
	return Updates{
		Version: s.version, Commit: version.Commit(), Published: release.Published(s.version),
		Latest: seen.Latest, Available: release.Newer(seen.Latest, s.version), Repository: missing == nil,
		Automatic: settings.CheckUpdates, CheckedAt: seen.CheckedAt, Error: seen.Error,
		Installable: node.Ready && release.Published(s.version), Attempt: worthTelling(node.Attempt, s.version),
	}, nil
}

// CheckUpdates looks for a new version now, even when the daily look is off.
func (s *Service) CheckUpdates(ctx context.Context) (Updates, error) {
	if s.ReleaseSite != "" {
		err := s.updater.look(ctx, func(seen seenRelease, now time.Time) bool {
			since := now.Sub(seen.CheckedAt)
			return seen.Error != "" || since < 0 || since >= updatesFresh
		})
		if err != nil {
			return Updates{}, err
		}
	}
	return s.Updates(ctx)
}
