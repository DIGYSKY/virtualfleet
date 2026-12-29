package core

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"uuid"

	"golang.org/x/crypto/bcrypt"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/compose"
	"github.com/DIGYSKY/virtualfleet/internal/forge"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/source"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

// The preview of a pull request is an app of its own, which VirtualFleet makes, follows and
// deletes with it (ADR-0043). Nothing of the app that it previews is given to it but
// the way to build it.

const (
	previewsSuffix = "-previews" // of their group, after the project
	previewInfix   = "-pr-"

	defaultPreviews    = 3
	maxPreviews        = 20
	defaultPreviewDays = 7
	maxPreviewDays     = 90

	// What the previews of a project have together, and a container that asks for
	// nothing.
	previewsVCPU   = 4
	previewsMemory = 4 << 30
	previewVCPU    = 0.5
	previewMemory  = 512 << 20

	// addressVariable tells a preview where it is.
	addressVariable = "VF_URL"
)

// Previews says how an app shows its pull requests, and which ones it shows.
type Previews struct {
	On      bool
	Domain  string
	Most    int
	Days    int
	Names   []string // of their variables, whose values never come out
	Missing []string // the variables of the app that they do not have
	Group   string   // of their instances, empty in the VM of a project
	// Error says why the pull requests cannot be read.
	Error    string
	LookedAt time.Time
	// Subdomain and Certificate are for all the addresses, once there is one.
	Subdomain   *Subdomain
	Certificate *Certificate
	Items       []PullPreview // the last changed first
}

// PreviewReason says why a pull request has no preview.
type PreviewReason string

// The reasons.
const (
	PreviewSoon    PreviewReason = "soon"  // at the next look
	PreviewOfFork  PreviewReason = "fork"  // someone else could run anything here
	PreviewTooMany PreviewReason = "limit" // there is no room
	PreviewIdle    PreviewReason = "idle"  // no commit for a while
	PreviewLeft    PreviewReason = "left"  // it was taken away: another commit brings it back
)

// PullPreview is an open pull request, and its preview if it has one.
type PullPreview struct {
	forge.PullRequest
	App     *App
	Address string
	Until   time.Time // when it goes away, without a commit
	Reason  PreviewReason
	Problem string // why it could not be made
}

// PreviewsRequest changes how an app shows its pull requests. What is nil does not
// change, and a value that is nil goes away.
type PreviewsRequest struct {
	On     *bool
	Domain *string
	Most   *int
	Days   *int
	Values map[string]*string
}

// previewer keeps the previews as the pull requests are.
type previewer struct {
	service *Service
	log     *slog.Logger
	lock    sync.Mutex // one change of the previews at a time

	mu   sync.Mutex
	seen map[string]pulls // by app
}

// pulls is what the last look at a repository gave.
type pulls struct {
	list     []forge.PullRequest
	at       time.Time
	failure  string
	problems map[int]string
}

func newPreviewer(s *Service, log *slog.Logger) *previewer {
	return &previewer{service: s, log: log, seen: map[string]pulls{}}
}

func (p *previewer) known(id string) pulls {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.seen[id]
}

// remember says whether something changed for who looks at it.
func (p *previewer) remember(id string, now pulls) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	was := p.seen[id]
	p.seen[id] = now
	return was.at.IsZero() || was.failure != now.failure || !slices.Equal(was.list, now.list) || !maps.Equal(was.problems, now.problems)
}

func previewsOf(apps []store.App, id string) []store.App {
	return slices.DeleteFunc(slices.Clone(apps), func(a store.App) bool { return a.Config.Preview == nil || a.Config.Preview.AppID != id })
}

func shows(a store.App) bool { return a.Config.Previews != nil && a.Config.Previews.On }

func previewHost(app string, number int, domain string) string {
	return app + "-" + strconv.Itoa(number) + "." + domain
}

// round looks at the pull requests of each repository, then makes the previews what
// they must be.
func (p *previewer) round(ctx context.Context) error {
	apps, err := p.service.store.Apps(ctx)
	if err != nil {
		return err
	}
	type key struct{ forge, url string }
	groups := map[key][]store.App{}
	for _, a := range apps {
		if shows(a) {
			k := key{a.Config.Forge, a.Config.Repository.URL}
			groups[k] = append(groups[k], a)
		}
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, watchLimit)
	for _, group := range groups {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			reading, cancel := context.WithTimeout(ctx, watchTimeout)
			defer cancel()
			list, failure := p.read(reading, group[0].Config)
			for _, a := range group {
				if err := p.settle(ctx, a, list, failure); err != nil && ctx.Err() == nil {
					p.log.Error("cannot follow the pull requests", "app", a.Name, "error", err)
				}
			}
		})
	}
	wg.Wait()
	return p.tidy(ctx)
}

