package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func oneBackup() core.Backup {
	return core.Backup{
		Backup: store.Backup{ID: "b1", InstanceID: "i1", Instance: "web", Kind: instance.Container, Reason: store.ManualBackup, Status: store.BackupWaiting},
		Exists: true, Destination: "nas",
	}
}

func (f *fakeService) StartBackup(_ context.Context, req core.BackupRequest) (core.Backup, error) {
	_, err := f.keep("start backup", req)
	return oneBackup(), err
}

func (f *fakeService) Backups(_ context.Context, filter core.BackupFilter) ([]core.Backup, error) {
	_, err := f.keep("backups", filter)
	return []core.Backup{oneBackup()}, err
}

func (f *fakeService) Backup(context.Context, string) (core.Backup, error) {
	return oneBackup(), f.err
}

func (f *fakeService) PlanDeleteBackup(_ context.Context, id string) (core.Plan, error) {
	return f.keep("plan delete backup", id)
}

func (f *fakeService) DeleteBackup(_ context.Context, id string) error {
	_, err := f.keep("delete backup", id)
	return err
}

func (f *fakeService) PlanRestoreBackup(_ context.Context, req core.RestoreRequest) (core.Plan, error) {
	return f.keep("plan restore", req)
}

func (f *fakeService) RestoreBackup(_ context.Context, req core.RestoreRequest) (core.Operation, error) {
	_, err := f.keep("restore", req)
	return core.Operation{ID: "o1", Action: instance.Recover, Instance: "web"}, err
}

func (f *fakeService) VerifyBackup(_ context.Context, id string) (core.Backup, error) {
	_, err := f.keep("verify", id)
	return oneBackup(), err
}

func (f *fakeService) Destinations(context.Context) ([]core.Destination, error) {
	return []core.Destination{{Destination: store.Destination{Name: "nas", Path: "/mnt/nas"}, Problem: "not mounted"}}, f.err
}

func (f *fakeService) AddDestination(_ context.Context, req core.DestinationRequest) (core.Destination, []string, error) {
	_, err := f.keep("add destination", req.Name, req.Path)
	if b := req.Bucket; b != nil {
		_, err = f.keep("add bucket", req.Name, b.Endpoint, b.Region, b.Name, b.Prefix, b.AccessKey, b.SecretKey, b.UploadLimit)
	}
	return core.Destination{Destination: store.Destination{Name: req.Name, Path: req.Path, Bucket: req.Bucket}}, []string{"careful"}, err
}

func (f *fakeService) PlanDeleteDestination(_ context.Context, name string) (core.Plan, error) {
	return f.keep("plan delete destination", name)
}

func (f *fakeService) DeleteDestination(_ context.Context, name string) error {
	_, err := f.keep("delete destination", name)
	return err
}

func (f *fakeService) ScanDestination(_ context.Context, name string) (found, unreadable int, err error) {
	_, err = f.keep("scan", name)
	return 3, 1, err
}

func (f *fakeService) Schedules(context.Context) ([]core.Schedule, error) { return nil, f.err }

func (f *fakeService) PutSchedule(_ context.Context, req core.ScheduleRequest) (core.Schedule, error) {
	c := req.Config
	_, err := f.keep("put schedule", req.Name, req.Destination, req.CopyTo, req.Instances, c.Groups, c.State, c.Minute, c.Days, c.Keep, c.KeepDays, c.Mode)
	return core.Schedule{Schedule: store.Schedule{Name: req.Name, Config: c}, CopyTo: req.CopyTo}, err
}

func (f *fakeService) PlanDeleteSchedule(_ context.Context, name string) (core.Plan, error) {
	return f.keep("plan delete schedule", name)
}

func (f *fakeService) DeleteSchedule(_ context.Context, name string) error {
	_, err := f.keep("delete schedule", name)
	return err
}

func (f *fakeService) RunSchedule(_ context.Context, name string) (int, error) {
	_, err := f.keep("run schedule", name)
	return 2, err
}

func (f *fakeService) BackupKeySaved(context.Context) (bool, error) { return false, f.err }

func (f *fakeService) TakeBackupKey(context.Context) (string, error) {
	return "AGE-SECRET-KEY-1TEST", f.err
}

