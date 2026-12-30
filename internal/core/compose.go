package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/compose"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/source"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// OutlineRequest asks what a repository offers to deploy.
type OutlineRequest struct {
	Repository string
	Forge      string // the name of the access, empty for a public repository
	Branch     string // the main one when empty
	Tag        string // instead of the branch
	File       string // of Compose, the most likely one when empty
}

// Outline is what a repository offers to deploy.
type Outline = agent.Outline

// Outline reads a repository, and changes nothing.
func (s *Service) Outline(ctx context.Context, req OutlineRequest) (Outline, error) {
	file, err := checkCodePath("file of Compose", req.File)
	if err != nil {
		return Outline{}, err
	}
	c, err := s.codeAt(ctx, req.Repository, req.Forge)
	if err != nil {
		return Outline{}, err
	}
	found, err := s.offers(ctx, c, false)
	if err != nil {
		return Outline{}, err
	}
	commit := found.Tags[req.Tag]
	if req.Tag == "" {
		c.Branch = req.Branch
		fill(&c.Branch, found.Default)
		commit = found.Branches[c.Branch]
	}
	if commit == "" {
		return Outline{}, invalid("the repository has no branch or tag %q", req.Tag+c.Branch)
	}
	from, err := s.open(ctx, c)
	if err != nil {
		return Outline{}, err
	}
	return s.agent.Look(ctx, agent.LookOrder{Repository: from, Commit: commit, File: file})
}

func (s *Service) codeAt(ctx context.Context, address, access string) (store.AppConfig, error) {
	address, err := source.CheckURL(address)
	if err != nil {
		return store.AppConfig{}, err
	}
	c := store.AppConfig{Repository: source.Repository{URL: address}}
	if access != "" {
		f, err := s.findForge(ctx, access)
		if err != nil {
			return c, err
		}
		c.Forge = f.ID
	}
	return c, nil
}

// checkRights reads the rights of a project, as an administrator gives them.
func checkRights(list []string) ([]string, error) {
	out := []string{}
	for _, known := range compose.Rights {
		if slices.Contains(list, string(known)) {
			out = append(out, string(known))
		}
	}
	for _, name := range list {
		if !slices.Contains(out, name) {
			names := make([]string, len(compose.Rights))
			for i, r := range compose.Rights {
				names[i] = string(r)
			}
			return nil, invalid("unknown right %q: use %s", name, strings.Join(names, ", "))
		}
	}
	return out, nil
}

// composeOptions says how to read the file of an app, for a version.
func (d *deployer) composeOptions(ctx context.Context, a store.App, number int) (compose.Options, error) {
	projects, err := d.service.store.Projects(ctx)
	if err != nil {
		return compose.Options{}, err
	}
	g, err := d.service.findGroup(ctx, a.Group())
	if err != nil {
		return compose.Options{}, err
	}
	o := compose.Options{App: a.Name, Network: appNetworkName(g, a.Name), Number: number, Values: map[string]string{}}
	if a.Config.Template != "" {
		if a, err = d.service.placed(ctx, a); err != nil {
			return o, err
		}
		o.Values, err = catalogVariables(a)
		return o, err
	}
	given, err := d.links(ctx, a)
	if err != nil {
		return o, err
	}
	maps.Copy(o.Values, given.Env)
	maps.Copy(o.Values, a.Config.Args)
	secrets, err := d.service.secretVariables(ctx, a)
	if err != nil {
		return o, err
	}
	maps.Copy(o.Values, secrets)
	for _, p := range projects {
		if a.Config.Preview != nil { // whoever pushes a branch would have the rights of the project
			break
		}
		if p.ID == a.ProjectID && p.VMID != "" { // they stop at the VM
			o.Grants = compose.Rights
		} else if p.ID == a.ProjectID {
			for _, r := range p.Rights {
				o.Grants = append(o.Grants, compose.Right(r))
			}
		}
	}
	return o, nil
}

// missingRights reads the rights that an error is about.
func missingRights(err error) []string {
	var known *instance.Error
	if errors.As(err, &known) && known.Code == instance.CodeRightMissing && known.Details["rights"] != "" {
		return strings.Split(known.Details["rights"], ",")
	}
	return nil
}

