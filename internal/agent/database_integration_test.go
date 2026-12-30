//go:build integration

package agent

import (
	"bytes"
	"cmp"
	"os/exec"
	"strings"
	"testing"
)

// The scripts of the databases, in the official images. The path through Docker is the one
// of the tests of the previews.
func TestDatabaseScriptsOnRealDocker(t *testing.T) {
	const awkward = `it's-"odd"`
	for _, one := range []struct {
		image  string
		engine DatabaseEngine
		env    []string
		newer  string // the image that takes the data, when it is another one
	}{
		{"postgres:17-alpine", PostgreSQL, []string{"POSTGRES_USER=eve", "POSTGRES_PASSWORD=x"}, "postgres:18.7-trixie"},
		{"postgres:18.7-trixie", PostgreSQL, []string{"POSTGRES_USER=dora", "POSTGRES_DB=" + awkward, "POSTGRES_PASSWORD=x"}, ""},
		{"postgres:18.7-trixie", PostgreSQL, []string{"POSTGRES_PASSWORD=x"}, ""},
		{"mysql:8.4", MariaDB, []string{"MYSQL_DATABASE=app", "MYSQL_ROOT_PASSWORD=x"}, ""},
		{"mariadb:12.3.4-noble", MariaDB, []string{"MARIADB_DATABASE=app", "MARIADB_ROOT_PASSWORD=" + awkward}, ""},
		{"mariadb:12.3.4-noble", MariaDB, []string{"MARIADB_RANDOM_ROOT_PASSWORD=1", "MARIADB_DATABASE=app", "MARIADB_USER=dora", "MARIADB_PASSWORD=x"}, ""},
	} {
		t.Run(one.image+" "+one.env[0], func(t *testing.T) {
			t.Parallel()
			start := func(image string) string {
				args := []string{"run", "-d", "--rm"}
				for _, e := range one.env {
					args = append(args, "-e", e)
				}
				out, err := exec.Command("docker", append(args, image)...).Output()
				if err != nil {
					t.Fatal(err)
				}
				id := strings.TrimSpace(string(out))
				t.Cleanup(func() { _ = exec.Command("docker", "rm", "-fv", id).Run() })
				return id
			}
			run := func(id, script, in string) (string, error) {
				cmd := exec.Command("docker", "exec", "-i", id, "sh", "-c", script)
				var out, failure bytes.Buffer
				cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(in), &out, &failure
				err := cmd.Run()
				if err != nil {
					t.Log(failure.String())
				}
				return out.String(), err
			}
			must := func(id, script, in string) string {
				t.Helper()
				out, err := run(id, script, in)
				if err != nil {
					t.Fatal(err)
				}
				return out
			}
			s := databases[one.engine]
			from, to := start(one.image), start(cmp.Or(one.newer, one.image))
			must(from, s.wait, "")
			must(to, s.wait, "")
			must(from, s.run, "CREATE TABLE pets (name varchar(20)); INSERT INTO pets VALUES ('Rex');")
			must(to, s.run, "CREATE TABLE pets (old int);")
			if size := strings.TrimSpace(must(from, s.size, "")); size == "" || size == "0" {
				t.Errorf("size = %q", size)
			}
			for range 2 { // once more over the first
				must(to, s.empty, "")
				must(to, s.load, must(from, s.dump, ""))
			}
			must(to, s.run, "INSERT INTO pets VALUES ('Tom');")
			count := func(id string, want string) {
				t.Helper()
				if out := must(id, s.run, "SELECT count(*) FROM pets;"); !strings.Contains(out, want) {
					t.Errorf("rows = %s, want %s", out, want)
				}
			}
			count(from, "1")
			count(to, "2")
			if _, err := run(to, s.run, "SELECT nothing FROM nowhere; CREATE TABLE late (a int);"); err == nil {
				t.Error("a script that fails is taken for one that worked")
			}
			must(to, s.empty, "")
			if _, err := run(to, s.run, "SELECT * FROM pets;"); err == nil {
				t.Error("the database is not empty")
			}

			// What a backup keeps goes in another database, then takes its place.
			export := must(from, s.export, "")
			must(to, s.run, "CREATE TABLE old (a int);")
			for range 2 {
				must(to, s.restore, export)
				count(to, "1")
			}
			if _, err := run(to, s.run, "SELECT * FROM old;"); err == nil {
				t.Error("what was there is still there")
			}
			if _, err := run(to, s.restore, export[:len(export)/2]); err == nil {
				t.Error("half an export was accepted")
			}
			if s.keeps {
				count(to, "1")
			}
		})
	}
}
