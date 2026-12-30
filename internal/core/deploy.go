package core

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"iter"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/compose"
	"github.com/DIGYSKY/virtualfleet/internal/forge"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/recipe"
	"github.com/DIGYSKY/virtualfleet/internal/source"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
	"github.com/DIGYSKY/virtualfleet/internal/units"
)

const (
	deployCheck  = time.Minute // in case a signal was lost
	readyWait    = 2 * time.Minute
	busyWait     = 10 * time.Minute // for another operation on the instance
	busyPoll     = time.Second
	operationEnd = time.Minute // between two looks at an operation

	logSuffix  = ".log"
	maxLogSize = 8 << 20 // bytes, of one release
	maxLogLine = 8 << 10
	logPoll    = 300 * time.Millisecond

	cacheDeletion = 5 * time.Minute // of what a deleted app left
)

var commitPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)

var (
	errCanceled = errors.New("canceled")
	errRemoved  = errors.New("the app was deleted")
)

// deployer builds the releases and puts them online, one at a time. It only
// relies on the state: a restart of the server takes up the work where it was.
type deployer struct {
	service *Service
	log     *slog.Logger
	work    chan struct{}
	// lock is on the settings of the apps, which the deployer also changes.
	lock sync.Mutex

	mu     sync.Mutex
	doing  Release // the one on its way
	cancel context.CancelCauseFunc
	gone   map[string]bool // the names of the apps deleted since the start

	ready time.Duration // how long the port of a new VM may take to answer

	// trimDue says that the cache of the builds may be larger than its limit. The trim
	// goes on beside the deployments, one at a time.
	trimDue, trimBusy atomic.Bool
	trims             sync.WaitGroup
}

func newDeployer(s *Service, log *slog.Logger) *deployer {
	return &deployer{service: s, log: log, work: make(chan struct{}, 1), gone: map[string]bool{}, ready: readyWait}
}

func (d *deployer) wake() {
	select {
	case d.work <- struct{}{}:
	default: // already signaled
	}
}

// addRelease records a release, which the deployer will carry out.
func (s *Service) addRelease(ctx context.Context, a store.App, r Release) (Release, error) {
	actor, ok := access.Of(ctx)
	if !ok {
		actor.Kind = access.VirtualFleet
	}
	r.ID, r.AppID, r.Status = uuid.NewV7().String(), a.ID, store.ReleaseWaiting
	r.Actor, r.CreatedAt = access.Actor{Kind: actor.Kind, Name: actor.Name}, time.Now().UTC().Truncate(time.Millisecond)
	r, err := s.store.AddRelease(ctx, r)
	if errors.Is(err, store.ErrNotFound) {
		return r, instance.Errorf(instance.CodeNotFound, "%q has just been deleted", a.Name)
	}
	if err != nil {
		return r, err
	}
	s.publishApp("release waiting", a.Name)
	s.deployer.wake()
	return r, nil
}

// Deploy builds the last commit of what an app follows, or the given one, and puts
// it online. accept takes whatever its script asks for its VM, and remembers it.
func (s *Service) Deploy(ctx context.Context, name, commit string, accept bool) (Release, error) {
	a, err := s.findApp(ctx, name)
	if err != nil {
		return Release{}, err
	}
	if a.Config.Template != "" {
		if commit != "" {
			return Release{}, invalid("%q comes from the catalog: it has no commit", name)
		}
		return s.again(ctx, a)
	}
	if is := a.Config.Preview; commit == "" && is != nil && (is.Kind == store.TagPreview || is.Kind == store.CommitPreview) { // it has no branch to follow
		return s.addRelease(ctx, a, Release{Tag: shownBy(a).tag(), Commit: source.Commit{Hash: is.Commit}})
	}
	if accept && a.Config.Script == "" {
		return Release{}, invalid("only a script asks for the resources of a VM: there is nothing to accept")
	}
	commit = strings.ToLower(strings.TrimSpace(commit))
	if commit != "" && !commitPattern.MatchString(commit) {
		return Release{}, invalid("invalid commit %q: give its 40 characters", commit)
	}
	if accept {
		if a, err = s.deployer.edit(ctx, a.ID, func(a *store.App) { a.Config.Accepted = recipe.Recipe{Data: a.Config.Accepted.Data} }); err != nil {
			return Release{}, err
		}
	}
	watches, err := s.store.Watches(ctx)
	if err != nil {
		return Release{}, err
	}
	if offer := watches[a.ID].Offer; offer != nil && offer.Commit == commit { // it is accepted
		r, err := s.addRelease(ctx, a, Release{Branch: offer.Branch, Tag: offer.Tag, Commit: source.Commit{Hash: commit}})
		if err != nil {
			return r, err
		}
		return r, s.watcher.edit(ctx, a, func(w *store.Watch) { w.Seen, w.Offer = *offer, nil })
	}
	if commit != "" && !administers(ctx) {
		if err := s.checkFollowed(ctx, a.Config, commit); err != nil {
			return Release{}, err
		}
	}
	r := Release{Commit: source.Commit{Hash: commit}}
	if commit != "" || a.Config.OnBranch() {
		r.Branch = a.Config.Branch
	}
	return s.addRelease(ctx, a, r)
}