// read says what the version of a file of Compose asks for, with the variables and
// the rights of today.
func (d *deployer) read(ctx context.Context, a store.App, r Release) (compose.Plan, error) {
	sealed, err := d.service.store.Bundle(ctx, r.ID)
	if err != nil {
		return compose.Plan{}, err
	}
	var bundle compose.Bundle
	if len(sealed) == 0 {
		return compose.Plan{}, invalid("this version has lost its file: deploy it again")
	}
	if err := json.Unmarshal(sealed, &bundle); err != nil {
		return compose.Plan{}, err
	}
	// A version that is back uses the images that it had.
	number, err := strconv.Atoi(r.Image[strings.LastIndex(r.Image, ":")+1:])
	if err != nil {
		return compose.Plan{}, fmt.Errorf("the version has no number in %q: %w", r.Image, err)
	}
	o, err := d.composeOptions(ctx, a, number)
	if err != nil {
		return compose.Plan{}, err
	}
	plan, err := compose.Read(ctx, bundle, o)
	if err == nil && (a.Config.Preview != nil || a.Config.Serves != nil) {
		err = d.boundServices(ctx, a, &plan)
	}
	if err == nil {
		err = compose.RefuseMissing(plan.Missing(o.Grants))
	}
	if err != nil {
		return plan, err
	}
	h, err := d.service.homeOf(ctx, a)
	if err != nil {
		return plan, err
	}
	given, err := d.links(ctx, a)
	for i := range plan.Services {
		spec := &plan.Services[i].Spec
		for n, name := range spec.After {
			spec.After[n] = h.name(name)
		}
		if spec.Network == plan.Network {
			spec.NICs, spec.After = slices.Concat(spec.NICs, given.Networks), slices.Concat(spec.After, given.After)
		}
	}
	return plan, err
}

// published gives the service that the domain leads to. Without a choice, it is the
// one that needs the others.
func published(c store.AppConfig, plan compose.Plan) (compose.Service, error) {
	if c.Service == "" {
		return plan.Services[len(plan.Services)-1], nil
	}
	i := slices.IndexFunc(plan.Services, func(s compose.Service) bool { return s.Name == c.Service })
	if i < 0 {
		return compose.Service{}, invalid("%s has no service %q, which is the one to publish", c.Compose, c.Service)
	}
	return plan.Services[i], nil
}

func serviceOf(a store.App, name string) (store.AppService, bool) {
	i := slices.IndexFunc(a.Config.Services, func(s store.AppService) bool { return s.Name == name })
	if i < 0 {
		return store.AppService{Name: name}, false
	}
	return a.Config.Services[i], true
}

// keepService records what is known of a service.
func (d *deployer) keepService(ctx context.Context, id, name string, change func(*store.AppService)) (store.App, error) {
	return d.edit(ctx, id, func(a *store.App) {
		i := slices.IndexFunc(a.Config.Services, func(s store.AppService) bool { return s.Name == name })
		if i < 0 {
			i = len(a.Config.Services)
			a.Config.Services = append(a.Config.Services, store.AppService{Name: name})
		}
		change(&a.Config.Services[i])
	})
}

