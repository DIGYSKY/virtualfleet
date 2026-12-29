package core

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/porttest"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// shownNow looks at the forge, then gives what may have a preview, by key.
func (n *node) shownNow() map[string]PullPreview {
	n.t.Helper()
	n.watched()
	p, err := n.Previews(n.t.Context(), "web")
	if err != nil || p.Error != "" {
		n.t.Fatal(err, p.Error)
	}
	out := map[string]PullPreview{}
	for _, one := range p.Items {
		out[one.Key()] = one
	}
	return out
}

func triggered(t *testing.T) (*node, *sourcetest.Forge) {
	porttest.HTTPS(t)
	n, f := newRegistrarNode(t), sourcetest.New(t)
	n.proposes(f, map[string]string{"Dockerfile": "FROM scratch"}, AppRequest{})
	return n, f
}

func (n *node) triggers(req PreviewTriggersRequest) {
	n.t.Helper()
	n.previews(PreviewsRequest{On: new(true), Domain: new(previewDomain), Most: new(9), Triggers: req})
}

func TestPullRequestsThatAreReady(t *testing.T) {
	n, f := triggered(t)
	for _, branch := range []string{"a", "b", "c"} {
		push(f, branch, nil)
	}
	list := []sourcetest.Pull{
		{Number: 1, Branch: "a", Labels: []string{"Preview", "bug"}}, {Number: 2, Branch: "b", Labels: []string{"preview"}, Draft: true}, {Number: 3, Branch: "c"},
	}
	f.Propose(list...)
	n.triggers(PreviewTriggersRequest{Drafts: new(false), Label: new("preview")})
	now := n.shownNow()
	if now["1"].App == nil || now["2"].Reason != PreviewOfDraft || now["3"].Reason != PreviewNoLabel {
		t.Fatalf("shown = %+v", now)
	}
	// Someone may still ask for one, which then follows its pull request.
	if _, err := n.StartPreview(t.Context(), "web", "2", false); err != nil {
		t.Fatal(err)
	}
	if one := n.shownNow()["2"]; one.App == nil || !one.Manual {
		t.Errorf("asked for: %+v", one)
	}
	n.settled("web-pr-1", 1)
	n.settled("web-pr-2", 1)
	list[0].Labels = nil
	f.Propose(list[0], list[2])
	if now := n.shownNow(); now["1"].App != nil || n.exists("web-pr-1") || n.exists("web-pr-2") {
		t.Errorf("without its label, or closed: %+v", now)
	}
}

func TestPreviewsOfBranches(t *testing.T) {
	n, f := triggered(t)
	login := push(f, "feat/login", nil)
	push(f, "feat/cart", nil)
	push(f, "develop", nil)
	push(f, "fix/typo", nil)
	f.Propose(sourcetest.Pull{Number: 5, Title: "A cart", Branch: "feat/cart"})
	n.triggers(PreviewTriggersRequest{Branches: &[]string{"feat/*", "develop", "ma*"}})
	key := store.PreviewKey(store.BranchPreview, 0, "feat/login")
	now := n.shownNow()
	if len(now) != 3 || now["5"].App == nil || now["b-develop"].App == nil || now[key].App == nil {
		t.Fatalf("shown = %+v", now)
	}
	if !strings.HasPrefix(key, "b-feat-login-") || now[key].Address != "https://web-"+key+"."+previewDomain || now[key].Title != "feat/login" || now[key].Manual {
		t.Errorf("%s = %+v", key, now[key])
	}
	if a := n.settled("web-"+key, 1); a.Latest.Commit.Hash != login || a.Latest.Branch != "feat/login" {
		t.Errorf("release = %+v", a.Latest)
	}
	login = push(f, "feat/login", map[string]string{"index": "2"})
	n.shownNow()
	if a := n.settled("web-"+key, 2); a.Latest.Commit.Hash != login {
		t.Errorf("the next commit = %+v", a.Latest)
	}
	_, err := n.CreatePreview(t.Context(), "web", PreviewStart{Branch: "feat/cart"})
	n.refuses(instance.CodeInvalid, "the pull request 5 already shows", err)

	// The pull request takes the place of its branch, and a branch that is gone has none.
	n.settled("web-b-develop", 1)
	f.Propose(sourcetest.Pull{Number: 5, Branch: "feat/cart"}, sourcetest.Pull{Number: 6, Branch: "feat/login"})
	f.Git(f.Root+"/dora/web", "branch", "-D", "develop")
	now = n.shownNow()
	if len(now) != 2 || now["6"].App == nil || n.exists("web-"+key) || n.exists("web-b-develop") {
		t.Errorf("shown = %+v", now)
	}

	// The branch takes its place back at the same look, when its pull request is not wanted.
	n.settled("web-pr-6", 1)
	n.previews(PreviewsRequest{Triggers: PreviewTriggersRequest{Label: new("preview")}})
	if now = n.shownNow(); now["6"].App != nil || now["6"].Reason != PreviewNoLabel || now[key].App == nil {
		t.Errorf("shown = %+v", now)
	}

	for _, pattern := range []string{"feat/[", strings.Repeat("a", 101)} {
		_, err := n.ChangePreviews(t.Context(), "web", PreviewsRequest{Triggers: PreviewTriggersRequest{Branches: &[]string{pattern}}})
		n.refuses(instance.CodeInvalid, "invalid pattern", err)
	}
}

