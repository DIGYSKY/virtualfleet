package nodeupdate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/release"
	"github.com/DIGYSKY/virtualfleet/internal/roothelper"
	"github.com/DIGYSKY/virtualfleet/internal/version"
)

const (
	// rescueFile is a copy of this program. It is there as long as an installation is
	// not settled: the service that recovers starts it, and only then.
	rescueFile    = "vfctl"
	rescueService = "virtualfleet-update-recover.service"
	mainService   = "virtualfleet.service"
	lockName      = "lock"

	steady          = 10 * time.Second
	tick            = time.Second
	idle            = 20 * time.Second
	checkPatience   = 30 * time.Second
	askPatience     = time.Minute
	fetchPatience   = 20 * time.Minute
	installPatience = 30 * time.Minute // it may wait for another installation first
	quietPatience   = 10 * time.Minute
	margin          = 5 * time.Minute

	minRoom    = 1 << 30
	publicMode = fs.FileMode(0o644)
)

// Helper carries out the order. It is the only part that runs as root.
type Helper struct {
	Node    Node
	Dir     string // StateDir
	Version string // of the package of this program
	Log     *slog.Logger
	// Patience is how long a version has to answer, and Steady how long it must go on.
	Patience, Steady, Tick time.Duration

	mu      sync.Mutex // one order at a time
	working bool
	busy    sync.WaitGroup
}

// NewHelper returns the helper of this node.
func NewHelper(log *slog.Logger) *Helper {
	return &Helper{
		Node: RealNode(), Dir: StateDir, Version: PackageVersion(version.Version()), Log: log,
		Patience: Patience, Steady: steady, Tick: tick,
	}
}

func (h *Helper) path(name string) string { return filepath.Join(h.Dir, name) }

// tidy deletes what a download left.
func (h *Helper) tidy() {
	for _, name := range []string{sourcesDir, listsDir, cacheDir, incomingDir, packagesDir} {
		if err := os.RemoveAll(h.path(name)); err != nil {
			h.Log.Error("cannot delete what the last update left", "error", err)
		}
	}
}

func (h *Helper) last() (*Attempt, error) {
	var a *Attempt
	if err := roothelper.Load(h.path(stateFile), &a); err != nil || a == nil {
		return nil, err
	}
	if !a.sound() {
		return nil, errors.New("the state of the last update is not readable")
	}
	return a, nil
}

func (h *Helper) tell(a Attempt) error { return roothelper.SaveJSON(h.path(stateFile), a, publicMode) }

// say is for when the update goes on whatever happens to its state.
func (h *Helper) say(a Attempt) {
	if err := h.tell(a); err != nil {
		h.Log.Error("cannot tell the state of the update", "error", err)
	}
}

// end settles an update.
func (h *Helper) end(a Attempt, phase Phase, cause Cause, reason string) {
	a.Phase, a.Cause, a.Message, a.Ended = phase, cause, reason, time.Now().UTC()
	h.Log.Info("the update has ended", "phase", phase, "from", a.From, "to", a.To, "cause", cause, "reason", reason)
	h.say(a)
	if phase != Broken { // else someone may need the old package
		h.tidy()
	}
	if err := roothelper.Erase(h.path(rescueFile)); err != nil {
		h.Log.Error("cannot delete the copy of the program", "error", err)
	}
}

