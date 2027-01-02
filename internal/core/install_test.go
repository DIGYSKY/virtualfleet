package core

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/driver/drivertest"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/nodebridge"
	"github.com/DIGYSKY/virtualfleet/internal/nodeupdate"
	"github.com/DIGYSKY/virtualfleet/internal/nodewall"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// working is a state where something may be in progress.
type working struct {
	store.Store
	operations []store.Operation
	releases   []store.Release
	backups    []store.Backup
	executions []store.Execution
	runs       []store.Run
}

func (w *working) Open(context.Context) ([]store.Operation, error) { return w.operations, nil }

func (w *working) CurrentReleases(context.Context) ([]store.Release, error) { return w.releases, nil }

func (w *working) Backups(context.Context) ([]store.Backup, error) { return w.backups, nil }

func (w *working) Runs(context.Context, string) ([]store.Run, error) { return w.runs, nil }

func (w *working) Executions(context.Context, string) ([]store.Execution, error) {
	return w.executions, nil
}

// updatable returns a service that does not run, on a node where the version 1.0.1 can
// be installed.
func updatable(t *testing.T) (*Service, *working, *fakeMachine) {
	t.Helper()
	n := newNode(t)
	w := &working{Store: n.state}
	s := New(w, n.past, n.seen, n.local, n.authority, "v1.0.0", slog.New(slog.DiscardHandler))
	if err := n.state.SetSetting(t.Context(), updatesKey, seenRelease{Latest: "1.0.1"}); err != nil {
		t.Fatal(err)
	}
	n.host.updates.SetUpdate(nodeupdate.State{Ready: true})
	return s, w, n.host
}

// updates makes the node install a version, or end.
func (n *node) updates(phase nodeupdate.Phase) {
	now := time.Now()
	a := nodeupdate.Attempt{ID: "20260101T000000Z", From: "1.0.0", To: "1.0.1", Phase: phase, Started: now, Until: now.Add(time.Minute)}
	if !phase.Going() {
		a.Ended = now
	}
	n.host.updates.SetUpdate(nodeupdate.State{Ready: true, Attempt: &a})
	signal(n.updater.begun)
}

func TestInstallUpdate(t *testing.T) {
	s, _, host := updatable(t)
	if u, err := s.Updates(t.Context()); err != nil || !u.Installable || u.Attempt != nil || s.Updating(t.Context()) {
		t.Fatalf("%+v %v", u, err)
	}
	if plan, err := s.PlanUpdate(t.Context(), "1.0.1"); err != nil || len(plan.Actions) != 3 || s.Updating(t.Context()) {
		t.Errorf("plan = %q %v", plan.Actions, err)
	}
	host.updates.FailUpdates(errors.New("on hold"))
	if _, err := s.InstallUpdate(t.Context(), "1.0.1"); err == nil || s.Updating(t.Context()) {
		t.Errorf("refused by the helper: %v", err)
	}
	host.updates.FailUpdates(nil)
	u, err := s.InstallUpdate(t.Context(), "1.0.1")
	if err != nil || u.Attempt == nil || u.Attempt.To != "1.0.1" || !s.Updating(t.Context()) {
		t.Errorf("%+v %v", u, err)
	}
	if _, err := s.InstallUpdate(t.Context(), "1.0.1"); instance.CodeOf(err) != instance.CodeBusy {
		t.Errorf("twice: %v", err)
	}
}

