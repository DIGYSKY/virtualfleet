package core

import (
	"context"
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/forge"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/source"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// What gets a preview: each pull request, the branches and the newest tag that match a
// pattern, and what someone asks for (ADR-0063).

const (
	maxPatterns      = 20
	maxPattern       = 100
	maxShownBranches = 100 // each new commit takes a request to the forge
	maxDates         = 10000
)

// Shown is what a preview shows, or could show.
type Shown struct {
	forge.PullRequest // the others only have a title, a commit, its date, and maybe a branch
	Kind              store.PreviewKind
	Ref               string // the branch, the tag or the commit
	// Under is the pull request that shows this branch already.
	Under int
}

// Key names it among the previews of its app.
func (r Shown) Key() string { return store.PreviewKey(r.Kind, r.Number, r.Ref) }

func (r Shown) tag() string {
	if r.Kind == store.TagPreview {
		return r.Ref
	}
	return ""
}

func (r Shown) String() string {
	if r.Kind == store.PullPreview {
		return "the pull request " + r.Key()
	}
	return "the " + string(r.Kind) + " " + r.Ref
}

// shownBy is what an existing preview shows, for when the repository does not say.
func shownBy(child store.App) Shown {
	is := child.Config.Preview
	return Shown{
		PullRequest: forge.PullRequest{
			Number: is.Number, Title: is.Title, Author: is.Author, URL: is.URL, Branch: child.Config.Branch, Commit: is.Commit, UpdatedAt: is.PushedAt,
		},
		Kind: is.Kind, Ref: is.Ref,
	}
}

// PreviewTriggersRequest changes what gets a preview. What is nil does not change.
type PreviewTriggersRequest struct {
	Pulls    *bool
	Drafts   *bool
	Label    *string
	Branches *[]string
	Tags     *string
	Follow   *bool // the new commits, without anyone asking
}

func (req PreviewTriggersRequest) apply(t store.PreviewTriggers) (store.PreviewTriggers, error) {
	for to, from := range map[*bool]*bool{&t.NoPulls: req.Pulls, &t.NoDrafts: req.Drafts, &t.OnDemand: req.Follow} {
		if from != nil {
			*to = !*from
		}
	}
	if req.Label != nil {
		t.Label = strings.TrimSpace(*req.Label)
		if len(t.Label) > maxPattern || strings.ContainsAny(t.Label, "\r\n") {
			return t, invalid("the label must have at most %d characters, on one line", maxPattern)
		}
	}
	if req.Branches != nil {
		t.Branches = nil
		for _, pattern := range *req.Branches {
			if pattern = strings.TrimSpace(pattern); pattern == "" || slices.Contains(t.Branches, pattern) {
				continue
			}
			if err := checkPattern(pattern); err != nil {
				return t, err
			}
			t.Branches = append(t.Branches, pattern)
		}
		if len(t.Branches) > maxPatterns {
			return t, invalid("give at most %d patterns of branches", maxPatterns)
		}
	}
	if req.Tags != nil {
		t.Tags = strings.TrimSpace(*req.Tags)
		return t, checkPattern(t.Tags)
	}
	return t, nil
}

func checkPattern(pattern string) error {
	if _, err := path.Match(pattern, ""); err != nil || len(pattern) > maxPattern {
		return invalid("invalid pattern %q: use a name such as develop, or a star such as feat/*, in at most %d characters", pattern, maxPattern)
	}
	return nil
}

// followsBranch says whether a branch gets a preview by itself. The one that is online
// has no use for it.
func followsBranch(a store.App, branch string) bool {
	if a.Config.OnBranch() && a.Config.Branch == branch {
		return false
	}
	return slices.ContainsFunc(a.Config.Previews.Branches, func(p string) bool { return matches(p, branch) })
}

func followedTag(a store.App, tags map[string]string) string {
	if a.Config.Previews.Tags == "" {
		return ""
	}
	return newestTag(tags, a.Config.Previews.Tags)
}

// refusedPreview says why something is not to have a preview, whatever its commit, if so.
func refusedPreview(rules *store.AppPreviews, r Shown) PreviewReason {
	switch {
	case r.Under != 0:
		return PreviewUnder
	case r.Kind != store.PullPreview:
		return ""
	case r.Fork:
		return PreviewOfFork
	case rules.NoPulls:
		return PreviewByHand
	case r.Draft && rules.NoDrafts:
		return PreviewOfDraft
	case rules.Label != "" && !r.HasLabel(rules.Label):
		return PreviewNoLabel
	}
	return ""
}

// wants says what to read in a repository.
type wants struct{ pulls, refs bool }

func (w wants) with(o wants) wants { return wants{w.pulls || o.pulls, w.refs || o.refs} }

func wantsOf(a store.App, children []store.App) wants {
	rules := a.Config.Previews
	w := wants{pulls: !rules.NoPulls, refs: len(rules.Branches) > 0 || rules.Tags != ""}
	for _, child := range children {
		switch child.Config.Preview.Kind {
		case store.PullPreview:
			w.pulls = true
		case store.BranchPreview:
			w.refs = true
		}
	}
	return w
}

// glimpse is what a repository has now.
type glimpse struct {
	wants
	client *forge.Client
	pulls  []forge.PullRequest
	refs   source.Refs
}

func (p *previewer) read(ctx context.Context, c store.AppConfig, w wants) (glimpse, error) {
	out := glimpse{wants: w}
	var err error
	if out.client, err = p.service.forgeByID(ctx, c.Forge); err != nil {
		return out, err
	}
	if w.pulls {
		if out.pulls, err = out.client.PullRequests(ctx, c.Repository.URL); err != nil {
			return out, err
		}
	}
	if w.refs {
		found, err := p.service.offers(ctx, c, false)
		if err != nil {
			return out, err
		}
		out.refs = found.Refs
	}
	return out, nil
}

// shown lists what may have a preview of an app, and what its previews show if the
// repository still has it.
func (p *previewer) shown(ctx context.Context, a store.App, children []store.App, now glimpse) ([]Shown, error) {
	rules := a.Config.Previews
	have, asked := map[string]bool{}, map[string]bool{}
	for _, child := range children {
		have[child.Config.Preview.Key()] = true
		asked[child.Config.Preview.Key()] = child.Config.Preview.Manual
	}
	var out []Shown
	under := map[string]int{} // the pull requests that keep their preview, by branch
	for _, pull := range now.pulls {
		r := Shown{PullRequest: pull}
		if rules.NoPulls && !have[r.Key()] {
			continue
		}
		out = append(out, r)
		if !pull.Fork && (asked[r.Key()] || refusedPreview(rules, r) == "") {
			under[pull.Branch] = pull.Number
		}
	}
	var refs []Shown
	for _, name := range slices.Sorted(maps.Keys(now.refs.Branches)) {
		r := branchShown(name, now.refs.Branches[name])
		if have[r.Key()] || followsBranch(a, name) {
			r.Under = under[name]
			refs = append(refs, r)
		}
	}
	if len(refs) > maxShownBranches {
		return nil, invalid("more than %d branches would have a preview: give a narrower pattern", maxShownBranches)
	}
	if tag := followedTag(a, now.refs.Tags); tag != "" {
		refs = append(refs, tagShown(tag, now.refs.Tags[tag]))
	}
	for _, r := range refs {
		var err error
		if r.UpdatedAt, err = p.date(ctx, now.client, a.Config.Repository.URL, r.Commit); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func branchShown(name, commit string) Shown {
	return Shown{PullRequest: forge.PullRequest{Title: name, Branch: name, Commit: commit}, Kind: store.BranchPreview, Ref: name}
}

func tagShown(name, commit string) Shown {
	return Shown{PullRequest: forge.PullRequest{Title: name, Commit: commit}, Kind: store.TagPreview, Ref: name}
}

// date says when a commit was made, which never changes.
func (p *previewer) date(ctx context.Context, client *forge.Client, address, commit string) (time.Time, error) {
	p.mu.Lock()
	at, known := p.dates[commit]
	p.mu.Unlock()
	if known {
		return at, nil
	}
	at, err := client.CommitTime(ctx, address, commit)
	if err != nil {
		return at, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.dates) >= maxDates {
		clear(p.dates)
	}
	p.dates[commit] = at
	return at, nil
}

func sameTriggers(a, b store.App) bool {
	return reflect.DeepEqual(a.Config.Previews.PreviewTriggers, b.Config.Previews.PreviewTriggers)
}

// PreviewStart is what someone wants to see: one of the three.
type PreviewStart struct {
	Branch string
	Tag    string
	Commit string
}

// CreatePreview makes the preview of a branch, of a tag or of a commit, or deploys it
// again. It stays until someone deletes it, or for as long as any other without a commit.
func (s *Service) CreatePreview(ctx context.Context, name string, req PreviewStart) (Previews, error) {
	a, children, err := s.showing(ctx, name)
	if err != nil {
		return Previews{}, err
	}
	req.Commit = strings.ToLower(strings.TrimSpace(req.Commit))
	given := slices.DeleteFunc([]string{req.Branch, req.Tag, req.Commit}, func(v string) bool { return v == "" })
	switch {
	case len(given) != 1:
		return Previews{}, invalid("give a branch, a tag or a commit, and only one of them")
	case req.Commit != "" && !commitPattern.MatchString(req.Commit):
		return Previews{}, invalid("invalid commit %q: give its 40 characters", req.Commit)
	}
	looking, cancel := context.WithTimeout(ctx, watchTimeout)
	defer cancel()
	now, err := s.previewer.read(looking, a.Config, wantsOf(a, children).with(wants{refs: true}))
	if err != nil {
		return Previews{}, err
	}
	var r Shown
	switch {
	case req.Commit != "":
		if err := s.checkShown(looking, a, now.refs, req.Commit); err != nil {
			return Previews{}, err
		}
		if _, err := s.previewer.date(looking, now.client, a.Config.Repository.URL, req.Commit); err != nil {
			return Previews{}, err
		}
		r = Shown{PullRequest: forge.PullRequest{Title: req.Commit[:8], Commit: req.Commit}, Kind: store.CommitPreview, Ref: req.Commit}
	case req.Tag != "":
		r = tagShown(req.Tag, now.refs.Tags[req.Tag])
	default:
		r = branchShown(req.Branch, now.refs.Branches[req.Branch])
	}
	if r.Commit == "" {
		return Previews{}, instance.Errorf(instance.CodeNotFound, "the repository does not have %s", r)
	}
	return s.startShown(looking, a, children, now, r, false)
}

// checkShown refuses the commit that is not known to be of the repository: the forges give
// any commit, even one that a stranger proposes.
func (s *Service) checkShown(ctx context.Context, a store.App, refs source.Refs, commit string) error {
	if administers(ctx) {
		return nil
	}
	for _, tips := range []map[string]string{refs.Branches, refs.Tags} {
		for _, hash := range tips {
			if hash == commit {
				return nil
			}
		}
	}
	return s.checkFollowed(ctx, a.Config, commit)
}

// StartPreview deploys a preview again, or makes one that could be there: the pull request
// of a number, or a branch or a tag that the triggers follow.
//
// fresh fills its databases again, as for a new one.
func (s *Service) StartPreview(ctx context.Context, name, key string, fresh bool) (Previews, error) {
	a, children, err := s.showing(ctx, name)
	if err != nil {
		return Previews{}, err
	}
	looking, cancel := context.WithTimeout(ctx, watchTimeout)
	defer cancel()
	need := wantsOf(a, children)
	if !strings.Contains(key, "-") {
		need.pulls = true
	}
	now, err := s.previewer.read(looking, a.Config, need)
	if err != nil {
		return Previews{}, err
	}
	for _, pull := range now.pulls {
		if r := (Shown{PullRequest: pull}); r.Key() == key {
			if r.Fork {
				return Previews{}, invalid("the pull request %d comes from another repository: anyone could run something here with it", r.Number)
			}
			return s.startShown(looking, a, children, now, r, fresh)
		}
	}
	list, err := s.previewer.shown(looking, a, children, now)
	if err != nil {
		return Previews{}, err
	}
	if r, there := find(list, key); there {
		return s.startShown(looking, a, children, now, r, fresh)
	}
	i := slices.IndexFunc(children, func(c store.App) bool { return c.Config.Preview.Key() == key })
	switch {
	case !strings.Contains(key, "-"):
		return Previews{}, instance.Errorf(instance.CodeNotFound, "the repository has no open pull request %s", key)
	case i < 0:
		return Previews{}, instance.Errorf(instance.CodeNotFound, "%q has no preview %q: give the branch, the tag or the commit to make one", name, key)
	}
	return s.startShown(looking, a, children, now, shownBy(children[i]), fresh) // a commit, or what is gone from the repository
}

func (s *Service) startShown(ctx context.Context, a store.App, children []store.App, now glimpse, r Shown, fresh bool) (Previews, error) {
	manual := false
	switch r.Kind {
	case store.PullPreview:
		manual = refusedPreview(a.Config.Previews, r) != ""
	case store.BranchPreview:
		manual = !followsBranch(a, r.Ref)
		list, err := s.previewer.shown(ctx, a, children, now)
		if err != nil {
			return Previews{}, err
		}
		for _, o := range list {
			if o.Kind == store.BranchPreview || o.Branch != r.Ref || o.Fork {
				continue
			}
			made := slices.ContainsFunc(children, func(c store.App) bool { return c.Config.Preview.Manual && c.Config.Preview.Key() == o.Key() })
			if made || refusedPreview(a.Config.Previews, o) == "" {
				return Previews{}, invalid("the pull request %d already shows the branch %q: deploy its preview", o.Number, r.Ref)
			}
		}
	case store.TagPreview:
		manual = followedTag(a, now.refs.Tags) != r.Ref
	case store.CommitPreview:
		manual = true
	}
	if err := s.previewer.start(ctx, a, r, manual, fresh); err != nil {
		return Previews{}, err
	}
	return s.Previews(ctx, a.Name)
}

// showing finds an app that has previews.
func (s *Service) showing(ctx context.Context, name string) (store.App, []store.App, error) {
	a, err := s.previewed(ctx, name)
	if err != nil {
		return a, nil, err
	}
	if !shows(a) {
		return a, nil, invalid("%q has no previews: turn them on first", name)
	}
	apps, err := s.store.Apps(ctx)
	return a, previewsOf(apps, a.ID), err
}
