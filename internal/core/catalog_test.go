package core

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/porttest"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func (n *node) project(name string) {
	n.t.Helper()
	if _, err := n.CreateProject(n.t.Context(), ProjectRequest{Name: name}); err != nil {
		n.t.Fatal(err)
	}
}

// install puts an app of the catalog online, in the project named shop.
func (n *node) install(name, template string, req InstallRequest) App {
	n.t.Helper()
	req.Project, req.Name, req.Template = "shop", name, template
	if _, err := n.InstallApp(n.t.Context(), req); err != nil {
		n.t.Fatal(err)
	}
	a := n.settled(name, 1)
	if a.Live == nil || a.Live.Error != "" {
		n.t.Fatalf("app = %+v, latest = %+v\n%s", a, a.Latest, n.appLog(name, 1))
	}
	return a
}

// earlier makes an app look like one that an earlier VirtualFleet installed.
func (n *node) earlier(name, version string) {
	n.t.Helper()
	a, err := n.findApp(n.t.Context(), name)
	if err != nil {
		n.t.Fatal(err)
	}
	live, err := n.live(n.t.Context(), a)
	if err != nil {
		n.t.Fatal(err)
	}
	live.Tag = version
	bundle, err := n.store.Bundle(n.t.Context(), live.ID)
	if err != nil {
		n.t.Fatal(err)
	}
	live.Bundle = []byte(strings.Replace(string(bundle), n.version(a.Config.Template), version, 1))
	if err := n.store.UpdateRelease(n.t.Context(), *live); err != nil {
		n.t.Fatal(err)
	}
}

func (n *node) version(template string) string {
	n.t.Helper()
	list, err := n.Catalog()
	if err != nil {
		n.t.Fatal(err)
	}
	for _, t := range list {
		if t.Name == template {
			return t.Lines[0].Version
		}
	}
	n.t.Fatalf("no app named %s", template)
	return ""
}

func TestInstallFromTheCatalog(t *testing.T) {
	n := newNode(t)
	n.project("shop")
	a := n.install("data", "postgresql", InstallRequest{Answers: map[string]string{"DB_NAME": "shop"}})
	image := "postgres:" + n.version("postgresql") + "-trixie"
	if got := states(a); !slices.Equal(got, []string{"postgres: data-postgres running " + image}) {
		t.Errorf("services = %v", got)
	}
	if a.Template != "postgresql" || a.Line != "18" || len(a.Updates) != 0 || a.Repository != "" {
		t.Errorf("app = %+v", a)
	}
	way, err := n.AppAccess(t.Context(), "data")
	if err != nil {
		t.Fatal(err)
	}
	gives := map[string]string{}
	for _, v := range way.Gives {
		gives[v.Name] = v.Value
	}
	password := gives["PGPASSWORD"]
	if len(password) != 32 || gives["DATABASE_URL"] != "postgresql://app:"+password+"@data:5432/shop" {
		t.Errorf("gives = %v", gives)
	}
	if strings.Contains(n.appLog("data", 1), password) {
		t.Error("the log shows the password")
	}
	spec := n.get("data-postgres").Spec
	if !slices.Contains(spec.Aliases, "data") || spec.Env["POSTGRES_DB"] != "shop" || spec.Env["POSTGRES_PASSWORD"] != "" {
		t.Errorf("spec = %+v", spec)
	}

	// The option starts one more service, with the next version. The passwords stay.
	if _, err := n.ChangeApp(t.Context(), AppRequest{Name: "data", Args: map[string]*string{"POOL": new("true")}}); err != nil {
		t.Fatal(err)
	}
	if _, err := n.Deploy(t.Context(), "data", "", false); err != nil {
		t.Fatal(err)
	}
	if a = n.settled("data", 2); len(a.Services) != 2 || a.Live.Number != 2 {
		t.Errorf("app = %+v\n%s", a, n.appLog("data", 2))
	}
	way, err = n.AppAccess(t.Context(), "data")
	if err != nil || way.Gives[0].Value != "postgresql://app:"+password+"@data-pool:5432/shop" {
		t.Errorf("access = %+v %v", way, err)
	}

	_, err = n.ChangeApp(t.Context(), AppRequest{Name: "data", Args: map[string]*string{"DB_NAME": new("other")}})
	n.refuses(instance.CodeInvalid, "first start", err)
	_, err = n.ChangeApp(t.Context(), AppRequest{Name: "data", Compose: new("other.yaml")})
	n.refuses(instance.CodeInvalid, "only its own settings", err)
	_, err = n.Deploy(t.Context(), "data", "abc", false)
	n.refuses(instance.CodeInvalid, "no commit", err)
}

