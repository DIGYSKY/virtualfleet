package agent

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // what MariaDB stores
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// The users of a database (ADR-0072). The database itself is what knows them: VirtualFleet
// keeps no list of its own. Every name goes through the standard input of a program of the
// container, and a password never leaves the node: the database gets what it stores of it.

const usersLimit = 30 * time.Second

// DatabaseProfile is what a user may do with the whole database, now and later.
type DatabaseProfile string

// The profiles. Without one, a user only has what someone gave them by hand.
const (
	NoProfile    DatabaseProfile = ""
	ReadProfile  DatabaseProfile = "read"
	WriteProfile DatabaseProfile = "write"
	OwnerProfile DatabaseProfile = "owner"
)

// DatabaseUsers is what a database knows of those who use it.
type DatabaseUsers struct {
	Engine   DatabaseEngine `json:"engine"`
	Database string         `json:"database"`
	Users    []DatabaseUser `json:"users"`
}

// Find gives the user, or the role, of this name.
func (u DatabaseUsers) Find(name string) (DatabaseUser, bool) {
	i := slices.IndexFunc(u.Users, func(o DatabaseUser) bool { return o.Name == name })
	if i < 0 {
		return DatabaseUser{}, false
	}
	return u.Users[i], true
}

// DatabaseUser is someone who connects to a database, or a role that gathers some.
type DatabaseUser struct {
	Name     string          `json:"name"` // with its host when MariaDB restricts it, as in lea@localhost
	Role     bool            `json:"role,omitempty"`
	Main     bool            `json:"main,omitempty"`   // the one of the apps, which the database was made with
	System   bool            `json:"system,omitempty"` // of the database itself
	Disabled bool            `json:"disabled,omitempty"`
	Profile  DatabaseProfile `json:"profile,omitempty"`
	Roles    []string        `json:"roles,omitempty"`
	Rights   []DatabaseRight `json:"rights,omitempty"` // given by hand, besides its profile and its roles
	Owns     int             `json:"owns,omitempty"`   // the objects of the database that are its own
	// Elsewhere counts those of the other databases of the same server.
	Elsewhere int `json:"elsewhere,omitempty"`

	// Verifier is what the database keeps of the password. Only a backup has it.
	Verifier string `json:"verifier,omitempty"`
}

// Protected says that the user must stay as it is.
func (u DatabaseUser) Protected() bool { return u.Main || u.System }

// RightKind is what a right is about.
type RightKind string

// The kinds of rights. ServerRight has no name, and MemberRight has that of a role that
// VirtualFleet does not manage.
const (
	ServerRight   RightKind = "server"
	DatabaseWide  RightKind = "database"
	SchemaRight   RightKind = "schema"
	TableRight    RightKind = "table"
	RoutineRight  RightKind = "routine"
	MemberRight   RightKind = "member"
	profilePrefix           = "virtualfleet_" // of the roles that are the profiles in PostgreSQL
)

// DatabaseRight is something that was given by hand. On is written as in SQL.
type DatabaseRight struct {
	Kind       RightKind `json:"kind"`
	On         string    `json:"on,omitempty"`
	Privileges []string  `json:"privileges,omitempty"`
}

// DatabaseUserChange changes one user. What is nil does not change.
type DatabaseUserChange struct {
	Name     string
	Role     bool // with Create
	Create   bool
	Password string // a new one, when it is not empty
	Disabled *bool
	Profile  *DatabaseProfile
	Roles    *[]string

	Delete bool
	GiveTo string // who gets what it owns

	kept *DatabaseUser // of a backup
}

// dialect is how an engine speaks of its users.
type dialect interface {
	question() string
	read(answer string) (DatabaseUsers, error)
	// change gives what to run, one script after the other.
	change(now DatabaseUsers, c DatabaseUserChange) ([]string, error)
}

var dialects = map[DatabaseEngine]dialect{PostgreSQL: postgresUsers{}, MariaDB: mariadbUsers{}}

// asking runs some SQL in a database, and returns what it answers.
type asking func(ctx context.Context, sql string) (string, error)

func (l *Local) asker(target instance.Managed, engine DatabaseEngine) (asking, error) {
	scripts, known := databases[engine]
	if !known {
		return nil, fmt.Errorf("unknown kind of database %q", engine)
	}
	if err := target.Check(); err != nil {
		return nil, err
	}
	s, err := l.streamer(target)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, sql string) (string, error) {
		var out bytes.Buffer
		err := s.Stream(ctx, target, shell(scripts.ask), strings.NewReader(sql), &out)
		if err != nil && ctx.Err() == nil {
			err = plainly(err)
		}
		return out.String(), err
	}, nil
}

// plainly keeps the reason that a database gives: the programs may repeat the SQL around it.
func plainly(err error) error {
	for line := range strings.Lines(err.Error()) {
		for _, mark := range []string{"ERROR: ", "FATAL: ", "error: ", "ERROR "} {
			if _, reason, found := strings.Cut(line, mark); found {
				if _, text, numbered := strings.Cut(reason, ") at line "); numbered { // of MariaDB
					_, reason, _ = strings.Cut(text, ": ")
				}
				return instance.Errorf(instance.CodeInvalid, "the database refused: %s", strings.TrimSpace(reason))
			}
		}
	}
	return instance.Errorf(instance.CodeInvalid, "the database did not accept this, or does not answer")
}

