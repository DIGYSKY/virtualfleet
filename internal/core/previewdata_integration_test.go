//go:build integration

package core

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/driver/docker"
	"github.com/DIGYSKY/virtualfleet/internal/forge"
	"github.com/DIGYSKY/virtualfleet/internal/porttest"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// listens keeps a container of Debian or Ubuntu there, on the port of the app.
const listens = "CMD [\"perl\", \"-MIO::Socket::INET\", \"-e\", \"my $s = IO::Socket::INET->new(LocalPort => 8080, Listen => 9, ReuseAddr => 1); while (my $c = $s->accept) { close $c }\"]\n"

// yard is a node on a real Docker, with a repository and names that nothing else has.
type yard struct {
	*node
	f       *sourcetest.Forge
	project string
}

// done waits for an operation that must succeed.
func (y *yard) done(op Operation, err error) {
	y.t.Helper()
	if err == nil {
		op, err = y.Operation(y.t.Context(), op.ID, time.Minute)
	}
	if err != nil || !op.Done() || op.Error != "" {
		y.t.Fatalf("%s: %s %v", op.Action, op.Error, err)
	}
}

func newYard(t *testing.T) *yard {
	t.Helper()
	engine, err := docker.New("")
	if err != nil {
		t.Fatal(err)
	}
	y := &yard{node: newRegistrarNode(t), f: sourcetest.New(t), project: fmt.Sprintf("it%d", time.Now().UnixNano()%1e9)}
	y.shutdown()
	y.engine = engine
	y.boot()
	t.Cleanup(func() { // only what has the name of this test
		for _, what := range [][2]string{{"ps -aq", "rm -fv"}, {"volume ls -q", "volume rm"}, {"network ls -q", "network rm"}} {
			out, _ := exec.Command("docker", append(strings.Fields(what[0]), "--filter", "name="+y.project)...).Output()
			for id := range strings.FieldsSeq(string(out)) {
				_ = exec.Command("docker", append(strings.Fields(what[1]), id)...).Run()
			}
		}
		for _, of := range []string{"", "/*"} { // the services of a file are one level lower
			out, _ := exec.Command("docker", "images", "--format", "{{.Repository}}:{{.Tag}}", "--filter", "reference=localhost/virtualfleet/"+y.project+"*"+of).Output()
			for image := range strings.FieldsSeq(string(out)) {
				_ = exec.Command("docker", "rmi", image).Run()
			}
		}
	})
	if _, err := y.CreateProject(t.Context(), ProjectRequest{Name: y.project}); err != nil {
		t.Fatal(err)
	}
	if _, err := y.SetForge(t.Context(), "home", forge.Account{Kind: forge.Gitea, URL: y.f.URL, Token: sourcetest.Token}); err != nil {
		t.Fatal(err)
	}
	return y
}

func (y *yard) online(name string, number int) {
	y.t.Helper()
	defer func(start time.Time) { y.t.Logf("%s %d: %.1fs", name, number, time.Since(start).Seconds()) }(time.Now())
	for deadline := time.Now().Add(40 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		_, r, err := y.findRelease(y.t.Context(), name, number)
		switch {
		case err == nil && r.Status == store.ReleaseLive:
			return
		case err == nil && r.Status.Done(), time.Now().After(deadline):
			y.t.Fatalf("%s %d = %+v, %v\n%s", name, number, r, err, y.appLog(name, number))
		}
	}
}

func (y *yard) look() {
	y.t.Helper()
	if err := y.watcher.round(y.t.Context()); err != nil {
		y.t.Fatal(err)
	}
}

