package core

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/porttest"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// production marks every value that only the app may have.
const production = "PRODUCTION-"

// leaks looks for such a value in all that a preview has: its settings, its versions
// and their logs, its instances, and the builds after the first ones.
func (n *node) leaks(app string, built int) {
	n.t.Helper()
	a, err := n.findApp(n.t.Context(), app)
	if err != nil {
		n.t.Fatal(err)
	}
	releases, err := n.Releases(n.t.Context(), app)
	if err != nil {
		n.t.Fatal(err)
	}
	instances, err := n.state.Instances(n.t.Context())
	if err != nil {
		n.t.Fatal(err)
	}
	instances = slices.DeleteFunc(instances, func(i store.Instance) bool { return i.Group != a.Group() })
	seen := map[string]any{"settings": a, "versions": releases, "instances": instances, "builds": n.ctrs.Builds()[built:]}
	for _, r := range releases {
		seen[fmt.Sprintf("log %d", r.Number)] = n.appLog(app, r.Number)
	}
	for what, has := range seen {
		text, err := json.Marshal(has)
		if err != nil {
			n.t.Fatal(err)
		}
		if strings.Contains(string(text), production) {
			n.t.Errorf("the %s of %s have a value of the app: %s", what, app, text)
		}
	}
	for _, i := range instances {
		if len(i.Spec.EnvSecrets) != 0 {
			n.t.Errorf("%s is given secrets: %v", i.Name, i.Spec.EnvSecrets)
		}
	}
	if c := a.Config; c.Shared != nil || len(c.Next.EnvSecrets) != 0 || len(c.Spec.EnvSecrets) != 0 {
		n.t.Errorf("%s is given secrets: %v %v %v", app, c.Shared, c.Next.EnvSecrets, c.Spec.EnvSecrets)
	}
}

