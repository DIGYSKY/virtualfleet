package core

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/porttest"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// shelves plays the databases: what each container holds, and what was done to it.
type shelves struct {
	mu   sync.Mutex
	data map[string]string
	size string
	done []string
	fail string // an operation
}

func (n *node) databases() *shelves {
	s := &shelves{data: map[string]string{}, size: "1000"}
	n.ctrs.OnStream(func(name string, command []string, in io.Reader, out io.Writer) error {
		text, err := io.ReadAll(in)
		if err != nil {
			return err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		script, what := command[2], ""
		switch {
		case strings.Contains(script, "pg_isready") || strings.Contains(script, "VERBOSITY=terse"): // the profiles of its users
			return nil
		case strings.Contains(script, "pg_database_size"):
			_, err = io.WriteString(out, s.size+"\n")
			return err
		case strings.Contains(script, "pg_dump"):
			what = "read"
			_, err = io.WriteString(out, s.data[name])
		case strings.Contains(script, "DROP DATABASE"):
			what, s.data[name] = "empty", ""
		case strings.Contains(script, "pg_restore"):
			what, s.data[name] = "load", string(text)
		default:
			what = "run"
			s.data[name] += "+" + string(text)
		}
		s.done = append(s.done, what+" "+name)
		if s.fail == what {
			return errors.New("the database refused")
		}
		return err
	})
	return s
}

func (s *shelves) take() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.done
	s.done = nil
	return out
}

func (s *shelves) holds(name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data[name]
}

func (s *shelves) put(name, text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[name] = text
}

func (n *node) deploys(number, release int) App {
	n.t.Helper()
	n.pulled(number)
	name := fmt.Sprintf("web-pr-%d", number)
	a := n.settled(name, release)
	if a.Live == nil || a.Live.Number != release {
		n.t.Fatalf("release = %+v\n%s", a.Latest, n.appLog(name, release))
	}
	return a
}

// linkedPreviews puts online web, which uses data and cache, with a pull request.
func linkedPreviews(t *testing.T) (*node, *sourcetest.Forge, *shelves) {
	t.Helper()
	porttest.HTTPS(t)
	n, f := newRegistrarNode(t), sourcetest.New(t)
	n.project("shop")
	n.install("data", "postgresql", InstallRequest{})
	n.install("cache", "valkey", InstallRequest{})
	n.proposes(f, map[string]string{"Dockerfile": "FROM scratch"}, AppRequest{Links: &[]AppLinkRequest{{App: "data"}, {App: "cache"}}})
	s := n.databases()
	s.put("data-postgres", "customers")
	push(f, "cart", nil)
	f.Propose(sourcetest.Pull{Number: 4, Branch: "cart"})
	return n, f, s
}

func TestAPreviewHasADatabaseOfItsOwn(t *testing.T) {
	n, f, s := linkedPreviews(t)
	p := n.previews(PreviewsRequest{On: new(true), Domain: new(previewDomain)})
	if len(p.Missing) != 0 || len(p.Databases) != 1 || p.Databases[0].Name != "data" || p.Databases[0].Mode != store.EmptyData || !p.Databases[0].Renew {
		t.Fatalf("previews = %+v", p)
	}
	n.deploys(4, 1)
	own, app := n.get("web-pr-4").Spec, n.get("web").Spec
	if !strings.HasSuffix(own.Env["DATABASE_URL"], "@web-pr-4-data:5432/app") || own.Env["PGPASSWORD"] == "" || own.Env["PGPASSWORD"] == app.Env["PGPASSWORD"] {
		t.Errorf("variables = %v", own.Env)
	}
	if !strings.Contains(own.Env["REDIS_URL"], "@web-pr-4-cache:6379") || !slices.Equal(own.NICs, []string{"web-pr-4-data", "web-pr-4-cache"}) {
		t.Errorf("spec = %+v", own)
	}
	database := n.get("web-pr-4-data-postgres")
	if database.Group != "shop-previews" || database.Spec.Memory > previewMemory || database.Spec.VCPU > previewVCPU {
		t.Errorf("database = %s %+v", database.Group, database.Spec)
	}
	if projects, err := n.Projects(t.Context()); err != nil || len(projects[0].Apps) != 3 {
		t.Errorf("the project shows what is for its previews: %+v %v", projects, err)
	}
	if got := s.take(); !slices.Equal(got, []string{"empty web-pr-4-data-postgres"}) {
		t.Errorf("done = %v", got)
	}

	// It begins again with each version, unless someone wants it to stay.
	push(f, "cart", nil)
	n.deploys(4, 2)
	n.previews(PreviewsRequest{Databases: []PreviewDatabaseRequest{{Name: "data", Renew: new(false)}}})
	push(f, "cart", nil)
	n.deploys(4, 3)
	if got := s.take(); !slices.Equal(got, []string{"empty web-pr-4-data-postgres"}) {
		t.Errorf("done = %v", got)
	}

	// Nobody changes it by hand, nor uses it elsewhere.
	_, err := n.ChangeApp(t.Context(), AppRequest{Name: "web-pr-4-data", Keep: new(3)})
	n.refuses(instance.CodeInvalid, "made for a preview", err)
	_, err = n.ChangeApp(t.Context(), AppRequest{Name: "web", Links: &[]AppLinkRequest{{App: "web-pr-4-data"}}})
	n.refuses(instance.CodeInvalid, "made for a preview", err)

	if err := n.DeletePreview(t.Context(), "web", "4"); err != nil {
		t.Fatal(err)
	}
	if n.exists("web-pr-4") || n.exists("web-pr-4-data") || n.exists("web-pr-4-cache") || !n.exists("data") {
		t.Error("the databases of the preview do not go away with it")
	}
	if s.holds("data-postgres") != "customers" {
		t.Error("the data of the app changed")
	}
}