// read lists the open pull requests of a repository.
func (p *previewer) read(ctx context.Context, c store.AppConfig) ([]forge.PullRequest, error) {
	client, err := p.service.forgeByID(ctx, c.Forge)
	if err != nil {
		return nil, err
	}
	return client.PullRequests(ctx, c.Repository.URL)
}

// tidy takes away the previews of the apps that show none any more, then their group.
func (p *previewer) tidy(ctx context.Context) error {
	p.lock.Lock()
	defer p.lock.Unlock()
	apps, err := p.service.store.Apps(ctx)
	if err != nil {
		return err
	}
	used := map[string]bool{}
	for _, a := range apps {
		if shows(a) {
			used[a.Project+previewsSuffix] = true
		}
		if a.Config.Preview == nil {
			continue
		}
		used[a.Config.Preview.Group] = true
		if !slices.ContainsFunc(apps, func(o store.App) bool { return o.ID == a.Config.Preview.AppID && shows(o) }) {
			p.remove(ctx, a)
		}
	}
	groups, err := p.service.store.Groups(ctx)
	if err != nil {
		return err
	}
	for _, g := range groups {
		if !g.Config.Previews || used[g.Name] {
			continue
		}
		if err := p.service.DeleteGroup(ctx, g.Name); err != nil && ctx.Err() == nil { // its last instances may still go
			p.log.Debug("the group of the previews stays for now", "group", g.Name, "error", err)
		}
	}
	return nil
}

// settle makes the previews of an app what its pull requests are.
func (p *previewer) settle(ctx context.Context, before store.App, list []forge.PullRequest, failure error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	p.lock.Lock()
	defer p.lock.Unlock()
	s := p.service
	apps, err := s.store.Apps(ctx)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(apps, func(a store.App) bool { return a.ID == before.ID })
	if at < 0 || !shows(apps[at]) || apps[at].Config.Repository != before.Config.Repository || apps[at].Config.Forge != before.Config.Forge {
		return nil // it changed while the forge answered
	}
	a := apps[at]
	if failure != nil { // nobody knows what is closed
		now := p.known(a.ID)
		now.at, now.failure = time.Now().UTC(), describe(failure)
		p.tell(a, now)
		return nil
	}
	watches, err := s.store.Watches(ctx)
	if err != nil {
		return err
	}
	now := pulls{list: list, at: time.Now().UTC(), problems: map[int]string{}}
	rest := p.sweep(ctx, a, previewsOf(apps, a.ID), list)
	if !watches[a.ID].Paused {
		p.follow(ctx, a, rest, now)
	}
	p.tell(a, now)
	return nil
}

func (p *previewer) tell(a store.App, now pulls) {
	if p.remember(a.ID, now) {
		p.service.publishApp("previews", a.Name)
	}
}

func find(list []forge.PullRequest, number int) (forge.PullRequest, bool) {
	i := slices.IndexFunc(list, func(r forge.PullRequest) bool { return r.Number == number })
	if i < 0 {
		return forge.PullRequest{}, false
	}
	return list[i], true
}

// lifetime is how long a preview stays without a commit.
func lifetime(rules *store.AppPreviews) time.Duration {
	return time.Duration(rules.Days) * 24 * time.Hour
}

// sweep takes away the previews that have no reason to be, and returns the others.
func (p *previewer) sweep(ctx context.Context, a store.App, children []store.App, list []forge.PullRequest) []store.App {
	rules := a.Config.Previews
	var out []store.App
	for _, child := range children {
		is := child.Config.Preview
		r, open := find(list, is.Number)
		stale := child.Config.Repository != a.Config.Repository || child.Config.Domain != previewHost(a.Name, is.Number, rules.Domain)
		idle := open && r.Commit == is.Commit && time.Since(is.PushedAt) > lifetime(rules)
		if open && !r.Fork && !stale && !idle {
			out = append(out, child)
			continue
		}
		if !p.remove(ctx, child) {
			out = append(out, child) // it still takes room
			continue
		}
		if idle {
			p.leave(ctx, a.ID, is.Number, is.Commit)
			if rules.Left == nil {
				rules.Left = map[int]string{}
			}
			rules.Left[is.Number] = is.Commit // what follows must know it
		}
	}
	closed := false
	for number := range rules.Left {
		_, open := find(list, number)
		closed = closed || !open
	}
	if closed {
		_, err := p.service.deployer.edit(ctx, a.ID, func(a *store.App) {
			maps.DeleteFunc(a.Config.Previews.Left, func(number int, _ string) bool { _, open := find(list, number); return !open })
		})
		if err != nil {
			p.log.Error("cannot forget the closed pull requests", "app", a.Name, "error", err)
		}
	}
	return out
}

