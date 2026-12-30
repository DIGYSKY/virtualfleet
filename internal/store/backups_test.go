package store

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/s3"
)

func TestBackups(t *testing.T) {
	s, _ := temporary(t)
	ctx := t.Context()
	nas := Destination{ID: "d1", Name: "nas", Path: "/mnt/nas", CreatedAt: created}
	must(t, s.AddDestination(ctx, nas))
	for _, same := range []Destination{{ID: "d2", Name: "nas", Path: "/other"}, {ID: "d2", Name: "other", Path: "/mnt/nas"}} {
		if err := s.AddDestination(ctx, same); !errors.Is(err, ErrNameTaken) {
			t.Errorf("AddDestination(%v) = %v", same, err)
		}
	}
	if list, err := s.Destinations(ctx); err != nil || !reflect.DeepEqual(list, []Destination{nas}) {
		t.Errorf("Destinations() = %v %v", list, err)
	}

	nightly := Schedule{ID: "s1", Name: "nightly", DestinationID: "d1", CreatedAt: created, Config: ScheduleConfig{
		Groups: []string{"web"}, Minute: 120, Days: []time.Weekday{time.Monday}, Keep: 7, Mode: instance.StopMode,
	}}
	must(t, s.PutSchedule(ctx, nightly))
	if err := s.PutSchedule(ctx, Schedule{ID: "s2", Name: "nightly", DestinationID: "d1"}); !errors.Is(err, ErrNameTaken) {
		t.Errorf("PutSchedule() = %v", err)
	}
	b := Backup{
		ID: "b1", InstanceID: "i1", Instance: "web", Kind: instance.Container, Group: "web", DestinationID: "d1", ScheduleID: "s1", Series: "i1",
		Reason: ScheduledBackup, Mode: instance.StopMode, Status: BackupWaiting, CreatedAt: created,
	}
	must(t, s.RunSchedule(ctx, "s1", created.Add(time.Hour), b))
	nightly.LastRunAt = created.Add(time.Hour)
	if list, err := s.Schedules(ctx); err != nil || !reflect.DeepEqual(list, []Schedule{nightly}) {
		t.Errorf("Schedules() = %v %v", list, err)
	}
	if err := s.DeleteDestination(ctx, "d1"); !errors.Is(err, ErrNotEmpty) {
		t.Errorf("DeleteDestination() = %v", err)
	}
	must(t, s.DeleteSchedule(ctx, "s1"))
	if err := s.DeleteDestination(ctx, "d1"); !errors.Is(err, ErrBusy) {
		t.Errorf("DeleteDestination() = %v", err)
	}

	b.CopyOf = "b0"
	b.Status, b.Size, b.Consistency, b.Warnings = BackupSucceeded, 42, backup.Crash, []string{"something is missing"}
	b.Export = &backup.Exported{Database: "postgresql", Size: 7, Error: "cut"}
	b.FinishedAt, b.ExpiresAt, b.VerifiedAt, b.OperationID = created.Add(time.Minute), created.Add(time.Hour), created.Add(2*time.Minute), "o1"
	must(t, s.UpdateBackup(ctx, b))
	must(t, s.AddBackups(ctx, Backup{ID: "b1", DestinationID: "d1", Status: BackupWaiting, CreatedAt: created})) // already known
	if got, err := s.Backup(ctx, "b1"); err != nil || !reflect.DeepEqual(got, b) {
		t.Errorf("Backup() = %+v %v", got, err)
	}
	must(t, s.AddBackups(ctx, Backup{ID: "b2", DestinationID: "d1", Status: BackupSucceeded, CreatedAt: created.Add(time.Hour)}))
	if list, err := s.Backups(ctx); err != nil || len(list) != 2 || list[0].ID != "b2" {
		t.Errorf("Backups() = %v %v", list, err)
	}
	must(t, s.DeleteBackup(ctx, "b2"))
	if _, err := s.Backup(ctx, "b2"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Backup() = %v", err)
	}
	must(t, s.DeleteDestination(ctx, "d1"))
	if list, err := s.Backups(ctx); err != nil || len(list) != 0 {
		t.Errorf("Backups() = %v %v", list, err)
	}
}

