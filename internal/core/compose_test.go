package core

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const shopFile = `
services:
  web:
    build: .
    depends_on:
      db: {condition: service_healthy}
      migrate: {condition: service_completed_successfully}
    environment:
      DB: postgres://app:${PASSWORD}@db/app
      MODE: ${MODE:-live}
    volumes: ["./site.conf:/etc/site.conf"]
    expose: [8080]
  migrate:
    build: .
    command: [migrate]
    depends_on: [db]
  db:
    image: postgres:18
    environment: {POSTGRES_PASSWORD: "${PASSWORD}"}
    volumes: ["data:/var/lib/postgresql"]
volumes:
  data:
`

// stack deploys a file of Compose, in an app named web.
func (n *node) stack(f *sourcetest.Forge, file string, req AppRequest) App {
	n.t.Helper()
	f.Repository("web", map[string]string{"compose.yaml": file, "Dockerfile": "FROM scratch", "site.conf": "one"})
	if _, err := n.CreateProject(n.t.Context(), ProjectRequest{Name: "shop"}); err != nil {
		n.t.Fatal(err)
	}
	req.Project, req.Name, req.Repository, req.Compose, req.Trigger = "shop", "web", new(f.URL+"/web"), new("compose.yaml"), new(store.Manual)
	if _, err := n.CreateApp(n.t.Context(), req); err != nil {
		n.t.Fatal(err)
	}
	return n.settled("web", 1)
}

func states(a App) []string {
	var out []string
	for _, s := range a.Services {
		state := "none"
		if s.Instance != nil {
			state = s.Instance.Name + " " + string(s.Instance.State) + " " + s.Instance.Image
		}
		out = append(out, s.Name+": "+state)
	}
	return out
}

func (n *node) calls(name string) []string {
	return slices.DeleteFunc(n.ctrs.Calls(), func(c string) bool { return !strings.HasSuffix(c, " "+name) })
}