// putServices gives its version to each service of the file. When one of them does
// not start, all go back to what they were. A restart of the server begins it again:
// what is already done then changes nothing.
func (d *deployer) putServices(ctx context.Context, a store.App, r *Release, out *journal) (main store.Instance, _ store.App, err error) {
	plan, err := d.read(ctx, a, *r)
	if err != nil {
		return main, a, err
	}
	front, err := published(a.Config, plan)
	if err != nil {
		return main, a, err
	}
	h, err := d.service.homeOf(ctx, a)
	if err != nil {
		return main, a, err
	}
	if slices.ContainsFunc(plan.Services, func(s compose.Service) bool { return s.Spec.Network == plan.Network }) {
		if err := d.ownNetwork(ctx, a, h, plan.Network, out); err != nil {
			return main, a, err
		}
	}
	if err := d.checkVolumes(ctx, a, h, plan); err != nil {
		return main, a, err
	}
	if err := d.fillLinked(ctx, a, r, out); err != nil {
		return main, a, err
	}
	// Remember how things are, before anything changes.
	for _, known := range a.Config.Services {
		if known.Before != nil || !slices.ContainsFunc(plan.Services, func(s compose.Service) bool { return s.Name == known.Name }) {
			continue
		}
		i, err := d.service.store.InstanceByID(ctx, known.InstanceID)
		if errors.Is(err, store.ErrNotFound) {
			continue // it will be a new one
		}
		if err != nil {
			return main, a, err
		}
		if a, err = d.keepService(ctx, a.ID, known.Name, func(s *store.AppService) { s.Before = new(i.Spec.Clone()) }); err != nil {
			return main, a, err
		}
	}
	for _, service := range databasesFirst(a, plan.Services) {
		if service.Name == front.Name {
			service.Rollout.Port = a.Config.Port
		}
		out.say("=> put " + service.Name + " online")
		filling, err := d.fillingOf(ctx, a, service)
		if err == nil && filling.due && !filling.rule.Copies() {
			a, err = d.renewService(ctx, a, service.Name)
		}
		if err == nil {
			a, err = d.putService(ctx, a, h, service)
		}
		if err == nil {
			a, err = d.fillService(ctx, a, r, service.Name, filling, out)
		}
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, store.ErrNotFound) {
				return main, a, err
			}
			d.undo(ctx, a, plan, out)
			return main, a, of(service.Name, err)
		}
	}

	kept, _ := serviceOf(a, front.Name)
	if main, err = d.service.store.InstanceByID(ctx, kept.InstanceID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			err = instance.Errorf(instance.CodeNotFound, "the container of %s was deleted meanwhile", front.Name)
		}
		return main, a, err
	}
	if a, err = d.edit(ctx, a.ID, func(a *store.App) {
		a.InstanceID = main.ID
		for i := range a.Config.Services {
			s := &a.Config.Services[i]
			if j := slices.IndexFunc(plan.Services, func(o compose.Service) bool { return o.Name == s.Name }); j >= 0 {
				s.Spec, s.Before = plan.Services[j].Spec, nil
			}
		}
	}); err != nil {
		return main, a, err
	}
	for _, old := range slices.Backward(slices.Clone(a.Config.Services)) {
		if slices.ContainsFunc(plan.Services, func(s compose.Service) bool { return s.Name == old.Name }) {
			continue
		}
		out.say("=> delete " + old.Name + ", which the file no longer has. Its volumes stay")
		if err := d.dropService(ctx, a, old, true); err != nil {
			if ctx.Err() != nil {
				return main, a, err
			}
			out.say("WARNING: " + describe(of(old.Name, err)))
		}
	}
	return main, a, nil
}

// checkVolumes refuses the volumes that something else made or uses. Those that an
// app of the same name left are taken back.
func (d *deployer) checkVolumes(ctx context.Context, a store.App, h home, plan compose.Plan) error {
	if h.vm.ID != "" { // only the apps of the project are there, and their names begin with the one of the app
		return nil
	}
	mine := map[string]bool{plan.Volume: true}
	for _, known := range a.Config.Services {
		i, err := d.service.store.InstanceByID(ctx, known.InstanceID)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		for _, m := range i.Spec.Mounts {
			mine[m.Source] = true
		}
	}
	list, _, err := d.service.Volumes(ctx)
	if err != nil {
		return err
	}
	for _, service := range plan.Services {
		for _, m := range service.Spec.Mounts {
			if mine[m.Source] || path.IsAbs(m.Source) {
				continue
			}
			if slices.ContainsFunc(list, func(v Volume) bool {
				return v.Engine == instance.Docker && v.Name == m.Source && (v.Ownership == External || len(v.UsedBy) > 0)
			}) {
				return instance.Errorf(instance.CodeNameTaken, "docker already has a volume named %q, which is not the one of this app: rename it in %s, or give the app another name", m.Source, a.Config.Compose)
			}
		}
	}
	return nil
}