func TestBucketKeysAreEncrypted(t *testing.T) {
	s, path := temporary(t)
	ctx := t.Context()
	cloud := Destination{ID: "d1", Name: "cloud", Path: "s3://host/backups", CreatedAt: created, Bucket: &s3.Bucket{
		Endpoint: "https://host", Region: "garage", Name: "backups", AccessKey: "the-access-key", SecretKey: "the-secret-key", UploadLimit: 20,
	}}
	must(t, s.AddDestination(ctx, cloud))
	must(t, s.AddDestination(ctx, Destination{ID: "d2", Name: "nas", Path: "/mnt/nas", CreatedAt: created}))
	if list, err := s.Destinations(ctx); err != nil || len(list) != 2 || !reflect.DeepEqual(list[0], cloud) || list[1].Bucket != nil {
		t.Errorf("Destinations() = %v %v", list, err)
	}
	cloud.Path, cloud.Bucket.SecretKey = "s3://other/backups", "another-secret-key"
	must(t, s.ChangeDestination(ctx, cloud))
	if list, err := s.Destinations(ctx); err != nil || !reflect.DeepEqual(list[0], cloud) {
		t.Errorf("Destinations() = %v %v", list, err)
	}
	both := Schedule{ID: "s1", Name: "nightly", DestinationID: "d2", CopyToID: "d1", CreatedAt: created}
	must(t, s.PutSchedule(ctx, both))
	if list, err := s.Schedules(ctx); err != nil || !reflect.DeepEqual(list, []Schedule{both}) {
		t.Errorf("Schedules() = %v %v", list, err)
	}
	if err := s.DeleteDestination(ctx, "d1"); !errors.Is(err, ErrNotEmpty) {
		t.Errorf("DeleteDestination() = %v", err)
	}
	both.CopyToID = ""
	must(t, s.PutSchedule(ctx, both))
	must(t, s.DeleteDestination(ctx, "d1"))
	files, err := filepath.Glob(path + "*")
	must(t, err)
	for _, name := range files {
		data, err := os.ReadFile(name)
		must(t, err)
		if bytes.Contains(data, []byte("the-access-key")) || bytes.Contains(data, []byte("secret-key")) {
			t.Errorf("%s has a key in clear", name)
		}
	}
}

func TestBackupHidesNoFailure(t *testing.T) {
	s, _ := temporary(t)
	ctx := t.Context()
	must(t, s.Create(ctx, web("i1"), op("o1", "i1", instance.Create)))
	must(t, s.Finish(ctx, "o1", "", false))
	must(t, s.Begin(ctx, op("o2", "i1", instance.Start), instance.Running))
	must(t, s.Finish(ctx, "o2", "it does not start", false))
	must(t, s.Begin(ctx, op("o3", "i1", instance.Backup), ""))
	must(t, s.Finish(ctx, "o3", "", false))
	if failed, err := s.FailedOperations(ctx, created); err != nil || len(failed) != 1 || failed[0].ID != "o2" {
		t.Errorf("FailedOperations() = %v %v", failed, err)
	}
	must(t, s.Begin(ctx, op("o4", "i1", instance.Start), instance.Running))
	must(t, s.Finish(ctx, "o4", "", false))
	must(t, s.Begin(ctx, op("o5", "i1", instance.Backup), ""))
	must(t, s.Finish(ctx, "o5", "the disk is full", false))
	if failed, err := s.FailedOperations(ctx, created); err != nil || len(failed) != 0 {
		t.Errorf("FailedOperations() = %v %v", failed, err)
	}
}

