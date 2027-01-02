package core

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// exporters plays the programs of the containers that hold a database.
type exporters struct {
	sync.Mutex
	failure error
	loaded  []string
}

func (n *node) exporters() *exporters {
	d := &exporters{}
	n.ctrs.OnStream(func(name string, command []string, in io.Reader, out io.Writer) error {
		d.Lock()
		defer d.Unlock()
		if len(command) > 3 { // an export, with its limit
			if d.failure != nil {
				return d.failure
			}
			_, err := io.WriteString(out, "the rows of "+name)
			return err
		}
		if strings.Contains(command[len(command)-1], "pg_restore") {
			data, err := io.ReadAll(in)
			d.loaded = append(d.loaded, name+" < "+string(data))
			return err
		}
		return nil
	})
	return d
}

func (d *exporters) fail(err error) {
	d.Lock()
	defer d.Unlock()
	d.failure = err
}

func (n *node) sets(name string, edit func(*instance.Spec)) {
	n.t.Helper()
	n.wait(n.Change(n.t.Context(), ChangeRequest{Name: name, Restart: true, Edit: func(s instance.Spec) (instance.Spec, error) {
		edit(&s)
		return s, nil
	}}))
}

func (n *node) database(name, image string) {
	n.t.Helper()
	n.wait(n.Create(n.t.Context(), CreateRequest{Name: name, Kind: instance.Container, Spec: instance.Spec{Image: image}}))
}

func TestDatabasesOfTheCatalogAreExported(t *testing.T) {
	n := newNode(t)
	n.exporters()
	n.project("shop")
	n.destinationAt("disk")
	n.install("data", "postgresql", InstallRequest{})
	n.install("cache", "valkey", InstallRequest{})
	if got := n.get("data-postgres"); got.Spec.BackupExport != "postgresql" || got.Exportable() != "" {
		t.Errorf("a new database: export = %q, exportable = %q", got.Spec.BackupExport, got.Exportable())
	}
	if got := n.get("cache-valkey"); got.Spec.BackupExport != "" || got.Exportable() != "" {
		t.Errorf("no database: export = %q, exportable = %q", got.Spec.BackupExport, got.Exportable())
	}
	b := n.backup("data-postgres")
	if b.Export == nil || b.Export.Database != "postgresql" || b.Export.Size == 0 || b.Export.Error != "" {
		t.Errorf("export = %+v", b.Export)
	}

	// One that an earlier version installed keeps its settings, and so does a refusal.
	for _, chosen := range []string{"", instance.NoExport} {
		n.sets("data-postgres", func(s *instance.Spec) { s.BackupExport = chosen })
		if _, err := n.Deploy(t.Context(), "data", "", false); err != nil {
			t.Fatal(err)
		}
		a, err := n.App(t.Context(), "data")
		if err != nil {
			t.Fatal(err)
		}
		n.settled("data", a.Latest.Number)
		want := map[string]string{"": "postgresql"}[chosen]
		if got := n.get("data-postgres"); got.Spec.BackupExport != chosen || string(got.Exportable()) != want {
			t.Errorf("after %q: export = %q, exportable = %q, want %q", chosen, got.Spec.BackupExport, got.Exportable(), want)
		}
	}
	if b := n.backup("data-postgres"); b.Export != nil {
		t.Errorf("a refused export was made: %+v", b.Export)
	}
}

func TestNothingToExportBeforeTheContainerExists(t *testing.T) {
	record := store.Instance{Kind: instance.Container, Spec: instance.Spec{Image: "postgres:18"}}
	for _, one := range []struct {
		actual instance.State
		doing  instance.Action
		want   agent.DatabaseEngine
	}{
		{instance.Absent, instance.Create, ""},
		{instance.Running, instance.Create, ""}, // its creation is not over
		{instance.Absent, "", ""},
		{instance.Unknown, "", ""},
		{instance.Running, "", "postgresql"},
		{instance.Stopped, "", "postgresql"},
	} {
		if got := merge(record, instance.Observed{Kind: record.Kind, State: one.actual}, one.doing).Exportable(); got != one.want {
			t.Errorf("%s, %q under way: exportable = %q, want %q", one.actual, one.doing, got, one.want)
		}
	}
}

func TestExportSettings(t *testing.T) {
	n := newNode(t)
	n.database("db", "postgres:18")
	for typed, want := range map[string]string{" postgres ": "postgresql", "mysql": "mariadb", "none": "none", "sqlite3 /data/app.db .dump": "sqlite3 /data/app.db .dump"} {
		n.sets("db", func(s *instance.Spec) { s.BackupExport = typed })
		if got := n.get("db").Spec.BackupExport; got != want {
			t.Errorf("%q is kept as %q", typed, got)
		}
	}
	for _, wrong := range []instance.Spec{{BackupExport: strings.Repeat("x", 4001)}, {BackupExport: "cat /a", BackupExportTimeout: 86401}, {BackupExport: "cat /a", BackupExportTimeout: -1}} {
		_, err := n.Change(t.Context(), ChangeRequest{Name: "db", Edit: func(s instance.Spec) (instance.Spec, error) {
			s.BackupExport, s.BackupExportTimeout = wrong.BackupExport, wrong.BackupExportTimeout
			return s, nil
		}})
		if instance.CodeOf(err) != instance.CodeInvalid {
			t.Errorf("%d characters, %d seconds: %v", len(wrong.BackupExport), wrong.BackupExportTimeout, err)
		}
	}
}

