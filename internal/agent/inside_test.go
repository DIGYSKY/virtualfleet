package agent

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/driver/drivertest"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// silent is an engine that takes the requests and never answers.
type silent struct {
	*drivertest.Fake
	asked int
}

func (s *silent) List(ctx context.Context) ([]instance.Observed, error) {
	s.asked++
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestInsideDoesNotHoldTheNode(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		vms, docker, stuck := drivertest.New(instance.VM), drivertest.New(instance.Container), &silent{Fake: drivertest.New(instance.VM)}
		home := instance.NewManaged(instance.VM, "h1", "home", "default")
		marker := &instance.Marker{ID: "h1"}
		vms.Put(instance.Observed{EngineID: "e1", Name: "home", State: instance.Running, Marker: marker})
		docker.Put(instance.Observed{EngineID: "e2", Name: "mqtt", State: instance.Running})
		l := NewLocal(slog.New(slog.DiscardHandler), vms)
		l.Inner = map[instance.Kind]func(Dial) (driver.Driver, error){
			instance.Container: func(Dial) (driver.Driver, error) { return docker, nil },
			instance.VM:        func(Dial) (driver.Driver, error) { return stuck, nil },
		}
		parents := []instance.Parent{{Target: home, Inside: []instance.Kind{instance.Container, instance.VM}}}

		begin := time.Now()
		inventory := l.Inventory(ctx, parents)
		if waited := time.Since(begin); waited != insideTimeout {
			t.Errorf("a silent engine held the others for %s", waited)
		}
		if n := len(inventory.Instances); n != 2 || inventory.Instances[1].Name != "home/mqtt" || inventory.Instances[1].Parent != "h1" {
			t.Errorf("found %+v", inventory.Instances)
		}
		if in := inventory.Inside["h1"]; in.Off || in.Failures[instance.Libvirt] != "no answer in time" || in.Failures[instance.Docker] != "" {
			t.Errorf("the engines are %+v", in)
		}
		begin = time.Now()
		inventory = l.Inventory(ctx, parents)
		if stuck.asked != 1 || time.Since(begin) != 0 || inventory.Inside["h1"].Failures[instance.Libvirt] == "" {
			t.Error("a silent engine must be left alone for a while")
		}
		time.Sleep(insideRest + time.Second)
		if l.Inventory(ctx, parents); stuck.asked != 2 {
			t.Error("then asked again")
		}

		for state, want := range map[instance.State]bool{instance.Stopped: true, instance.Failed: true, instance.Unknown: false} {
			vms.Alter("home", func(o *instance.Observed) { o.State = state })
			if in := l.Inventory(ctx, parents).Inside["h1"]; in.Off != want || (len(in.Failures) == 0) != want {
				t.Errorf("in a VM that is %s: %+v", state, in)
			}
		}
		vms.SetDown(errors.New("gone"))
		if in := l.Inventory(ctx, parents).Inside["h1"]; in.Off || len(in.Failures) != 2 {
			t.Errorf("nobody knows how the VM is: %+v", in)
		}
	})
}

// An engine that a parent starts to run later is listened to as well.
func TestEveryEngineInsideIsWatched(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	vms := drivertest.New(instance.VM)
	inner := map[instance.Kind]*drivertest.Fake{instance.Container: drivertest.New(instance.Container), instance.VM: drivertest.New(instance.VM)}
	l := NewLocal(slog.New(slog.DiscardHandler), vms)
	l.Inner = map[instance.Kind]func(Dial) (driver.Driver, error){
		instance.Container: func(Dial) (driver.Driver, error) { return inner[instance.Container], nil },
		instance.VM:        func(Dial) (driver.Driver, error) { return inner[instance.VM], nil },
	}
	var parents []instance.Parent
	for _, name := range []string{"home", "lab"} { // both at once, for the race detector
		vms.Put(instance.Observed{EngineID: name, Name: name, State: instance.Running, Marker: &instance.Marker{ID: name}})
		parents = append(parents, instance.Parent{Target: instance.NewManaged(instance.VM, name, name, "default"), Inside: []instance.Kind{instance.Container}})
	}
	events := make(chan string, 100)
	done := make(chan struct{})
	go func() { l.Watch(ctx, func() {}, func(e instance.Event) { events <- e.Name }); close(done) }()
	defer func() { stop(); <-done }()
	hears := func(kind instance.Kind, name string) bool {
		for range 200 {
			l.Inventory(ctx, parents)
			inner[kind].Put(instance.Observed{EngineID: name, Name: name, State: instance.Running})
			for {
				select {
				case got := <-events:
					if got == "home/"+name {
						return true
					}
					continue
				case <-time.After(5 * time.Millisecond):
				}
				break
			}
		}
		return false
	}
	if !hears(instance.Container, "mqtt") {
		t.Fatal("nobody listens to Docker")
	}
	parents[0].Inside = []instance.Kind{instance.Container, instance.VM}
	if !hears(instance.VM, "vm1") {
		t.Error("nobody listens to the engine that came later")
	}
}