func TestUpdatesThatCannotBegin(t *testing.T) {
	for name, c := range map[string]struct {
		version string
		prepare func(s *Service, w *working, host *fakeMachine)
		code    instance.Code
		busy    string
	}{
		"another version": {"1.0.2", nil, instance.CodeInvalid, ""},
		"no helper": {"1.0.1", func(_ *Service, _ *working, host *fakeMachine) {
			host.updates.SetUpdate(nodeupdate.State{})
		}, instance.CodeUnavailable, ""},
		"built by hand": {"1.0.1", func(s *Service, _ *working, _ *fakeMachine) { s.version = "e2a1b3c" }, instance.CodeUnavailable, ""},
		"up to date":    {"1.0.1", func(s *Service, _ *working, _ *fakeMachine) { s.version = "v1.0.1" }, instance.CodeInvalid, ""},
		"operation": {"1.0.1", func(_ *Service, w *working, _ *fakeMachine) {
			w.operations = []store.Operation{{Instance: "web", Status: store.Pending}}
		}, instance.CodeBusy, "operation"},
		"deployment": {"1.0.1", func(_ *Service, w *working, _ *fakeMachine) {
			w.releases = []store.Release{{Status: store.ReleaseLive}, {Status: store.ReleaseWaiting}}
		}, instance.CodeBusy, "deployment"},
		"backup": {"1.0.1", func(_ *Service, w *working, _ *fakeMachine) {
			w.backups = []store.Backup{{Status: store.BackupRunning}}
		}, instance.CodeBusy, "backup"},
		"routine": {"1.0.1", func(_ *Service, w *working, _ *fakeMachine) {
			w.executions = []store.Execution{{Status: store.RunRunning}}
		}, instance.CodeBusy, "routine"},
		"script": {"1.0.1", func(_ *Service, w *working, _ *fakeMachine) {
			w.runs = []store.Run{{Status: store.RunWaiting}}
		}, instance.CodeBusy, "script"},
		"bridge": {"1.0.1", func(_ *Service, _ *working, host *fakeMachine) {
			host.Set(nodebridge.State{Trial: &nodebridge.Trial{Phase: nodebridge.Waiting}})
		}, instance.CodeBusy, "bridge"},
		"firewall": {"1.0.1", func(_ *Service, _ *working, host *fakeMachine) {
			host.wall.Set(nodewall.Config{Driver: "ufw"})
			host.wall.Change(func(s *nodewall.State) { s.Trial = &nodewall.Trial{Phase: nodewall.Waiting} })
		}, instance.CodeBusy, "firewall"},
		"what ended": {"1.0.1", func(_ *Service, w *working, host *fakeMachine) {
			w.releases = []store.Release{{Status: store.ReleaseLive}}
			w.backups = []store.Backup{{Status: store.BackupSucceeded}}
			w.executions = []store.Execution{{Status: store.RunMissed}}
			w.runs = []store.Run{{Status: store.RunFailed}}
			host.Set(nodebridge.State{Trial: &nodebridge.Trial{Phase: nodebridge.Undone}})
		}, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			s, w, host := updatable(t)
			if c.prepare != nil {
				c.prepare(s, w, host)
			}
			for _, begin := range []func() error{
				func() error { _, err := s.PlanUpdate(t.Context(), c.version); return err },
				func() error { _, err := s.InstallUpdate(t.Context(), c.version); return err },
			} {
				err := begin()
				if c.code == "" {
					if err != nil {
						t.Error(err)
					}
					continue
				}
				var known *instance.Error
				if !errors.As(err, &known) || known.Code != c.code || known.Details["busy"] != c.busy {
					t.Errorf("error = %+v", err)
				}
			}
			if s.Updating(t.Context()) != (c.code == "") {
				t.Error("it waits for an update that did not begin")
			}
		})
	}
}

func TestNothingBeginsDuringAnUpdate(t *testing.T) {
	s, w, host := updatable(t)
	now := time.Now()
	attempt := nodeupdate.Attempt{ID: "20260101T000000Z", From: "1.0.0", To: "1.0.1", Phase: nodeupdate.Installing, Started: now, Until: now.Add(time.Minute)}
	host.updates.SetUpdate(nodeupdate.State{Ready: true, Attempt: &attempt})
	w.releases = []store.Release{{ID: "r", AppID: "gone", Status: store.ReleaseWaiting}}
	if again, err := s.deployer.round(t.Context()); again || err != nil {
		t.Errorf("a deployment begins: %v", err)
	}
	w.backups = []store.Backup{{ID: "b", InstanceID: "gone", Status: store.BackupWaiting}}
	if more, err := s.keeper.next(t.Context()); more || err != nil {
		t.Errorf("a backup begins: %v", err)
	}
	// A helper that died blocks nothing for long.
	lost := attempt
	lost.Until = now.Add(-time.Second)
	host.updates.SetUpdate(nodeupdate.State{Ready: true, Attempt: &lost})
	if again, err := s.deployer.round(t.Context()); !again || err != nil || s.Updating(t.Context()) {
		t.Errorf("deployments wait forever: %v", err)
	}
	if u, err := s.Updates(t.Context()); err != nil || u.Attempt == nil || u.Attempt.Phase != nodeupdate.Broken || u.Attempt.Cause != nodeupdate.Interrupted {
		t.Errorf("%+v %v", u, err)
	}
}

