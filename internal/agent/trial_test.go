package agent

import (
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func (s *scene) trial(from Archive) TrialOrder {
	s.TrialSteady, s.TrialBegins = 10*time.Millisecond, 40*time.Millisecond
	id := uuid.NewV4().String()
	return TrialOrder{Archive: from, Target: instance.NewManaged(instance.Container, id, instance.TrialPrefix+id[24:], instance.TrialGroup), Spec: s.spec}
}

func TestTrialLeavesNothing(t *testing.T) {
	everywhere(t, func(t *testing.T, s *scene) {
		o := s.trial(s.save(t))
		seen := false
		got, err := s.TryArchive(t.Context(), o)
		if err != nil || got.Stopped != "" || len(got.Notes) > 0 {
			t.Fatalf("TryArchive() = %+v %v", got, err)
		}
		for _, call := range s.engine.Calls() {
			seen = seen || strings.Contains(call, "start "+o.Target.Name())
		}
		if !seen {
			t.Errorf("the copy never started: %v", s.engine.Calls())
		}
		if s.engine.Get(o.Target.Name()) != nil {
			t.Error("the copy is still there")
		}
		s.check(t, "first", "web:1")
	})
}

func TestTrialThatFails(t *testing.T) {
	s := newScene(t)
	from := s.save(t)
	s.engine.EndAtOnce(&instance.Exit{Code: 1, OutOfMemory: true})
	if got, err := s.TryArchive(t.Context(), s.trial(from)); err != nil || !strings.Contains(got.Stopped, "for want of memory") {
		t.Errorf("a copy that stops: %+v %v", got, err)
	}
	s.engine.EndAtOnce(nil)
	s.engine.FailLoad(1, false)
	o := s.trial(from)
	if _, err := s.TryArchive(t.Context(), o); err == nil || s.engine.Get(o.Target.Name()) != nil {
		t.Errorf("a load that fails: %v, copy %v", err, s.engine.Get(o.Target.Name()))
	}
	s.engine.SetPlaces(instance.Place{Path: "/var/lib/docker"})
	s.room.free = spareRoom
	if _, err := s.TryArchive(t.Context(), s.trial(from)); instance.CodeOf(err) != instance.CodeNoSpace {
		t.Errorf("without room: %v", err)
	}
}

// The volumes of a copy are deleted with it: they can never be those of someone else.
func TestTrialRefusesTheVolumesOfOthers(t *testing.T) {
	s := newScene(t)
	o := s.trial(s.save(t))
	o.Renamed = map[string]string{"data": "data"}
	before := len(s.engine.Calls())
	if _, err := s.TryArchive(t.Context(), o); err == nil {
		t.Error("the copy would have written in the volume of the original")
	}
	o.Renamed = nil
	for _, source := range []string{"data", "/srv", ""} {
		o.Spec.Mounts = []instance.Mount{{Source: source, Target: "/data"}}
		if _, err := s.TryArchive(t.Context(), o); err == nil {
			t.Errorf("the copy would have had %q", source)
		}
	}
	if calls := s.engine.Calls()[before:]; len(calls) > 0 {
		t.Errorf("calls = %v", calls)
	}
}

func TestTrialIsShownToNoOne(t *testing.T) {
	s := newScene(t)
	o := s.trial(Archive{})
	if err := s.engine.Create(t.Context(), o.Target, s.spec); err != nil {
		t.Fatal(err)
	}
	list := s.Inventory(t.Context(), nil).Instances
	if len(list) != 1 || list[0].Name != "web" {
		t.Errorf("inventory = %+v", list)
	}
	if slices.ContainsFunc(s.Measure(t.Context(), nil).Instances, func(m instance.Measured) bool { return onTrial(m.Observed) }) {
		t.Error("the copy is measured")
	}
	if err := s.DropTrial(t.Context(), o.Target); err != nil || s.engine.Get(o.Target.Name()) != nil {
		t.Errorf("DropTrial() = %v", err)
	}
}