func TestRefusedInstallations(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.project("shop")
	n.add(f, "site", map[string]string{"Dockerfile": "FROM scratch"}, AppRequest{})
	for words, req := range map[string]InstallRequest{
		"no app named":      {Name: "a", Template: "nothing"},
		"no version":        {Name: "a", Template: "postgresql", Line: "9"},
		"no setting":        {Name: "a", Template: "postgresql", Answers: map[string]string{"X": "1"}},
		"needs a domain":    {Name: "a", Template: "nextcloud"},
		"no web page":       {Name: "a", Template: "valkey", Domain: "a.example.org"},
		"only works over":   {Name: "a", Template: "vaultwarden", Domain: "a.example.org"},
		"invalid domain":    {Name: "a", Template: "vaultwarden", Domain: "a b", HTTPS: true},
		"invalid app":       {Name: "A", Template: "valkey"},
		"ADMIN_EMAIL is mi": {Name: "a", Template: "gitea", Domain: "a.example.org"},
		"site":              {Name: "site", Template: "valkey"},
	} {
		req.Project = "shop"
		if _, err := n.InstallApp(t.Context(), req); err == nil || !strings.Contains(err.Error(), words) {
			t.Errorf("%+v: %v, want %q", req, err, words)
		}
	}
	_, err := n.AppAccess(t.Context(), "site")
	n.refuses(instance.CodeInvalid, "does not come from the catalog", err)
	_, err = n.UpdateApp(t.Context(), UpdateRequest{Name: "site"})
	n.refuses(instance.CodeInvalid, "does not come from the catalog", err)

	// The data of an earlier app would not open with new passwords.
	n.install("data", "postgresql", InstallRequest{})
	volume := n.get("data-postgres").Spec.Mounts[0].Source
	n.wait(n.DeleteApp(t.Context(), "data", true))
	n.ctrs.SetVolumes(instance.Volume{Engine: instance.Docker, Name: volume})
	_, err = n.InstallApp(t.Context(), InstallRequest{Project: "shop", Name: "data", Template: "postgresql"})
	n.refuses(instance.CodeNameTaken, "earlier app", err)
}

func TestUpdateSavesFirst(t *testing.T) {
	n := newNode(t)
	n.project("shop")
	n.install("data", "postgresql", InstallRequest{})
	_, err := n.UpdateApp(t.Context(), UpdateRequest{Name: "data"})
	n.refuses(instance.CodeInvalid, "already has the version", err)
	_, err = n.UpdateApp(t.Context(), UpdateRequest{Name: "data", Line: "19"})
	n.refuses(instance.CodeInvalid, "another major version", err)

	n.earlier("data", "18.6")
	a, err := n.App(t.Context(), "data")
	if err != nil || len(a.Updates) != 1 || a.Updates[0].Version != n.version("postgresql") {
		t.Fatalf("updates = %+v %v", a.Updates, err)
	}
	if _, err = n.UpdateApp(t.Context(), UpdateRequest{Name: "data"}); err == nil {
		t.Fatal("there is nowhere to save the data")
	}

	// Without an update, the version stays, even if the catalog has another one.
	if _, err := n.Deploy(t.Context(), "data", "", false); err != nil {
		t.Fatal(err)
	}
	if a = n.settled("data", 2); a.Live.Tag != "18.6" || n.get("data-postgres").Spec.Image != "postgres:18.6-trixie" {
		t.Errorf("deployed = %+v", a.Live)
	}
	if len(n.backups()) != 0 {
		t.Error("nothing changed: there was nothing to save")
	}

	n.destinationAt("disk")
	if _, err := n.UpdateApp(t.Context(), UpdateRequest{Name: "data"}); err != nil {
		t.Fatal(err)
	}
	a = n.settled("data", 3)
	if a.Live.Number != 3 || a.Live.Tag != n.version("postgresql") || len(a.Updates) != 0 {
		t.Fatalf("updated = %+v\n%s", a.Latest, n.appLog("data", 3))
	}
	list := n.backups()
	if len(list) != 1 || list[0].Instance != "data-postgres" || list[0].Reason != store.UpdateBackup || list[0].ExpiresAt.IsZero() || list[0].Status != store.BackupSucceeded {
		t.Errorf("backups = %+v", list)
	}

	// Going back saves too.
	if _, err := n.Restore(t.Context(), "data", 2); err != nil {
		t.Fatal(err)
	}
	if a = n.settled("data", 4); a.Live.Tag != "18.6" || len(n.backups()) != 2 {
		t.Errorf("restored = %+v, %d backups\n%s", a.Live, len(n.backups()), n.appLog("data", 4))
	}
}