// of says which service an error is about.
func of(service string, err error) error {
	var known *instance.Error
	if errors.As(err, &known) {
		return &instance.Error{Code: known.Code, Message: service + ": " + known.Message, Details: known.Details}
	}
	return fmt.Errorf("%s: %w", service, err)
}

func (d *deployer) putService(ctx context.Context, a store.App, h home, service compose.Service) (store.App, error) {
	s := d.service
	known, _ := serviceOf(a, service.Name)
	i, err := s.store.InstanceByID(ctx, known.InstanceID)
	if errors.Is(err, store.ErrNotFound) {
		spec := service.Spec.Clone()
		if a.Config.Template != "" && a.Config.Serves == nil { // of the catalog, and not of a preview
			spec.BackupExport = string(agent.ExportOf(spec))
		}
		op, err := d.patiently(ctx, func() (Operation, error) {
			return s.Create(ctx, CreateRequest{Name: h.name(service.Instance), Kind: instance.Container, Group: a.Group(), Spec: spec, rollout: &service.Rollout})
		})
		if err != nil {
			return a, err
		}
		if a, err = d.keepService(ctx, a.ID, service.Name, func(s *store.AppService) { s.InstanceID = op.InstanceID }); err != nil {
			return a, err
		}
		return a, d.finish(ctx, op.ID)
	}
	if err != nil {
		return a, err
	}
	ran, err := d.runs(ctx, i)
	if err != nil {
		return a, err
	}
	op, err := d.patiently(ctx, func() (Operation, error) {
		return s.Change(ctx, ChangeRequest{Name: i.Name, Restart: true, rollout: &service.Rollout, refresh: true, Edit: func(now instance.Spec) (instance.Spec, error) {
			out, err := mergeFile(known.Spec, service.Spec, now)
			if service.Spec.Network != "" && strings.HasPrefix(now.Network, groupNetworkPrefix) { // its group had moved it there
				out.Network = service.Spec.Network
			}
			return out, err
		}})
	})
	if err == nil {
		err = d.finish(ctx, op.ID)
	}
	if err != nil || ran {
		return a, err
	}
	// Someone had stopped it, or it had ended its work, which it does again for each
	// version.
	op, err = d.patiently(ctx, func() (Operation, error) {
		return s.Act(ctx, ActionRequest{Name: i.Name, Action: instance.Start, rollout: &service.Rollout})
	})
	if err != nil {
		return a, err
	}
	return a, d.finish(ctx, op.ID)
}

func (d *deployer) runs(ctx context.Context, i store.Instance) (bool, error) {
	v, err := d.service.look(ctx)
	if err != nil {
		return false, err
	}
	found, err := v.find(i.Name, i.Kind)
	return found.runs(), err
}

// mergeFile gives to an instance what a file changed between two versions. The rest of
// what someone changed on the instance stays.
func mergeFile(before, after, now instance.Spec) (instance.Spec, error) {
	old, next, out := before.Fields(), after.Fields(), now.Fields()
	names := slices.Collect(maps.Keys(old))
	for name := range next {
		if _, both := old[name]; !both {
			names = append(names, name)
		}
	}
	for _, name := range names {
		if bytes.Equal(old[name], next[name]) || name == "env" || name == "mounts" {
			continue
		}
		if value, there := next[name]; there {
			out[name] = value
		} else {
			delete(out, name)
		}
	}
	var spec instance.Spec
	data, err := json.Marshal(out)
	if err == nil {
		err = json.Unmarshal(data, &spec)
	}
	if err != nil {
		return spec, err
	}
	spec.PasswordHash, spec.Image, spec.Pull = now.PasswordHash, after.Image, after.Pull

	// One by one: a new version changes the volume of its files each time.
	for name, value := range before.Env {
		if _, there := after.Env[name]; !there && spec.Env[name] == value {
			delete(spec.Env, name)
		}
	}
	for name, value := range after.Env {
		if was, there := before.Env[name]; !there || was != value {
			if spec.Env == nil {
				spec.Env = map[string]string{}
			}
			spec.Env[name] = value
		}
	}
	at := func(list []instance.Mount, target string) int {
		return slices.IndexFunc(list, func(m instance.Mount) bool { return m.Target == target })
	}
	spec.Mounts = slices.DeleteFunc(spec.Mounts, func(m instance.Mount) bool {
		i := at(before.Mounts, m.Target)
		return i >= 0 && before.Mounts[i] == m && at(after.Mounts, m.Target) < 0
	})
	for _, m := range after.Mounts {
		if i := at(before.Mounts, m.Target); i >= 0 && before.Mounts[i] == m {
			continue
		}
		if i := at(spec.Mounts, m.Target); i >= 0 {
			spec.Mounts[i] = m
		} else {
			spec.Mounts = append(spec.Mounts, m)
		}
	}
	return spec, nil
}

