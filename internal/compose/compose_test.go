package compose_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/compose"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// repository writes files, and gives them as the clone of a repository would.
func repository(t *testing.T, files map[string]string) *os.Root {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	return root
}

func read(t *testing.T, files map[string]string, o compose.Options) (compose.Plan, error) {
	t.Helper()
	if o.App == "" {
		o.App = "shop"
	}
	o.Number = max(o.Number, 3)
	b, err := compose.Collect(t.Context(), repository(t, files), "compose.yaml", o)
	if err != nil {
		return compose.Plan{}, err
	}
	return compose.Read(t.Context(), b, o)
}

func find(t *testing.T, p compose.Plan, name string) compose.Service {
	t.Helper()
	i := slices.IndexFunc(p.Services, func(s compose.Service) bool { return s.Name == name })
	if i < 0 {
		t.Fatalf("no service %s in %+v", name, p.Services)
	}
	return p.Services[i]
}

const shop = `
name: whatever
services:
  web:
    build:
      context: ./web
      args: { VERSION: "${VERSION:-dev}" }
    ports: ["8080:80"]
    environment:
      DATABASE_URL: postgres://shop:${DB_PASSWORD}@db/shop
      MODE:
    env_file: [.env, web.env]
    volumes:
      - ./nginx.conf:/etc/nginx/nginx.conf:ro
      - uploads:/uploads
      - ./data/cache:/cache
      - .:/app
    depends_on:
      db: { condition: service_healthy }
      migrate: { condition: service_completed_successfully }
    labels: { traefik.enable: "true" }
    deploy:
      resources: { limits: { cpus: "0.5", memory: 256M } }
  migrate:
    image: shop-web
    command: ["migrate", "up"]
    depends_on: [db]
  worker:
    build: ./web
    image: shop-web
    links: ["db:database"]
    restart: always
    secrets: [token]
  db:
    image: postgres:18
    container_name: main_db
    environment: ["POSTGRES_PASSWORD=${DB_PASSWORD}"]
    volumes: ["db:/var/lib/postgresql"]
    healthcheck: { test: ["CMD", "pg_isready"], interval: 5s, timeout: 3s, retries: 10, start_period: 1500ms }
    cap_drop: [ALL]
    cap_add: [CHOWN]
    tmpfs: /run
  debug:
    image: adminer
    profiles: [debug]
volumes: { db: , uploads: }
secrets: { token: { environment: TOKEN } }
`

var shopFiles = map[string]string{
	"compose.yaml": shop, "nginx.conf": "events {}", "web/Dockerfile": "FROM scratch", ".env": "VERSION=1.2\nMODE=${KIND}\n",
	"web.env": "COLOR=blue\nMODE=file\n", "data/cache/.gitkeep": "",
}

