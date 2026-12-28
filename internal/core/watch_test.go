package core

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/forge"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// watched looks at the repositories now, then returns the app.
func (n *node) watched() App {
	n.t.Helper()
	if err := n.watcher.round(n.t.Context()); err != nil {
		n.t.Fatal(err)
	}
	a, err := n.App(n.t.Context(), "web")
	if err != nil {
		n.t.Fatal(err)
	}
	return a
}

func (n *node) change(req AppRequest) App {
	n.t.Helper()
	req.Name = "web"
	a, err := n.ChangeApp(n.t.Context(), req)
	if err != nil {
		n.t.Fatal(err)
	}
	return a
}

func TestDeployEachCommit(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	a := n.shop(f, AppRequest{Trigger: new(store.OnCommit)})
	if a.Trigger != store.OnCommit || a.Live == nil {
		t.Fatalf("app = %+v", a)
	}
	n.watched()
	if a := n.watched(); a.Latest.Number != 1 || a.LookedAt.IsZero() {
		t.Errorf("nothing is new: %+v", a.Latest)
	}
	second := f.Commit("web", "second", nil)
	n.watched()
	if a := n.settled("web", 2); a.Live.Commit.Hash != second || a.Live.Actor.Kind != access.VirtualFleet {
		t.Errorf("live = %+v", a.Live)
	}

	// Going back stops the updates, or the next look would undo it.
	n.release(n.Restore(t.Context(), "web", 1))
	if a := n.watched(); !a.Paused || a.Live.Number != 3 {
		t.Errorf("app = %+v", a)
	}
	n.change(AppRequest{Paused: new(false)})
	if a := n.watched(); a.Paused || a.Latest.Number != 3 {
		t.Errorf("the version that was left must not come back: %+v", a.Latest)
	}
	third := f.Commit("web", "third", nil)
	n.watched()
	if a := n.settled("web", 4); a.Live.Commit.Hash != third {
		t.Errorf("live = %+v", a.Live)
	}

	// A forge that is down is said, and forgotten once it answers.
	f.Break(true)
	if a := n.watched(); a.WatchFail == "" {
		t.Error("the failure is not said")
	}
	watches, _ := n.state.Watches(t.Context())
	n.watched()
	if again, _ := n.state.Watches(t.Context()); again[n.id()] != watches[n.id()] {
		t.Errorf("the failure began again: %+v", again)
	}
	f.Break(false)
	if a := n.watched(); a.WatchFail != "" || a.Latest.Number != 4 {
		t.Errorf("app = %+v", a)
	}
}

func (n *node) id() string {
	a, err := n.findApp(n.t.Context(), "web")
	if err != nil {
		n.t.Fatal(err)
	}
	return a.ID
}

func TestAcceptNewVersions(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.shop(f, AppRequest{Trigger: new(store.OnCommit), Approve: new(true)})
	second := f.Commit("web", "second", nil)
	a := n.watched()
	if a.Offer == nil || a.Offer.Commit != second || a.Latest.Number != 1 {
		t.Fatalf("app = %+v, offer = %+v", a, a.Offer)
	}
	n.eventually("the alert", func() bool {
		n.monitor.wake()
		list, err := n.Alerts(t.Context())
		return err == nil && slices.ContainsFunc(list, func(a Alert) bool { return a.Kind == VersionAlert && a.App == "web" })
	})
	n.release(n.Deploy(t.Context(), "web", second, false))
	if a := n.watched(); a.Offer != nil || a.Live.Commit.Hash != second || a.Latest.Number != 2 {
		t.Errorf("app = %+v", a)
	}
	f.Commit("web", "third", nil)
	n.watched()
	n.change(AppRequest{Approve: new(false)})
	n.watched()
	if a := n.settled("web", 3); a.Offer != nil || a.Live.Number != 3 {
		t.Errorf("what waited must go once nobody has to accept it: %+v", a)
	}
}