func (y *yard) in(container, script string) string {
	y.t.Helper()
	out, err := exec.Command("docker", "exec", container, "sh", "-c", script).CombinedOutput()
	if err != nil {
		y.t.Fatalf("%s in %s: %v %s", script, container, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (y *yard) install(name string) string {
	y.t.Helper()
	name = y.project + "-" + name
	if _, err := y.InstallApp(y.t.Context(), InstallRequest{Project: y.project, Name: name, Template: "postgresql"}); err != nil {
		y.t.Fatal(err)
	}
	y.online(name, 1)
	return name
}

// deploy puts an app of the repository dora/web online, then its preview.
func (y *yard) deploy(files map[string]string, req AppRequest, rules PreviewsRequest) (web, child string) {
	y.t.Helper()
	web = y.project + "-web"
	y.f.Repository("dora/web", files)
	req.Project, req.Name, req.Repository, req.Trigger = y.project, web, new(y.f.URL+"/dora/web"), new(store.Manual)
	req.Forge, req.Port = new("home"), new(uint16(8080))
	if _, err := y.CreateApp(y.t.Context(), req); err != nil {
		y.t.Fatal(err)
	}
	y.online(web, 1)
	push(y.f, "cart", nil)
	y.f.Propose(sourcetest.Pull{Number: 4, Branch: "cart"})
	rules.On, rules.Domain = new(true), new(previewDomain)
	if _, err := y.ChangePreviews(y.t.Context(), web, rules); err != nil {
		y.t.Fatal(err)
	}
	return web, web + "-pr-4"
}

func TestPreviewDataOnRealDocker(t *testing.T) {
	porttest.HTTPS(t)
	y := newYard(t)
	const names = `psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -Atc "SELECT string_agg(name, ',' ORDER BY name) FROM people"`
	add := func(container, name string) {
		y.in(container, `psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -qc "INSERT INTO people VALUES ('`+name+`')"`)
	}
	data, staging := y.install("data"), y.install("staging")
	for name, who := range map[string]string{data: "customer", staging: "sample"} {
		y.in(name+"-postgres", `psql -U app -d app -v ON_ERROR_STOP=1 -qc "CREATE TABLE people (name text PRIMARY KEY); INSERT INTO people VALUES ('`+who+`')"`)
	}
	key := func(mode store.PreviewData) []PreviewDatabaseRequest {
		return []PreviewDatabaseRequest{{Name: data, Mode: &mode}}
	}
	rules := key(store.ProductionData)
	rules[0].Clean = new("UPDATE people SET name = 'nobody'")
	web, child := y.deploy(
		map[string]string{"Dockerfile": "FROM postgres:18.7-trixie\nSTOPSIGNAL SIGKILL\n" + listens + "", "db/seed.sql": "CREATE TABLE people (name text);\nINSERT INTO people VALUES ('seed');\n"},
		AppRequest{Links: &[]AppLinkRequest{{App: data}}}, PreviewsRequest{Databases: rules},
	)
	number := 0
	next := func(rules []PreviewDatabaseRequest) {
		t.Helper()
		if number > 0 {
			if _, err := y.ChangePreviews(t.Context(), web, PreviewsRequest{Databases: rules}); err != nil {
				t.Fatal(err)
			}
			push(y.f, "cart", nil)
		}
		number++
		y.look()
		y.online(child, number)
	}
	holds := func(want string) {
		t.Helper()
		if got := y.in(child, names); got != want {
			t.Errorf("version %d: the preview has %q, want %q", number, got, want)
		}
		if got := y.in(web, names); got != "customer" {
			t.Errorf("version %d: the app has %q", number, got)
		}
	}

	next(nil) // a copy of production, cleaned
	holds("nobody")
	add(child, "tried")
	if out, err := exec.Command("docker", "exec", child, "pg_isready", "-t", "2", "-h", data).CombinedOutput(); err == nil {
		t.Errorf("the preview reaches the database of the app: %s", out)
	}
	next(nil) // which stays
	holds("nobody,tried")

	next([]PreviewDatabaseRequest{{Name: data, Mode: new(store.ScriptData), Script: new("db/seed.sql")}})
	holds("seed")

	next(key(store.EmptyData))
	if got := y.in(child, `psql "$DATABASE_URL" -Atc "SELECT count(*) FROM pg_tables WHERE schemaname = 'public'"`); got != "0" {
		t.Errorf("the new database has %s tables", got)
	}

	shared := key(store.StagingCopy)
	shared[0].From, shared[0].Clean = &staging, new("") // the script stays from one mode to the next
	next(shared)
	add(child, "mine")
	holds("mine,sample")
	next(key(store.StagingData)) // the data that all share
	add(child, "ours")
	holds("ours,sample")

	if err := y.DeletePreview(t.Context(), web, "4"); err != nil {
		t.Fatal(err)
	}
	if got := y.in(staging+"-postgres", `psql -U app -d app -Atc "SELECT count(*) FROM people"`); got != "2" {
		t.Errorf("the staging data changed: %s", got)
	}
	y.eventually("the end of what was made for the preview", func() bool {
		out, _ := exec.Command("docker", "volume", "ls", "-q", "--filter", "name="+child).Output()
		return len(out) == 0
	})
}

func TestPreviewOfAStackOnRealDocker(t *testing.T) {
	porttest.HTTPS(t)
	y := newYard(t)
	file := `services:
  web:
    build: .
    depends_on:
      db: { condition: service_healthy }
  db:
    image: mariadb:12.3.4-noble
    environment: { MARIADB_DATABASE: app, MARIADB_USER: app, MARIADB_PASSWORD: app, MARIADB_ROOT_PASSWORD: root }
    volumes: ["data:/var/lib/mysql"]
    healthcheck: { test: ["CMD", "healthcheck.sh", "--connect", "--innodb_initialized"], interval: 1s, retries: 60 }
volumes:
  data:
`
	const sql = `mariadb -h db -u app -papp app -Nre `
	files := map[string]string{"compose.yaml": file, "Dockerfile": "FROM mariadb:12.3.4-noble\nSTOPSIGNAL SIGKILL\nENTRYPOINT []\n" + listens + ""}
	web, child := y.deploy(files, AppRequest{Compose: new("compose.yaml"), Service: new("web")}, PreviewsRequest{})
	y.in(web+"-web", sql+`"CREATE TABLE people (name varchar(20)); INSERT INTO people VALUES ('customer')"`)
	y.look()
	y.online(child, 1)
	if got := y.in(child+"-web", sql+`"SHOW TABLES"`); got != "" {
		t.Errorf("the preview begins with %q", got)
	}
	if _, err := y.ChangePreviews(t.Context(), web, PreviewsRequest{Databases: []PreviewDatabaseRequest{{Name: "compose/db", Mode: new(store.ProductionData)}}}); err != nil {
		t.Fatal(err)
	}
	push(y.f, "cart", nil)
	y.look()
	y.online(child, 2)
	if got := y.in(child+"-web", sql+`"INSERT INTO people VALUES ('tried'); SELECT count(*) FROM people"`); got != "2" {
		t.Errorf("the preview has %q", got)
	}
	if got := y.in(web+"-web", sql+`"SELECT name FROM people"`); got != "customer" {
		t.Errorf("the app has %q", got)
	}
}