// Whoever pushes a branch reads all that its preview gets.
func TestAPreviewNeverGetsASecretOfProduction(t *testing.T) {
	porttest.HTTPS(t)
	n, f := newRegistrarNode(t), sourcetest.New(t)
	ctx := t.Context()
	n.project("shop")
	for _, name := range []string{"npm", "db", "late"} {
		n.secret("shop", name, production+name)
	}
	n.proposes(f, map[string]string{"Dockerfile": "FROM scratch\nARG NPM_TOKEN"}, AppRequest{
		Args: map[string]*string{"MODE": new(production + "mode")}, Secrets: map[string]*string{"KEY": new(production + "key")},
		Shared: map[string]*string{"NPM_TOKEN": new("npm")},
		Spec:   instance.Spec{Env: map[string]string{"PLAIN": production + "plain"}, EnvSecrets: map[string]string{"PASSWORD": "db"}, FileSecrets: map[string]string{"/run/secrets/db": "db"}},
	})
	if n.variable("web", "PASSWORD") != production+"db" || n.ctrs.Builds()[0].Secrets["NPM_TOKEN"] != production+"npm" {
		t.Fatal("the app does not have its own secrets: this test would prove nothing")
	}
	built := len(n.ctrs.Builds())

	// Without values of its own it does not start, and names what it lacks.
	push(f, "cart", nil)
	f.Propose(sourcetest.Pull{Number: 7, Branch: "cart"})
	p := n.previews(PreviewsRequest{On: new(true), Domain: new(previewDomain)})
	if want := []string{"/run/secrets/db", "KEY", "MODE", "NPM_TOKEN", "PASSWORD", "PLAIN"}; !slices.Equal(p.Missing, want) {
		t.Errorf("missing = %v, want %v", p.Missing, want)
	}
	n.pulled(7)
	if a := n.settled("web-pr-7", 1); a.Latest.Status != store.ReleaseFailed || !strings.Contains(a.Latest.Error, "NPM_TOKEN, PASSWORD") {
		t.Fatalf("release = %+v", a.Latest)
	}
	if len(n.ctrs.Builds()) != built {
		t.Error("it was built all the same")
	}
	n.leaks("web-pr-7", built)

	// With them, it has these and nothing else.
	n.previews(PreviewsRequest{Values: map[string]*string{
		"KEY": new("fake-key"), "MODE": new("fake-mode"), "NPM_TOKEN": new("fake-npm"), "PASSWORD": new("fake-db"), "PLAIN": new("fake-plain"),
		"/run/secrets/db": new("fake-file"), "/nowhere": new("nothing"),
	}})
	online := func(number int) App {
		t.Helper()
		a := n.settled("web-pr-7", number)
		if a.Live == nil || a.Live.Number != number {
			t.Fatalf("release = %+v\n%s", a.Latest, n.appLog("web-pr-7", number))
		}
		n.leaks("web-pr-7", built)
		return a
	}
	if _, err := n.StartPreview(ctx, "web", "7", false); err != nil {
		t.Fatal(err)
	}
	online(2)
	env := map[string]string{"PASSWORD": "fake-db", "PLAIN": "fake-plain", "VF_URL": "https://web-7." + previewDomain}
	if got := n.get("web-pr-7").Spec.Env; !equalMaps(got, env) {
		t.Errorf("variables = %v", got)
	}
	if got := n.get("web-pr-7").Spec; !equalMaps(got.FileValues, map[string]string{"/run/secrets/db": "fake-file"}) || len(got.FileSecrets) != 0 {
		t.Errorf("files = %v %v", got.FileValues, got.FileSecrets)
	}
	if b := n.ctrs.Builds()[built]; !equalMaps(b.Secrets, map[string]string{"KEY": "fake-key", "NPM_TOKEN": "fake-npm"}) || !equalMaps(b.Args, map[string]string{"MODE": "fake-mode"}) {
		t.Errorf("build = %+v", b)
	}

	// A branch that asks for more does not get it, even from an administrator who is
	// in a hurry: the secrets of the project are not for its previews.
	push(f, "cart", map[string]string{"Dockerfile": "FROM scratch\nARG NPM_TOKEN\nARG LATE"})
	n.pulled(7)
	if a := online(3); len(a.Suggestions) != 0 {
		t.Errorf("suggestions = %+v", a.Suggestions)
	}
	_, err := n.AnswerSuggestions(ctx, "web-pr-7", []SuggestionAnswer{{Kind: ArgumentSuggestion, Name: "LATE", Secret: "late"}}, nil)
	n.refuses(instance.CodeInvalid, "does not suggest", err)
	_, err = n.ChangeApp(ctx, AppRequest{Name: "web-pr-7", Shared: map[string]*string{"LATE": new("late")}})
	n.refuses(instance.CodeInvalid, "is a preview", err)
	_, err = n.Change(ctx, ChangeRequest{Name: "web-pr-7", Restart: true, Edit: func(spec instance.Spec) (instance.Spec, error) {
		spec.EnvSecrets = map[string]string{"LATE": "late"}
		return spec, nil
	}})
	n.refuses(instance.CodeInvalid, `the group "shop-previews" has none of that name`, err)

	// A link that would be there all the same leads to nothing.
	stored, err := n.findApp(ctx, "web-pr-7")
	if err != nil {
		t.Fatal(err)
	}
	stored.Config.Shared = map[string]string{"NPM_TOKEN": "npm"}
	if values, err := n.secretVariables(ctx, stored); err != nil || values["NPM_TOKEN"] != "fake-npm" {
		t.Errorf("values = %v %v", values, err)
	}
	if _, err := n.deployer.edit(ctx, stored.ID, func(a *store.App) {
		a.Config.Shared, a.Config.Next.EnvSecrets = stored.Config.Shared, map[string]string{"LATE": "late"}
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := n.StartPreview(ctx, "web", "7", false); err != nil {
		t.Fatal(err)
	}
	online(4)

	// A new value of a secret is not for them either.
	n.renew("shop", "npm", production+"npm-2")
	n.renew("shop", "db", production+"db-2")
	if npm, db := n.uses("shop", "npm"), n.uses("shop", "db"); npm != "the app web:NPM_TOKEN*" || db != "web:PASSWORD,/run/secrets/db*" {
		t.Errorf("uses = %q %q", npm, db)
	}

	// Another secret of the app stops the next version until the previews have a value.
	if _, err := n.ChangeApp(ctx, AppRequest{Name: "web", Shared: map[string]*string{"LATE": new("late")}}); err != nil {
		t.Fatal(err)
	}
	push(f, "cart", nil)
	n.pulled(7)
	if a := n.settled("web-pr-7", 5); a.Latest.Status != store.ReleaseFailed || !strings.Contains(a.Latest.Error, "no value for LATE:") || a.Live.Number != 4 {
		t.Errorf("release = %+v", a.Latest)
	}
	n.leaks("web-pr-7", built)
}

func TestAPreviewOfAStackNeverGetsASecretOfProduction(t *testing.T) {
	porttest.HTTPS(t)
	n, f := newRegistrarNode(t), sourcetest.New(t)
	n.project("shop")
	n.secret("shop", "key", production+"key")
	n.proposes(f, map[string]string{"compose.yaml": loudFile, "Dockerfile": "FROM scratch"}, AppRequest{
		Compose: new("compose.yaml"), Service: new("web"), Shared: map[string]*string{"KEY": new("key")},
	})
	if n.variable("web-web", "KEY") != production+"key" {
		t.Fatal("the app does not have its own secret: this test would prove nothing")
	}
	built := len(n.ctrs.Builds())
	push(f, "cart", nil)
	f.Propose(sourcetest.Pull{Number: 5, Branch: "cart"})
	n.previews(PreviewsRequest{On: new(true), Domain: new(previewDomain)})
	n.pulled(5)
	if a := n.settled("web-pr-5", 1); a.Latest.Status != store.ReleaseFailed || !strings.Contains(a.Latest.Error, "no value for KEY:") {
		t.Fatalf("release = %+v", a.Latest)
	}
	n.previews(PreviewsRequest{Values: map[string]*string{"KEY": new("fake")}})
	if _, err := n.StartPreview(t.Context(), "web", "5", false); err != nil {
		t.Fatal(err)
	}
	if a := n.settled("web-pr-5", 2); a.Live == nil || n.variable("web-pr-5-web", "KEY") != "fake" {
		t.Fatalf("release = %+v\n%s", a.Latest, n.appLog("web-pr-5", 2))
	}
	n.leaks("web-pr-5", built)
}