func TestDeployCompose(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	rollouts := map[int]int{}
	n.ctrs.OnRollout(func(r instance.Rollout) error { rollouts[int(r.Port)]++; return nil })
	a := n.stack(f, shopFile, AppRequest{
		Service: new("web"), Port: new(uint16(8080)), Domain: "shop.example.org", Keep: new(1), Secrets: map[string]*string{"PASSWORD": new("hunter2")},
	})
	if a.Live == nil || a.Live.Error != "" || a.Instance == nil || a.Instance.Name != "web-web" {
		t.Fatalf("app = %+v, latest = %+v\n%s", a, a.Latest, n.log(1))
	}
	want := []string{
		"db: web-db running postgres:18", "migrate: web-migrate running localhost/virtualfleet/web/migrate:1", "web: web-web running localhost/virtualfleet/web/web:1",
	}
	if got := states(a); !slices.Equal(got, want) {
		t.Errorf("services = %v", got)
	}
	if rollouts[8080] != 1 || rollouts[0] != 2 {
		t.Errorf("only the published service has a port to wait for: %v", rollouts)
	}
	web := n.get("web-web")
	if web.Spec.Env["DB"] != "postgres://app:hunter2@db/app" || web.Spec.Network != "web" || web.Group != "shop" || !slices.Equal(web.Spec.Aliases, []string{"web"}) {
		t.Errorf("web = %+v", web.Spec)
	}
	if e, err := n.Entrypoint(t.Context(), "web"); err != nil || e.Spec.Host != "shop.example.org" || e.Target != "web-web" {
		t.Errorf("entrypoint = %+v %v", e, err)
	}
	if files := n.ctrs.Files("web.files-1"); len(files) != 1 || files[0].Path != "repository/site.conf" {
		t.Errorf("files = %+v", files)
	}
	if log := n.log(1); strings.Contains(log, "hunter2") || !strings.Contains(log, "=> build web\n") || !strings.Contains(log, "=> download postgres:18\n") {
		t.Errorf("log:\n%s", log)
	}

	// What someone changed on an instance stays, unless the file changes it too.
	n.wait(n.Change(t.Context(), ChangeRequest{Name: "web-web", Restart: true, Edit: func(s instance.Spec) (instance.Spec, error) {
		s.Env["EXTRA"], s.Memory, s.Mounts = "1", 512<<20, append(s.Mounts, instance.Mount{Source: "cache", Target: "/cache"})
		return s, nil
	}}))
	before := len(n.calls("web-db"))
	f.Commit("web", "second", map[string]string{"compose.yaml": strings.Replace(shopFile, "MODE:-live", "MODE:-test", 1), "site.conf": "two"})
	if r := n.release(n.Deploy(t.Context(), "web", "", false)); r.Status != store.ReleaseLive {
		t.Fatalf("release = %+v\n%s", r, n.log(2))
	}
	spec := n.get("web-web").Spec
	if spec.Env["EXTRA"] != "1" || spec.Env["MODE"] != "test" || spec.Memory != 512<<20 || len(spec.Mounts) != 2 || spec.Mounts[0].Source != "web.files-2" {
		t.Errorf("web = %+v", spec)
	}
	if after := n.calls("web-db"); len(after) != before {
		t.Errorf("the database did not change: %v", after[before:])
	}

	// An earlier version comes back with its file, its images and its files.
	builds := len(n.ctrs.Builds())
	r := n.release(n.Restore(t.Context(), "web", 1))
	spec = n.get("web-web").Spec
	if r.Status != store.ReleaseLive || len(n.ctrs.Builds()) != builds || spec.Env["MODE"] != "live" || spec.Env["EXTRA"] != "1" ||
		spec.Image != "localhost/virtualfleet/web/web:1" || spec.Mounts[0].Source != "web.files-1" {
		t.Errorf("restored = %+v, web = %+v", r, spec)
	}

	// A service that the file no longer has goes away, but not its volumes.
	f.Commit("web", "third", map[string]string{"compose.yaml": "services: {web: {build: .}}"})
	n.release(n.Deploy(t.Context(), "web", "", false))
	a = n.settled("web", 4)
	if got := states(a); !slices.Equal(got, []string{"web: web-web running localhost/virtualfleet/web/web:4"}) || a.Instance.Name != "web-web" {
		t.Errorf("services = %v\n%s", got, n.log(4))
	}
	n.eventually("the end of what is old", func() bool {
		list, _ := n.agent.FileVolumes(t.Context(), instance.Managed{})
		return slices.Equal(list, []string{"web.files-1"}) && !slices.Contains(n.images(), "localhost/virtualfleet/web/web:2")
	})

	plan, err := n.PlanDeleteApp(t.Context(), "web", false)
	if err != nil || !slices.Contains(plan.Actions, "delete the network web") {
		t.Errorf("plan = %+v %v", plan, err)
	}
	n.wait(n.DeleteApp(t.Context(), "web", false))
	n.eventually("the end of the network and the files", func() bool {
		list, _ := n.agent.FileVolumes(t.Context(), instance.Managed{})
		_, err := n.Service.network(t.Context(), "web", instance.Container)
		return len(list) == 0 && instance.CodeOf(err) == instance.CodeNotFound
	})
}

func TestComposeGoesBackWhenAServiceFails(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	secrets := map[string]*string{"PASSWORD": new("hunter2")}
	n.stack(f, shopFile, AppRequest{Secrets: secrets})
	before := map[string]instance.Spec{}
	for _, name := range []string{"web-db", "web-migrate", "web-web"} {
		before[name] = *n.get(name).Spec
	}
	broken := strings.NewReplacer("postgres:18", "postgres:19", "  web:\n", "  cache: {image: redis}\n  web:\n    links: [cache]\n").Replace(shopFile)
	f.Commit("web", "second", map[string]string{"compose.yaml": broken})
	n.ctrs.OnRollout(func(r instance.Rollout) error {
		if r.MustEnd {
			return instance.Errorf(instance.CodeInvalid, "the new version ends at once, with the code 1\nno table")
		}
		return nil
	})
	r := n.release(n.Deploy(t.Context(), "web", "", false))
	if r.Status != store.ReleaseFailed || r.Error != "migrate: the new version ends at once, with the code 1" || !strings.Contains(n.log(2), "\nno table\n") {
		t.Fatalf("release = %+v\n%s", r, n.log(2))
	}
	for name, spec := range before {
		if now := *n.get(name).Spec; !reflect.DeepEqual(now, spec) {
			t.Errorf("%s = %+v, want %+v", name, now, spec)
		}
	}
	a := n.settled("web", 2)
	if len(a.Services) != 3 || a.Live.Number != 1 {
		t.Errorf("the new service must be gone: %v", states(a))
	}
	if _, err := n.Instance(t.Context(), "web-cache", ""); instance.CodeOf(err) != instance.CodeNotFound {
		t.Errorf("the new service stays: %v", err)
	}
	n.ctrs.OnRollout(nil)
	if r := n.release(n.Deploy(t.Context(), "web", "", false)); r.Status != store.ReleaseLive || n.get("web-db").Image != "postgres:19" {
		t.Errorf("release = %+v\n%s", r, n.log(3))
	}
}