// undo gives back to the services what they had before a version that failed.
func (d *deployer) undo(ctx context.Context, a store.App, plan compose.Plan, out *journal) {
	s := d.service
	out.say("=> go back to what was online")
	for _, service := range slices.Backward(plan.Services) {
		known, there := serviceOf(a, service.Name)
		if !there {
			continue
		}
		var err error
		if known.Before == nil {
			err = d.dropService(ctx, a, known, false) // with the volumes that it has just made
		} else {
			err = d.giveBack(ctx, known)
			if err == nil {
				_, err = d.keepService(ctx, a.ID, known.Name, func(s *store.AppService) { s.Before = nil })
			}
		}
		if err != nil && ctx.Err() == nil {
			out.say("WARNING: " + describe(of(service.Name, err)))
		}
	}
	s.monitor.wake()
}

func (d *deployer) giveBack(ctx context.Context, known store.AppService) error {
	i, err := d.service.store.InstanceByID(ctx, known.InstanceID)
	if err != nil {
		return err
	}
	if len(instance.Compare(i.Kind, i.Spec, *known.Before)) == 0 {
		return nil
	}
	op, err := d.patiently(ctx, func() (Operation, error) {
		return d.service.Change(ctx, ChangeRequest{
			Name: i.Name, Restart: true, rollout: &instance.Rollout{Wait: int(readyWait.Seconds()), MayEnd: true}, refresh: true,
			Edit: func(instance.Spec) (instance.Spec, error) { return known.Before.Clone(), nil },
		})
	})
	if err != nil {
		return err
	}
	return d.finish(ctx, op.ID)
}