// checkFollowed refuses a commit that is not part of what an app follows. A version runs
// with the secrets and the rights of its project: who may only deploy must not choose its
// code, and the forges give any commit, even one that a stranger proposes.
func (s *Service) checkFollowed(ctx context.Context, c store.AppConfig, commit string) error {
	if c.OnBranch() {
		from, err := s.open(ctx, c)
		if err != nil {
			return err
		}
		held, err := s.agent.Holds(ctx, from, c.Branch, commit)
		if err != nil {
			return err
		}
		if !held {
			return instance.Errorf(instance.CodeForbidden,
				"the commit %s is not among the last %d of the branch %q: only an administrator may deploy it", commit, source.History, c.Branch)
		}
		return nil
	}
	found, err := s.offers(ctx, c, c.Trigger == store.OnRelease)
	if err != nil {
		return err
	}
	for tag, hash := range found.Tags {
		released := c.Trigger == store.OnTag || slices.ContainsFunc(found.releases, func(r forge.Release) bool { return r.Tag == tag })
		if hash == commit && released && matches(c.Pattern, tag) {
			return nil
		}
	}
	return instance.Errorf(instance.CodeForbidden, "no tag that this app follows leads to the commit %s: only an administrator may deploy it", commit)
}

func (s *Service) findRelease(ctx context.Context, name string, number int) (store.App, Release, error) {
	a, err := s.findApp(ctx, name)
	if err != nil {
		return a, Release{}, err
	}
	list, err := s.store.Releases(ctx, a.ID)
	if err != nil {
		return a, Release{}, err
	}
	i := slices.IndexFunc(list, func(r Release) bool { return r.Number == number })
	if i < 0 {
		return a, Release{}, instance.Errorf(instance.CodeNotFound, "%q has no version %d", name, number)
	}
	return a, list[i], nil
}

// Releases lists the releases of an app, newest first.
func (s *Service) Releases(ctx context.Context, name string) ([]Release, error) {
	a, err := s.findApp(ctx, name)
	if err != nil {
		return nil, err
	}
	return s.store.Releases(ctx, a.ID)
}

// Restore puts an earlier release back online, with the settings of today. It is
// built again only if its image is gone.
func (s *Service) Restore(ctx context.Context, name string, number int) (Release, error) {
	a, r, err := s.findRelease(ctx, name, number)
	switch {
	case err != nil:
		return r, err
	case r.Status == store.ReleaseLive:
		return r, invalid("the version %d of %q is already online", number, name)
	case r.Status != store.ReleasePrevious:
		return r, invalid("the version %d of %q was never online: it cannot be put back", number, name)
	}
	if err := checkRestore(a, r); err != nil {
		return r, err
	}
	var bundle []byte
	if r.Image != "" || a.Config.Template != "" {
		if bundle, err = s.store.Bundle(ctx, r.ID); err != nil {
			return r, err
		}
	}
	r, err = s.addRelease(ctx, a, Release{
		Branch: r.Branch, Tag: r.Tag, Commit: r.Commit, Image: r.Image, Restores: cmp.Or(r.Restores, r.Number), Bundle: bundle,
	})
	if err == nil && !a.Config.Manual() { // else, the next commit would undo it
		err = s.watcher.edit(ctx, a, func(w *store.Watch) { w.Paused = true })
	}
	return r, err
}

// CancelRelease gives up a release that is not going online yet.
func (s *Service) CancelRelease(ctx context.Context, name string, number int) (Release, error) {
	a, r, err := s.findRelease(ctx, name, number)
	if err != nil {
		return r, err
	}
	if r.Status == store.ReleaseWaiting {
		r.Status, r.FinishedAt = store.ReleaseCanceled, time.Now().UTC().Truncate(time.Millisecond)
		err := s.store.UpdateRelease(ctx, r, store.ReleaseWaiting)
		if err == nil {
			s.publishApp("release canceled", a.Name)
		}
		if !errors.Is(err, store.ErrBusy) { // else, it has just begun
			return r, err
		}
	}
	if r.Status.Done() && r.Status != store.ReleaseCanceled || !s.deployer.giveUp(r.ID) {
		return r, invalid("it is too late to cancel the version %d of %q", number, name)
	}
	return r, nil
}

// giveUp ends the build of a release, if it is the one in progress.
func (d *deployer) giveUp(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.cancel == nil || d.doing.ID != id {
		return false
	}
	d.cancel(errCanceled)
	return true
}

// forget ends the build of an app that is gone, whose images can go too.
func (d *deployer) forget(a store.App) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.gone[a.Name] = true
	if d.cancel != nil && d.doing.AppID == a.ID {
		d.cancel(errRemoved)
	}
}