func TestCopyOpens(t *testing.T) {
	s, _ := temporary(t)
	ctx := t.Context()
	must(t, s.Create(ctx, web("i1"), op("o1", "i1", instance.Create)))
	must(t, s.SetSecret(ctx, "token", "hidden"))
	path := filepath.Join(t.TempDir(), "copy.db")
	must(t, s.Copy(ctx, path))
	again, err := Open(ctx, path, unlock)
	must(t, err)
	defer func() { _ = again.Close() }()
	if secret, err := again.Secret(ctx, "token"); err != nil || secret != "hidden" {
		t.Errorf("Secret() = %q %v", secret, err)
	}
	if _, err := again.InstanceByName(ctx, "web"); err != nil {
		t.Error(err)
	}
}

func TestInterrupt(t *testing.T) {
	s, _ := temporary(t)
	ctx := t.Context()
	i := Instance{ID: "i1", Kind: instance.Container, Name: "web", Group: "web", Spec: instance.Spec{Image: "nginx"}, Wanted: instance.Running, CreatedAt: created}
	must(t, s.Create(ctx, i, Operation{ID: "o1", InstanceID: "i1", Instance: "web", Kind: i.Kind, Action: instance.Create, Status: Pending, CreatedAt: created}))
	must(t, s.Finish(ctx, "o1", "", false))
	change := Operation{ID: "o2", InstanceID: "i1", Instance: "web", Kind: i.Kind, Action: instance.Change, Status: Pending, CreatedAt: created}
	must(t, s.BeginAll(ctx, Step{Operation: change, Spec: &instance.Spec{Image: "caddy"}}))
	must(t, s.AddDestination(ctx, Destination{ID: "d1", Name: "nas", Path: "/mnt/nas", CreatedAt: created}))
	must(t, s.AddBackups(ctx, Backup{ID: "b1", DestinationID: "d1", Status: BackupRunning, CreatedAt: created}))
	if n, err := s.Interrupt(ctx, "restored"); err != nil || n != 1 {
		t.Fatalf("Interrupt() = %d %v", n, err)
	}
	if op, err := s.Operation(ctx, "o2"); err != nil || op.Status != Failed || op.Error != "restored" {
		t.Errorf("operation = %+v %v", op, err)
	}
	if got, err := s.InstanceByID(ctx, "i1"); err != nil || got.Spec.Image != "nginx" {
		t.Errorf("instance = %+v %v", got, err)
	}
	if b, err := s.Backup(ctx, "b1"); err != nil || b.Status != BackupFailed {
		t.Errorf("backup = %+v %v", b, err)
	}
}

func TestTrials(t *testing.T) {
	s, _ := temporary(t)
	ctx := t.Context()
	now := time.UnixMilli(1_700_000_000_000).UTC()
	one := Trial{ID: "11111111-1111-4111-8111-0123456789ab", ScheduleID: "s", InstanceID: "i", Instance: "web", Kind: instance.Container, BackupID: "b", Status: TrialRunning, StartedAt: now}
	must(t, s.PutTrial(ctx, one))
	got, err := s.ManagedTrial(ctx, one.ID)
	if err != nil || got.ID() != one.ID || got.Name() != "vf-trial-0123456789ab" || got.Group() != instance.TrialGroup || got.Kind() != instance.Container {
		t.Errorf("ManagedTrial() = %+v %v", got, err)
	}
	one.Status, one.Error, one.Notes, one.Failure, one.FailedAt, one.FinishedAt = TrialFailed, "no", []string{"without a network"}, "no", now, now
	must(t, s.PutTrial(ctx, one))
	if _, err := s.ManagedTrial(ctx, one.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("the copy of a trial that has ended can be written to: %v", err)
	}
	next := one
	next.ID, next.StartedAt = "2", now.Add(time.Hour)
	must(t, s.PutTrial(ctx, next)) // it takes the place of the other
	list, err := s.Trials(ctx)
	if err != nil || len(list) != 1 || !reflect.DeepEqual(list[0], next) {
		t.Errorf("Trials() = %+v %v, want %+v", list, err, next)
	}
	must(t, s.DeleteTrial(ctx, "2"))
	if err := s.DeleteTrial(ctx, "2"); !errors.Is(err, ErrNotFound) {
		t.Errorf("DeleteTrial() = %v", err)
	}
}
