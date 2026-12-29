package core

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/catalog"
	"github.com/DIGYSKY/virtualfleet/internal/compose"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// A preview never uses what its app is linked to: it has its own, made from the same model
// of the catalog, with passwords of its own. The settings of the previews say what its
// databases begin with (ADR-0062).

const (
	defaultCopyLimit = 5 << 30
	maxCopyLimit     = 1 << 40
	maxCleanScript   = 64 << 10

	// composePrefix is before the name of a service, to tell it from an app.
	composePrefix = "compose/"
)

// PreviewDatabase is a database of an app, and how that of its previews is filled.
type PreviewDatabase struct {
	Name   string // of the app that it is linked to, or compose/ and the service
	Engine agent.DatabaseEngine
	Mode   store.PreviewData
	From   string // the app that holds the staging data
	Renew  bool
	Script string
	Clean  string
	Limit  int64
}

// PreviewDatabaseRequest changes how one is filled. What is nil does not change.
type PreviewDatabaseRequest struct {
	Name   string
	Mode   *store.PreviewData
	From   *string
	Renew  *bool
	Script *string
	Clean  *string
	Limit  *int64
}

func engineOf(a store.App) agent.DatabaseEngine {
	switch engine := agent.DatabaseEngine(a.Config.Template); engine {
	case agent.PostgreSQL, agent.MariaDB:
		return engine
	default:
		return ""
	}
}

func ruleOf(rules *store.AppPreviews, key string) store.PreviewDatabase {
	var out store.PreviewDatabase
	if rules != nil {
		out = rules.Databases[key]
	}
	out.Mode, out.Limit = cmp.Or(out.Mode, store.EmptyData), cmp.Or(out.Limit, defaultCopyLimit)
	return out
}

// databaseKeys finds the databases of an app, by the name that people give them.
func databaseKeys(a store.App, apps []store.App) (names []string, keys map[string]string, engines map[string]agent.DatabaseEngine) {
	keys, engines = map[string]string{}, map[string]agent.DatabaseEngine{}
	add := func(name, key string, engine agent.DatabaseEngine) {
		if engine != "" {
			names, keys[name], engines[name] = append(names, name), key, engine
		}
	}
	for _, l := range a.Config.Links {
		if i := slices.IndexFunc(apps, func(o store.App) bool { return o.ID == l.AppID }); i >= 0 {
			add(apps[i].Name, store.LinkedDatabase(l.AppID), engineOf(apps[i]))
		}
	}
	if a.Config.Compose != "" {
		for _, s := range a.Config.Services {
			add(composePrefix+s.Name, store.ComposeDatabase(s.Name), agent.EngineOfImage(s.Spec.Image))
		}
	}
	return names, keys, engines
}

func (s *Service) previewDatabases(ctx context.Context, a store.App) ([]PreviewDatabase, error) {
	apps, err := s.store.Apps(ctx)
	if err != nil {
		return nil, err
	}
	names, keys, engines := databaseKeys(a, apps)
	var out []PreviewDatabase
	for _, name := range names {
		r := ruleOf(a.Config.Previews, keys[name])
		one := PreviewDatabase{Name: name, Engine: engines[name], Mode: r.Mode, Renew: r.Renews(), Script: r.Script, Clean: r.Clean, Limit: r.Limit}
		if i := slices.IndexFunc(apps, func(o store.App) bool { return o.ID == r.From }); i >= 0 {
			one.From = apps[i].Name
		}
		out = append(out, one)
	}
	return out, nil
}

