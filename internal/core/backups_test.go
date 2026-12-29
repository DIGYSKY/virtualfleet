package core

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/credentials"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/statefile"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/vault"
)

// destination adds a directory for the backups.
func (n *node) destinationAt(name string) string {
	n.t.Helper()
	dir := filepath.Join(n.shelves, name)
	if err := os.Mkdir(dir, 0o700); err != nil {
		n.t.Fatal(err)
	}
	if _, _, err := n.AddDestination(n.t.Context(), DestinationRequest{Name: name, Path: dir}); err != nil {
		n.t.Fatal(err)
	}
	return dir
}

func (n *node) backup(name string) Backup {
	n.t.Helper()
	b, err := n.StartBackup(n.t.Context(), BackupRequest{Name: name})
	if err != nil {
		n.t.Fatal(err)
	}
	return n.backupEnds(b.ID)
}

func (n *node) backupEnds(id string) Backup {
	n.t.Helper()
	var out Backup
	n.eventually("the backup "+id+" ends", func() bool {
		var err error
		if out, err = n.Backup(n.t.Context(), id); err != nil {
			n.t.Fatal(err)
		}
		return out.Done()
	})
	n.idle(out.Instance)
	return out
}

// idle waits for the end of what goes on.
func (n *node) idle(name string) {
	n.t.Helper()
	n.eventually(name+" is left alone", func() bool {
		open, err := n.state.Open(n.t.Context())
		return err == nil && !slices.ContainsFunc(open, func(o store.Operation) bool { return o.Instance == name })
	})
}

func (n *node) backups() []Backup {
	n.t.Helper()
	list, err := n.Backups(n.t.Context(), BackupFilter{})
	if err != nil {
		n.t.Fatal(err)
	}
	return list
}

func TestRestoreInPlacePutsEverythingBack(t *testing.T) {
	n := newNode(t)
	n.destinationAt("nas")
	n.create("web")
	n.ctrs.Write("web", "precious")
	b := n.backup("web")
	if b.Status != store.BackupSucceeded || b.Size == 0 || !b.Exists || b.Destination != "nas" {
		t.Fatalf("backup = %+v", b)
	}
	n.wait(n.Change(t.Context(), ChangeRequest{Name: "web", Restart: true, Edit: func(s instance.Spec) (instance.Spec, error) {
		s.Image, s.Description = "nginx:2", "the shop"
		return s, nil
	}}))
	n.ctrs.Write("web", "ruined")

	req := RestoreRequest{ID: b.ID[len(b.ID)-shortBackup:]}
	plan, err := n.PlanRestoreBackup(t.Context(), req)
	if err != nil || !slices.Equal(plan.Interrupts, []string{"web"}) || !strings.Contains(strings.Join(plan.Actions, "\n"), "save what it holds now") {
		t.Fatalf("plan = %+v %v", plan, err)
	}
	if _, err := n.RestoreBackup(t.Context(), req); instance.CodeOf(err) != instance.CodeRestart {
		t.Fatalf("a restore that stops something = %v", err)
	}
	if n.ctrs.Data("web") != "ruined" || len(n.backups()) != 1 {
		t.Fatal("a refused restore changed something")
	}
	req.Restart = true
	n.wait(n.RestoreBackup(t.Context(), req))
	got := n.get("web")
	if n.ctrs.Data("web") != "precious" || got.Spec.Image != "nginx" || got.Description != "the shop" || got.State != instance.Running {
		t.Errorf("restored = %q %+v", n.ctrs.Data("web"), got)
	}

	// What it had is still there, and can come back.
	var safety Backup
	n.eventually("the safety backup is known", func() bool {
		i := slices.IndexFunc(n.backups(), func(b Backup) bool { return b.Reason == store.SafetyBackup && b.Status == store.BackupSucceeded })
		if i >= 0 {
			safety = n.backups()[i]
		}
		return i >= 0
	})
	if safety.ExpiresAt.Before(time.Now().Add(6 * day)) {
		t.Errorf("safety = %+v", safety)
	}
	n.wait(n.RestoreBackup(t.Context(), RestoreRequest{ID: safety.ID, Restart: true, NoSafety: true}))
	if n.ctrs.Data("web") != "ruined" || n.get("web").Spec.Image != "nginx:2" {
		t.Errorf("the safety backup gave %q", n.ctrs.Data("web"))
	}
}

