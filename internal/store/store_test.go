package store

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/vault"
)

var created = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

var secrets, _ = vault.New(make([]byte, vault.KeySize))

func unlock(bool) (*vault.Vault, error) { return secrets, nil }

func temporary(t *testing.T) (*SQLite, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state ?#%.db") // the name must not leak into the DSN
	s, err := Open(t.Context(), path, unlock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, path
}

func web(id string) Instance {
	return Instance{
		ID: id, Kind: instance.Container, Name: "web", Group: "default", Wanted: instance.Running, CreatedAt: created,
		Spec: instance.Spec{Image: "nginx", Memory: 1 << 30, Env: map[string]string{"A": "1"}},
	}
}

func op(id, instanceID string, action instance.Action) Operation {
	return Operation{ID: id, InstanceID: instanceID, Instance: "web", Kind: instance.Container, Action: action, Status: Pending, CreatedAt: created}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestInstanceLife(t *testing.T) {
	s, path := temporary(t)
	ctx := t.Context()
	must(t, s.Create(ctx, web("i1"), op("o1", "i1", instance.Create)))

	got, err := s.InstanceByName(ctx, "web")
	if err != nil || !reflect.DeepEqual(got, web("i1")) {
		t.Errorf("read back %+v %v", got, err)
	}
	if err := s.Create(ctx, web("i2"), op("o2", "i2", instance.Create)); !errors.Is(err, ErrNameTaken) {
		t.Errorf("second web: %v, want ErrNameTaken", err)
	}
	if _, err := s.Operation(ctx, "o2"); !errors.Is(err, ErrNotFound) {
		t.Errorf("the refused creation left an operation: %v", err)
	}
	if err := s.Begin(ctx, op("o3", "i1", instance.Stop), instance.Stopped); !errors.Is(err, ErrBusy) {
		t.Errorf("a second operation: %v, want ErrBusy", err)
	}
	if got, _ := s.InstanceByName(ctx, "web"); got.Wanted != instance.Running {
		t.Error("the refused operation changed the wanted state")
	}

	must(t, s.SetRunning(ctx, "o1"))
	must(t, s.Finish(ctx, "o1", "", false))
	timeout := 5 * time.Second
	stop := op("o3", "i1", instance.Stop)
	stop.Params.StopTimeout = &timeout
	must(t, s.Begin(ctx, stop, instance.Stopped))
	must(t, s.SetDrift(ctx, "i1", "renamed"))

	// Everything must survive a restart, including the open operation.
	must(t, s.Close())
	s, err = Open(ctx, path, unlock)
	must(t, err)
	defer func() { _ = s.Close() }()
	open, err := s.Open(ctx)
	if err != nil || len(open) != 1 || !reflect.DeepEqual(open[0], stop) {
		t.Errorf("open operations = %+v %v, want %+v", open, err, stop)
	}
	if got, _ := s.InstanceByName(ctx, "web"); got.Wanted != instance.Stopped || got.Drift != "renamed" {
		t.Errorf("instance = %+v", got)
	}

	must(t, s.Finish(ctx, "o3", "boom", false))
	history, err := s.Operations(ctx, "i1", 10)
	if ended, err := s.OpenSince(ctx, history[0].FinishedAt); err != nil || len(ended) == 0 || ended[len(ended)-1].ID != "o3" {
		t.Errorf("just ended = %+v %v", ended, err)
	}
	if ended, err := s.OpenSince(ctx, time.Now().Add(time.Hour)); err != nil || len(ended) != 0 {
		t.Errorf("ended later = %+v %v", ended, err)
	}
	if err != nil || len(history) != 2 || history[0].ID != "o3" || history[0].Error != "boom" || history[0].Status != Failed ||
		history[1].Status != Succeeded || history[1].FinishedAt.IsZero() {
		t.Errorf("history = %+v %v", history, err)
	}

	must(t, s.Begin(ctx, op("o4", "i1", instance.Delete), instance.Stopped))
	must(t, s.Finish(ctx, "o4", "", true))
	if _, err := s.InstanceByName(ctx, "web"); !errors.Is(err, ErrNotFound) {
		t.Errorf("after the deletion: %v", err)
	}
	if o, err := s.Operation(ctx, "o4"); err != nil || o.Status != Succeeded {
		t.Errorf("the deletion can no longer be followed: %+v %v", o, err)
	}
	if err := s.Begin(ctx, op("o5", "i1", instance.Start), instance.Running); !errors.Is(err, ErrNotFound) {
		t.Errorf("starting a deleted instance: %v", err)
	}
	must(t, s.Create(ctx, web("i2"), op("o6", "i2", instance.Create))) // the name is free again
	latest, err := s.LatestOperations(ctx, 2)
	if err != nil || len(latest) != 2 || latest[0].ID != "o6" || latest[1].ID != "o4" {
		t.Errorf("latest operations = %+v %v, want o6 then o4", latest, err)
	}
}

func TestWhatRunsInside(t *testing.T) {
	s, _ := temporary(t)
	ctx := t.Context()
	home := web("h")
	home.Kind, home.Name, home.Spec.Inside = instance.VM, "home", []instance.Kind{instance.Container}
	child := func(id, name, parent string) Instance {
		i := web(id)
		i.Name, i.ParentID = name, parent
		return i
	}
	must(t, s.Create(ctx, web("w"), op("o0", "w", instance.Create)))
	must(t, s.Create(ctx, home, op("o1", "h", instance.Create)))
	if err := s.Create(ctx, child("c", "home/web", "h"), op("o2", "c", instance.Create)); !errors.Is(err, ErrBusy) {
		t.Errorf("inside a VM that is being created: %v, want ErrBusy", err)
	}
	must(t, s.Finish(ctx, "o1", "", false))
	if err := s.Create(ctx, child("c", "home/web", "gone"), op("o2", "c", instance.Create)); !errors.Is(err, ErrNotFound) {
		t.Errorf("inside nothing: %v, want ErrNotFound", err)
	}
	must(t, s.Create(ctx, child("c", "home/web", "h"), op("o2", "c", instance.Create)))
	if err := s.Begin(ctx, op("o3", "h", instance.Stop), instance.Stopped); !errors.Is(err, ErrBusy) {
		t.Errorf("stopping the parent of an instance that is being created: %v, want ErrBusy", err)
	}
	must(t, s.Finish(ctx, "o2", "", false))
	must(t, s.Create(ctx, child("d", "home/db", "h"), op("o5", "d", instance.Create))) // its neighbour is free
	must(t, s.Begin(ctx, op("o6", "c", instance.Stop), instance.Stopped))
	must(t, s.Finish(ctx, "o5", "", false))
	must(t, s.Finish(ctx, "o6", "", false))

	m, err := s.Managed(ctx, "c")
	if err != nil || m.Name() != "web" || m.Parent().Name() != "home" || m.Parent().ID() != "h" {
		t.Errorf("the right to write inside is %+v %v", m, err)
	}
	if list, err := s.Parents(ctx); err != nil || len(list) != 1 || list[0].Target.ID() != "h" {
		t.Errorf("Parents() = %+v %v", list, err)
	}
	home.Name = "house"
	must(t, s.Update(ctx, home))
	if i, err := s.InstanceByName(ctx, "house/web"); err != nil || i.ID != "c" {
		t.Errorf("the child did not follow the name of its parent: %v", err)
	}
	must(t, s.Begin(ctx, op("o7", "h", instance.Delete), instance.Stopped))
	must(t, s.Finish(ctx, "o7", "", true))
	if list, err := s.Instances(ctx); err != nil || len(list) != 1 || list[0].ID != "w" {
		t.Errorf("left after the deletion: %+v %v", list, err)
	}
}

func TestManagedExistsOnlyForKnownInstances(t *testing.T) {
	s, _ := temporary(t)
	if m, err := s.Managed(t.Context(), "i1"); !errors.Is(err, ErrNotFound) || m.Check() == nil {
		t.Errorf("Managed() = %+v %v for an unknown instance", m, err)
	}
	must(t, s.Create(t.Context(), web("i1"), op("o1", "i1", instance.Create)))
	m, err := s.Managed(t.Context(), "i1")
	if err != nil || m.ID() != "i1" || m.Name() != "web" || m.Check() != nil {
		t.Errorf("Managed() = %+v %v", m, err)
	}
}

func TestHistoryIsBounded(t *testing.T) {
	s, _ := temporary(t)
	ctx := t.Context()
	must(t, s.Create(ctx, web("i1"), op("first", "i1", instance.Create)))
	must(t, s.Finish(ctx, "first", "", false))
	// Jump ahead instead of writing a thousand operations.
	_, err := s.db.ExecContext(ctx, `UPDATE sqlite_sequence SET seq = 5000 WHERE name = 'operations'`)
	must(t, err)
	must(t, s.Begin(ctx, op("last", "i1", instance.Stop), instance.Stopped))
	if _, err := s.Operation(ctx, "first"); !errors.Is(err, ErrNotFound) {
		t.Errorf("the old operation is still there: %v", err)
	}
	if _, err := s.Operation(ctx, "last"); err != nil {
		t.Error(err)
	}
}

func TestStateIsPrivateAndExclusive(t *testing.T) {
	_, path := temporary(t)
	info, err := os.Stat(path)
	must(t, err)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %o, want 600", info.Mode().Perm())
	}
	if _, err := Open(t.Context(), path, unlock); err == nil || !strings.Contains(err.Error(), "held by another") {
		t.Errorf("a second server opened the same state: %v", err)
	}
}

func copies(t *testing.T, path string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(path))
	must(t, err)
	var out []string
	for _, e := range entries {
		if strings.Contains(e.Name(), ".before-") {
			out = append(out, filepath.Join(filepath.Dir(path), e.Name()))
		}
	}
	return out
}