func TestPreviewOfTheLastTag(t *testing.T) {
	n, f := triggered(t)
	dir := f.Root + "/dora/web"
	f.Git(dir, "tag", "v2.0.0-rc1")
	f.Git(dir, "tag", "v1.0.0")
	n.triggers(PreviewTriggersRequest{Pulls: new(false), Tags: new("v*-rc*")})
	first, second := store.PreviewKey(store.TagPreview, 0, "v2.0.0-rc1"), store.PreviewKey(store.TagPreview, 0, "v2.0.0-rc2")
	if now := n.shownNow(); len(now) != 1 || now[first].App == nil {
		t.Fatalf("shown = %+v", now)
	}
	if a := n.settled("web-"+first, 1); a.Latest.Tag != "v2.0.0-rc1" || a.Latest.Branch != "" {
		t.Errorf("release = %+v", a.Latest)
	}
	if _, err := n.Deploy(t.Context(), "web-"+first, "", false); err != nil {
		t.Fatal(err)
	}
	if a := n.settled("web-"+first, 2); a.Latest.Tag != "v2.0.0-rc1" || a.Latest.Status == store.ReleaseFailed {
		t.Errorf("again = %+v", a.Latest)
	}
	f.Commit("dora/web", "more", map[string]string{"index": "2"})
	f.Git(dir, "tag", "v2.0.0-rc2")
	if now := n.shownNow(); len(now) != 1 || now[second].App == nil || n.exists("web-"+first) {
		t.Errorf("shown = %+v", now)
	}
}