func TestStatsWaitForTheEndOfAnUpdate(t *testing.T) {
	s, _, host := updatable(t)
	settle(t, s)
	p := newProject(t, s)
	if _, err := s.ChangeSharing(t.Context(), SharingChange{Stats: new(true)}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for want, phase := range []nodeupdate.Phase{nodeupdate.Installing, nodeupdate.Done} {
		host.updates.SetUpdate(nodeupdate.State{Ready: true, Attempt: &nodeupdate.Attempt{Phase: phase, Started: now, Ended: now, Until: now.Add(time.Minute)}})
		if err := s.sharer.sendStats(t.Context(), now.UTC()); err != nil || len(p.got) != want {
			t.Errorf("%s: %d reports, want %d: %v", phase, len(p.got), want, err)
		}
	}
}

func TestCleaningAndSearchesWaitForAnUpdate(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	none := int64(0)
	if _, err := n.ChangeSettings(t.Context(), SettingsChange{BuildCacheLimit: &none}); err != nil {
		t.Fatal(err)
	}
	n.shop(f, AppRequest{})
	n.settled("web", 1)
	before := len(n.ctrs.Cache())

	now := time.Now()
	n.host.updates.SetUpdate(nodeupdate.State{Ready: true, Attempt: &nodeupdate.Attempt{From: "1.0.0", To: "1.0.1", Phase: nodeupdate.Installing, Started: now, Until: now.Add(time.Minute)}})
	n.trimBatch = drivertest.StepSize
	small := int64(drivertest.StepSize)
	if _, err := n.ChangeSettings(t.Context(), SettingsChange{BuildCacheLimit: &small}); err != nil {
		t.Fatal(err)
	}
	if pause, err := n.deployer.trimStep(t.Context(), map[string]int64{}); pause != 0 || instance.CodeOf(err) != instance.CodeBusy {
		t.Errorf("trim: %s %v", pause, err)
	}
	if got := len(n.ctrs.Cache()); got != before {
		t.Errorf("cache: %d steps, %d before", got, before)
	}

	if err := n.state.SetSetting(t.Context(), imagesKey, imagesState{}); err != nil {
		t.Fatal(err)
	}
	if err := n.freshness.turn(t.Context()); err != nil {
		t.Fatal(err)
	}
	if state, err := n.imagesState(t.Context()); err != nil || !state.LookedAt.IsZero() {
		t.Errorf("the registries were asked: %+v %v", state, err)
	}
}

func TestWorthTelling(t *testing.T) {
	now := time.Now()
	for _, c := range []struct {
		phase   nodeupdate.Phase
		ended   time.Duration
		running string
		want    bool
	}{
		{nodeupdate.Installing, 0, "v1.0.0", true},
		{nodeupdate.Installing, 0, "v1.0.1", true},
		{nodeupdate.Done, time.Minute, "v1.0.1", true},
		{nodeupdate.Done, 2 * time.Hour, "v1.0.1", false},
		{nodeupdate.Done, time.Minute, "v1.0.0", false}, // back by hand since
		{nodeupdate.Returned, 48 * time.Hour, "v1.0.0", true},
		{nodeupdate.Returned, time.Minute, "v1.0.1", false}, // installed by hand since
		{nodeupdate.Failed, time.Minute, "v1.0.2", false},
	} {
		a := nodeupdate.Attempt{From: "1.0.0", To: "1.0.1", Phase: c.phase, Ended: now.Add(-c.ended), Until: now.Add(time.Minute)}
		if got := worthTelling(&a, c.running); (got != nil) != c.want {
			t.Errorf("%s, %s ago, on %s: %+v", c.phase, c.ended, c.running, got)
		}
	}
}

func TestEndOfAnUpdateInTheAuditLog(t *testing.T) {
	s, _, _ := updatable(t)
	entries := func() []store.AuditEntry {
		page, err := s.store.Audit(t.Context(), store.AuditFilter{Actions: []string{installUpdate}, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		return page.Items
	}
	now := time.Now()
	attempt := nodeupdate.Attempt{From: "1.0.0", To: "1.0.1", Phase: nodeupdate.Returned, Ended: now, Until: now, Cause: nodeupdate.Silent, Message: "it did not answer in time"}
	old := attempt
	old.Ended = now.Add(-30 * day)
	for _, a := range []nodeupdate.Attempt{old, attempt, attempt} {
		if err := s.updater.record(t.Context(), a); err != nil {
			t.Fatal(err)
		}
	}
	s.updater.recorded = time.Time{} // another server
	if err := s.updater.record(t.Context(), attempt); err != nil {
		t.Fatal(err)
	}
	list := entries()
	if len(list) != 1 || list[0].Actor.Kind != access.VirtualFleet || list[0].Target != "1.0.1" || list[0].Result != store.AuditFailed ||
		list[0].Message != "back to the version 1.0.0: it did not answer in time" {
		t.Fatalf("audit = %+v", list)
	}
	attempt.Phase, attempt.Ended = nodeupdate.Done, time.Now().Add(time.Millisecond)
	if err := s.updater.record(t.Context(), attempt); err != nil {
		t.Fatal(err)
	}
	if list := entries(); len(list) != 2 || list[0].Result != store.AuditDone || list[0].Message != "" {
		t.Errorf("audit = %+v", list)
	}
}