func TestPrivateTagsAndReleases(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	ctx := t.Context()
	f.Repository("private/web", map[string]string{"Dockerfile": "FROM scratch"})
	dir, address := filepath.Join(f.Root, "private/web"), f.URL+"/private/web"
	if _, err := n.CreateProject(ctx, ProjectRequest{Name: "shop"}); err != nil {
		t.Fatal(err)
	}
	if _, err := n.SetForge(ctx, "home", forge.Account{Kind: forge.Gitea, URL: f.URL, Token: "wrong"}); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("wrong token: %v", err)
	}
	if list, _ := n.Forges(ctx); len(list) != 0 {
		t.Errorf("a token that does not work was kept: %+v", list)
	}
	if _, err := n.SetForge(ctx, "home", forge.Account{Kind: forge.Gitea, URL: f.URL, Token: sourcetest.Token}); err != nil {
		t.Fatal(err)
	}
	if list, _, err := n.ForgeRepositories(ctx, "home", ""); err != nil || len(list) != 1 || list[0].Address != address {
		t.Errorf("repositories = %+v %v", list, err)
	}
	if refs, err := n.Refs(ctx, address, "home"); err != nil || refs.Default != "main" {
		t.Errorf("refs = %+v %v", refs, err)
	}
	req := AppRequest{Name: "web", Project: "shop", Repository: &address, Trigger: new(store.OnTag), Pattern: new("v*")}
	if _, err := n.CreateApp(ctx, req); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("without the access: %v", err)
	}
	req.Forge = new("home")
	a, err := n.CreateApp(ctx, req)
	if err != nil || a.Latest != nil || a.Forge != "home" {
		t.Fatalf("app = %+v %v", a, err)
	}
	if r := n.release(n.Deploy(ctx, "web", "", false)); r.Status != store.ReleaseFailed || !strings.Contains(r.Error, "no tag that matches v* yet") {
		t.Errorf("release = %+v", r)
	}
	f.Git(dir, "tag", "nightly")
	f.Git(dir, "tag", "v1.0.0")
	n.watched()
	if a := n.settled("web", 2); a.Live == nil || a.Live.Tag != "v1.0.0" || a.Live.Branch != "" {
		t.Fatalf("live = %+v", a.Latest)
	}
	f.Commit("private/web", "next", nil)
	f.Git(dir, "tag", "v1.1.0-rc1")
	if a := n.watched(); a.Latest.Number != 2 {
		t.Errorf("a preview was deployed: %+v", a.Latest)
	}
	for _, line := range f.Seen() {
		if line != "" && line != sourcetest.Token {
			t.Errorf("password = %q", line)
		}
	}
	if log := n.log(2); strings.Contains(log, sourcetest.Token) || !strings.Contains(log, "=> the tag v1.0.0") {
		t.Errorf("log = %s", log)
	}

	// Who only deploys chooses among the tags that the app follows.
	operator := access.With(ctx, access.Actor{Kind: access.Account, Name: "dora", Role: access.Operator})
	untagged := f.Git(dir, "rev-parse", "HEAD")
	f.Git(dir, "tag", "-d", "v1.1.0-rc1")
	if err := n.checkFollowed(operator, n.config("web"), untagged); instance.CodeOf(err) != instance.CodeForbidden {
		t.Errorf("a commit without a tag: %v", err)
	}
	f.Git(dir, "tag", "v1.1.0-rc1")
	if err := n.checkFollowed(operator, n.config("web"), untagged); err != nil {
		t.Errorf("a commit with a tag: %v", err)
	}

	// Following the releases does not deploy those that are already there.
	f.Publish("v1.0.0")
	n.change(AppRequest{Trigger: new(store.OnRelease)})
	if a := n.watched(); a.Latest.Number != 2 {
		t.Errorf("latest = %+v", a.Latest)
	}
	f.Git(dir, "tag", "v1.1.0")
	if a := n.watched(); a.Latest.Number != 2 {
		t.Errorf("a tag is not a release: %+v", a.Latest)
	}
	if err := n.checkFollowed(operator, n.config("web"), untagged); instance.CodeOf(err) != instance.CodeForbidden {
		t.Errorf("a tag without a release: %v", err)
	}
	f.Publish("v1.1.0", "v1.0.0")
	if err := n.checkFollowed(operator, n.config("web"), untagged); err != nil {
		t.Errorf("a release: %v", err)
	}
	n.watched()
	if a := n.settled("web", 3); a.Live.Tag != "v1.1.0" {
		t.Errorf("live = %+v", a.Live)
	}

	if _, err := n.PlanDeleteForge(ctx, "home"); instance.CodeOf(err) != instance.CodeInUse {
		t.Errorf("an access in use: %v", err)
	}
	if _, err := n.SetForge(ctx, "home", forge.Account{Kind: forge.Gitea, URL: strings.Replace(f.URL, "127.0.0.1", "localhost", 1), Token: sourcetest.Token}); instance.CodeOf(err) != instance.CodeInUse {
		t.Errorf("another server under the same name: %v", err)
	}
	if _, err := n.SetForge(ctx, "home", forge.Account{Kind: forge.Gitea, URL: f.URL, Token: sourcetest.Token}); err != nil {
		t.Errorf("a new token: %v", err)
	}
	if _, err := n.ChangeApp(ctx, AppRequest{Name: "web", Forge: new("")}); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("the releases without an access: %v", err)
	}
	n.wait(n.DeleteApp(ctx, "web", false))
	if err := n.DeleteForge(ctx, "home"); err != nil {
		t.Error(err)
	}
}

