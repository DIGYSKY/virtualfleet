package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/compose"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/recipe"
	"github.com/DIGYSKY/virtualfleet/internal/source"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

const (
	defaultKept   = 5
	maxKept       = 50
	maxText       = 500
	maxBuildValue = 64 << 10 // bytes, of an argument or a secret
)

var variablePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,99}$`)

// Release is one version of an app.
type Release = store.Release

// Project gathers the apps that work together.
type Project struct {
	store.Project
	Apps     []App
	VM       *Instance // where everything of it runs, nil on the node
	Isolated bool      // its group is
}

// App is what VirtualFleet deploys from one repository. Its secrets never come out.
type App struct {
	Name        string
	Project     string
	Repository  string
	Branch      string
	Compose     string // the file, empty with a Dockerfile
	Service     string // the one to publish
	Services    []AppService
	Script      string        // that sets up a VM for each version, instead of a Dockerfile
	Machine     store.Machine // what its VMs have, whatever the script asks for
	Dockerfile  string
	Context     string
	Target      string
	Args        map[string]string
	SecretNames []string
	Shared      map[string]string // the variables that are secrets of its group
	Port        uint16
	Keep        int
	Domain      string // where the first release will be published, empty afterwards
	HTTPS       bool
	CreatedAt   time.Time

	Forge   string // the name of the access, empty for a public repository
	Trigger store.Trigger
	Pattern string
	Approve bool
	Paused  bool
	Offer   *store.Ref // waits for someone to accept it
	// Suggestions are the settings that the Dockerfile now asks for.
	Suggestions []Suggestion
	WatchFail   string    // why the repository cannot be read
	LookedAt    time.Time // the last time that it went well, since the server started

	Template string      // the app of the catalog that it comes from, instead of a repository
	Line     string      // the major version that it follows
	Updates  []AppUpdate // the versions that it can go to
	Links    []AppLink
	UsedBy   []string // the apps that are linked to it

	Previews bool              // it shows its pull requests
	Preview  *store.AppPreview // the pull request that it is the preview of
	Address  string            // of a preview
	Parent   string            // the app that it is a preview of
	serves   bool              // it was made for a preview

	Instance *Instance // nil until the first release is online, or once deleted
	Live     *Release  // the one online
	Latest   *Release  // the last one, unless it was skipped or canceled
	Next     *Release  // the one that waits while another is on its way
}

// AppService is a service of a file of Compose.
type AppService struct {
	Name     string
	Instance *Instance // nil once deleted
}

// AppRequest asks for a new app, or changes one. What is nil does not change.
type AppRequest struct {
	Name       string
	Repository *string
	Branch     *string // the one of the repository when empty
	// Compose is the file that describes the services, instead of a Dockerfile. It
	// may change, but an app keeps its kind. Service is the one to publish.
	Compose    *string
	Service    *string
	Script     *string // sets up a VM for each version, instead of a Dockerfile
	Machine    func(*store.Machine)
	Dockerfile *string
	Context    *string
	Target     *string
	// Args and Secrets are for the build, or the variables of the file of Compose. A
	// value that is nil goes away.
	Args    map[string]*string
	Secrets map[string]*string
	// Shared are more of Secrets: the name of a secret of the group of the project,
	// for each variable.
	Shared  map[string]*string
	Port    *uint16
	Keep    *int
	Forge   *string // the name of the access, empty for a public repository
	Trigger *store.Trigger
	Pattern *string
	Approve *bool
	Paused  *bool
	Links   *[]AppLinkRequest // all of them

	// The rest is only for a creation: the instance and the entrypoint then have a
	// life of their own.
	Project string
	Domain  string
	HTTPS   bool
	Spec    instance.Spec
}

func (s *Service) publishApp(action, name string) {
	s.hub.publish(Event{Time: time.Now().UTC(), Kind: ProjectEvent, Action: action, App: name})
}

func (s *Service) findProject(ctx context.Context, name string) (store.Project, error) {
	list, err := s.store.Projects(ctx)
	if err != nil {
		return store.Project{}, err
	}
	i := slices.IndexFunc(list, func(p store.Project) bool { return p.Name == name })
	if i < 0 {
		return store.Project{}, instance.Errorf(instance.CodeNotFound, "no project is named %q", name)
	}
	return list[i], nil
}

func (s *Service) findApp(ctx context.Context, name string) (store.App, error) {
	list, err := s.store.Apps(ctx)
	if err != nil {
		return store.App{}, err
	}
	i := slices.IndexFunc(list, func(a store.App) bool { return a.Name == name })
	if i < 0 {
		return store.App{}, instance.Errorf(instance.CodeNotFound, "no app is named %q", name)
	}
	return list[i], nil
}

// Projects lists the projects with their apps.
func (s *Service) Projects(ctx context.Context) ([]Project, error) {
	projects, err := s.store.Projects(ctx)
	if err != nil || len(projects) == 0 {
		return nil, err
	}
	apps, err := s.apps(ctx, "")
	if err != nil {
		return nil, err
	}
	v, err := s.look(ctx)
	if err != nil {
		return nil, err
	}
	groups, err := s.store.Groups(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Project, 0, len(projects))
	for _, p := range projects {
		one := Project{Project: p, Isolated: slices.ContainsFunc(groups, func(g store.Group) bool { return g.Name == p.Name && g.Config.Isolated })}
		if i := slices.IndexFunc(v.instances, func(i Instance) bool { return i.ID != "" && i.ID == p.VMID }); i >= 0 {
			one.VM = &v.instances[i]
		}
		for _, a := range apps {
			if a.Project == p.Name && a.Preview == nil && !a.serves { // the app says which previews it has
				one.Apps = append(one.Apps, a)
			}
		}
		out = append(out, one)
	}
	return out, nil
}

// Project describes one project.
func (s *Service) Project(ctx context.Context, name string) (Project, error) {
	if _, err := s.findProject(ctx, name); err != nil {
		return Project{}, err
	}
	list, err := s.Projects(ctx)
	if err != nil {
		return Project{}, err
	}
	i := slices.IndexFunc(list, func(p Project) bool { return p.Name == name })
	if i < 0 {
		return Project{}, instance.Errorf(instance.CodeNotFound, "%q has just been deleted", name)
	}
	return list[i], nil
}

// apps describes the apps, or only the one with this name.
func (s *Service) apps(ctx context.Context, name string) ([]App, error) {
	list, err := s.store.Apps(ctx)
	if err != nil {
		return nil, err
	}
	releases, err := s.store.CurrentReleases(ctx)
	if err != nil {
		return nil, err
	}
	watches, err := s.store.Watches(ctx)
	if err != nil {
		return nil, err
	}
	forges, err := s.store.Forges(ctx)
	if err != nil {
		return nil, err
	}
	v, err := s.look(ctx)
	if err != nil {
		return nil, err
	}
	var out []App
	for _, a := range list {
		if name != "" && a.Name != name {
			continue
		}
		c := a.Config
		one := App{
			Name: a.Name, Project: a.Project, Repository: c.Repository.URL, Branch: c.Branch, Compose: c.Compose, Service: c.Service, Script: c.Script, Machine: c.Machine, Dockerfile: c.Dockerfile, Context: c.Context,
			Target: c.Target, Args: c.Args, SecretNames: slices.Sorted(maps.Keys(c.Secrets)), Shared: c.Shared, Port: c.Port, Keep: c.Keep, CreatedAt: a.CreatedAt,
		}
		one.serves = c.Serves != nil
		if one.Previews, one.Preview = shows(a), c.Preview; c.Preview != nil {
			one.Address, one.Args, one.SecretNames = c.Domain, nil, nil // their values never come out
			if i := slices.IndexFunc(list, func(o store.App) bool { return o.ID == c.Preview.AppID }); i >= 0 {
				one.Parent = list[i].Name
			}
		}
		watch := watches[a.ID]
		one.Trigger, one.Pattern, one.Approve, one.Paused = cmp.Or(c.Trigger, store.Manual), c.Pattern, c.Approve, watch.Paused
		one.Offer, one.WatchFail, one.LookedAt = watch.Offer, watch.Error, s.watcher.lookedAt(a.ID)
		if i := slices.IndexFunc(forges, func(f store.Forge) bool { return f.ID == c.Forge }); i >= 0 {
			one.Forge = forges[i].Name
		}
		if !c.Published {
			one.Domain, one.HTTPS = c.Domain, c.HTTPS
		}
		find := func(id string) *Instance {
			i := slices.IndexFunc(v.instances, func(i Instance) bool { return i.ID != "" && i.ID == id })
			if i < 0 {
				return nil
			}
			return &v.instances[i]
		}
		one.Instance = find(a.InstanceID)
		spec := c.Spec
		if one.Instance != nil && one.Instance.record != nil {
			spec = one.Instance.record.Spec
		}
		one.Suggestions = suggestions(a.Name, c, spec)
		for _, service := range c.Services {
			one.Services = append(one.Services, AppService{Name: service.Name, Instance: find(service.InstanceID)})
		}
		s.describeLinks(&one, a, list)
		for _, r := range releases {
			if r.AppID != a.ID {
				continue
			}
			switch r.Status {
			case store.ReleaseLive:
				one.Live = &r
			case store.ReleaseWaiting:
				one.Next = &r
			}
			if one.Latest == nil || r.Number > one.Latest.Number && r.Status != store.ReleaseWaiting || one.Latest.Status == store.ReleaseWaiting {
				one.Latest = &r
			}
		}
		if one.Latest == one.Next {
			one.Next = nil
		}
		describeUpdates(&one)
		out = append(out, one)
	}
	return out, nil
}

// App describes one app.
func (s *Service) App(ctx context.Context, name string) (App, error) {
	if _, err := s.findApp(ctx, name); err != nil {
		return App{}, err
	}
	list, err := s.apps(ctx, name)
	if err == nil && len(list) == 0 {
		err = instance.Errorf(instance.CodeNotFound, "%q has just been deleted", name)
	}
	if err != nil {
		return App{}, err
	}
	return list[0], nil
}

func checkDescription(text string) (string, error) {
	text = strings.TrimSpace(text)
	if len(text) > maxText || strings.ContainsFunc(text, unicode.IsControl) {
		return "", invalid("the description must be one line of %d characters at most", maxText)
	}
	return text, nil
}

// ProjectRequest asks for a project.
type ProjectRequest struct {
	Name        string
	Description string
	Isolated    bool         // gives its new group a network of its own
	VM          *HomeRequest // where everything of it will run, instead of the node
}

// CreateProject makes a project without any app.
func (s *Service) CreateProject(ctx context.Context, req ProjectRequest) (Project, error) {
	name := req.Name
	if err := checkName("project", name); err != nil {
		return Project{}, err
	}
	if name == instance.DefaultGroup {
		return Project{}, invalid("%q is the group of what belongs to no project: choose another name", name)
	}
	description, err := checkDescription(req.Description)
	if err != nil {
		return Project{}, err
	}
	taken := instance.Errorf(instance.CodeNameTaken, "the name %q is already taken by a project", name)
	if _, err := s.findProject(ctx, name); err == nil {
		return Project{}, taken
	}
	p := store.Project{ID: uuid.NewV4().String(), Name: name, Description: description, CreatedAt: time.Now().UTC().Truncate(time.Millisecond)}
	// The group comes first, with its rules. One that exists keeps its own.
	err = s.store.CreateGroup(ctx, store.Group{Name: name, Config: store.GroupConfig{Isolated: req.Isolated}, CreatedAt: p.CreatedAt}, nil)
	if err != nil && !errors.Is(err, store.ErrNameTaken) {
		return Project{}, err
	}
	forget := func() error { return nil }
	if err == nil {
		forget = func() error { return s.forgetEmptyGroup(context.WithoutCancel(ctx), name) }
	}
	if req.VM != nil { // before the project, which never forgets that it should have one
		if p.VMID, err = s.createHome(ctx, name, *req.VM); err != nil {
			return Project{}, errors.Join(err, forget())
		}
	}
	if err := s.store.PutProject(ctx, p); err != nil {
		if errors.Is(err, store.ErrNameTaken) {
			err = taken
		}
		if req.VM != nil {
			_, undo := s.Act(context.WithoutCancel(ctx), ActionRequest{Name: name + homeSuffix, Action: instance.Delete})
			err = errors.Join(err, undo)
		}
		return Project{}, errors.Join(err, forget())
	}
	s.publishApp("project created", "")
	return s.Project(ctx, name)
}

// ProjectChange has what changes in a project.
type ProjectChange struct {
	Description *string
	Rights      *[]string // what its files of Compose may ask for
}

// ChangeProject changes the description of a project, or its rights. They count from
// the next version of its apps.
func (s *Service) ChangeProject(ctx context.Context, name string, change ProjectChange) (Project, error) {
	p, err := s.findProject(ctx, name)
	if err != nil {
		return Project{}, err
	}
	if change.Description != nil {
		if p.Description, err = checkDescription(*change.Description); err != nil {
			return Project{}, err
		}
	}
	if change.Rights != nil {
		if p.Rights, err = checkRights(*change.Rights); err != nil {
			return Project{}, err
		}
	}
	if err := s.store.PutProject(ctx, p); err != nil {
		return Project{}, err
	}
	s.publishApp("project changed", "")
	return s.Project(ctx, name)
}

// DeleteProject deletes a project that has no app left, with its VM.
func (s *Service) DeleteProject(ctx context.Context, name string) error {
	p, err := s.findProject(ctx, name)
	if err != nil {
		return err
	}
	h, err := s.homeAt(ctx, name, p.VMID)
	if err != nil && instance.CodeOf(err) != instance.CodeNotFound { // else, it is gone already
		return err
	}
	if err := s.checkLeaveHome(ctx, h); err != nil {
		return err
	}
	switch err := s.store.DeleteProject(ctx, p.ID); {
	case errors.Is(err, store.ErrNotEmpty):
		return instance.Errorf(instance.CodeInUse, "the project %q still has apps: delete them first", name)
	case err != nil && !errors.Is(err, store.ErrNotFound):
		return err
	}
	if err := s.store.SetSecret(ctx, previewsPassword(p.ID), ""); err != nil {
		s.monitor.log.Warn("the password of the previews of a project stays", "project", name, "error", err)
	}
	s.publishApp("project deleted", "")
	if h.vm.ID != "" {
		if _, err := s.Act(ctx, ActionRequest{Name: h.vm.Name, Action: instance.Delete}); err != nil {
			return fmt.Errorf("the project is deleted, but not its VM %s: %w", h.vm.Name, err)
		}
	}
	if err := s.forgetEmptyGroup(ctx, name); err != nil {
		s.monitor.log.Warn("the group of a project stays", "group", name, "error", err)
	}
	return nil
}

// Refs lists the branches and the tags of a repository, which is public when there
// is no access.
func (s *Service) Refs(ctx context.Context, address, access string) (source.Refs, error) {
	c, err := s.codeAt(ctx, address, access)
	if err != nil {
		return source.Refs{}, err
	}
	found, err := s.offers(ctx, c, false)
	return found.Refs, err
}

func checkCodePath(what, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", nil
	}
	if len(name) > maxText || strings.ContainsFunc(name, unicode.IsControl) || !filepath.IsLocal(filepath.FromSlash(name)) {
		return "", invalid("invalid %s %q: give its path from the root of the repository", what, name)
	}
	return filepath.ToSlash(filepath.Clean(filepath.FromSlash(name))), nil
}

// edit applies a request to what an app has.
func (s *Service) edit(ctx context.Context, req AppRequest, c *store.AppConfig) error {
	var err error
	if req.Forge != nil {
		c.Forge = ""
		if *req.Forge != "" {
			f, err := s.findForge(ctx, *req.Forge)
			if err != nil {
				return err
			}
			c.Forge = f.ID
		}
	}
	set(&c.Trigger, req.Trigger)
	set(&c.Approve, req.Approve)
	if req.Pattern != nil {
		c.Pattern = strings.TrimSpace(*req.Pattern)
	}
	switch c.Trigger {
	case store.OnCommit, store.Manual, "":
	case store.OnTag, store.OnRelease:
		if _, err := path.Match(c.Pattern, ""); err != nil || len(c.Pattern) > maxText {
			return invalid("invalid pattern %q: use a text such as v*", c.Pattern)
		}
		if c.Trigger == store.OnRelease && c.Forge == "" {
			return invalid("to follow the releases, VirtualFleet asks the forge: give an access to it, or follow the tags")
		}
	default:
		return invalid("unknown trigger %q: use commit, tag, release or manual", c.Trigger)
	}
	if req.Repository != nil {
		if c.Repository.URL, err = source.CheckURL(*req.Repository); err != nil {
			return err
		}
	}
	if req.Branch != nil {
		c.Branch = strings.TrimSpace(*req.Branch)
	}
	if req.Compose != nil {
		if c.Compose, err = checkCodePath("file of Compose", *req.Compose); err != nil {
			return err
		}
	}
	if req.Service != nil {
		c.Service = strings.TrimSpace(*req.Service)
		if len(c.Service) > maxText || strings.ContainsFunc(c.Service, unicode.IsControl) {
			return invalid("invalid service %q", c.Service)
		}
	}
	if req.Script != nil {
		if c.Script, err = checkCodePath("script", *req.Script); err != nil {
			return err
		}
	}
	if req.Machine != nil {
		req.Machine(&c.Machine)
		if err := checkMachine(&c.Machine); err != nil {
			return err
		}
	}
	if req.Dockerfile != nil {
		if c.Dockerfile, err = checkCodePath("Dockerfile", *req.Dockerfile); err != nil {
			return err
		}
	}
	if req.Context != nil {
		if c.Context, err = checkCodePath("build directory", *req.Context); err != nil {
			return err
		}
	}
	if req.Target != nil {
		c.Target = strings.TrimSpace(*req.Target)
		if len(c.Target) > maxText || strings.ContainsFunc(c.Target, unicode.IsSpace) {
			return invalid("invalid build stage %q", c.Target)
		}
	}
	argument, secret := "build argument", "build secret"
	if c.Script != "" {
		argument, secret = "variable", "secret variable"
		if c.Compose != "" || c.Dockerfile != "" || c.Context != "" || c.Target != "" {
			return invalid("%s sets everything up in a VM: a file of Compose, a Dockerfile, a context or a stage do not count", c.Script)
		}
	} else if !reflect.DeepEqual(c.Machine, store.Machine{}) {
		return invalid("only an app that is set up by a script has a VM")
	}
	if c.Compose != "" {
		argument, secret = "variable", "secret variable"
		if c.Dockerfile != "" || c.Context != "" || c.Target != "" {
			return invalid("%s says how to build the services: a Dockerfile, a context or a stage do not count", c.Compose)
		}
	} else if c.Service != "" {
		return invalid("only a file of Compose has services")
	}
	set(&c.Port, req.Port)
	if req.Keep != nil {
		if *req.Keep < 0 || *req.Keep > maxKept {
			return invalid("the number of versions to keep must be between 0 and %d", maxKept)
		}
		c.Keep = *req.Keep
	}
	if c.Args, err = editVariables(argument, c.Args, req.Args); err != nil {
		return err
	}
	if c.Secrets, err = editVariables(secret, c.Secrets, req.Secrets); err != nil {
		return err
	}
	return share(c, req)
}

// share gives to an app the variables that are secrets of its group. A variable has
// one origin: the last that was chosen.
func share(c *store.AppConfig, req AppRequest) error {
	for name, value := range req.Shared {
		if value != nil && (req.Args[name] != nil || req.Secrets[name] != nil) {
			return invalid("the variable %s has a value and a secret: choose one", name)
		}
		if value != nil && *value == "" {
			return invalid("say which secret the variable %s is", name)
		}
	}
	var err error
	if c.Shared, err = editVariables("secret variable", c.Shared, req.Shared); err != nil {
		return err
	}
	c.Args, c.Secrets = maps.Clone(c.Args), maps.Clone(c.Secrets)
	for name := range c.Shared {
		if req.Args[name] != nil || req.Secrets[name] != nil {
			delete(c.Shared, name)
			continue
		}
		delete(c.Args, name)
		delete(c.Secrets, name)
	}
	return nil
}

func editVariables(what string, before map[string]string, change map[string]*string) (map[string]string, error) {
	out := maps.Clone(before)
	for name, value := range change {
		if !variablePattern.MatchString(name) && (what != previewVariable || checkSecretFile(name) != nil) {
			return nil, invalid("invalid name %q for a %s", name, what)
		}
		if value == nil {
			delete(out, name)
			continue
		}
		if len(*value) > maxBuildValue {
			return nil, invalid("the %s %s is too long", what, name)
		}
		if out == nil {
			out = map[string]string{}
		}
		out[name] = *value
	}
	return out, nil
}

// checkSource asks the repository for the branch, and fills it in. It returns what
// there is to deploy, which is empty when there is no tag yet.
func (s *Service) checkSource(ctx context.Context, c *store.AppConfig) (store.Ref, error) {
	found, err := s.offers(ctx, *c, c.Trigger == store.OnRelease)
	if err != nil {
		return store.Ref{}, err
	}
	if len(found.Branches) == 0 {
		return store.Ref{}, invalid("the repository %s has no branch yet", c.Repository.URL)
	}
	c.Branch = cmp.Or(c.Branch, found.Default)
	if _, there := found.Branches[c.Branch]; !there {
		return store.Ref{}, invalid("the repository has no branch %q", c.Branch)
	}
	return found.pick(*c)
}

func noTag(c store.AppConfig) error {
	what := "tag"
	if c.Trigger == store.OnRelease {
		what = "release"
	}
	if c.Pattern != "" {
		return invalid("the repository has no %s that matches %s yet", what, c.Pattern)
	}
	return invalid("the repository has no %s yet", what)
}

func imageOf(app string, number string) string { return compose.BuiltImages + app + ":" + number }

// checkApp applies every rule of a creation. It changes nothing.
func (s *Service) checkApp(ctx context.Context, req AppRequest) (store.App, store.Ref, error) {
	a := store.App{
		ID: uuid.NewV4().String(), Name: req.Name, Project: req.Project, CreatedAt: time.Now().UTC().Truncate(time.Millisecond),
		Config: store.AppConfig{Keep: defaultKept, Trigger: store.OnCommit},
	}
	p, err := s.findProject(ctx, req.Project)
	if err != nil {
		return a, store.Ref{}, err
	}
	a.ProjectID, a.ProjectVM = p.ID, p.VMID
	h, err := s.homeOf(ctx, a)
	if err != nil {
		return a, store.Ref{}, err
	}
	if err := checkName("app", req.Name); err != nil {
		return a, store.Ref{}, err
	}
	apps, err := s.store.Apps(ctx)
	if err != nil {
		return a, store.Ref{}, err
	}
	if slices.ContainsFunc(apps, func(o store.App) bool { return o.Name == req.Name }) {
		return a, store.Ref{}, appTaken(req.Name)
	}
	if req.Repository == nil {
		return a, store.Ref{}, invalid("the address of the repository is missing")
	}
	if err := s.edit(ctx, req, &a.Config); err != nil {
		return a, store.Ref{}, err
	}
	if err := s.checkSecrets(ctx, a.Project, a.Config.Shared); err != nil {
		return a, store.Ref{}, err
	}
	if err := s.setLinks(ctx, &a, req.Links); err != nil {
		return a, store.Ref{}, err
	}
	if req.Keep == nil && a.Config.Script != "" {
		a.Config.Keep = defaultKeptVMs
	}
	if req.Spec.Image != "" {
		return a, store.Ref{}, invalid("the image comes from the repository: do not give one")
	}
	if a.Config.Compose != "" {
		if len(req.Spec.Fields()) > 0 {
			return a, store.Ref{}, invalid("the settings of the containers come from %s: do not give any", a.Config.Compose)
		}
	} else if a.Config.Script != "" {
		if len(req.Spec.Fields()) > 0 {
			return a, store.Ref{}, invalid("the app runs in a VM: give the settings of that VM")
		}
		wants, err := asked(a.Config, recipe.Recipe{})
		if err != nil {
			return a, store.Ref{}, err
		}
		_, err = s.checkFirst(ctx, h, CreateRequest{Name: h.name(machineOf(req.Name, 1)), Kind: instance.VM, Group: p.Name, Spec: machineSpec(a, wants)})
		// Only the script says how much disk it needs, and each version checks that again.
		if guess := a.Config.Machine.Disk == 0; err != nil && (!guess || instance.CodeOf(err) != instance.CodeNoSpace) {
			return a, store.Ref{}, err
		}
	} else {
		if h.vm.ID == "" {
			if err := s.agent.CheckBuild(ctx, h.in); err != nil {
				return a, store.Ref{}, err
			}
		}
		req.Spec.Image, req.Spec.Pull = imageOf(req.Name, "1"), "never"
		checked, err := s.checkFirst(ctx, h, CreateRequest{Name: h.name(req.Name), Kind: instance.Container, Group: p.Name, Spec: req.Spec})
		if err != nil {
			return a, store.Ref{}, err
		}
		a.Config.Spec = checked.Spec
	}
	if err := s.checkDomain(ctx, &a.Config, req); err != nil {
		return a, store.Ref{}, err
	}
	first, err := s.checkSource(ctx, &a.Config)
	return a, first, err
}

// checkFirst checks the first instance of an app. A VM that is not ready yet does not
// prevent the creation of the app, which will wait for it.
func (s *Service) checkFirst(ctx context.Context, h home, req CreateRequest) (CreateRequest, error) {
	if err := h.runs(req.Kind); err != nil {
		return req, err
	}
	checked, err := s.checkCreate(ctx, req)
	if h.vm.ID != "" && instance.CodeOf(err) == instance.CodeUnavailable {
		return normalize(req)
	}
	return checked, err
}

func appTaken(name string) error {
	return instance.Errorf(instance.CodeNameTaken, "the name %q is already taken by an app", name)
}

// checkDomain checks early what would only fail once the app is online.
func (s *Service) checkDomain(ctx context.Context, c *store.AppConfig, req AppRequest) error {
	if req.Domain == "" {
		return nil
	}
	if c.Port == 0 && c.Script == "" { // which may tell it
		return invalid("give the port of the app, to publish it under a domain")
	}
	if c.Spec.Network == noNetwork {
		return invalid("%q has no network: it cannot be published under a domain", req.Name)
	}
	spec := store.EntrypointSpec{Protocol: traffic.HTTP, Host: req.Domain}
	if req.HTTPS {
		spec.Protocol, spec.AutoCertificate = traffic.HTTPS, true
	}
	if err := normalizeHost(&spec); err != nil {
		return err
	}
	others, err := s.store.Entrypoints(ctx)
	if err != nil {
		return err
	}
	for _, o := range others {
		if o.Name == req.Name {
			return entrypointTaken(o.Name)
		}
		if o.Spec.Host == spec.Host && o.Spec.Protocol == spec.Protocol {
			return instance.Errorf(instance.CodeDomainInUse, "the domain %s already leads to the entrypoint %q", spec.Host, o.Name)
		}
	}
	c.Domain, c.HTTPS = spec.Host, req.HTTPS
	return nil
}

// CreateApp records an app, and begins to deploy it.
func (s *Service) CreateApp(ctx context.Context, req AppRequest) (App, error) {
	a, first, err := s.checkApp(ctx, req)
	if err != nil {
		return App{}, err
	}
	switch err := s.store.PutApp(ctx, a); {
	case errors.Is(err, store.ErrNameTaken):
		return App{}, appTaken(a.Name)
	case errors.Is(err, store.ErrNotFound):
		return App{}, instance.Errorf(instance.CodeNotFound, "the project %q has just been deleted", req.Project)
	case err != nil:
		return App{}, err
	}
	s.publishApp("created", a.Name)
	if (first != store.Ref{}) { // else, the first tag will do
		if err := s.watcher.edit(ctx, a, func(w *store.Watch) { w.Seen = first }); err != nil {
			return App{}, err
		}
		if _, err := s.addRelease(ctx, a, Release{Branch: first.Branch, Tag: first.Tag, Commit: source.Commit{Hash: first.Commit}}); err != nil {
			return App{}, err
		}
	}
	return s.App(ctx, a.Name)
}

// ChangeApp changes how an app is built. It counts from the next release.
func (s *Service) ChangeApp(ctx context.Context, req AppRequest) (App, error) {
	s.deployer.lock.Lock()
	defer s.deployer.lock.Unlock()
	a, err := s.findApp(ctx, req.Name)
	if err != nil {
		return App{}, err
	}
	if a.Config.Template != "" {
		return s.changeInstalled(ctx, a, req)
	}
	if a.Config.Preview != nil {
		return App{}, invalid("%q is a preview: it has the settings of its app, and the variables of the previews", a.Name)
	}
	before := a.Config
	if err := s.edit(ctx, req, &a.Config); err != nil {
		return App{}, err
	}
	if err := s.checkSecrets(ctx, a.Project, a.Config.Shared); err != nil {
		return App{}, err
	}
	if err := s.setLinks(ctx, &a, req.Links); err != nil {
		return App{}, err
	}
	c := &a.Config
	if (before.Compose == "") != (c.Compose == "") || (before.Script == "") != (c.Script == "") {
		return App{}, invalid("an app keeps its kind: to go from a Dockerfile, Compose or a script to another of them, create another one")
	}
	if c.Script != "" && req.Machine != nil {
		wants, err := asked(store.AppConfig{Machine: c.Machine}, recipe.Recipe{})
		if err != nil {
			return App{}, err
		}
		spec := machineSpec(a, wants)
		if _, err := normalize(CreateRequest{Name: machineOf(a.Name, 1), Kind: instance.VM, Group: a.Project, Spec: spec}); err != nil {
			return App{}, err
		}
	}
	if c.Compose == "" && c.Script == "" {
		if port := c.Port; port != before.Port {
			c.Port = before.Port
			movePort(c, port)
		}
		if before.Repository != c.Repository || before.Dockerfile != c.Dockerfile || before.Context != c.Context || before.Target != c.Target {
			c.Needs, c.Answered = nil, nil // another file has other needs
		}
	}
	follows := before.Repository != c.Repository || before.Forge != c.Forge || before.Branch != c.Branch || before.Trigger != c.Trigger || before.Pattern != c.Pattern
	var first store.Ref
	if follows {
		if first, err = s.checkSource(ctx, c); err != nil {
			return App{}, err
		}
	}
	if a.Config.Port == 0 && a.Config.Script == "" && a.Config.Domain != "" && !a.Config.Published {
		return App{}, invalid("the port is needed to publish the app under %s", a.Config.Domain)
	}
	if shows(a) {
		if err := s.checkPreviews(ctx, a, c.Previews); err != nil {
			return App{}, fmt.Errorf("the app shows its pull requests: %w", err)
		}
	}
	if err := s.store.PutApp(ctx, a); err != nil {
		return App{}, err
	}
	if err := s.watcher.edit(ctx, a, func(w *store.Watch) {
		if follows { // what is there now is not new
			*w = store.Watch{Seen: first, Paused: w.Paused}
		}
		set(&w.Paused, req.Paused)
		if a.Config.Manual() {
			w.Paused, w.Offer = false, nil
		}
	}); err != nil {
		return App{}, err
	}
	s.publishApp("changed", a.Name)
	s.watcher.wake()
	s.deployer.wake() // fewer images may stay
	return s.App(ctx, a.Name)
}

// PlanDeleteApp says what DeleteApp would do.
func (s *Service) PlanDeleteApp(ctx context.Context, name string, keepVolumes bool) (Plan, error) {
	a, list, err := s.checkDeleteApp(ctx, name)
	if err != nil {
		return Plan{}, err
	}
	plan, err := s.planDeleteServices(ctx, list, keepVolumes)
	if err != nil {
		return plan, err
	}
	if data, there := s.dataOf(ctx, a); there {
		verb := "delete"
		if keepVolumes {
			verb = "keep"
		}
		plan.Volumes = append(plan.Volumes, data.Name)
		plan.Actions = append(plan.Actions, fmt.Sprintf("%s the data disk %s", verb, data.Name))
	}
	networks, err := s.store.Networks(ctx)
	if err != nil {
		return plan, err
	}
	for _, n := range networks {
		if n.AppID == a.ID {
			plan.Actions = append(plan.Actions, "delete the network "+n.Name)
		}
	}
	apps, err := s.store.Apps(ctx)
	if err != nil {
		return plan, err
	}
	for _, child := range previewsOf(apps, a.ID) {
		plan.Actions = append(plan.Actions, "delete the preview "+child.Name+", with its volumes")
	}
	plan.Actions = append(plan.Actions, "forget the app "+a.Name+", with its versions, their images, their logs and what their builds left", "leave the repository as it is")
	return plan, nil
}

// checkDeleteApp also gives the instances to delete, in order.
func (s *Service) checkDeleteApp(ctx context.Context, name string) (store.App, []store.Instance, error) {
	a, err := s.findApp(ctx, name)
	if err != nil {
		return a, nil, err
	}
	if err := s.checkUnlinked(ctx, a); err != nil {
		return a, nil, err
	}
	releases, err := s.store.Releases(ctx, a.ID)
	if err != nil {
		return a, nil, err
	}
	if slices.ContainsFunc(releases, func(r Release) bool { return r.Status == store.ReleaseDeploying }) {
		return a, nil, instance.Errorf(instance.CodeBusy, "a version of %q is being put online: wait for the end", name)
	}
	ids := []string{a.InstanceID}
	if a.Config.Compose != "" {
		ids = nil
		for _, service := range slices.Backward(a.Config.Services) { // those that need the others first
			ids = append(ids, service.InstanceID)
		}
	}
	if a.Config.Script != "" {
		ids = nil
		for _, vm := range a.Config.VMs {
			ids = append(ids, vm.InstanceID)
		}
	}
	var out []store.Instance
	for _, id := range ids {
		i, err := s.store.InstanceByID(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return a, nil, err
		}
		out = append(out, i)
	}
	return a, out, nil
}

// DeleteApp deletes an app with its instances and its previews. The operation is the
// last one, empty when there was no instance.
func (s *Service) DeleteApp(ctx context.Context, name string, keepVolumes bool) (Operation, error) {
	s.previewer.lock.Lock()
	defer s.previewer.lock.Unlock()
	a, _, err := s.checkDeleteApp(ctx, name)
	if err != nil {
		return Operation{}, err
	}
	apps, err := s.store.Apps(ctx)
	if err != nil {
		return Operation{}, err
	}
	for _, child := range previewsOf(apps, a.ID) {
		if _, err := s.deleteApp(ctx, child.Name, false); err != nil {
			return Operation{}, of(child.Name, err)
		}
		if err := s.dropServers(ctx, child.ID); err != nil {
			return Operation{}, of(child.Name, err)
		}
	}
	op, err := s.deleteApp(ctx, name, keepVolumes)
	if is := a.Config.Preview; err == nil && is != nil {
		s.previewer.leave(ctx, is.AppID, is.Key(), is.Commit)
		if err := s.dropServers(ctx, a.ID); err != nil { // the next round tries again
			s.monitor.log.Warn("a database of a preview stays for now", "app", a.Name, "error", err)
		}
		s.watcher.wake() // another one may take its place
	}
	return op, err
}

func (s *Service) deleteApp(ctx context.Context, name string, keepVolumes bool) (Operation, error) {
	s.deployer.lock.Lock()
	defer s.deployer.lock.Unlock()
	a, list, err := s.checkDeleteApp(ctx, name)
	if err != nil {
		return Operation{}, err
	}
	h, err := s.homeOf(ctx, a)
	if err != nil {
		return Operation{}, err
	}
	if len(list) > 1 { // all of them, or none
		if _, err := s.planDeleteServices(ctx, list, keepVolumes); err != nil {
			return Operation{}, err
		}
	}
	dropData := ""
	if data, there := s.dataOf(ctx, a); there && !keepVolumes {
		dropData = a.ID
		if len(list) == 0 {
			owners, err := s.store.Owners(ctx)
			if err == nil {
				err = s.agent.DeleteVolume(ctx, dataOwner(owners, a, h), data.Pool, data.Name)
			}
			if err != nil {
				return Operation{}, err
			}
		}
	}
	op, err := s.deleteServices(ctx, list, keepVolumes, dropData)
	if err != nil {
		return op, err
	}
	if err := s.store.DeleteApp(ctx, a.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
		return op, err
	}
	s.deployer.forget(a)
	s.publishApp("deleted", a.Name)
	s.deployer.wake()
	return op, nil
}