// follow deploys the new commits, then makes the previews that are missing.
func (p *previewer) follow(ctx context.Context, a store.App, children []store.App, now pulls) {
	ctx = access.With(ctx, access.Actor{Kind: access.VirtualFleet})
	have := map[int]bool{}
	for _, child := range children {
		is := child.Config.Preview
		have[is.Number] = true
		r, open := find(now.list, is.Number)
		var err error
		switch {
		case !open:
		case r.Commit != is.Commit:
			err = p.push(ctx, child, r, now.at)
		case r.Title != is.Title:
			_, err = p.service.deployer.edit(ctx, child.ID, func(a *store.App) { a.Config.Preview.Title = r.Title })
		}
		if err != nil && ctx.Err() == nil {
			now.problems[is.Number] = describe(err)
		}
	}
	list := slices.Clone(now.list)
	slices.SortStableFunc(list, func(a, b forge.PullRequest) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	for _, r := range list {
		if have[r.Number] || withoutPreview(a.Config.Previews, r) != "" {
			continue
		}
		if len(have) >= a.Config.Previews.Most {
			return
		}
		if err := p.create(ctx, a, r, r.UpdatedAt); err != nil {
			if ctx.Err() != nil {
				return
			}
			now.problems[r.Number] = describe(err)
			p.log.Warn("cannot make a preview", "app", a.Name, "pull request", r.Number, "error", err)
			continue
		}
		have[r.Number] = true
	}
}

// withoutPreview says why a pull request is not to have one, if so.
func withoutPreview(rules *store.AppPreviews, r forge.PullRequest) PreviewReason {
	switch {
	case r.Fork:
		return PreviewOfFork
	case rules.Left[r.Number] == r.Commit:
		return PreviewLeft
	case time.Since(r.UpdatedAt) > lifetime(rules):
		return PreviewIdle
	}
	return ""
}

// create makes the app of a preview. Its settings come with each version.
func (p *previewer) create(ctx context.Context, a store.App, r forge.PullRequest, pushed time.Time) error {
	name := a.Name + previewInfix + strconv.Itoa(r.Number)
	if err := checkName("name of the preview", name); err != nil {
		return err
	}
	group, err := p.group(ctx, a)
	if err != nil {
		return err
	}
	c := a.Config
	child := store.App{
		ID: uuid.NewV4().String(), ProjectID: a.ProjectID, Project: a.Project, ProjectVM: a.ProjectVM, Name: name,
		CreatedAt: time.Now().UTC().Truncate(time.Millisecond),
		Config: store.AppConfig{
			Repository: c.Repository, Forge: c.Forge, Branch: r.Branch, Trigger: store.Manual, Compose: c.Compose, Service: c.Service, Dockerfile: c.Dockerfile,
			Context: c.Context, Target: c.Target, Port: c.Port, Domain: previewHost(a.Name, r.Number, c.Previews.Domain), HTTPS: true,
			Preview: &store.AppPreview{AppID: a.ID, Group: group, Number: r.Number, Title: r.Title, Author: r.Author, URL: r.URL, PushedAt: pushed},
		},
	}
	if err := p.service.store.PutApp(ctx, child); errors.Is(err, store.ErrNameTaken) {
		return appTaken(name)
	} else if err != nil {
		return err
	}
	p.service.publishApp("created", name)
	p.log.Info("new preview", "app", a.Name, "pull request", r.Number, "commit", r.Commit)
	return p.push(ctx, child, r, pushed)
}

// push deploys the last commit of a pull request. It is written down last: a commit
// may be deployed twice, but is never forgotten.
func (p *previewer) push(ctx context.Context, child store.App, r forge.PullRequest, at time.Time) error {
	if _, err := p.service.addRelease(ctx, child, Release{Branch: r.Branch, Commit: source.Commit{Hash: r.Commit}}); err != nil {
		return err
	}
	_, err := p.service.deployer.edit(ctx, child.ID, func(a *store.App) {
		a.Config.Branch = r.Branch
		is := a.Config.Preview
		is.Title, is.Commit, is.PushedAt = r.Title, r.Commit, at
	})
	return err
}

// remove deletes a preview with its volumes. It says whether it is gone: a version that
// goes online must end first.
func (p *previewer) remove(ctx context.Context, child store.App) bool {
	_, err := p.service.deleteApp(ctx, child.Name, false)
	if err == nil || instance.CodeOf(err) == instance.CodeNotFound {
		p.log.Info("preview deleted", "app", child.Name)
		return true
	}
	if ctx.Err() == nil {
		p.log.Warn("a preview stays for now", "app", child.Name, "error", err)
	}
	return false
}

// leave remembers that nobody wants the preview of a commit any more.
func (p *previewer) leave(ctx context.Context, id string, number int, commit string) {
	_, err := p.service.deployer.edit(ctx, id, func(a *store.App) {
		if rules := a.Config.Previews; rules != nil {
			if rules.Left == nil {
				rules.Left = map[int]string{}
			}
			rules.Left[number] = commit
		}
	})
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		p.log.Error("cannot remember that a preview is gone", "error", err)
	}
}