// The file comes from someone who may not know what else is on the node.
func TestComposeOnlyUsesItsVolumes(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	volume := instance.Volume{Engine: instance.Docker, Name: "web_data", Kind: instance.VolumeData}
	n.ctrs.SetVolumes(volume)
	n.stack(f, shopFile, AppRequest{Secrets: map[string]*string{"PASSWORD": new("hunter2")}})
	if a := n.settled("web", 1); a.Latest.Status != store.ReleaseFailed || !strings.Contains(a.Latest.Error, `docker already has a volume named "web_data"`) || len(a.Services) > 0 {
		t.Fatalf("release = %+v, services = %v", a.Latest, states(a))
	}
	volume.Owner, volume.UsedBy = "someone", []string{"other"}
	n.ctrs.SetVolumes(volume)
	if r := n.release(n.Deploy(t.Context(), "web", "", false)); r.Status != store.ReleaseFailed {
		t.Errorf("the volume of another instance is used: %+v", r)
	}
	// An app that was deleted without its volumes finds them again.
	volume.UsedBy = nil
	n.ctrs.SetVolumes(volume)
	if r := n.release(n.Deploy(t.Context(), "web", "", false)); r.Status != store.ReleaseLive {
		t.Errorf("release = %+v\n%s", r, n.log(3))
	}
	// Then, someone may read them from elsewhere.
	volume.UsedBy = []string{"web-db", "backup"}
	n.ctrs.SetVolumes(volume)
	if r := n.release(n.Deploy(t.Context(), "web", "", false)); r.Status != store.ReleaseLive {
		t.Errorf("release = %+v\n%s", r, n.log(4))
	}
}

func TestComposeSurvivesARestart(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.stack(f, shopFile, AppRequest{Secrets: map[string]*string{"PASSWORD": new("hunter2")}})
	f.Commit("web", "second", map[string]string{"compose.yaml": strings.Replace(shopFile, "postgres:18", "postgres:19", 1)})
	began := make(chan struct{})
	n.ctrs.OnRollout(func(r instance.Rollout) error {
		if r.MustEnd {
			close(began)
			n.stop()
			return context.Canceled
		}
		return nil
	})
	if _, err := n.Deploy(t.Context(), "web", "", false); err != nil {
		t.Fatal(err)
	}
	<-began
	n.shutdown()
	n.ctrs.OnRollout(nil)
	n.boot()
	a := n.settled("web", 2)
	if a.Live.Number != 2 || n.get("web-db").Image != "postgres:19" || n.get("web-web").Image != "localhost/virtualfleet/web/web:2" {
		t.Errorf("app = %+v %v\n%s", a.Live, states(a), n.log(2))
	}
}

