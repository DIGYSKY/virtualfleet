package core

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/certs"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func TestAFailedOperation(t *testing.T) {
	n := newNode(t)
	n.create("web")
	n.act(instance.Stop, "web")
	reported := func(want string) Alert {
		t.Helper()
		var found Alert
		n.eventually("the alert on "+want, func() bool {
			list := n.alerts()
			if len(list) != 1 || list[0].Kind != OperationAlert || string(list[0].Action)+" "+list[0].Instance != want {
				return false
			}
			found = list[0]
			return true
		})
		return found
	}
	n.ctrs.Fail(instance.Start, errors.New("port 80 is taken"))
	if op := n.act(instance.Start, "web"); op.Status != store.Failed {
		t.Fatalf("operation = %+v", op)
	}
	a := reported("start web") // and no drift: it is the same trouble
	if a.Error != "port 80 is taken" || a.Type != instance.Container || a.Since.IsZero() {
		t.Errorf("alert = %+v", a)
	}
	n.mark(a, true)
	n.act(instance.Start, "web")
	n.eventually("another failure shows again", func() bool { list := n.alerts(); return len(list) == 1 && list[0].SeenAt.IsZero() })
	n.ctrs.Alter("web", func(o *instance.Observed) { o.State = instance.Running })
	n.eventually("it started without VirtualFleet", func() bool { return len(n.alerts()) == 0 })
	n.ctrs.Fail(instance.Start, nil)
	n.act(instance.Stop, "web")
	n.act(instance.Start, "web")
	n.eventually("it starts again", func() bool { return len(n.alerts()) == 0 })

	// A creation leaves nothing behind, but for the alert.
	n.ctrs.Fail(instance.Create, errors.New("no such image"))
	n.create("api")
	reported("create api")
	n.ctrs.Fail(instance.Create, nil)
	n.create("api")
	n.eventually("it was created", func() bool { return len(n.alerts()) == 0 })

	n.ctrs.Fail(instance.Start, errors.New("again"))
	n.act(instance.Restart, "api")
	reported("restart api")
	no := false
	if s, err := n.ChangeSettings(t.Context(), SettingsChange{Operation: &no}); err != nil || s.Alerts.Operation || !s.Alerts.Certificate {
		t.Fatalf("settings = %+v %v", s, err)
	}
	n.eventually("nobody wants to know", func() bool {
		for _, a := range n.alerts() {
			if a.Kind == OperationAlert {
				return false
			}
		}
		return true
	})
}