func TestFailedBackupStopsTheUpdate(t *testing.T) {
	n := newNode(t)
	n.project("shop")
	n.install("data", "postgresql", InstallRequest{})
	n.earlier("data", "18.6")
	n.destinationAt("disk")
	n.ctrs.Fail(instance.Backup, errors.New("no luck"))
	if _, err := n.UpdateApp(t.Context(), UpdateRequest{Name: "data"}); err != nil {
		t.Fatal(err)
	}
	a := n.settled("data", 2)
	if a.Latest.Status != store.ReleaseFailed || !strings.Contains(a.Latest.Error, "nothing changes") || a.Live.Number != 1 {
		t.Errorf("latest = %+v, live = %+v", a.Latest, a.Live)
	}
	if _, err := n.UpdateApp(t.Context(), UpdateRequest{Name: "data", NoBackup: true}); err != nil {
		t.Fatal(err)
	}
	if a = n.settled("data", 3); a.Live.Number != 3 || !strings.Contains(n.appLog("data", 3), "not saved first, as asked") {
		t.Errorf("live = %+v\n%s", a.Live, n.appLog("data", 3))
	}
}

func TestDomainOfAnInstalledApp(t *testing.T) {
	porttest.HTTPS(t)
	n := newNode(t)
	n.project("shop")
	n.install("watch", "vaultwarden", InstallRequest{Domain: "a.example.org", HTTPS: true})
	if spec := n.get("watch-vaultwarden").Spec; spec.Env["DOMAIN"] != "https://a.example.org" {
		t.Errorf("env = %v", spec.Env)
	}
	if _, err := n.ChangeEntrypoint(t.Context(), EntrypointRequest{Name: "watch", Host: new("b.example.org")}); err != nil {
		t.Fatal(err)
	}
	way, err := n.AppAccess(t.Context(), "watch")
	if err != nil || way.URL != "https://b.example.org" || way.Values[0].Value != "https://b.example.org/admin" {
		t.Errorf("access = %+v %v", way, err)
	}
	if _, err := n.Deploy(t.Context(), "watch", "", false); err != nil {
		t.Fatal(err)
	}
	n.settled("watch", 2)
	if spec := n.get("watch-vaultwarden").Spec; spec.Env["DOMAIN"] != "https://b.example.org" {
		t.Errorf("env = %v", spec.Env)
	}
}

func TestMajorVersionsOneByOne(t *testing.T) {
	n := newNode(t)
	n.project("shop")
	n.install("cloud", "nextcloud", InstallRequest{Line: "34", Domain: "cloud.example.org"})
	a, err := n.App(t.Context(), "cloud")
	if err != nil || len(a.Updates) != 1 || a.Updates[0].Line != "35" {
		t.Fatalf("updates = %+v %v", a.Updates, err)
	}
	if _, err := n.UpdateApp(t.Context(), UpdateRequest{Name: "cloud", Line: "35", NoBackup: true}); err != nil {
		t.Fatal(err)
	}
	if a = n.settled("cloud", 2); a.Line != "35" || a.Live.Number != 2 {
		t.Fatalf("app = %+v\n%s", a, n.appLog("cloud", 2))
	}
	_, err = n.Restore(t.Context(), "cloud", 1)
	n.refuses(instance.CodeInvalid, "restore the backup", err)
}