// group makes sure that the previews of a project have a group of their own, closed to
// the rest. It follows the project on the access to the Internet.
func (p *previewer) group(ctx context.Context, a store.App) (string, error) {
	name := a.Project + previewsSuffix
	if a.ProjectVM != "" { // the VM keeps them apart from the other projects
		return name, nil
	}
	s := p.service
	of, err := s.findGroup(ctx, a.Project)
	if err != nil {
		return "", err
	}
	g, err := s.findGroup(ctx, name)
	if instance.CodeOf(err) == instance.CodeNotFound {
		if err := checkName("group", name); err != nil {
			return "", err
		}
		err := s.store.CreateGroup(ctx, store.Group{
			Name: name, Description: "The previews of the pull requests of " + a.Project, CreatedAt: time.Now().UTC().Truncate(time.Millisecond),
			Config: store.GroupConfig{Isolated: true, Offline: of.Config.Offline, Previews: true, Limits: Limits{VCPU: previewsVCPU, Memory: previewsMemory}},
		}, nil)
		if err == nil {
			s.publishGroup("created", name)
		}
		return name, err
	}
	if err != nil {
		return "", err
	}
	if !g.Config.Previews {
		return "", invalid("the group %q is not for previews, which need this name: delete it, or rename the project", name)
	}
	if g.Config.Offline != of.Config.Offline {
		_, _, err = s.ChangeGroup(ctx, GroupRequest{Name: name, Internet: new(!of.Config.Offline), Restart: true})
	}
	return name, err
}

// boundPreview gives a container the limits that the quota of the previews needs.
func boundPreview(spec *instance.Spec, limits Limits) {
	fill(&spec.VCPU, previewVCPU)
	fill(&spec.Memory, previewMemory)
	if limits.VCPU > 0 {
		spec.VCPU = min(spec.VCPU, limits.VCPU)
	}
	if limits.Memory > 0 {
		spec.Memory = min(spec.Memory, limits.Memory)
	}
}

// shapePreview copies what says how a container runs, but nothing of what it can
// reach.
func shapePreview(to *instance.Spec, from instance.Spec) {
	from = from.Clone()
	to.VCPU, to.Memory, to.SharedMemory = from.VCPU, from.Memory, from.SharedMemory
	to.Command, to.Entrypoint, to.Directory, to.User, to.Init = from.Command, from.Entrypoint, from.Directory, from.User, from.Init
	to.ReadOnly, to.Tmpfs, to.Health = from.ReadOnly, from.Tmpfs, from.Health
	to.StopSignal, to.StopTimeout = from.StopSignal, from.StopTimeout
	to.Env, to.Mounts = from.Env, from.Mounts
}

// previewVariable is one that has a value for the previews. The files that are secrets of
// the app need one too, under their paths.
const previewVariable = "variable of the previews"

