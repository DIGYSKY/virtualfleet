package core

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/driver/drivertest"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/job/jobtest"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func TestTimeAround(t *testing.T) {
	at := func(text string) time.Time {
		out, err := time.ParseInLocation("2006-01-02 15:04", text, time.Local) //nolint:gosmopolitan // the time of the node
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	now := at("2026-12-23 10:07") // a Wednesday
	for _, c := range []struct {
		name         string
		timing       store.Timing
		before, next string
	}{
		{"once a day", store.Timing{Minute: 9 * 60}, "2026-12-23 09:00", "2026-12-24 09:00"},
		{"later today", store.Timing{Minute: 22 * 60}, "2026-12-22 22:00", "2026-12-23 22:00"},
		{"some days", store.Timing{Minute: 9 * 60, Days: []time.Weekday{time.Monday, time.Friday}}, "2026-12-21 09:00", "2026-12-25 09:00"},
		{"often", store.Timing{Every: 15}, "2026-12-23 10:00", "2026-12-23 10:15"},
		{"often, from a time", store.Timing{Minute: 9*60 + 5, Every: 60}, "2026-12-23 10:05", "2026-12-23 11:05"},
		{"often, some days", store.Timing{Every: 60, Days: []time.Weekday{time.Tuesday}}, "2026-12-22 23:00", "2026-12-29 00:00"},
	} {
		if got := timeAround(c.timing, now, -1); !got.Equal(at(c.before)) {
			t.Errorf("%s: before = %s", c.name, got.Local()) //nolint:gosmopolitan // the time of the node
		}
		if got := timeAround(c.timing, now, 1); !got.Equal(at(c.next)) {
			t.Errorf("%s: next = %s", c.name, got.Local()) //nolint:gosmopolitan // the time of the node
		}
	}
}

// routine adds one, which does what do says.
func (n *node) routine(req RoutineRequest, do execute) Routine {
	n.t.Helper()
	n.routines.execute = do
	if req.Body == "" {
		req.Body = "echo"
	}
	r, err := n.PutRoutine(n.t.Context(), req)
	if err != nil {
		n.t.Fatal(err)
	}
	return r
}

func (n *node) executions(name string) string {
	n.t.Helper()
	list, err := n.Executions(n.t.Context(), name)
	if err != nil {
		n.t.Fatal(err)
	}
	out := make([]string, 0, len(list))
	for _, e := range slices.Backward(list) {
		out = append(out, string(e.Cause)+" "+string(e.Status))
	}
	return strings.Join(out, ", ")
}

func (n *node) become(name, want string) {
	n.t.Helper()
	n.eventually("the executions are "+want, func() bool { return n.executions(name) == want })
}

func fine(context.Context, store.Routine, store.Execution, bool, func(string)) error { return nil }

func TestRoutineRunsOnDemand(t *testing.T) {
	n := newNode(t)
	r := n.routine(RoutineRequest{
		Name: "tidy", Body: "# vf-input DAYS=3: How long\n# vf-secret TOKEN: Opens it\necho", Values: map[string]string{"TOKEN": "hunter2"},
	}, func(_ context.Context, r store.Routine, _ store.Execution, _ bool, say func(string)) error {
		say("days " + r.Work.Values["DAYS"])
		if r.Work.Secrets["TOKEN"] != "hunter2" {
			return errors.New("no token")
		}
		return nil
	})
	if r.Config.Timeout != 60 || !r.NextAt.IsZero() || r.Last != nil {
		t.Errorf("routine = %+v", r)
	}
	// The secret stays when nobody gives it again.
	n.routine(RoutineRequest{Name: "tidy", Body: r.Work.Body, Values: map[string]string{"DAYS": "5"}}, n.routines.execute)
	e, err := n.RunRoutine(access.With(t.Context(), access.Actor{Name: "ada"}), "tidy")
	if err != nil || e.Number != 1 || e.Reason != "ada" {
		t.Fatalf("execution = %+v %v", e, err)
	}
	n.become("tidy", "demand succeeded")
	lines, err := n.ExecutionLog(t.Context(), "tidy", 1, time.Time{}, true)
	if err != nil {
		t.Fatal(err)
	}
	var log []string
	for line, err := range lines {
		if err != nil {
			t.Fatal(err)
		}
		log = append(log, line.Text)
	}
	if got := strings.Join(log, "|"); got != "days 5|=> done" {
		t.Errorf("log = %s", got)
	}
	_, err = n.ExecutionLog(t.Context(), "tidy", 2, time.Time{}, false)
	n.refuses(instance.CodeNotFound, "number 2", err)
}

func TestRoutineRefusals(t *testing.T) {
	n := newNode(t)
	n.create("web")
	n.wait(n.Create(t.Context(), CreateRequest{Name: "desk", Kind: instance.VM, Spec: instance.Spec{Image: "debian-13"}}))
	for words, req := range map[string]RoutineRequest{
		"the script is empty":            {Name: "a", Body: " "},
		"a value for TOKEN":              {Name: "a", Body: "# vf-secret TOKEN: Opens it\necho"},
		"does not ask for the value ODD": {Name: "a", Body: "echo", Values: map[string]string{"ODD": "1"}},
		"every 5 minutes at most":        {Name: "a", Body: "echo", Config: store.RoutineConfig{At: &store.Timing{Every: 1}}},
		"from 00:00 to 23:59":            {Name: "a", Body: "echo", Config: store.RoutineConfig{At: &store.Timing{Minute: 1440}}},
		"unknown day 9":                  {Name: "a", Body: "echo", Config: store.RoutineConfig{At: &store.Timing{Days: []time.Weekday{9}}}},
		"from 1 to 1440 minutes":         {Name: "a", Body: "echo", Config: store.RoutineConfig{Timeout: 2000}},
		"invalid routine":                {Name: "A b", Body: "echo"},
		"nothing more":                   {Name: "a", Body: "echo", Config: store.RoutineConfig{Role: access.Admin}},
		"cannot use VirtualFleet":        {Name: "a", Body: "echo", Instance: "web", Config: store.RoutineConfig{Role: access.Viewer}},
		"an image is for a routine":      {Name: "a", Body: "echo", Instance: "web", Config: store.RoutineConfig{Image: "alpine"}},
		"not the name of an image":       {Name: "a", Body: "echo", Config: store.RoutineConfig{Image: "a b"}},
		"and not for /usr/bin/php":       {Name: "a", Body: "#!/usr/bin/php\n", Instance: "web"},
		"not created to run scripts":     {Name: "a", Body: "echo", Instance: "desk"},
		"unknown event":                  {Name: "a", Body: "echo", Config: store.RoutineConfig{Events: []store.RoutineEvent{"rain"}}},
		"alerts of the kind \"routine\"": {Name: "a", Body: "echo", Config: store.RoutineConfig{Events: []store.RoutineEvent{store.AlertOpened}, Alerts: []string{"routine"}}},
		"that waits for alerts":          {Name: "a", Body: "echo", Config: store.RoutineConfig{Alerts: []string{"stopped"}}},
		"that waits for events":          {Name: "a", Body: "echo", Config: store.RoutineConfig{About: []string{"web"}}},
	} {
		_, err := n.PutRoutine(t.Context(), req)
		n.refuses(instance.CodeInvalid, words, err)
	}
	_, err := n.RunRoutine(t.Context(), "none")
	n.refuses(instance.CodeNotFound, "none", err)
}

func TestRoutineRunsAtItsTime(t *testing.T) {
	n := newNode(t)
	r := n.routine(RoutineRequest{Name: "nightly", Config: store.RoutineConfig{At: &store.Timing{Minute: 3 * 60}}}, fine)
	due := r.NextAt
	plan := func(at time.Time) {
		t.Helper()
		if err := n.routines.plan(t.Context(), at); err != nil {
			t.Fatal(err)
		}
		signal(n.routines.work)
	}
	plan(due.Add(-time.Minute))
	if got := n.executions("nightly"); got != "" {
		t.Fatalf("too early: %s", got)
	}
	plan(due.Add(time.Minute))
	plan(due.Add(2 * time.Minute)) // once only
	n.become("nightly", "schedule succeeded")
	// The server was off the night after: in the morning, it is too late.
	plan(due.Add(30 * time.Hour))
	n.become("nightly", "schedule succeeded, schedule missed")
	if a := n.alerts(); len(a) != 0 {
		t.Errorf("alerts = %+v", a)
	}
}

func TestRoutineRunsOnceAtATime(t *testing.T) {
	n := newNode(t)
	release := make(chan struct{})
	r := n.routine(RoutineRequest{Name: "slow", Config: store.RoutineConfig{At: &store.Timing{Minute: 3 * 60}}},
		func(ctx context.Context, _ store.Routine, _ store.Execution, _ bool, _ func(string)) error {
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	run := func() error {
		_, err := n.RunRoutine(t.Context(), "slow")
		return err
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	n.become("slow", "demand running")
	n.refuses(instance.CodeBusy, "already running", run())
	n.refuses(instance.CodeBusy, "is running", n.DeleteRoutine(t.Context(), "slow"))
	if err := n.routines.plan(t.Context(), r.NextAt.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	n.become("slow", "demand running, schedule skipped")

	// A restart of the server gives it the same execution again.
	n.shutdown()
	n.carrier = fine
	n.boot()
	n.become("slow", "demand succeeded, schedule skipped")
	if err := n.DeleteRoutine(t.Context(), "slow"); err != nil {
		t.Fatal(err)
	}
	_, err := n.Routine(t.Context(), "slow")
	n.refuses(instance.CodeNotFound, "slow", err)
}

func TestRoutineIsCancelled(t *testing.T) {
	n := newNode(t)
	n.routine(RoutineRequest{Name: "slow"}, func(ctx context.Context, _ store.Routine, _ store.Execution, _ bool, _ func(string)) error {
		<-ctx.Done()
		return ctx.Err()
	})
	if _, err := n.RunRoutine(t.Context(), "slow"); err != nil {
		t.Fatal(err)
	}
	n.become("slow", "demand running")
	if err := n.CancelExecution(t.Context(), "slow", 1); err != nil {
		t.Fatal(err)
	}
	n.become("slow", "demand canceled")
	n.eventually("it is over", func() bool {
		return instance.CodeOf(n.CancelExecution(t.Context(), "slow", 1)) == instance.CodeInvalid
	})
}

func TestFailedRoutineAlerts(t *testing.T) {
	n := newNode(t)
	n.routine(RoutineRequest{Name: "tidy"}, func(_ context.Context, _ store.Routine, e store.Execution, _ bool, _ func(string)) error {
		if e.Number == 1 {
			return errors.New("the script ended with the code 3")
		}
		return nil
	})
	run := func() {
		t.Helper()
		if _, err := n.RunRoutine(t.Context(), "tidy"); err != nil {
			t.Fatal(err)
		}
	}
	run()
	n.become("tidy", "demand failed")
	n.eventually("an alert", func() bool { return len(n.alerts()) == 1 })
	if a := n.one(RoutineAlert); a.Routine != "tidy" || a.Execution != 1 || !strings.Contains(a.Error, "code 3") {
		t.Errorf("alert = %+v", a)
	}
	run()
	n.become("tidy", "demand failed, demand succeeded")
	n.eventually("the alert ends", func() bool { return len(n.alerts()) == 0 })
}

func TestExecutionsAreTrimmed(t *testing.T) {
	n := newNode(t)
	r := n.routine(RoutineRequest{Name: "often"}, fine)
	for range 5 {
		e := newExecution(r.ID, store.OnSchedule, time.Now())
		e.Status = store.RunSucceeded
		if _, err := n.state.AddExecution(t.Context(), e, time.Time{}); err != nil {
			t.Fatal(err)
		}
	}
	if err := n.state.TrimExecutions(t.Context(), 2); err != nil {
		t.Fatal(err)
	}
	list, err := n.Executions(t.Context(), "often")
	if err != nil || len(list) != 2 || list[0].Number != 5 || list[1].Number != 4 {
		t.Errorf("executions = %+v %v", list, err)
	}
	_, err = n.state.AddExecution(t.Context(), newExecution("gone", store.OnDemand, time.Now()), time.Time{})
	if !errors.Is(err, store.ErrNotFound) {
		t.Errorf("without its routine: %v", err)
	}
}

// commands records what the containers run.
type commands struct {
	mu   sync.Mutex
	list []drivertest.Command
	do   func(ctx context.Context, c drivertest.Command) (int, error)
}

func (c *commands) run(ctx context.Context, one drivertest.Command) (int, error) {
	c.mu.Lock()
	c.list = append(c.list, one)
	do := c.do
	c.mu.Unlock()
	if do == nil {
		return 0, nil
	}
	return do(ctx, one)
}

func (c *commands) all() []drivertest.Command {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.list)
}

type door struct{ closed atomic.Bool }

func (d *door) Close() error { d.closed.Store(true); return nil }

func (n *node) keep(req RoutineRequest) Routine {
	n.t.Helper()
	r, err := n.PutRoutine(n.t.Context(), req)
	if err != nil {
		n.t.Fatal(err)
	}
	return r
}

func (n *node) launch(name string) store.Execution {
	n.t.Helper()
	e, err := n.RunRoutine(n.t.Context(), name)
	if err != nil {
		n.t.Fatal(err)
	}
	return e
}

func (n *node) lastLog(name string) string {
	n.t.Helper()
	r, err := n.Routine(n.t.Context(), name)
	if err != nil {
		n.t.Fatal(err)
	}
	lines, err := n.ExecutionLog(n.t.Context(), name, r.Last.Number, time.Time{}, true)
	if err != nil {
		n.t.Fatal(err)
	}
	var out []string
	for line, err := range lines {
		if err != nil {
			n.t.Fatal(err)
		}
		out = append(out, line.Text)
	}
	return strings.Join(out, "|")
}

func TestRoutineHasAContainerForItself(t *testing.T) {
	n := newNode(t)
	var opened door
	var who access.Actor
	n.OpenDoor = func(directory string, actor access.Actor) (io.Closer, error) {
		who = actor
		info, err := os.Stat(directory)
		if err != nil || info.Mode().Perm() != 0o755 {
			t.Errorf("the directory of the socket = %v %v", info, err)
		}
		above, err := os.Stat(filepath.Dir(directory))
		if err != nil || above.Mode().Perm() != 0o700 {
			t.Errorf("the directory above = %v %v", above, err)
		}
		return &opened, nil
	}
	ran := commands{do: func(_ context.Context, c drivertest.Command) (int, error) {
		c.Say("the token is " + c.Env["TOKEN"])
		return 3, nil
	}}
	n.ctrs.OnCommand(ran.run)
	r := n.keep(RoutineRequest{
		Name: "tidy", Body: "# vf-secret TOKEN: Opens it\necho", Values: map[string]string{"TOKEN": "hunter2"},
		Config: store.RoutineConfig{Role: access.Operator},
	})
	if r.Config.Image != "debian:stable-slim" || r.Instance != "" {
		t.Errorf("routine = %+v", r)
	}
	e := n.launch("tidy")
	n.become("tidy", "demand failed")
	if got := n.lastLog("tidy"); strings.Contains(got, "hunter2") || !strings.Contains(got, "the token is ") || !strings.Contains(got, "code 3") {
		t.Errorf("log = %s", got)
	}
	list := ran.all()
	if len(list) != 1 {
		t.Fatalf("commands = %+v", list)
	}
	c := list[0]
	if c.In != "" || c.Work.ID != e.ID || c.Work.Image != "debian:stable-slim" || c.Work.Door != n.routines.doorOf(e.ID) || c.Work.Program == "" ||
		c.Env["VF_ROUTINE"] != "tidy" || c.Env["VF_CAUSE"] != "demand" || c.Env["TOKEN"] != "hunter2" {
		t.Errorf("command = %+v", c)
	}
	if who != (access.Actor{Kind: access.Routine, Name: "tidy", Role: access.Operator}) || !opened.closed.Load() {
		t.Errorf("the door is for %+v, closed: %t", who, opened.closed.Load())
	}
	n.eventually("nothing is left", func() bool {
		works, err := n.ctrs.Works(t.Context())
		_, gone := os.Stat(c.Work.Door)
		return err == nil && len(works) == 0 && errors.Is(gone, os.ErrNotExist)
	})
}

func TestRoutineWithoutRightsHasNoDoor(t *testing.T) {
	n := newNode(t)
	n.OpenDoor = func(string, access.Actor) (io.Closer, error) {
		t.Error("a door was opened")
		return &door{}, nil
	}
	var ran commands
	n.ctrs.OnCommand(ran.run)
	n.keep(RoutineRequest{Name: "tidy", Body: "echo", Config: store.RoutineConfig{Image: "alpine"}})
	n.launch("tidy")
	n.become("tidy", "demand succeeded")
	if c := ran.all()[0]; c.Work.Door != "" || c.Work.Program != "" || c.Work.Image != "alpine" {
		t.Errorf("command = %+v", c)
	}
}

func TestRoutineRunsInAnInstance(t *testing.T) {
	n := newNode(t)
	n.create("web")
	n.wait(n.Create(t.Context(), CreateRequest{Name: "desk", Kind: instance.VM, Spec: instance.Spec{Image: "debian-13", Runner: true}}))
	var ran commands
	n.ctrs.OnCommand(ran.run)
	n.vms.OnScript(func(string, jobtest.Script) (string, int) { return "in the VM\n", 0 })
	if r := n.keep(RoutineRequest{Name: "inside", Body: "echo", Instance: "web"}); r.Instance != "web" || r.Gone || r.Config.Image != "" {
		t.Errorf("routine = %+v", r)
	}
	n.keep(RoutineRequest{Name: "machine", Body: "echo", Instance: "desk"})
	n.launch("inside")
	n.launch("machine")
	n.become("inside", "demand succeeded")
	n.become("machine", "demand succeeded")
	if list := ran.all(); len(list) != 1 || list[0].In != "web" || strings.Join(list[0].Args, " ") != "/bin/sh -c echo" {
		t.Errorf("commands = %+v", list)
	}
	if got := n.lastLog("machine"); !strings.Contains(got, "in the VM") {
		t.Errorf("log = %s", got)
	}

	n.act(instance.Stop, "web")
	n.launch("inside")
	n.become("inside", "demand succeeded, demand failed")
	n.act(instance.Delete, "web")
	if r, err := n.Routine(t.Context(), "inside"); err != nil || !r.Gone || r.Instance != "" {
		t.Errorf("routine = %+v %v", r, err)
	}
	n.launch("inside")
	n.become("inside", "demand succeeded, demand failed, demand failed")
	if got := n.lastLog("inside"); !strings.Contains(got, "no longer exists") {
		t.Errorf("log = %s", got)
	}
}

func TestCancelledScriptIsStopped(t *testing.T) {
	n := newNode(t)
	n.create("web")
	ran := commands{do: func(ctx context.Context, c drivertest.Command) (int, error) {
		if c.Env["VF_STOP"] == "" {
			<-ctx.Done()
		}
		return 0, ctx.Err()
	}}
	n.ctrs.OnCommand(ran.run)
	n.keep(RoutineRequest{Name: "slow", Body: "sleep 100", Instance: "web"})
	e := n.launch("slow")
	n.eventually("it runs", func() bool { return len(ran.all()) == 1 })
	if err := n.CancelExecution(t.Context(), "slow", 1); err != nil {
		t.Fatal(err)
	}
	n.become("slow", "demand canceled")
	n.eventually("its processes are stopped", func() bool {
		list := ran.all()
		return len(list) == 2 && list[1].Env["VF_STOP"] == e.ID
	})
}

func TestRoutineAcrossARestart(t *testing.T) {
	n := newNode(t)
	n.create("web")
	ran := commands{do: func(ctx context.Context, _ drivertest.Command) (int, error) {
		<-ctx.Done()
		return 0, ctx.Err()
	}}
	n.ctrs.OnCommand(ran.run)
	n.keep(RoutineRequest{Name: "alone", Body: "echo"})
	n.keep(RoutineRequest{Name: "inside", Body: "echo", Instance: "web"})
	e := n.launch("alone")
	n.launch("inside")
	n.eventually("both run", func() bool { return len(ran.all()) == 2 })
	n.shutdown()
	if _, err := n.ctrs.Work(canceled(), driver.Work{ID: "left"}, func(string) {}); err == nil {
		t.Fatal("the old container is not there")
	}
	ran.mu.Lock()
	ran.do = nil
	ran.mu.Unlock()
	n.boot()
	n.become("alone", "demand succeeded")
	n.become("inside", "demand failed") // nobody knows how it ended
	list := ran.all()
	if !slices.ContainsFunc(list[3:], func(c drivertest.Command) bool { return c.Work.ID == e.ID }) {
		t.Errorf("commands = %+v", list)
	}
	n.eventually("nothing is left", func() bool {
		works, err := n.ctrs.Works(t.Context())
		return err == nil && len(works) == 0
	})
}

func canceled() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func TestEventsStartRoutines(t *testing.T) {
	n := newNode(t)
	n.create("web")
	n.create("db")
	var ran commands
	n.ctrs.OnCommand(ran.run)
	n.keep(RoutineRequest{Name: "any", Body: "echo", Config: store.RoutineConfig{Events: []store.RoutineEvent{store.AlertOpened, store.AlertEnded}}})
	n.keep(RoutineRequest{Name: "other", Body: "echo", Config: store.RoutineConfig{Events: []store.RoutineEvent{store.AlertOpened}, About: []string{"db"}}})
	n.keep(RoutineRequest{Name: "disk", Body: "echo", Config: store.RoutineConfig{Events: []store.RoutineEvent{store.AlertOpened}, Alerts: []string{"storage"}}})
	n.keep(RoutineRequest{Name: "off", Body: "echo", Config: store.RoutineConfig{Events: []store.RoutineEvent{store.AlertOpened}, Paused: true}})
	n.ctrs.Alter("web", func(o *instance.Observed) {
		o.State, o.LastExit = instance.Stopped, &instance.Exit{Code: 3, At: time.Now()}
	})
	n.become("any", "event succeeded")
	c := ran.all()[0]
	if c.Env["VF_EVENT"] != "alert_opened" || c.Env["VF_ALERT"] != "stopped" || c.Env["VF_INSTANCE"] != "web" || !strings.Contains(c.Env["VF_MESSAGE"], "web") {
		t.Errorf("env = %v", c.Env)
	}
	n.act(instance.Start, "web")
	n.become("any", "event succeeded, event succeeded")
	for _, name := range []string{"other", "disk", "off"} {
		if got := n.executions(name); got != "" {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestEventsWaitForTheirTurn(t *testing.T) {
	n := newNode(t)
	release := make(chan struct{})
	n.routine(RoutineRequest{Name: "each", Config: store.RoutineConfig{Events: []store.RoutineEvent{store.BackupSuccess}}},
		func(ctx context.Context, _ store.Routine, _ store.Execution, _ bool, _ func(string)) error {
			select {
			case <-release:
			case <-ctx.Done():
			}
			return ctx.Err()
		})
	event := ofBackup(store.Backup{ID: "b", Instance: "web", Status: store.BackupSucceeded})
	n.routines.happened(t.Context(), event)
	n.become("each", "event running")
	n.routines.happened(t.Context(), event)
	n.become("each", "event running, event waiting")
	close(release)
	n.become("each", "event succeeded, event succeeded")
	for range maxByEvents {
		n.routines.happened(t.Context(), event)
	}
	n.eventually("the last ones are skipped", func() bool {
		return n.executions("each") == strings.Repeat("event succeeded, ", maxByEvents)+"event skipped, event skipped"
	})
}

func TestRoutineDoesNotStartItself(t *testing.T) {
	r := store.Routine{Name: "ship", Config: store.RoutineConfig{Events: []store.RoutineEvent{store.DeploymentSucceeded}}}
	release := func(by access.Actor) happening {
		return ofRelease(store.DeploymentSucceeded, store.App{Name: "shop", Project: "eu"}, store.Release{Number: 4, Actor: by})
	}
	if waitsFor(r, release(access.Actor{Kind: access.Routine, Name: "ship"})) {
		t.Error("it starts itself")
	}
	h := release(access.Actor{Kind: access.Account, Name: "ship"})
	if !waitsFor(r, h) || !waitsFor(r, release(access.Actor{Kind: access.Routine, Name: "other"})) {
		t.Error("it does not wait for the others")
	}
	if h.details["VF_APP"] != "shop" || h.details["VF_PROJECT"] != "eu" || h.details["VF_VERSION"] != "4" {
		t.Errorf("details = %v", h.details)
	}
	if _, there := h.details["VF_ERROR"]; there {
		t.Error("an empty variable")
	}
}