// editDatabases changes how the databases of the previews are filled.
func (s *Service) editDatabases(ctx context.Context, a store.App, before map[string]store.PreviewDatabase, list []PreviewDatabaseRequest) (map[string]store.PreviewDatabase, error) {
	if len(list) == 0 {
		return before, nil
	}
	apps, err := s.store.Apps(ctx)
	if err != nil {
		return nil, err
	}
	names, keys, engines := databaseKeys(a, apps)
	out := maps.Clone(before)
	if out == nil {
		out = map[string]store.PreviewDatabase{}
	}
	for _, req := range list {
		key, known := keys[req.Name]
		if !known {
			has := "it has none that VirtualFleet can fill"
			if len(names) > 0 {
				has = "it has " + strings.Join(names, ", ")
			}
			return nil, invalid("%q has no database %q: %s", a.Name, req.Name, has)
		}
		rule := out[key]
		if req.Mode != nil && *req.Mode != rule.Mode {
			rule.Mode, rule.Renew = *req.Mode, nil // each mode has its habit
		}
		rule.Mode = cmp.Or(rule.Mode, store.EmptyData)
		if req.Renew != nil {
			rule.Renew = req.Renew
		}
		if req.Script != nil {
			if rule.Script, err = checkCodePath("SQL script", *req.Script); err != nil {
				return nil, err
			}
		}
		set(&rule.Clean, req.Clean)
		set(&rule.Limit, req.Limit)
		if req.From != nil {
			rule.From = ""
			if *req.From != "" {
				staging, err := s.findApp(ctx, *req.From)
				if err != nil {
					return nil, err
				}
				rule.From = staging.ID
			}
		}
		if err := checkDatabaseRule(a, req.Name, key, engines[req.Name], rule, apps); err != nil {
			return nil, err
		}
		out[key] = rule
	}
	return out, nil
}

func checkDatabaseRule(a store.App, name, key string, engine agent.DatabaseEngine, rule store.PreviewDatabase, apps []store.App) error {
	switch rule.Mode {
	case store.EmptyData, store.ProductionData:
	case store.ScriptData:
		if rule.Script == "" {
			return invalid("say which SQL script of the repository fills %q", name)
		}
	case store.StagingData, store.StagingCopy:
		if strings.HasPrefix(name, composePrefix) {
			return invalid("%q is in the file of Compose, which makes it: only an app of the catalog that is linked can be replaced by staging data", name)
		}
		if err := checkStaging(a, name, key, engine, rule.From, apps); err != nil {
			return err
		}
	default:
		return invalid("unknown way to fill a database %q: use empty, production, staging, staging-copy or script", rule.Mode)
	}
	if rule.Mode == store.StagingData && rule.Renew != nil && *rule.Renew {
		return invalid("all the previews share the staging data, which stay: they cannot begin again with each version")
	}
	if rule.Limit < 0 || rule.Limit > maxCopyLimit {
		return invalid("the limit of a copy goes up to %d GiB", int64(maxCopyLimit)>>30)
	}
	if len(rule.Clean) > maxCleanScript {
		return invalid("the SQL that cleans a copy has %d KiB at most", maxCleanScript>>10)
	}
	return nil
}

// checkStaging makes sure that the previews can write in an app without any harm: no other
// app may use it.
func checkStaging(a store.App, name, key string, engine agent.DatabaseEngine, id string, apps []store.App) error {
	i := slices.IndexFunc(apps, func(o store.App) bool { return o.ID == id })
	if i < 0 {
		return invalid("say which app of the catalog holds the staging data of %q", name)
	}
	staging := apps[i]
	switch {
	case staging.ProjectID != a.ProjectID:
		return invalid("%q is in the project %q: the staging data are in the project of the app", staging.Name, staging.Project)
	case engineOf(staging) != engine:
		return invalid("%q cannot stand for %q: it is not the same kind of database", staging.Name, name)
	case staging.Config.Serves != nil:
		return invalid("%q was made for a preview, and goes away with it", staging.Name)
	case key == store.LinkedDatabase(id):
		return invalid("%q is the database of %q itself, where a preview must never write: install another one for the staging data", staging.Name, a.Name)
	}
	for _, o := range apps { // the previews come to its network, and write in it
		if o.Config.Preview == nil && slices.ContainsFunc(o.Config.Links, func(l store.AppLink) bool { return l.AppID == id }) {
			return invalid("%q is used by %s, whose data a preview must never change: install another one for the staging data", staging.Name, o.Name)
		}
	}
	return nil
}