func (d *deployer) run(ctx context.Context) {
	defer d.trims.Wait()
	for {
		again, err := d.round(ctx)
		if err != nil && ctx.Err() == nil {
			d.log.Error("cannot go on with the deployments", "error", err)
		}
		if again && err == nil && ctx.Err() == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-d.work:
		case <-time.After(deployCheck):
		}
	}
}

// round carries out one release, or cleans up when there is none.
func (d *deployer) round(ctx context.Context) (again bool, err error) {
	if d.service.Updating(ctx) {
		return false, nil
	}
	list, err := d.service.store.CurrentReleases(ctx)
	if err != nil {
		return false, err
	}
	last, err := d.previews(ctx, list)
	if err != nil {
		return false, err
	}
	// What was begun comes first, then the oldest. The previews let the others pass.
	for _, status := range []store.ReleaseStatus{store.ReleaseDeploying, store.ReleaseBuilding, store.ReleaseWaiting} {
		for _, r := range list {
			if r.Status == status && !last[r.AppID] {
				return true, d.carryOut(ctx, r)
			}
		}
	}
	for _, r := range list {
		if r.Status == store.ReleaseWaiting {
			return true, d.carryOut(ctx, r)
		}
	}
	return false, d.collect(ctx)
}

// previews says which apps are previews, when more than one version waits.
func (d *deployer) previews(ctx context.Context, list []Release) (map[string]bool, error) {
	out := map[string]bool{}
	if slices.ContainsFunc(list, func(r Release) bool { return r.Status == store.ReleaseBuilding || r.Status == store.ReleaseDeploying }) {
		return out, nil
	}
	apps, err := d.service.store.Apps(ctx)
	for _, a := range apps {
		out[a.ID] = a.Config.Preview != nil || a.Config.Serves != nil
	}
	return out, err
}

func (d *deployer) app(ctx context.Context, id string) (store.App, error) {
	list, err := d.service.store.Apps(ctx)
	if err != nil {
		return store.App{}, err
	}
	i := slices.IndexFunc(list, func(a store.App) bool { return a.ID == id })
	if i < 0 {
		return store.App{}, store.ErrNotFound
	}
	return list[i], nil
}

// update records the progress of a release.
func (d *deployer) update(ctx context.Context, a store.App, r Release, from ...store.ReleaseStatus) error {
	if err := d.service.store.UpdateRelease(context.WithoutCancel(ctx), r, from...); err != nil {
		return err
	}
	d.service.publishApp("release "+string(r.Status), a.Name)
	return nil
}

func (d *deployer) carryOut(ctx context.Context, r Release) error {
	a, err := d.app(ctx, r.AppID)
	if errors.Is(err, store.ErrNotFound) {
		return nil // deleted meanwhile, with its releases
	}
	if err != nil {
		return err
	}
	log := d.log.With("app", a.Name, "version", r.Number)
	out, err := d.service.openLog(r.ID)
	if err != nil {
		return err
	}
	defer out.close()
	ctx = access.With(ctx, r.Actor) // the operations are theirs

	working, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	d.mu.Lock()
	d.doing, d.cancel = r, cancel
	d.mu.Unlock()
	defer func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		d.cancel = nil
	}()

	commit := func() error { // from then on, it can no longer be canceled
		d.mu.Lock()
		defer d.mu.Unlock()
		cause := context.Cause(working)
		if cause == nil {
			d.cancel = nil
		}
		return cause
	}
	if a.Config.Preview != nil && r.Status != store.ReleaseDeploying {
		var mirrored store.App
		if mirrored, err = d.mirror(ctx, a, out); err == nil {
			a = mirrored
		}
	}
	h, homeless := d.service.homeOf(ctx, a)
	err = cmp.Or(err, homeless)
	if err == nil && r.Status == store.ReleaseDeploying {
		err = d.atHome(working, h, kindOf(a), out)
	}
	if r.Status != store.ReleaseDeploying {
		if err == nil {
			err = d.build(working, a, h, &r, out)
		}
		if err == nil && a.Config.Script == "" {
			err = commit()
		}
		if err == nil {
			r.Status = store.ReleaseDeploying
			err = d.update(ctx, a, r, store.ReleaseBuilding)
		}
	}
	if err == nil && a.Config.Script != "" {
		err = d.putOnline(working, a, &r, out, commit)
		if err != nil && ctx.Err() == nil && !errors.Is(err, store.ErrNotFound) {
			d.goBack(ctx, a, r, out)
		}
	} else if err == nil {
		err = d.putOnline(ctx, a, &r, out, commit)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	switch cause := context.Cause(working); {
	case err == nil:
		log.Info("version online", "commit", r.Commit.Hash)
		d.happened(ctx, store.DeploymentSucceeded, a, r)
		return nil
	case ctx.Err() != nil: // the server stops: the next one will go on
		return ctx.Err()
	case errors.Is(err, store.ErrNotFound), errors.Is(cause, errRemoved):
		return nil
	case errors.Is(err, store.ErrBusy): // canceled while it waited
		return nil
	case errors.Is(cause, errCanceled):
		out.say("canceled")
		r.Status = store.ReleaseCanceled
	default:
		first, rest, _ := strings.Cut(describe(err), "\n")
		if rest != "" {
			out.say("=> the last lines of the new version")
			for line := range strings.Lines(rest) {
				out.say(strings.TrimRight(line, "\n"))
			}
		}
		out.say("ERROR: " + first)
		log.Warn("the deployment failed", "error", first)
		r.Status, r.Error, r.Missing = store.ReleaseFailed, first, missingRights(err)
	}
	r.FinishedAt = now
	err = d.update(ctx, a, r)
	if err == nil && r.Status == store.ReleaseFailed {
		d.happened(ctx, store.DeploymentFailed, a, r)
	}
	d.service.monitor.wake() // for the alerts
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	return err
}