func TestLinkedApps(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.project("shop")
	n.install("data", "postgresql", InstallRequest{})
	n.install("cache", "valkey", InstallRequest{})
	links := &[]AppLinkRequest{{App: "data"}, {App: "cache", Prefix: "MAIN_"}}
	a := n.add(f, "site", map[string]string{"Dockerfile": "FROM scratch"}, AppRequest{Links: links})
	if a.Live == nil || len(a.Links) != 2 || a.Links[1].App != "cache" || !slices.Contains(a.Links[1].Names, "MAIN_REDIS_URL") {
		t.Fatalf("app = %+v, latest = %+v\n%s", a, a.Latest, n.appLog("site", 1))
	}
	spec := n.get("site").Spec
	if !strings.HasSuffix(spec.Env["DATABASE_URL"], "@data:5432/app") || !strings.Contains(spec.Env["MAIN_REDIS_URL"], "@cache:6379") ||
		!slices.Equal(spec.NICs, []string{"data", "cache"}) || !slices.Equal(spec.After, []string{"data-postgres", "cache-valkey"}) {
		t.Errorf("spec = %+v", spec)
	}
	_, err := n.DeleteApp(t.Context(), "data", false)
	n.refuses(instance.CodeInvalid, "used by site", err)

	// What the link gave goes away with it, not what someone wrote.
	n.wait(n.Change(t.Context(), ChangeRequest{Name: "site", Restart: true, Edit: func(s instance.Spec) (instance.Spec, error) {
		s.Env["MINE"] = "1"
		return s, nil
	}}))
	if _, err := n.ChangeApp(t.Context(), AppRequest{Name: "site", Links: &[]AppLinkRequest{{App: "cache"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := n.Deploy(t.Context(), "site", "", false); err != nil {
		t.Fatal(err)
	}
	n.settled("site", 2)
	spec = n.get("site").Spec
	if spec.Env["DATABASE_URL"] != "" || spec.Env["MAIN_REDIS_URL"] != "" || spec.Env["REDIS_URL"] == "" || spec.Env["MINE"] != "1" ||
		!slices.Equal(spec.NICs, []string{"cache"}) || !slices.Equal(spec.After, []string{"cache-valkey"}) {
		t.Errorf("spec = %+v\n%s", spec, n.appLog("site", 2))
	}

	// A file of Compose receives the variables, for the services on its own network.
	file := "services:\n  web:\n    build: .\n    environment: {DB: \"${DATABASE_URL}\"}\n  job:\n    image: busybox:1\n    network_mode: none\n"
	n.add(f, "stack", map[string]string{"compose.yaml": file, "Dockerfile": "FROM scratch"}, AppRequest{Compose: new("compose.yaml"), Links: &[]AppLinkRequest{{App: "data"}}})
	spec = n.get("stack-web").Spec
	if !strings.HasSuffix(spec.Env["DB"], "@data:5432/app") || !slices.Equal(spec.NICs, []string{"data"}) || len(n.get("stack-job").Spec.NICs) != 0 {
		t.Errorf("spec = %+v\n%s", spec, n.appLog("stack", 1))
	}
}

func TestRefusedLinks(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.project("shop")
	n.project("other")
	n.install("data", "postgresql", InstallRequest{})
	n.install("more", "postgresql", InstallRequest{})
	n.install("watch", "uptime-kuma", InstallRequest{})
	if _, err := n.InstallApp(t.Context(), InstallRequest{Project: "other", Name: "away", Template: "valkey"}); err != nil {
		t.Fatal(err)
	}
	n.settled("away", 1)
	n.add(f, "site", map[string]string{"Dockerfile": "FROM scratch"}, AppRequest{})
	for words, list := range map[string][]AppLinkRequest{
		"no app is named":    {{App: "nothing"}},
		"its own project":    {{App: "away"}},
		"gives nothing":      {{App: "watch"}},
		"nothing to receive": {{App: "site"}},
		"invalid prefix":     {{App: "data", Prefix: "a-"}},
		"both give":          {{App: "data"}, {App: "more"}},
	} {
		if _, err := n.ChangeApp(t.Context(), AppRequest{Name: "site", Links: &list}); err == nil || !strings.Contains(err.Error(), words) {
			t.Errorf("%+v: %v, want %q", list, err, words)
		}
	}
}

func TestInstallInTheVMOfAProject(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.sandbox()
	a := n.install("data", "postgresql", InstallRequest{})
	if a.Services[0].Instance == nil || a.Services[0].Instance.Name != "shop-vm/data-postgres" || n.ctrs.Get("data-postgres") != nil {
		t.Fatalf("app = %+v", a)
	}
	n.add(f, "site", map[string]string{"Dockerfile": "FROM scratch"}, AppRequest{Links: &[]AppLinkRequest{{App: "data"}}})
	spec := n.get("shop-vm/site").Spec
	if !slices.Equal(spec.NICs, []string{"data"}) || !slices.Equal(spec.After, []string{"shop-vm/data-postgres"}) || spec.Env["PGHOST"] != "data" {
		t.Errorf("spec = %+v\n%s", spec, n.appLog("site", 1))
	}
}

func TestOtherNetworksOfAContainer(t *testing.T) {
	good := instance.Spec{Image: "nginx", Network: "front", NICs: []string{"back"}}
	if err := checkContainer(&good); err != nil {
		t.Error(err)
	}
	for words, spec := range map[string]instance.Spec{
		"twice":                     {Network: "front", NICs: []string{"front"}},
		"given twice":               {Network: "front", NICs: []string{"back", "back"}},
		"\"bridge\" is given twice": {NICs: []string{"bridge"}},
		"cannot be on":              {Network: "host", NICs: []string{"back"}},
		"invalid network":           {Network: "front", NICs: []string{"none"}},
		"cannot have its":           {ShareNetwork: "web", NICs: []string{"back"}},
	} {
		spec.Image = "nginx"
		if err := checkContainer(&spec); err == nil || !strings.Contains(err.Error(), words) {
			t.Errorf("%+v: %v, want %q", spec, err, words)
		}
	}
}
