package core

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/nodeupdate"
	"github.com/DIGYSKY/virtualfleet/internal/nodewall"
	"github.com/DIGYSKY/virtualfleet/internal/release"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	installFollow = 2 * time.Second
	installCheck  = time.Minute
	installTold   = time.Hour // how long a success is news
	// installRecorded is far less than how long the audit log remembers.
	installRecorded = 7 * day

	installUpdate = "installUpdate" // as in the API
)

// worthTelling returns the last update, unless what it says is old news.
func worthTelling(a *nodeupdate.Attempt, running string) *nodeupdate.Attempt {
	if a.Lost() {
		lost := *a
		lost.Phase, lost.Cause, lost.Ended = nodeupdate.Broken, nodeupdate.Interrupted, a.Until
		a = &lost
	}
	switch {
	case a == nil:
		return nil
	case a.Phase.Going():
		return a
	case a.Phase == nodeupdate.Done:
		if time.Since(a.Ended) > installTold || a.To != nodeupdate.PackageVersion(running) { // someone went back since
			return nil
		}
	case !release.Newer(a.To, running): // someone installed it since, or a newer one
		return nil
	}
	return a
}

// Updating says whether a new version of VirtualFleet is being installed. Nothing else
// begins meanwhile: a return to the old version would forget it. What only goes on with
// something that began does not ask (reconciler, adopter, setups): see checkIdle.
func (s *Service) Updating(ctx context.Context) bool {
	if s.updater.asked.Load() {
		return true
	}
	node, err := s.agent.NodeUpdate(ctx)
	return err == nil && node.Attempt.Active()
}

// busyWith is the answer to whoever asks for an update at the wrong time.
func busyWith(what, format string, args ...any) error {
	err := instance.Errorf(instance.CodeBusy, format, args...)
	err.Details = map[string]string{"busy": what}
	return err
}

// ErrUpdating is the answer to whoever asks for a change during an update.
var ErrUpdating = busyWith("update", "a new version of VirtualFleet is being installed: try again in a few minutes")

// checkUpdate says why a version cannot be installed now.
func (s *Service) checkUpdate(ctx context.Context, version string) error {
	node, err := s.agent.NodeUpdate(ctx)
	if err != nil {
		return err
	}
	if node.Attempt.Active() {
		return ErrUpdating
	}
	u, err := s.Updates(ctx)
	switch {
	case err != nil:
		return err
	case !u.Installable:
		return instance.Errorf(instance.CodeUnavailable, "this node cannot install a new version by itself: use the command")
	case !u.Available || version != u.Latest:
		return invalid("the version %q is not the last one that was published: look for the versions again", version)
	}
	return s.checkIdle(ctx)
}