func TestMigrationsCopyTheDatabaseFirst(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "a.db")
	one := &fstest.MapFile{Data: []byte(`CREATE TABLE a (x TEXT) STRICT; INSERT INTO a VALUES ('precious');`)}
	two := &fstest.MapFile{Data: []byte(`DELETE FROM a;`)}
	bad := &fstest.MapFile{Data: []byte(`CREATE TABLE b (x TEXT) STRICT; nonsense;`)}
	run := func(files fstest.MapFS) error {
		s, err := open(ctx, path, files)
		if err == nil {
			err = s.Close()
		}
		return err
	}

	must(t, run(fstest.MapFS{"migrations/0001_a.sql": one}))
	if got := copies(t, path); len(got) != 0 {
		t.Errorf("an empty database was copied: %v", got)
	}
	must(t, run(fstest.MapFS{"migrations/0001_a.sql": one, "migrations/0002_b.sql": two}))
	got := copies(t, path)
	if len(got) != 1 {
		t.Fatalf("copies = %v, want one", got)
	}
	if info, err := os.Stat(got[0]); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the copy is not private: %v %v", info.Mode(), err)
	}
	db, err := sql.Open("sqlite", got[0])
	must(t, err)
	defer func() { _ = db.Close() }()
	var value string
	if err := db.QueryRowContext(ctx, `SELECT x FROM a`).Scan(&value); err != nil || value != "precious" {
		t.Errorf("the copy holds %q %v", value, err)
	}

	// A failed migration must leave the schema as it was.
	three := fstest.MapFS{"migrations/0001_a.sql": one, "migrations/0002_b.sql": two, "migrations/0003_c.sql": bad}
	if err := run(three); err == nil {
		t.Error("a broken migration succeeded")
	}
	three["migrations/0003_c.sql"] = &fstest.MapFile{Data: []byte(`CREATE TABLE b (x TEXT) STRICT;`)}
	must(t, run(three))

	if err := run(fstest.MapFS{"migrations/0001_a.sql": one}); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Errorf("an older VirtualFleet opened the database: %v", err)
	}
	three["migrations/0001_a.sql"] = &fstest.MapFile{Data: []byte(`CREATE TABLE a (y TEXT) STRICT;`)}
	if err := run(three); err == nil || !strings.Contains(err.Error(), "changed after") {
		t.Errorf("a modified migration was accepted: %v", err)
	}
}