func TestFailedRestoreLeavesWhatWasThere(t *testing.T) {
	for _, damaged := range []bool{false, true} {
		n := newNode(t)
		n.destinationAt("nas")
		n.create("web")
		n.ctrs.Write("web", "old")
		b := n.backup("web")
		n.ctrs.Write("web", "new")
		n.ctrs.FailLoad(1, damaged)
		op, err := n.RestoreBackup(t.Context(), RestoreRequest{ID: b.ID, Restart: true})
		if err != nil {
			t.Fatal(err)
		}
		if op, err = n.Operation(t.Context(), op.ID, 10*time.Second); err != nil || op.Status != store.Failed {
			t.Fatalf("operation = %+v %v", op, err)
		}
		if n.ctrs.Data("web") != "new" {
			t.Errorf("damaged %v: %q is left", damaged, n.ctrs.Data("web"))
		}
		n.eventually("web runs again", func() bool { return n.get("web").State == instance.Running })
	}
}

func TestDamagedBackupReplacesNothing(t *testing.T) {
	n := newNode(t)
	dir := n.destinationAt("nas")
	n.create("web")
	n.ctrs.Write("web", "old")
	b := n.backup("web")
	n.ctrs.Write("web", "new")
	files, err := filepath.Glob(filepath.Join(dir, "*", b.ID, "*.zst.age"))
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)-1] ^= 1
	if err := os.WriteFile(files[0], data, 0o600); err != nil {
		t.Fatal(err)
	}
	op, err := n.RestoreBackup(t.Context(), RestoreRequest{ID: b.ID, Restart: true})
	if err != nil {
		t.Fatal(err)
	}
	if op, _ = n.Operation(t.Context(), op.ID, 10*time.Second); op.Status != store.Failed || n.ctrs.Data("web") != "new" {
		t.Errorf("operation = %+v, data %q", op, n.ctrs.Data("web"))
	}

	// Checking it says so, and an alert opens.
	if _, err := n.VerifyBackup(t.Context(), b.ID); err != nil {
		t.Fatal(err)
	}
	n.eventually("the backup is known as damaged", func() bool {
		got, err := n.Backup(t.Context(), b.ID)
		return err == nil && got.Error != "" && !got.VerifiedAt.IsZero()
	})
	n.eventually("an alert tells it", func() bool {
		alerts, err := n.Alerts(t.Context())
		return err == nil && slices.ContainsFunc(alerts, func(a Alert) bool { return a.Kind == BackupAlert && a.Instance == "web" })
	})
}

func TestRestoreBeside(t *testing.T) {
	n := newNode(t)
	n.destinationAt("nas")
	n.wait(n.Create(t.Context(), CreateRequest{Name: "web", Kind: instance.Container, Spec: instance.Spec{
		Image: "nginx", Mounts: []instance.Mount{{Source: "data", Target: "/data"}}, Ports: []instance.Port{{Host: 8080, Container: 80, Protocol: "tcp"}},
	}}))
	n.ctrs.Write("web", "precious")
	b := n.backup("web")
	if _, err := n.RestoreBackup(t.Context(), RestoreRequest{ID: b.ID, As: "a/b"}); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("inside another = %v", err)
	}
	n.wait(n.RestoreBackup(t.Context(), RestoreRequest{ID: b.ID, As: "web2"}))
	got := n.get("web2")
	if n.ctrs.Data("web2") != "precious" || got.Spec.Mounts[0].Source != "web2-data" || got.Spec.Ports[0].Host != 0 {
		t.Errorf("copy = %q %+v", n.ctrs.Data("web2"), got.Spec)
	}
	if n.ctrs.Data("web") != "precious" || n.get("web").State != instance.Running {
		t.Error("the original changed")
	}

	// Once the original is gone, the backup makes it again as it was.
	n.act(instance.Delete, "web")
	n.wait(n.RestoreBackup(t.Context(), RestoreRequest{ID: b.ID}))
	got = n.get("web")
	if n.ctrs.Data("web") != "precious" || got.Spec.Mounts[0].Source != "data" || got.Spec.Ports[0].Host != 8080 {
		t.Errorf("made again = %q %+v", n.ctrs.Data("web"), got.Spec)
	}
}