// stagedBy names the apps whose previews use the data of another one.
func stagedBy(id string, apps []store.App) []string {
	return stagers(id, apps, func(d store.PreviewDatabase) bool { return d.Mode == store.StagingData || d.Mode == store.StagingCopy })
}

// sharesStaging says whether previews go to an app itself, and not to copies of it.
func sharesStaging(id string, apps []store.App) bool {
	return len(stagers(id, apps, func(d store.PreviewDatabase) bool { return d.Mode == store.StagingData })) > 0
}

func stagers(id string, apps []store.App, how func(store.PreviewDatabase) bool) []string {
	var out []string
	for _, a := range apps {
		if a.Config.Previews == nil {
			continue
		}
		for _, d := range a.Config.Previews.Databases {
			if d.From == id && how(d) {
				out = append(out, a.Name)
				break
			}
		}
	}
	return out
}

// givenByHand says that the previews have a value for all that a link gives: someone chose
// where they go, and nothing is made for them.
func givenByHand(rules *store.AppPreviews, values map[string]string) bool {
	return rules != nil && len(values) > 0 && len(lacking(slices.Collect(maps.Keys(values)), rules.Values)) == 0
}

// serversOf lists the apps that were made for a preview.
func serversOf(id string, apps []store.App) []store.App {
	return slices.DeleteFunc(slices.Clone(apps), func(a store.App) bool { return a.Config.Serves == nil || a.Config.Serves.AppID != id })
}

// furnish makes what a preview needs before its version, which waits for it: the
// deployments go one at a time, the oldest first.
func (p *previewer) furnish(ctx context.Context, child store.App) error {
	s := p.service
	apps, err := s.store.Apps(ctx)
	if err != nil {
		return err
	}
	find := func(id string) (store.App, bool) {
		i := slices.IndexFunc(apps, func(o store.App) bool { return o.ID == id })
		if i < 0 {
			return store.App{}, false
		}
		return apps[i], true
	}
	a, there := find(child.Config.Preview.AppID)
	if !there {
		return nil
	}
	have := serversOf(child.ID, apps)
	for _, l := range a.Config.Links {
		origin, there := find(l.AppID)
		if !there {
			continue
		}
		values, err := linkValues(origin, l.Prefix)
		if err != nil {
			return err
		}
		rule := ruleOf(a.Config.Previews, store.LinkedDatabase(l.AppID))
		if rule.Mode == store.StagingData || givenByHand(a.Config.Previews, values) {
			continue
		}
		if i := slices.IndexFunc(have, func(o store.App) bool { return o.Config.Serves.Origin == l.AppID }); i >= 0 {
			if err := p.revive(ctx, have[i]); err != nil {
				return err
			}
			continue
		}
		model := origin // a copy is read by the version that made it
		if rule.Mode == store.StagingCopy {
			if model, there = find(rule.From); !there {
				return invalid("the app that holds the staging data of %q is gone", origin.Name)
			}
		}
		if err := p.serve(ctx, child, origin, model); err != nil {
			return err
		}
	}
	return nil
}

// revive deploys again what was made for a preview and is not online.
func (p *previewer) revive(ctx context.Context, a store.App) error {
	list, err := p.service.store.Releases(ctx, a.ID)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(list, func(r Release) bool { return r.Status == store.ReleaseLive || !r.Status.Done() }) {
		return nil
	}
	_, err = p.service.again(ctx, a)
	return err
}

