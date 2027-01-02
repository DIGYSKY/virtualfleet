//go:build integration

package agent

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// server is a database of an official image, with what people do with it.
type server struct {
	t      *testing.T
	id     string
	engine DatabaseEngine
	ask    asking
}

func startDatabase(t *testing.T, image string, engine DatabaseEngine, env ...string) *server {
	t.Helper()
	args := []string{"run", "-d", "--rm"}
	for _, e := range env {
		args = append(args, "-e", e)
	}
	out, err := exec.Command("docker", append(args, image)...).Output()
	if err != nil {
		t.Fatal(err)
	}
	s := &server{t: t, id: strings.TrimSpace(string(out)), engine: engine}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-fv", s.id).Run() })
	s.ask = func(_ context.Context, sql string) (string, error) {
		out, err := s.run(databases[engine].ask, sql)
		if err != nil {
			err = plainly(err)
		}
		return out, err
	}
	if _, err := s.run(databases[engine].wait, ""); err != nil {
		t.Fatal(err)
	}
	return s
}

func (s *server) run(script, in string) (string, error) {
	cmd := exec.Command("docker", "exec", "-i", s.id, "sh", "-c", script)
	var out, failure bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(in), &out, &failure
	if err := cmd.Run(); err != nil {
		return out.String(), errors.New(failure.String())
	}
	return out.String(), nil
}

// as connects over the network of the container, where a password is needed.
func (s *server) as(user, password, sql string) (string, error) {
	script := `PGPASSWORD=` + password + ` exec psql -XAtq -v ON_ERROR_STOP=1 -h $(hostname -i) -U ` + user + ` my_app`
	if s.engine == MariaDB {
		script = `MYSQL_PWD=` + password + ` exec mariadb -N -B -h $(hostname -i) -u ` + user + ` my_app`
	}
	out, err := s.run(script, sql)
	return strings.TrimSpace(out), err
}

func (s *server) can(user, password, sql string) {
	s.t.Helper()
	if _, err := s.as(user, password, sql); err != nil {
		s.t.Errorf("%s cannot run %s: %v", user, sql, err)
	}
}

func (s *server) cannot(user, password, sql string) {
	s.t.Helper()
	if out, err := s.as(user, password, sql); err == nil {
		s.t.Errorf("%s can run %s: %s", user, sql, out)
	}
}

func (s *server) must(c DatabaseUserChange) {
	s.t.Helper()
	if err := s.ask.change(s.t.Context(), s.engine, c); err != nil {
		s.t.Fatalf("%+v: %v", c, err)
	}
}

func (s *server) users() DatabaseUsers {
	s.t.Helper()
	out, err := s.ask.users(s.t.Context(), s.engine)
	if err != nil {
		s.t.Fatal(err)
	}
	return out
}

func (s *server) user(name string) DatabaseUser {
	s.t.Helper()
	u, there := s.users().Find(name)
	if !there {
		s.t.Fatalf("no user %q", name)
	}
	return u
}

func newUser(name, password string, profile DatabaseProfile, roles ...string) DatabaseUserChange {
	return DatabaseUserChange{Name: name, Create: true, Password: password, Profile: &profile, Roles: &roles}
}

func databaseServers(t *testing.T, each func(t *testing.T, start func() *server)) {
	for image, engine := range map[string]DatabaseEngine{
		"postgres:18.7-trixie": PostgreSQL, "postgres:19.0-trixie": PostgreSQL, "mariadb:12.3.4-noble": MariaDB, "mariadb:11.8.10-noble": MariaDB,
	} {
		t.Run(image, func(t *testing.T) {
			t.Parallel()
			each(t, func() *server {
				if engine == MariaDB {
					return startDatabase(t, image, engine, "MARIADB_DATABASE=my_app", "MARIADB_USER=main", "MARIADB_PASSWORD=main", "MARIADB_ROOT_PASSWORD=x")
				}
				return startDatabase(t, image, engine, "POSTGRES_DB=my_app", "POSTGRES_USER=main", "POSTGRES_PASSWORD=main")
			})
		})
	}
}

