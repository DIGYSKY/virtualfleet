package statefile

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/nodeupdate"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// write changes the database as a server would, and leaves what is not in the main file
// yet, as a server that is killed does.
func write(t *testing.T, dir, value string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(dir, Database)+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS t (v TEXT); DELETE FROM t; INSERT INTO t VALUES ('` + value + `')`); err != nil {
		t.Fatal(err)
	}
	wal, err := os.ReadFile(filepath.Join(dir, Database+"-wal"))
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(dir, Database))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{Database: before, Database + "-wal": wal} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func value(t *testing.T, path string) (out string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if err := db.QueryRow(`SELECT v FROM t`).Scan(&out); err != nil {
		t.Fatal(path, err)
	}
	return out
}

func follow(t *testing.T, dir string, a nodeupdate.Attempt, version string, want Followed) string {
	t.Helper()
	did, path, err := FollowUpdate(t.Context(), dir, &a, version)
	if err != nil || did != want {
		t.Fatalf("%s, %s: %q %v", a.Phase, version, did, err)
	}
	return path
}

func TestFollowUpdate(t *testing.T) {
	dir := t.TempDir()
	if did, _, err := FollowUpdate(t.Context(), dir, nil, "1.3.0"); did != Nothing || err != nil {
		t.Errorf("without any update: %q %v", did, err)
	}
	a := nodeupdate.Attempt{ID: "20260101T000000Z", From: "1.3.0", To: "1.3.1", Phase: nodeupdate.Installing}
	follow(t, dir, a, "1.3.1", Nothing) // no database yet
	write(t, dir, "old")
	follow(t, dir, a, "1.3.0", Nothing)
	copied := follow(t, dir, a, "1.3.1", Copied)
	if got := value(t, copied); got != "old" {
		t.Errorf("copy = %q", got)
	}
	if info, err := os.Stat(copied); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("%v %v", info, err)
	}
	write(t, dir, "new")
	follow(t, dir, a, "1.3.1", Nothing) // it starts again and again
	if got := value(t, copied); got != "old" {
		t.Errorf("copy = %q", got)
	}

	a.Phase = nodeupdate.Returning
	follow(t, dir, a, "1.3.1", Nothing) // the new version, until the old one is back
	write(t, dir, "new")
	follow(t, dir, a, "1.3.0", PutBack)
	if got := value(t, filepath.Join(dir, Database)); got != "old" {
		t.Errorf("database = %q", got)
	}
	if got := value(t, filepath.Join(dir, updatesDir, a.ID+undone+".db")); got != "new" {
		t.Errorf("what the new version wrote = %q", got)
	}
	write(t, dir, "later")
	for _, phase := range []nodeupdate.Phase{nodeupdate.Returning, nodeupdate.Returned, nodeupdate.Broken} {
		a.Phase = phase
		follow(t, dir, a, "1.3.0", Nothing)
	}
	if got := value(t, filepath.Join(dir, Database)); got != "later" {
		t.Errorf("database = %q", got)
	}
}

// Someone installs the old version again after an update that broke the node.
func TestPutBackAfterABrokenUpdate(t *testing.T) {
	for _, c := range []struct {
		ago  time.Duration
		did  Followed
		want string
	}{{time.Hour, PutBack, "old"}, {48 * time.Hour, Nothing, "new"}} {
		dir := t.TempDir()
		write(t, dir, "old")
		a := nodeupdate.Attempt{ID: "20260101T000000Z", From: "1.3.0", To: "1.3.1", Phase: nodeupdate.Installing}
		follow(t, dir, a, "1.3.1", Copied)
		write(t, dir, "new")
		a.Phase, a.Ended = nodeupdate.Broken, time.Now().Add(-c.ago)
		follow(t, dir, a, "1.3.0", c.did)
		if got := value(t, filepath.Join(dir, Database)); got != c.want {
			t.Errorf("%s later: database = %q", c.ago, got)
		}
	}
}

// The node may stop between two steps.
func TestPutBackGoesOn(t *testing.T) {
	a := nodeupdate.Attempt{ID: "20260101T000000Z", From: "1.3.0", To: "1.3.1", Phase: nodeupdate.Installing}
	for _, moved := range [][]string{{"-wal"}, {"-wal", ""}} {
		dir := t.TempDir()
		write(t, dir, "old")
		a.Phase = nodeupdate.Installing
		follow(t, dir, a, "1.3.1", Copied)
		write(t, dir, "new")
		for _, suffix := range moved {
			if err := os.Rename(filepath.Join(dir, Database+suffix), filepath.Join(dir, updatesDir, a.ID+undone+".db"+suffix)); err != nil {
				t.Fatal(err)
			}
		}
		a.Phase = nodeupdate.Returning
		follow(t, dir, a, "1.3.0", PutBack)
		if got := value(t, filepath.Join(dir, Database)); got != "old" {
			t.Errorf("%q: database = %q", moved, got)
		}
	}
}

func TestUpdateDoesNotTouchAnOpenDatabase(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "old")
	free, err := store.Lock(filepath.Join(dir, Database))
	if err != nil {
		t.Fatal(err)
	}
	defer free()
	a := nodeupdate.Attempt{ID: "20260101T000000Z", From: "1.3.0", To: "1.3.1", Phase: nodeupdate.Installing}
	if did, _, err := FollowUpdate(t.Context(), dir, &a, "1.3.1"); err == nil {
		t.Errorf("did %q", did)
	}
}

func TestCopiesOfTheLastUpdates(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "old")
	for _, day := range []string{"01", "02", "03", "04", "05"} {
		a := nodeupdate.Attempt{ID: "202601" + day + "T000000Z", From: "1.3.0", To: "1.3.1", Phase: nodeupdate.Installing}
		follow(t, dir, a, "1.3.1", Copied)
		if err := os.WriteFile(filepath.Join(dir, updatesDir, a.ID+undone+".db"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	files, err := os.ReadDir(filepath.Join(dir, updatesDir))
	if err != nil || len(files) != 2*copiesKept || files[0].Name() != "20260103T000000Z.db" {
		t.Errorf("%v %v", files, err)
	}
}