// serve installs for a preview what stands for an app of the catalog, in the version of
// a model.
func (p *previewer) serve(ctx context.Context, child, origin, model store.App) error {
	s := p.service
	t, err := catalog.Find(origin.Config.Template)
	if err != nil {
		return err
	}
	name := child.Name + "-" + origin.Name
	if err := checkName("name of what the preview uses", name); err != nil {
		return err
	}
	c := origin.Config
	a := store.App{
		ID: uuid.NewV4().String(), ProjectID: child.ProjectID, Project: child.Project, ProjectVM: child.ProjectVM, Name: name,
		CreatedAt: time.Now().UTC().Truncate(time.Millisecond),
		Config: store.AppConfig{
			Template: c.Template, Branch: model.Config.Branch, Trigger: store.Manual, Compose: c.Compose, Service: c.Service, Port: c.Port,
			Args: maps.Clone(c.Args), Secrets: t.Passwords(nil),
			Serves: &store.AppServes{AppID: child.ID, Origin: origin.ID, Group: child.Config.Preview.Group},
		},
	}
	release := Release{Branch: a.Config.Branch}
	if live, err := s.live(ctx, model); err != nil {
		return err
	} else if live != nil {
		release.Branch, release.Tag = live.Branch, live.Tag
		if release.Bundle, err = s.store.Bundle(ctx, live.ID); err != nil {
			return err
		}
	}
	if err := s.store.PutApp(ctx, a); errors.Is(err, store.ErrNameTaken) {
		return appTaken(name)
	} else if err != nil {
		return err
	}
	s.publishApp("created", name)
	_, err = s.addRelease(ctx, a, release)
	return err
}

// dropServers deletes what was made for a preview that is gone.
func (s *Service) dropServers(ctx context.Context, id string) error {
	apps, err := s.store.Apps(ctx)
	if err != nil {
		return err
	}
	for _, a := range serversOf(id, apps) {
		if _, gone := s.deleteApp(ctx, a.Name, false); gone != nil && instance.CodeOf(gone) != instance.CodeNotFound {
			err = errors.Join(err, of(a.Name, gone))
		}
	}
	return err
}

// serving says whether what was made for a preview is still of use. While a version of the
// preview is on its way, or failed, nobody knows.
func (p *previewer) serving(ctx context.Context, a store.App, apps []store.App) (bool, error) {
	i := slices.IndexFunc(apps, func(o store.App) bool { return o.ID == a.Config.Serves.AppID })
	if i < 0 {
		return false, nil
	}
	if slices.ContainsFunc(apps[i].Config.Links, func(l store.AppLink) bool { return l.AppID == a.ID }) {
		return true, nil
	}
	list, err := p.service.store.Releases(ctx, apps[i].ID)
	if err != nil || len(list) == 0 {
		return true, err
	}
	last := slices.MaxFunc(list, func(a, b Release) int { return cmp.Compare(a.Number, b.Number) })
	return last.Status != store.ReleaseLive, nil
}

// previewLinks gives a preview the links of its app, to what stands for each.
func (d *deployer) previewLinks(ctx context.Context, a, child store.App) ([]store.AppLink, error) {
	apps, err := d.service.store.Apps(ctx)
	if err != nil {
		return nil, err
	}
	servers := serversOf(child.ID, apps)
	var out []store.AppLink
	for _, l := range a.Config.Links {
		at := slices.IndexFunc(apps, func(o store.App) bool { return o.ID == l.AppID })
		if at < 0 {
			continue
		}
		values, err := linkValues(apps[at], l.Prefix)
		if err != nil {
			return nil, err
		}
		if givenByHand(a.Config.Previews, values) {
			continue
		}
		if rule := ruleOf(a.Config.Previews, store.LinkedDatabase(l.AppID)); rule.Mode == store.StagingData {
			if err := checkStaging(a, apps[at].Name, store.LinkedDatabase(l.AppID), engineOf(apps[at]), rule.From, apps); err != nil {
				return nil, err
			}
			out = append(out, store.AppLink{AppID: rule.From, Prefix: l.Prefix})
			continue
		}
		i := slices.IndexFunc(servers, func(o store.App) bool { return o.Config.Serves.Origin == l.AppID })
		if i < 0 {
			return nil, invalid("the preview has nothing yet that stands for %q: deploy it again from the previews of %q", apps[at].Name, a.Name)
		}
		out = append(out, store.AppLink{AppID: servers[i].ID, Prefix: l.Prefix})
	}
	return out, nil
}

// filling is what to do with a database of a preview.
type filling struct {
	key    string
	engine agent.DatabaseEngine
	rule   store.PreviewDatabase
	due    bool
	source string // the ID of the instance to copy
}