func TestDatabaseUsersOnRealDocker(t *testing.T) {
	databaseServers(t, func(t *testing.T, start func() *server) {
		s := start()
		s.can("main", "main", "CREATE TABLE pets (id int primary key, name varchar(20)); INSERT INTO pets VALUES (1, 'Rex');")
		if u := s.user("main"); !u.Main || u.Profile != OwnerProfile {
			t.Errorf("main = %+v", u)
		}
		s.must(newUser("reader", "r1", ReadProfile))
		s.must(newUser("writer", "w1", WriteProfile))
		s.must(newUser("boss", "b1", OwnerProfile))
		s.must(newUser("nobody_yet", "n1", NoProfile))
		for name, want := range map[string]DatabaseProfile{"reader": ReadProfile, "writer": WriteProfile, "boss": OwnerProfile, "nobody_yet": NoProfile} {
			if u := s.user(name); u.Profile != want || u.Main || u.System || u.Role || u.Disabled || len(u.Rights) > 0 {
				t.Errorf("%s = %+v", name, u)
			}
		}
		// The same for what is there, for what the apps make later, and for what an owner makes.
		s.can("main", "main", "CREATE TABLE later (id int primary key, name varchar(20));")
		s.can("boss", "b1", "CREATE TABLE theirs (id int primary key, name varchar(20));")
		for _, table := range []string{"pets", "later", "theirs"} {
			s.can("reader", "r1", "SELECT * FROM "+table)
			s.cannot("reader", "r1", "INSERT INTO "+table+" VALUES (7, 'no')")
			s.can("writer", "w1", "INSERT INTO "+table+" VALUES (8, 'yes'); UPDATE "+table+" SET name = 'x' WHERE id = 8; DELETE FROM "+table+" WHERE id = 8")
			s.cannot("writer", "w1", "ALTER TABLE "+table+" ADD COLUMN no int")
			s.cannot("writer", "w1", "DROP TABLE "+table)
			s.can("boss", "b1", "ALTER TABLE "+table+" ADD COLUMN born int")
			s.cannot("nobody_yet", "n1", "SELECT * FROM "+table)
		}
		s.cannot("writer", "w1", "CREATE TABLE no (a int)")
		s.can("main", "main", "ALTER TABLE theirs ADD COLUMN again int; DROP TABLE theirs")
		s.cannot("boss", "b1", "CREATE USER another")

		// A role gives what it has to those who have it.
		profile := ReadProfile
		s.must(DatabaseUserChange{Name: "team", Create: true, Role: true, Profile: &profile})
		s.must(DatabaseUserChange{Name: "nobody_yet", Roles: &[]string{"team"}})
		if u := s.user("nobody_yet"); !slices.Equal(u.Roles, []string{"team"}) || u.Profile != NoProfile {
			t.Errorf("with a role: %+v", u)
		}
		if u := s.user("team"); !u.Role || u.Profile != ReadProfile {
			t.Errorf("the role: %+v", u)
		}
		s.can("nobody_yet", "n1", "SELECT * FROM pets")
		profile = WriteProfile
		s.must(DatabaseUserChange{Name: "team", Profile: &profile})
		s.can("nobody_yet", "n1", "INSERT INTO pets (id, name) VALUES (9, 'Tom')")
		s.must(DatabaseUserChange{Name: "nobody_yet", Roles: &[]string{}})
		s.cannot("nobody_yet", "n1", "SELECT * FROM pets")

		// From one profile to another.
		profile = ReadProfile
		s.must(DatabaseUserChange{Name: "writer", Profile: &profile})
		s.cannot("writer", "w1", "DELETE FROM pets")
		profile = NoProfile
		s.must(DatabaseUserChange{Name: "writer", Profile: &profile})
		s.cannot("writer", "w1", "SELECT * FROM pets")

		s.must(DatabaseUserChange{Name: "reader", Password: "r2"})
		s.cannot("reader", "r1", "SELECT 1")
		s.can("reader", "r2", "SELECT * FROM pets")
		s.must(DatabaseUserChange{Name: "reader", Disabled: new(true)})
		if u := s.user("reader"); !u.Disabled || u.Role {
			t.Errorf("disabled = %+v", u)
		}
		s.cannot("reader", "r2", "SELECT 1")
		s.must(DatabaseUserChange{Name: "reader", Disabled: new(false)})
		s.can("reader", "r2", "SELECT * FROM pets")

		for _, c := range []DatabaseUserChange{
			{Name: "main", Password: "x"}, {Name: "main", Delete: true}, {Name: "ghost", Delete: true}, newUser("boss", "x", ReadProfile), newUser("team", "x", ReadProfile),
		} {
			if err := s.ask.change(t.Context(), s.engine, c); err == nil {
				t.Errorf("%+v was accepted", c)
			}
		}
		s.must(DatabaseUserChange{Name: "reader", Delete: true})
		s.must(DatabaseUserChange{Name: "team", Delete: true})
		s.cannot("reader", "r2", "SELECT 1")
		s.can("boss", "b1", "DROP TABLE later")
	})
}