// A migration that shipped must never change. Add its checksum here with it.
func TestShippedMigrationsNeverChange(t *testing.T) {
	shipped := []string{
		"7c3d9763b9457f71449f4e7ad1a17cde95db44f85921f3158d5881957f10fe35",
		"1d0211e9d3f9026f199d8091260dd3f5a62fe6069b6bbcc961990629f481bccd",
		"1d500ac1d6fdc78130794601a6f55b17fbf859abfca6880378cdb69efe8341d5",
		"a34e770747268b5ca425bec68870df54c8b11ae1e5d7fcbfdf82a7b671644d3e",
		"c45378eca939dd4d8a6e83cf3dcddd422fd07ad89f10e1fcff3961fcea005296",
		"8fee17e1ed1e7585e859038ddc8ba1756725a6e88cf1241a8006375bab49aa36",
		"4297ff687ddebb7ec2468736f7e5edbe0c69aac2b902d1a58b6ed93e9f44b5ad",
		"06c526cc8a7e3a3c61ec362006a93b57b79942c42bc3c05f611828688974534b",
		"64af8ab7bdb0a5f3c4183a0a515c1413a9f2fe6949c2c3a36eb7578a321d3a0f",
		"2ff8db650932fffda7e13ad9ced37d12ba2ba79e7d66176117a103813431db96",
		"dfc56118af0251b98e3f923557ef3a76c74e44ab0750f769eb8744293346d3e2",
		"058b0bd6fcdb0a5bad975b651ad2a7ba8dea9ccd5dd8fdea69c2259093762771",
		"cc8022f4fb5109745ca156769c28a274258e4c85602f13cb03023a2268488023",
		"8926f0fd3fb2779d66a989e4458b93d1b7fe54c2e53e5d47ee71afdd8d6a1f64",
		"294ecaf79a7c938e981552d075064dea2da47e9ac52eca1341ffba3395625622",
		"d3c2589d9eb5a32e06a5ac7ff8df48bd30f9d173d67652db8b268b3fdd5ae08f",
		"b95c27f1c8d5ca9d780e7cd9182c4d56f3fb1ea95fe2aca7a2b12c147f34cdea",
		"f316f77f76111e8460459144f44e584adde0219c3f7e161deb5d0e59563671d2",
		"51f0c15b22798b92e6e223985f65909be1292f6825fd142b0dc4a9c0925c5533",
		"a1aec3dabfb85c2a8a845e4e690996b7b9ea66bafa7efc0d8fe4c13f7fc602ec",
		"1c41e553656112b122a922632da26ceb4d653ad12cc63a93e841e4b23c3bbfd1",
		"58e5fac6ba6d8b893187300581e98e5453a75b211e9c2feb1e3037b08dbba28a",
		"ba9e2814e54158570c84bcf9fa0739480cfd8525b7543342f5e978d875d11537",
		"f2e653afb7793a0c01e146129819f9cef9280ab4764cce06867588ad1020b2c4",
		"d41fe6f13a520022538482246bae4787eb9943278d7f9767fe8a8f55d9ab408b",
		"72547a53fade72574ad2859c5dce9b3f732a8216ddf150d1b8d3eb1c43cf9f45",
		"ac140d85f3259f6b4b75bc88dc93eb43e237125c616d1e74e2690c138100ab2b",
		"42788586460da3f8872e4919e08a02f290aa5be8ee2fb34dc24a81acab5b08c9",
		"774cb55ec81639b5bdc094f439dea9377242ed62cad831e6d75e80cc386a85cb",
	}
	migrations, err := load(embedded)
	must(t, err)
	if len(migrations) != len(shipped) {
		t.Fatalf("%d migrations, %d checksums", len(migrations), len(shipped))
	}
	for i, m := range migrations {
		if m.checksum != shipped[i] {
			t.Errorf("%s has checksum %s, want %s", m.name, m.checksum, shipped[i])
		}
	}
}