// happened tells the routines. The previews come and go: nothing waits for them.
func (d *deployer) happened(ctx context.Context, event store.RoutineEvent, a store.App, r store.Release) {
	if a.Config.Preview == nil && a.Config.Serves == nil {
		d.service.routines.happened(ctx, ofRelease(event, a, r))
	}
}

func kindOf(a store.App) instance.Kind {
	if a.Config.Script != "" {
		return instance.VM
	}
	return instance.Container
}

// describe gives the message of an error that the user can act on.
func describe(err error) string {
	var known *instance.Error
	if errors.As(err, &known) {
		return known.Message
	}
	return err.Error()
}

// build makes the image of a release, unless it has one.
func (d *deployer) build(ctx context.Context, a store.App, h home, r *Release, out *journal) error {
	r.Status, r.StartedAt = store.ReleaseBuilding, time.Now().UTC().Truncate(time.Millisecond)
	if err := d.update(ctx, a, *r, store.ReleaseWaiting, store.ReleaseBuilding); err != nil {
		return err
	}
	if r.Restores != 0 {
		out.say(fmt.Sprintf("=> put the version %d back", r.Restores))
	}
	if err := d.atHome(ctx, h, kindOf(a), out); err != nil {
		return err
	}
	if a.Config.Template != "" {
		return d.prepare(ctx, a, h, r, out)
	}
	if r.Image != "" {
		return nil
	}
	c := a.Config
	if r.Commit.Hash == "" {
		found, err := d.service.offers(ctx, c, c.Trigger == store.OnRelease)
		if err != nil {
			return err
		}
		ref, err := found.pick(c)
		if err == nil && ref.Commit == "" {
			err = noTag(c)
		}
		if err != nil {
			return err
		}
		r.Branch, r.Tag, r.Commit.Hash = ref.Branch, ref.Tag, ref.Commit
		if err := d.service.watcher.edit(ctx, a, func(w *store.Watch) { w.Seen, w.Offer = ref, nil }); err != nil {
			return err
		}
	}
	if r.Tag != "" {
		out.say("=> the tag " + r.Tag)
	}
	from, err := d.service.open(ctx, c)
	if err != nil {
		return err
	}
	secrets, err := d.service.secretVariables(ctx, a)
	if err != nil {
		return err
	}
	image := imageOf(a.Name, strconv.Itoa(r.Number))
	order := agent.BuildOrder{Repository: from, Commit: r.Commit.Hash, In: h.in}
	if c.Script != "" {
		image, order.Script = machineOf(a.Name, r.Number), c.Script
	} else if c.Compose != "" {
		options, err := d.composeOptions(ctx, a, r.Number)
		if err != nil {
			return err
		}
		order.Compose = &agent.ComposeOrder{File: c.Compose, Options: options}
	} else {
		order.Build = instance.Build{Image: image, Context: c.Context, Dockerfile: c.Dockerfile, Target: c.Target, Args: c.Args, Secrets: secrets}
	}
	order.Owner = a.ID
	built, err := d.service.agent.Build(ctx, order, out.say)
	d.trimDue.Store(true)
	if kept := d.service.store.KeepBuildCache(context.WithoutCancel(ctx), h.in.ID(), a.ID, built.Cache); kept != nil {
		return errors.Join(err, kept)
	}
	if built.Commit.Hash != "" {
		r.Commit = built.Commit
	}
	if learned := d.learn(ctx, a, built.Image, out); learned != nil {
		return errors.Join(err, learned)
	}
	if err != nil {
		return err
	}
	if built.Bundle != nil {
		if r.Bundle, err = json.Marshal(built.Bundle); err != nil {
			return err
		}
	}
	if built.Recipe != nil {
		if _, err := asked(c, *built.Recipe); err != nil {
			return err
		}
		if r.Bundle, err = json.Marshal(built.Recipe); err != nil {
			return err
		}
	}
	r.Image = image
	return nil
}