func TestProtectedInstanceIsAlwaysSavedFirst(t *testing.T) {
	n := newNode(t)
	n.destinationAt("nas")
	n.wait(n.Create(t.Context(), CreateRequest{Name: "web", Kind: instance.Container, Spec: instance.Spec{Image: "nginx", Protected: true}}))
	b := n.backup("web")
	if _, err := n.RestoreBackup(t.Context(), RestoreRequest{ID: b.ID, Restart: true, NoSafety: true}); instance.CodeOf(err) != instance.CodeProtected {
		t.Errorf("RestoreBackup() = %v", err)
	}
}

func TestFailedBackupOpensAnAlertUntilTheNext(t *testing.T) {
	n := newNode(t)
	n.destinationAt("nas")
	n.create("web")
	n.ctrs.Fail(instance.Backup, errors.New("no luck"))
	b, err := n.StartBackup(t.Context(), BackupRequest{Name: "web"})
	if err != nil {
		t.Fatal(err)
	}
	if b = n.backupEnds(b.ID); b.Status != store.BackupFailed || !strings.Contains(b.Error, "no luck") {
		t.Fatalf("backup = %+v", b)
	}
	open := func() bool {
		alerts, err := n.Alerts(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(alerts, func(a Alert) bool { return a.Kind == OperationAlert }) {
			t.Error("two alerts for the same thing")
		}
		return slices.ContainsFunc(alerts, func(a Alert) bool { return a.Kind == BackupAlert && a.Error != "" })
	}
	n.eventually("an alert opens", open)
	n.ctrs.Fail(instance.Backup, nil)
	n.backup("web")
	n.eventually("the alert ends", func() bool { return !open() })
}

func TestBackupGoesOnAfterARestart(t *testing.T) {
	n := newNode(t)
	n.destinationAt("nas")
	n.create("web")
	release := n.ctrs.Block()
	b, err := n.StartBackup(t.Context(), BackupRequest{Name: "web"})
	if err != nil {
		t.Fatal(err)
	}
	n.eventually("the backup runs", func() bool {
		got, err := n.Backup(t.Context(), b.ID)
		return err == nil && got.Status == store.BackupRunning
	})
	// Nothing else may touch the instance meanwhile.
	if _, err := n.Act(t.Context(), ActionRequest{Name: "web", Action: instance.Stop}); instance.CodeOf(err) != instance.CodeBusy {
		t.Errorf("a stop during a backup = %v", err)
	}
	n.shutdown()
	release()
	n.boot()
	if got := n.backupEnds(b.ID); got.Status != store.BackupSucceeded {
		t.Errorf("backup = %+v", got)
	}
}

func TestCancelledBackupLeavesNothing(t *testing.T) {
	n := newNode(t)
	dir := n.destinationAt("nas")
	n.create("web")
	n.create("db")
	release := n.ctrs.Block()
	defer release()
	var ids []string
	for _, name := range []string{"web", "db"} {
		b, err := n.StartBackup(t.Context(), BackupRequest{Name: name})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, b.ID)
	}
	n.eventually("the first one runs", func() bool {
		b, err := n.Backup(t.Context(), ids[0])
		return err == nil && b.Status == store.BackupRunning
	})
	for _, id := range slices.Backward(ids) {
		if err := n.DeleteBackup(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	n.eventually("nothing is left", func() bool { return len(n.backups()) == 0 })
	n.idle("web")
	if files, _ := filepath.Glob(filepath.Join(dir, "*", "*")); len(files) > 0 {
		t.Errorf("files left: %v", files)
	}
}

func TestSchedule(t *testing.T) {
	n := newNode(t)
	n.destinationAt("nas")
	n.create("web")
	n.create("db")
	n.create("cache")
	got, err := n.PutSchedule(t.Context(), ScheduleRequest{Name: "nightly", Except: []string{"cache"}, Config: store.ScheduleConfig{All: true, State: true, Minute: 120, Keep: 1}})
	if err != nil || got.Destination != "nas" || !slices.Equal(got.Except, []string{"cache"}) || got.NextRunAt.Before(time.Now()) {
		t.Fatalf("schedule = %+v %v", got, err)
	}
	time.Sleep(50 * time.Millisecond)
	if len(n.backups()) > 0 {
		t.Error("a new schedule caught up with a time that came before it")
	}
	for range 2 {
		if count, err := n.RunSchedule(t.Context(), "nightly"); err != nil || count != 3 {
			t.Fatalf("RunSchedule() = %d %v", count, err)
		}
		n.eventually("every backup ends", func() bool {
			return !slices.ContainsFunc(n.backups(), func(b Backup) bool { return !b.Done() })
		})
	}
	// It keeps one of each.
	n.eventually("the old ones go", func() bool { return len(n.backups()) == 3 })
	for _, b := range n.backups() {
		if b.Status != store.BackupSucceeded || b.Schedule != "nightly" || b.Instance == "cache" {
			t.Errorf("backup = %+v", b)
		}
	}
	if err := n.DeleteDestination(t.Context(), "nas"); instance.CodeOf(err) != instance.CodeInUse {
		t.Errorf("DeleteDestination() = %v", err)
	}
}

func TestMissedScheduleCatchesUp(t *testing.T) {
	n := newNode(t)
	dir := n.destinationAt("nas")
	n.create("web")
	if _, err := n.PutSchedule(t.Context(), ScheduleRequest{Name: "nightly", Config: store.ScheduleConfig{All: true, Minute: 120}}); err != nil {
		t.Fatal(err)
	}
	n.shutdown()
	n.reopen(func(s *store.SQLite) {
		list, err := s.Schedules(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		list[0].Config.Since = time.Now().Add(-10 * day)
		if err := s.PutSchedule(t.Context(), list[0]); err != nil {
			t.Fatal(err)
		}
	})
	away := dir + ".away"
	if err := os.Rename(dir, away); err != nil { // the NAS does not answer
		t.Fatal(err)
	}
	n.boot()
	n.eventually("an alert tells that the schedule cannot run", func() bool {
		alerts, err := n.Alerts(t.Context())
		return err == nil && slices.ContainsFunc(alerts, func(a Alert) bool { return a.Kind == BackupAlert && a.Schedule == "nightly" })
	})
	if err := os.Rename(away, dir); err != nil {
		t.Fatal(err)
	}
	n.keeper.wake()
	n.eventually("the backup is made", func() bool { return len(n.backups()) == 1 && n.backups()[0].Done() })
	n.idle("web")
	n.shutdown()
	n.boot()
	time.Sleep(100 * time.Millisecond)
	if len(n.backups()) != 1 {
		t.Error("it ran twice")
	}
}

// reopen changes the state while the server is stopped.
func (n *node) reopen(change func(*store.SQLite)) {
	n.t.Helper()
	s, err := store.Open(n.t.Context(), n.path, func(sealed bool) (*vault.Vault, error) {
		return credentials.Vault(filepath.Dir(n.path), sealed)
	})
	if err != nil {
		n.t.Fatal(err)
	}
	change(s)
	if err := s.Close(); err != nil {
		n.t.Fatal(err)
	}
}

func TestForgottenDestinationComesBack(t *testing.T) {
	n := newNode(t)
	dir := n.destinationAt("nas")
	n.create("web")
	n.ctrs.Write("web", "precious")
	b := n.backup("web")
	if err := n.DeleteDestination(t.Context(), "nas"); err != nil {
		t.Fatal(err)
	}
	if len(n.backups()) != 0 {
		t.Error("its backups are still listed")
	}
	d, notes, err := n.AddDestination(t.Context(), DestinationRequest{Name: "usb", Path: dir})
	if err != nil || d.Backups != 1 || len(notes) == 0 {
		t.Fatalf("AddDestination() = %+v %v %v", d, notes, err)
	}
	if got, err := n.Backup(t.Context(), b.ID); err != nil || got.Destination != "usb" || got.Status != store.BackupSucceeded {
		t.Errorf("backup = %+v %v", got, err)
	}
}

func TestOutdated(t *testing.T) {
	now := time.Date(2026, 12, 24, 3, 0, 0, 0, time.UTC)
	made := func(id string, days int, change func(*store.Backup)) store.Backup {
		b := store.Backup{ID: id, Series: "web", ScheduleID: "s", Status: store.BackupSucceeded, CreatedAt: now.Add(-time.Duration(days) * day)}
		b.FinishedAt = b.CreatedAt
		if change != nil {
			change(&b)
		}
		return b
	}
	list := []store.Backup{
		made("failed", 0, func(b *store.Backup) { b.Status = store.BackupFailed }),
		made("a", 1, nil),
		made("b", 2, nil),
		made("damaged", 3, func(b *store.Backup) { b.Error = "damaged" }),
		made("manual", 4, func(b *store.Backup) { b.ScheduleID = "" }),
		made("c", 5, nil),
		made("d", 9, nil),
		made("alone", 90, func(b *store.Backup) { b.Series = "db" }),
		made("expired", 90, func(b *store.Backup) { b.ScheduleID, b.ExpiresAt = "", now.Add(-day) }),
		made("old failure", 90, func(b *store.Backup) { b.Status = store.BackupFailed }),
	}
	for _, test := range []struct {
		config store.ScheduleConfig
		want   []string
	}{
		{store.ScheduleConfig{}, []string{"expired", "old failure"}},
		{store.ScheduleConfig{Keep: 2}, []string{"c", "d", "expired", "old failure"}},
		{store.ScheduleConfig{KeepDays: 7}, []string{"d", "expired", "old failure"}},
		{store.ScheduleConfig{Keep: 1, KeepDays: 4}, []string{"c", "d", "expired", "old failure"}},
	} {
		var got []string
		for _, b := range outdated(list, []store.Schedule{{ID: "s", Config: test.config}}, now) {
			got = append(got, b.ID)
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("%+v deletes %v, want %v", test.config, got, test.want)
		}
	}
}

func TestStateGoesToAFileAndBack(t *testing.T) {
	n := newNode(t)
	n.destinationAt("nas")
	n.wait(n.Create(t.Context(), CreateRequest{Name: "web", Kind: instance.Container, Spec: instance.Spec{Image: "nginx", Env: map[string]string{"KEY": "s3cret"}}}))
	b, err := n.StartBackup(t.Context(), BackupRequest{State: true})
	if err != nil {
		t.Fatal(err)
	}
	if b = n.backupEnds(b.ID); b.Status != store.BackupSucceeded || !b.StateBackup() {
		t.Fatalf("backup = %+v", b)
	}
	if _, err := n.RestoreBackup(t.Context(), RestoreRequest{ID: b.ID}); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("RestoreBackup() = %v", err)
	}

	var file bytes.Buffer
	if err := n.SealState(t.Context(), &file); err != nil {
		t.Fatal(err)
	}
	key, err := backup.ParseKey(n.BackupKey)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := statefile.Restore(t.Context(), bytes.NewReader(file.Bytes()), key, n.StateDir); err == nil {
		t.Fatal("it restored the state under a server that runs")
	}
	n.create("later")
	n.shutdown()
	other, _ := backup.NewKey()
	for name, try := range map[string]func() (statefile.Restored, error){
		"cut": func() (statefile.Restored, error) {
			return statefile.Restore(t.Context(), bytes.NewReader(file.Bytes()[:file.Len()-10]), key, n.StateDir)
		},
		"another key": func() (statefile.Restored, error) {
			return statefile.Restore(t.Context(), bytes.NewReader(file.Bytes()), other, n.StateDir)
		},
	} {
		if _, err := try(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	done, err := statefile.Restore(t.Context(), bytes.NewReader(file.Bytes()), key, n.StateDir)
	if err != nil || done.Aside == "" {
		t.Fatalf("Restore() = %+v %v", done, err)
	}
	if _, err := os.Stat(filepath.Join(done.Aside, statefile.Database)); err != nil {
		t.Error(err)
	}
	n.boot()
	if got := n.get("web"); got.Spec.Env["KEY"] != "s3cret" {
		t.Errorf("web = %+v", got.Spec)
	}
	if _, err := n.state.InstanceByName(t.Context(), "later"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("later = %v", err)
	}
}