// dropService deletes the container of a service, and forgets it.
func (d *deployer) dropService(ctx context.Context, a store.App, old store.AppService, keepVolumes bool) error {
	i, err := d.service.store.InstanceByID(ctx, old.InstanceID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	if err == nil {
		op, err := d.patiently(ctx, func() (Operation, error) {
			return d.service.Act(ctx, ActionRequest{Name: i.Name, Action: instance.Delete, KeepVolumes: keepVolumes})
		})
		if err != nil {
			return err
		}
		if err := d.finish(ctx, op.ID); err != nil {
			return err
		}
	}
	_, err = d.edit(ctx, a.ID, func(a *store.App) {
		a.Config.Services = slices.DeleteFunc(a.Config.Services, func(s store.AppService) bool { return s.Name == old.Name })
	})
	return err
}

// ownNetwork makes the network that the services of an app share, unless it is
// there.
func (d *deployer) ownNetwork(ctx context.Context, a store.App, h home, name string, out *journal) error {
	s := d.service
	if h.vm.ID != "" {
		return d.innerNetwork(ctx, a, h.name(name), out)
	}
	g, err := s.findGroup(ctx, a.Group())
	if err != nil {
		return err
	}
	n, err := s.network(ctx, name, instance.Container)
	if err == nil {
		list, err := s.store.Networks(ctx)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(list, func(o store.Network) bool { return o.ID == n.ID && o.AppID == a.ID }) {
			return nil
		}
		return instance.Errorf(instance.CodeNameTaken, "docker already has a network named %q, which is not the one of this app", name)
	}
	if instance.CodeOf(err) != instance.CodeNotFound {
		return err
	}
	out.say("=> create the network " + name)
	_, err = s.CreateNetwork(ctx, NetworkRequest{Name: name, Kind: instance.Container, Spec: instance.NetworkSpec{Kind: groupNetworkKind(g)}, appID: a.ID})
	return err
}

// innerNetwork makes the network of an app in the VM of its project. To make it again
// changes nothing.
func (d *deployer) innerNetwork(ctx context.Context, a store.App, name string, out *journal) error {
	s := d.service
	list, err := s.store.Networks(ctx)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(list, func(n store.Network) bool { return n.AppID == a.ID && n.Name == name })
	if at < 0 {
		out.say("=> create the network " + name)
		n := store.Network{
			ID: uuid.NewV4().String(), Kind: instance.Container, Name: name, Spec: instance.NetworkSpec{Kind: instance.NAT}, AppID: a.ID, CreatedAt: time.Now().UTC(),
		}
		if err := s.store.PutNetwork(ctx, n); err != nil {
			return err
		}
		list, at = []store.Network{n}, 0
	}
	target, err := s.store.ManagedNetwork(ctx, list[at].ID)
	if err != nil {
		return err
	}
	return s.agent.AddNetwork(ctx, target, list[at].Spec)
}

// dropInner deletes such a network, once its app is gone.
func (d *deployer) dropInner(ctx context.Context, n store.Network) error {
	target, err := d.service.store.ManagedNetwork(ctx, n.ID)
	if err == nil {
		err = d.service.agent.DeleteNetwork(ctx, target)
	}
	if err != nil && !errors.Is(err, store.ErrNotFound) && instance.CodeOf(err) != instance.CodeNotFound { // else, the VM took it away
		return err
	}
	return d.service.store.DeleteNetwork(ctx, n.ID)
}

// collectNetworks deletes the networks of the apps that are gone.
func (d *deployer) collectNetworks(ctx context.Context, apps []store.App) error {
	list, err := d.service.store.Networks(ctx)
	if err != nil {
		return err
	}
	for _, n := range list {
		if n.AppID == "" || slices.ContainsFunc(apps, func(a store.App) bool { return a.ID == n.AppID }) {
			continue
		}
		if parent, _ := instance.SplitName(n.Name); parent != "" {
			if err := d.dropInner(ctx, n); err != nil && ctx.Err() == nil {
				d.log.Debug("a network stays for now", "network", n.Name, "error", err)
			}
			continue
		}
		err := d.service.DeleteNetwork(ctx, n.Name, n.Kind)
		if instance.CodeOf(err) == instance.CodeNotFound { // someone else deleted it
			_, failures := d.service.agent.Networks(ctx)
			if _, down := failures[instance.EngineOf(n.Kind)]; !down {
				err = d.service.store.DeleteNetwork(ctx, n.ID)
			}
		}
		if err != nil && ctx.Err() == nil {
			d.log.Debug("a network stays for now", "network", n.Name, "error", err)
		}
	}
	return nil
}

func (s *Service) planDeleteServices(ctx context.Context, list []store.Instance, keepVolumes bool) (Plan, error) {
	var out Plan
	for _, i := range list {
		plan, err := s.PlanAction(ctx, ActionRequest{Name: i.Name, Action: instance.Delete, KeepVolumes: keepVolumes})
		if err != nil {
			return plan, err
		}
		out.Actions, out.Volumes = append(out.Actions, plan.Actions...), append(out.Volumes, plan.Volumes...)
		out.Interrupts, out.Unlisted = append(out.Interrupts, plan.Interrupts...), out.Unlisted || plan.Unlisted
	}
	return out, nil
}

// deleteServices begins to delete the containers of an app, those that need the
// others first. It returns the last operation, which also deletes the data disk of
// the app dropData, if any.
func (s *Service) deleteServices(ctx context.Context, list []store.Instance, keepVolumes bool, dropData string) (Operation, error) {
	var last Operation
	for at, i := range list {
		req := ActionRequest{Name: i.Name, Action: instance.Delete, KeepVolumes: keepVolumes}
		if last.ID != "" { // a volume goes away with the last one that uses it
			req.after = []string{last.ID}
		}
		if at == len(list)-1 {
			req.dropData = dropData
		}
		op, err := s.Act(ctx, req)
		if err != nil {
			return last, err
		}
		last = op
	}
	return last, nil
}
