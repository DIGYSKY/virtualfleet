package store

import (
	"errors"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

func TestEntrypoints(t *testing.T) {
	s, _ := temporary(t)
	ctx := t.Context()
	origin := web("1")
	must(t, s.Create(ctx, origin, op("o1", "1", instance.Create)))
	at := time.Now().UTC().Truncate(time.Millisecond)
	e := Entrypoint{ID: "e1", Name: "front", TargetID: origin.ID, CreatedAt: at, Spec: EntrypointSpec{Protocol: traffic.HTTPS, Port: 443, Paused: []string{"x"}}}
	must(t, s.CreateEntrypoint(ctx, e, &traffic.KeyPair{Chain: []byte("c"), Key: []byte("k")}))
	e.ID = "e2"
	if err := s.CreateEntrypoint(ctx, e, nil); !errors.Is(err, ErrNameTaken) {
		t.Errorf("the same name twice: %v", err)
	}
	e.ID, e.Spec.Port = "e1", 8443
	must(t, s.UpdateEntrypoint(ctx, e))
	list, err := s.Entrypoints(ctx)
	must(t, err)
	if len(list) != 1 || list[0].Spec.Port != 8443 || !list[0].CreatedAt.Equal(at) || list[0].Spec.Paused[0] != "x" {
		t.Errorf("entrypoints = %+v", list)
	}
	pairs, err := s.Certificates(ctx)
	must(t, err)
	if string(pairs["e1"].Key) != "k" {
		t.Errorf("certificates = %+v", pairs)
	}
	must(t, s.SetCertificate(ctx, "e1", nil))
	if pairs, _ := s.Certificates(ctx); len(pairs) != 0 {
		t.Errorf("after the removal: %+v", pairs)
	}
	if err := s.SetCertificate(ctx, "none", &traffic.KeyPair{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("the certificate of nothing: %v", err)
	}
	must(t, s.DeleteEntrypoint(ctx, "e1"))
	if err := errors.Join(s.DeleteEntrypoint(ctx, "e1"), s.UpdateEntrypoint(ctx, e)); !errors.Is(err, ErrNotFound) {
		t.Errorf("after the deletion: %v", err)
	}
}

// A change of the number of replicas is made in full, or not at all.
func TestScaleIsAllOrNothing(t *testing.T) {
	s, _ := temporary(t)
	ctx := t.Context()
	origin := web("1")
	must(t, s.Create(ctx, origin, op("o1", "1", instance.Create)))
	first, taken := web("2"), web("3")
	first.Name = "web-replica-0"
	change := ScaleChange{OriginID: origin.ID, Scaling: &Scaling{Min: 1, Max: 3}, Create: []Creation{{first, op("o2", "2", instance.Create)}, {taken, op("o3", "3", instance.Create)}}}
	if err := s.Scale(ctx, change); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("a name taken: %v", err)
	}
	all, err := s.Instances(ctx)
	must(t, err)
	scalings, err := s.Scalings(ctx)
	must(t, err)
	if len(all) != 1 || len(scalings) != 0 {
		t.Errorf("half of the change was made: %+v %+v", all, scalings)
	}
	change.Create = change.Create[:1]
	must(t, s.Scale(ctx, change))
	replica, err := s.InstanceByName(ctx, "web-replica-0")
	must(t, err)
	if scalings, _ = s.Scalings(ctx); replica.OriginID != origin.ID || scalings[origin.ID].Max != 3 {
		t.Errorf("replica = %+v, scalings = %+v", replica, scalings)
	}
	deletion := op("o4", replica.ID, instance.Delete)
	if err := s.Scale(ctx, ScaleChange{OriginID: origin.ID, Fixed: true, Delete: []Operation{deletion}}); !errors.Is(err, ErrBusy) {
		t.Errorf("during its creation: %v", err)
	}
	if scalings, _ = s.Scalings(ctx); len(scalings) != 1 {
		t.Error("half of the change was made")
	}
}