func TestPreviewsByHand(t *testing.T) {
	n, f := triggered(t)
	ctx := t.Context()
	dir := f.Root + "/dora/web"
	old := strings.TrimSpace(f.Git(dir, "rev-parse", "main"))
	push(f, "try", nil)
	f.Git(dir, "tag", "v1")
	push(f, "stranger", nil)
	stranger := push(f, "stranger", map[string]string{"index": "x"})
	last := push(f, "stranger", map[string]string{"index": "y"})
	_, err := n.CreatePreview(ctx, "web", PreviewStart{Branch: "try"})
	n.refuses(instance.CodeInvalid, "turn them on first", err)
	n.triggers(PreviewTriggersRequest{Pulls: new(false)})
	if now := n.shownNow(); len(now) != 0 {
		t.Fatalf("nobody asked: %+v", now)
	}
	for words, req := range map[string]PreviewStart{
		"only one": {Branch: "try", Tag: "v1"}, "40 characters": {Commit: "abc"}, "": {},
	} {
		_, err := n.CreatePreview(ctx, "web", req)
		n.refuses(instance.CodeInvalid, words, err)
	}
	_, err = n.CreatePreview(ctx, "web", PreviewStart{Branch: "nothing"})
	n.refuses(instance.CodeNotFound, "does not have the branch nothing", err)

	operator := access.With(ctx, access.Actor{Kind: access.Account, Name: "dora", Role: access.Operator})
	_, err = n.CreatePreview(operator, "web", PreviewStart{Commit: stranger})
	n.refuses(instance.CodeForbidden, "", err)
	for _, req := range []PreviewStart{{Branch: "try"}, {Tag: "v1"}, {Commit: old}, {Commit: last}} {
		if _, err := n.CreatePreview(operator, "web", req); err != nil {
			t.Fatal(err)
		}
	}
	commit := "c-" + old[:12]
	for _, key := range []string{"b-try", "t-v1", commit, "c-" + last[:12]} {
		n.settled("web-"+key, 1)
	}
	// The branch is followed, and nothing goes away with the repository.
	push(f, "try", map[string]string{"index": "2"})
	now := n.shownNow()
	if len(now) != 4 || !now["b-try"].Manual || !now["t-v1"].Manual || now[commit].Title != old[:8] {
		t.Fatalf("shown = %+v", now)
	}
	n.settled("web-b-try", 2)
	f.Git(dir, "branch", "-D", "try")
	if now := n.shownNow(); now["b-try"].App == nil {
		t.Errorf("shown = %+v", now)
	}
	if _, err := n.StartPreview(ctx, "web", commit, false); err != nil {
		t.Error(err)
	}
	if a := n.settled("web-"+commit, 2); a.Latest.Commit.Hash != old {
		t.Errorf("release = %+v", a.Latest)
	}
	_, err = n.StartPreview(ctx, "web", "b-gone", false)
	n.refuses(instance.CodeNotFound, "no preview", err)

	// One goes away when someone says so, or in the end.
	if err := n.DeletePreview(ctx, "web", "t-v1"); err != nil {
		t.Fatal(err)
	}
	child, err := n.findApp(ctx, "web-"+commit)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := n.deployer.edit(ctx, child.ID, func(a *store.App) { a.Config.Preview.PushedAt = time.Now().Add(-8 * 24 * time.Hour) }); err != nil {
		t.Fatal(err)
	}
	if now := n.shownNow(); len(now) != 2 || now["t-v1"].App != nil || now[commit].App != nil {
		t.Errorf("shown = %+v", now)
	}
}

func TestNewCommitsThatWait(t *testing.T) {
	n, f := triggered(t)
	first := push(f, "cart", nil)
	f.Propose(sourcetest.Pull{Number: 7, Branch: "cart"})
	n.triggers(PreviewTriggersRequest{Follow: new(false)})
	if one := n.shownNow()["7"]; one.App == nil || one.Waiting {
		t.Fatalf("shown = %+v", one)
	}
	n.settled("web-pr-7", 1)
	push(f, "cart", map[string]string{"index": "2"})
	if one := n.shownNow()["7"]; !one.Waiting || one.App.Latest.Number != 1 || one.App.Latest.Commit.Hash != first {
		t.Errorf("shown = %+v", one)
	}
	if _, err := n.StartPreview(t.Context(), "web", "7", false); err != nil {
		t.Fatal(err)
	}
	n.settled("web-pr-7", 2)
	push(f, "cart", map[string]string{"index": "3"})
	if one := n.shownNow()["7"]; !one.Waiting {
		t.Errorf("shown = %+v", one)
	}
	// The commit that waited does not bring back what someone deletes.
	if err := n.DeletePreview(t.Context(), "web", "7"); err != nil {
		t.Fatal(err)
	}
	if one := n.shownNow()["7"]; one.App != nil || one.Reason != PreviewLeft {
		t.Errorf("shown = %+v", one)
	}
}

func TestKeysOfPreviews(t *testing.T) {
	var keys []string
	for _, ref := range []string{"develop", "Develop", "feat/a", "feat-a", "éé", "a-very-long-name-that-goes-on", "a-very-long-name-that-goes-off"} {
		key := store.PreviewKey(store.BranchPreview, 0, ref)
		if err := checkName("key", "web-"+key); err != nil || len(key) > 22 || slices.Contains(keys, key) {
			t.Errorf("%s: %s %v", ref, key, err)
		}
		keys = append(keys, key)
	}
}
