package agent

import (
	"errors"
	"log/slog"
	"net/http"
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
	"github.com/DIGYSKY/virtualfleet/internal/s3/s3test"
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
	return sceneAt(t, backup.Place{Path: t.TempDir()})
}

// everywhere runs a test with a directory, then with an S3 storage.
func everywhere(t *testing.T, test func(t *testing.T, s *scene)) {
	t.Helper()
	t.Run("directory", func(t *testing.T) { test(t, newScene(t)) })
	t.Run("s3", func(t *testing.T) {
		b := s3test.New(t).Bucket()
		s := sceneAt(t, backup.Place{Path: b.String(), Bucket: &b})
		test(t, s)
		if left, err := os.ReadDir(s.Transfers); err != nil || len(left) > 0 {
			t.Errorf("transfers left: %v %v", left, err)
		}
	})
}

func sceneAt(t *testing.T, place backup.Place) *scene {
	t.Helper()
	s := &scene{engine: drivertest.New(instance.Container), room: &room{free: 50 << 30}, spec: instance.Spec{Image: "web:1"}}
	s.Local = NewLocal(slog.New(slog.DiscardHandler), s.engine)
	s.Machine, s.Transfers = s.room, filepath.Join(t.TempDir(), "transfers")
	key, err := backup.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	s.vault = Vault{Place: place, ID: "here", Key: key.String()}
	if _, _, err := s.PrepareVault(t.Context(), place, s.vault.ID, false); err != nil {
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

func TestRecoverInPlace(t *testing.T) { everywhere(t, recoverInPlace) }

func recoverInPlace(t *testing.T, s *scene) {
	t.Helper()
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

func TestRecoverBeside(t *testing.T) { everywhere(t, recoverBeside) }

func recoverBeside(t *testing.T, s *scene) {
	t.Helper()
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

func TestRecoverOfALostInstance(t *testing.T) { everywhere(t, recoverLost) }

func recoverLost(t *testing.T, s *scene) {
	t.Helper()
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

// atStorage gives a scene whose backups go to an S3 storage.
func atStorage(t *testing.T) (*scene, *s3test.Server) {
	t.Helper()
	server := s3test.New(t)
	b := server.Bucket()
	return sceneAt(t, backup.Place{Path: b.String(), Bucket: &b}), server
}

// The files of a backup go to the storage once the container runs again.
func TestContainerDoesNotWaitForTheNetwork(t *testing.T) {
	s, server := atStorage(t)
	for mode, waits := range map[instance.BackupMode]bool{instance.StopMode: false, instance.LiveMode: true} {
		busy := false
		server.Fail(func(r *http.Request) (int, string, bool) {
			if r.Method == http.MethodPut && s.engine.Saving() {
				busy = true
			}
			return 0, "", false
		})
		a := s.archive()
		if _, err := s.Backup(t.Context(), BackupOrder{ID: a.ID, Vault: a.Vault, Target: s.web, Spec: s.spec, Mode: mode, Running: true}, nil); err != nil {
			t.Fatal(err)
		}
		if busy != waits {
			t.Errorf("mode %s: sent while the container was read = %v", mode, busy)
		}
	}
	s.room.free = 100 << 20
	a := s.archive()
	_, err := s.Backup(t.Context(), BackupOrder{ID: a.ID, Vault: a.Vault, Target: s.web, Spec: s.spec}, nil)
	if err == nil || !strings.Contains(err.Error(), "with the mode live") {
		t.Errorf("without room on the node: %v", err)
	}
}

func TestRestoreWithoutRoomOnTheNode(t *testing.T) {
	s, server := atStorage(t)
	a := s.save(t)
	s.room.free = 100 << 20
	other := instance.NewManaged(instance.Container, uuid.NewV4().String(), "web2", "default")
	order := Order{Action: instance.Create, Target: other, Spec: s.spec, Archive: &a, Running: true, ID: uuid.NewV7().String()}
	s.apply(t, order)
	if got := s.engine.Data("web2"); got != "first" {
		t.Errorf("web2 holds %q", got)
	}
	name := ""
	for _, key := range server.Keys() {
		if strings.Contains(key, a.ID+"/0-") {
			name = key
		}
	}
	data := server.Object(name)
	data[len(data)-5] ^= 1
	server.Set(name, data, 0)
	for _, free := range []int64{100 << 20, 50 << 30} {
		s.room.free = free
		if err := s.Apply(t.Context(), order); err == nil {
			t.Errorf("a damaged backup was restored with %d bytes free", free)
		}
	}
}

func TestCopyArchive(t *testing.T) {
	s := newScene(t)
	a := s.save(t)
	b := s3test.New(t).Bucket()
	to := Vault{Place: backup.Place{Path: b.String(), Bucket: &b}, ID: "cloud", Key: s.vault.Key}
	if _, _, err := s.PrepareVault(t.Context(), to.Place, to.ID, false); err != nil {
		t.Fatal(err)
	}
	second := Archive{Vault: to, Owner: a.Owner, ID: uuid.NewV7().String()}
	for range 2 { // the second time, it was there already
		if m, err := s.CopyArchive(t.Context(), a, to, second.ID, nil); err != nil || m.ID != second.ID {
			t.Fatalf("%+v %v", m, err)
		}
	}
	if err := s.VerifyArchive(t.Context(), second); err != nil {
		t.Error(err)
	}
	s.engine.Write("web", "second")
	s.apply(t, s.order(second))
	s.check(t, "first", "web:1")
	if err := s.DeleteArchive(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CopyArchive(t.Context(), a, to, uuid.NewV7().String(), nil); !errors.Is(err, backup.ErrSource) {
		t.Errorf("a source that is gone = %v", err)
	}
}