func TestCopyOfProductionForAPreview(t *testing.T) {
	n, f, s := linkedPreviews(t)
	n.previews(PreviewsRequest{On: new(true), Domain: new(previewDomain), Databases: []PreviewDatabaseRequest{
		{Name: "data", Mode: new(store.ProductionData), Clean: new("no names")},
	}})
	n.deploys(4, 1)
	const own = "web-pr-4-data-postgres"
	if got := s.holds(own); got != "customers+no names" {
		t.Errorf("data = %q", got)
	}
	s.take()

	// The copy stays with the commits, until someone asks for another.
	s.put(own, "tried")
	push(f, "cart", nil)
	n.deploys(4, 2)
	if got := s.holds(own); got != "tried" || len(s.take()) != 0 {
		t.Errorf("data = %q", got)
	}
	if _, err := n.StartPreview(t.Context(), "web", "4", true); err != nil {
		t.Fatal(err)
	}
	if a := n.settled("web-pr-4", 3); a.Live.Number != 3 || s.holds(own) != "customers+no names" {
		t.Errorf("release = %+v, data = %q", a.Latest, s.holds(own))
	}
	if i := n.get("web-pr-4"); i.State != instance.Running {
		t.Errorf("the preview stays %s after the copy", i.State)
	}

	// What could not be cleaned does not stay, nor what is too large.
	s.mu.Lock()
	s.fail = "run"
	s.mu.Unlock()
	if _, err := n.StartPreview(t.Context(), "web", "4", true); err != nil {
		t.Fatal(err)
	}
	if a := n.settled("web-pr-4", 4); a.Latest.Status != store.ReleaseFailed || s.holds(own) != "" {
		t.Errorf("release = %+v, data = %q", a.Latest, s.holds(own))
	}
	s.mu.Lock()
	s.fail, s.size = "", fmt.Sprint(int64(6)<<30)
	s.mu.Unlock()
	push(f, "cart", nil)
	n.pulled(4)
	if a := n.settled("web-pr-4", 5); !strings.Contains(a.Latest.Error, "stop at 5120 MiB") {
		t.Errorf("release = %+v", a.Latest)
	}
	if s.holds("data-postgres") != "customers" {
		t.Error("the data of the app changed")
	}
}

