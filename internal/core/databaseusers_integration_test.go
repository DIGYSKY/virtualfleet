//go:build integration

package core

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/porttest"
)

// Users of the databases of the catalog, through the PgBouncer too, and through a backup.
func TestDatabaseUsersOfTheCatalogOnRealDocker(t *testing.T) {
	porttest.HTTPS(t)
	y := newYard(t)
	y.destinationAt("nas")
	ctx := t.Context()
	app := func(name, template string, answers map[string]string) string {
		name = y.project + "-" + name
		if _, err := y.InstallApp(ctx, InstallRequest{Project: y.project, Name: name, Template: template, Answers: answers}); err != nil {
			t.Fatal(err)
		}
		y.online(name, 1)
		return name
	}
	pg, maria := app("pg", "postgresql", map[string]string{"POOL": "true"}), app("maria", "mariadb", nil)
	user := func(app, name string, profile agent.DatabaseProfile, roles ...string) string {
		u, err := y.AddDatabaseUser(ctx, DatabaseUserRequest{App: app, Name: name, Profile: &profile, Roles: &roles})
		if err != nil {
			t.Fatal(err)
		}
		password, err := y.SecretValue(ctx, y.project, u.Secret)
		if err != nil {
			t.Fatal(err)
		}
		return password
	}
	// as connects from the network of the apps, as one of them does.
	as := func(app, host, name, password, sql string) (string, error) {
		args := []string{"exec", "-e", "PGPASSWORD=" + password, app + "-postgres", "psql", "-XAtq", "-v", "ON_ERROR_STOP=1", "-h", host, "-U", name, "app", "-c", sql}
		if app == maria {
			args = []string{"exec", "-e", "MYSQL_PWD=" + password, app + "-mariadb", "mariadb", "-N", "-B", "-h", host, "-u", name, "app", "-e", sql}
		}
		out, err := exec.Command("docker", args...).CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	for name, hosts := range map[string][]string{pg: {pg, pg + "-pool"}, maria: {maria}} {
		if _, err := y.AddDatabaseUser(ctx, DatabaseUserRequest{App: name, Name: "team", Role: true, Profile: new(agent.ReadProfile)}); err != nil {
			t.Fatal(err)
		}
		boss, reader := user(name, "boss", agent.OwnerProfile), user(name, "reader", agent.NoProfile, "team")
		if out, err := as(name, hosts[0], "boss", boss, "CREATE TABLE pets (a int)"); err != nil {
			t.Fatal(out)
		}
		for _, host := range hosts {
			if out, err := as(name, host, "boss", boss, "INSERT INTO pets VALUES (1)"); err != nil {
				t.Errorf("%s: %s", host, out)
			}
			if out, err := as(name, host, "reader", reader, "SELECT min(a) FROM pets"); err != nil || out != "1" {
				t.Errorf("%s: %s", host, out)
			}
			if out, err := as(name, host, "reader", reader, "DELETE FROM pets"); err == nil {
				t.Errorf("%s: a reader deletes: %s", host, out)
			}
		}
		if _, err := y.RenewDatabasePassword(ctx, name, "reader"); err != nil {
			t.Fatal(err)
		}
		renewed, _ := y.SecretValue(ctx, y.project, name+".reader")
		for _, host := range hosts {
			if out, err := as(name, host, "reader", reader, "SELECT 1"); err == nil {
				t.Errorf("%s: the former password works: %s", host, out)
			}
			if out, err := as(name, host, "reader", renewed, "SELECT 1"); err != nil {
				t.Errorf("%s: %s", host, out)
			}
		}

		service := name + "-" + map[string]string{pg: "postgres", maria: "mariadb"}[name]
		b := y.backup(service)
		if b.Export == nil || b.Export.Error != "" || b.Export.NoUsers != "" {
			t.Fatalf("export = %+v, %v", b.Export, b.Warnings)
		}
		if err := y.DeleteDatabaseUser(ctx, name, "reader", false, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := as(name, hosts[0], "reader", renewed, "SELECT 1"); err == nil {
			t.Error("a user that is gone still connects")
		}
		y.done(y.RestoreBackup(ctx, RestoreRequest{ID: b.ID, Export: true, Restart: true}))
		for _, host := range hosts {
			if out, err := as(name, host, "reader", renewed, "SELECT min(a) FROM pets"); err != nil || out != "1" {
				t.Errorf("%s: after the restore: %s", host, out)
			}
			if out, err := as(name, host, "boss", boss, "INSERT INTO pets VALUES (3)"); err != nil {
				t.Errorf("%s: after the restore: %s", host, out)
			}
		}
		if _, err := y.ChangeDatabaseUser(ctx, DatabaseUserRequest{App: name, Name: "reader", Disabled: new(true)}); err != nil {
			t.Fatal(err)
		}
		for _, host := range hosts {
			if out, err := as(name, host, "reader", renewed, "SELECT 1"); err == nil {
				t.Errorf("%s: a disabled user connects: %s", host, out)
			}
		}
	}
}