// variablesOf names what an app gives to its containers and to its builds.
func (s *Service) variablesOf(ctx context.Context, a store.App) ([]string, error) {
	c := a.Config
	names := slices.Concat(slices.Collect(maps.Keys(c.Args)), slices.Collect(maps.Keys(c.Secrets)), slices.Collect(maps.Keys(c.Shared)))
	if c.Compose == "" {
		spec, err := s.specOf(ctx, a)
		if err != nil {
			return nil, err
		}
		for _, list := range []map[string]string{spec.Env, spec.EnvSecrets, spec.FileSecrets, c.Next.Env, c.Next.EnvSecrets} {
			names = slices.AppendSeq(names, maps.Keys(list))
		}
	}
	apps, err := s.store.Apps(ctx)
	if err != nil {
		return nil, err
	}
	for _, l := range c.Links {
		if i := slices.IndexFunc(apps, func(o store.App) bool { return o.ID == l.AppID }); i >= 0 {
			values, err := linkValues(apps[i], l.Prefix)
			if err != nil {
				return nil, err
			}
			names = slices.AppendSeq(names, maps.Keys(values))
		}
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

func lacking(names []string, values map[string]string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool { _, given := values[name]; return given })
}

// mirror gives a preview the settings that its app has now. A variable that has no
// value for the previews stops it.
func (d *deployer) mirror(ctx context.Context, child store.App, out *journal) (store.App, error) {
	s := d.service
	a, err := d.app(ctx, child.Config.Preview.AppID)
	if errors.Is(err, store.ErrNotFound) || err == nil && !shows(a) {
		return child, invalid("the app that this is a preview of no longer shows its pull requests")
	}
	if err != nil {
		return child, err
	}
	names, err := s.variablesOf(ctx, a)
	if err != nil {
		return child, err
	}
	rules := a.Config.Previews
	if missing := lacking(names, rules.Values); len(missing) > 0 {
		return child, invalid("the previews have no value for %s: give them one in the previews of %q, even an empty one. What the app has is never given to them", strings.Join(missing, ", "), a.Name)
	}
	spec, err := s.specOf(ctx, a)
	if err != nil {
		return child, err
	}
	g, err := s.findGroup(ctx, child.Group())
	if err != nil {
		return child, err
	}
	address := "https://" + previewHost(a.Name, child.Config.Preview.Number, rules.Domain)
	return d.edit(ctx, child.ID, func(child *store.App) {
		c, from := &child.Config, a.Config
		c.Compose, c.Service, c.Dockerfile, c.Context, c.Target, c.Port = from.Compose, from.Service, from.Dockerfile, from.Context, from.Target, from.Port
		c.Args, c.Secrets = map[string]string{}, map[string]string{}
		c.Shared, c.Next, c.Given = nil, store.Next{}, store.AppGiven{}
		rest := maps.Clone(rules.Values)
		if rest == nil {
			rest = map[string]string{}
		}
		files := map[string]string{}
		for name, value := range rest { // those that are files of the container
			if path.IsAbs(name) {
				if delete(rest, name); c.Compose == "" && spec.FileSecrets[name] != "" {
					files[name] = value
				}
			}
		}
		if _, given := rest[addressVariable]; !given {
			rest[addressVariable] = address
		}
		if c.Compose != "" {
			c.Secrets, c.Spec = rest, instance.Spec{} // the log hides them
			return
		}
		for name, value := range rules.Values { // what is for the build is not for the program, unless it was
			_, plain := from.Args[name]
			_, own := from.Secrets[name]
			_, shared := from.Shared[name]
			secret := own || shared
			if plain {
				c.Args[name] = value
			}
			if secret {
				c.Secrets[name] = value
			}
			if (plain || secret) && !spec.HasVariable(name) {
				delete(rest, name)
			}
		}
		c.Spec = instance.Spec{Restart: spec.Restart}
		shapePreview(&c.Spec, spec)
		if len(files) > 0 {
			c.Spec.FileValues = files
		}
		c.Spec.Env, c.Spec.Mounts = rest, previewMounts(child.Name, spec.Mounts, out)
		boundPreview(&c.Spec, g.Config.Limits)
	})
}

// previewMounts gives empty volumes of its own to a preview.
func previewMounts(name string, list []instance.Mount, out *journal) []instance.Mount {
	var mounts []instance.Mount
	taken := map[string]string{} // by volume of the app
	for _, m := range list {
		if path.IsAbs(m.Source) {
			out.say("WARNING: the preview does not get " + m.Target + ", which comes from the node")
			continue
		}
		volume, again := taken[m.Source]
		if !again || m.Source == "" {
			volume = name + "-data"
			if len(taken) > 0 {
				volume += "-" + strconv.Itoa(len(taken)+1)
			}
			taken[cmp.Or(m.Source, m.Target)] = volume
		}
		m.Source = volume
		mounts = append(mounts, m)
	}
	return mounts
}

// boundServices does for the services of a file of Compose what mirror does for a
// container.
func (d *deployer) boundServices(ctx context.Context, a store.App, plan *compose.Plan) error {
	g, err := d.service.findGroup(ctx, a.Group())
	if err != nil {
		return err
	}
	for i := range plan.Services {
		boundPreview(&plan.Services[i].Spec, g.Config.Limits)
	}
	return nil
}

func previewsPassword(projectID string) string { return "previews-password " + projectID }

// passwordOf reads the password of the previews of a project, and makes it the first
// time.
func (s *Service) passwordOf(ctx context.Context, projectID string) (string, error) {
	s.previewer.mu.Lock()
	defer s.previewer.mu.Unlock()
	password, err := s.store.Secret(ctx, previewsPassword(projectID))
	if err != nil || password != "" {
		return password, err
	}
	password = strings.ToLower(rand.Text()[:20])
	return password, s.store.SetSecret(ctx, previewsPassword(projectID), password)
}

// publishPreview opens the address of a preview, behind the password of the project,
// or makes it lead to what its last version is.
func (s *Service) publishPreview(ctx context.Context, a store.App, target store.Instance) error {
	c := a.Config
	if c.Port == 0 {
		return invalid("give the port of the app, to publish its previews")
	}
	password, err := s.passwordOf(ctx, a.ProjectID)
	if err != nil {
		return err
	}
	e, _, err := s.findEntrypoint(ctx, a.Name)
	if err == nil {
		req := EntrypointRequest{Name: a.Name}
		switch {
		case !opensPreview(a, e):
			return entrypointTaken(a.Name)
		case bcrypt.CompareHashAndPassword([]byte(e.Spec.Password), []byte(password)) != nil:
			hash, err := hashVisitors(password)
			if err != nil {
				return err
			}
			req.hash = &hash
		case e.TargetID == target.ID && e.Spec.TargetPort == c.Port:
			return nil
		}
		req.Target, req.TargetPort = &target.Name, &c.Port
		_, err = s.ChangeEntrypoint(ctx, req)
		return err
	}
	if instance.CodeOf(err) != instance.CodeNotFound {
		return err
	}
	hash, err := hashVisitors(password)
	if err != nil {
		return err
	}
	_, shared, _ := strings.Cut(c.Domain, ".")
	_, err = s.CreateEntrypoint(ctx, EntrypointRequest{
		Name: a.Name, Target: &target.Name, TargetPort: &c.Port, Protocol: new(traffic.HTTPS), Host: &c.Domain, AutoCertificate: new(true),
		DNS:    new(false), // the star of the domain leads here
		shared: &shared, hash: &hash,
	})
	return err
}

// PreviewsPassword gives the password that opens the previews of the project of an
// app.
func (s *Service) PreviewsPassword(ctx context.Context, name string) (string, error) {
	a, err := s.previewed(ctx, name)
	if err != nil {
		return "", err
	}
	return s.passwordOf(ctx, a.ProjectID)
}

// SetPreviewsPassword changes it, for every preview of the project. An empty one is
// replaced by a new one. Who was in must give it again.
func (s *Service) SetPreviewsPassword(ctx context.Context, name, password string) (string, error) {
	a, err := s.previewed(ctx, name)
	if err != nil {
		return "", err
	}
	password = cmp.Or(password, strings.ToLower(rand.Text()[:20]))
	if len(password) < minPassword || len(password) > maxPassword {
		return "", invalid("the password must have between %d and %d characters", minPassword, maxPassword)
	}
	hash, err := hashVisitors(password)
	if err != nil {
		return "", err
	}
	if err := s.store.SetSecret(ctx, previewsPassword(a.ProjectID), password); err != nil {
		return "", err
	}
	apps, err := s.store.Apps(ctx)
	if err != nil {
		return "", err
	}
	for _, child := range apps {
		if child.ProjectID != a.ProjectID || child.Config.Preview == nil {
			continue
		}
		if e, _, found := s.findEntrypoint(ctx, child.Name); found != nil || !opensPreview(child, e) {
			continue // not yet
		}
		if _, changed := s.ChangeEntrypoint(ctx, EntrypointRequest{Name: child.Name, hash: &hash}); changed != nil {
			err = errors.Join(err, of(child.Name, changed))
		}
	}
	return password, err
}

// previewed finds an app that can have previews.
func (s *Service) previewed(ctx context.Context, name string) (store.App, error) {
	a, err := s.findApp(ctx, name)
	if err == nil && a.Config.Preview != nil {
		err = invalid("%q is itself a preview", name)
	}
	return a, err
}

// checkPreviews says why an app cannot show its pull requests, if so.
func (s *Service) checkPreviews(ctx context.Context, a store.App, rules *store.AppPreviews) error {
	c := a.Config
	switch {
	case c.Template != "":
		return invalid("%q comes from the catalog: it has no pull requests", a.Name)
	case c.Script != "":
		return invalid("%q runs in VMs that a script sets up: only a Dockerfile or a file of Compose can have previews", a.Name)
	case c.Forge == "":
		return invalid("to see the pull requests, VirtualFleet asks the forge: give %q an access to it", a.Name)
	case c.Port == 0:
		return invalid("give the port of %q first, to publish its previews", a.Name)
	}
	domains, err := s.store.Domains(ctx)
	if err != nil {
		return err
	}
	if len(domains) == 0 {
		return invalid("the previews need a domain that VirtualFleet manages, for their addresses and their certificate: add one first")
	}
	if rules.Domain == "" {
		return invalid("give the domain of the previews, such as preview.%s", domains[0].Name)
	}
	spec := store.EntrypointSpec{Host: rules.Domain}
	if err := normalizeHost(&spec); err != nil {
		return err
	}
	zone, managed := zoneOf(domains, spec.Host)
	switch {
	case !managed:
		return invalid("VirtualFleet does not manage the domain of %q: it can get no certificate for the previews", spec.Host)
	case zone.Name == spec.Host:
		return invalid("the previews need a name of their own under %s, such as preview.%s: every address under it will lead to them", zone.Name, zone.Name)
	case len(previewHost(a.Name, 99999, spec.Host)) > maxHost:
		return invalid("the domain %s is too long for the previews", spec.Host)
	}
	rules.Domain = spec.Host
	return nil
}

// ChangePreviews changes how an app shows its pull requests. To stop deletes the
// previews.
func (s *Service) ChangePreviews(ctx context.Context, name string, req PreviewsRequest) (Previews, error) {
	a, err := s.previewed(ctx, name)
	if err != nil {
		return Previews{}, err
	}
	rules := store.AppPreviews{Most: defaultPreviews, Days: defaultPreviewDays}
	if a.Config.Previews != nil {
		rules = *a.Config.Previews
	}
	was := rules
	set(&rules.On, req.On)
	if req.Domain != nil {
		rules.Domain = strings.TrimSpace(*req.Domain)
	}
	set(&rules.Most, req.Most)
	set(&rules.Days, req.Days)
	if rules.Most < 1 || rules.Most > maxPreviews {
		return Previews{}, invalid("an app can have between 1 and %d previews at the same time", maxPreviews)
	}
	if rules.Days < 1 || rules.Days > maxPreviewDays {
		return Previews{}, invalid("a preview can stay between 1 and %d days without a commit", maxPreviewDays)
	}
	if rules.Values, err = editVariables(previewVariable, rules.Values, req.Values); err != nil {
		return Previews{}, err
	}
	if rules.On {
		if err := s.checkPreviews(ctx, a, &rules); err != nil {
			return Previews{}, err
		}
	}
	if rules.On && !was.On { // better said now than in a minute
		reading, cancel := context.WithTimeout(ctx, watchTimeout)
		defer cancel()
		if _, err := s.previewer.read(reading, a.Config); err != nil {
			return Previews{}, err
		}
	}
	_, err = s.deployer.edit(ctx, a.ID, func(a *store.App) {
		if now := a.Config.Previews; now != nil {
			rules.Left = now.Left
		}
		a.Config.Previews = &rules
	})
	if errors.Is(err, store.ErrNotFound) {
		return Previews{}, instance.Errorf(instance.CodeNotFound, "%q has just been deleted", name)
	}
	if err != nil {
		return Previews{}, err
	}
	s.publishApp("previews", a.Name)
	s.registrar.wake()
	s.watcher.wake()
	return s.Previews(ctx, name)
}

// StartPreview deploys the preview of a pull request again, or makes one that was taken
// away.
func (s *Service) StartPreview(ctx context.Context, name string, number int) (Previews, error) {
	a, err := s.previewed(ctx, name)
	if err != nil {
		return Previews{}, err
	}
	if !shows(a) {
		return Previews{}, invalid("%q does not show its pull requests: turn its previews on first", name)
	}
	reading, cancel := context.WithTimeout(ctx, watchTimeout)
	defer cancel()
	list, err := s.previewer.read(reading, a.Config)
	if err != nil {
		return Previews{}, err
	}
	r, open := find(list, number)
	switch {
	case !open:
		return Previews{}, instance.Errorf(instance.CodeNotFound, "the repository has no open pull request %d", number)
	case r.Fork:
		return Previews{}, invalid("the pull request %d comes from another repository: anyone could run something here with it", number)
	}
	if err := s.previewer.start(ctx, a, r); err != nil {
		return Previews{}, err
	}
	return s.Previews(ctx, name)
}

func (p *previewer) start(ctx context.Context, a store.App, r forge.PullRequest) error {
	p.lock.Lock()
	defer p.lock.Unlock()
	apps, err := p.service.store.Apps(ctx)
	if err != nil {
		return err
	}
	children, now := previewsOf(apps, a.ID), time.Now().UTC()
	if i := slices.IndexFunc(children, func(c store.App) bool { return c.Config.Preview.Number == r.Number }); i >= 0 {
		return p.push(ctx, children[i], r, now)
	}
	if most := a.Config.Previews.Most; len(children) >= most {
		return invalid("%q already has %d previews, as many as it can: delete one, or allow more", a.Name, len(children))
	}
	a, err = p.service.deployer.edit(ctx, a.ID, func(a *store.App) {
		if a.Config.Previews != nil {
			delete(a.Config.Previews.Left, r.Number)
		}
	})
	if err != nil {
		return err
	}
	if !shows(a) {
		return invalid("the previews of %q have just been turned off", a.Name)
	}
	return p.create(ctx, a, r, now)
}

// DeletePreview takes away the preview of a pull request. Its next commit brings it
// back.
func (s *Service) DeletePreview(ctx context.Context, name string, number int) error {
	a, err := s.previewed(ctx, name)
	if err != nil {
		return err
	}
	apps, err := s.store.Apps(ctx)
	if err != nil {
		return err
	}
	for _, child := range previewsOf(apps, a.ID) {
		if child.Config.Preview.Number == number {
			_, err := s.DeleteApp(ctx, child.Name, false)
			return err
		}
	}
	return instance.Errorf(instance.CodeNotFound, "the pull request %d of %q has no preview", number, name)
}

// Previews describes the pull requests of an app, and their previews.
func (s *Service) Previews(ctx context.Context, name string) (Previews, error) {
	a, err := s.previewed(ctx, name)
	if err != nil {
		return Previews{}, err
	}
	rules := a.Config.Previews
	if rules == nil {
		rules = &store.AppPreviews{Most: defaultPreviews, Days: defaultPreviewDays}
	}
	names, err := s.variablesOf(ctx, a)
	if err != nil {
		return Previews{}, err
	}
	out := Previews{
		On: rules.On, Domain: rules.Domain, Most: rules.Most, Days: rules.Days, Names: slices.Sorted(maps.Keys(rules.Values)), Missing: lacking(names, rules.Values),
	}
	if a.ProjectVM == "" {
		out.Group = a.Project + previewsSuffix
	}
	all, err := s.apps(ctx, "")
	if err != nil {
		return out, err
	}
	known := s.previewer.known(a.ID)
	if rules.On {
		out.Error, out.LookedAt = known.failure, known.at
		if err := s.describeAddresses(ctx, rules, &out); err != nil {
			return out, err
		}
	}
	room := rules.Most
	for _, child := range all {
		if is := child.Preview; is != nil && is.AppID == a.ID {
			room--
			r, open := find(known.list, is.Number)
			if !open { // the server has just started, or it is about to go away
				r = forge.PullRequest{Number: is.Number, Title: is.Title, Author: is.Author, URL: is.URL, Branch: child.Branch, Commit: is.Commit, UpdatedAt: is.PushedAt}
			}
			out.Items = append(out.Items, PullPreview{
				PullRequest: r, App: &child, Address: "https://" + child.Address, Until: is.PushedAt.Add(lifetime(rules)), Problem: known.problems[is.Number],
			})
		}
	}
	for _, r := range known.list {
		if !rules.On || slices.ContainsFunc(out.Items, func(o PullPreview) bool { return o.Number == r.Number }) {
			continue
		}
		reason := withoutPreview(rules, r)
		if reason == "" {
			reason = PreviewSoon
			if room <= 0 {
				reason = PreviewTooMany
			}
		}
		out.Items = append(out.Items, PullPreview{PullRequest: r, Reason: reason, Problem: known.problems[r.Number]})
	}
	slices.SortStableFunc(out.Items, func(a, b PullPreview) int {
		return cmp.Or(b.UpdatedAt.Compare(a.UpdatedAt), cmp.Compare(b.Number, a.Number))
	})
	return out, nil
}

// describeAddresses says where the names of the previews lead, and how their
// certificate is.
func (s *Service) describeAddresses(ctx context.Context, rules *store.AppPreviews, out *Previews) error {
	subdomains, err := s.Subdomains(ctx)
	if err != nil {
		return err
	}
	if i := slices.IndexFunc(subdomains, func(d Subdomain) bool { return d.Host == "*."+rules.Domain }); i >= 0 {
		out.Subdomain = &subdomains[i]
	}
	entrypoints, err := s.store.Entrypoints(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(entrypoints, func(e store.Entrypoint) bool { return e.Spec.Shared == rules.Domain })
	if i < 0 {
		return nil
	}
	pair, _, err := s.certifier.stored(ctx, rules.Domain)
	if err != nil {
		return err
	}
	out.Certificate = s.certifier.describe(entrypoints[i], pair)
	return nil
}