func (f *fakeService) SealState(_ context.Context, to io.Writer) error {
	if f.err != nil {
		return f.err
	}
	_, err := io.WriteString(to, "sealed")
	return err
}

func (f *fakeService) ReadExport(_ context.Context, _ string, begin func(core.Backup, string) io.Writer) error {
	if f.err != nil {
		return f.err
	}
	_, err := io.WriteString(begin(oneBackup(), "db.dump"), "the rows")
	return err
}

func (f *fakeService) BackupFiles(_ context.Context, id, at string, start bool) (agent.Files, error) {
	_, err := f.keep("files", fmt.Sprint(id, " ", at, " ", start))
	if start {
		return agent.Files{State: agent.ListReading, Size: 10, Read: 4, Path: "/"}, err
	}
	return agent.Files{State: agent.ListReady, Path: "/data", Total: 3, Items: []agent.File{
		{Path: "/data", Kind: backup.Directory},
		{Path: "/data/a", Size: 3, Modified: time.Unix(1_700_000_000, 0).UTC()},
		{Path: "/data/b", Kind: backup.HardLink, Target: "/data/a"},
	}}, err
}

func (f *fakeService) ReadBackupFiles(_ context.Context, id, at string, begin func(core.Backup, string, int64) io.Writer) error {
	if _, err := f.keep("read file", id+" "+at); err != nil {
		return err
	}
	_, err := io.WriteString(begin(oneBackup(), "it's \"é\".txt", 5), "a, b!")
	return err
}