// The names and the passwords stay out of the log of the server.
func TestDatabaseUsersStayOutOfTheLog(t *testing.T) {
	databaseServers(t, func(t *testing.T, start func() *server) {
		s := start()
		if s.engine == PostgreSQL {
			s.can("main", "main", "ALTER SYSTEM SET log_statement = 'all'; SELECT pg_reload_conf()")
		}
		s.must(newUser("discreet", "hush", ReadProfile))
		if _, err := s.ask(t.Context(), dialectQuiet(s.engine)+map[DatabaseEngine]string{PostgreSQL: "CREATE ROLE discreet;", MariaDB: "CREATE USER discreet;"}[s.engine]); err == nil {
			t.Error("the same name was taken twice")
		} else if strings.Contains(err.Error(), "CREATE ROLE discreet") || strings.Contains(err.Error(), "CREATE USER discreet") {
			t.Errorf("the error repeats the command: %v", err)
		}
		out, err := exec.Command("docker", "logs", s.id).CombinedOutput()
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(out), "discreet") || strings.Contains(string(out), "SCRAM") {
			t.Errorf("the log has it:\n%s", out)
		}
	})
}

func dialectQuiet(engine DatabaseEngine) string {
	if engine == MariaDB {
		return mariadbQuiet
	}
	return postgresQuiet
}

func TestDatabaseUsersComeBackOnRealDocker(t *testing.T) {
	databaseServers(t, func(t *testing.T, start func() *server) {
		s := start()
		s.can("main", "main", "CREATE TABLE pets (id int primary key, name varchar(20)); INSERT INTO pets VALUES (1, 'Rex'); CREATE TABLE other (id int)")
		s.must(DatabaseUserChange{Name: "team", Create: true, Role: true, Profile: new(ReadProfile)})
		s.must(newUser("reader", "r1", NoProfile, "team"))
		s.must(newUser("boss", "b1", OwnerProfile))
		s.must(newUser("off", "o1", WriteProfile))
		s.must(newUser("by_hand", "h1", NoProfile))
		s.must(DatabaseUserChange{Name: "off", Disabled: new(true)})
		if _, err := s.ask(t.Context(), "GRANT SELECT ON pets TO by_hand;"); err != nil {
			t.Fatal(err)
		}
		if u := s.user("by_hand"); len(u.Rights) != 1 || u.Rights[0].Kind != TableRight || !slices.Equal(u.Rights[0].Privileges, []string{"SELECT"}) {
			t.Errorf("by hand = %+v", u)
		}
		kept := s.users()
		data, err := s.run(databases[s.engine].export, "")
		if err != nil {
			t.Fatal(err)
		}
		check := func(s *server) {
			t.Helper()
			if _, err := s.run(databases[s.engine].restore, data); err != nil {
				t.Fatal(err)
			}
			if err := s.ask.settle(t.Context(), s.engine); err != nil {
				t.Fatal(err)
			}
			if err := s.ask.bringBack(t.Context(), kept); err != nil {
				t.Fatal(err)
			}
			s.can("reader", "r1", "SELECT * FROM pets")
			s.cannot("reader", "r1", "DELETE FROM pets")
			s.can("boss", "b1", "ALTER TABLE pets ADD COLUMN born int; CREATE TABLE more (a int)")
			s.can("reader", "r1", "SELECT * FROM more")
			s.can("by_hand", "h1", "SELECT * FROM pets")
			s.cannot("by_hand", "h1", "SELECT * FROM other")
			s.cannot("off", "o1", "SELECT 1")
			if u := s.user("off"); !u.Disabled || u.Profile != WriteProfile {
				t.Errorf("off = %+v", u)
			}
		}
		check(s) // over itself
		check(start())
	})
}

