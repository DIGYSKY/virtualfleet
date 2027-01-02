package core

import (
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/agent/agenttest"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
)

func TestUsersOfADatabase(t *testing.T) {
	n, f := newRegistrarNode(t), sourcetest.New(t)
	n.project("shop")
	n.install("data", "postgresql", InstallRequest{})
	n.install("cache", "valkey", InstallRequest{})
	r, ctx := agenttest.NewRoll("app"), t.Context()
	n.ctrs.OnStream(r.Stream)

	profile := agent.ReadProfile
	if _, err := n.AddDatabaseUser(ctx, DatabaseUserRequest{App: "data", Name: "team", Role: true, Profile: &profile}); err != nil {
		t.Fatal(err)
	}
	u, err := n.AddDatabaseUser(ctx, DatabaseUserRequest{App: "data", Name: "lea", Profile: new(agent.WriteProfile), Roles: &[]string{"team"}})
	if err != nil || u.Secret != "data.lea" || u.Profile != agent.WriteProfile || !slices.Equal(u.Roles, []string{"team"}) {
		t.Fatalf("lea = %+v, %v", u, err)
	}
	password, err := n.SecretValue(ctx, "shop", "data.lea")
	if err != nil || len(password) < 20 || strings.Contains(r.Last(), password) {
		t.Errorf("password = %q, %v, said = %s", password, err, r.Last())
	}
	got, err := n.DatabaseUsers(ctx, "data")
	if err != nil || got.Database != "app" || got.Engine != agent.PostgreSQL || len(got.Users) != 2 || len(got.Roles) != 1 || got.Roles[0].Profile != agent.ReadProfile {
		t.Errorf("users = %+v, %v", got, err)
	}

	// What cannot be made.
	for name, c := range map[string]struct {
		req  DatabaseUserRequest
		code instance.Code
	}{
		"taken":       {DatabaseUserRequest{App: "data", Name: "lea"}, instance.CodeNameTaken},
		"of a role":   {DatabaseUserRequest{App: "data", Name: "team"}, instance.CodeNameTaken},
		"reserved":    {DatabaseUserRequest{App: "data", Name: "pg_read"}, instance.CodeInvalid},
		"ours":        {DatabaseUserRequest{App: "data", Name: "virtualfleet_read"}, instance.CodeInvalid},
		"odd":         {DatabaseUserRequest{App: "data", Name: "Léa"}, instance.CodeInvalid},
		"no role":     {DatabaseUserRequest{App: "data", Name: "tom", Roles: &[]string{"ghosts"}}, instance.CodeNotFound},
		"twice":       {DatabaseUserRequest{App: "data", Name: "tom", Roles: &[]string{"team", "team"}}, instance.CodeInvalid},
		"no profile":  {DatabaseUserRequest{App: "data", Name: "tom", Profile: new(agent.DatabaseProfile("god"))}, instance.CodeInvalid},
		"no database": {DatabaseUserRequest{App: "cache", Name: "tom"}, instance.CodeInvalid},
		"no app":      {DatabaseUserRequest{App: "ghost", Name: "tom"}, instance.CodeNotFound},
	} {
		if _, err := n.AddDatabaseUser(ctx, c.req); codeOf(err) != c.code {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A database that refuses leaves no secret behind, and the earlier password.
	r.Refuse(true)
	if _, err := n.AddDatabaseUser(ctx, DatabaseUserRequest{App: "data", Name: "tom"}); err == nil || !strings.Contains(err.Error(), "not today") {
		t.Errorf("a refusal gives %v", err)
	}
	if _, err := n.SecretValue(ctx, "shop", "data.tom"); codeOf(err) != instance.CodeNotFound {
		t.Errorf("the secret of nobody: %v", err)
	}
	if _, err := n.RenewDatabasePassword(ctx, "data", "lea"); err == nil {
		t.Error("the refusal was lost")
	}
	if now, _ := n.SecretValue(ctx, "shop", "data.lea"); now != password {
		t.Error("the password that works was lost")
	}
	r.Refuse(false)

	// An app that uses it.
	a := n.proposes(f, map[string]string{"Dockerfile": "FROM scratch"}, AppRequest{Links: &[]AppLinkRequest{{App: "data", User: "lea"}}})
	env := n.get(a.Name).Spec.Env
	if env["DATABASE_URL"] != "postgresql://lea:"+password+"@data:5432/app" || env["PGUSER"] != "lea" || env["PGPASSWORD"] != password {
		t.Errorf("variables = %v", env)
	}
	if got, _ := n.App(ctx, a.Name); len(got.Links) != 1 || got.Links[0].User != "lea" {
		t.Errorf("links = %+v", got.Links)
	}
	if _, err := n.ChangeApp(ctx, AppRequest{Name: a.Name, Links: &[]AppLinkRequest{{App: "data", User: "nobody"}}}); err == nil {
		t.Error("an app is linked with a user whose password nobody knows")
	}
	if _, err := n.ChangeApp(ctx, AppRequest{Name: a.Name, Links: &[]AppLinkRequest{{App: "cache", User: "lea"}}}); err == nil {
		t.Error("a user of something without users")
	}
	secret, err := n.Secret(ctx, "shop", "data.lea")
	if err != nil || len(secret.Uses) != 1 || secret.Uses[0].App != a.Name || secret.Uses[0].Stale || !slices.Equal(secret.Uses[0].Variables, []string{"DATABASE_URL", "PGPASSWORD"}) {
		t.Errorf("secret = %+v, %v", secret, err)
	}
	if err := n.DeleteDatabaseUser(ctx, "data", "lea", false, ""); codeOf(err) != instance.CodeInUse {
		t.Errorf("the user of an app: %v", err)
	}
	if u, err = n.RenewDatabasePassword(ctx, "data", "lea"); err != nil || !slices.Equal(u.Apps, []string{a.Name}) {
		t.Errorf("renewed = %+v, %v", u, err)
	}
	renewed, _ := n.SecretValue(ctx, "shop", "data.lea")
	if secret, _ = n.Secret(ctx, "shop", "data.lea"); renewed == password || len(secret.Uses) != 1 || !secret.Uses[0].Stale {
		t.Errorf("after a new password: %+v", secret)
	}
	if _, err := n.Relaunch(ctx, RelaunchRequest{Group: "shop", Name: "data.lea", Restart: true}); err != nil {
		t.Fatal(err)
	}
	n.settled(a.Name, 2)
	if env = n.get(a.Name).Spec.Env; env["PGPASSWORD"] != renewed {
		t.Errorf("the app keeps %v", env)
	}
	if secret, _ = n.Secret(ctx, "shop", "data.lea"); secret.Uses[0].Stale {
		t.Error("the app has the new password, and is said to be late")
	}
	if _, err := n.ChangeApp(ctx, AppRequest{Name: a.Name, Links: &[]AppLinkRequest{{App: "data"}}}); err != nil {
		t.Fatal(err)
	}

	// The main one stays, and a user who owns something does not take it away.
	for _, err := range []error{
		n.DeleteDatabaseUser(ctx, "data", "app", false, ""),
		func() error { _, err := n.RenewDatabasePassword(ctx, "data", "app"); return err }(),
		func() error {
			_, err := n.ChangeDatabaseUser(ctx, DatabaseUserRequest{App: "data", Name: "app", Disabled: new(true)})
			return err
		}(),
	} {
		if codeOf(err) != instance.CodeProtected {
			t.Errorf("the main user: %v", err)
		}
	}
	r.Set("lea", "owns", 2)
	for _, to := range []string{"", "lea", "ghost"} {
		if err := n.DeleteDatabaseUser(ctx, "data", "lea", false, to); err == nil {
			t.Errorf("deleted, with what it owns given to %q", to)
		}
	}
	if err := n.DeleteDatabaseUser(ctx, "data", "lea", true, "app"); codeOf(err) != instance.CodeNotFound {
		t.Errorf("a user is not a role: %v", err)
	}
	if err := n.DeleteDatabaseUser(ctx, "data", "lea", false, "app"); err != nil || !strings.Contains(r.Last(), `REASSIGN OWNED BY "lea" TO "app"`) {
		t.Errorf("deleted: %v, %s", err, r.Last())
	}
	if _, err := n.SecretValue(ctx, "shop", "data.lea"); codeOf(err) != instance.CodeNotFound {
		t.Errorf("its secret stays: %v", err)
	}
	if err := n.DeleteDatabaseUser(ctx, "data", "team", true, ""); err != nil {
		t.Error(err)
	}
}