// putInstance gives the image to the instance of the app, or makes one.
func (d *deployer) putInstance(ctx context.Context, a store.App, r *Release) (store.Instance, store.App, error) {
	s := d.service
	rollout := &instance.Rollout{Port: a.Config.Port, Wait: int(readyWait.Seconds())}
	if r.Operation == "" {
		op, err := d.rollOut(ctx, a, r.Image, rollout)
		if err != nil {
			return store.Instance{}, a, err
		}
		if a, err = d.edit(ctx, a.ID, func(a *store.App) { a.InstanceID = op.InstanceID }); err != nil {
			return store.Instance{}, a, err
		}
		r.Operation = op.ID
		if err := d.update(ctx, a, *r); err != nil {
			return store.Instance{}, a, err
		}
	}
	if err := d.finish(ctx, r.Operation); err != nil {
		return store.Instance{}, a, err
	}
	i, err := s.store.InstanceByID(ctx, a.InstanceID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			err = instance.Errorf(instance.CodeNotFound, "the instance %q was deleted meanwhile", a.Name)
		}
		return i, a, err
	}
	if i.Wanted == instance.Stopped { // someone had stopped it
		op, err := d.patiently(ctx, func() (Operation, error) {
			return s.Act(ctx, ActionRequest{Name: i.Name, Action: instance.Start, rollout: rollout})
		})
		if err == nil {
			err = d.finish(ctx, op.ID)
		}
		if err != nil {
			return i, a, err
		}
	}
	return i, a, nil
}

// putOnline gives a version to the instances of the app, and publishes it.
func (d *deployer) putOnline(ctx context.Context, a store.App, r *Release, out *journal, commit func() error) error {
	s := d.service
	port := a.Config.Port
	if r.Operation == "" {
		out.say("=> put the version " + strconv.Itoa(r.Number) + " online")
	}
	var i store.Instance
	var err error
	if a.Config.Script != "" {
		i, a, err = d.putMachine(ctx, a, r, out, commit)
		vm, _ := vmOf(a, r.Image)
		port = vm.Port
	} else if a.Config.Compose != "" {
		i, a, err = d.putServices(ctx, a, r, out)
	} else {
		if r.Operation == "" {
			err = d.fillLinked(ctx, a, r, out)
		}
		if err == nil {
			i, a, err = d.putInstance(ctx, a, r)
		}
	}
	if err != nil {
		return err
	}
	r.Status, r.Error, r.FinishedAt = store.ReleaseLive, "", time.Now().UTC().Truncate(time.Millisecond)
	c := a.Config
	publish := c.Domain != "" && !c.Published
	if publish || c.Preview != nil {
		out.say("=> publish it under " + c.Domain)
		var err error
		if c.Preview != nil {
			err = s.publishPreview(ctx, a, i)
		} else {
			err = s.publishDomain(ctx, a, i.Name, port)
		}
		if err != nil {
			r.Error, publish = fmt.Sprintf("the version is online, but not under %s: %s", c.Domain, describe(err)), false
			out.say("WARNING: " + r.Error)
		}
	}
	given, err := d.links(ctx, a)
	if err != nil {
		return err
	}
	ours := c.Compose == "" && c.Script == ""
	var moved error
	if ours {
		if moved = d.followPort(ctx, a, i, port); moved != nil {
			r.Error = fmt.Sprintf("the version is online, but an entrypoint still leads to the port %d: %s", c.Next.Port, describe(moved))
			out.say("WARNING: " + r.Error)
		}
	}
	_, err = d.edit(ctx, a.ID, func(a *store.App) {
		if ours {
			a.Config.Spec, a.Config.Given = i.Spec, given // to make it again, should it be deleted
			a.Config.Next = a.Config.Next.Without(i.Spec)
			if moved == nil {
				if a.Config.Next.Port = port; port == a.Config.Port { // else, it has just changed again
					a.Config.Next.Port = 0
				}
			}
		}
		a.Config.Published = a.Config.Published || publish
		if a.Config.Preview != nil {
			a.Config.Preview.Fresh = false
		}
		if a.Config.Template != "" {
			a.Config.Branch = r.Branch
		}
	})
	if err != nil {
		return err
	}
	out.say("=> online")
	defer s.monitor.wake() // for the alerts
	return d.update(ctx, a, *r)
}

// edit changes an app that someone may be changing too.
func (d *deployer) edit(ctx context.Context, id string, change func(*store.App)) (store.App, error) {
	d.lock.Lock()
	defer d.lock.Unlock()
	ctx = context.WithoutCancel(ctx)
	a, err := d.app(ctx, id)
	if err != nil {
		return a, err
	}
	change(&a)
	return a, d.service.store.PutApp(ctx, a)
}

