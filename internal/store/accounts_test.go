package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/forge"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
	"github.com/DIGYSKY/virtualfleet/internal/vault"
)

func entry(actor, action, target string, result AuditResult) AuditEntry {
	return AuditEntry{
		At: created, Actor: access.Actor{Kind: access.Account, Name: actor, Role: access.Admin},
		Origin: access.Origin{Via: access.Web, Address: "10.0.0.1"}, Action: action, Target: target, Result: result,
	}
}

func TestAuditIsReadBackAndFiltered(t *testing.T) {
	s, _ := temporary(t)
	ctx := t.Context()
	scale := entry("camille", "scale", "api", AuditDone)
	scale.Details = map[string]string{"replicas": "3"}
	must(t, s.Record(ctx, scale))
	refused := entry("dora", "stopInstance", "web_1", AuditRefused)
	refused.Code, refused.Message = "forbidden", "the role viewer does not allow this"
	must(t, s.Record(ctx, refused))
	must(t, s.Record(ctx, entry("camille", "stopInstance", "webx1", AuditDone)))

	for name, tt := range map[string]struct {
		filter         AuditFilter
		items          int
		total, refused int
	}{
		"all":                     {AuditFilter{}, 3, 3, 1},
		"text":                    {AuditFilter{Text: "WEB"}, 2, 2, 1},
		"no wildcard":             {AuditFilter{Text: "web_1"}, 1, 1, 1},
		"in the details":          {AuditFilter{Text: "replicas"}, 1, 1, 0},
		"text or action":          {AuditFilter{Text: "nothing", Actions: []string{"scale"}}, 1, 1, 0},
		"action":                  {AuditFilter{Actions: []string{"stopInstance", "scale"}}, 3, 3, 1},
		"actor":                   {AuditFilter{Actor: "dora"}, 1, 1, 1},
		"other kind":              {AuditFilter{Actor: "dora", ActorKind: access.Token}, 0, 0, 0},
		"result, counts stay":     {AuditFilter{Result: AuditRefused}, 1, 3, 1},
		"before, counts stay":     {AuditFilter{Before: 2}, 1, 3, 1},
		"not an SQL injection":    {AuditFilter{Text: `'; DROP TABLE audit; --`}, 0, 0, 0},
		"a backslash is a letter": {AuditFilter{Text: `\`}, 0, 0, 0},
	} {
		tt.filter.Limit = 10
		page, err := s.Audit(ctx, tt.filter)
		if err != nil || len(page.Items) != tt.items || page.Total != tt.total || page.Refused != tt.refused || len(page.Actors) != 2 || page.More {
			t.Errorf("%s: %d items, %d in all, %d refused, %+v %v", name, len(page.Items), page.Total, page.Refused, page.Actors, err)
		}
	}
	page, err := s.Audit(ctx, AuditFilter{Limit: 2})
	if err != nil || !page.More || len(page.Items) != 2 || page.Items[0].Target != "webx1" {
		t.Errorf("page = %+v %v", page, err)
	}
	if page.Items[1].Message != refused.Message || page.Items[1].Actor.Name != "dora" || page.Items[1].Origin != refused.Origin || !page.Items[1].At.Equal(created) {
		t.Errorf("read back %+v", page.Items[1])
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE audit SET actor = 'eve'`); err == nil || !strings.Contains(err.Error(), "cannot be modified") {
		t.Errorf("the log was modified: %v", err)
	}
}

func TestAuditFollowsTheOperation(t *testing.T) {
	s, _ := temporary(t)
	ctx := t.Context()
	create := op("o1", "i1", instance.Create)
	create.Actor = access.Actor{Kind: access.Account, Name: "camille"}
	must(t, s.Create(ctx, web("i1"), create))
	if got, err := s.Operation(ctx, "o1"); err != nil || got.Actor != create.Actor {
		t.Errorf("actor = %+v %v", got.Actor, err)
	}
	e := entry("camille", "createInstance", "web", AuditDone)
	e.Operation = "o1"
	must(t, s.Record(ctx, e))
	result := func(want AuditResult, message string) {
		t.Helper()
		page, err := s.Audit(ctx, AuditFilter{Limit: 1, Result: want})
		if err != nil || len(page.Items) != 1 || page.Items[0].Result != want || page.Items[0].Message != message {
			t.Errorf("entry = %+v %v, want %s", page.Items, err, want)
		}
	}
	result(AuditRunning, "")
	must(t, s.Finish(ctx, "o1", "no such image", false))
	result(AuditFailed, "no such image")
	if _, err := s.db.ExecContext(ctx, `DELETE FROM operations`); err != nil { // old operations are forgotten
		t.Fatal(err)
	}
	result(AuditFailed, "no such image")
}

// Whoever is refused again and again must not push the rest out of the log.
func TestPruneAudit(t *testing.T) {
	s, _ := temporary(t)
	ctx := t.Context()
	old := entry("camille", "old", "", AuditDone)
	old.At = created.Add(-time.Hour)
	must(t, s.Record(ctx, old))
	must(t, s.Record(ctx, entry("camille", "deleteInstance", "web", AuditDone)))
	for range 5 {
		must(t, s.Record(ctx, entry("eve", "changePassword", "", AuditFailed)))
	}
	for range 5 {
		must(t, s.Record(ctx, entry("eve", "openSession", "", AuditRefused)))
	}
	must(t, s.PruneAudit(ctx, created, 3))
	page, err := s.Audit(ctx, AuditFilter{Limit: 10})
	if err != nil || page.Total != 3 || page.Refused != 2 || page.Items[2].Action != "deleteInstance" {
		t.Errorf("left: %+v %v", page.Items, err)
	}
	must(t, s.PruneAudit(ctx, created, 0))
	if page, _ := s.Audit(ctx, AuditFilter{Limit: 10}); page.Total != 1 {
		t.Errorf("%d entries, the useful one must stay", page.Total)
	}
}

// before returns the migrations up to one.
func before(t *testing.T, last int) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	names, err := fs.Glob(embedded, "migrations/*.sql")
	must(t, err)
	for _, name := range names[:last] {
		data, err := fs.ReadFile(embedded, name)
		must(t, err)
		out[name] = &fstest.MapFile{Data: data}
	}
	return out
}

func TestSecretsOfAnOlderVersionAreEncrypted(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "a.db")
	s, err := open(ctx, path, before(t, 3))
	must(t, err)
	spec, err := json.Marshal(instance.Spec{Image: "nginx", Env: map[string]string{"PASSWORD": "hunter2-env"}})
	must(t, err)
	for _, query := range []string{
		fmt.Sprintf(`INSERT INTO instances (id, kind, name, group_name, spec, wanted, created_at) VALUES ('i1', 'ctr', 'web', 'lab', '%s', 'running', 0)`, spec),
		`INSERT INTO entrypoints (id, name, target_id, spec, created_at) VALUES ('e1', 'in', 'i1', '{}', 0)`,
		`INSERT INTO certificates (entrypoint_id, chain, key) VALUES ('e1', 'chain', 'hunter2-key')`,
		`INSERT INTO settings (key, value) VALUES ('acme-account https://ca', '"hunter2-acme"'), ('general', '{"history_days":3}')`,
	} {
		_, err := s.db.ExecContext(ctx, query)
		must(t, err)
	}
	must(t, s.Close())

	for i := range 2 { // the second time, there is nothing left to do
		s, err = Open(ctx, path, func(sealed bool) (*vault.Vault, error) {
			if sealed != (i > 0) {
				t.Errorf("start %d: sealed is %t", i, sealed)
			}
			return secrets, nil
		})
		must(t, err)
		if copies := ClearCopies(path); len(copies) != 1 || !strings.Contains(copies[0], ".before-0004-") {
			t.Errorf("copies in clear = %v", copies)
		}
		if i, err := s.InstanceByName(ctx, "web"); err != nil || i.Spec.Env["PASSWORD"] != "hunter2-env" {
			t.Errorf("instance = %+v %v", i, err)
		}
		if keys, err := s.Certificates(ctx); err != nil || string(keys["e1"].Key) != "hunter2-key" || string(keys["e1"].Chain) != "chain" {
			t.Errorf("certificates = %+v %v", keys, err)
		}
		if account, err := s.Secret(ctx, "acme-account https://ca"); err != nil || account != "hunter2-acme" {
			t.Errorf("account = %q %v", account, err)
		}
		general := map[string]int{}
		if err := s.Setting(ctx, "general", &general); err != nil || general["history_days"] != 3 {
			t.Errorf("settings = %v %v", general, err)
		}
		must(t, s.Close())
	}
	notInClear(t, path)

	wrong, err := vault.New(bytes.Repeat([]byte{9}, vault.KeySize))
	must(t, err)
	if _, err := Open(ctx, path, func(bool) (*vault.Vault, error) { return wrong, nil }); err == nil || !strings.Contains(err.Error(), "secret.key") {
		t.Errorf("another key: %v", err)
	}
}

