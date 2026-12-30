package core

import (
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/nodeupdate"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func TestContainersGetTheirNetworkBack(t *testing.T) {
	n := newNode(t)
	n.create("vpn")
	vpn := n.ctrs.Get("vpn").EngineID
	for _, name := range []string{"media", "asleep", "failed", "unwanted"} {
		n.wait(n.Create(t.Context(), CreateRequest{Name: name, Kind: instance.Container, Spec: instance.Spec{Image: "nginx", ShareNetwork: "vpn"}}))
		n.ctrs.Alter(name, func(o *instance.Observed) { o.NetworkOf = vpn })
	}
	n.act(instance.Stop, "unwanted")
	restarts := func(name string) int {
		ops, err := n.state.Operations(t.Context(), n.get(name).ID, 50)
		if err != nil {
			t.Fatal(err)
		}
		return len(slices.DeleteFunc(ops, func(op store.Operation) bool { return op.Action != instance.Restart && op.Action != instance.Start }))
	}

	n.updates(nodeupdate.Installing)
	// What docker restart does, seen from here.
	n.ctrs.Alter("asleep", func(o *instance.Observed) { o.State = instance.Stopped })
	for _, name := range []string{"failed", "unwanted"} {
		n.ctrs.Alter(name, func(o *instance.Observed) { o.State, o.NoNetwork = instance.Stopped, true })
	}
	n.ctrs.Alter("vpn", func(o *instance.Observed) { o.StartedAt = time.Now() })
	other := New(n.state, n.past, n.local, n.authority, "test", slog.New(slog.DiscardHandler)) // that does not run
	if err := other.relinker.relink(t.Context()); err != nil || restarts("media")+restarts("failed") != 0 {
		t.Errorf("a container restarts during an update: %v", err)
	}
	n.updates(nodeupdate.Done)
	signal(n.relinker.work)
	n.eventually("both are back", func() bool {
		return restarts("media") == 1 && restarts("failed") == 1 && n.get("media").State == instance.Running && n.get("failed").State == instance.Running
	})
	n.eventually("nothing is left to do", func() bool {
		open, err := n.state.Open(t.Context())
		return err == nil && len(open) == 0
	})
	if n.ctrs.Get("asleep").State != instance.Stopped || n.ctrs.Get("unwanted").State != instance.Stopped {
		t.Error("a container that was stopped on purpose started")
	}
}

func TestCutOff(t *testing.T) {
	start := time.Now()
	record := &store.Instance{Wanted: instance.Running}
	holder := Instance{Observed: instance.Observed{EngineID: "v", Name: "vpn", StartedAt: start}, actual: instance.Running}
	sharer := Instance{Observed: instance.Observed{Name: "media", NetworkOf: "v", StartedAt: start.Add(-time.Hour)}, Ownership: Managed, actual: instance.Running, record: record}
	for name, tt := range map[string]struct {
		change func(holder, sharer *Instance)
		want   instance.Action
	}{
		"the holder restarted":           {func(_, _ *Instance) {}, instance.Restart},
		"the holder has a health check":  {func(h, _ *Instance) { h.Health = instance.Unhealthy }, instance.Restart},
		"the holder is not ready yet":    {func(h, _ *Instance) { h.Health = instance.Starting }, ""},
		"it started after the holder":    {func(_, s *Instance) { s.StartedAt = start.Add(time.Second) }, ""},
		"it is paused":                   {func(_, s *Instance) { s.actual = instance.Paused }, ""},
		"an operation changes it":        {func(_, s *Instance) { s.changing = true }, ""},
		"an operation changes the other": {func(h, _ *Instance) { h.changing = true }, ""},
		"the holder is stopped":          {func(h, _ *Instance) { h.actual = instance.Stopped }, ""},
		"the holder is elsewhere":        {func(h, _ *Instance) { h.Parent = "vm" }, ""},
		"VirtualFleet does not have it":  {func(_, s *Instance) { s.Ownership, s.record = External, nil }, ""},
		"it was stopped":                 {func(_, s *Instance) { s.actual = instance.Stopped }, ""},
		"it could not start":             {func(_, s *Instance) { s.actual, s.NoNetwork = instance.Stopped, true }, instance.Start},
		"it could not and must not": {func(_, s *Instance) {
			s.actual, s.NoNetwork, s.record = instance.Stopped, true, &store.Instance{Wanted: instance.Stopped}
		}, ""},
	} {
		h, s := holder, sharer
		tt.change(&h, &s)
		if _, got := (view{instances: []Instance{s, h}}).cutOff(s); got != tt.want {
			t.Errorf("%s: %q, want %q", name, got, tt.want)
		}
	}
}