func (ask asking) users(ctx context.Context, engine DatabaseEngine) (DatabaseUsers, error) {
	answer, err := ask(ctx, dialects[engine].question())
	if err != nil {
		return DatabaseUsers{}, err
	}
	out, err := dialects[engine].read(answer)
	if err != nil {
		return out, fmt.Errorf("unexpected answer of the database about its users: %w", err)
	}
	out.Engine = engine
	slices.SortFunc(out.Users, func(a, b DatabaseUser) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

func (ask asking) apply(ctx context.Context, now DatabaseUsers, c DatabaseUserChange) error {
	scripts, err := dialects[now.Engine].change(now, c)
	if err != nil {
		return err
	}
	for _, sql := range scripts {
		if _, err := ask(ctx, sql); err != nil {
			return err
		}
	}
	return nil
}

// DatabaseUsers implements Agent.
func (l *Local) DatabaseUsers(ctx context.Context, target instance.Managed, engine DatabaseEngine) (DatabaseUsers, error) {
	ctx, cancel := context.WithTimeout(ctx, usersLimit)
	defer cancel()
	ask, err := l.asker(target, engine)
	if err != nil {
		return DatabaseUsers{}, err
	}
	out, err := ask.users(ctx, engine)
	for i := range out.Users {
		out.Users[i].Verifier = ""
	}
	return out, err
}

// ChangeDatabaseUser implements Agent.
func (l *Local) ChangeDatabaseUser(ctx context.Context, target instance.Managed, engine DatabaseEngine, c DatabaseUserChange) error {
	ctx, cancel := context.WithTimeout(ctx, usersLimit)
	defer cancel()
	ask, err := l.asker(target, engine)
	if err != nil {
		return err
	}
	return ask.change(ctx, engine, c)
}

func (ask asking) change(ctx context.Context, engine DatabaseEngine, c DatabaseUserChange) error {
	now, err := ask.users(ctx, engine)
	if err != nil {
		return err
	}
	user, there := now.Find(c.Name)
	switch {
	case c.Create && there:
		return instance.Errorf(instance.CodeNameTaken, "the database already has a user or a role named %q", c.Name)
	case !c.Create && !there:
		return instance.Errorf(instance.CodeNotFound, "the database has no user nor role named %q", c.Name)
	case user.Protected():
		return instance.Errorf(instance.CodeProtected, "%q is a user that the database needs: it stays as it is", c.Name)
	}
	err = ask.apply(ctx, now, c)
	if err != nil && c.Create && engine == MariaDB { // it has no transaction for this
		undo, cancel := context.WithTimeout(context.WithoutCancel(ctx), usersLimit)
		defer cancel()
		if now, failed := ask.users(undo, engine); failed == nil {
			if _, half := now.Find(c.Name); half {
				_ = ask.apply(undo, now, DatabaseUserChange{Name: c.Name, Delete: true})
			}
		}
	}
	return err
}

// settle gives the profiles again in a database that was just made or filled: its rights
// went away with the former one.
func (ask asking) settle(ctx context.Context, engine DatabaseEngine) error {
	if engine != PostgreSQL { // MariaDB keeps them apart from the database
		return nil
	}
	_, err := ask(ctx, postgresQuiet+`SELECT count(*) = 3 AS profiles FROM pg_roles WHERE rolname IN ('virtualfleet_read', 'virtualfleet_write', 'virtualfleet_owner') \gset
\if :profiles
BEGIN;
`+postgresProfiles+postgresSettle+`COMMIT;
\endif
`)
	return err
}

// bringBack makes the users of a backup that are not there any more, and gives back what
// went away with the former database. Those who are there keep their password.
func (ask asking) bringBack(ctx context.Context, kept DatabaseUsers) error {
	now, err := ask.users(ctx, kept.Engine)
	if err != nil {
		return err
	}
	list := slices.Clone(kept.Users)
	slices.SortStableFunc(list, func(a, b DatabaseUser) int { // whoever has a role comes after it
		switch {
		case a.Role == b.Role:
			return 0
		case a.Role:
			return -1
		}
		return 1
	})
	for _, u := range list {
		today, there := now.Find(u.Name)
		if u.Protected() || today.Protected() {
			continue
		}
		c := DatabaseUserChange{Name: u.Name, kept: &u}
		if !there {
			c.Create, c.Role, c.Disabled, c.Profile = true, u.Role, &u.Disabled, &u.Profile
			u.Roles = slices.DeleteFunc(slices.Clone(u.Roles), func(name string) bool { _, known := now.Find(name); return !known })
			c.Roles = &u.Roles
		} else if kept.Engine != PostgreSQL {
			continue
		}
		if err := ask.apply(ctx, now, c); err != nil {
			return err
		}
		if !there {
			now.Users = append(now.Users, u)
		}
	}
	return nil
}

func readLines[T any](answer string, each func(T)) error {
	for line := range strings.Lines(answer) {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		var one T
		if err := json.Unmarshal([]byte(line), &one); err != nil {
			return err
		}
		each(one)
	}
	return nil
}

func quoted(text, mark string) string { return mark + strings.ReplaceAll(text, mark, mark+mark) + mark }

// scram computes what PostgreSQL stores of a password (RFC 5803).
func scram(password string) (string, error) {
	const rounds = 4096
	salt := make([]byte, 16)
	_, _ = rand.Read(salt) // it never fails
	salted, err := pbkdf2.Key(sha256.New, password, salt, rounds, sha256.Size)
	if err != nil {
		return "", err
	}
	sign := func(text string) []byte {
		h := hmac.New(sha256.New, salted)
		h.Write([]byte(text))
		return h.Sum(nil)
	}
	stored := sha256.Sum256(sign("Client Key"))
	encode := base64.StdEncoding.EncodeToString
	return fmt.Sprintf("SCRAM-SHA-256$%d:%s$%s:%s", rounds, encode(salt), encode(stored[:]), encode(sign("Server Key"))), nil
}

// native computes what MariaDB stores of a password. Ours are long and random: that it is
// an old way does not matter.
func native(password string) string {
	first := sha1.Sum([]byte(password)) //nolint:gosec // same
	second := sha1.Sum(first[:])        //nolint:gosec // same
	return "*" + strings.ToUpper(hex.EncodeToString(second[:]))
}

// postgresUsers speaks to PostgreSQL. The profiles are three roles of the server. Their
// rights on the tables to come are given by a trigger, whoever makes them: the default
// privileges of PostgreSQL only follow one creator at a time.
type postgresUsers struct{}

const (
	// No name goes to the log of the server, even in an error.
	postgresQuiet = `SET client_min_messages = error; SET log_min_messages = panic; SET log_min_error_statement = panic;
SET log_statement = 'none'; SET log_min_duration_statement = -1; SET lock_timeout = '5s'; SET search_path = pg_catalog;
`
	postgresQuestion = postgresQuiet + `
SELECT json_build_object('database', current_database());
WITH given (who, kind, place, privilege) AS (
	SELECT r.oid, 'server', '', a.name FROM pg_roles r, LATERAL (VALUES
		('SUPERUSER', r.rolsuper), ('CREATEDB', r.rolcreatedb), ('CREATEROLE', r.rolcreaterole), ('REPLICATION', r.rolreplication), ('BYPASSRLS', r.rolbypassrls)
	) a (name, has) WHERE a.has
	UNION ALL SELECT x.grantee, 'database', format('%I', d.datname), x.privilege_type
		FROM pg_database d, aclexplode(d.datacl) x WHERE d.datname = current_database() AND x.grantee <> d.datdba
	UNION ALL SELECT x.grantee, 'schema', format('%I', n.nspname), x.privilege_type
		FROM pg_namespace n, aclexplode(n.nspacl) x WHERE x.grantee <> n.nspowner AND n.nspname !~ '^pg_' AND n.nspname <> 'virtualfleet'
	UNION ALL SELECT x.grantee, 'table', format('%I.%I', n.nspname, c.relname), x.privilege_type
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace, aclexplode(c.relacl) x WHERE x.grantee <> c.relowner AND n.nspname !~ '^pg_'
	UNION ALL SELECT x.grantee, 'table', format('%I.%I', n.nspname, c.relname), format('%s (%I)', x.privilege_type, a.attname)
		FROM pg_attribute a JOIN pg_class c ON c.oid = a.attrelid JOIN pg_namespace n ON n.oid = c.relnamespace, aclexplode(a.attacl) x
		WHERE x.grantee <> c.relowner AND n.nspname !~ '^pg_'
	UNION ALL SELECT x.grantee, 'routine', p.oid::regprocedure::text, x.privilege_type
		FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace, aclexplode(p.proacl) x WHERE x.grantee <> p.proowner AND n.nspname !~ '^pg_'
), rights AS (
	SELECT who, kind, place, array_agg(DISTINCT privilege ORDER BY privilege) AS privileges FROM given GROUP BY who, kind, place
)
SELECT json_build_object(
	'name', r.rolname, 'main', r.oid = 10, 'role', NOT r.rolcanlogin AND r.rolpassword IS NULL,
	'disabled', r.rolpassword IS NOT NULL AND NOT r.rolcanlogin OR coalesce(r.rolvaliduntil < now(), false), 'verifier', r.rolpassword,
	'roles', (SELECT json_agg(g.rolname ORDER BY g.rolname) FROM pg_auth_members m JOIN pg_roles g ON g.oid = m.roleid WHERE m.member = r.oid),
	'rights', (SELECT json_agg(json_build_object('kind', kind, 'on', place, 'privileges', privileges) ORDER BY kind, place) FROM rights WHERE who = r.oid),
	'owns', (SELECT count(*) FROM pg_shdepend d WHERE d.refclassid = 'pg_authid'::regclass AND d.refobjid = r.oid AND d.deptype = 'o'
		AND d.dbid = (SELECT oid FROM pg_database WHERE datname = current_database())),
	'elsewhere', (SELECT count(*) FROM pg_shdepend d WHERE d.refclassid = 'pg_authid'::regclass AND d.refobjid = r.oid AND d.deptype = 'o'
		AND d.dbid <> (SELECT oid FROM pg_database WHERE datname = current_database()))
) FROM pg_authid r WHERE r.rolname !~ '^(pg_|virtualfleet_)';
`
	// postgresProfiles makes the profiles, and what gives them what is made later. It may
	// run again.
	postgresProfiles = `
DO $vf$ DECLARE one text; BEGIN
	FOREACH one IN ARRAY ARRAY['virtualfleet_read', 'virtualfleet_write', 'virtualfleet_owner'] LOOP
		IF to_regrole(one) IS NULL THEN EXECUTE format('CREATE ROLE %I NOLOGIN', one); END IF;
	END LOOP;
	EXECUTE format('GRANT CREATE, TEMPORARY ON DATABASE %I TO virtualfleet_owner', current_database());
	EXECUTE format('GRANT CONNECT ON DATABASE %I TO virtualfleet_read, virtualfleet_write, virtualfleet_owner', current_database());
END $vf$;
CREATE SCHEMA IF NOT EXISTS virtualfleet;
COMMENT ON SCHEMA virtualfleet IS 'The profiles of the users that VirtualFleet manages';
GRANT USAGE ON SCHEMA virtualfleet TO PUBLIC;

-- Gives an object to the profiles. What the main user and the owners make belongs to all
-- the owners, once there is one: PostgreSQL only lets the owner of a table change it.
CREATE OR REPLACE FUNCTION virtualfleet.share(class oid, object oid) RETURNS void LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $vf$
DECLARE
	place text; kind "char"; holder oid; gives boolean;
BEGIN
	IF EXISTS (SELECT FROM pg_depend WHERE classid = class AND objid = object AND deptype = 'e') THEN
		RETURN; -- an extension needs it as it is
	END IF;
	gives := EXISTS (SELECT FROM pg_auth_members WHERE roleid = to_regrole('virtualfleet_owner'));
	IF class = 'pg_namespace'::regclass THEN
		SELECT format('%I', nspname), nspowner INTO place, holder FROM pg_namespace WHERE oid = object AND nspname !~ '^(pg_|information_schema$|virtualfleet$)';
		IF place IS NULL THEN RETURN; END IF;
		EXECUTE format('GRANT USAGE ON SCHEMA %s TO virtualfleet_read, virtualfleet_write', place);
		EXECUTE format('GRANT ALL ON SCHEMA %s TO virtualfleet_owner', place);
		IF gives AND place <> 'public' AND holder <> to_regrole('virtualfleet_owner') AND pg_has_role(holder, 'virtualfleet_owner', 'MEMBER') THEN
			EXECUTE format('ALTER SCHEMA %s OWNER TO virtualfleet_owner', place);
		END IF;
	ELSIF class = 'pg_class'::regclass THEN
		SELECT format('%I.%I', n.nspname, c.relname), c.relkind, c.relowner INTO place, kind, holder FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE c.oid = object AND c.relkind IN ('r', 'p', 'v', 'm', 'f', 'S') AND n.nspname !~ '^(pg_|information_schema$|virtualfleet$)';
		IF place IS NULL THEN RETURN; END IF;
		IF kind = 'S' THEN
			EXECUTE format('GRANT SELECT ON SEQUENCE %s TO virtualfleet_read', place);
			EXECUTE format('GRANT SELECT, USAGE, UPDATE ON SEQUENCE %s TO virtualfleet_write', place);
			EXECUTE format('GRANT ALL ON SEQUENCE %s TO virtualfleet_owner', place);
			IF EXISTS (SELECT FROM pg_depend WHERE classid = class AND objid = object AND refclassid = class AND deptype IN ('a', 'i')) THEN
				RETURN; -- it follows its table
			END IF;
		ELSE
			EXECUTE format('GRANT SELECT ON TABLE %s TO virtualfleet_read', place);
			EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE %s TO virtualfleet_write', place);
			EXECUTE format('GRANT ALL ON TABLE %s TO virtualfleet_owner', place);
		END IF;
		IF gives AND holder <> to_regrole('virtualfleet_owner') AND pg_has_role(holder, 'virtualfleet_owner', 'MEMBER') THEN
			EXECUTE format('ALTER %s %s OWNER TO virtualfleet_owner',
				CASE kind WHEN 'S' THEN 'SEQUENCE' WHEN 'v' THEN 'VIEW' WHEN 'm' THEN 'MATERIALIZED VIEW' WHEN 'f' THEN 'FOREIGN TABLE' ELSE 'TABLE' END, place);
		END IF;
	ELSIF NOT gives THEN
		RETURN;
	ELSIF class = 'pg_type'::regclass THEN
		SELECT format('%I.%I', n.nspname, t.typname), t.typowner INTO place, holder FROM pg_type t JOIN pg_namespace n ON n.oid = t.typnamespace
			LEFT JOIN pg_class c ON c.oid = t.typrelid
			WHERE t.oid = object AND (t.typtype IN ('e', 'd', 'r') OR t.typtype = 'c' AND c.relkind = 'c') AND n.nspname !~ '^(pg_|information_schema$|virtualfleet$)';
		IF holder <> to_regrole('virtualfleet_owner') AND pg_has_role(holder, 'virtualfleet_owner', 'MEMBER') THEN
			EXECUTE format('ALTER TYPE %s OWNER TO virtualfleet_owner', place);
		END IF;
	ELSIF class = 'pg_proc'::regclass THEN
		-- One that runs with the rights of its owner keeps it.
		SELECT p.oid::regprocedure::text, p.proowner INTO place, holder FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
			WHERE p.oid = object AND NOT p.prosecdef AND n.nspname !~ '^(pg_|information_schema$|virtualfleet$)';
		IF holder <> to_regrole('virtualfleet_owner') AND pg_has_role(holder, 'virtualfleet_owner', 'MEMBER') THEN
			EXECUTE format('ALTER ROUTINE %s OWNER TO virtualfleet_owner', place);
		END IF;
	END IF;
END $vf$;

-- A copy of this database on another server has the trigger, and not the profiles.
CREATE OR REPLACE FUNCTION virtualfleet.follow() RETURNS event_trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $vf$
DECLARE made record;
BEGIN
	IF to_regrole('virtualfleet_read') IS NULL OR to_regrole('virtualfleet_write') IS NULL OR to_regrole('virtualfleet_owner') IS NULL THEN
		RETURN;
	END IF;
	FOR made IN SELECT classid, objid FROM pg_event_trigger_ddl_commands()
		WHERE (command_tag LIKE 'CREATE %' OR command_tag = 'SELECT INTO') AND NOT in_extension
		AND classid IN ('pg_namespace'::regclass, 'pg_class'::regclass, 'pg_type'::regclass, 'pg_proc'::regclass)
		ORDER BY classid <> 'pg_namespace'::regclass LOOP -- the schema before what it holds
		BEGIN
			PERFORM virtualfleet.share(made.classid, made.objid);
		EXCEPTION WHEN OTHERS THEN -- what the app does matters more
			RAISE WARNING 'VirtualFleet could not give this to the profiles of the users: %', SQLERRM;
		END;
	END LOOP;
END $vf$;
DO $vf$ BEGIN
	IF NOT EXISTS (SELECT FROM pg_event_trigger WHERE evtname = 'virtualfleet_follow') THEN
		CREATE EVENT TRIGGER virtualfleet_follow ON ddl_command_end EXECUTE FUNCTION virtualfleet.follow();
	END IF;
END $vf$;
`
	postgresSettle = `
DO $vf$ BEGIN
	PERFORM virtualfleet.share('pg_namespace'::regclass, oid) FROM pg_namespace;
	PERFORM virtualfleet.share('pg_class'::regclass, oid) FROM pg_class WHERE relkind IN ('r', 'p', 'v', 'm', 'f', 'S');
	PERFORM virtualfleet.share('pg_type'::regclass, oid) FROM pg_type WHERE typtype IN ('e', 'd', 'r', 'c');
	PERFORM virtualfleet.share('pg_proc'::regclass, p.oid) FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace WHERE n.nspname !~ '^(pg_|information_schema$)';
END $vf$;
`
)

func (postgresUsers) question() string { return postgresQuestion }

func (postgresUsers) read(answer string) (DatabaseUsers, error) {
	var out DatabaseUsers
	err := readLines(answer, func(line struct {
		DatabaseUser
		Database string `json:"database"`
	},
	) {
		if line.Database != "" {
			out.Database = line.Database
			return
		}
		out.Users = append(out.Users, line.DatabaseUser)
	})
	if err != nil {
		return out, err
	}
	if out.Database == "" {
		return out, fmt.Errorf("it is empty")
	}
	for i, u := range out.Users {
		var roles []string
		for _, name := range u.Roles {
			other, managed := out.Find(name)
			switch {
			case strings.HasPrefix(name, profilePrefix):
				u.Profile = larger(u.Profile, DatabaseProfile(strings.TrimPrefix(name, profilePrefix)))
			case managed && other.Role:
				roles = append(roles, name)
			default:
				u.Rights = append(u.Rights, DatabaseRight{Kind: MemberRight, On: name})
			}
		}
		if u.Roles = roles; u.Main {
			u.Profile = OwnerProfile
		}
		out.Users[i] = u
	}
	return out, nil
}

func larger(a, b DatabaseProfile) DatabaseProfile {
	order := []DatabaseProfile{NoProfile, ReadProfile, WriteProfile, OwnerProfile}
	return order[max(slices.Index(order, a), slices.Index(order, b), 0)]
}

func (postgresUsers) change(now DatabaseUsers, c DatabaseUserChange) ([]string, error) {
	var b strings.Builder
	say := func(format string, args ...any) { _, _ = fmt.Fprintf(&b, format+";\n", args...) }
	name := quoted(c.Name, `"`)
	before, _ := now.Find(c.Name)
	b.WriteString(postgresQuiet + "BEGIN;\n")
	cut := ""
	if c.Delete {
		_, _ = fmt.Fprintf(&b, "SELECT oid AS gone FROM pg_roles WHERE rolname = %s \\gset\n", quoted(c.Name, "'"))
		if c.GiveTo != "" {
			say("REASSIGN OWNED BY %s TO %s", name, quoted(c.GiveTo, `"`))
		}
		// It may have made something meanwhile, which must not go away with it.
		say("DO $vf$ BEGIN IF EXISTS (SELECT FROM pg_shdepend WHERE refclassid = 'pg_authid'::regclass AND refobjid = to_regrole(%s) AND deptype = 'o') THEN "+
			"RAISE EXCEPTION 'it still owns something: say who gets it'; END IF; END $vf$", quoted(name, "'"))
		say("DROP OWNED BY %s", name)
		say("DROP ROLE %s", name)
		cut = "SELECT count(pg_terminate_backend(pid)) FROM pg_stat_activity WHERE usesysid = :gone;\n"
	} else {
		verifier := ""
		if c.kept != nil && c.Create {
			verifier = c.kept.Verifier
		}
		if c.Password != "" {
			var err error
			if verifier, err = scram(c.Password); err != nil {
				return nil, err
			}
		}
		if c.Create {
			say("CREATE ROLE %s %s", name, map[bool]string{true: "NOLOGIN", false: "LOGIN"}[c.Role])
		}
		if verifier != "" {
			say("ALTER ROLE %s PASSWORD %s", name, quoted(verifier, "'"))
		}
		if c.Disabled != nil && *c.Disabled {
			// Without a password, it would look like a role.
			unknown, err := scram(rand.Text())
			if err != nil {
				return nil, err
			}
			say("DO $vf$ BEGIN IF (SELECT rolpassword IS NULL FROM pg_authid WHERE rolname = %s) THEN ALTER ROLE %s PASSWORD %s; END IF; END $vf$", quoted(c.Name, "'"), name, quoted(unknown, "'"))
			say("ALTER ROLE %s NOLOGIN", name)
			cut = fmt.Sprintf("SELECT count(pg_terminate_backend(pid)) FROM pg_stat_activity WHERE usename = %s;\n", quoted(c.Name, "'"))
		} else if c.Disabled != nil && before.Disabled {
			say("ALTER ROLE %s LOGIN VALID UNTIL 'infinity'", name)
		}
		if c.Roles != nil {
			for _, role := range before.Roles {
				if !slices.Contains(*c.Roles, role) {
					say("REVOKE %s FROM %s", quoted(role, `"`), name)
				}
			}
			for _, role := range *c.Roles {
				if !slices.Contains(before.Roles, role) {
					say("GRANT %s TO %s", quoted(role, `"`), name)
				}
			}
		}
		if c.Profile != nil && *c.Profile != before.Profile {
			b.WriteString(postgresProfiles)
			say("REVOKE virtualfleet_read, virtualfleet_write, virtualfleet_owner FROM %s", name)
			if *c.Profile != NoProfile {
				say("GRANT %s%s TO %s", profilePrefix, *c.Profile, name)
			}
			b.WriteString(postgresSettle)
		}
		if c.kept != nil {
			for _, r := range c.kept.Rights {
				switch list := strings.Join(r.Privileges, ", "); r.Kind {
				case ServerRight:
					if c.Create {
						say("ALTER ROLE %s %s", name, strings.Join(r.Privileges, " "))
					}
				case MemberRight:
					if c.Create && strings.HasPrefix(r.On, "pg_") {
						say("GRANT %s TO %s", quoted(r.On, `"`), name)
					}
				case DatabaseWide:
					say("GRANT %s ON DATABASE %s TO %s", list, quoted(now.Database, `"`), name)
				case SchemaRight, TableRight, RoutineRight:
					say("GRANT %s ON %s %s TO %s", list, strings.ToUpper(string(r.Kind)), r.On, name)
				}
			}
		}
	}
	b.WriteString("COMMIT;\n" + cut)
	return []string{b.String()}, nil
}

// mariadbUsers speaks to MariaDB, where a right on a database is also for its tables to
// come. A user may have several roles there, but only one works without asking for it.
type mariadbUsers struct{}

const (
	mariadbQuiet    = "SET SESSION sql_log_off = 1;\n"
	mariadbQuestion = mariadbQuiet + `
SELECT JSON_OBJECT('database', DATABASE(), 'main', @vf_main);
SELECT JSON_OBJECT('user', User, 'host', Host, 'account', JSON_COMPACT(Priv)) FROM mysql.global_priv;
SELECT JSON_OBJECT('user', User, 'host', Host, 'member', Role) FROM mysql.roles_mapping WHERE Admin_option = 'N';
SELECT JSON_OBJECT('grantee', GRANTEE, 'kind', 'server', 'privileges', GROUP_CONCAT(DISTINCT PRIVILEGE_TYPE ORDER BY PRIVILEGE_TYPE))
	FROM information_schema.USER_PRIVILEGES WHERE PRIVILEGE_TYPE <> 'USAGE' GROUP BY GRANTEE;
SELECT JSON_OBJECT('grantee', GRANTEE, 'kind', 'database', 'on', TABLE_SCHEMA, 'privileges', GROUP_CONCAT(DISTINCT PRIVILEGE_TYPE ORDER BY PRIVILEGE_TYPE))
	FROM information_schema.SCHEMA_PRIVILEGES GROUP BY GRANTEE, TABLE_SCHEMA;
SELECT JSON_OBJECT('grantee', GRANTEE, 'kind', 'table', 'on', CONCAT('` + "`', REPLACE(TABLE_SCHEMA, '`', '``'), '`.`', REPLACE(TABLE_NAME, '`', '``'), '`" + `'),
	'privileges', GROUP_CONCAT(DISTINCT PRIVILEGE_TYPE ORDER BY PRIVILEGE_TYPE)) FROM information_schema.TABLE_PRIVILEGES GROUP BY GRANTEE, TABLE_SCHEMA, TABLE_NAME;
SELECT JSON_OBJECT('definer', DEFINER, 'count', COUNT(*)) FROM (
	SELECT DEFINER FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA NOT IN ('mysql', 'sys')
	UNION ALL SELECT DEFINER FROM information_schema.VIEWS WHERE TABLE_SCHEMA NOT IN ('mysql', 'sys')
	UNION ALL SELECT DEFINER FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA NOT IN ('mysql', 'sys')
	UNION ALL SELECT DEFINER FROM information_schema.EVENTS WHERE EVENT_SCHEMA NOT IN ('mysql', 'sys')
) made GROUP BY DEFINER;
`
	anyHost = "%"
)

// mariadbProfiles are the rights of the profiles, from the smallest. The last ones come with
// ALL PRIVILEGES: naming them is for knowing it again.
var (
	mariadbRead  = []string{"SELECT", "SHOW VIEW"}
	mariadbWrite = []string{"CREATE TEMPORARY TABLES", "DELETE", "EXECUTE", "INSERT", "LOCK TABLES", "SELECT", "SHOW VIEW", "UPDATE"}
	mariadbOwner = []string{"ALTER", "ALTER ROUTINE", "CREATE", "CREATE ROUTINE", "CREATE VIEW", "DELETE", "DROP", "EXECUTE", "INDEX", "INSERT", "REFERENCES", "SELECT", "TRIGGER", "UPDATE"}
)

func includes(list, all []string) bool {
	return !slices.ContainsFunc(all, func(one string) bool { return !slices.Contains(list, one) })
}

// profileOf recognizes a profile, or nothing.
func profileOf(privileges []string) DatabaseProfile {
	switch {
	case includes(privileges, mariadbOwner):
		return OwnerProfile
	case includes(privileges, []string{"SELECT", "INSERT", "UPDATE", "DELETE"}) && includes(mariadbWrite, privileges):
		return WriteProfile
	case slices.Contains(privileges, "SELECT") && includes(mariadbRead, privileges):
		return ReadProfile
	}
	return NoProfile
}

// pattern writes the name of a database where MariaDB reads a pattern.
func pattern(database string) string {
	return strings.NewReplacer(`\`, `\\`, `_`, `\_`, `%`, `\%`).Replace(database)
}

func (mariadbUsers) question() string { return mariadbQuestion }

func (mariadbUsers) read(answer string) (DatabaseUsers, error) {
	type account struct {
		Role    bool   `json:"is_role"`
		Locked  bool   `json:"account_locked"`
		Stored  string `json:"authentication_string"`
		Plugin  string `json:"plugin"`
		Default string `json:"default_role"`
	}
	type row struct {
		Database   *string   `json:"database"`
		Main       string    `json:"main"`
		User       string    `json:"user"`
		Host       string    `json:"host"`
		Account    *account  `json:"account"`
		Member     string    `json:"member"`
		Grantee    string    `json:"grantee"`
		Kind       RightKind `json:"kind"`
		On         string    `json:"on"`
		Privileges string    `json:"privileges"`
		Definer    string    `json:"definer"`
		Count      int       `json:"count"`
	}
	var out DatabaseUsers
	main := ""
	users := map[string]*DatabaseUser{} // by user@host, as a definer is written
	byGrantee := map[string]*DatabaseUser{}
	var rest []row
	if err := readLines(answer, func(r row) {
		switch {
		case r.Database != nil:
			out.Database, main = *r.Database, r.Main
		case r.Account != nil:
			name := r.User
			if r.Host != anyHost && !r.Account.Role {
				name += "@" + r.Host
			}
			one := &DatabaseUser{Name: name, Role: r.Account.Role, Disabled: r.Account.Locked}
			if r.Account.Plugin == "" || r.Account.Plugin == "mysql_native_password" {
				one.Verifier = r.Account.Stored
			}
			one.System = slices.Contains([]string{"root", "mysql", "mariadb.sys", "healthcheck", "PUBLIC", ""}, r.User)
			users[r.User+"@"+r.Host], byGrantee["'"+r.User+"'@'"+r.Host+"'"] = one, one
		default:
			rest = append(rest, r)
		}
	}); err != nil {
		return out, err
	}
	if out.Database == "" {
		return out, fmt.Errorf("it is empty")
	}
	if one := users[main+"@"+anyHost]; main != "" && one != nil {
		one.Main = true
	}
	for _, r := range rest {
		one := byGrantee[r.Grantee]
		if r.Member != "" {
			one = users[r.User+"@"+r.Host]
		} else if r.Definer != "" {
			one = users[r.Definer]
		}
		if one == nil {
			continue
		}
		switch {
		case r.Member != "":
			one.Roles = append(one.Roles, r.Member)
		case r.Definer != "":
			one.Owns += r.Count
		default:
			right := DatabaseRight{Kind: r.Kind, On: r.On, Privileges: strings.Split(r.Privileges, ",")}
			if r.Kind == DatabaseWide && (r.On == out.Database || r.On == pattern(out.Database)) {
				if p := profileOf(right.Privileges); p != NoProfile {
					one.Profile = larger(one.Profile, p)
					continue
				}
			}
			one.Rights = append(one.Rights, right)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(users)) {
		slices.Sort(users[key].Roles)
		out.Users = append(out.Users, *users[key])
	}
	return out, nil
}

// account writes the name of a user, or of a role, which has no host.
func account(name string, role bool) string {
	if role {
		return quoted(name, "`")
	}
	host := anyHost
	if i := strings.LastIndex(name, "@"); i >= 0 {
		name, host = name[:i], name[i+1:]
	}
	return quoted(name, "`") + "@" + quoted(host, "`")
}

func (mariadbUsers) change(now DatabaseUsers, c DatabaseUserChange) ([]string, error) {
	var b strings.Builder
	say := func(format string, args ...any) { _, _ = fmt.Fprintf(&b, format+";\n", args...) }
	before, there := now.Find(c.Name)
	role := c.Role
	if there {
		role = before.Role
	}
	name := account(c.Name, role)
	b.WriteString(mariadbQuiet)
	if c.Delete {
		if role {
			for _, u := range now.Users {
				if !u.System && slices.Contains(u.Roles, c.Name) {
					say("SET DEFAULT ROLE NONE FOR %s", account(u.Name, u.Role))
				}
			}
			say("DROP ROLE %s", name)
			return []string{b.String()}, nil
		}
		say("ALTER USER %s ACCOUNT LOCK", name) // it must not come back before it is gone
		say("KILL USER %s", name)
		say("DROP USER %s", name)
		return []string{b.String()}, nil
	}
	verifier := ""
	if c.Password != "" {
		verifier = native(c.Password)
	} else if c.kept != nil && c.Create {
		verifier = c.kept.Verifier
	}
	switch {
	case c.Create && role:
		say("CREATE ROLE %s", name)
	case c.Create && verifier == "": // nobody knows its password: it waits for a new one
		verifier = native(rand.Text())
		fallthrough
	case c.Create:
		say("CREATE USER %s IDENTIFIED BY PASSWORD %s", name, quoted(verifier, "'"))
	case verifier != "":
		say("ALTER USER %s IDENTIFIED BY PASSWORD %s", name, quoted(verifier, "'"))
	}
	if c.Roles != nil {
		for _, one := range before.Roles {
			if !slices.Contains(*c.Roles, one) {
				say("REVOKE %s FROM %s", quoted(one, "`"), name)
			}
		}
		for _, one := range *c.Roles {
			if !slices.Contains(before.Roles, one) {
				say("GRANT %s TO %s", quoted(one, "`"), name)
			}
		}
		if len(*c.Roles) > 0 {
			say("SET DEFAULT ROLE %s FOR %s", quoted((*c.Roles)[0], "`"), name)
		} else if len(before.Roles) > 0 {
			say("SET DEFAULT ROLE NONE FOR %s", name)
		}
	}
	if c.Profile != nil && *c.Profile != before.Profile {
		place := quoted(pattern(now.Database), "`")
		if before.Profile != NoProfile {
			// Someone may have written the name without its signs of a pattern.
			say("GRANT SELECT ON %s.* TO %s", place, name)
			say("REVOKE ALL PRIVILEGES ON %s.* FROM %s", place, name)
			if plain := quoted(now.Database, "`"); plain != place {
				say("GRANT SELECT ON %s.* TO %s", plain, name)
				say("REVOKE ALL PRIVILEGES ON %s.* FROM %s", plain, name)
			}
		}
		if rights := map[DatabaseProfile]string{
			ReadProfile: strings.Join(mariadbRead, ", "), WriteProfile: strings.Join(mariadbWrite, ", "), OwnerProfile: "ALL PRIVILEGES",
		}[*c.Profile]; rights != "" {
			say("GRANT %s ON %s.* TO %s", rights, place, name)
		}
	}
	if c.kept != nil {
		for _, r := range c.kept.Rights {
			switch list := strings.Join(r.Privileges, ", "); r.Kind {
			case ServerRight:
				say("GRANT %s ON *.* TO %s", list, name)
			case DatabaseWide:
				say("GRANT %s ON %s.* TO %s", list, quoted(r.On, "`"), name)
			case TableRight:
				say("GRANT %s ON %s TO %s", list, r.On, name)
			case SchemaRight, RoutineRight, MemberRight: // of PostgreSQL
			}
		}
	}
	if c.Disabled != nil && *c.Disabled {
		say("ALTER USER %s ACCOUNT LOCK", name)
		say("KILL USER %s", name)
	} else if c.Disabled != nil && before.Disabled {
		say("ALTER USER %s ACCOUNT UNLOCK", name)
	}
	return []string{b.String()}, nil
}