// The server may be killed, or the disk full, between the encryption and the
// cleaning of what was in clear.
func TestCleaningStartsAgain(t *testing.T) {
	s, _ := temporary(t)
	ctx := t.Context()
	must(t, s.SetSetting(ctx, vaultClean, false))
	must(t, s.seal(ctx, unlock))
	var done bool
	if err := s.Setting(ctx, vaultClean, &done); err != nil || !done {
		t.Errorf("clean = %t %v", done, err)
	}
}

func notInClear(t *testing.T, path string) {
	t.Helper()
	for _, file := range []string{path, path + "-wal"} {
		data, err := os.ReadFile(file)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte("hunter2")) {
			t.Errorf("%s holds a secret in clear", filepath.Base(file))
		}
	}
}

func TestNewSecretsAreEncrypted(t *testing.T) {
	s, path := temporary(t)
	ctx := t.Context()
	i := web("i1")
	i.Spec.Env, i.Spec.PasswordHash = map[string]string{"A": "hunter2"}, "hunter2"
	must(t, s.Create(ctx, i, op("o1", "i1", instance.Create)))
	must(t, s.CreateEntrypoint(ctx, Entrypoint{ID: "e", Name: "e", TargetID: "i1"}, &traffic.KeyPair{Key: []byte("hunter2")}))
	must(t, s.SetSecret(ctx, "acme-account x", "hunter2"))
	must(t, s.CreateAccount(ctx, Account{ID: "a", Name: "a", Role: access.Admin, CreatedAt: created}, "", false))
	must(t, s.PrepareTOTP(ctx, "a", []byte("hunter2"), 0))
	opens := Registry{RegistryAccount: instance.RegistryAccount{Host: "ghcr.io", Username: "a", Password: "hunter2"}, ChangedAt: created}
	must(t, s.PutRegistry(ctx, opens))
	if list, err := s.Registries(ctx); err != nil || len(list) != 1 || list[0] != opens {
		t.Errorf("registries = %+v %v", list, err)
	}
	access := Forge{ID: "f", Name: "home", Account: forge.Account{Kind: forge.GitHub, Token: "hunter2", App: &forge.App{Key: "hunter2"}}, ChangedAt: created}
	must(t, s.PutForge(ctx, access))
	if list, err := s.Forges(ctx); err != nil || len(list) != 1 || list[0].Account.App.Key != "hunter2" {
		t.Errorf("forges = %+v %v", list, err)
	}
	must(t, s.PutProject(ctx, Project{ID: "p", Name: "shop", Rights: []string{"devices", "privileged"}, CreatedAt: created}))
	if list, err := s.Projects(ctx); err != nil || len(list[0].Rights) != 2 {
		t.Errorf("projects = %+v %v", list, err)
	}
	must(t, s.PutApp(ctx, App{ID: "x", ProjectID: "p", Name: "web", Config: AppConfig{Hook: "hunter2", Secrets: map[string]string{"npm": "hunter2"}}, CreatedAt: created}))
	r, err := s.AddRelease(ctx, Release{ID: "r", AppID: "x", Status: ReleaseWaiting, CreatedAt: created})
	must(t, err)
	r.Status, r.Image, r.Bundle, r.Missing = ReleaseFailed, "image", []byte("hunter2"), []string{"devices"}
	must(t, s.UpdateRelease(ctx, r))
	r.Bundle = nil // what a read gives, which must not lose it
	must(t, s.UpdateRelease(ctx, r))
	if bundle, err := s.Bundle(ctx, "r"); err != nil || string(bundle) != "hunter2" {
		t.Errorf("bundle = %q %v", bundle, err)
	}
	if list, err := s.Releases(ctx, "x"); err != nil || len(list[0].Missing) != 1 {
		t.Errorf("releases = %+v %v", list, err)
	}
	if a, err := s.Account(ctx, "a"); err != nil || string(a.TOTPKey) != "hunter2" {
		t.Errorf("account = %+v %v", a, err)
	}
	notInClear(t, path)
	// A sealed secret means nothing elsewhere.
	if _, err := s.db.ExecContext(ctx, `UPDATE certificates SET key = (SELECT totp_key FROM accounts)`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Certificates(ctx); !errors.Is(err, vault.ErrKey) {
		t.Errorf("a secret was moved: %v", err)
	}
}

// Two administrators who remove each other at once: one must stay.
func TestAdministratorsCannotAllLeaveAtOnce(t *testing.T) {
	s, _ := temporary(t)
	ctx := t.Context()
	for _, id := range []string{"a", "b"} {
		must(t, s.CreateAccount(ctx, Account{ID: id, Name: id, Role: access.Admin, Password: "x", CreatedAt: created}, "", false))
	}
	failures := make(chan error, 2)
	go func() { failures <- s.DeleteAccount(context.WithoutCancel(ctx), "a") }()
	go func() { failures <- s.SetRole(context.WithoutCancel(ctx), "b", access.Viewer) }()
	first, second := <-failures, <-failures
	if (first == nil) == (second == nil) || !errors.Is(errors.Join(first, second), ErrLastAdmin) {
		t.Errorf("removals: %v, %v", first, second)
	}
}

func TestOnlyOneFirstAccount(t *testing.T) {
	s, _ := temporary(t)
	ctx := t.Context()
	must(t, s.CreateAccount(ctx, Account{ID: "a", Name: "a", Role: access.Admin, CreatedAt: created}, "", true))
	if err := s.CreateAccount(ctx, Account{ID: "b", Name: "b", Role: access.Admin, CreatedAt: created}, "", true); !errors.Is(err, ErrNotFirst) {
		t.Errorf("second first account: %v", err)
	}
	var n sql.NullString
	if err := s.db.QueryRowContext(ctx, `SELECT invitation FROM accounts`).Scan(&n); err != nil || n.Valid {
		t.Errorf("invitation = %v %v", n, err)
	}
}
