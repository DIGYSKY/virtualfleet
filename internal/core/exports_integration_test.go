//go:build integration

package core

import (
	"os/exec"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/porttest"
)

// The export of a database goes into a newer version, which cannot read the files.
func TestExportsOnRealDocker(t *testing.T) {
	porttest.HTTPS(t)
	y := newYard(t)
	y.destinationAt("nas")
	name := func(version string) string { return y.project + "-pg" + version }
	sql := func(version, query string) string {
		return y.in(name(version), `psql -U app -v ON_ERROR_STOP=1 -Atc "`+query+`"`)
	}
	for version, image := range map[string]string{"17": "postgres:17-alpine", "18": "postgres:18.7-trixie"} {
		y.done(y.Create(t.Context(), CreateRequest{Name: name(version), Kind: instance.Container, Spec: instance.Spec{
			Image: image, Env: map[string]string{"POSTGRES_USER": "app", "POSTGRES_PASSWORD": "x"}, BackupExport: "postgresql",
		}}))
		y.eventually(image+" answers", func() bool {
			return exec.Command("docker", "exec", name(version), "pg_isready", "-h", "127.0.0.1", "-U", "app").Run() == nil
		})
	}
	sql("17", "CREATE TABLE pets (name text); INSERT INTO pets VALUES ('Rex')")
	sql("18", "CREATE TABLE old (a int)")
	b := y.backup(name("17"))
	if b.Export == nil || b.Export.Error != "" || b.Export.Size == 0 {
		t.Fatalf("export = %+v, %v", b.Export, b.Warnings)
	}
	sql("17", "DROP TABLE pets")
	for _, version := range []string{"18", "17"} {
		y.done(y.RestoreBackup(t.Context(), RestoreRequest{ID: b.ID, Export: true, Into: name(version), Restart: true}))
		if got := sql(version, "SELECT (SELECT name FROM pets), to_regclass('old')"); got != "Rex|" {
			t.Errorf("version %s has %q", version, got)
		}
	}
	// Those of before are still in the safety backups, whose export comes back too.
	for _, s := range y.backups() {
		if s.Instance == name("18") {
			y.done(y.RestoreBackup(t.Context(), RestoreRequest{ID: s.ID, Export: true, Restart: true}))
		}
	}
	if got := sql("18", "SELECT to_regclass('old'), to_regclass('pets')"); got != "old|" {
		t.Errorf("after going back: %q", got)
	}
}
