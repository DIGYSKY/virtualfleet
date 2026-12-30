package core

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/s3/s3test"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// storageAt adds an S3 storage for the backups.
func (n *node) storageAt(name string) *s3test.Server {
	n.t.Helper()
	server := s3test.New(n.t)
	b := server.Bucket()
	if _, _, err := n.AddDestination(n.t.Context(), DestinationRequest{Name: name, Bucket: &b}); err != nil {
		n.t.Fatal(err)
	}
	return server
}

func TestRestoreFromAStorage(t *testing.T) {
	n := newNode(t)
	n.storageAt("cloud")
	n.create("web")
	n.ctrs.Write("web", "precious")
	b := n.backup("web")
	if b.Status != store.BackupSucceeded || b.Destination != "cloud" || b.Size == 0 {
		t.Fatalf("backup = %+v", b)
	}
	n.ctrs.Write("web", "ruined")
	plan, err := n.PlanRestoreBackup(t.Context(), RestoreRequest{ID: b.ID})
	if err != nil || !strings.Contains(strings.Join(plan.Warnings, "\n"), "stays stopped until") {
		t.Errorf("plan = %+v %v", plan, err)
	}
	n.destinationAt("nas") // where what it holds goes from now on: the instance waits less
	plan, err = n.PlanRestoreBackup(t.Context(), RestoreRequest{ID: b.ID})
	if err != nil || strings.Contains(strings.Join(plan.Warnings, "\n"), "stays stopped until") {
		t.Errorf("plan = %+v %v", plan, err)
	}
	n.wait(n.RestoreBackup(t.Context(), RestoreRequest{ID: b.ID, Restart: true}))
	if n.ctrs.Data("web") != "precious" {
		t.Errorf("web holds %q", n.ctrs.Data("web"))
	}
	n.eventually("the safety backup is in the directory", func() bool {
		return slices.ContainsFunc(n.backups(), func(b Backup) bool {
			return b.Reason == store.SafetyBackup && b.Status == store.BackupSucceeded && b.Destination == "nas"
		})
	})
	n.wait(n.RestoreBackup(t.Context(), RestoreRequest{ID: b.ID, As: "web2"}))
	if n.ctrs.Data("web2") != "precious" {
		t.Errorf("web2 holds %q", n.ctrs.Data("web2"))
	}
}

func TestStorageIsCheckedAndChanged(t *testing.T) {
	n := newNode(t)
	server := s3test.New(t)
	add := func(change func(*DestinationRequest)) (Destination, []string, error) {
		b := server.Bucket()
		req := DestinationRequest{Name: "cloud", Bucket: &b}
		change(&req)
		return n.AddDestination(t.Context(), req)
	}
	for says, change := range map[string]func(*DestinationRequest){
		"check the secret key": func(r *DestinationRequest) { r.Bucket.SecretKey = "wrong" },
		"not both":             func(r *DestinationRequest) { r.Path = "/mnt/nas" },
		"no bucket named":      func(r *DestinationRequest) { r.Bucket.Name = "other" },
		"access key":           func(r *DestinationRequest) { r.Bucket.AccessKey, r.Bucket.SecretKey = "", "" },
	} {
		if _, _, err := add(change); err == nil || !strings.Contains(err.Error(), says) || strings.Contains(err.Error(), s3test.SecretKey) {
			t.Errorf("%s: %v", says, err)
		}
	}
	d, notes, err := add(func(r *DestinationRequest) { r.Bucket.Region = "" })
	if err != nil || d.Bucket.Region != s3test.Region || !strings.Contains(strings.Join(notes, "\n"), "without TLS") {
		t.Fatalf("%+v %v %v", d, notes, err)
	}
	n.create("web")
	b := n.backup("web")

	// New settings, with the keys that it has.
	d, _, err = add(func(r *DestinationRequest) {
		r.Bucket.AccessKey, r.Bucket.SecretKey, r.Bucket.UploadLimit = "", "", 100
	})
	if err != nil || d.Bucket.UploadLimit != 100 || d.Bucket.SecretKey != s3test.SecretKey {
		t.Fatalf("%+v %v", d, err)
	}
	if _, _, err = add(func(r *DestinationRequest) { r.Bucket.SecretKey = "wrong" }); err == nil {
		t.Error("wrong keys replaced the right ones")
	}
	if _, _, err = add(func(r *DestinationRequest) { r.Bucket.Prefix = "elsewhere" }); err == nil || !strings.Contains(err.Error(), "does not have the file") {
		t.Errorf("another place = %v", err)
	}
	if _, _, err = add(func(r *DestinationRequest) { r.Name = "again" }); instance.CodeOf(err) != instance.CodeNameTaken {
		t.Errorf("twice the same = %v", err)
	}
	if got, err := n.Backup(t.Context(), b.ID); err != nil || got.Destination != "cloud" {
		t.Errorf("%+v %v", got, err)
	}

	server.Fail(s3test.Away)
	if list, err := n.Destinations(t.Context()); err != nil || list[0].Problem == "" || list[0].Backups != 1 {
		t.Errorf("Destinations() = %+v %v", list, err)
	}
	if _, err := n.StartBackup(t.Context(), BackupRequest{Name: "web"}); err == nil {
		t.Error("a backup went to a storage that does not answer")
	}
}

