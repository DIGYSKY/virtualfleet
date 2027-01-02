package core

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"path"
	"slices"
	"strconv"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/catalog"
	"github.com/DIGYSKY/virtualfleet/internal/compose"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

// InstallRequest asks for an app of the catalog.
type InstallRequest struct {
	Project  string
	Name     string
	Template string
	Line     string // the usual one when empty
	Answers  map[string]string
	Domain   string
	HTTPS    bool
}

// AppUpdate is a version that an app of the catalog can go to.
type AppUpdate struct {
	Line    string
	Version string
}

// UpdateRequest asks for the version of the catalog.
type UpdateRequest struct {
	Name        string
	Line        string // its own when empty
	Destination string // of the backup made first, the only one when empty
	NoBackup    bool
}

// AppAccess is what it takes to use an app of the catalog. It holds its passwords.
type AppAccess struct {
	URL    string
	Values []catalog.Value
	Gives  []catalog.Value // the variables of the apps that are linked to it
}

// Catalog lists the apps that can be installed.
func (s *Service) Catalog() ([]catalog.Template, error) { return catalog.List() }

// placed gives an app of the catalog the domain that its entrypoint has today: someone
// may have changed it.
func (s *Service) placed(ctx context.Context, a store.App) (store.App, error) {
	if !a.Config.Published {
		return a, nil
	}
	list, err := s.store.Entrypoints(ctx)
	if err != nil {
		return a, err
	}
	i := slices.IndexFunc(list, func(e store.Entrypoint) bool { return e.Name == a.Name && e.Spec.Protocol.Web() && e.Spec.Host != "" })
	if i >= 0 {
		a.Config.Domain, a.Config.HTTPS = list[i].Spec.Host, list[i].Spec.Protocol == traffic.HTTPS
	}
	return a, nil
}

func catalogVariables(a store.App) (map[string]string, error) {
	t, err := catalog.Find(a.Config.Template)
	if err != nil {
		return nil, err
	}
	at := catalog.Place{App: a.Name, Domain: a.Config.Domain, HTTPS: a.Config.HTTPS}
	return t.Variables(at, a.Config.Args, a.Config.Secrets), nil
}