func TestBackups(t *testing.T) {
	for _, c := range []struct {
		method, target, body string
		code                 int
		asked, answer        string
	}{
		{"POST", "/instances/web/backups", `{"mode":"stop"}`, 202, "start backup {web false  stop}", `"status":"waiting"`},
		{"POST", "/instances/web/backups", `{"speed":1}`, 400, "", "speed"},
		{"GET", "/backups?instance=web", "", 200, "backups {web  }", `"destination":"nas"`},
		{"GET", "/backups/b1", "", 200, "", `"exists":true`},
		{"DELETE", "/backups/b1?dry_run=true", "", 200, "plan delete backup b1", "actions"},
		{"DELETE", "/backups/b1", "", 204, "delete backup b1", ""},
		{"POST", "/backups/b1/restore?dry_run=true", `{"name":"copy","group":"lab"}`, 200, "plan restore {b1 copy lab false false false  }", "actions"},
		{"POST", "/backups/b1/restore", `{"restart":true}`, 202, "restore {b1   false true false  }", `"action":"recover"`},
		{"POST", "/backups/b1/restore", `{"safety":false}`, 202, "restore {b1   true false false  }", ""},
		{"POST", "/backups/b1/restore", `{"export":true,"into":"db18"}`, 202, "restore {b1   false false true db18 }", ""},
		{"POST", "/backups/b1/restore", `{"file":"/data/a"}`, 202, "restore {b1   false false false  /data/a}", ""},
		{"GET", "/backups/b1/files", "", 200, "files b1  false", `{"kind":"directory","path":"/data"},{"kind":"file","modified_at":"2023-11-14T22:13:20Z","path":"/data/a","size":3},{"kind":"hardlink","path":"/data/b","target":"/data/a"}`},
		{"GET", "/backups/b1/files?path=/data/c%20d", "", 200, "files b1 /data/c d false", `"state":"ready"`},
		{"POST", "/backups/b1/files", "", 202, "files b1  true", `"read":4,"size":10,"state":"reading"`},
		{"GET", "/backups/b1/files/content?path=/data/a", "", 200, "read file b1 /data/a", "a, b!"},
		{"GET", "/backups/b1/export", "", 200, "", "the rows"},
		{"POST", "/backups/b1/check", "", 202, "verify b1", `"id":"b1"`},
		{"GET", "/backup-destinations", "", 200, "", `"key_saved":false`},
		{"PUT", "/backup-destinations/nas", `{"path":"/mnt/nas"}`, 201, "add destination nas /mnt/nas", `"notes":["careful"]`},
		{"DELETE", "/backup-destinations/nas?dry_run=true", "", 200, "plan delete destination nas", "actions"},
		{"DELETE", "/backup-destinations/nas", "", 204, "delete destination nas", ""},
		{"POST", "/backup-destinations/nas/scan", "", 200, "scan nas", `{"found":3,"unreadable":1}`},
		{"GET", "/backup-schedules", "", 200, "", `{"items":[]}`},
		{
			"PUT", "/backup-schedules/nightly", `{"instances":["web"],"state":true,"time":"03:30","days":["sunday","monday"],"keep":7}`, 200,
			"put schedule nightly   [web] [] true 210 [Sunday Monday] 7 0", `"time":"03:30"`,
		},
		{
			"PUT", "/backup-schedules/nightly", `{"all":true,"time":"03:00","destination":"nas","copy_to":"cloud"}`, 200,
			"put schedule nightly nas cloud [] [] false 180 [] 0 0", `"copy_to":"cloud"`,
		},
		{"PUT", "/backup-schedules/nightly", `{"all":true,"time":"3h"}`, 400, "", "3h"},
		{"PUT", "/backup-schedules/nightly", `{"all":true,"time":"03:00","days":["someday"]}`, 400, "", "someday"},
		{"DELETE", "/backup-schedules/nightly?dry_run=true", "", 200, "plan delete schedule nightly", "actions"},
		{"DELETE", "/backup-schedules/nightly", "", 204, "delete schedule nightly", ""},
		{"POST", "/backup-schedules/nightly/run", "", 202, "run schedule nightly", ""},
		{"POST", "/backup-key", "", 200, "", "AGE-SECRET-KEY-1TEST"},
		{"GET", "/state", "", 200, "", "sealed"},
		{"POST", "/state", `{"destination":"nas"}`, 202, "start backup { true nas }", ""},
	} {
		f := &fakeService{}
		rec := do(t, newAPI(t, f), c.method, c.target, c.body)
		if rec.Code != c.code || f.request != c.asked || !strings.Contains(rec.Body.String(), c.answer) {
			t.Errorf("%s %s = %d %q %s", c.method, c.target, rec.Code, f.request, rec.Body)
		}
	}
	for _, target := range []string{"/state", "/backups/b1/export", "/backups/b1/files/content?path=/a"} {
		rec := do(t, newAPI(t, &fakeService{err: errors.New("no room")}), "GET", target, "")
		if rec.Code != http.StatusInternalServerError || rec.Header().Get("Content-Disposition") != "" {
			t.Errorf("%s that cannot be read = %d %v", target, rec.Code, rec.Header())
		}
	}
	rec := do(t, newAPI(t, &fakeService{}), "GET", "/backups/b1/export", "")
	if got := rec.Header().Get("Content-Disposition"); got != "attachment; filename=db.dump" {
		t.Errorf("the file is %s", got)
	}
	rec = do(t, newAPI(t, &fakeService{}), "GET", "/backups/b1/files/content?path=/data/a", "")
	if got := rec.Header(); got.Get("Content-Disposition") != "attachment; filename*=utf-8''it%27s%20%22%C3%A9%22.txt" || got.Get("Content-Length") != "5" {
		t.Errorf("the file is %v", got)
	}
}

func TestKeysOfAStorageDoNotComeBack(t *testing.T) {
	f := &fakeService{}
	rec := do(t, newAPI(t, f), "PUT", "/backup-destinations/cloud",
		`{"s3":{"endpoint":"https://host","region":"garage","bucket":"backups","prefix":"vf","access_key":"the-id","secret_key":"the-secret","upload_limit":20}}`)
	if rec.Code != http.StatusCreated || f.request != "add bucket cloud https://host garage backups vf the-id the-secret 20" {
		t.Errorf("%d %q", rec.Code, f.request)
	}
	const want = `"s3":{"bucket":"backups","endpoint":"https://host","prefix":"vf","region":"garage","upload_limit":20}`
	if got := rec.Body.String(); !strings.Contains(got, want) || strings.Contains(got, "the-") {
		t.Errorf("answer = %s", got)
	}
}

func TestScheduleTellsItsTimes(t *testing.T) {
	got := toSchedule(core.Schedule{Schedule: store.Schedule{Config: store.ScheduleConfig{Minute: 65, Days: []time.Weekday{time.Sunday}}}})
	if got.Time != "01:05" || len(got.Days) != 1 || got.Days[0] != "sunday" || got.LastRunAt != nil {
		t.Errorf("schedule = %+v", got)
	}
}