// both adds a directory, a storage and a schedule that sends to them.
func both(t *testing.T) (n *node, dir string, cloud *s3test.Server) {
	t.Helper()
	n = newNode(t)
	cloud = n.storageAt("cloud")
	dir = n.destinationAt("nas")
	n.create("web")
	n.ctrs.Write("web", "precious")
	got, err := n.PutSchedule(t.Context(), ScheduleRequest{Name: "nightly", Destination: "cloud", CopyTo: "nas", Config: store.ScheduleConfig{All: true, State: true, Keep: 1}})
	if err != nil || got.Destination != "cloud" || got.CopyTo != "nas" {
		t.Fatalf("%+v %v", got, err)
	}
	return n, dir, cloud
}

func (n *node) runNightly(want int) {
	n.t.Helper()
	if count, err := n.RunSchedule(n.t.Context(), "nightly"); err != nil || count != want {
		n.t.Fatalf("RunSchedule() = %d %v", count, err)
	}
}

func (n *node) allEnd() {
	n.t.Helper()
	n.eventually("every backup ends", func() bool {
		n.keeper.wake()
		return !slices.ContainsFunc(n.backups(), func(b Backup) bool { return !b.Done() })
	})
}

func TestTwoDestinations(t *testing.T) {
	n, _, _ := both(t)
	for range 2 {
		n.runNightly(4)
		n.allEnd()
	}
	n.eventually("each destination keeps one of each", func() bool { return len(n.backups()) == 4 })
	reads := 0
	for _, call := range n.ctrs.Calls() {
		if call == "backup web" {
			reads++
		}
	}
	if reads != 2 {
		t.Errorf("web was read %d times for 2 rounds", reads)
	}
	n.ctrs.Write("web", "ruined")
	for _, b := range n.backups() {
		if b.Status != store.BackupSucceeded || b.Schedule != "nightly" {
			t.Errorf("backup = %+v", b)
		}
		if b.Instance == "web" && b.Destination == "cloud" {
			if b.CopyOf == "" {
				t.Error("the storage did not receive the copy")
			}
			n.wait(n.RestoreBackup(t.Context(), RestoreRequest{ID: b.ID, Restart: true}))
		}
	}
	if got := n.ctrs.Data("web"); got != "precious" {
		t.Errorf("web holds %q", got)
	}
	for _, name := range []string{"nas", "cloud"} {
		if err := n.DeleteDestination(t.Context(), name); instance.CodeOf(err) != instance.CodeInUse {
			t.Errorf("DeleteDestination(%s) = %v", name, err)
		}
	}
	if _, err := n.PutSchedule(t.Context(), ScheduleRequest{Name: "x", Destination: "nas", CopyTo: "nas", Config: store.ScheduleConfig{All: true}}); err == nil {
		t.Error("twice the same destination")
	}
}