func TestShop(t *testing.T) {
	values := map[string]string{"DB_PASSWORD": "hunter22", "TOKEN": "s3cret", "KIND": "production"}
	p, err := read(t, shopFiles, compose.Options{Values: values})
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, s := range p.Services {
		order = append(order, s.Name)
	}
	if got := strings.Join(order, " "); got != "db migrate web worker" {
		t.Errorf("order: %s", got)
	}
	web := find(t, p, "web")
	if got := strings.Join(web.Spec.After, " "); got != "shop-db shop-migrate" {
		t.Errorf("web starts after %q", got)
	}
	if web.Instance != "shop-web" || web.Build == nil || web.Build.Image != "localhost/virtualfleet/shop/web:3" || web.Build.Context != "web" ||
		web.Build.Dockerfile != "web/Dockerfile" || web.Build.Args["VERSION"] != "1.2" || web.Spec.Image != web.Build.Image || web.Spec.Pull != "never" {
		t.Errorf("web: %+v %+v", web, web.Build)
	}
	for name, want := range map[string]string{
		"DATABASE_URL": "postgres://shop:hunter22@db/shop", "MODE": "production", "COLOR": "blue", "TOKEN": "s3cret",
	} {
		if web.Spec.Env[name] != want {
			t.Errorf("%s = %q instead of %q", name, web.Spec.Env[name], want)
		}
	}
	if web.Spec.VCPU != 0.5 || web.Spec.Memory != 256<<20 || web.Spec.Restart != "unless-stopped" || web.Rollout.MayEnd {
		t.Errorf("web: %+v", web.Spec)
	}
	want := []instance.Mount{
		{Source: "shop.files-3", Subpath: "repository/nginx.conf", Target: "/etc/nginx/nginx.conf", ReadOnly: true},
		{Source: "shop_uploads", Target: "/uploads"},
		{Source: "shop.dir-data.cache", Target: "/cache"},
	}
	if !slices.Equal(web.Spec.Mounts, want) {
		t.Errorf("mounts: %+v", web.Spec.Mounts)
	}
	if len(web.Spec.Ports) != 0 || !slices.Equal(web.Ports, []uint16{80}) || !web.Files {
		t.Errorf("ports: %+v", web)
	}
	migrate := find(t, p, "migrate")
	if !migrate.Rollout.MustEnd || migrate.Spec.Restart != "no" || migrate.Build != nil || migrate.Spec.Image != "localhost/virtualfleet/shop/worker:3" {
		t.Errorf("migrate: %+v", migrate)
	}
	db := find(t, p, "db")
	if !slices.Equal(db.Spec.Aliases, []string{"db", "database", "main_db"}) || db.Spec.Network != "shop" {
		t.Errorf("aliases: %v on %s", db.Spec.Aliases, db.Spec.Network)
	}
	if h := db.Spec.Health; h == nil || !slices.Equal(h.Exec, []string{"pg_isready"}) || h.Interval != 5 || h.Timeout != 3 || h.StartPeriod != 2 || h.Retries != 10 {
		t.Errorf("health: %+v", h)
	}
	if !slices.Equal(db.Spec.DropCapabilities, []string{"ALL"}) || !slices.Equal(db.Spec.Tmpfs, []string{"/run"}) {
		t.Errorf("db: %+v", db.Spec)
	}
	worker := find(t, p, "worker")
	if m := worker.Spec.Mounts; len(m) != 1 || m[0].Target != "/run/secrets/token" || m[0].Subpath != "secrets/worker/token" || !m[0].ReadOnly {
		t.Errorf("secret: %+v", m)
	}
	if p.Volume != "shop.files-3" || len(p.Contents) != 2 || p.Contents[1].Text != "s3cret" || p.Contents[0].From != "nginx.conf" {
		t.Errorf("contents: %+v", p.Contents)
	}
	if missing := p.Missing(nil); len(missing) != 0 {
		t.Errorf("rights: %+v", missing)
	}
	var notes []string
	for _, n := range p.Notes {
		notes = append(notes, n.String())
	}
	for _, want := range []string{
		"web: labels is ignored", "web: volumes: .:/app is ignored", "web: the port 8080/tcp is not published on the node: the project does not have this right",
		"web: data/cache is not in the repository: a volume takes its place, and stays from one version to the next",
		"debug: not deployed, because of its profile",
	} {
		if !slices.Contains(notes, want) {
			t.Errorf("no note %q in %q", want, notes)
		}
	}
	names := map[string]compose.Variable{}
	for _, v := range p.Variables {
		names[v.Name] = v
	}
	if len(names) != 4 || names["VERSION"].Default != "1.2" {
		t.Errorf("variables: %+v", p.Variables)
	}
}

