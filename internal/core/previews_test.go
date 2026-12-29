package core

import (
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/DIGYSKY/virtualfleet/internal/certs/certstest"
	"github.com/DIGYSKY/virtualfleet/internal/forge"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/porttest"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const previewDomain = "preview." + ourDomain

// push commits to a branch of web, and returns the commit.
func push(f *sourcetest.Forge, branch string, files map[string]string) string {
	dir := f.Root + "/dora/web"
	if slices.Contains(strings.Fields(f.Git(dir, "branch", "--format=%(refname:short)")), branch) {
		f.Git(dir, "checkout", "-q", branch)
	} else {
		f.Git(dir, "checkout", "-q", "-b", branch, "main")
	}
	defer f.Git(dir, "checkout", "-q", "main")
	return f.Commit("dora/web", "change "+branch, files)
}

// proposes deploys web, whose repository is behind the access home.
func (n *node) proposes(f *sourcetest.Forge, files map[string]string, req AppRequest) App {
	n.t.Helper()
	f.Repository("dora/web", files)
	if _, err := n.SetForge(n.t.Context(), "home", forge.Account{Kind: forge.Gitea, URL: f.URL, Token: sourcetest.Token}); err != nil {
		n.t.Fatal(err)
	}
	req.Forge = new("home")
	if req.Port == nil {
		req.Port = new(uint16(8080))
	}
	if _, err := n.findProject(n.t.Context(), "shop"); err != nil {
		n.project("shop")
	}
	req.Project, req.Name, req.Repository, req.Trigger = "shop", "web", new(f.URL+"/dora/web"), new(store.Manual)
	if _, err := n.CreateApp(n.t.Context(), req); err != nil {
		n.t.Fatal(err)
	}
	return n.settled("web", 1)
}

func (n *node) previews(req PreviewsRequest) Previews {
	n.t.Helper()
	p, err := n.ChangePreviews(n.t.Context(), "web", req)
	if err != nil {
		n.t.Fatal(err)
	}
	return p
}

// pulled looks at the forge now, then gives what became of a pull request.
func (n *node) pulled(number int) PullPreview {
	n.t.Helper()
	n.watched()
	p, err := n.Previews(n.t.Context(), "web")
	if err != nil || p.Error != "" {
		n.t.Fatal(err, p.Error)
	}
	for _, one := range p.Items {
		if one.Number == number {
			return one
		}
	}
	return PullPreview{}
}

func (n *node) exists(app string) bool {
	_, err := n.App(n.t.Context(), app)
	return err == nil
}

func TestLifeOfAPreview(t *testing.T) {
	porttest.HTTPS(t)
	n, f := newRegistrarNode(t), sourcetest.New(t)
	n.shutdown()
	n.authority = certstest.NewWith(t, 1, n.names.DNS)
	n.boot()
	ctx := t.Context()
	n.proposes(f, map[string]string{"Dockerfile": "FROM scratch"}, AppRequest{
		Domain: "shop." + ourDomain, Args: map[string]*string{"THEME": new("blue")}, Secrets: map[string]*string{"NPM": new("hunter2")},
		Spec: instance.Spec{Env: map[string]string{"DB": "production"}, Privileged: true, Mounts: []instance.Mount{
			{Source: "data", Target: "/data"}, {Source: "/etc", Target: "/host"}, {Source: "data", Target: "/copy", Subpath: "x"},
		}},
	})
	commit := push(f, "cart", nil)
	f.Propose(sourcetest.Pull{Number: 12, Title: "A cart", Branch: "cart"})
	if n.pulled(12).Number != 0 {
		t.Error("the previews are off")
	}

	_, err := n.ChangePreviews(ctx, "web", PreviewsRequest{On: new(true)})
	n.refuses(instance.CodeInvalid, "give the domain of the previews", err)
	_, err = n.ChangePreviews(ctx, "web", PreviewsRequest{On: new(true), Domain: new(ourDomain)})
	n.refuses(instance.CodeInvalid, "a name of their own", err)
	_, err = n.ChangePreviews(ctx, "web", PreviewsRequest{On: new(true), Domain: new("preview.example.com")})
	n.refuses(instance.CodeInvalid, "does not manage", err)
	p := n.previews(PreviewsRequest{On: new(true), Domain: new("Preview." + ourDomain), Values: map[string]*string{"DB": new("empty")}})
	if !p.On || p.Domain != previewDomain || !slices.Equal(p.Missing, []string{"NPM", "THEME"}) || !slices.Equal(p.Names, []string{"DB"}) || p.Most != 3 || p.Days != 7 {
		t.Errorf("previews = %+v", p)
	}

	// A variable without a value stops it, and is named.
	n.pulled(12)
	a := n.settled("web-pr-12", 1)
	if a.Latest.Status != store.ReleaseFailed || !strings.Contains(a.Latest.Error, "NPM, THEME") || strings.Contains(a.Latest.Error, "hunter2") {
		t.Fatalf("release = %+v", a.Latest)
	}
	if one := n.pulled(12); one.App == nil || one.App.Latest.Number != 1 {
		t.Errorf("the same commit was deployed again: %+v", one.App)
	}

	n.previews(PreviewsRequest{Values: map[string]*string{"NPM": new("test-key"), "THEME": new(""), "DEBUG": new("1")}})
	if _, err := n.StartPreview(ctx, "web", "12", false); err != nil {
		t.Fatal(err)
	}
	a = n.settled("web-pr-12", 2)
	if a.Live == nil || a.Live.Error != "" || a.Live.Commit.Hash != commit {
		t.Fatalf("release = %+v\n%s", a.Latest, n.appLog("web-pr-12", 2))
	}
	i := n.get("web-pr-12")
	env := map[string]string{"DB": "empty", "DEBUG": "1", "VF_URL": "https://web-12." + previewDomain}
	if i.Group != "shop-previews" || i.Spec.Privileged || i.Spec.Memory != previewMemory || i.Spec.VCPU != previewVCPU || !equalMaps(i.Spec.Env, env) {
		t.Errorf("instance = %+v %+v", i.Group, i.Spec)
	}
	if m := i.Spec.Mounts; len(m) != 2 || m[0].Source != "web-pr-12-data" || m[1].Source != "web-pr-12-data" {
		t.Errorf("mounts = %+v", m)
	}
	builds := n.ctrs.Builds()
	if b := builds[len(builds)-1]; b.Secrets["NPM"] != "test-key" || b.Args["THEME"] != "" || len(b.Args) != 1 {
		t.Errorf("build = %+v", b)
	}
	if g := n.describe("shop-previews"); !g.Config.Isolated || g.Config.Limits.Memory != previewsMemory {
		t.Errorf("group = %+v", g.Config)
	}
	_, _, err = n.ChangeGroup(ctx, GroupRequest{Name: "shop-previews", Isolated: new(false), Restart: true})
	n.refuses(instance.CodeInvalid, "stays isolated", err)

	// Its address has a password, and the certificate that they all share.
	password, err := n.PreviewsPassword(ctx, "web")
	e := n.entrypoint("web-pr-12")
	if err != nil || len(password) < 16 || bcrypt.CompareHashAndPassword([]byte(e.Spec.Password), []byte(password)) != nil {
		t.Errorf("password = %q %v", password, err)
	}
	if !e.Preview || e.Spec.Host != "web-12."+previewDomain || e.Spec.Shared != previewDomain || e.Spec.DNS {
		t.Errorf("entrypoint = %+v", e.Spec)
	}
	n.online("*.preview", "A "+ourIPv4, "AAAA "+ourIPv6)
	n.eventually("the certificate is there", func() bool { return n.entrypoint("web-pr-12").Certificate.State == CertificateValid })
	if d := n.sub("*." + previewDomain); !slices.Equal(d.Previews, []string{"web"}) {
		t.Errorf("subdomain = %+v", d)
	}
	n.eventually("one certificate for all", func() bool {
		p, err := n.Previews(ctx, "web")
		return err == nil && p.Certificate != nil && p.Certificate.State == CertificateValid && p.Subdomain != nil && p.Subdomain.State == SubdomainOnline
	})
	chain := func(name string) string {
		pairs, err := n.state.Certificates(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return string(pairs[n.entrypoint(name).ID].Chain)
	}
	first := chain("web-pr-12")

	// It follows the commits, with the settings that its app has now.
	n.previews(PreviewsRequest{Values: map[string]*string{"DEBUG": nil, "DB": new("other")}})
	commit = push(f, "cart", map[string]string{"index": "2"})
	n.pulled(12)
	if a = n.settled("web-pr-12", 3); a.Live == nil || a.Live.Commit.Hash != commit {
		t.Fatalf("release = %+v", a.Latest)
	}
	if env := n.get("web-pr-12").Spec.Env; env["DB"] != "other" || env["DEBUG"] != "" {
		t.Errorf("env = %v", env)
	}
	push(f, "menu", nil)
	f.Propose(sourcetest.Pull{Number: 12, Title: "A better cart", Branch: "cart"}, sourcetest.Pull{Number: 13, Title: "A menu", Branch: "menu"})
	if one := n.pulled(12); one.Title != "A better cart" || one.App.Latest.Number != 3 {
		t.Errorf("preview = %+v", one)
	}
	n.settled("web-pr-13", 1)
	n.eventually("the same certificate", func() bool { return chain("web-pr-13") == first })

	// Another password opens them all.
	if _, err := n.SetPreviewsPassword(ctx, "web", "short"); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("a short password: %v", err)
	}
	if _, err := n.SetPreviewsPassword(ctx, "web", "come and see"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"web-pr-12", "web-pr-13"} {
		if bcrypt.CompareHashAndPassword([]byte(n.entrypoint(name).Spec.Password), []byte("come and see")) != nil {
			t.Errorf("%s keeps the former password", name)
		}
	}

	_, err = n.ChangeEntrypoint(ctx, EntrypointRequest{Name: "web-pr-12", Password: new("")})
	n.refuses(instance.CodeInvalid, "is a preview", err)

	// They are not apps like the others.
	if p, err := n.Project(ctx, "shop"); err != nil || len(p.Apps) != 1 || !p.Apps[0].Previews {
		t.Errorf("project = %+v %v", p.Apps, err)
	}
	_, err = n.ChangeApp(ctx, AppRequest{Name: "web-pr-12", Domain: "x." + ourDomain})
	n.refuses(instance.CodeInvalid, "is a preview", err)
	_, err = n.ChangePreviews(ctx, "web-pr-12", PreviewsRequest{On: new(true)})
	n.refuses(instance.CodeInvalid, "itself a preview", err)

	// The end of a pull request is the end of its preview, but not when the forge is
	// silent.
	f.Break(true)
	n.watched()
	if p, _ := n.Previews(ctx, "web"); p.Error == "" || !n.exists("web-pr-12") {
		t.Errorf("previews = %+v", p)
	}
	f.Break(false)
	f.Propose(sourcetest.Pull{Number: 13, Title: "A menu", Branch: "menu"})
	if n.pulled(12).Number != 0 || n.exists("web-pr-12") {
		t.Error("the preview of a closed pull request stays")
	}
	n.eventually("its volume is gone", func() bool {
		list, _, err := n.Volumes(ctx)
		return err == nil && !slices.ContainsFunc(list, func(v Volume) bool { return strings.HasPrefix(v.Name, "web-pr-12") })
	})
	if n.get("web").Spec.Env["DB"] != "production" {
		t.Error("the app has changed")
	}

	n.previews(PreviewsRequest{On: new(false)})
	n.eventually("nothing is left", func() bool {
		n.watched()
		_, err := n.Group(ctx, "shop-previews")
		return !n.exists("web-pr-13") && instance.CodeOf(err) == instance.CodeNotFound
	})
	n.online("*.preview")
}

func equalMaps(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

func TestWhichPullRequestsHaveAPreview(t *testing.T) {
	porttest.HTTPS(t)
	n, f := newRegistrarNode(t), sourcetest.New(t)
	ctx := t.Context()
	n.proposes(f, map[string]string{"Dockerfile": "FROM scratch"}, AppRequest{})
	for _, branch := range []string{"a", "b", "c", "d"} {
		push(f, branch, nil)
	}
	now := time.Now()
	list := []sourcetest.Pull{
		{Number: 1, Branch: "a", Updated: now.Add(-3 * time.Hour)},
		{Number: 2, Branch: "b", Updated: now.Add(-2 * time.Hour)},
		{Number: 3, Branch: "c", Updated: now.Add(-time.Hour), Fork: true},
		{Number: 4, Branch: "d", Updated: now.Add(-30 * 24 * time.Hour)},
	}
	f.Propose(list...)
	n.previews(PreviewsRequest{On: new(true), Domain: new(previewDomain), Most: new(1)})
	for number, reason := range map[int]PreviewReason{1: PreviewTooMany, 2: "", 3: PreviewOfFork, 4: PreviewIdle} {
		if one := n.pulled(number); one.Reason != reason || (one.App != nil) != (reason == "") {
			t.Errorf("%d: %+v", number, one)
		}
	}
	_, err := n.StartPreview(ctx, "web", "3", false)
	n.refuses(instance.CodeInvalid, "another repository", err)
	_, err = n.StartPreview(ctx, "web", "1", false)
	n.refuses(instance.CodeInvalid, "allow more", err)
	_, err = n.StartPreview(ctx, "web", "9", false)
	n.refuses(instance.CodeNotFound, "no open pull request 9", err)

	// One that is taken away leaves its place, and comes back with another commit.
	n.settled("web-pr-2", 1)
	if err := n.DeletePreview(ctx, "web", "2"); err != nil {
		t.Fatal(err)
	}
	if one := n.pulled(1); one.App == nil {
		t.Errorf("its place stays empty: %+v", one)
	}
	if one := n.pulled(2); one.Reason != PreviewLeft {
		t.Errorf("it came back: %+v", one)
	}
	n.settled("web-pr-1", 1)
	n.previews(PreviewsRequest{Most: new(4)})
	push(f, "b", map[string]string{"index": "2"})
	if one := n.pulled(2); one.App == nil {
		t.Errorf("another commit: %+v", one)
	}
	if _, err := n.StartPreview(ctx, "web", "4", false); err != nil { // asked for: its age does not matter
		t.Error(err)
	}
	n.settled("web-pr-4", 1)
	if one := n.pulled(4); one.App == nil {
		t.Errorf("it did not stay: %+v", one)
	}

	// Without a commit, one goes away in the end.
	n.settled("web-pr-1", 1)
	child, err := n.findApp(ctx, "web-pr-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := n.deployer.edit(ctx, child.ID, func(a *store.App) { a.Config.Preview.PushedAt = now.Add(-8 * 24 * time.Hour) }); err != nil {
		t.Fatal(err)
	}
	if one := n.pulled(1); one.App != nil || one.Reason != PreviewLeft {
		t.Errorf("an old one stays: %+v", one)
	}

	// A paused app does not deploy, but what is closed still goes away.
	n.change(AppRequest{Trigger: new(store.OnCommit)})
	n.change(AppRequest{Paused: new(true)})
	push(f, "d", nil)
	f.Propose(list[0], list[3])
	n.settled("web-pr-2", 1)
	if one := n.pulled(4); one.App.Latest.Number != 1 || n.exists("web-pr-2") {
		t.Errorf("paused: %+v", one.App.Latest)
	}

	// The app takes its previews with it.
	plan, err := n.PlanDeleteApp(ctx, "web", false)
	if err != nil || !slices.Contains(plan.Actions, "delete the preview web-pr-4, with its volumes") {
		t.Errorf("plan = %+v %v", plan.Actions, err)
	}
	n.wait(n.DeleteApp(ctx, "web", false))
	if n.exists("web-pr-4") {
		t.Error("a preview is left")
	}
}

const loudFile = `
services:
  web:
    build: .
    environment: {KEY: "${KEY}", URL: "${VF_URL:-none}"}
    volumes: ["data:/data"]
    depends_on: [db]
  db:
    image: postgres:18
    mem_limit: 256m
volumes:
  data:
`

func TestPreviewOfAStack(t *testing.T) {
	porttest.HTTPS(t)
	n, f := newRegistrarNode(t), sourcetest.New(t)
	n.proposes(f, map[string]string{"compose.yaml": loudFile, "Dockerfile": "FROM scratch"}, AppRequest{
		Compose: new("compose.yaml"), Service: new("web"), Secrets: map[string]*string{"KEY": new("production")},
	})
	push(f, "cart", nil)
	f.Propose(sourcetest.Pull{Number: 5, Branch: "cart"})
	n.previews(PreviewsRequest{On: new(true), Domain: new(previewDomain), Values: map[string]*string{"KEY": new("fake")}})
	n.pulled(5)
	a := n.settled("web-pr-5", 1)
	if a.Live == nil || a.Live.Error != "" {
		t.Fatalf("release = %+v\n%s", a.Latest, n.appLog("web-pr-5", 1))
	}
	web, db := n.get("web-pr-5-web"), n.get("web-pr-5-db")
	if web.Spec.Env["KEY"] != "fake" || web.Spec.Env["URL"] != "https://web-5."+previewDomain || web.Group != "shop-previews" || web.Spec.Memory != previewMemory {
		t.Errorf("web = %s %+v", web.Group, web.Spec)
	}
	if db.Spec.Memory != 256<<20 || db.Spec.VCPU != previewVCPU || db.Spec.Network != web.Spec.Network {
		t.Errorf("db = %+v", db.Spec)
	}
	if m := web.Spec.Mounts; len(m) != 1 || m[0].Source == n.get("web-web").Spec.Mounts[0].Source {
		t.Errorf("mounts = %+v", m)
	}

	// Whoever pushes a branch cannot take a right, even one that the project has.
	if _, err := n.ChangeProject(t.Context(), "shop", ProjectChange{Rights: &[]string{"privileged"}}); err != nil {
		t.Fatal(err)
	}
	push(f, "cart", map[string]string{"compose.yaml": strings.Replace(loudFile, "    build: .\n", "    build: .\n    privileged: true\n", 1)})
	n.pulled(5)
	if a.Args != nil || a.SecretNames != nil || a.Parent != "web" {
		t.Errorf("the variables of the previews come out: %+v", a)
	}
	if a := n.settled("web-pr-5", 2); a.Latest.Status != store.ReleaseFailed || a.Live == nil || a.Live.Number != 1 {
		t.Errorf("release = %+v", a.Latest)
	}
}

func TestPreviewInTheVMOfAProject(t *testing.T) {
	porttest.HTTPS(t)
	n, f := newRegistrarNode(t), sourcetest.New(t)
	n.sandbox()
	n.proposes(f, map[string]string{"Dockerfile": "FROM scratch"}, AppRequest{})
	push(f, "cart", nil)
	f.Propose(sourcetest.Pull{Number: 5, Branch: "cart"})
	n.previews(PreviewsRequest{On: new(true), Domain: new(previewDomain)})
	n.pulled(5)
	a := n.settled("web-pr-5", 1)
	if a.Live == nil || a.Live.Error != "" || a.Instance == nil || a.Instance.Name != "shop-vm/web-pr-5" || a.Instance.Group != "shop" {
		t.Fatalf("app = %+v\n%s", a.Latest, n.appLog("web-pr-5", 1))
	}
	if _, err := n.Group(t.Context(), "shop-previews"); instance.CodeOf(err) != instance.CodeNotFound {
		t.Errorf("a group on the node: %v", err)
	}
}
