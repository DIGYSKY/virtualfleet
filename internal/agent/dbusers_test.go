package agent

import (
	"encoding/base64"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestWhatTheDatabasesStoreOfAPassword(t *testing.T) {
	// What MariaDB gives for PASSWORD('secret').
	if got := native("secret"); got != "*14E65567ABDB5135D0CFD9A70B3032C179A49EE7" {
		t.Errorf("native = %s", got)
	}
	one, err := scram("secret")
	other, _ := scram("secret")
	if err != nil || one == other || strings.Contains(one, "secret") {
		t.Errorf("scram = %s, %s, %v", one, other, err)
	}
	head, keys, _ := strings.Cut(strings.TrimPrefix(one, "SCRAM-SHA-256$4096:"), "$")
	stored, server, _ := strings.Cut(keys, ":")
	for text, size := range map[string]int{head: 16, stored: 32, server: 32} {
		if raw, err := base64.StdEncoding.DecodeString(text); err != nil || len(raw) != size {
			t.Errorf("%q in %s", text, one)
		}
	}
}

func TestTheReasonOfADatabase(t *testing.T) {
	for given, want := range map[string]string{
		"data: the code 3: psql:<stdin>:12: ERROR:  role \"lea\" already exists":                                                                                             `the database refused: role "lea" already exists`,
		"data: the code 1: --------------\nCREATE USER `lea`@`%` IDENTIFIED BY PASSWORD '*AB'\n--------------\n\nERROR 1396 (HY000) at line 2: Operation CREATE USER failed": "the database refused: Operation CREATE USER failed",
		"data: the code 1: CREATE USER lea IDENTIFIED BY PASSWORD '*AB'":                                                                                                     "the database did not accept this, or does not answer",
	} {
		if got := plainly(errors.New(given)).Error(); got != want {
			t.Errorf("%s\ngives %s", given, got)
		}
	}
}

func TestReadTheUsersOfMariaDB(t *testing.T) {
	got, err := mariadbUsers{}.read(`{"database": "my_app", "main": "app"}
{"user": "root", "host": "%", "account": {"access":1,"plugin":"mysql_native_password","authentication_string":"*R"}}
{"user": "app", "host": "%", "account": {"access":0}}
{"user": "lea", "host": "localhost", "account": {"account_locked":true,"plugin":"mysql_native_password","authentication_string":"*L"}}
{"user": "lea", "host": "%", "account": {"plugin":"ed25519","authentication_string":"E"}}
{"user": "team", "host": "", "account": {"is_role":true}}
{"user": "lea", "host": "%", "member": "team"}
{"grantee": "'app'@'%'", "kind": "database", "on": "my\\_app", "privileges": "ALTER,ALTER ROUTINE,CREATE,CREATE ROUTINE,CREATE VIEW,DELETE,DROP,EXECUTE,INDEX,INSERT,REFERENCES,SELECT,TRIGGER,UPDATE,EVENT"}
{"grantee": "'team'@''", "kind": "database", "on": "my\\_app", "privileges": "SELECT,SHOW VIEW"}
{"grantee": "'lea'@'localhost'", "kind": "database", "on": "my_app", "privileges": "SELECT,INSERT,UPDATE,DELETE"}
{"grantee": "'lea'@'%'", "kind": "database", "on": "other", "privileges": "SELECT"}
{"grantee": "'lea'@'%'", "kind": "database", "on": "my_app", "privileges": "INSERT"}
{"definer": "lea@%", "count": 2}
`)
	if err != nil {
		t.Fatal(err)
	}
	find := func(name string) DatabaseUser {
		u, there := got.Find(name)
		if !there {
			t.Errorf("no %s in %+v", name, got)
		}
		return u
	}
	if u := find("app"); !u.Main || u.Profile != OwnerProfile || len(u.Rights) > 0 {
		t.Errorf("app = %+v", u)
	}
	if _, there := got.Find("root@%"); there {
		t.Error("a user of anywhere has its host in its name")
	}
	if u := find("root"); !u.System || !u.Protected() {
		t.Errorf("root = %+v", u)
	}
	if u := find("team"); !u.Role || u.Profile != ReadProfile {
		t.Errorf("team = %+v", u)
	}
	if u := find("lea@localhost"); !u.Disabled || u.Profile != WriteProfile || u.Verifier != "*L" {
		t.Errorf("lea@localhost = %+v", u)
	}
	if u := find("lea"); u.Disabled || u.Profile != NoProfile || !slices.Equal(u.Roles, []string{"team"}) || len(u.Rights) != 2 || u.Owns != 2 || u.Verifier != "" {
		t.Errorf("lea = %+v", u)
	}
	for _, engine := range []DatabaseEngine{PostgreSQL, MariaDB} {
		for _, text := range []string{"", "garbage", `{"name": 3}`} {
			if _, err := dialects[engine].read(text); err == nil {
				t.Errorf("%s: %q was read", engine, text)
			}
		}
	}
}