// InstallApp records an app of the catalog, with new passwords, and begins to put it
// online.
func (s *Service) InstallApp(ctx context.Context, req InstallRequest) (App, error) {
	t, err := catalog.Find(req.Template)
	if err != nil {
		return App{}, err
	}
	if t.Retired {
		return App{}, instance.Errorf(instance.CodeNotFound, "%s is no longer in the catalog", t.Title)
	}
	line, err := t.Line(req.Line)
	if err != nil {
		return App{}, err
	}
	p, err := s.findProject(ctx, req.Project)
	if err != nil {
		return App{}, err
	}
	a := store.App{
		ID: uuid.NewV4().String(), Name: req.Name, ProjectID: p.ID, Project: p.Name, ProjectVM: p.VMID, CreatedAt: time.Now().UTC().Truncate(time.Millisecond),
	}
	if err := checkName("app", req.Name); err != nil {
		return App{}, err
	}
	if _, err := s.findApp(ctx, req.Name); instance.CodeOf(err) != instance.CodeNotFound {
		return App{}, cmp.Or(err, appTaken(req.Name))
	}
	h, err := s.homeOf(ctx, a)
	if err == nil {
		err = h.runs(instance.Container)
	}
	if err != nil {
		return App{}, err
	}
	bundle := t.Bundle(line)
	a.Config = store.AppConfig{
		Template: t.Name, Branch: line.Name, Trigger: store.Manual, Compose: bundle.File, Service: t.Service, Port: t.Port, Keep: defaultKept,
		Secrets: t.Passwords(nil),
	}
	if a.Config.Args, err = t.Answer(req.Answers, nil); err != nil {
		return App{}, err
	}
	switch {
	case req.Domain == "" && t.Domain == catalog.Required:
		return App{}, invalid("%s needs a domain, such as %s.example.org", t.Title, t.Name)
	case req.Domain != "" && t.Domain == catalog.Useless:
		return App{}, invalid("%s has no web page to publish under a domain", t.Title)
	case req.Domain != "" && t.HTTPS && !req.HTTPS:
		return App{}, invalid("%s only works over HTTPS", t.Title)
	}
	if err := s.checkDomain(ctx, &a.Config, AppRequest{Name: req.Name, Domain: req.Domain, HTTPS: req.HTTPS}); err != nil {
		return App{}, err
	}
	if err := s.checkLeftovers(ctx, a, h, bundle); err != nil {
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
	if _, err := s.addRelease(ctx, a, Release{Branch: line.Name, Tag: t.Label(line)}); err != nil {
		return App{}, err
	}
	return s.App(ctx, a.Name)
}

// checkLeftovers refuses the data that an app of the same name left: it would not open
// with the new passwords.
func (s *Service) checkLeftovers(ctx context.Context, a store.App, h home, bundle compose.Bundle) error {
	values, err := catalogVariables(a)
	if err != nil {
		return err
	}
	plan, err := compose.Read(ctx, bundle, compose.Options{App: a.Name, Number: 1, Values: values})
	if err != nil {
		return err
	}
	list, _ := s.agent.Volumes(ctx, h.in) // without docker, the deployment fails
	for _, service := range plan.Services {
		for _, m := range service.Spec.Mounts {
			if slices.ContainsFunc(list, func(v instance.Volume) bool { return v.Engine == instance.Docker && v.Name == m.Source }) {
				return instance.Errorf(instance.CodeNameTaken, "the volume %q has the data of an earlier app: choose another name, or delete this volume first", m.Source)
			}
		}
	}
	return nil
}

// AppAccess gives the address and the passwords of an app of the catalog.
func (s *Service) AppAccess(ctx context.Context, name string) (AppAccess, error) {
	a, err := s.findApp(ctx, name)
	if err != nil {
		return AppAccess{}, err
	}
	if a.Config.Template == "" {
		return AppAccess{}, invalid("%q does not come from the catalog: VirtualFleet knows no password of it", name)
	}
	t, err := catalog.Find(a.Config.Template)
	if err != nil {
		return AppAccess{}, err
	}
	if a, err = s.placed(ctx, a); err != nil {
		return AppAccess{}, err
	}
	values, err := catalogVariables(a)
	if err != nil {
		return AppAccess{}, err
	}
	return AppAccess{URL: values[catalog.URL], Values: catalog.Fill(t.Access, values), Gives: catalog.Fill(t.Gives, values)}, nil
}

// changeInstalled changes the settings of an app of the catalog. It counts from its next
// version, like for the others.
func (s *Service) changeInstalled(ctx context.Context, a store.App, req AppRequest) (App, error) {
	t, err := catalog.Find(a.Config.Template)
	if err != nil {
		return App{}, err
	}
	if a.Config.Serves != nil {
		return App{}, invalid("%q was made for a preview: it follows the settings of the previews", a.Name)
	}
	kept := AppRequest{Name: req.Name, Args: req.Args, Keep: req.Keep}
	if !sameRequest(req, kept) {
		return App{}, invalid("%q comes from the catalog: only its own settings change", a.Name)
	}
	given := map[string]string{}
	for name, value := range req.Args {
		if value == nil {
			return App{}, invalid("%s is missing", name)
		}
		given[name] = *value
	}
	if a.Config.Args, err = t.Answer(given, a.Config.Args); err != nil {
		return App{}, err
	}
	if err := s.edit(ctx, AppRequest{Keep: req.Keep}, &a.Config); err != nil {
		return App{}, err
	}
	if err := s.store.PutApp(ctx, a); err != nil {
		return App{}, err
	}
	s.publishApp("changed", a.Name)
	s.deployer.wake() // fewer versions may stay
	return s.App(ctx, a.Name)
}

func sameRequest(a, b AppRequest) bool {
	a.Args, a.Keep, b.Args, b.Keep = nil, nil, nil, nil
	return a.Repository == b.Repository && a.Branch == b.Branch && a.Compose == b.Compose && a.Service == b.Service && a.Script == b.Script &&
		a.Machine == nil && a.Dockerfile == b.Dockerfile && a.Context == b.Context && a.Target == b.Target && len(a.Secrets) == 0 &&
		a.Port == b.Port && a.Forge == b.Forge && a.Trigger == b.Trigger && a.Pattern == b.Pattern && a.Approve == b.Approve && a.Paused == b.Paused &&
		a.Links == b.Links
}

func (s *Service) live(ctx context.Context, a store.App) (*Release, error) {
	list, err := s.store.Releases(ctx, a.ID)
	if err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(list, func(r Release) bool { return r.Status == store.ReleaseLive }); i >= 0 {
		return &list[i], nil
	}
	return nil, nil //nolint:nilnil // nothing is online yet
}

// again puts the version that is online there again, with the settings of today.
func (s *Service) again(ctx context.Context, a store.App) (Release, error) {
	live, err := s.live(ctx, a)
	if err != nil {
		return Release{}, err
	}
	if live == nil {
		return s.addRelease(ctx, a, Release{Branch: a.Config.Branch})
	}
	bundle, err := s.store.Bundle(ctx, live.ID)
	if err != nil {
		return Release{}, err
	}
	return s.addRelease(ctx, a, Release{Branch: live.Branch, Tag: live.Tag, Bundle: bundle})
}

// UpdateApp goes to the version that this VirtualFleet has. The data is saved first.
func (s *Service) UpdateApp(ctx context.Context, req UpdateRequest) (Release, error) {
	a, err := s.findApp(ctx, req.Name)
	if err != nil {
		return Release{}, err
	}
	c := a.Config
	if c.Serves != nil {
		return Release{}, invalid("%q was made for a preview: a new preview has the version of its app", a.Name)
	}
	if c.Template == "" {
		return Release{}, invalid("%q does not come from the catalog: deploy it instead", a.Name)
	}
	t, err := catalog.Find(c.Template)
	if err != nil {
		return Release{}, err
	}
	name := cmp.Or(req.Line, c.Branch)
	next := t.Next(c.Branch)
	if name != c.Branch && !slices.ContainsFunc(next, func(l catalog.Line) bool { return l.Name == name }) {
		if t.Steps {
			return Release{}, invalid("%s goes from one major version to the next one: %q cannot go from %s to %s", t.Title, a.Name, c.Branch, name)
		}
		return Release{}, invalid("the data of %s %s cannot be read by another major version: install another app, and copy the data into it", t.Title, c.Branch)
	}
	line, err := t.Line(name)
	if err != nil {
		return Release{}, err
	}
	live, err := s.live(ctx, a)
	if err != nil {
		return Release{}, err
	}
	if live != nil && live.Tag == t.Label(line) {
		return Release{}, invalid("%q already has the version %s", a.Name, live.Tag)
	}
	args, err := t.Answer(nil, c.Args)
	if err != nil {
		return Release{}, err
	}
	update := store.AppUpdate{Version: t.Label(line), Unsaved: req.NoBackup}
	if live != nil && !req.NoBackup {
		d, err := s.destination(ctx, req.Destination)
		if err != nil {
			return Release{}, err
		}
		update.Destination = d.Name
	}
	if a, err = s.deployer.edit(ctx, a.ID, func(a *store.App) {
		a.Config.Update = update
		// The new version may ask for more than the one that was installed.
		if a.Config.Args == nil {
			a.Config.Args = map[string]string{}
		}
		maps.Copy(a.Config.Args, args)
		secrets := t.Passwords(a.Config.Secrets)
		maps.Copy(secrets, a.Config.Secrets)
		a.Config.Secrets = secrets
	}); err != nil {
		return Release{}, err
	}
	return s.addRelease(ctx, a, Release{Branch: line.Name, Tag: t.Label(line)})
}

// checkRestore refuses to go back to a major version that no longer reads the data.
func checkRestore(a store.App, r Release) error {
	if a.Config.Template == "" || r.Branch == a.Config.Branch {
		return nil
	}
	return invalid("the data of %q has gone from the version %s to %s: restore the backup that was made before", a.Name, r.Branch, a.Config.Branch)
}

func describeUpdates(one *App) {
	if one.Template == "" || one.Live == nil {
		return
	}
	t, err := catalog.Find(one.Template)
	if err != nil {
		return // this VirtualFleet no longer has it: it stays as it is
	}
	if l, err := t.Line(one.Line); err == nil && t.Label(l) != one.Live.Tag {
		one.Updates = append(one.Updates, AppUpdate{Line: l.Name, Version: t.Label(l)})
	}
	for _, l := range t.Next(one.Line) {
		one.Updates = append(one.Updates, AppUpdate{Line: l.Name, Version: t.Label(l)})
	}
}

// prepare downloads what an app of the catalog needs, and saves its data before its
// version changes.
func (d *deployer) prepare(ctx context.Context, a store.App, h home, r *Release, out *journal) error {
	if r.Image != "" { // it is back
		return d.saveFirst(ctx, a, *r, out)
	}
	t, err := catalog.Find(a.Config.Template)
	if err != nil {
		return err
	}
	sealed, err := d.service.store.Bundle(ctx, r.ID)
	if err != nil {
		return err
	}
	var bundle compose.Bundle
	if len(sealed) > 0 {
		if err := json.Unmarshal(sealed, &bundle); err != nil {
			return err
		}
	} else {
		line, err := t.Line(cmp.Or(r.Branch, a.Config.Branch))
		if err != nil {
			return err
		}
		bundle, r.Branch, r.Tag = t.Bundle(line), line.Name, t.Label(line)
	}
	out.say("=> " + t.Title + " " + r.Tag)
	options, err := d.composeOptions(ctx, a, r.Number)
	if err != nil {
		return err
	}
	built, err := d.service.agent.Build(ctx, agent.BuildOrder{In: h.in, Compose: &agent.ComposeOrder{File: bundle.File, Bundle: &bundle, Options: options}}, out.say)
	if err != nil {
		return err
	}
	if r.Bundle, err = json.Marshal(built.Bundle); err != nil {
		return err
	}
	if err := d.saveFirst(ctx, a, *r, out); err != nil {
		return err
	}
	r.Image = imageOf(a.Name, strconv.Itoa(r.Number))
	return nil
}

// saveFirst makes a backup of the services that hold data, when their version changes.
func (d *deployer) saveFirst(ctx context.Context, a store.App, r Release, out *journal) error {
	s := d.service
	live, err := s.live(ctx, a)
	if err != nil || live == nil || live.Tag == r.Tag {
		return err
	}
	how := a.Config.Update
	asked := how.Version == r.Tag
	if asked && how.Unsaved {
		out.say("WARNING: the data is not saved first, as asked")
		return nil
	}
	if !asked { // an earlier version that comes back
		how = store.AppUpdate{}
	}
	var names []string
	for _, service := range a.Config.Services {
		i, err := s.store.InstanceByID(ctx, service.InstanceID)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(i.Spec.Mounts, func(m instance.Mount) bool { return !m.ReadOnly && !path.IsAbs(m.Source) }) {
			continue
		}
		name := i.Name
		if parent, _ := instance.SplitName(name); parent != "" { // the VM holds it
			name = parent
		}
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	var made []Backup
	for _, name := range names {
		out.say("=> save " + name)
		b, err := s.startBackup(ctx, BackupRequest{Name: name, Destination: how.Destination}, store.UpdateBackup)
		if err != nil && !asked {
			out.say("WARNING: the data is not saved first: " + describe(err))
			return nil
		}
		if err != nil {
			return of(name, err)
		}
		made = append(made, b)
	}
	for _, b := range made {
		if b, err = d.backedUp(ctx, b.ID); err != nil {
			return err
		}
		if b.Status != store.BackupSucceeded {
			return invalid("the backup of %s failed, so nothing changes: %s", b.Instance, b.Error)
		}
		out.say("=> saved " + b.Instance + " in " + b.Destination + ", for 30 days")
	}
	return nil
}

func (d *deployer) backedUp(ctx context.Context, id string) (Backup, error) {
	for {
		b, err := d.service.Backup(ctx, id)
		if err != nil || b.Done() {
			return b, err
		}
		select {
		case <-ctx.Done():
			return b, ctx.Err()
		case <-time.After(busyPoll):
		}
	}
}

// values gives the variables that a link puts in an app, by name.
func linkValues(target store.App, prefix string) (map[string]string, error) {
	t, err := catalog.Find(target.Config.Template)
	if err != nil {
		return nil, err
	}
	values, err := catalogVariables(target)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, v := range catalog.Fill(t.Gives, values) {
		out[prefix+v.Name] = v.Value
	}
	return out, nil
}

// links gives what an app receives from those that it is linked to.
func (d *deployer) links(ctx context.Context, a store.App) (store.AppGiven, error) {
	out := store.AppGiven{}
	for _, l := range a.Config.Links {
		target, err := d.app(ctx, l.AppID)
		if errors.Is(err, store.ErrNotFound) {
			return out, instance.Errorf(instance.CodeNotFound, "an app that %q is linked to is gone: change its links", a.Name)
		}
		if err != nil {
			return out, err
		}
		i, err := d.service.store.InstanceByID(ctx, target.InstanceID)
		if errors.Is(err, store.ErrNotFound) {
			return out, invalid("%q needs %q, which is not online: deploy it first", a.Name, target.Name)
		}
		if err != nil {
			return out, err
		}
		if target, err = d.service.linkedAs(ctx, target, l.User); err != nil {
			return out, err
		}
		values, err := linkValues(target, l.Prefix)
		if err != nil {
			return out, err
		}
		if out.Env == nil {
			out.Env = map[string]string{}
		}
		maps.Copy(out.Env, values)
		out.Networks, out.After = append(out.Networks, i.Spec.Network), append(out.After, i.Name)
	}
	return out, nil
}

// relink replaces what the links had put in some settings by what they give now. What
// someone wrote there stays.
func relink(spec *instance.Spec, before, now store.AppGiven) {
	for name, value := range before.Env {
		if spec.Env[name] == value {
			delete(spec.Env, name)
		}
	}
	for name, value := range now.Env {
		if _, there := spec.Env[name]; there {
			continue
		}
		if spec.Env == nil {
			spec.Env = map[string]string{}
		}
		spec.Env[name] = value
	}
	replace := func(list, old, next []string) []string {
		list = slices.DeleteFunc(slices.Clone(list), func(name string) bool { return slices.Contains(old, name) && !slices.Contains(next, name) })
		for _, name := range next {
			if !slices.Contains(list, name) {
				list = append(list, name)
			}
		}
		return list
	}
	spec.After = replace(spec.After, before.After, now.After)
	spec.NICs = slices.DeleteFunc(replace(spec.NICs, before.Networks, now.Networks), func(name string) bool { return name == spec.Network })
}