func TestMissingVariables(t *testing.T) {
	_, err := read(t, shopFiles, compose.Options{Values: map[string]string{"KIND": "x"}})
	if err == nil || !strings.Contains(err.Error(), "no value: DB_PASSWORD, TOKEN.") {
		t.Errorf("got %v", err)
	}
	p, err := read(t, shopFiles, compose.Options{Draft: true})
	if err != nil {
		t.Fatal(err)
	}
	var required []string
	for _, v := range p.Variables {
		if v.Required {
			required = append(required, v.Name)
		}
	}
	if !slices.Equal(required, []string{"DB_PASSWORD", "TOKEN"}) {
		t.Errorf("required: %v", required)
	}
	// An empty value is a choice.
	_, err = read(t, map[string]string{"compose.yaml": "services: { a: { image: 'x:${TAG?which one}', environment: { B: '$B' } } }"},
		compose.Options{Values: map[string]string{"TAG": "1", "B": ""}})
	if err != nil {
		t.Error(err)
	}
}

func TestRefused(t *testing.T) {
	for name, c := range map[string]struct{ text, want string }{
		"option":     {"services: { a: { image: x, pid: host, userns_mode: host } }", "services.a.pid, services.a.userns_mode"},
		"include":    {"include: [other.yaml]\nservices: { a: { image: x } }", "include"},
		"extends":    {"services: { a: { extends: { file: /etc/passwd, service: b } } }", "another file"},
		"outside":    {"services: { a: { image: x, volumes: ['../../etc:/etc'] } }", "not in the repository"},
		"link":       {"services: { a: { image: x, volumes: ['./away:/etc'] } }", "may lead out of it"},
		"home":       {"services: { a: { image: x, volumes: ['~/x:/x'] } }", "home"},
		"env":        {"services: { a: { image: x, env_file: ../../etc/passwd } }", "not in the repository"},
		"no env":     {"services: { a: { image: x, env_file: none.env } }", `no "none.env"`},
		"hidden":     {"services: { a: { image: x, volumes: ['v:/v'] } }\nvolumes: { v: { driver: local, driver_opts: { type: none, o: bind, device: /etc } } }", "volumes.v.driver_opts"},
		"external":   {"services: { a: { image: x, volumes: ['v:/v'] } }\nvolumes: { v: { external: true } }", "belongs to something else"},
		"network":    {"services: { a: { image: x } }\nnetworks: { default: { name: other, external: true } }", "belongs to something else"},
		"container":  {"services: { a: { image: x, network_mode: 'container:gitea' } }", "network of their own"},
		"seccomp":    {"services: { a: { image: x, security_opt: ['seccomp:unconfined'] } }", "seccomp"},
		"replicas":   {"services: { a: { image: x, deploy: { replicas: 3 } } }", "add replicas"},
		"build host": {"services: { a: { build: { context: ., network: host } } }", "services.a.build.network"},
		"build away": {"services: { a: { build: https://example.com/a.git } }", "not in the repository"},
		"loop":       {"services: { a: { image: x, depends_on: [b] }, b: { image: x, links: [a] } }", "depend"},
		"same name":  {"services: { a_b: { image: x }, a-b: { image: x } }", "same name"},
		"image":      {"services: { a: { image: 'localhost/virtualfleet/other:3' } }", "belongs to another version"},
		"nothing":    {"services: {}", "no service"},
		"not yaml":   {"services: [", "cannot be read"},
		"always":     {"services: { a: { image: x, restart: always }, b: { image: x, depends_on: { a: { condition: service_completed_successfully } } } }", "starts it again"},
	} {
		t.Run(name, func(t *testing.T) {
			root := repository(t, map[string]string{"compose.yaml": c.text})
			if err := os.Symlink("/etc", filepath.Join(root.Name(), "away")); err != nil {
				t.Fatal(err)
			}
			o := compose.Options{App: "shop", Number: 1}
			b, err := compose.Collect(t.Context(), root, "compose.yaml", o)
			if err == nil {
				_, err = compose.Read(t.Context(), b, o)
			}
			if err == nil || !strings.Contains(err.Error(), c.want) || instance.CodeOf(err) != instance.CodeInvalid {
				t.Errorf("got %v instead of %q", err, c.want)
			}
		})
	}
}