func (d *deployer) rollOut(ctx context.Context, a store.App, image string, rollout *instance.Rollout) (Operation, error) {
	s := d.service
	h, err := s.homeOf(ctx, a)
	if err != nil {
		return Operation{}, err
	}
	given, err := d.links(ctx, a)
	if err != nil {
		return Operation{}, err
	}
	return d.patiently(ctx, func() (Operation, error) {
		i, err := s.store.InstanceByID(ctx, a.InstanceID)
		if errors.Is(err, store.ErrNotFound) {
			spec := a.Config.Spec.Clone()
			spec.Image = image
			relink(&spec, a.Config.Given, given)
			a.Config.Next.PutIn(&spec) // what a link gives comes first
			return s.Create(ctx, CreateRequest{Name: h.name(a.Name), Kind: instance.Container, Group: a.Group(), Spec: spec, rollout: rollout})
		}
		if err != nil {
			return Operation{}, err
		}
		return s.Change(ctx, ChangeRequest{Name: i.Name, Restart: true, rollout: rollout, refresh: true, Edit: func(spec instance.Spec) (instance.Spec, error) {
			spec.Image, spec.Pull = image, "never"
			if a.Config.Preview != nil {
				shapePreview(&spec, a.Config.Spec)
			}
			relink(&spec, a.Config.Given, given)
			a.Config.Next.PutIn(&spec) // what a link gives comes first
			return spec, nil
		}})
	})
}

// patiently tries again while another operation is in progress on the instance.
func (d *deployer) patiently(ctx context.Context, begin func() (Operation, error)) (Operation, error) {
	for end := time.Now().Add(busyWait); ; {
		op, err := begin()
		if instance.CodeOf(err) != instance.CodeBusy || time.Now().After(end) {
			return op, err
		}
		select {
		case <-ctx.Done():
			return op, ctx.Err()
		case <-time.After(busyPoll):
		}
	}
}

// finish waits for the end of an operation.
func (d *deployer) finish(ctx context.Context, id string) error {
	for {
		op, err := d.service.Operation(ctx, id, operationEnd)
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case err != nil:
			return err
		case op.Status == store.Failed:
			return errors.New(op.Error)
		case op.Done():
			return nil
		}
		select { // the wait may end at once, when the server is about to stop
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(logPoll):
		}
	}
}

func (s *Service) publishDomain(ctx context.Context, a store.App, target string, port uint16) error {
	c := a.Config
	if port == 0 {
		return invalid("neither %s nor the settings of the app give its port", c.Script)
	}
	protocol := traffic.HTTP
	if c.HTTPS {
		protocol = traffic.HTTPS
	}
	_, err := s.CreateEntrypoint(ctx, EntrypointRequest{
		Name: a.Name, Target: &target, TargetPort: &port, Protocol: &protocol, Host: &c.Domain, AutoCertificate: &c.HTTPS,
	})
	return err
}

// collect deletes the images and the logs that no app needs any more.
func (d *deployer) collect(ctx context.Context) error {
	apps, err := d.service.store.Apps(ctx)
	if err != nil {
		return err
	}
	wanted, logs := map[string]bool{}, map[string]bool{}
	d.mu.Lock()
	ours := maps.Clone(d.gone)
	d.mu.Unlock()
	for _, a := range apps {
		ours[a.Name] = true
		releases, err := d.service.store.Releases(ctx, a.ID)
		if err != nil {
			return err
		}
		kept := map[string]bool{}
		for _, r := range releases { // the newest first
			logs[r.ID] = true
			switch {
			case r.Image == "" || r.Status == store.ReleaseFailed:
			case !r.Status.Done() || r.Status == store.ReleaseLive:
				wanted[r.Image] = true
			case r.Status == store.ReleasePrevious && !wanted[r.Image] && (kept[r.Image] || len(kept) < a.Config.Keep):
				kept[r.Image] = true
			}
		}
		for image := range kept {
			wanted[image] = true
		}
		for _, r := range releases {
			if r.Image != "" && !wanted[r.Image] {
				if err := d.service.store.ForgetImage(ctx, r.Image); err != nil {
					return err
				}
			}
		}
	}
	d.collectVMs(ctx, apps, wanted)
	if err := d.collectNetworks(ctx, apps); err != nil {
		return err
	}
	homes, err := d.service.homes(ctx)
	if err != nil {
		return err
	}
	for _, h := range homes {
		d.collectBuilt(ctx, h.in, ours, wanted)
	}
	if err := d.collectCache(ctx, homes); err != nil {
		return err
	}
	d.startTrim(ctx)
	return d.collectLogs(ctx, logs)
}