func sealOf(r store.PreviewDatabase) string {
	sum := sha256.Sum256([]byte(r.Clean))
	return strings.Join([]string{string(r.Mode), r.From, r.Script, hex.EncodeToString(sum[:8])}, "|")
}

func due(child store.App, key string, rule store.PreviewDatabase) bool {
	is := child.Config.Preview
	return rule.Mode != store.StagingData && (is.Fresh || rule.Renews() || is.Filled[key] != sealOf(rule))
}

// fillLinked fills the databases that a preview is linked to, before its version starts.
func (d *deployer) fillLinked(ctx context.Context, child store.App, r *Release, out *journal) error {
	if child.Config.Preview == nil || len(child.Config.Links) == 0 {
		return nil
	}
	a, err := d.app(ctx, child.Config.Preview.AppID)
	if err != nil {
		return err
	}
	for _, l := range child.Config.Links {
		server, err := d.app(ctx, l.AppID)
		if err != nil {
			return err
		}
		if server.Config.Serves == nil || server.Config.Serves.AppID != child.ID { // never what others use
			continue
		}
		f := filling{key: store.LinkedDatabase(server.Config.Serves.Origin), engine: engineOf(server)}
		f.rule = ruleOf(a.Config.Previews, f.key)
		if f.due = f.engine != "" && due(child, f.key, f.rule); !f.due {
			continue
		}
		if f.rule.Copies() {
			id := server.Config.Serves.Origin
			if f.rule.Mode == store.StagingCopy {
				id = f.rule.From
			}
			source, err := d.app(ctx, id)
			if errors.Is(err, store.ErrNotFound) {
				return invalid("the database to copy is gone")
			}
			if err != nil {
				return err
			}
			f.source = source.InstanceID
		}
		if _, err := d.fill(ctx, child, r, server.InstanceID, f, true, out); err != nil {
			return err
		}
	}
	return nil
}

// fillingOf says what to do with a service of a file of Compose.
func (d *deployer) fillingOf(ctx context.Context, child store.App, service compose.Service) (filling, error) {
	f := filling{key: store.ComposeDatabase(service.Name), engine: agent.EngineOfImage(service.Spec.Image)}
	if child.Config.Preview == nil || f.engine == "" {
		return f, nil
	}
	a, err := d.app(ctx, child.Config.Preview.AppID)
	if err != nil {
		return f, err
	}
	f.rule = ruleOf(a.Config.Previews, f.key)
	f.due = due(child, f.key, f.rule)
	if f.due && f.rule.Copies() {
		known, there := serviceOf(a, service.Name)
		if !there {
			return f, invalid("%q has no database %s online to copy", a.Name, service.Name)
		}
		if agent.EngineOfImage(known.Spec.Image) != f.engine {
			return f, invalid("%s is no longer the same kind of database in this pull request: the data of %q cannot be copied to it", service.Name, a.Name)
		}
		f.source = known.InstanceID
	}
	return f, nil
}

// renewService takes away the database of an earlier version, with its volumes: the image
// then prepares a new one, with the scripts that the file gives it.
func (d *deployer) renewService(ctx context.Context, a store.App, name string) (store.App, error) {
	old, there := serviceOf(a, name)
	if !there {
		return a, nil
	}
	if err := d.dropService(ctx, a, old, false); err != nil {
		return a, err
	}
	return d.app(ctx, a.ID)
}

func (d *deployer) fillService(ctx context.Context, a store.App, r *Release, name string, f filling, out *journal) (store.App, error) {
	if !f.due {
		return a, nil
	}
	service, _ := serviceOf(a, name)
	return d.fill(ctx, a, r, service.InstanceID, f, false, out)
}