func TestRights(t *testing.T) {
	const text = `
services:
  a:
    image: x
    privileged: true
    network_mode: host
    cap_add: [NET_ADMIN, CAP_KILL]
    devices: ["/dev/ttyUSB0:/dev/tty0"]
    volumes: ["/var/run/docker.sock:/s", "/srv/../etc:/e"]
  b:
    image: x
    gpus: all
    ports: ["53:53/udp", "127.0.0.1:81:80"]
    security_opt: ["no-new-privileges=true"]
`
	p, err := read(t, map[string]string{"compose.yaml": text}, compose.Options{Grants: []compose.Right{compose.NodePorts}})
	if err != nil {
		t.Fatal(err)
	}
	missing := p.Missing([]compose.Right{compose.HostNetwork})
	want := []compose.Need{
		{Right: compose.DockerSocket, Service: "a", What: "/var/run/docker.sock"},
		{Right: compose.HostPaths, Service: "a", What: "/etc"},
		{Right: compose.Privileged, Service: "a", What: "privileged"},
		{Right: compose.Capabilities, Service: "a", What: "NET_ADMIN"},
		{Right: compose.Devices, Service: "a", What: "/dev/ttyUSB0"},
		{Right: compose.Devices, Service: "b", What: "gpu"},
	}
	if !slices.Equal(missing, want) {
		t.Errorf("missing: %+v", missing)
	}
	err = compose.RefuseMissing(missing)
	if instance.CodeOf(err) != instance.CodeRightMissing || !strings.Contains(err.Error(), "a: /dev/ttyUSB0") {
		t.Errorf("got %v", err)
	}
	if compose.RefuseMissing(nil) != nil {
		t.Error("nothing is missing")
	}
	b := find(t, p, "b")
	ports := []instance.Port{{Host: 53, Container: 53, Protocol: "udp"}, {HostIP: "127.0.0.1", Host: 81, Container: 80, Protocol: "tcp"}}
	if !slices.Equal(b.Spec.Ports, ports) || b.Spec.GPU != "nvidia" || b.Spec.NoNewPrivileges == nil {
		t.Errorf("b: %+v", b.Spec)
	}
}

// The values must not appear in a message that others can read.
func TestHidden(t *testing.T) {
	_, err := read(t, map[string]string{"compose.yaml": "services: { a: { image: x, cpus: '${PASSWORD}' } }"},
		compose.Options{Values: map[string]string{"PASSWORD": "hunter22"}})
	if err == nil || strings.Contains(err.Error(), "hunter22") {
		t.Errorf("got %v", err)
	}
}

func TestVersion(t *testing.T) {
	for name, want := range map[string]string{
		"localhost/virtualfleet/shop/web:3": "localhost/virtualfleet/shop:3", "localhost/virtualfleet/shop:3": "localhost/virtualfleet/shop:3",
		"shop.files-3": "localhost/virtualfleet/shop:3", "shop-db": "", "shop.files-": "", "shop.dir-a": "", "nginx:3": "",
	} {
		if got := compose.Version(name); got != want {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestFind(t *testing.T) {
	names := map[string]string{}
	for _, name := range []string{
		"docker-compose.yml", "compose.yaml", "deploy/compose.prod.yaml", "node_modules/x/compose.yaml", ".github/compose.yaml", "composer.yaml", "a/b/c/d/Dockerfile",
		"Dockerfile.dev", "Dockerfile", "api/Dockerfile",
	} {
		names[name] = ""
	}
	files, dockerfiles, err := compose.Find(repository(t, names))
	if err != nil || !slices.Equal(files, []string{"compose.yaml", "docker-compose.yml", "deploy/compose.prod.yaml"}) ||
		!slices.Equal(dockerfiles, []string{"Dockerfile", "Dockerfile.dev", "api/Dockerfile"}) {
		t.Errorf("found %v and %v, %v", files, dockerfiles, err)
	}
}