func TestHook(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.shop(f, AppRequest{Trigger: new(store.OnCommit)})
	hook, err := n.Hook(t.Context(), "web")
	if again, _ := n.Hook(t.Context(), "web"); err != nil || len(hook) < 20 || again != hook {
		t.Fatalf("hook = %q %q %v", hook, again, err)
	}
	if err := n.Knock(t.Context(), "other"); instance.CodeOf(err) != instance.CodeNotFound {
		t.Errorf("unknown hook: %v", err)
	}
	f.Commit("web", "second", nil)
	n.eventually("the version", func() bool {
		if err := n.Knock(t.Context(), hook); err != nil {
			t.Error(err)
		}
		a, err := n.App(t.Context(), "web")
		return err == nil && a.Live != nil && a.Live.Number == 2
	})
}

func TestGitHubAppRegistration(t *testing.T) {
	n := newNode(t)
	r, err := n.RegisterApp(t.Context(), "hub", "", "https://nas:7443/projects")
	if err != nil || !strings.HasPrefix(r.URL, "https://github.com/settings/apps/new?state="+r.State) || !strings.Contains(r.Manifest, `"redirect_url":"https://nas:7443/projects"`) {
		t.Errorf("registration = %+v %v", r, err)
	}
	if _, err := n.FinishApp(t.Context(), "guess", "code"); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("a creation that nobody asked for: %v", err)
	}
	if _, err := n.RegisterApp(t.Context(), "hub", "", "javascript:alert(1)"); err == nil {
		t.Error("the page was accepted")
	}
}

func TestNewestTag(t *testing.T) {
	for _, c := range []struct{ pattern, tags, want string }{
		{"", "v1.9.0 v1.10.0 v1.2.0", "v1.10.0"},
		{"v*", "v1.0.0 2.0.0", "v1.0.0"},
		{"", "v1.0.0 v1.1.0-rc1", "v1.0.0"},
		{"v*-rc*", "v1.0.0 v1.1.0-rc1 v1.1.0-rc10 v1.1.0-rc9", "v1.1.0-rc10"},
		{"*-*", "v1.1.0-rc1 2026-12-01 2026-12-23", "v1.1.0-rc1"},
		{"2026-*", "2026-12-01 2026-12-23 2026-02-28", "2026-12-23"},
		{"", "2026-12-01 2026-12-23", "2026-12-23"},
		{"x*", "v1", ""},
		{"", "v1.0 v1.0.1", "v1.0.1"},
	} {
		tags := map[string]string{}
		for tag := range strings.FieldsSeq(c.tags) {
			tags[tag] = "hash"
		}
		if got := newestTag(tags, c.pattern); got != c.want {
			t.Errorf("%q of %s = %q, not %q", c.pattern, c.tags, got, c.want)
		}
	}
	if compareVersions("v1.0.0-rc1", "v1.0.0") >= 0 || compareVersions("v01", "v1") == 0 {
		t.Error("the order is wrong")
	}
}