func TestEntrypointsInTrouble(t *testing.T) {
	n := newNode(t)
	n.create("web")
	n.quiet()
	web := n.get("web")
	settings := defaultSettings().Alerts
	settings.Stopped, settings.Drift = false, false
	e := Entrypoint{
		Entrypoint: store.Entrypoint{ID: "e1", Name: "front", TargetID: web.ID}, State: Serving,
		Instances: []EntrypointInstance{{Name: "web", Role: Receiving}},
	}
	check := func(other ...store.Operation) {
		t.Helper()
		v, err := n.behold()
		if err != nil {
			t.Fatal(err)
		}
		n.sentinel.check(t.Context(), v, agent.Reading{}, facts{failed: other, entrypoints: []Entrypoint{e}}, settings)
	}
	past := func(by time.Duration) {
		for id, since := range n.sentinel.alone {
			n.sentinel.alone[id] = since.Add(-by)
		}
	}
	check()
	n.none("it serves")
	e.State, e.Instances[0].Role = Unavailable, Failing
	check()
	n.none("for a moment")
	past(lonely)
	check()
	if a := n.one(EntrypointAlert); a.Entrypoint != "front" || a.Error != "" {
		t.Errorf("alert = %+v", a)
	}
	e.Instances[0].Role = Starting
	check()
	n.one(EntrypointAlert) // not yet
	e.State = Serving
	check()
	n.none("it serves again")
	e.State = Unavailable
	check()
	past(time.Hour)
	check()
	n.none("it still starts")
	e.State, e.Problem = Closed, "the port 80 is taken"
	check()
	if a := n.one(EntrypointAlert); a.Error != e.Problem {
		t.Errorf("alert = %+v", a)
	}

	// Someone stopped what is behind.
	e.State, e.Problem, e.Instances[0].Role = Unavailable, "", Down
	stopped, err := n.state.InstanceByName(t.Context(), "web")
	if err != nil {
		t.Fatal(err)
	}
	stopped.Wanted = instance.Stopped
	if err := n.state.Update(t.Context(), stopped); err != nil {
		t.Fatal(err)
	}
	check()
	past(time.Hour)
	check()
	n.none("it was asked")
	e.State = Serving

	now := time.Now().UTC().Truncate(time.Second)
	for _, tt := range []struct {
		name     string
		c        Certificate
		alert    bool
		critical bool
	}{
		{"on its way", Certificate{Auto: true, State: CertificatePending}, false, false},
		{"refused", Certificate{Auto: true, State: CertificateFailed, Reason: certs.Domain, Failure: "no such domain"}, true, true},
		{"asked again", Certificate{Auto: true, State: CertificatePending}, true, true},
		{"there", Certificate{Auto: true, State: CertificateValid, NotAfter: now.Add(80 * 24 * time.Hour)}, false, false},
		{"about to be renewed", Certificate{Auto: true, State: CertificateValid, NotAfter: now.Add(10 * 24 * time.Hour), due: true}, false, false},
		{"not renewed", Certificate{Auto: true, State: CertificateFailed, NotAfter: now.Add(20 * 24 * time.Hour), Failure: "refused", due: true}, true, false},
		{"VirtualFleet started again", Certificate{Auto: true, State: CertificateValid, NotAfter: now.Add(20 * 24 * time.Hour), due: true}, true, false},
		{"expired", Certificate{Auto: true, State: CertificateExpired, NotAfter: now.Add(-time.Hour), due: true}, true, true},
		{"provided", Certificate{State: CertificateValid, NotAfter: now.Add(30 * 24 * time.Hour), due: true}, false, false},
		{"provided, soon over", Certificate{State: CertificateValid, NotAfter: now.Add(10 * 24 * time.Hour)}, true, false},
	} {
		e.Certificate = &tt.c
		check()
		list := n.alerts()
		if len(list) != 0 != tt.alert || tt.alert && (list[0].Kind != CertificateAlert || list[0].Critical != tt.critical || list[0].Entrypoint != "front") {
			t.Errorf("%s: %+v", tt.name, list)
		}
	}
	settings.Certificate = false
	check()
	n.none("nobody wants to know")
}

// behold sees the node as the monitor does, without measuring it.
func (n *node) behold() (view, error) {
	n.t.Helper()
	return n.assemble(n.t.Context(), time.Now(), n.local.Inventory(n.t.Context(), nil))
}

func TestForceAStopInProgress(t *testing.T) {
	n := newNode(t)
	n.create("web")
	release := n.ctrs.Block()
	defer release()
	stop := func(timeout *time.Duration) (Operation, error) {
		return n.Act(t.Context(), ActionRequest{Name: "web", Action: instance.Stop, Timeout: timeout})
	}
	first, err := stop(nil)
	if err != nil {
		t.Fatal(err)
	}
	n.eventually("it is stopping", func() bool { return slices.Contains(n.ctrs.Calls(), "stop web") })
	_, err = stop(new(time.Second))
	n.refuses(instance.CodeBusy, "in progress", err)
	forced, err := stop(new(time.Duration(0)))
	if err != nil || forced.ID != first.ID {
		t.Fatalf("forced = %+v %v", forced, err)
	}
	if op := n.wait(forced, nil); op.Status != store.Succeeded {
		t.Errorf("operation = %+v", op)
	}
	if got := n.get("web"); got.State != instance.Stopped {
		t.Errorf("state = %s", got.State)
	}
	n.wait(stop(new(time.Duration(0)))) // another one, since the first is over
}