// hold keeps the other helpers of this node away, until its result is called.
func (h *Helper) hold() (free func(), err error) {
	f, err := os.OpenFile(h.path(lockName), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil { //nolint:gosec // a file descriptor fits
		_ = f.Close()
		return nil, errors.New("an update is already in progress")
	}
	return func() { _ = f.Close() }, nil
}

// pending says whether an installation is not settled.
func (h *Helper) pending() bool {
	_, err := os.Lstat(h.path(rescueFile))
	return !errors.Is(err, fs.ErrNotExist)
}

// check says why an update would be refused.
func (h *Helper) check(ctx context.Context, o Order) (standing, error) {
	now, err := h.standing(ctx)
	switch {
	case err != nil:
		return now, err
	case !now.Whole:
		return now, errors.New("the package virtualfleet is only half installed. On the node: sudo dpkg --configure -a")
	case now.Held:
		return now, errors.New("the package virtualfleet is on hold. On the node: sudo apt-mark unhold virtualfleet")
	case now.Version != h.Version || !versionForm.MatchString(now.Version):
		return now, fmt.Errorf("the version that runs, %s, is not a published one that apt installed: update it with the command", h.Version)
	case !release.Newer(o.Version, now.Version):
		return now, fmt.Errorf("the version %s is not newer than the one that runs, %s", o.Version, now.Version)
	}
	for _, path := range []string{h.Dir, "/usr", serverState} {
		if free, err := h.Node.Room(path); err != nil || free < minRoom {
			return now, errors.Join(err, fmt.Errorf("less than 1 GB is free in %s", path))
		}
	}
	if server, err := h.Node.Probe(ctx); err != nil || server.Version != now.Version {
		return now, errors.New("the server does not answer on its own socket: nothing could tell whether the new version works")
	}
	return now, nil
}

// Handle carries out an order. It answers before the work begins.
func (h *Helper) Handle(ctx context.Context, o Order) Answer {
	if err := h.begin(ctx, o); err != nil {
		h.Log.Warn("refused", "version", o.Version, "error", err)
		return Answer{Error: err.Error()}
	}
	return Answer{}
}

func (h *Helper) begin(ctx context.Context, o Order) (err error) {
	if !versionForm.MatchString(o.Version) {
		return errors.New("unknown order")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.working {
		return errors.New("an update is already in progress")
	}
	free, err := h.hold()
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			free()
		}
	}()
	if h.pending() { // someone stopped it, or it could not go on
		free()
		if _, err := h.Node.Run(ctx, "/", "systemctl", "start", "--no-block", rescueService); err != nil {
			h.Log.Error("cannot finish the last update", "error", err)
		}
		return errors.New("the last update is not settled yet: try again in a few minutes")
	}
	checking, cancel := context.WithTimeout(context.WithoutCancel(ctx), checkPatience)
	defer cancel()
	now, err := h.check(checking, o)
	if err != nil {
		return err
	}
	started := time.Now().UTC()
	a := Attempt{ID: started.Format(idLayout), From: now.Version, To: o.Version, Phase: Downloading, Started: started, Until: started.Add(fetchPatience + margin)}
	if err := h.tell(a); err != nil {
		return err
	}
	h.working = true
	h.busy.Go(func() {
		defer func() {
			free()
			h.mu.Lock()
			h.working = false
			h.mu.Unlock()
		}()
		h.follow(ctx, a, now.Architecture)
	})
	return nil
}

// follow leads an update to its end. ctx ends when the service stops.
func (h *Helper) follow(ctx context.Context, a Attempt, architecture string) {
	h.Log.Info("updating VirtualFleet", "from", a.From, "to", a.To)
	if cause, err := h.prepare(ctx, a, architecture); err != nil {
		if ctx.Err() != nil {
			cause = Interrupted
		}
		h.end(a, Failed, cause, err.Error())
		return
	}
	a.Phase, a.Until = Installing, time.Now().UTC().Add(installPatience+margin)
	if err := h.tell(a); err != nil { // the new version must know that it has to copy its database
		h.end(a, Failed, Unready, err.Error())
		return
	}
	err := h.put(ctx, a.To, func(ctx context.Context) error {
		_, err := h.Node.Run(ctx, "/", "apt-get", h.install(a.To, architecture)...)
		return err
	})
	h.settle(ctx, a, architecture, err)
}

// prepare does all that can fail before anything changes.
func (h *Helper) prepare(ctx context.Context, a Attempt, architecture string) (Cause, error) {
	limited, cancel := context.WithTimeout(ctx, fetchPatience)
	defer cancel()
	if err := h.fetch(limited, architecture, a.From, a.To); err != nil {
		return NoDownload, err
	}
	if _, err := h.Node.Run(limited, "/", "apt-get", h.install(a.To, architecture, "--simulate")...); err != nil {
		return Unready, err
	}
	if err := h.keepProgram(); err != nil {
		return Unready, fmt.Errorf("copy the program: %w", err)
	}
	return "", nil
}