// checkIdle refuses an update while something works that a restart would interrupt.
func (s *Service) checkIdle(ctx context.Context) error {
	const wait = ": wait until it ends"
	open, err := s.store.Open(ctx)
	if err != nil {
		return err
	}
	if len(open) > 0 {
		return busyWith("operation", "an operation is in progress on %s"+wait, open[0].Instance)
	}
	releases, err := s.store.CurrentReleases(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(releases, func(r Release) bool { return !r.Status.Done() }) {
		return busyWith("deployment", "a deployment is in progress"+wait)
	}
	backups, err := s.store.Backups(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(backups, func(b store.Backup) bool { return !b.Done() }) {
		return busyWith("backup", "a backup is in progress"+wait)
	}
	executions, err := s.store.Executions(ctx, "")
	if err != nil {
		return err
	}
	if slices.ContainsFunc(executions, func(e store.Execution) bool { return !e.Status.Done() }) {
		return busyWith("routine", "a routine is in progress"+wait)
	}
	runs, err := s.store.Runs(ctx, "")
	if err != nil {
		return err
	}
	if slices.ContainsFunc(runs, func(r store.Run) bool { return !r.Status.Done() }) {
		return busyWith("script", "a VM runs its first scripts"+wait)
	}
	adoptions, err := s.store.OpenAdoptions(ctx)
	if err != nil {
		return err
	}
	for _, one := range adoptions {
		if now, err := s.progress(ctx, one); err != nil {
			return err
		} else if now.Status == AdoptionRunning { // else someone must decide, whenever they like
			return busyWith("adoption", "an adoption is in progress"+wait)
		}
	}
	bridges, err := s.agent.NodeBridges(ctx)
	if err != nil {
		return err
	}
	if bridges.Trial.Active() {
		return busyWith("bridge", "a change of the network of the node waits for an answer"+wait)
	}
	// Without its service, no change can be in progress.
	if wall, err := s.agent.NodeWall(ctx, nodewall.Order{Op: nodewall.OpMend}); err == nil && wall.State != nil && wall.State.Trial.Active() {
		return busyWith("firewall", "a change of the firewall of the node waits for an answer"+wait)
	}
	return nil
}

// PlanUpdate says what InstallUpdate would do.
func (s *Service) PlanUpdate(ctx context.Context, version string) (Plan, error) {
	if err := s.checkUpdate(ctx, version); err != nil {
		return Plan{}, err
	}
	now := nodeupdate.PackageVersion(s.version)
	return Plan{Actions: []string{
		fmt.Sprintf("download the version %s, and the version %s to be able to go back", version, now),
		"start VirtualFleet again: the instances go on, and the visitors of the entrypoints wait for a few seconds",
		fmt.Sprintf("go back to the version %s if the new one does not answer after %d minutes", now, int(nodeupdate.Patience.Minutes())),
	}}, nil
}

// InstallUpdate begins the installation of a new version. This server stops soon after.
func (s *Service) InstallUpdate(ctx context.Context, version string) (Updates, error) {
	if !s.updater.asked.CompareAndSwap(false, true) {
		return Updates{}, ErrUpdating
	}
	defer s.updater.asked.Store(false) // the state of the node says the rest
	if err := s.checkUpdate(ctx, version); err != nil {
		return Updates{}, err
	}
	// The service that installs would go on without us.
	if err := s.agent.InstallUpdate(context.WithoutCancel(ctx), version); err != nil {
		return Updates{}, err
	}
	signal(s.updater.begun)
	return s.Updates(ctx)
}

// follow writes the end of an update in the audit log, even when another server, or
// another version, began it.
func (u *updater) follow(ctx context.Context) {
	for ctx.Err() == nil {
		wait := installCheck
		node, err := u.service.agent.NodeUpdate(ctx)
		switch {
		case err != nil:
			u.log.Error("cannot read the state of the last update", "error", err)
		case node.Attempt.Active():
			wait = installFollow
		case node.Attempt != nil:
			if err := u.record(ctx, *node.Attempt); err != nil && ctx.Err() == nil {
				u.log.Error("cannot write the end of the update in the audit log", "error", err)
			}
		}
		waitFor(ctx, u.begun, wait)
	}
}

func (u *updater) record(ctx context.Context, a nodeupdate.Attempt) error {
	at := a.Ended
	if a.Lost() {
		at = a.Until
	}
	if at.Equal(u.recorded) || time.Since(at) > installRecorded {
		return nil
	}
	last, err := u.service.store.Audit(ctx, store.AuditFilter{Actions: []string{installUpdate}, ActorKind: access.VirtualFleet, Limit: 1})
	if err != nil {
		return err
	}
	if len(last.Items) == 0 || last.Items[0].At.Before(at.Truncate(time.Millisecond)) { // else it was before a restart
		e := store.AuditEntry{At: time.Now(), Actor: access.Actor{Kind: access.VirtualFleet}, Action: installUpdate, Target: a.To, Result: store.AuditDone}
		if a.Phase != nodeupdate.Done {
			e.Result = store.AuditFailed
			switch a.Phase {
			case nodeupdate.Failed:
				e.Message = "nothing has changed: " + a.Message
			case nodeupdate.Returned:
				e.Message = fmt.Sprintf("back to the version %s: %s", a.From, a.Message)
			case nodeupdate.Broken:
				e.Message = a.Message
			default:
				e.Message = "the installation stopped before its end"
			}
		}
		if err := u.service.store.Record(ctx, e); err != nil {
			return err
		}
	}
	u.recorded = at
	// All that waited for the end.
	u.service.deployer.wake()
	u.service.keeper.wake()
	u.service.registrar.wake()
	u.service.certifier.wake()
	signal(u.service.routines.work)
	return nil
}