func TestOneDestinationThatIsAwayDoesNotStopTheOther(t *testing.T) {
	n, dir, cloud := both(t)
	cloud.Fail(s3test.Away)
	n.runNightly(4)
	good := func(destination string) (out []Backup) {
		for _, b := range n.backups() {
			if b.Destination == destination && b.Status == store.BackupSucceeded {
				out = append(out, b)
			}
		}
		return out
	}
	n.eventually("the directory has its backups", func() bool { return len(good("nas")) == 2 })
	if len(good("cloud")) != 0 || len(n.backups()) != 4 {
		t.Errorf("backups = %+v", n.backups())
	}
	// What the storage must copy is damaged meanwhile: it receives a backup of its own.
	files, err := filepath.Glob(filepath.Join(dir, good("nas")[0].InstanceID, "*", "0-*"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	if err := os.Truncate(files[0], 200); err != nil {
		t.Fatal(err)
	}
	cloud.Fail(nil)
	n.allEnd()
	if got := good("cloud"); len(got) != 2 || slices.ContainsFunc(got, func(b Backup) bool {
		return b.Destination == "cloud" && b.InstanceID == good("nas")[0].InstanceID && b.CopyOf != ""
	}) {
		t.Errorf("backups = %+v", got)
	}

	// The directory is not mounted: the storage is enough.
	if err := os.Rename(dir, dir+".away"); err != nil {
		t.Fatal(err)
	}
	n.runNightly(4)
	n.eventually("the storage has two more", func() bool {
		count := 0
		for _, b := range n.backups() {
			if b.Destination == "cloud" && b.Status == store.BackupSucceeded && b.CopyOf == "" {
				count++
			}
		}
		return count >= 2 && !slices.ContainsFunc(n.backups(), func(b Backup) bool { return b.Destination == "cloud" && !b.Done() })
	})
}

func TestInterruptedCopyLeavesNothing(t *testing.T) {
	n, _, cloud := both(t)
	stop := make(chan struct{})
	entered := make(chan struct{}, 100)
	cloud.Fail(func(r *http.Request) (int, string, bool) {
		if r.Method == http.MethodPut {
			entered <- struct{}{}
			<-stop
		}
		return 0, "", false
	})
	n.runNightly(4)
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("nothing was sent")
	}
	var ids []string
	for _, b := range n.backups() {
		if b.Destination == "cloud" {
			ids = append(ids, b.ID)
		}
	}
	for _, id := range ids {
		if err := n.DeleteBackup(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	close(stop)
	cloud.Fail(nil)
	n.eventually("the copies are gone", func() bool { return len(n.backups()) == 2 })
	n.eventually("their files too", func() bool { return len(cloud.Keys()) == 1 && cloud.Pendings() == 0 })
}

func TestOutdatedInTwoDestinations(t *testing.T) {
	now := time.Date(2026, 12, 24, 3, 0, 0, 0, time.UTC)
	var list []store.Backup
	for n := range 6 {
		at := now.Add(-time.Duration(n) * day)
		for _, to := range []string{"nas", "cloud"} {
			if to == "cloud" && n < 3 {
				continue // it was away
			}
			list = append(list, store.Backup{ID: to + string(rune('0'+n)), Series: "web", ScheduleID: "s", DestinationID: to, Status: store.BackupSucceeded, CreatedAt: at, FinishedAt: at})
		}
	}
	for _, test := range []struct {
		schedule store.Schedule
		want     []string
	}{
		{store.Schedule{DestinationID: "nas", CopyToID: "cloud"}, []string{"nas2", "nas3", "nas4", "nas5", "cloud5"}},
		{store.Schedule{DestinationID: "nas"}, []string{"nas2", "nas3", "cloud3", "nas4", "cloud4", "nas5", "cloud5"}},
		{store.Schedule{DestinationID: "usb"}, []string{"nas2", "nas3", "cloud3", "nas4", "cloud4", "nas5", "cloud5"}},
	} {
		test.schedule.ID, test.schedule.Config.Keep = "s", 2
		var got []string
		for _, b := range outdated(list, []store.Schedule{test.schedule}, now) {
			got = append(got, b.ID)
		}
		slices.Sort(got)
		slices.Sort(test.want)
		if !slices.Equal(got, test.want) {
			t.Errorf("%+v deletes %v, want %v", test.schedule, got, test.want)
		}
	}
}

func TestAlertForEachDestination(t *testing.T) {
	row := func(to string, status store.BackupStatus, schedule string) Backup {
		return Backup{Exists: true, Destination: to, Backup: store.Backup{Instance: "web", Kind: instance.Container, Series: "web", DestinationID: to, Status: status, ScheduleID: schedule}}
	}
	schedules := []Schedule{{Schedule: store.Schedule{ID: "s", DestinationID: "nas", CopyToID: "cloud"}}}
	for name, test := range map[string]struct {
		backups []Backup // newest first
		want    []string
	}{
		"all is well":          {[]Backup{row("nas", store.BackupSucceeded, "s"), row("cloud", store.BackupSucceeded, "s"), row("cloud", store.BackupFailed, "s")}, nil},
		"only one":             {[]Backup{row("nas", store.BackupSucceeded, "s"), row("cloud", store.BackupFailed, "s"), row("cloud", store.BackupSucceeded, "s")}, []string{"cloud"}},
		"both":                 {[]Backup{row("nas", store.BackupFailed, "s"), row("cloud", store.BackupFailed, "s")}, []string{"cloud", "nas"}},
		"the schedule left it": {[]Backup{row("nas", store.BackupSucceeded, "s"), row("usb", store.BackupFailed, "s")}, nil},
		"by hand, then right":  {[]Backup{row("nas", store.BackupSucceeded, ""), row("cloud", store.BackupFailed, "")}, nil},
	} {
		f := findings{found: map[string]AlertData{}, since: map[string]time.Time{}}
		judgeBackups(&f, facts{backups: test.backups, schedules: schedules}, view{})
		var got []string
		for _, a := range f.found {
			got = append(got, a.Destination)
		}
		slices.Sort(got)
		if !slices.Equal(got, test.want) {
			t.Errorf("%s: alerts for %v, want %v", name, got, test.want)
		}
	}
}