// collectBuilt deletes the images, and the volumes of files, of the versions that are
// no longer kept. Another VirtualFleet may use the same engine: what belongs to an app that
// this one never had stays.
func (d *deployer) collectBuilt(ctx context.Context, in instance.Managed, ours, wanted map[string]bool) {
	useless := func(name string) bool {
		version := compose.Version(name)
		app, _, _ := strings.Cut(strings.TrimPrefix(version, compose.BuiltImages), ":")
		return version != "" && ours[app] && !wanted[version]
	}
	volumes, _ := d.service.agent.FileVolumes(ctx, in)
	for _, name := range volumes {
		if !useless(name) {
			continue
		}
		if err := d.service.agent.DeleteFiles(ctx, in, name); err != nil && ctx.Err() == nil {
			d.log.Debug("a volume of files stays for now", "volume", name, "error", err)
		}
	}
	list, _ := d.service.agent.StoredImages(ctx, in) // the next time, for an engine that is down
	for _, i := range list {
		if i.Kind != instance.Container || !strings.HasPrefix(i.Name, compose.BuiltImages) || !useless(i.Name) {
			continue
		}
		if err := d.service.agent.DeleteImage(ctx, in, i.Kind, i.Name); err != nil && ctx.Err() == nil {
			d.log.Debug("an image stays for now", "image", i.Name, "error", err)
		}
	}
}

// collectCache deletes what the builds of the deleted apps left: a copy of their code,
// and what they downloaded.
func (d *deployer) collectCache(ctx context.Context, homes []home) error {
	useless, err := d.service.store.UselessBuildCache(ctx)
	if err != nil {
		return err
	}
	if len(useless) == 0 {
		return nil
	}
	projects, err := d.service.store.Projects(ctx)
	if err != nil {
		return err
	}
	for engine, steps := range useless {
		var busy []string
		i := slices.IndexFunc(homes, func(h home) bool { return h.in.ID() == engine })
		switch {
		case i >= 0:
			some, cancel := context.WithTimeout(ctx, cacheDeletion) // the deployments wait
			busy, err = d.service.agent.DeleteCache(some, homes[i].in, steps)
			cancel()
			if err != nil {
				d.log.Debug("the cache of the builds stays for now", "engine", engine, "error", err)
				continue
			}
		case slices.ContainsFunc(projects, func(p store.Project) bool { return p.VMID == engine }):
			continue // its VM is stopped
		}
		if err := d.service.store.ForgetBuildCache(ctx, engine, busy); err != nil {
			return err
		}
	}
	return nil
}

// startTrim brings the cache of the builds under its limit, once something was built.
func (d *deployer) startTrim(ctx context.Context) {
	if !d.trimDue.Load() || !d.trimBusy.CompareAndSwap(false, true) {
		return
	}
	d.trimDue.Store(false)
	d.trims.Go(func() {
		defer d.trimBusy.Store(false)
		if err := d.trim(ctx); err != nil {
			d.trimDue.Store(true) // the next time: a build came first, or an engine is down
			d.log.Debug("the cache of the builds is not trimmed yet", "error", err)
		}
	})
}

// trimPace says how much the automatic trim deletes at once on an engine, and how long
// it then waits. Deleting gigabytes in one go may slow a disk for hours, above all one
// mounted with "discard", which is told of each piece as it goes.
func trimPace(batch int64, pause time.Duration, discard bool) (int64, time.Duration) {
	if discard {
		return batch / 4, 6 * pause
	}
	return batch, pause
}

const (
	trimBatch = 1 << 30
	trimPause = 5 * time.Minute
)

// trim deletes, on each engine, the oldest of what the builds of VirtualFleet left
// beyond the limit, a little at a time. The images, and so the versions kept, are not
// in this cache.
func (d *deployer) trim(ctx context.Context) error {
	before := map[string]int64{} // by engine, what there was before the last deletion
	for {
		pause, err := d.trimStep(ctx, before)
		if pause == 0 {
			return err
		}
		select { // no build waits: nothing is held in the meantime
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pause):
		}
	}
}

// trimStep deletes once on each engine that is over the limit. It says how long to wait
// before going on: 0 when nothing more is to be done now.
func (d *deployer) trimStep(ctx context.Context, before map[string]int64) (pause time.Duration, err error) {
	settings, err := d.service.Settings(ctx) // they may have changed since the last time
	if err != nil || settings.BuildCacheLimit == 0 {
		return 0, err
	}
	limit := settings.BuildCacheLimit
	steps, err := d.service.store.BuildCache(ctx)
	if err != nil {
		return 0, err
	}
	homes, err := d.service.homes(ctx)
	if err != nil {
		return 0, err
	}
	var failed []error
	for _, h := range homes {
		engine, ours := h.in.ID(), steps[h.in.ID()]
		if len(ours) == 0 {
			continue
		}
		if d.service.Updating(ctx) { // one may have begun during a pause
			return 0, ErrUpdating
		}
		use, err := d.service.agent.CacheUse(ctx, h.in, ours)
		if err != nil {
			failed = append(failed, err)
			continue
		}
		if last, seen := before[engine]; use.Own <= limit || seen && use.Own >= last {
			continue // nothing to do, or nothing moved: after the next build
		}
		batch, wait := trimPace(d.service.trimBatch, d.service.trimPause, use.Discard)
		freed, err := d.service.agent.TrimCache(ctx, h.in, ours, max(limit, use.Own-batch))
		if err != nil {
			failed = append(failed, err)
			continue
		}
		if freed == 0 {
			continue
		}
		before[engine] = use.Own
		if use.Own-freed > limit {
			pause = max(pause, wait)
		}
		d.log.Info("the cache of the builds is trimmed towards its limit", "engine", cmp.Or(engine, "node"), "freed", units.FormatSize(freed))
		d.service.publish(StorageEvent, "build cache trimmed")
	}
	return pause, errors.Join(failed...)
}

