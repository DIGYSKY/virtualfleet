package core

import (
	"errors"
	"math"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func TestCompareLoad(t *testing.T) {
	rule := store.Scaling{Down: 70, Thresholds: []store.Threshold{{Measure: store.Active, Value: 50}, {Measure: store.CPU, Value: 80}}}
	every := rule
	every.All = true
	type load = map[store.Measure]float64
	for name, c := range map[string]struct {
		rule        store.Scaling
		load        load
		rejected    bool
		over, under bool
	}{
		"quiet":               {rule, load{store.Active: 5, store.CPU: 5}, false, false, true},
		"exactly 70 %":        {rule, load{store.Active: 35, store.CPU: 56}, false, false, true},
		"between":             {rule, load{store.Active: 36, store.CPU: 5}, false, false, false},
		"one over":            {rule, load{store.Active: 51, store.CPU: 5}, false, true, false},
		"one over, all asked": {every, load{store.Active: 51, store.CPU: 5}, false, false, false},
		"all over":            {every, load{store.Active: 51, store.CPU: 81}, false, true, false},
		"refused":             {rule, load{store.Active: 5, store.CPU: 5}, true, true, false},
		"one unknown":         {rule, load{store.Active: 5}, false, false, false},
		"nothing known":       {rule, load{}, false, false, false},
	} {
		if over, under, _ := compareLoad(c.rule, c.load, c.rejected); over != c.over || under != c.under {
			t.Errorf("%s: over = %v, under = %v", name, over, under)
		}
	}
}

func TestWrongScalings(t *testing.T) {
	conn := []store.Threshold{{Measure: store.Active, Value: 50}}
	for name, s := range map[string]store.Scaling{
		"no minimum":    {Max: 3, Thresholds: conn},
		"upside down":   {Min: 3, Max: 2, Thresholds: conn},
		"too many":      {Min: 1, Max: 51, Thresholds: conn},
		"no measure":    {Min: 1, Max: 3},
		"unknown":       {Min: 1, Max: 3, Thresholds: []store.Threshold{{Measure: "mood", Value: 1}}},
		"twice":         {Min: 1, Max: 3, Thresholds: append(conn, conn...)},
		"above 100 %":   {Min: 1, Max: 3, Thresholds: []store.Threshold{{Measure: store.CPU, Value: 101}}},
		"not a number":  {Min: 1, Max: 3, Thresholds: []store.Threshold{{Measure: store.In, Value: math.NaN()}}},
		"too short":     {Min: 1, Max: 3, Thresholds: conn, For: time.Second},
		"down too high": {Min: 1, Max: 3, Thresholds: conn, Down: 100},
	} {
		if err := normalizeScaling(&s); instance.CodeOf(err) != instance.CodeInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
	s := store.Scaling{Min: 1, Max: 5, Thresholds: conn}
	if err := normalizeScaling(&s); err != nil || s.For != time.Minute || s.Down != 70 || s.DownFor != 5*time.Minute {
		t.Errorf("by default: %+v %v", s, err)
	}
}

// hurry shortens the delays of a scaling, below what a user may ask.
func (n *node) hurry(name string, rule store.Scaling) {
	n.t.Helper()
	origin := n.get(name)
	if err := n.state.Scale(n.t.Context(), store.ScaleChange{OriginID: origin.ID, Scaling: &rule}); err != nil {
		n.t.Fatal(err)
	}
}

func (n *node) count(name string) int {
	n.t.Helper()
	s, err := n.Scaling(n.t.Context(), name)
	if err != nil {
		n.t.Fatal(err)
	}
	return len(s.Instances)
}

// The criterion of the version 1: from 1 to 5 replicas and back under load,
// without a lost request.
func TestAutomaticScalingLosesNothing(t *testing.T) {
	n := newNode(t)
	site, port := n.site(func(_ http.ResponseWriter, _ *http.Request) { time.Sleep(20 * time.Millisecond) }), freePort(t)
	n.create("web")
	n.open(entry("front", "web", port, site))
	n.hurry("web", store.Scaling{
		Min: 1, Max: 5, Down: 70, For: 200 * time.Millisecond, DownFor: 400 * time.Millisecond,
		Thresholds: []store.Threshold{{Measure: store.Active, Value: 3}},
	})

	var busy, stop atomic.Bool
	busy.Store(true)
	var sent, lost atomic.Int64
	var clients sync.WaitGroup
	for c := range 40 {
		clients.Go(func() {
			for !stop.Load() {
				if c > 0 && !busy.Load() {
					time.Sleep(10 * time.Millisecond)
					continue
				}
				sent.Add(1)
				if code, _ := fetch(port, ""); code != http.StatusOK {
					lost.Add(1)
				}
			}
		})
	}
	n.within(20*time.Second, "five instances work", func() bool { return n.count("web") == 5 })
	s, _ := n.Scaling(t.Context(), "web")
	if s.Auto == nil || s.Last == nil || !s.Last.Added || s.Last.Cause != Overload || s.Last.Measure != store.Active || !strings.Contains(s.Last.String(), "conn") || s.Problem != "" {
		t.Errorf("scaling = %+v", s)
	}
	busy.Store(false)
	n.within(40*time.Second, "one instance is left", func() bool { return n.count("web") == 1 })
	stop.Store(true)
	clients.Wait()
	if lost.Load() > 0 || sent.Load() < 500 {
		t.Errorf("%d requests lost out of %d", lost.Load(), sent.Load())
	}
}

func (n *node) within(limit time.Duration, what string, check func() bool) {
	n.t.Helper()
	for deadline := time.Now().Add(limit); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if check() {
			return
		}
	}
	n.t.Fatalf("never happened: %s", what)
}

func TestScalingKeepsWithinItsBounds(t *testing.T) {
	n := newNode(t)
	n.create("web")
	conn := []store.Threshold{{Measure: store.Active, Value: 50}}
	n.scale(ScaleRequest{Name: "web", Auto: &store.Scaling{Min: 3, Max: 4, Thresholds: conn}})
	if got := n.count("web"); got != 3 {
		t.Errorf("%d instances, want 3", got)
	}
	if s, _ := n.Scaling(t.Context(), "web"); !strings.Contains(s.Problem, "no entrypoint") {
		t.Errorf("scaling = %+v", s)
	}
	n.act(instance.Delete, "web-replica-0") // comes back
	n.eventually("three instances again", func() bool { return n.count("web") == 3 })

	n.ctrs.Fail(instance.Create, errors.New("no more room"))
	n.act(instance.Delete, "web-replica-1")
	n.eventually("the failure shows", func() bool {
		s, _ := n.Scaling(t.Context(), "web")
		return strings.Contains(s.Problem, "no more room")
	})
	tries := len(n.ctrs.Calls())
	time.Sleep(300 * time.Millisecond)
	if again := len(n.ctrs.Calls()); again != tries {
		t.Errorf("%d more tries at once", again-tries)
	}
	n.ctrs.Fail(instance.Create, nil)

	n.scale(ScaleRequest{Name: "web", Replicas: new(0)})
	if s, _ := n.Scaling(t.Context(), "web"); s.Auto != nil || len(s.Instances) != 1 {
		t.Errorf("after a fixed number: %+v", s)
	}
}