func TestRightsOfAProject(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	a := n.stack(f, "services: {web: {build: ., privileged: true, ports: ['80:8080']}}", AppRequest{})
	if a.Latest.Status != store.ReleaseFailed || !slices.Equal(a.Latest.Missing, []string{"privileged"}) || len(n.ctrs.Builds()) != 0 {
		t.Fatalf("nothing of it may run: %+v", a.Latest)
	}
	if _, err := n.ChangeProject(t.Context(), "shop", ProjectChange{Rights: &[]string{"everything"}}); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("unknown right: %v", err)
	}
	p, err := n.ChangeProject(t.Context(), "shop", ProjectChange{Rights: &[]string{"node_ports", "privileged"}})
	if err != nil || !slices.Equal(p.Rights, []string{"privileged", "node_ports"}) {
		t.Fatalf("project = %+v %v", p, err)
	}
	if r := n.release(n.Deploy(t.Context(), "web", "", false)); r.Status != store.ReleaseLive {
		t.Fatalf("release = %+v\n%s", r, n.log(2))
	}
	if spec := n.get("web-web").Spec; !spec.Privileged || len(spec.Ports) != 1 {
		t.Errorf("web = %+v", spec)
	}
	// Taken back, the right is missing for the earlier versions too.
	f.Commit("web", "second", map[string]string{"compose.yaml": "services: {web: {build: .}}"})
	n.release(n.Deploy(t.Context(), "web", "", false))
	if _, err := n.ChangeProject(t.Context(), "shop", ProjectChange{Rights: &[]string{}}); err != nil {
		t.Fatal(err)
	}
	if r := n.release(n.Restore(t.Context(), "web", 2)); r.Status != store.ReleaseFailed || !slices.Equal(r.Missing, []string{"privileged"}) {
		t.Errorf("release = %+v", r)
	}
	if n.get("web-web").Spec.Privileged {
		t.Error("the container got the right back")
	}
}

func TestRefusedComposeApps(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.stack(f, "services: {web: {build: .}}", AppRequest{})
	for what, change := range map[string]func(*AppRequest){
		"settings":                func(r *AppRequest) { r.Spec.Memory = 1 << 30 },
		"dockerfile":              func(r *AppRequest) { r.Dockerfile = new("Dockerfile") },
		"outside":                 func(r *AppRequest) { r.Compose = new("../compose.yaml") },
		"a service, no file":      func(r *AppRequest) { r.Compose, r.Service = nil, new("web") },
		"a domain, but which one": func(r *AppRequest) { r.Domain = "a.example.org" },
	} {
		req := AppRequest{Project: "shop", Name: "api", Repository: new(f.URL + "/web"), Compose: new("compose.yaml")}
		change(&req)
		if _, err := n.CreateApp(t.Context(), req); instance.CodeOf(err) != instance.CodeInvalid {
			t.Errorf("%s: %v", what, err)
		}
	}
	if _, err := n.ChangeApp(t.Context(), AppRequest{Name: "web", Compose: new("")}); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("another kind: %v", err)
	}
	if _, err := n.ChangeApp(t.Context(), AppRequest{Name: "web", Service: new("nope")}); err != nil {
		t.Error(err)
	}
	if r := n.release(n.Deploy(t.Context(), "web", "", false)); r.Status != store.ReleaseFailed || !strings.Contains(r.Error, `no service "nope"`) {
		t.Errorf("release = %+v", r)
	}
	o, err := n.Outline(t.Context(), OutlineRequest{Repository: f.URL + "/web"})
	if err != nil || !slices.Equal(o.Files, []string{"compose.yaml"}) || !slices.Equal(o.Dockerfiles, []string{"Dockerfile"}) || len(o.Plan.Services) != 1 || o.Problem != "" {
		t.Errorf("outline = %+v %v", o, err)
	}
	f.Commit("web", "worse", map[string]string{"compose.yaml": shopFile + "    driver: nfs\n"})
	o, err = n.Outline(t.Context(), OutlineRequest{Repository: f.URL + "/web"})
	if err != nil || o.Problem == "" || len(o.Plan.Variables) != 2 {
		t.Errorf("outline = %+v %v", o, err)
	}
	if _, err := n.Outline(t.Context(), OutlineRequest{Repository: f.URL + "/web", Branch: "nope"}); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("unknown branch: %v", err)
	}
}

func TestAJobRunsForEachVersion(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.stack(f, `services:
  web: {image: nginx, depends_on: {job: {condition: service_completed_successfully}}}
  job: {image: tool}
`, AppRequest{})
	n.ctrs.Alter("web-job", func(o *instance.Observed) { o.State = instance.Stopped })
	n.act(instance.Stop, "web-web")
	if r := n.release(n.Deploy(t.Context(), "web", "", false)); r.Status != store.ReleaseLive {
		t.Fatalf("release = %+v\n%s", r, n.log(2))
	}
	for _, name := range []string{"web-job", "web-web"} {
		if n.get(name).State != instance.Running {
			t.Errorf("%s does not run: %v", name, n.calls(name))
		}
	}
}