func TestStagingDataOfThePreviews(t *testing.T) {
	n, f, s := linkedPreviews(t)
	ctx := t.Context()
	ask := func(name string, mode store.PreviewData, from string) error {
		_, err := n.ChangePreviews(ctx, "web", PreviewsRequest{On: new(true), Domain: new(previewDomain), Databases: []PreviewDatabaseRequest{{Name: name, Mode: &mode, From: &from}}})
		return err
	}
	n.refuses(instance.CodeInvalid, "must never write", ask("data", store.StagingData, "data"))
	n.refuses(instance.CodeInvalid, "not the same kind", ask("data", store.StagingData, "cache"))
	n.refuses(instance.CodeInvalid, "say which app", ask("data", store.StagingData, ""))
	n.refuses(instance.CodeInvalid, "has no database", ask("cache", store.EmptyData, ""))
	n.install("staging", "postgresql", InstallRequest{})
	s.put("staging-postgres", "samples")
	if err := ask("data", store.StagingData, "staging"); err != nil {
		t.Fatal(err)
	}
	n.deploys(4, 1)
	spec := n.get("web-pr-4").Spec
	if !strings.HasSuffix(spec.Env["DATABASE_URL"], "@staging:5432/app") || !slices.Contains(spec.NICs, "staging") || n.exists("web-pr-4-data") {
		t.Errorf("spec = %+v", spec)
	}
	_, err := n.DeleteApp(ctx, "staging", false)
	n.refuses(instance.CodeInvalid, "staging data", err)
	_, err = n.ChangeApp(ctx, AppRequest{Name: "web", Links: &[]AppLinkRequest{{App: "staging"}}})
	n.refuses(instance.CodeInvalid, "cannot use it too", err)
	if got := s.take(); len(got) != 0 {
		t.Errorf("done = %v", got)
	}

	// Then a copy of it for each.
	if err := ask("data", store.StagingCopy, "staging"); err != nil {
		t.Fatal(err)
	}
	push(f, "cart", nil)
	n.deploys(4, 2)
	spec = n.get("web-pr-4").Spec
	if !strings.HasSuffix(spec.Env["DATABASE_URL"], "@web-pr-4-data:5432/app") || slices.Contains(spec.NICs, "staging") || s.holds("web-pr-4-data-postgres") != "samples" {
		t.Errorf("spec = %+v, data = %q", spec, s.holds("web-pr-4-data-postgres"))
	}
	if err := n.DeletePreview(ctx, "web", "4"); err != nil {
		t.Fatal(err)
	}
	if !n.exists("staging") || s.holds("staging-postgres") != "samples" {
		t.Error("the staging data are gone")
	}
}

func TestAScriptFillsThePreview(t *testing.T) {
	n, f, s := linkedPreviews(t)
	n.previews(PreviewsRequest{On: new(true), Domain: new(previewDomain), Databases: []PreviewDatabaseRequest{
		{Name: "data", Mode: new(store.ScriptData), Script: new("db/seed.sql")},
	}})
	n.pulled(4)
	if a := n.settled("web-pr-4", 1); !strings.Contains(a.Latest.Error, `no file "db/seed.sql"`) {
		t.Fatalf("release = %+v", a.Latest)
	}
	push(f, "cart", map[string]string{"db/seed.sql": "pets"})
	n.deploys(4, 2)
	if got := s.holds("web-pr-4-data-postgres"); got != "+pets" {
		t.Errorf("data = %q", got)
	}
}

func TestDatabaseOfAStackInAPreview(t *testing.T) {
	porttest.HTTPS(t)
	n, f := newRegistrarNode(t), sourcetest.New(t)
	file := "services:\n  web:\n    build: .\n    depends_on: [db]\n  worker:\n    image: busybox:1\n    depends_on: [db]\n  db:\n    image: postgres:18\n    volumes: [\"data:/var/lib/postgresql\"]\nvolumes:\n  data:\n"
	n.proposes(f, map[string]string{"compose.yaml": file, "Dockerfile": "FROM scratch"}, AppRequest{Compose: new("compose.yaml"), Service: new("web")})
	s := n.databases()
	s.put("web-db", "customers")
	push(f, "cart", nil)
	f.Propose(sourcetest.Pull{Number: 4, Branch: "cart"})
	p := n.previews(PreviewsRequest{On: new(true), Domain: new(previewDomain)})
	if len(p.Databases) != 1 || p.Databases[0].Name != "compose/db" {
		t.Fatalf("databases = %+v", p.Databases)
	}
	n.deploys(4, 1)
	first := n.get("web-pr-4-db").ID
	push(f, "cart", nil)
	n.deploys(4, 2)
	second := n.get("web-pr-4-db").ID
	if first == second || len(s.take()) != 0 {
		t.Error("the database is not a new one")
	}
	_, err := n.ChangePreviews(t.Context(), "web", PreviewsRequest{Databases: []PreviewDatabaseRequest{{Name: "compose/db", Mode: new(store.StagingData)}}})
	n.refuses(instance.CodeInvalid, "in the file of Compose", err)
	n.previews(PreviewsRequest{Databases: []PreviewDatabaseRequest{{Name: "compose/db", Mode: new(store.ProductionData)}}})
	push(f, "cart", nil)
	n.deploys(4, 3)
	if got := s.holds("web-pr-4-db"); got != "customers" || n.get("web-pr-4-db").ID != second {
		t.Errorf("data = %q", got)
	}
	for _, name := range []string{"web-pr-4-web", "web-pr-4-worker"} {
		if i := n.get(name); i.State != instance.Running {
			t.Errorf("%s stays %s after the copy", name, i.State)
		}
	}
}