func TestLoadAnExport(t *testing.T) {
	n := newNode(t)
	d := n.exporters()
	n.destinationAt("nas")
	n.database("db", "postgres:17")
	n.sets("db", func(s *instance.Spec) { s.BackupExport = "postgresql" })
	n.ctrs.Write("db", "the files")
	b := n.backup("db")

	var out bytes.Buffer
	var file string
	if err := n.ReadExport(t.Context(), b.ID, func(_ Backup, name string) io.Writer { file = name; return &out }); err != nil {
		t.Fatal(err)
	}
	if out.String() != "the rows of db" || !strings.HasPrefix(file, "db-") || !strings.HasSuffix(file, ".dump") {
		t.Errorf("%s holds %q", file, out.String())
	}

	req := RestoreRequest{ID: b.ID, Export: true}
	plan, err := n.PlanRestoreBackup(t.Context(), req)
	if text := strings.Join(plan.Actions, "\n"); err != nil || !slices.Equal(plan.Interrupts, []string{"db"}) || !strings.Contains(text, "replace the database of db") || !strings.Contains(text, "save what it holds now") {
		t.Fatalf("plan = %+v %v", plan, err)
	}
	_, err = n.RestoreBackup(t.Context(), req)
	n.refuses(instance.CodeRestart, "", err)
	req.Restart = true
	n.wait(n.RestoreBackup(t.Context(), req))
	n.idle("db")
	if n.ctrs.Data("db") != "the files" || n.get("db").State != instance.Running {
		t.Error("the files were replaced too")
	}

	// A newer version takes it, and keeps its own settings.
	n.database("db18", "postgres:18")
	n.wait(n.RestoreBackup(t.Context(), RestoreRequest{ID: b.ID, Export: true, Into: "db18", Restart: true}))
	n.idle("db18")
	if got := n.get("db18").Spec.Image; got != "postgres:18" {
		t.Errorf("image = %s", got)
	}
	d.Lock()
	if want := []string{"db < the rows of db", "db18 < the rows of db"}; !slices.Equal(d.loaded, want) {
		t.Errorf("loaded = %q", d.loaded)
	}
	d.Unlock()
	if list := n.backups(); !slices.ContainsFunc(list, func(b Backup) bool { return b.Instance == "db18" && b.Reason == store.SafetyBackup }) {
		t.Errorf("nothing was saved first: %+v", list)
	}

	n.create("web")
	n.database("stopped", "postgres:18")
	n.act(instance.Stop, "stopped")
	n.database("kept", "postgres:18")
	n.sets("kept", func(s *instance.Spec) { s.Protected = true })
	for _, c := range []struct {
		req  RestoreRequest
		code instance.Code
		text string
	}{
		{RestoreRequest{Export: true, Into: "web"}, instance.CodeInvalid, "does not run one"},
		{RestoreRequest{Export: true, Into: "stopped"}, instance.CodeInvalid, "start it first"},
		{RestoreRequest{Export: true, Into: "kept", NoSafety: true}, instance.CodeProtected, ""},
		{RestoreRequest{Export: true, As: "new"}, instance.CodeInvalid, "an instance that exists"},
		{RestoreRequest{Into: "db18"}, instance.CodeInvalid, "only an export"},
	} {
		c.req.ID, c.req.Restart = b.ID, true
		_, err := n.RestoreBackup(t.Context(), c.req)
		n.refuses(c.code, c.text, err)
	}

	n.sets("db", func(s *instance.Spec) { s.BackupExport = "cat /rows" })
	_, err = n.RestoreBackup(t.Context(), RestoreRequest{ID: n.backup("db").ID, Export: true, Restart: true})
	n.refuses(instance.CodeInvalid, "Download it", err)
	n.sets("db", func(s *instance.Spec) { s.BackupExport = "" })
	plain := n.backup("db")
	_, err = n.RestoreBackup(t.Context(), RestoreRequest{ID: plain.ID, Export: true, Restart: true})
	n.refuses(instance.CodeInvalid, "no export", err)
	n.refuses(instance.CodeInvalid, "no export", n.ReadExport(t.Context(), plain.ID, nil))
}

// An older backup does not turn off the export that was chosen since.
func TestRestoreKeepsTheExportOfToday(t *testing.T) {
	n := newNode(t)
	n.exporters()
	n.destinationAt("nas")
	n.database("db", "postgres:17")
	b := n.backup("db")
	n.sets("db", func(s *instance.Spec) { s.BackupExport, s.BackupExportTimeout = "postgresql", 60 })
	n.wait(n.RestoreBackup(t.Context(), RestoreRequest{ID: b.ID, Restart: true}))
	if s := n.get("db").Spec; s.BackupExport != "postgresql" || s.BackupExportTimeout != 60 {
		t.Errorf("export = %q %d", s.BackupExport, s.BackupExportTimeout)
	}
}

func TestFailedExportOpensAnAlertUntilTheNext(t *testing.T) {
	n := newNode(t)
	d := n.exporters()
	n.destinationAt("nas")
	n.database("db", "postgres:17")
	n.sets("db", func(s *instance.Spec) { s.BackupExport = "postgresql" })
	open := func() bool {
		alerts, err := n.Alerts(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(alerts, func(a Alert) bool {
			return a.Kind == BackupAlert && a.Export && a.Instance == "db" && strings.Contains(a.Error, "no luck")
		})
	}
	d.fail(errors.New("no luck"))
	if b := n.backup("db"); b.Status != store.BackupSucceeded || b.Export == nil || b.Export.Error == "" || len(b.Warnings) == 0 {
		t.Fatalf("backup = %+v", b)
	}
	n.eventually("an alert opens", open)
	d.fail(nil)
	n.backup("db")
	n.eventually("the alert ends", func() bool { return !open() })

	d.fail(errors.New("no luck"))
	n.backup("db")
	n.eventually("it opens again", open)
	n.sets("db", func(s *instance.Spec) { s.BackupExport = instance.NoExport })
	n.eventually("nobody wants the export any more", func() bool { return !open() })
}