// fill gives a database of a preview what it begins with. old says that it may have the
// data of an earlier version.
func (d *deployer) fill(ctx context.Context, child store.App, r *Release, id string, f filling, old bool, out *journal) (store.App, error) {
	s := d.service
	i, err := s.store.InstanceByID(ctx, id)
	if err != nil {
		return child, err
	}
	target, err := s.store.Managed(ctx, id)
	if err != nil {
		return child, err
	}
	script := ""
	if f.rule.Mode == store.ScriptData { // before anything is lost
		from, err := s.open(ctx, child.Config)
		if err != nil {
			return child, err
		}
		if script, err = s.agent.ReadCode(ctx, agent.LookOrder{Repository: from, Commit: r.Commit.Hash, File: f.rule.Script}); err != nil {
			return child, err
		}
	}
	if f.rule.Copies() {
		source, err := s.store.InstanceByID(ctx, f.source)
		if errors.Is(err, store.ErrNotFound) {
			return child, invalid("the database to copy is not online")
		}
		if err != nil {
			return child, err
		}
		from, err := s.store.Managed(ctx, f.source)
		if err != nil {
			return child, err
		}
		out.say("=> copy the data of " + source.Name + " to " + i.Name)
		if child, err = d.unfilled(ctx, child, f.key); err != nil {
			return child, err
		}
		if err := d.quiet(ctx, child, id); err != nil {
			return child, err
		}
		size, err := s.agent.CopyDatabase(ctx, agent.DatabaseCopy{From: from, To: target, Engine: f.engine, Limit: f.rule.Limit})
		if err != nil {
			return child, err
		}
		out.say("=> copied " + strconv.FormatInt((size+1<<20-1)>>20, 10) + " MiB")
		if f.rule.Clean != "" {
			out.say("=> clean the copy")
			if err := s.agent.RunSQL(ctx, target, f.engine, f.rule.Clean); err != nil {
				// What was to be cleaned must not stay.
				return child, errors.Join(err, s.agent.EmptyDatabase(ctx, target, f.engine))
			}
		}
	} else if old {
		out.say("=> empty " + i.Name)
		if err := s.agent.EmptyDatabase(ctx, target, f.engine); err != nil {
			return child, err
		}
	}
	if script != "" {
		out.say("=> fill " + i.Name + " with " + f.rule.Script)
		if err := s.agent.RunSQL(ctx, target, f.engine, script); err != nil {
			return child, err
		}
	}
	return d.edit(ctx, child.ID, func(a *store.App) {
		if a.Config.Preview.Filled == nil {
			a.Config.Preview.Filled = map[string]string{}
		}
		a.Config.Preview.Filled[f.key] = sealOf(f.rule)
	})
}

// quiet stops the earlier version of a preview while a copy comes: it must neither write in
// it, nor read what is not clean yet. The new version starts what was stopped.
func (d *deployer) quiet(ctx context.Context, child store.App, database string) error {
	s := d.service
	ids := []string{child.InstanceID}
	for _, service := range child.Config.Services {
		if !slices.Contains(ids, service.InstanceID) {
			ids = append(ids, service.InstanceID)
		}
	}
	for _, id := range ids {
		i, err := s.store.InstanceByID(ctx, id)
		if errors.Is(err, store.ErrNotFound) || id == database {
			continue
		}
		if err != nil {
			return err
		}
		if i.Wanted == instance.Stopped {
			continue
		}
		op, err := d.patiently(ctx, func() (Operation, error) {
			return s.Act(ctx, ActionRequest{Name: i.Name, Action: instance.Stop})
		})
		if err == nil {
			err = d.finish(ctx, op.ID)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// databasesFirst puts those of a preview before the rest, which must not run while they
// are filled.
func databasesFirst(a store.App, list []compose.Service) []compose.Service {
	if a.Config.Preview == nil {
		return list
	}
	out := slices.Clone(list)
	slices.SortStableFunc(out, func(a, b compose.Service) int {
		rank := func(s compose.Service) int {
			if agent.EngineOfImage(s.Spec.Image) != "" {
				return 0
			}
			return 1
		}
		return rank(a) - rank(b)
	})
	return out
}

// unfilled forgets how a database was filled: should what follows stop, the next version
// begins again.
func (d *deployer) unfilled(ctx context.Context, child store.App, key string) (store.App, error) {
	return d.edit(ctx, child.ID, func(a *store.App) { delete(a.Config.Preview.Filled, key) })
}
