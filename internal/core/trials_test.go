package core

import (
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/nodeupdate"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// tried runs a schedule and what it asks to try, and gives the outcome for an instance.
func (n *node) tried(schedule, name string) *store.Trial {
	n.t.Helper()
	if _, err := n.RunSchedule(n.t.Context(), schedule); err != nil {
		n.t.Fatal(err)
	}
	n.eventually("every backup ends", func() bool {
		return !slices.ContainsFunc(n.backups(), func(b Backup) bool { return !b.Done() })
	})
	for more := true; more; {
		var err error
		if more, err = n.keeper.tryNext(n.t.Context(), time.Now()); err != nil {
			n.t.Fatal(err)
		}
	}
	for _, b := range n.backups() { // the newest first
		if b.Instance == name {
			return b.Trial
		}
	}
	return nil
}

// copies lists what the engines have for trials.
func (n *node) copies() []string {
	var out []string
	for _, engine := range []interface {
		Calls() []string
	}{n.ctrs, n.vms} {
		for _, call := range engine.Calls() {
			if strings.Contains(call, instance.TrialPrefix) {
				out = append(out, call)
			}
		}
	}
	return out
}

// observed lists what people see, even what VirtualFleet does not manage.
func (n *node) observed() ([]Instance, error) {
	v, err := n.Service.look(n.t.Context())
	return v.instances, err
}

func (n *node) schedule(trial bool) {
	n.t.Helper()
	if _, err := n.PutSchedule(n.t.Context(), ScheduleRequest{Name: "nightly", Config: store.ScheduleConfig{All: true, Minute: 120, Trial: trial}}); err != nil {
		n.t.Fatal(err)
	}
}

func TestScheduleTriesItsBackups(t *testing.T) {
	n := newNode(t)
	n.destinationAt("nas")
	n.create("web")
	n.schedule(false)
	if got := n.tried("nightly", "web"); got != nil || len(n.copies()) > 0 {
		t.Fatalf("nobody asked for a trial: %+v %v", got, n.copies())
	}
	n.schedule(true)
	n.createVM("mail")
	got := n.tried("nightly", "web")
	if got == nil || got.Status != store.TrialSucceeded || got.Error != "" || got.FinishedAt.IsZero() {
		t.Fatalf("trial = %+v", got)
	}
	if vm := n.tried("nightly", "mail"); vm != nil { // it was tried just before
		t.Errorf("a second trial in the month: %+v", vm)
	}
	trials, err := n.state.Trials(t.Context())
	if err != nil || len(trials) != 2 || trials[0].Status != store.TrialSucceeded || trials[1].Status != store.TrialSucceeded {
		t.Fatalf("trials = %+v %v", trials, err)
	}
	for _, trial := range trials {
		if n.ctrs.Get(trial.Copy()) != nil || n.vms.Get(trial.Copy()) != nil {
			t.Errorf("the copy %s is still there", trial.Copy())
		}
	}
	if len(n.copies()) == 0 {
		t.Error("no copy was made")
	}
	list, err := n.observed()
	if err != nil || len(list) != 2 {
		t.Errorf("instances = %+v %v", list, err)
	}
	if n.ctrs.Get("web").State != instance.Running {
		t.Error("the original stopped")
	}
}

func TestCopyThatStopsOpensAnAlertUntilOneWorks(t *testing.T) {
	n := newNode(t)
	n.destinationAt("nas")
	n.create("web")
	n.schedule(true)
	n.ctrs.EndAtOnce(&instance.Exit{Code: 3})
	got := n.tried("nightly", "web")
	if got != nil && strings.Contains(got.Failure, "\n") {
		t.Errorf("the alert has what the program wrote: %q", got.Failure)
	}
	if got == nil || got.Status != store.TrialFailed || !strings.Contains(got.Error, "code 3") {
		t.Fatalf("trial = %+v", got)
	}
	n.eventually("an alert opens", func() bool { return len(n.alerts()) == 1 })
	if a := n.one(BackupAlert); !a.Trial || a.Instance != "web" || a.Schedule != "nightly" || !strings.Contains(a.Error, "code 3") {
		t.Errorf("alert = %+v", a)
	}

	// One that cannot be made does not say that all is well.
	n.ctrs.EndAtOnce(nil)
	n.ctrs.Fail("check", instance.Errorf(instance.CodeNoSpace, "no room"))
	if got = n.tried("nightly", "web"); got == nil || got.Status != store.TrialSkipped || got.Error != "no room" || got.Failure == "" {
		t.Fatalf("trial = %+v", got)
	}
	n.monitor.wake()
	time.Sleep(100 * time.Millisecond)
	n.one(BackupAlert)

	n.ctrs.Fail("check", nil)
	if got = n.tried("nightly", "web"); got == nil || got.Status != store.TrialSucceeded || got.Failure != "" {
		t.Fatalf("trial = %+v", got)
	}
	n.eventually("the alert ends", func() bool { return len(n.alerts()) == 0 })

	// A program that has nothing more to do is no failure.
	n.ctrs.EndAtOnce(&instance.Exit{})
	trials, _ := n.state.Trials(t.Context())
	trials[0].StartedAt = time.Now().Add(-31 * day)
	if err := n.state.PutTrial(t.Context(), trials[0]); err != nil {
		t.Fatal(err)
	}
	if got = n.tried("nightly", "web"); got == nil || got.Status != store.TrialSucceeded || len(got.Notes) != 1 {
		t.Errorf("trial = %+v", got)
	}
}

func TestInterruptedTrialLeavesNoCopy(t *testing.T) {
	n := newNode(t)
	n.create("web")
	i := n.get("web")
	trial := store.Trial{ID: uuid.NewV4().String(), ScheduleID: "gone", InstanceID: i.ID, Instance: "web", Kind: instance.Container, Status: store.TrialRunning, StartedAt: time.Now()}
	if err := n.state.PutTrial(t.Context(), trial); err != nil {
		t.Fatal(err)
	}
	target, err := n.state.ManagedTrial(t.Context(), trial.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := n.ctrs.Create(t.Context(), target, instance.Spec{Image: "web"}); err != nil {
		t.Fatal(err)
	}
	if list, err := n.observed(); err != nil || len(list) != 1 {
		t.Errorf("someone sees the copy: %+v %v", list, err)
	}
	if _, err := n.keeper.tryNext(t.Context(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if n.ctrs.Get(target.Name()) != nil {
		t.Error("the copy is still there")
	}
	if left, err := n.state.Trials(t.Context()); err != nil || len(left) != 0 { // its schedule is gone
		t.Errorf("trials = %+v %v", left, err)
	}
	if n.ctrs.Get("web") == nil {
		t.Error("the original is gone")
	}
}

func TestDueTrial(t *testing.T) {
	now := time.Now()
	schedules := []store.Schedule{{ID: "s", Config: store.ScheduleConfig{Trial: true}}, {ID: "off"}, {ID: "paused", Config: store.ScheduleConfig{Trial: true, Paused: true}}}
	instances := []store.Instance{{ID: "a"}, {ID: "b"}}
	good := func(id, of string, ago time.Duration) store.Backup {
		return store.Backup{ID: id, InstanceID: of, ScheduleID: "s", Status: store.BackupSucceeded, FinishedAt: now.Add(-ago)}
	}
	with := func(b store.Backup, change func(*store.Backup)) store.Backup {
		change(&b)
		return b
	}
	trial := func(of, backup string, status store.TrialStatus, ago time.Duration) store.Trial {
		return store.Trial{ScheduleID: "s", InstanceID: of, BackupID: backup, Status: status, StartedAt: now.Add(-ago)}
	}
	for name, test := range map[string]struct {
		backups []store.Backup
		trials  []store.Trial
		want    string
	}{
		"nothing":           {},
		"the newest":        {backups: []store.Backup{good("2", "a", time.Hour), good("1", "a", 2*time.Hour)}, want: "2"},
		"too late":          {backups: []store.Backup{good("1", "a", 7*time.Hour)}},
		"not asked for":     {backups: []store.Backup{with(good("1", "a", 0), func(b *store.Backup) { b.ScheduleID = "off" })}},
		"paused":            {backups: []store.Backup{with(good("1", "a", 0), func(b *store.Backup) { b.ScheduleID = "paused" })}},
		"damaged":           {backups: []store.Backup{with(good("1", "a", 0), func(b *store.Backup) { b.Error = "x" })}},
		"the state":         {backups: []store.Backup{good("1", backup.StateOwner, 0)}},
		"instance gone":     {backups: []store.Backup{good("1", "c", 0)}},
		"the copy is left":  {backups: []store.Backup{with(good("2", "a", 0), func(b *store.Backup) { b.CopyOf = "1" }), good("1", "a", 0)}, want: "1"},
		"backups go on":     {backups: []store.Backup{{ID: "2", Status: store.BackupWaiting}, good("1", "a", 0)}},
		"tried this month":  {backups: []store.Backup{good("2", "a", 0)}, trials: []store.Trial{trial("a", "1", store.TrialSucceeded, 20*day)}},
		"a month ago":       {backups: []store.Backup{good("2", "a", 0)}, trials: []store.Trial{trial("a", "1", store.TrialSucceeded, 30*day-time.Hour)}, want: "2"},
		"failed yesterday":  {backups: []store.Backup{good("2", "a", 0)}, trials: []store.Trial{trial("a", "1", store.TrialFailed, day)}, want: "2"},
		"same backup":       {backups: []store.Backup{good("1", "a", 0)}, trials: []store.Trial{trial("a", "1", store.TrialFailed, time.Hour)}},
		"never tried first": {backups: []store.Backup{good("1", "a", 0), good("2", "b", 0)}, trials: []store.Trial{trial("a", "0", store.TrialFailed, day)}, want: "2"},
		"oldest first": {
			backups: []store.Backup{good("1", "a", 0), good("2", "b", 0)}, want: "2",
			trials: []store.Trial{trial("a", "0", store.TrialFailed, day), trial("b", "0", store.TrialSkipped, 2*day)},
		},
	} {
		got, _ := dueTrial(schedules, instances, test.backups, test.trials, now)
		id := ""
		if got != nil {
			id = got.ID
		}
		if id != test.want {
			t.Errorf("%s: %q, want %q", name, id, test.want)
		}
	}
}

func TestCopyIsAlone(t *testing.T) {
	m := backup.Manifest{Kind: instance.Container, Spec: instance.Spec{
		Image: "web", Network: "shop", NICs: []string{"other"}, ShareNetwork: "vpn", IP: "10.0.0.2", Aliases: []string{"db"}, Protected: true, Restart: "always",
		Ports: []instance.Port{{Host: 80, Container: 80}}, Devices: []string{"/dev/dri"}, Capabilities: []string{"SYS_ADMIN", "CHOWN"}, BackupExport: "postgresql",
		Mounts: []instance.Mount{{Source: "/srv/photos", Target: "/photos"}, {Source: "data", Target: "/data"}, {Source: "data", Target: "/again", ReadOnly: true}},
	}}
	got, renamed, notes, err := alone(m, "vf-trial-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Network != "" || got.NICs != nil || got.ShareNetwork != "" || got.IP != "" || got.Aliases != nil || got.Ports != nil || got.Devices != nil ||
		!slices.Equal(got.Capabilities, []string{"CHOWN"}) || got.Protected || got.Restart != "no" || got.BackupExport != "" {
		t.Errorf("spec = %+v", got)
	}
	want := []instance.Mount{{Source: "vf-trial-1-data", Target: "/data"}, {Source: "vf-trial-1-data", Target: "/again", ReadOnly: true}}
	if !slices.Equal(got.Mounts, want) || len(renamed) != 1 || renamed["data"] != "vf-trial-1-data" {
		t.Errorf("mounts = %+v, renamed = %v", got.Mounts, renamed)
	}
	if text := strings.Join(notes, "\n"); !strings.Contains(text, "/srv/photos") || !strings.Contains(text, "devices") || !strings.Contains(text, "capabilities") {
		t.Errorf("notes = %q", notes)
	}
	if m.Spec.Mounts[1].Source != "data" || m.Spec.Ports == nil {
		t.Error("the settings of the backup changed")
	}
	for _, spec := range []instance.Spec{{Privileged: true}, {Mounts: []instance.Mount{{Source: "/var/run/docker.sock"}}}, {Mounts: []instance.Mount{{Source: "/"}}}} {
		if _, _, _, err := alone(backup.Manifest{Kind: instance.Container, Spec: spec}, "vf-trial-1"); err == nil {
			t.Errorf("%+v can be tried", spec)
		}
	}
	vm, _, notes, err := alone(backup.Manifest{Kind: instance.VM, Spec: instance.Spec{PCI: []string{"0000:01:00.0"}, NICs: []string{"lan"}, MAC: "52:54:00:00:00:01", Boot: "network", Firewall: new(true)}}, "vf-trial-1")
	if err != nil || vm.PCI != nil || vm.NICs != nil || vm.MAC != "" || vm.Boot != "" || vm.Guarded() || instance.On(vm.Autostart) || len(notes) != 1 {
		t.Errorf("vm = %+v %q %v", vm, notes, err)
	}
}

func TestTrialLeavesMemoryToTheOthers(t *testing.T) {
	n := newNode(t)
	n.monitor.mu.Lock()
	n.monitor.latest.Node = &NodeLoad{MemoryTotal: 4 << 30, Memory: 2 << 30}
	n.monitor.latest.Instances = []InstanceLoad{{Name: "db", Kind: instance.Container, Memory: 100 << 20}}
	n.monitor.mu.Unlock()
	if err := n.memoryFor("vm", instance.VM, instance.Spec{Memory: 2 << 30}); err == nil {
		t.Error("a VM would take all that is left")
	}
	if err := n.memoryFor("vm", instance.VM, instance.Spec{Memory: 1 << 30}); err != nil {
		t.Error(err)
	}
	if err := n.memoryFor("db", instance.Container, instance.Spec{Memory: 8 << 30}); err != nil { // far from its limit
		t.Error(err)
	}
}

func TestNoTrialDuringAnUpdate(t *testing.T) {
	n := newNode(t)
	n.destinationAt("nas")
	n.create("web")
	n.schedule(true)
	if _, err := n.RunSchedule(t.Context(), "nightly"); err != nil {
		t.Fatal(err)
	}
	n.eventually("every backup ends", func() bool {
		return !slices.ContainsFunc(n.backups(), func(b Backup) bool { return !b.Done() })
	})
	now := time.Now()
	attempt := nodeupdate.Attempt{ID: "20260101T000000Z", From: "1.0.0", To: "1.0.1", Phase: nodeupdate.Installing, Started: now, Until: now.Add(time.Minute)}
	n.host.updates.SetUpdate(nodeupdate.State{Ready: true, Attempt: &attempt})
	if more, err := n.keeper.tryNext(t.Context(), now); more || err != nil {
		t.Errorf("a trial begins: %v", err)
	}
	if trials, err := n.state.Trials(t.Context()); err != nil || len(trials) > 0 {
		t.Errorf("trials = %+v %v", trials, err)
	}
	n.host.updates.SetUpdate(nodeupdate.State{Ready: true})
	if more, err := n.keeper.tryNext(t.Context(), now); !more || err != nil {
		t.Errorf("the trial never comes: %v", err)
	}
}