// What only PostgreSQL has: the objects belong to someone.
func TestOwnersOfPostgreSQLOnRealDocker(t *testing.T) {
	s := startDatabase(t, "postgres:18.7-trixie", PostgreSQL, "POSTGRES_DB=my_app", "POSTGRES_USER=main", "POSTGRES_PASSWORD=main")
	s.can("main", "main", `CREATE EXTENSION hstore; CREATE SCHEMA "My shop"; CREATE TABLE "My shop"."Pets" (id serial, kind int); CREATE TYPE mood AS ENUM ('sad');
		CREATE VIEW seen AS SELECT * FROM "My shop"."Pets"; CREATE FUNCTION two() RETURNS int LANGUAGE sql AS 'SELECT 2';
		CREATE FUNCTION root() RETURNS text LANGUAGE sql SECURITY DEFINER AS 'SELECT current_user::text'; CREATE ROLE by_hand LOGIN PASSWORD 'h'; GRANT CREATE ON SCHEMA public TO by_hand`)
	s.can("by_hand", "h", "CREATE TABLE mine (a int)")
	s.must(newUser("reader", "r", ReadProfile))
	s.can("reader", "r", `SELECT * FROM "My shop"."Pets"; SELECT * FROM seen; SELECT * FROM mine`)
	owner := func(table string) string {
		out, err := s.as("main", "main", "SELECT relowner::regrole FROM pg_class WHERE oid = '"+table+"'::regclass")
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := owner(`"My shop"."Pets"`); got != "main" { // nobody needs it yet
		t.Errorf("the owner is %s", got)
	}
	s.must(newUser("boss", "b", OwnerProfile))
	s.must(newUser("second", "s", OwnerProfile))
	if got := owner(`"My shop"."Pets"`) + " " + owner("seen") + " " + owner("mine"); got != "virtualfleet_owner virtualfleet_owner by_hand" {
		t.Errorf("the owners are %s", got)
	}
	s.can("boss", "b", `ALTER TYPE mood ADD VALUE 'glad'; ALTER TABLE "My shop"."Pets" ADD COLUMN extra serial; CREATE OR REPLACE FUNCTION two() RETURNS int LANGUAGE sql AS 'SELECT 3';
		CREATE TABLE made AS SELECT 1 AS a; SELECT 1 AS a INTO made_too; CREATE SCHEMA theirs CREATE TABLE deep (a int); CREATE FUNCTION four() RETURNS int LANGUAGE sql AS 'SELECT 4'; CREATE TYPE size AS ENUM ('s')`)
	s.can("second", "s", `DROP TABLE made, made_too; DROP TYPE size; DROP FUNCTION four(); ALTER TABLE theirs.deep ADD COLUMN b serial; CREATE TABLE theirs.more (a int)`)
	s.can("reader", "r", "SELECT * FROM theirs.deep; SELECT * FROM theirs.more")
	s.must(newUser("writer", "w", WriteProfile))
	s.can("writer", "w", `INSERT INTO "My shop"."Pets" (kind) VALUES (1); INSERT INTO theirs.deep (a) VALUES (1)`)
	// An owner is not an administrator of the server.
	s.cannot("boss", "b", "CREATE OR REPLACE FUNCTION root() RETURNS text LANGUAGE sql SECURITY DEFINER AS 'SELECT 1::text'")
	s.cannot("boss", "b", "SELECT rolpassword FROM pg_authid")
	s.cannot("boss", "b", "SET ROLE main")
	s.cannot("boss", "b", "DROP EVENT TRIGGER virtualfleet_follow")
	s.cannot("boss", "b", "CREATE OR REPLACE FUNCTION virtualfleet.follow() RETURNS event_trigger LANGUAGE plpgsql AS 'BEGIN END'")

	if u := s.user("by_hand"); u.Owns != 1 || len(u.Rights) != 1 || u.Rights[0].Kind != SchemaRight {
		t.Errorf("by hand = %+v", u)
	}
	if err := s.ask.change(t.Context(), PostgreSQL, DatabaseUserChange{Name: "by_hand", Delete: true}); err == nil {
		t.Error("a user who owns a table was deleted, with the table")
	}
	s.can("by_hand", "h", "SELECT * FROM mine")
	s.must(DatabaseUserChange{Name: "by_hand", Delete: true, GiveTo: "boss"})
	if got := owner("mine"); got != "boss" {
		t.Errorf("the table is now of %s", got)
	}
	awkward := `it's "odd"; DROP`
	s.can("main", "main", `CREATE ROLE "it's ""odd""; DROP" LOGIN`)
	s.must(DatabaseUserChange{Name: awkward, Profile: new(ReadProfile)})
	s.must(DatabaseUserChange{Name: awkward, Disabled: new(true)})
	if u := s.user(awkward); u.Role || !u.Disabled || u.Profile != ReadProfile {
		t.Errorf("awkward = %+v", u)
	}
	s.must(DatabaseUserChange{Name: awkward, Delete: true})

	// Another server, without the profiles, goes on with a copy.
	data, err := s.run(databases[PostgreSQL].dump, "")
	if err != nil {
		t.Fatal(err)
	}
	other := startDatabase(t, "postgres:19.0-trixie", PostgreSQL, "POSTGRES_DB=my_app", "POSTGRES_USER=main", "POSTGRES_PASSWORD=main")
	for _, script := range []string{databases[PostgreSQL].empty, databases[PostgreSQL].load} {
		if _, err := other.run(script, data); err != nil {
			t.Fatal(err)
		}
	}
	other.can("main", "main", "CREATE TABLE fine (a int)")
	if err := other.ask.settle(t.Context(), PostgreSQL); err != nil {
		t.Error(err)
	}
}

// What MariaDB keeps of who wrote it stops working without them.
func TestDefinersOfMariaDBOnRealDocker(t *testing.T) {
	s := startDatabase(t, "mariadb:12.3.4-noble", MariaDB, "MARIADB_DATABASE=my_app", "MARIADB_USER=main", "MARIADB_PASSWORD=main", "MARIADB_ROOT_PASSWORD=x")
	s.must(newUser("boss", "b", OwnerProfile))
	s.can("boss", "b", "CREATE TABLE pets (a int); CREATE VIEW seen AS SELECT * FROM pets")
	if u := s.user("boss"); u.Owns != 1 {
		t.Errorf("boss = %+v", u)
	}
	if u := s.user("root"); !u.System {
		t.Errorf("root = %+v", u)
	}
	if _, err := s.ask(t.Context(), "CREATE USER lea@localhost IDENTIFIED BY 'x'; GRANT SELECT ON my_app.* TO lea@localhost;"); err != nil {
		t.Fatal(err)
	}
	if u := s.user("lea@localhost"); u.Profile != ReadProfile {
		t.Errorf("lea = %+v", u)
	}
	s.must(DatabaseUserChange{Name: "lea@localhost", Profile: new(WriteProfile)})
	s.must(DatabaseUserChange{Name: "lea@localhost", Profile: new(NoProfile)})
	s.must(DatabaseUserChange{Name: "lea@localhost", Delete: true})
	var refused *instance.Error
	if err := s.ask.change(t.Context(), MariaDB, DatabaseUserChange{Name: "root", Delete: true}); !errors.As(err, &refused) || refused.Code != instance.CodeProtected {
		t.Errorf("root: %v", err)
	}
}
