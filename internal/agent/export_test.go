package agent

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// database plays the programs of the containers: what they export, and what they load.
type database struct {
	exported string
	broken   error // of an export
	refused  error // of a load, after everything was read
	loaded   []string
	users    string // what it answers about them
	silent   error
	asked    []string
	commands []string
}

func (d *database) run(name string, command []string, in io.Reader, out io.Writer) error {
	script := command[len(command)-1]
	d.commands = append(d.commands, script)
	switch {
	case strings.Contains(script, "VERBOSITY=terse") || strings.Contains(script, "@vf_main"): // about the users
		asked, err := io.ReadAll(in)
		d.asked = append(d.asked, string(asked))
		_, _ = io.WriteString(out, d.users)
		return errors.Join(err, d.silent)
	case len(command) > 3: // an export, with its limit
		if d.broken != nil {
			_, _ = io.WriteString(out, "half of")
			return d.broken
		}
		_, err := io.WriteString(out, d.exported)
		return err
	case strings.Contains(script, "pg_restore") || strings.Contains(script, "CREATE DATABASE"):
		data, err := io.ReadAll(in)
		if err != nil {
			return err
		}
		d.loaded = append(d.loaded, name+" "+string(data))
		return d.refused
	}
	return nil
}

func (s *scene) saveWith(t *testing.T, export string, running bool) (Archive, backup.Manifest) {
	t.Helper()
	a := s.archive()
	s.spec.BackupExport = export
	m, err := s.Backup(t.Context(), BackupOrder{ID: a.ID, Vault: a.Vault, Target: s.web, Spec: s.spec, Running: running, CreatedAt: time.Now()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return a, m
}

func TestExportIsKeptWithTheBackup(t *testing.T) {
	everywhere(t, func(t *testing.T, s *scene) {
		d := &database{exported: "all the pets", users: `{"database":"app"}`}
		s.engine.OnStream(d.run)
		for export, want := range map[string]string{"postgresql": "postgresql", "mariadb": "mariadb", "cat /pets": ""} {
			a, m := s.saveWith(t, export, true)
			if m.Export == nil || *m.Export != (backup.Exported{Database: want, Size: 12}) || len(m.Warnings) > 0 || !m.Has(backup.Volume) || m.Has(backup.Users) != (want != "") {
				t.Errorf("%s: %+v %v", export, m.Export, m.Warnings)
			}
			var out bytes.Buffer
			if err := s.ReadExport(t.Context(), a, &out); err != nil || out.String() != d.exported {
				t.Errorf("%s: %q %v", export, out.String(), err)
			}
			if err := s.VerifyArchive(t.Context(), a); err != nil {
				t.Error(err)
			}
			if export == "cat /pets" && d.commands[len(d.commands)-1] != export {
				t.Errorf("commands = %q", d.commands)
			}
		}
		// The rest is restored as before.
		a, _ := s.saveWith(t, "postgresql", true)
		s.engine.Write("web", "second")
		s.apply(t, s.order(a))
		s.check(t, "first", "web:1")
	})
}

func TestExportThatFailsIsSaid(t *testing.T) {
	for name, test := range map[string]struct {
		d       database
		running bool
		failure string
		warning string
	}{
		"a program that fails": {database{broken: errors.New("no such table")}, true, "no such table", "the export failed: no such table"},
		"nothing written":      {database{}, true, "the command wrote nothing", "the export failed"},
		"a stopped instance":   {database{exported: "pets"}, false, "", "there is no export: web was stopped"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newScene(t)
			s.engine.OnStream(test.d.run)
			a, m := s.saveWith(t, "mariadb", test.running)
			if !m.Has(backup.Volume) || m.Has(backup.Export) || len(m.Warnings) != 1 || !strings.Contains(m.Warnings[0], test.warning) {
				t.Errorf("parts = %+v, warnings = %q", m.Parts, m.Warnings)
			}
			if test.failure == "" && m.Export != nil || test.failure != "" && (m.Export == nil || m.Export.Error != test.failure || m.Export.Size != 0) {
				t.Errorf("export = %+v", m.Export)
			}
			if err := s.VerifyArchive(t.Context(), a); err != nil {
				t.Error(err)
			}
			if err := s.ReadExport(t.Context(), a, io.Discard); err == nil {
				t.Error("an export that does not exist was read")
			}
		})
	}
	s := newScene(t)
	if _, m := s.saveWith(t, instance.NoExport, true); m.Export != nil || len(m.Warnings) > 0 {
		t.Errorf("someone refused the export: %+v %q", m.Export, m.Warnings)
	}
}

// The data counts more than who uses it.
func TestExportWithoutItsUsers(t *testing.T) {
	for failure, warned := range map[string]bool{"ERROR:  out of memory": true, "ERROR 1142 (42000) at line 3: SELECT command denied to user": false} {
		s := newScene(t)
		s.engine.OnStream((&database{exported: "pets", silent: errors.New(failure)}).run)
		_, m := s.saveWith(t, "mariadb", true)
		if !m.Has(backup.Export) || m.Has(backup.Users) || m.Export.Error != "" || (m.Export.NoUsers != "") != warned || (len(m.Warnings) > 0) != warned {
			t.Errorf("%s: %+v %q", failure, m.Export, m.Warnings)
		}
	}
}

func TestUsersComeBackWithTheExport(t *testing.T) {
	s := newScene(t)
	d := &database{exported: "pets", users: `{"database":"app"}
{"name":"main","main":true}
{"name":"team","role":true,"roles":["virtualfleet_read"]}
{"name":"lea","verifier":"SCRAM-SHA-256$of-lea","roles":["team"],"rights":[{"kind":"table","on":"public.pets","privileges":["SELECT"]}]}`}
	s.engine.OnStream(d.run)
	a, _ := s.saveWith(t, "postgresql", true)
	d.users, d.asked = `{"database":"app"}`+"\n"+`{"name":"main","main":true}`, nil
	s.apply(t, s.load(a))
	said := strings.Join(d.asked, "\n")
	team, lea := strings.Index(said, `CREATE ROLE "team" NOLOGIN`), strings.Index(said, `CREATE ROLE "lea" LOGIN`)
	if team < 0 || lea < team || !strings.Contains(said, "PASSWORD 'SCRAM-SHA-256$of-lea'") || !strings.Contains(said, `GRANT "team" TO "lea"`) ||
		!strings.Contains(said, `GRANT SELECT ON TABLE public.pets TO "lea"`) || !strings.Contains(said, `GRANT virtualfleet_read TO "team"`) || strings.Contains(said, `ROLE "main"`) {
		t.Errorf("said = %s", said)
	}
}

func (s *scene) load(from Archive) Order {
	safety := s.archive()
	return Order{
		Action: instance.Recover, Export: true, Target: s.web, Spec: s.spec, Before: s.spec, Running: true, ID: uuid.NewV7().String(), Archive: &from, Safety: &safety,
	}
}

func TestLoadExport(t *testing.T) {
	everywhere(t, func(t *testing.T, s *scene) {
		d := &database{exported: "all the pets"}
		s.engine.OnStream(d.run)
		a, _ := s.saveWith(t, "postgresql", true)
		s.engine.Write("web", "second")
		o := s.load(a)
		s.apply(t, o)
		s.check(t, "second", "web:1") // its files are its own
		if len(d.loaded) != 1 || d.loaded[0] != "web all the pets" {
			t.Errorf("loaded = %q", d.loaded)
		}
		if m, err := s.ReadArchive(t.Context(), *o.Safety); err != nil || m.Consistency != backup.Crash || m.Export == nil {
			t.Errorf("safety = %+v %v", m, err)
		}
		s.spec.BackupExport = ""
		plain := s.save(t)
		if err := s.Apply(t.Context(), s.load(plain)); err == nil {
			t.Error("a backup without export was loaded")
		}
	})
}

func TestLoadThatFailsLosesNothing(t *testing.T) {
	for engine, want := range map[string]string{"postgresql": "nothing was replaced", "mariadb": "what was there has been put back"} {
		t.Run(engine, func(t *testing.T) {
			s := newScene(t)
			d := &database{exported: "all the pets", refused: errors.New("unknown version")}
			s.engine.OnStream(d.run)
			a, _ := s.saveWith(t, engine, true)
			s.engine.Write("web", "second")
			err := s.Apply(t.Context(), s.load(a))
			if err == nil || !strings.Contains(err.Error(), "unknown version") || !strings.Contains(err.Error(), want) {
				t.Errorf("Apply() = %v", err)
			}
			s.check(t, "second", "web:1")
		})
	}
}

func TestExportOf(t *testing.T) {
	named := map[string]string{"MYSQL_DATABASE": "app"}
	for name, test := range map[string]struct {
		spec instance.Spec
		want DatabaseEngine
	}{
		"postgres":               {instance.Spec{Image: "postgres:18-alpine"}, PostgreSQL},
		"mariadb with a name":    {instance.Spec{Image: "docker.io/library/mariadb:12", Env: named}, MariaDB},
		"mariadb with a secret":  {instance.Spec{Image: "mysql:8.4", EnvSecrets: map[string]string{"MARIADB_DATABASE": "x"}}, MariaDB},
		"mariadb without a name": {instance.Spec{Image: "mariadb:12"}, ""},
		"something else":         {instance.Spec{Image: "nginx", Env: named}, ""},
	} {
		if got := ExportOf(test.spec); got != test.want {
			t.Errorf("%s: %q", name, got)
		}
	}
}