// keepProgram copies this program, which leads the update even after a new start.
func (h *Helper) keepProgram() error {
	from, err := os.Open(h.Node.Program)
	if err != nil {
		return err
	}
	defer func() { _ = from.Close() }()
	partial := h.path(rescueFile + ".new")
	if err := roothelper.Erase(partial); err != nil {
		return err
	}
	to, err := os.OpenFile(partial, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o700) //nolint:gosec // root runs it
	if err != nil {
		return err
	}
	_, err = io.Copy(to, from)
	if err := errors.Join(err, to.Sync(), to.Close()); err != nil {
		return errors.Join(err, os.Remove(partial))
	}
	if err := os.Rename(partial, h.path(rescueFile)); err != nil {
		return err
	}
	return roothelper.SyncDir(h.Dir)
}

var (
	errSilent  = errors.New("it did not answer in time")
	errStopped = errors.New("the service was stopped")
)

// put installs a version, and waits until it answers for a while. The time without any
// answer is limited, from when the server before it stopped.
func (h *Helper) put(ctx context.Context, version string, install func(context.Context) error) error {
	ended := make(chan error, 1)
	// Nobody interrupts dpkg: systemd waits for it too.
	go func() { ended <- install(context.WithoutCancel(ctx)) }()
	var installed bool
	var installedAt, silentSince, rightSince time.Time
	process := 0
	for {
		wait := time.After(h.Tick)
		stop := ctx.Done()
		if !installed {
			stop = nil
		}
		select {
		case err := <-ended:
			if err != nil {
				return err
			}
			installed, installedAt, ended = true, time.Now(), nil
			h.awaken(ctx, version)
			continue
		case <-stop:
			return errStopped
		case <-wait:
		}
		server, err := h.Node.Probe(context.WithoutCancel(ctx))
		now := time.Now()
		if silentSince.IsZero() && (err != nil || installed) {
			silentSince = now
		}
		switch {
		case err != nil || server.Version != version:
			process, rightSince = 0, time.Time{}
		case rightSince.IsZero() || server.Process != process: // it may start again and again
			process, rightSince = server.Process, now
		}
		switch {
		case !installed:
		case !rightSince.IsZero() && now.Sub(rightSince) >= h.Steady:
			return nil
		case now.Sub(silentSince) >= h.Patience && now.Sub(installedAt) >= h.Patience/2: // apt may have waited for long
			return errSilent
		}
	}
}

// awaken starts the server when the installation did not: the policy of a node may
// forbid the packages to do it.
func (h *Helper) awaken(ctx context.Context, version string) {
	action := "start"
	if server, err := h.Node.Probe(ctx); err == nil && server.Version != version {
		action = "restart"
	}
	if _, err := h.Node.Run(ctx, "/", "systemctl", action, "--no-block", mainService); err != nil {
		h.Log.Error("cannot start the server", "error", err)
	}
}

// settle ends an update, or goes back.
func (h *Helper) settle(ctx context.Context, a Attempt, architecture string, failure error) {
	if failure == nil {
		h.end(a, Done, "", "")
		return
	}
	if ctx.Err() != nil {
		h.Log.Warn("the update goes on when the node starts again")
		return
	}
	cause := Silent
	if !errors.Is(failure, errSilent) {
		cause = NoInstall
		now, err := h.standing(ctx)
		server, silent := h.Node.Probe(ctx)
		switch {
		case err == nil && now.Whole && now.Version == a.To: // only what comes after it failed
			h.Log.Warn("the package is in place, but apt complains", "error", failure)
			h.settleInstalled(ctx, a, architecture)
			return
		case err == nil && now.Whole && now.Version == a.From && silent == nil && server.Version == a.From:
			h.end(a, Failed, cause, failure.Error())
			return
		}
	}
	h.goBack(ctx, a, architecture, cause, failure.Error())
}

func (h *Helper) settleInstalled(ctx context.Context, a Attempt, architecture string) {
	err := h.put(ctx, a.To, func(context.Context) error { return nil })
	h.settle(ctx, a, architecture, err)
}

