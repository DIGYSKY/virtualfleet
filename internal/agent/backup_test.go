package agent

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/driver/drivertest"
	"github.com/DIGYSKY/virtualfleet/internal/host"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

type room struct {
	host.Machine

	free int64
}

func (r *room) Holding(path string) (host.Filesystem, error) {
	return host.Filesystem{Mount: path, Used: 100<<30 - r.free, Capacity: 100 << 30}, nil
}

type scene struct {
	*Local

	engine *drivertest.Fake
	room   *room
	vault  Vault
	web    instance.Managed
	spec   instance.Spec
}

func newScene(t *testing.T) *scene {
	t.Helper()
	s := &scene{engine: drivertest.New(instance.Container), room: &room{free: 50 << 30}, spec: instance.Spec{Image: "web:1"}}
	s.Local = NewLocal(slog.New(slog.DiscardHandler), s.engine)
	s.Machine = s.room
	key, err := backup.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	s.vault = Vault{Path: t.TempDir(), ID: "here", Key: key.String()}
	if _, err := s.PrepareVault(t.Context(), s.vault.Path, s.vault.ID); err != nil {
		t.Fatal(err)
	}
	s.web = instance.NewManaged(instance.Container, uuid.NewV4().String(), "web", "default")
	s.apply(t, Order{Action: instance.Create, Target: s.web, Spec: s.spec})
	s.engine.Write("web", "first")
	return s
}

func (s *scene) apply(t *testing.T, o Order) {
	t.Helper()
	if err := s.Apply(t.Context(), o); err != nil {
		t.Fatal(err)
	}
}

func (s *scene) archive() Archive {
	return Archive{Vault: s.vault, Owner: s.web.ID(), ID: uuid.NewV7().String()}
}

func (s *scene) save(t *testing.T) Archive {
	t.Helper()
	a := s.archive()
	if _, err := s.Backup(t.Context(), BackupOrder{ID: a.ID, Vault: a.Vault, Target: s.web, Spec: s.spec, CreatedAt: time.Now()}, nil); err != nil {
		t.Fatal(err)
	}
	return a
}

// order asks for a restore in place.
func (s *scene) order(from Archive) Order {
	safety := s.archive()
	return Order{
		Action: instance.Recover, Target: s.web, Spec: s.spec, Before: instance.Spec{Image: "web:2"}, Running: true,
		ID: uuid.NewV7().String(), Archive: &from, Safety: &safety,
	}
}

func (s *scene) check(t *testing.T, data, image string) {
	t.Helper()
	o := s.engine.Get("web")
	if o == nil || o.State != instance.Running || o.Image != image {
		t.Errorf("web is %+v, want %s that runs", o, image)
	}
	if got := s.engine.Data("web"); got != data {
		t.Errorf("web holds %q, want %q", got, data)
	}
}

func TestRecoverInPlace(t *testing.T) {
	s := newScene(t)
	a := s.save(t)
	s.engine.Write("web", "second")
	o := s.order(a)
	s.apply(t, o)
	s.check(t, "first", "web:1")
	m, err := s.ReadArchive(t.Context(), *o.Safety)
	if err != nil || m.Spec.Image != "web:2" || m.Consistency != backup.Clean {
		t.Errorf("safety = %+v %v", m, err)
	}
	s.engine.Write("web", "third")
	s.apply(t, o) // interrupted at the very end: the safety backup must stay as it was
	s.check(t, "first", "web:1")
	s.apply(t, s.order(*o.Safety)) // and back
	s.check(t, "second", "web:1")
}

func TestRecoverBeside(t *testing.T) {
	s := newScene(t)
	a := s.save(t)
	s.engine.Write("web", "second")
	other := instance.NewManaged(instance.Container, uuid.NewV4().String(), "web2", "default")
	s.apply(t, Order{Action: instance.Create, Target: other, Spec: s.spec, Archive: &a, Running: true, ID: uuid.NewV7().String()})
	if got := s.engine.Data("web2"); got != "first" {
		t.Errorf("web2 holds %q", got)
	}
	s.check(t, "second", "web:1")
}

func TestDamagedBackupTouchesNothing(t *testing.T) {
	s := newScene(t)
	a := s.save(t)
	s.engine.Write("web", "second")
	files, err := filepath.Glob(filepath.Join(s.vault.Path, a.Owner, a.ID, "0-*"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	if err := os.Truncate(files[0], 250); err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(t.Context(), s.order(a)); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Errorf("Apply() = %v", err)
	}
	s.check(t, "second", "web:1")
	if calls := s.engine.Calls(); calls[len(calls)-1] != "backup web" {
		t.Errorf("calls = %v", calls)
	}
}

func TestFailedRecoverPutsBack(t *testing.T) {
	for name, damaged := range map[string]bool{"before anything was lost": false, "halfway": true} {
		t.Run(name, func(t *testing.T) {
			s := newScene(t)
			a := s.save(t)
			s.engine.Write("web", "second")
			s.engine.FailLoad(1, damaged)
			err := s.Apply(t.Context(), s.order(a))
			if err == nil || damaged != strings.Contains(err.Error(), "has been put back") {
				t.Errorf("Apply() = %v", err)
			}
			s.check(t, "second", map[bool]string{true: "web:2", false: "web:1"}[damaged])
		})
	}
}

func TestSafetyThatFailsStopsTheRecover(t *testing.T) {
	s := newScene(t)
	a := s.save(t)
	s.engine.Write("web", "second")
	s.engine.Fail(instance.Backup, errors.New("the disk is full"))
	if err := s.Apply(t.Context(), s.order(a)); err == nil || !strings.Contains(err.Error(), "nothing was replaced") {
		t.Errorf("Apply() = %v", err)
	}
	s.check(t, "second", "web:1")
}

func TestRecoverOfALostInstance(t *testing.T) {
	s := newScene(t)
	a := s.save(t)
	s.engine.Remove("web")
	s.apply(t, s.order(a))
	s.check(t, "first", "web:1")
}

func TestBackupNeedsRoomAndTheRightDisk(t *testing.T) {
	s := newScene(t)
	s.room.free = 100 << 20
	a := s.archive()
	order := BackupOrder{ID: a.ID, Vault: a.Vault, Target: s.web, Spec: s.spec}
	if _, err := s.Backup(t.Context(), order, nil); err == nil {
		t.Error("the disk was filled")
	}
	s.room.free = 50 << 30
	order.Vault.Path = t.TempDir() // where the NAS should be mounted
	if _, err := s.Backup(t.Context(), order, nil); !errors.Is(err, backup.ErrNotMounted) {
		t.Errorf("Backup() = %v", err)
	}
	if left, _ := os.ReadDir(order.Vault.Path); len(left) != 0 {
		t.Errorf("left = %v", left)
	}
}

func TestFailedBackupLeavesNothing(t *testing.T) {
	s := newScene(t)
	s.engine.Fail(instance.Backup, errors.New("no"))
	a := s.archive()
	if _, err := s.Backup(t.Context(), BackupOrder{ID: a.ID, Vault: a.Vault, Target: s.web}, nil); err == nil {
		t.Error("Backup() worked")
	}
	if left, _ := os.ReadDir(s.vault.Path); len(left) != 1 {
		t.Errorf("left = %v", left)
	}
}
