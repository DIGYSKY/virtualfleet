package core

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"log/slog"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/forge"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/source"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	watchEvery   = time.Minute
	watchPause   = 5 * time.Second // between two looks, whatever the hooks ask
	watchTimeout = time.Minute
	watchLimit   = 4                // repositories at once
	failingWait  = 10 * time.Minute // before an alert: a forge may restart
)

// preview is a version that is not final, such as v2.0.0-rc.1.
var preview = regexp.MustCompile(`^\D*\d+\.\d+(\.\d+)*-[0-9A-Za-z]`)

// watcher looks at the repositories, and deploys what is new.
type watcher struct {
	service *Service
	log     *slog.Logger
	work    chan struct{}
	every   time.Duration
	pause   time.Duration
	lock    sync.Mutex // on what is known of the repositories

	mu     sync.Mutex
	looked map[string]time.Time // the last time that it went well, by app
}

func newWatcher(s *Service, log *slog.Logger) *watcher {
	return &watcher{service: s, log: log, work: make(chan struct{}, 1), every: watchEvery, pause: watchPause, looked: map[string]time.Time{}}
}

func (w *watcher) wake() {
	select {
	case w.work <- struct{}{}:
	default: // already signaled
	}
}

func (w *watcher) run(ctx context.Context) {
	wait := func(d time.Duration) bool {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(d):
			return true
		}
	}
	for {
		if err := w.round(ctx); err != nil && ctx.Err() == nil {
			w.log.Error("cannot look at the repositories", "error", err)
		}
		if !wait(w.pause) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-w.work:
		case <-time.After(w.every - w.pause):
		}
	}
}

// round looks once at each repository, whatever the number of apps that it has.
func (w *watcher) round(ctx context.Context) error {
	if w.service.Updating(ctx) {
		return nil
	}
	apps, err := w.service.store.Apps(ctx)
	if err != nil {
		return err
	}
	watches, err := w.service.store.Watches(ctx)
	if err != nil {
		return err
	}
	type key struct{ forge, url string }
	groups := map[key][]store.App{}
	for _, a := range apps {
		if c := a.Config; !c.Manual() && !watches[a.ID].Paused {
			k := key{c.Forge, c.Repository.URL}
			groups[k] = append(groups[k], a)
		}
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, watchLimit)
	for _, group := range groups {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			w.look(ctx, group)
		})
	}
	wg.Wait()
	return w.service.previewer.round(ctx)
}

// look is about the apps of one repository.
func (w *watcher) look(ctx context.Context, apps []store.App) {
	reading, cancel := context.WithTimeout(ctx, watchTimeout)
	defer cancel()
	releases := slices.ContainsFunc(apps, func(a store.App) bool { return a.Config.Trigger == store.OnRelease })
	found, err := w.service.offers(reading, apps[0].Config, releases)
	for _, a := range apps {
		if ctx.Err() != nil {
			return
		}
		var ref store.Ref
		failure := err
		if failure == nil {
			ref, failure = found.pick(a.Config)
		}
		if err := w.settle(ctx, a, ref, failure); err != nil && !errors.Is(err, store.ErrNotFound) && ctx.Err() == nil {
			w.log.Error("cannot follow a repository", "app", a.Name, "error", err)
		}
	}
}

// settle deploys what is new for an app, or offers it.
func (w *watcher) settle(ctx context.Context, before store.App, ref store.Ref, failure error) error {
	s := w.service
	w.lock.Lock()
	defer w.lock.Unlock()
	// The settings may have changed while the forge answered.
	a, err := s.deployer.app(ctx, before.ID)
	if err != nil {
		return err
	}
	if c, old := a.Config, before.Config; c.Forge != old.Forge || c.Repository != old.Repository || c.Branch != old.Branch || c.Trigger != old.Trigger || c.Pattern != old.Pattern {
		return nil
	}
	watches, err := s.store.Watches(ctx)
	if err != nil {
		return err
	}
	was := watches[a.ID]
	now := was
	if now.Paused {
		return nil
	}
	if failure != nil {
		now.Error, now.Failing = describe(failure), was.Failing
		if was.Failing.IsZero() {
			now.Failing = time.Now().UTC().Truncate(time.Millisecond)
		}
		return w.put(ctx, a, was, now)
	}
	w.mu.Lock()
	w.looked[a.ID] = time.Now().UTC()
	w.mu.Unlock()
	now.Error, now.Failing = "", time.Time{}
	switch {
	case ref == store.Ref{}: // no tag yet
	case ref == was.Seen:
		now.Offer = nil // it went back
	case a.Config.Approve && was.Seen != store.Ref{}:
		now.Offer = &ref
	default:
		if deployed, err := s.deployed(ctx, a, ref); err != nil {
			return err
		} else if !deployed {
			ctx := access.With(ctx, access.Actor{Kind: access.VirtualFleet})
			if _, err := s.addRelease(ctx, a, Release{Branch: ref.Branch, Tag: ref.Tag, Commit: source.Commit{Hash: ref.Commit}}); err != nil {
				return err
			}
			w.log.Info("new version found", "app", a.Name, "branch", ref.Branch, "tag", ref.Tag, "commit", ref.Commit)
		}
		now.Seen, now.Offer = ref, nil
	}
	return w.put(ctx, a, was, now)
}

// put keeps what changed.
func (w *watcher) put(ctx context.Context, a store.App, was, now store.Watch) error {
	same := func(a, b *store.Ref) bool { return a == b || a != nil && b != nil && *a == *b }
	if was.Seen == now.Seen && same(was.Offer, now.Offer) && was.Paused == now.Paused && was.Error == now.Error && was.Failing.Equal(now.Failing) {
		return nil
	}
	if err := w.service.store.PutWatch(ctx, a.ID, now); err != nil {
		return err
	}
	w.service.publishApp("watched", a.Name)
	w.service.monitor.wake() // for the alerts
	return nil
}