func (d *deployer) collectLogs(ctx context.Context, logs map[string]bool) error {
	files, err := os.ReadDir(d.service.ReleaseLogs)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	runs, err := d.service.store.Runs(ctx, "") // after the files: a new one has its run first
	if err != nil {
		return err
	}
	for _, r := range runs {
		logs[r.ID] = true
	}
	executions, err := d.service.store.Executions(ctx, "")
	if err != nil {
		return err
	}
	for _, e := range executions {
		logs[e.ID] = true
	}
	for _, f := range files {
		if id, ok := strings.CutSuffix(f.Name(), logSuffix); ok && !logs[id] {
			if err := os.Remove(filepath.Join(d.service.ReleaseLogs, f.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// journal is what happens to a release, or to a script of a VM, in a file: the state is
// not a log.
type journal struct {
	file *os.File
	mu   sync.Mutex
	size int64
	full bool
}

func (s *Service) openLog(id string) (*journal, error) {
	if err := os.MkdirAll(s.ReleaseLogs, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(s.ReleaseLogs, id+logSuffix)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600) //nolint:gosec // the ID is ours
	if err != nil {
		return nil, err
	}
	out := &journal{file: file}
	if info, err := file.Stat(); err == nil {
		out.size = info.Size()
	}
	return out, nil
}

func (j *journal) close() { _ = j.file.Close() }

// say adds a line. A log that is too long keeps its beginning, and the errors.
func (j *journal) say(line string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.size > maxLogSize && !strings.HasPrefix(line, "ERROR: ") && !strings.HasPrefix(line, "=> ") {
		if j.full {
			return
		}
		j.full, line = true, "(the rest of this log is too long to be kept)"
	}
	if len(line) > maxLogLine {
		line = strings.ToValidUTF8(line[:maxLogLine], "") + "…"
	}
	line = strings.NewReplacer("\n", " ", "\r", " ").Replace(line)
	n, _ := fmt.Fprintf(j.file, "%s %s\n", time.Now().UTC().Format(time.RFC3339Nano), line) // the work matters more
	j.size += int64(n)
}

// ReleaseLog reads the log of a release. When it follows, it goes on until the
// release ends. The caller must go through the lines, or end ctx.
func (s *Service) ReleaseLog(ctx context.Context, name string, number int, after time.Time, follow bool) (iter.Seq2[instance.LogLine, error], error) {
	a, r, err := s.findRelease(ctx, name, number)
	if err != nil {
		return nil, err
	}
	ended := func() bool {
		list, err := s.store.Releases(ctx, a.ID)
		if err != nil {
			return true
		}
		i := slices.IndexFunc(list, func(o Release) bool { return o.ID == r.ID })
		return i < 0 || list[i].Status.Done()
	}
	return s.readLog(ctx, r.ID, after, follow, ended), nil
}

// readLog goes through a log, until it ended when it follows.
func (s *Service) readLog(ctx context.Context, id string, after time.Time, follow bool, ended func() bool) iter.Seq2[instance.LogLine, error] {
	path := filepath.Join(s.ReleaseLogs, id+logSuffix)
	stopping, leave := context.WithCancel(ctx)
	go func() { // the server must be able to stop
		defer leave()
		for range s.hub.subscribe(stopping) { //nolint:revive // only its end matters
		}
	}()
	return func(yield func(instance.LogLine, error) bool) {
		var file *os.File
		var reader *bufio.Reader
		defer func() {
			if file != nil {
				_ = file.Close()
			}
		}()
		defer leave()
		partial := ""
		for {
			last := !follow || ended() // before reading, not to miss the end
			if file == nil {
				var err error
				if file, err = os.Open(path); err != nil { //nolint:gosec // the ID is ours
					file = nil
					if !errors.Is(err, fs.ErrNotExist) {
						yield(instance.LogLine{}, err)
						return
					}
				} else {
					reader = bufio.NewReader(file)
				}
			}
			for file != nil {
				text, err := reader.ReadString('\n')
				partial += text
				if err != nil {
					break // for now
				}
				stamp, rest, _ := strings.Cut(strings.TrimSuffix(partial, "\n"), " ")
				partial = ""
				at, err := time.Parse(time.RFC3339Nano, stamp)
				if err != nil || !at.After(after) {
					continue
				}
				if !yield(instance.LogLine{Time: at, Source: instance.Stdout, Text: rest}, nil) {
					return
				}
			}
			if last {
				return
			}
			select {
			case <-stopping.Done():
				return
			case <-time.After(logPoll):
			}
		}
	}
}
