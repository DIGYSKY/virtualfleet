package core

import (
	"slices"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// quiet stops the regular measures: the test takes them itself with look.
func (n *node) quiet() {
	n.loads()
	n.stop()
	<-n.runner
	// The state counts in milliseconds: an operation that ended during the one
	// when a measure begins may have been seen halfway.
	time.Sleep(2 * time.Millisecond)
}

func (n *node) look() {
	n.t.Helper()
	n.monitor.round(n.t.Context())
}

func (n *node) alerts() []Alert {
	n.t.Helper()
	list, err := n.Alerts(n.t.Context())
	if err != nil {
		n.t.Fatal(err)
	}
	return list
}

// one returns the only alert, which must be of this kind.
func (n *node) one(kind AlertKind) Alert {
	n.t.Helper()
	list := n.alerts()
	if len(list) != 1 || list[0].Kind != kind {
		n.t.Fatalf("alerts = %+v, want one of kind %s", list, kind)
	}
	return list[0]
}

func (n *node) none(when string) {
	n.t.Helper()
	if list := n.alerts(); len(list) != 0 {
		n.t.Fatalf("%s: alerts = %+v", when, list)
	}
}

func (n *node) mark(a Alert, seen bool) {
	n.t.Helper()
	if _, err := n.MarkAlert(n.t.Context(), a.ID, seen); err != nil {
		n.t.Fatal(err)
	}
}

func exit(code int, outOfMemory bool, ago time.Duration) *instance.Exit {
	return &instance.Exit{Code: code, OutOfMemory: outOfMemory, At: time.Now().Add(-ago)}
}

func TestAnUnexpectedStop(t *testing.T) {
	n := newNode(t)
	n.create("web")
	n.create("asked")
	n.act(instance.Stop, "asked")
	n.quiet()
	n.look()
	n.none("everything is as asked")

	n.ctrs.Alter("web", func(o *instance.Observed) {
		o.State, o.LastExit = instance.Stopped, exit(137, true, time.Minute)
	})
	n.look()
	a := n.one(StoppedAlert) // and not a drift as well
	if a.Instance != "web" || a.Reason != OutOfMemory || time.Since(a.Since) < 50*time.Second || !a.SeenAt.IsZero() {
		t.Errorf("alert = %+v", a)
	}
	n.mark(a, true)
	n.look()
	if again := n.one(StoppedAlert); again.ID != a.ID || again.SeenAt.IsZero() {
		t.Errorf("after it was seen: %+v", again)
	}
	n.mark(a, false)
	if again := n.one(StoppedAlert); !again.SeenAt.IsZero() {
		t.Errorf("after it was shown again: %+v", again)
	}

	n.ctrs.SetDown(instance.Errorf(instance.CodeUnavailable, "down"))
	n.look()
	n.one(StoppedAlert) // nothing says that it has ended
	n.ctrs.SetDown(nil)
	n.ctrs.Alter("web", func(o *instance.Observed) { o.State, o.LastExit = instance.Running, nil })
	n.look()
	n.none("it runs again")
}

func TestAnInstanceThatEndsItsWork(t *testing.T) {
	n := newNode(t)
	n.wait(n.Create(t.Context(), CreateRequest{Name: "job", Kind: instance.Container, Spec: instance.Spec{Image: "x", Restart: "no"}}))
	n.quiet()
	n.ctrs.Alter("job", func(o *instance.Observed) { o.State, o.LastExit = instance.Stopped, exit(0, false, 0) })
	n.look()
	n.none("the work is done")
	n.ctrs.Alter("job", func(o *instance.Observed) { o.LastExit = exit(3, false, 0) })
	n.look()
	if a := n.one(StoppedAlert); a.Reason != ExitError || a.ExitCode != 3 {
		t.Errorf("alert = %+v", a)
	}
}

func TestExternalInstances(t *testing.T) {
	n := newNode(t)
	n.quiet()
	put := func(id string, state instance.State, e *instance.Exit) {
		n.ctrs.Put(instance.Observed{EngineID: id, Name: id, State: state, LastExit: e})
	}
	put("old", instance.Stopped, exit(1, false, 60*24*time.Hour))
	put("stopped", instance.Stopped, exit(143, false, time.Minute))
	put("killed", instance.Stopped, exit(137, false, time.Minute))
	put("done", instance.Stopped, exit(0, false, time.Minute))
	n.vms.Put(instance.Observed{EngineID: "off", Name: "off", State: instance.Stopped, Crashed: true})
	n.look()
	n.none("nothing that VirtualFleet saw fail")

	put("failed", instance.Stopped, exit(1, false, time.Minute))
	n.vms.Put(instance.Observed{EngineID: "vm", Name: "vm", State: instance.Running})
	n.look()
	if a := n.one(StoppedAlert); a.Instance != "failed" || a.ExitCode != 1 {
		t.Errorf("alert = %+v", a)
	}
	n.ctrs.Remove("failed")
	n.vms.Alter("vm", func(o *instance.Observed) { o.State, o.Crashed = instance.Stopped, true })
	n.look()
	if a := n.one(StoppedAlert); a.Instance != "vm" || a.Reason != Crash || a.Type != instance.VM {
		t.Errorf("alert = %+v", a)
	}
	n.look()
	n.one(StoppedAlert)
}

func TestAnInstanceThatRestartsByItself(t *testing.T) {
	n := newNode(t)
	n.create("web")
	n.quiet()
	n.look()
	n.hub.publish(Event{Time: time.Now(), Kind: InstanceEvent, Action: "oom", Instance: "web", Type: instance.Container})
	n.ctrs.Alter("web", func(o *instance.Observed) { o.Restarts = 1 })
	n.look()
	a := n.one(StoppedAlert)
	if !a.Restarted || a.Reason != OutOfMemory {
		t.Errorf("alert = %+v", a)
	}
	n.look()
	if again := n.one(StoppedAlert); again.ID != a.ID || !again.LastAt.Equal(a.LastAt) {
		t.Errorf("a moment later: %+v, was %+v", again, a)
	}
	n.mark(a, true)
	n.ctrs.Alter("web", func(o *instance.Observed) {
		o.State, o.Restarts, o.LastExit = instance.Restarting, 2, exit(1, false, 0)
	})
	n.look()
	if again := n.one(StoppedAlert); again.SeenAt.IsZero() || again.Reason != ExitError {
		t.Errorf("the loop goes on: %+v", again)
	}
	n.ctrs.Alter("web", func(o *instance.Observed) { o.State, o.LastExit = instance.Running, nil })
	n.look()
	n.one(StoppedAlert)
	for _, open := range n.sentinel.open {
		open.LastAt = open.LastAt.Add(-2 * quietOnceSeen)
	}
	n.look()
	n.none("seen, and quiet since")
}

func TestHealthAndDrift(t *testing.T) {
	n := newNode(t)
	n.create("web")
	n.quiet()
	n.ctrs.Alter("web", func(o *instance.Observed) { o.Health = instance.Starting })
	n.look()
	n.none("it is starting")
	n.ctrs.Alter("web", func(o *instance.Observed) { o.Health = instance.Unhealthy })
	n.look()
	a := n.one(HealthAlert)
	n.ctrs.Alter("web", func(o *instance.Observed) { o.Health = instance.Starting })
	n.look()
	if again := n.one(HealthAlert); again.ID != a.ID {
		t.Error("the alert started afresh")
	}
	n.ctrs.Alter("web", func(o *instance.Observed) { o.Health, o.VCPU = instance.Healthy, 3 })
	n.look()
	n.none("the size was not asked for")

	n.ctrs.Alter("web", func(o *instance.Observed) { o.Name = "other" })
	n.look()
	a = n.one(DriftAlert)
	if a.Instance != "web" || a.Drift != "renamed to other" {
		t.Errorf("alert = %+v", a)
	}
	n.mark(a, true)
	n.ctrs.Alter("other", func(o *instance.Observed) { o.Name = "third" })
	n.look()
	if a := n.one(DriftAlert); !a.SeenAt.IsZero() {
		t.Error("another drift stays hidden")
	}
	no := false
	if _, err := n.ChangeSettings(t.Context(), SettingsChange{Drift: &no}); err != nil {
		t.Fatal(err)
	}
	n.look()
	n.none("nobody wants to know")
}

func TestAnInstanceCreatedDuringTheInventory(t *testing.T) {
	n := newNode(t)
	began := time.Now()
	inventory := n.agent.Inventory(t.Context(), nil)
	n.create("web")
	v, err := n.assemble(t.Context(), began, inventory)
	if err != nil || len(v.instances) != 1 || v.instances[0].Drift != "" || !v.instances[0].changing {
		t.Errorf("instances = %+v %v", v.instances, err)
	}
	time.Sleep(2 * time.Millisecond) // the precision of the state
	if v, _ = n.assemble(t.Context(), time.Now(), inventory); v.instances[0].Drift == "" {
		t.Error("really missing, and not said")
	}
}

func TestStorageAndMemory(t *testing.T) {
	n := newNode(t)
	n.quiet()
	check := func(used, memory int64) {
		n.t.Helper()
		v, err := n.assemble(t.Context(), time.Now(), agent.Inventory{})
		if err != nil {
			t.Fatal(err)
		}
		n.sentinel.check(t.Context(), v, agent.Reading{
			Node: &instance.NodeLoad{Memory: memory, MemoryTotal: 100}, Storage: []instance.Storage{{Name: "/data", Used: used, Capacity: 100}},
		}, facts{}, defaultSettings().Alerts)
	}
	check(85, 90)
	n.none("at the thresholds")
	check(86, 91)
	a := n.one(StorageAlert) // the memory must stay high for a while
	if a.Storage != "/data" || a.Percent != 86 || a.Threshold != 85 || a.Critical {
		t.Errorf("alert = %+v", a)
	}
	n.mark(a, true)
	check(85, 91)
	if a := n.one(StorageAlert); a.SeenAt.IsZero() || a.Percent != 85 {
		t.Errorf("just below the threshold: %+v", a)
	}
	check(96, 91)
	if a := n.one(StorageAlert); !a.SeenAt.IsZero() || !a.Critical {
		t.Errorf("almost full: %+v", a)
	}
	n.sentinel.over = n.sentinel.over.Add(-5 * time.Minute)
	check(10, 91)
	if a := n.one(MemoryAlert); a.Percent != 91 || time.Since(a.Since) < 4*time.Minute {
		t.Errorf("alert = %+v", a)
	}
	check(10, 50)
	n.none("back to normal")
}

func TestAlertsSurviveARestart(t *testing.T) {
	n := newNode(t)
	n.create("web")
	n.ctrs.Alter("web", func(o *instance.Observed) { o.State, o.LastExit = instance.Stopped, exit(1, false, 0) })
	n.eventually("the stop is reported", func() bool { return len(n.alerts()) == 1 })
	a := n.one(StoppedAlert)
	n.mark(a, true)
	n.shutdown()
	n.boot()
	again := n.one(StoppedAlert)
	if again.ID != a.ID || again.SeenAt.IsZero() || !again.Since.Equal(a.Since) {
		t.Errorf("after the restart: %+v, was %+v", again, a)
	}
	if _, err := n.MarkAlert(t.Context(), "none", true); instance.CodeOf(err) != instance.CodeNotFound {
		t.Errorf("unknown alert: %v", err)
	}
}

func TestSubscribersSeeAlerts(t *testing.T) {
	n := newNode(t)
	n.create("web")
	n.quiet()
	events := n.Subscribe(t.Context())
	n.ctrs.Alter("web", func(o *instance.Observed) { o.Health = instance.Unhealthy })
	n.look()
	n.mark(n.one(HealthAlert), true)
	n.ctrs.Alter("web", func(o *instance.Observed) { o.Health = instance.Healthy })
	n.look()
	var got []string
	for len(got) < 3 {
		if e := <-events; e.Kind == AlertEvent {
			got = append(got, e.Action+" "+e.Instance)
		}
	}
	if want := []string{"opened web", "changed web", "closed web"}; !slices.Equal(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}
}

func TestSettings(t *testing.T) {
	n := newNode(t)
	if s, err := n.Settings(t.Context()); err != nil || s != defaultSettings() {
		t.Errorf("defaults = %+v %v", s, err)
	}
	storage, days := 70, 30
	if _, err := n.ChangeSettings(t.Context(), SettingsChange{StoragePercent: &storage}); err != nil {
		t.Fatal(err)
	}
	if _, err := n.ChangeSettings(t.Context(), SettingsChange{HistoryDays: &days}); err != nil {
		t.Fatal(err)
	}
	want := defaultSettings()
	want.Alerts.StoragePercent, want.HistoryDays = 70, 30
	if s, err := n.Settings(t.Context()); err != nil || s != want {
		t.Errorf("settings = %+v %v, want %+v", s, err, want)
	}
	for _, bad := range []int{0, 100, -1} {
		if _, err := n.ChangeSettings(t.Context(), SettingsChange{MemoryPercent: &bad}); instance.CodeOf(err) != instance.CodeInvalid {
			t.Errorf("memory threshold %d: %v", bad, err)
		}
	}
	// What a later version adds has its default value.
	if err := n.state.SetSetting(t.Context(), settingsKey, map[string]any{"history_days": 7}); err != nil {
		t.Fatal(err)
	}
	want = defaultSettings()
	want.HistoryDays = 7
	if s, err := n.Settings(t.Context()); err != nil || s != want {
		t.Errorf("settings = %+v %v, want %+v", s, err, want)
	}
}