// edit changes what is known of the repository of an app.
func (w *watcher) edit(ctx context.Context, a store.App, change func(*store.Watch)) error {
	w.lock.Lock()
	defer w.lock.Unlock()
	ctx = context.WithoutCancel(ctx)
	watches, err := w.service.store.Watches(ctx)
	if err != nil {
		return err
	}
	now := watches[a.ID]
	change(&now)
	return w.put(ctx, a, watches[a.ID], now)
}

func (w *watcher) lookedAt(id string) time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.looked[id]
}

// deployed says whether the last version of an app is already this one.
func (s *Service) deployed(ctx context.Context, a store.App, ref store.Ref) (bool, error) {
	list, err := s.store.Releases(ctx, a.ID)
	if err != nil || len(list) == 0 {
		return false, err
	}
	last := list[0]
	return last.Commit.Hash == ref.Commit && last.Tag == ref.Tag && last.Restores == 0, nil
}

// offered is what a repository has.
type offered struct {
	source.Refs
	releases []forge.Release
}

// offers reads a repository, with the releases of its forge when they matter.
func (s *Service) offers(ctx context.Context, c store.AppConfig, releases bool) (offered, error) {
	from, err := s.open(ctx, c)
	if err != nil {
		return offered{}, err
	}
	refs, err := s.agent.Repository(ctx, from)
	if err != nil || !releases || c.Forge == "" {
		return offered{Refs: refs}, err
	}
	client, err := s.forgeByID(ctx, c.Forge)
	if err != nil {
		return offered{}, err
	}
	list, err := client.Releases(ctx, c.Repository.URL)
	return offered{refs, list}, err
}

// pick chooses what an app must deploy. It is empty when there is no tag yet.
func (o offered) pick(c store.AppConfig) (store.Ref, error) {
	switch c.Trigger {
	case store.OnTag:
		tag := newestTag(o.Tags, c.Pattern)
		return store.Ref{Tag: tag, Commit: o.Tags[tag]}, nil
	case store.OnRelease:
		if c.Forge == "" {
			return store.Ref{}, invalid("the releases take an access to the forge")
		}
		for _, r := range o.releases { // the newest first
			if hash := o.Tags[r.Tag]; hash != "" && matches(c.Pattern, r.Tag) {
				return store.Ref{Tag: r.Tag, Commit: hash}, nil
			}
		}
		return store.Ref{}, nil
	default:
		hash := o.Branches[c.Branch]
		if hash == "" {
			return store.Ref{}, invalid("the repository no longer has the branch %q", c.Branch)
		}
		return store.Ref{Branch: c.Branch, Commit: hash}, nil
	}
}

func matches(pattern, tag string) bool {
	if pattern == "" {
		return true
	}
	ok, err := path.Match(pattern, tag)
	return ok && err == nil
}

// newestTag returns the highest version among the tags. Git does not say when a
// tag was made. The previews only count for a pattern that has a dash.
func newestTag(tags map[string]string, pattern string) string {
	best := ""
	for tag := range tags {
		if !matches(pattern, tag) || preview.MatchString(tag) && !strings.Contains(pattern, "-") {
			continue
		}
		if best == "" || compareVersions(tag, best) > 0 {
			best = tag
		}
	}
	return best
}

// compareVersions reads the numbers as numbers: v1.10 comes after v1.9, and
// v1.0-rc before v1.0.
func compareVersions(a, b string) int {
	whole := cmp.Compare(a, b)
	for a != "" && b != "" {
		x, restA := chunk(a)
		y, restB := chunk(b)
		if x != y {
			if digit(x[0]) && digit(y[0]) {
				x, y = strings.TrimLeft(x, "0"), strings.TrimLeft(y, "0")
				if c := cmp.Or(cmp.Compare(len(x), len(y)), cmp.Compare(x, y)); c != 0 {
					return c
				}
			} else {
				return cmp.Compare(x, y)
			}
		}
		a, b = restA, restB
	}
	switch {
	case strings.HasPrefix(a, "-"):
		return -1
	case strings.HasPrefix(b, "-"):
		return 1
	}
	return cmp.Or(cmp.Compare(len(a), len(b)), whole)
}

func digit(c byte) bool { return c >= '0' && c <= '9' }

// chunk cuts the digits, or what is not one, at the beginning of a text.
func chunk(s string) (first, rest string) {
	i := 1
	for i < len(s) && digit(s[i]) == digit(s[0]) {
		i++
	}
	return s[:i], s[i:]
}

// Hook returns the secret end of the address that makes VirtualFleet look at the
// repository of an app at once.
func (s *Service) Hook(ctx context.Context, name string) (string, error) {
	a, err := s.findApp(ctx, name)
	if err != nil || a.Config.Hook != "" {
		return a.Config.Hook, err
	}
	a, err = s.deployer.edit(ctx, a.ID, func(a *store.App) { a.Config.Hook = cmp.Or(a.Config.Hook, rand.Text()) })
	return a.Config.Hook, err
}

// Knock looks at the repositories because a forge says that something changed. It
// is not believed on anything else.
func (s *Service) Knock(ctx context.Context, hook string) error {
	apps, err := s.store.Apps(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(apps, func(a store.App) bool {
		return a.Config.Hook != "" && subtle.ConstantTimeCompare([]byte(a.Config.Hook), []byte(hook)) == 1
	}) {
		return instance.Errorf(instance.CodeNotFound, "no app has this address")
	}
	s.watcher.wake()
	return nil
}