func TestFailedOperations(t *testing.T) {
	s, _ := temporary(t)
	ctx := t.Context()
	begin := time.Now().Add(-time.Second)
	failed := func(want ...string) {
		t.Helper()
		list, err := s.FailedOperations(ctx, begin)
		must(t, err)
		var got []string
		for _, o := range list {
			got = append(got, o.ID)
		}
		if !slices.Equal(got, want) {
			t.Errorf("failed = %v, want %v", got, want)
		}
	}
	must(t, s.Create(ctx, web("i1"), op("o1", "i1", instance.Create)))
	failed()
	must(t, s.Finish(ctx, "o1", "no such image", true)) // the instance is gone
	failed("o1")
	must(t, s.Create(ctx, web("i2"), op("o2", "i2", instance.Create)))
	failed("o1") // the next try is not over
	must(t, s.Finish(ctx, "o2", "", false))
	failed()
	if list, err := s.FailedOperations(ctx, time.Now().Add(time.Hour)); err != nil || len(list) != 0 {
		t.Errorf("too old: %v %v", list, err)
	}
}

func TestBuildCache(t *testing.T) {
	ctx := t.Context()
	s, _ := temporary(t)
	must(t, s.PutProject(ctx, Project{ID: "p", Name: "shop", CreatedAt: created}))
	for _, id := range []string{"a", "b"} {
		must(t, s.PutApp(ctx, App{ID: id, ProjectID: "p", Name: "app-" + id, CreatedAt: created}))
	}
	build := func(app string, at time.Time, all []string, steps ...instance.CacheStep) {
		t.Helper()
		for i := range steps {
			steps[i].UsedAt = at
		}
		if err := s.KeepBuildCache(ctx, "", app, instance.BuildCache{Used: steps, All: all}); err != nil {
			t.Fatal(err)
		}
	}
	useless := func(want string) {
		t.Helper()
		all, err := s.UselessBuildCache(ctx)
		var got []string
		for _, step := range all[""] {
			got = append(got, step.ID+"@"+step.UsedAt.Sub(created).String())
		}
		if err != nil || strings.Join(got, " ") != want {
			t.Errorf("useless = %v %v, want %s", got, err, want)
		}
	}
	known := func(want int) {
		t.Helper()
		if all, err := s.BuildCache(ctx); err != nil || len(all[""]) != want {
			t.Errorf("cache = %v %v, want %d steps", all, err, want)
		}
	}
	later := created.Add(time.Hour)
	all := []string{"theirs", "base", "a1", "b1", "gone"}
	step := func(id string, isNew bool) instance.CacheStep { return instance.CacheStep{ID: id, New: isNew} }
	build("a", created, all, step("theirs", false), step("base", true), step("a1", true), step("gone", true))
	build("b", later, all[:4], step("base", false), step("b1", true), step("theirs", false))
	build("b", later, nil) // an engine that did not say must not erase anything
	useless("")
	known(3)
	if err := s.DeleteApp(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	useless("a1@0s")
	known(3)
	if err := s.ForgetBuildCache(ctx, "", nil); err != nil {
		t.Fatal(err)
	}
	useless("")
	if err := s.DeleteApp(ctx, "b"); err != nil {
		t.Fatal(err)
	}
	useless("b1@1h0m0s base@1h0m0s")
	if err := s.ForgetBuildCache(ctx, "", []string{"base"}); err != nil {
		t.Fatal(err)
	}
	useless("base@1h0m0s")
}