// goBack puts the old version back.
func (h *Helper) goBack(ctx context.Context, a Attempt, architecture string, cause Cause, reason string) {
	if now, err := h.standing(ctx); err == nil && now.Whole && now.Version != a.To && now.Version != a.From {
		h.end(a, Broken, Replaced, fmt.Sprintf("the version %s was installed meanwhile", now.Version))
		return
	}
	h.Log.Warn("going back to the old version", "version", a.From, "cause", cause, "reason", reason)
	a.Phase, a.Cause, a.Message, a.Until = Returning, cause, reason, time.Now().UTC().Add(installPatience+margin)
	h.say(a)
	err := h.put(ctx, a.From, func(ctx context.Context) error { return h.reinstall(ctx, a.From, architecture) })
	switch {
	case err != nil && ctx.Err() != nil:
		h.Log.Warn("the return to the old version goes on when the node starts again")
	case err != nil:
		h.end(a, Broken, cause, fmt.Sprintf("%s. And the version %s does not come back: %s", reason, a.From, err))
	default:
		h.end(a, Returned, cause, reason)
	}
}

// Recover ends what a helper left behind when it died, or when the node stopped.
func (h *Helper) Recover(ctx context.Context) error {
	free, err := h.hold()
	if err != nil {
		h.Log.Info("nothing to recover", "reason", err)
		return nil
	}
	defer free()
	a, err := h.last()
	if err != nil {
		return err
	}
	switch {
	case a == nil || !a.Phase.Going():
		h.tidy()
		return roothelper.Erase(h.path(rescueFile))
	case a.Phase == Downloading:
		h.end(*a, Failed, Interrupted, "the service was stopped")
		return nil
	}
	h.Log.Warn("the last update was interrupted", "phase", a.Phase, "from", a.From, "to", a.To)
	a.Until = time.Now().UTC().Add(quietPatience + installPatience + margin)
	h.say(*a)
	// apt may have outlived the helper.
	limited, cancel := context.WithTimeout(ctx, quietPatience)
	err = h.Node.Quiet(limited)
	cancel()
	if ctx.Err() != nil {
		return nil
	}
	if err != nil {
		h.Log.Error("cannot know whether something installs packages", "error", err)
	}
	now, err := h.standing(ctx)
	if err == nil && !now.Whole {
		if _, err := h.Node.Run(context.WithoutCancel(ctx), "/", "dpkg", "--configure", "--pending"); err != nil {
			h.Log.Error("dpkg cannot finish what it began", "error", err)
		}
		now, err = h.standing(ctx)
	}
	switch {
	case err != nil:
		return err
	case a.Phase == Returning:
		h.goBack(ctx, *a, now.Architecture, a.Cause, a.Message)
	case now.Whole && now.Version == a.To:
		h.settleInstalled(ctx, *a, now.Architecture)
	default:
		h.goBack(ctx, *a, now.Architecture, Interrupted, "the node, or the service, stopped during the installation")
	}
	return nil
}

// Serve answers on the socket until nobody asks anything. An update always goes to its
// end first.
func (h *Helper) Serve(ctx context.Context, l *net.UnixListener, allowed roothelper.Allowed) error {
	defer context.AfterFunc(ctx, func() { _ = l.SetDeadline(time.Now()) })()
	for ctx.Err() == nil {
		_ = l.SetDeadline(time.Now().Add(idle))
		conn, err := l.AcceptUnix()
		if errors.Is(err, os.ErrDeadlineExceeded) {
			h.mu.Lock()
			working := h.working
			h.mu.Unlock()
			if working && ctx.Err() == nil {
				continue
			}
			break
		}
		if err != nil {
			return err
		}
		h.busy.Go(func() {
			defer func() { _ = conn.Close() }()
			if !allowed(conn) {
				h.Log.Warn("an account that may not give orders tried")
				return
			}
			roothelper.Answer(conn, func(o Order) Answer { return h.Handle(ctx, o) })
		})
	}
	h.busy.Wait()
	return nil
}

// Ask gives an order to the helper of this node.
func Ask(ctx context.Context, socket string, o Order) (Answer, error) {
	ctx, cancel := context.WithTimeout(ctx, askPatience)
	defer cancel()
	return roothelper.Ask[Answer](ctx, socket, o)
}
