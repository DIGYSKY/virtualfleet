package core

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/source"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

var secretPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,62}$`)

// Secret is a value that the instances and the apps of a group use by its name
// (ADR-0042). It says who does, and never the value.
type Secret struct {
	Group       string
	Name        string
	Description string
	CreatedAt   time.Time
	ChangedAt   time.Time // of its value
	Uses        []SecretUse
}

// SecretUse is an instance, or an app, some of whose variables or files are a secret.
type SecretUse struct {
	Instance  string // or
	App       string
	Variables []string
	Files     []string // their paths in the container
	// Stale says that it still has an earlier value: it takes the new one when it is
	// relaunched.
	Stale bool
}

// places names the variables and the files that are the secret.
func (u SecretUse) places() string { return strings.Join(slices.Concat(u.Variables, u.Files), ", ") }

func (u SecretUse) String() string {
	if u.App != "" {
		return "the app " + u.App
	}
	return u.Instance
}

// SecretRequest asks for a secret, or changes one. What is nil does not change.
type SecretRequest struct {
	Group       string
	Name        string
	Value       *string
	Description *string
}

// RelaunchRequest gives the value of a secret to what has an earlier one.
type RelaunchRequest struct {
	Group string
	Name  string
	// Instances and Apps are those to relaunch: all that are stale when both are nil.
	Instances []string
	Apps      []string

	Restart bool           // accepts that instances stop for a while
	Timeout *time.Duration // before a stop is forced
}

// Relaunched is what a relaunch began.
type Relaunched struct {
	Operations []Operation
	Releases   map[string]Release // by the name of the app
}

// secretsOf gives the secrets of a group, by name.
func (s *Service) secretsOf(ctx context.Context, group string) (map[string]store.SharedSecret, error) {
	list, err := s.store.SharedSecrets(ctx)
	out := map[string]store.SharedSecret{}
	for _, one := range list {
		if one.Group == group {
			out[one.Name] = one
		}
	}
	return out, err
}

func (s *Service) findSecret(ctx context.Context, group, name string) (store.SharedSecret, error) {
	if _, err := s.findGroup(ctx, group); err != nil {
		return store.SharedSecret{}, err
	}
	list, err := s.secretsOf(ctx, group)
	if err != nil {
		return store.SharedSecret{}, err
	}
	one, there := list[name]
	if !there {
		return one, noSecret(group, name)
	}
	return one, nil
}

func noSecret(group, name string) error {
	return instance.Errorf(instance.CodeNotFound, "the group %q has no secret named %q", group, name)
}

// checkSecrets makes sure that a group has the secrets that some variables are.
func (s *Service) checkSecrets(ctx context.Context, group string, wanted map[string]string) error {
	if len(wanted) == 0 {
		return nil
	}
	there, err := s.secretsOf(ctx, group)
	if err != nil {
		return err
	}
	for _, variable := range slices.Sorted(maps.Keys(wanted)) {
		if _, ok := there[wanted[variable]]; !ok {
			return missingSecret(variable, group, wanted[variable])
		}
	}
	return nil
}

// missingSecret tells the variables from the files by their names: only a path has a
// slash first.
func missingSecret(place, group, name string) error {
	what := "variable"
	if path.IsAbs(place) {
		what = "file"
	}
	return invalid("the %s %s is the secret %q, and the group %q has none of that name: create it first", what, place, name, group)
}

// giveSecrets puts their values in the variables and the files that are secrets of a
// group. Those that an instance has already stay, unless it is about to be relaunched
// anyway: a change of its description must not replace it.
func (s *Service) giveSecrets(ctx context.Context, group string, before instance.Spec, after *instance.Spec, refresh bool) error {
	if len(after.EnvSecrets)+len(after.FileSecrets)+len(before.FileValues) == 0 {
		return nil
	}
	there, err := s.secretsOf(ctx, group)
	if err != nil {
		return err
	}
	if err := giveFiles(there, group, before, after, refresh); err != nil {
		return err
	}
	if len(after.EnvSecrets) == 0 {
		return nil
	}
	links := maps.Clone(after.EnvSecrets)
	for _, variable := range slices.Sorted(maps.Keys(links)) {
		value, given := after.Env[variable]
		old, had := before.Env[variable]
		if same := had && before.EnvSecrets[variable] == links[variable]; same && !refresh {
			if given && value != old { // something wrote another value there, which counts
				delete(links, variable)
				continue
			}
			value = old
		} else {
			one, ok := there[links[variable]]
			if !ok {
				return missingSecret(variable, group, links[variable])
			}
			value = one.Value
		}
		if after.Env == nil {
			after.Env = map[string]string{}
		}
		after.Env[variable] = value
	}
	if after.EnvSecrets = links; len(links) == 0 {
		after.EnvSecrets = nil
	}
	return nil
}

// giveFiles does it for the files. Nobody sees the values, so a change comes without
// them: the files that follow no secret stay too.
func giveFiles(there map[string]store.SharedSecret, group string, before instance.Spec, after *instance.Spec, refresh bool) error {
	values := map[string]string{}
	for _, spec := range []instance.Spec{before, *after} {
		for name, value := range spec.FileValues {
			if spec.FileSecrets[name] == "" {
				values[name] = value
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(after.FileSecrets)) {
		if old, had := before.FileValues[name]; had && !refresh && before.FileSecrets[name] == after.FileSecrets[name] {
			values[name] = old
			continue
		}
		one, ok := there[after.FileSecrets[name]]
		if !ok {
			return missingSecret(name, group, after.FileSecrets[name])
		}
		values[name] = one.Value
	}
	if after.FileValues = values; len(values) == 0 {
		after.FileValues = nil
	}
	return nil
}

// currentSecrets gives to an instance that comes back the secrets of today: a backup
// brings no earlier value back. It says which ones changed since, as the data may still
// expect the former value, and which ones its group no longer has.
func (s *Service) currentSecrets(ctx context.Context, group string, spec *instance.Spec) ([]string, error) {
	if len(spec.EnvSecrets)+len(spec.FileSecrets) == 0 {
		return nil, nil
	}
	there, err := s.secretsOf(ctx, group)
	if err != nil {
		return nil, err
	}
	var warnings []string
	for _, name := range slices.Sorted(maps.Keys(spec.FileSecrets)) {
		one, ok := there[spec.FileSecrets[name]]
		if !ok { // nobody would see that the file has a value of its own
			return nil, missingSecret(name, group, spec.FileSecrets[name])
		}
		if spec.FileValues[name] != one.Value {
			warnings = append(warnings, fmt.Sprintf("the secret %s has another value than in the backup: the file %s takes the one of today, but the restored data may still expect the former one, such as the password of a database", one.Name, name))
			if spec.FileValues == nil {
				spec.FileValues = map[string]string{}
			}
			spec.FileValues[name] = one.Value
		}
	}
	links := maps.Clone(spec.EnvSecrets)
	for _, variable := range slices.Sorted(maps.Keys(links)) {
		one, ok := there[links[variable]]
		switch {
		case !ok:
			warnings = append(warnings, fmt.Sprintf("the group %s has no secret %s: the variable %s keeps the value of the backup, and no longer follows a secret", group, links[variable], variable))
			delete(links, variable)
		case spec.Env[variable] != one.Value:
			warnings = append(warnings, fmt.Sprintf("the secret %s has another value than in the backup: the variable %s takes the one of today, but the restored data may still expect the former one, such as the password of a database", links[variable], variable))
			if spec.Env == nil {
				spec.Env = map[string]string{}
			}
			spec.Env[variable] = one.Value
		}
	}
	if spec.EnvSecrets = links; len(links) == 0 {
		spec.EnvSecrets = nil
	}
	return warnings, nil
}

// hideSecrets keeps the values of secrets out of what is said of a change. That of a
// file is told as one of the setting that names its secret.
func hideSecrets(changes []instance.Changed, before, after instance.Spec) []instance.Changed {
	const names, values = "file_secrets", "file_values"
	if i := slices.IndexFunc(changes, func(c instance.Changed) bool { return c.Setting == values }); i >= 0 {
		changes[i].Setting = names
		changes[i].Before, changes[i].After = before.Fields()[names], after.Fields()[names]
		changes = slices.DeleteFunc(changes, func(c instance.Changed) bool { return c.Setting == names && c.Effect == instance.Live })
	}
	for i, c := range changes {
		if c.Setting == "env" {
			changes[i].Before, changes[i].After = before.Shown().Fields()["env"], after.Shown().Fields()["env"]
		}
	}
	return changes
}

// secretVariables gives what an app has as secrets, with the values of those that it
// shares with its group. A preview only has the values that were given for the previews:
// whoever pushes a branch reads all that it gets.
func (s *Service) secretVariables(ctx context.Context, a store.App) (map[string]string, error) {
	if len(a.Config.Shared) == 0 || a.Config.Preview != nil {
		return a.Config.Secrets, nil
	}
	there, err := s.secretsOf(ctx, a.Project)
	if err != nil {
		return nil, err
	}
	out := maps.Clone(a.Config.Secrets)
	if out == nil {
		out = map[string]string{}
	}
	for _, variable := range slices.Sorted(maps.Keys(a.Config.Shared)) {
		one, ok := there[a.Config.Shared[variable]]
		if !ok {
			return nil, missingSecret(variable, a.Project, a.Config.Shared[variable])
		}
		out[variable] = one.Value
	}
	return out, nil
}

// builtAt says when the image of a version was made: one that was put back has the
// image of the version that it restores.
func (s *Service) builtAt(ctx context.Context, r Release) (time.Time, error) {
	if r.Restores == 0 {
		return r.StartedAt, nil
	}
	all, err := s.store.Releases(ctx, r.AppID)
	if err != nil {
		return time.Time{}, err
	}
	if i := slices.IndexFunc(all, func(one Release) bool { return one.Number == r.Restores }); i >= 0 {
		return all[i].StartedAt, nil
	}
	return time.Time{}, nil // it is forgotten, so older than all
}

// variablesOf names the variables that are a secret.
func variablesOf(name string, lists ...map[string]string) []string {
	var out []string
	for _, list := range lists {
		for variable, secret := range list {
			if secret == name && !slices.Contains(out, variable) {
				out = append(out, variable)
			}
		}
	}
	slices.Sort(out)
	return out
}

// Secrets lists the secrets of a group, or of all of them when it is empty.
func (s *Service) Secrets(ctx context.Context, group string) ([]Secret, error) {
	if group != "" {
		if _, err := s.findGroup(ctx, group); err != nil {
			return nil, err
		}
	}
	list, err := s.store.SharedSecrets(ctx)
	if err != nil {
		return nil, err
	}
	list = slices.DeleteFunc(list, func(o store.SharedSecret) bool { return group != "" && o.Group != group })
	return s.describeSecrets(ctx, list)
}

func (s *Service) describeSecrets(ctx context.Context, list []store.SharedSecret) ([]Secret, error) {
	out := make([]Secret, 0, len(list))
	if len(list) == 0 {
		return out, nil
	}
	instances, err := s.store.Instances(ctx)
	if err != nil {
		return nil, err
	}
	apps, err := s.store.Apps(ctx)
	if err != nil {
		return nil, err
	}
	releases, err := s.store.CurrentReleases(ctx)
	if err != nil {
		return nil, err
	}
	for _, one := range list {
		secret := Secret{Group: one.Group, Name: one.Name, Description: one.Description, CreatedAt: one.CreatedAt, ChangedAt: one.ChangedAt}
		for _, i := range instances {
			if i.Group != one.Group || i.OriginID != "" { // a replica follows its original
				continue
			}
			variables, files := variablesOf(one.Name, i.Spec.EnvSecrets), variablesOf(one.Name, i.Spec.FileSecrets)
			if len(variables)+len(files) > 0 {
				secret.Uses = append(secret.Uses, SecretUse{
					Instance: i.Name, Variables: variables, Files: files,
					Stale: slices.ContainsFunc(variables, func(v string) bool { return i.Spec.Env[v] != one.Value }) ||
						slices.ContainsFunc(files, func(f string) bool { return i.Spec.FileValues[f] != one.Value }),
				})
			}
		}
		for _, a := range apps {
			if a.Project != one.Group {
				continue
			}
			waiting := []map[string]string{a.Config.Shared, a.Config.Next.EnvSecrets}
			var files []string
			if !slices.ContainsFunc(instances, func(i store.Instance) bool { return i.ID == a.InstanceID }) {
				waiting = append(waiting, a.Config.Spec.EnvSecrets) // what its container will be made with
				files = variablesOf(one.Name, a.Config.Spec.FileSecrets)
			}
			variables := variablesOf(one.Name, waiting...)
			var linked []string // it has the password of a user of a database
			for _, l := range a.Config.Links {
				i := slices.IndexFunc(apps, func(o store.App) bool { return o.ID == l.AppID })
				if l.User != "" && i >= 0 && userSecret(apps[i].Name, l.User) == one.Name {
					linked = append(linked, passwordVariables(apps[i], l)...)
				}
			}
			variables = append(variables, linked...)
			if len(variables)+len(files) == 0 {
				continue
			}
			stale := false
			if live := liveOf(releases, a.ID); live != nil && len(variablesOf(one.Name, a.Config.Shared)) > 0 {
				at := live.StartedAt // the services of a file of Compose got the values of then
				if a.Config.Compose == "" {
					if at, err = s.builtAt(ctx, *live); err != nil {
						return nil, err
					}
				}
				stale = at.Before(one.ChangedAt)
			}
			if live := liveOf(releases, a.ID); live != nil && len(linked) > 0 {
				stale = stale || live.StartedAt.Before(one.ChangedAt)
			}
			secret.Uses = append(secret.Uses, SecretUse{App: a.Name, Variables: variables, Files: files, Stale: stale})
		}
		out = append(out, secret)
	}
	return out, nil
}

// liveOf finds the version of an app that is online.
func liveOf(releases []Release, appID string) *Release {
	i := slices.IndexFunc(releases, func(r Release) bool { return r.AppID == appID && r.Status == store.ReleaseLive })
	if i < 0 {
		return nil
	}
	return &releases[i]
}

// Secret describes one secret.
func (s *Service) Secret(ctx context.Context, group, name string) (Secret, error) {
	one, err := s.findSecret(ctx, group, name)
	if err != nil {
		return Secret{}, err
	}
	list, err := s.describeSecrets(ctx, []store.SharedSecret{one})
	if err != nil {
		return Secret{}, err
	}
	return list[0], nil
}

// SecretValue reads the value of a secret.
func (s *Service) SecretValue(ctx context.Context, group, name string) (string, error) {
	one, err := s.findSecret(ctx, group, name)
	return one.Value, err
}

func draftSecret(one *store.SharedSecret, req SecretRequest) error {
	if req.Description != nil {
		description, err := checkDescription(*req.Description)
		if err != nil {
			return err
		}
		one.Description = description
	}
	if req.Value == nil {
		return nil
	}
	switch value := *req.Value; {
	case value == "":
		return invalid("the value of the secret is missing")
	case len(value) > maxBuildValue:
		return invalid("the value of the secret is too long: %d KiB at most", maxBuildValue>>10)
	case strings.ContainsRune(value, 0):
		return invalid("the value of a secret is a text")
	case value != one.Value:
		one.Value, one.ChangedAt = value, time.Now().UTC().Truncate(time.Millisecond)
	}
	return nil
}

// CreateSecret records a secret of a group.
func (s *Service) CreateSecret(ctx context.Context, req SecretRequest) (Secret, error) {
	if !secretPattern.MatchString(req.Name) {
		return Secret{}, invalid("invalid name %q for a secret: use letters, digits, dots, dashes and underscores, 63 at most", req.Name)
	}
	if _, err := s.findGroup(ctx, req.Group); err != nil {
		return Secret{}, err
	}
	if req.Value == nil {
		req.Value = new("")
	}
	one := store.SharedSecret{Group: req.Group, Name: req.Name}
	if err := draftSecret(&one, req); err != nil {
		return Secret{}, err
	}
	one.CreatedAt = one.ChangedAt
	switch err := s.store.AddSharedSecret(ctx, one); {
	case errors.Is(err, store.ErrNameTaken):
		return Secret{}, instance.Errorf(instance.CodeNameTaken, "the group %q already has a secret named %q", one.Group, one.Name)
	case errors.Is(err, store.ErrNotFound):
		return Secret{}, instance.Errorf(instance.CodeNotFound, "the group %q has just been deleted", one.Group)
	case err != nil:
		return Secret{}, err
	}
	s.publishGroup("secret created", one.Group)
	return s.Secret(ctx, one.Group, one.Name)
}

// ChangeSecret changes the value or the description of a secret. What uses it keeps
// the value that it has until it is relaunched.
func (s *Service) ChangeSecret(ctx context.Context, req SecretRequest) (Secret, error) {
	one, err := s.findSecret(ctx, req.Group, req.Name)
	if err != nil {
		return Secret{}, err
	}
	if err := draftSecret(&one, req); err != nil {
		return Secret{}, err
	}
	if err := s.store.UpdateSharedSecret(ctx, one); errors.Is(err, store.ErrNotFound) {
		return Secret{}, noSecret(req.Group, req.Name)
	} else if err != nil {
		return Secret{}, err
	}
	s.publishGroup("secret changed", one.Group)
	return s.Secret(ctx, one.Group, one.Name)
}

// DeleteSecret deletes a secret that nothing uses.
func (s *Service) DeleteSecret(ctx context.Context, group, name string) error {
	s.groupLock.Lock() // no instance may begin to use it
	defer s.groupLock.Unlock()
	one, err := s.Secret(ctx, group, name)
	if err != nil {
		return err
	}
	if len(one.Uses) > 0 {
		var users []string
		for _, u := range one.Uses {
			users = append(users, u.String())
		}
		err := instance.Errorf(instance.CodeInUse, "the secret %q is still used by %s: give them something else first", name, strings.Join(users, ", "))
		err.Details = map[string]string{"used_by": strings.Join(users, ", ")}
		return err
	}
	if err := s.store.DeleteSharedSecret(ctx, group, name); errors.Is(err, store.ErrNotFound) {
		return noSecret(group, name)
	} else if err != nil {
		return err
	}
	s.publishGroup("secret deleted", group)
	return nil
}

// relaunched is an app to deploy again, as it is online.
type relaunched struct {
	app  store.App
	live Release
}

// planRelaunch checks a relaunch. It changes nothing.
func (s *Service) planRelaunch(ctx context.Context, req RelaunchRequest) (p changePlan, again []relaunched, err error) {
	secret, err := s.Secret(ctx, req.Group, req.Name)
	if err != nil {
		return p, nil, err
	}
	chosen := func(u SecretUse) bool {
		if req.Instances == nil && req.Apps == nil {
			return u.Stale
		}
		return u.App != "" && slices.Contains(req.Apps, u.App) || u.App == "" && slices.Contains(req.Instances, u.Instance)
	}
	for _, wanted := range []struct {
		names []string
		name  func(SecretUse) string
	}{
		{req.Instances, func(u SecretUse) string { return u.Instance }},
		{req.Apps, func(u SecretUse) string { return u.App }},
	} {
		for _, name := range wanted.names {
			if name == "" || !slices.ContainsFunc(secret.Uses, func(u SecretUse) bool { return wanted.name(u) == name }) {
				return p, nil, invalid("%q does not use the secret %q", name, req.Name)
			}
		}
	}
	apps, err := s.store.Apps(ctx)
	if err != nil {
		return p, nil, err
	}
	instances, err := s.store.Instances(ctx)
	if err != nil {
		return p, nil, err
	}
	releases, err := s.store.CurrentReleases(ctx)
	if err != nil {
		return p, nil, err
	}
	for _, u := range secret.Uses {
		if !chosen(u) {
			continue
		}
		if u.App != "" {
			a := apps[slices.IndexFunc(apps, func(a store.App) bool { return a.Name == u.App })]
			live := liveOf(releases, a.ID)
			if live == nil {
				return p, nil, invalid("%q has no version online: it takes the value with the next one", a.Name)
			}
			again = append(again, relaunched{a, *live})
			p.actions = append(p.actions, fmt.Sprintf("deploy the app %s again, as it is online, with the new value of %s", a.Name, u.places()))
			continue
		}
		change := ChangeRequest{
			Name: u.Instance, Edit: func(spec instance.Spec) (instance.Spec, error) { return spec, nil },
			Restart: true, Timeout: req.Timeout, refresh: true,
		}
		// The container of an app gives way to the new one without a cut.
		i := slices.IndexFunc(instances, func(i store.Instance) bool { return i.Name == u.Instance })
		if n := slices.IndexFunc(apps, func(a store.App) bool {
			return i >= 0 && a.InstanceID == instances[i].ID && a.Config.Compose == "" && a.Config.Template == ""
		}); n >= 0 {
			change.rollout = &instance.Rollout{Port: apps[n].Config.Port, Wait: int(readyWait.Seconds())}
		}
		one, err := s.planChange(ctx, change)
		if err != nil {
			return p, nil, fmt.Errorf("%s: %w", u.Instance, err)
		}
		if len(one.steps) == 0 {
			continue // it has the value already
		}
		p.actions = append(p.actions, fmt.Sprintf("give %s the new value of %s, in a new container: the files outside its volumes are lost", u.Instance, u.places()))
		p.actions = append(p.actions, one.actions[len(one.changes):]...)
		p.join(one)
	}
	return p, again, nil
}

// PlanRelaunch says what Relaunch would do.
func (s *Service) PlanRelaunch(ctx context.Context, req RelaunchRequest) (Plan, error) {
	p, _, err := s.planRelaunch(ctx, req)
	if err == nil && len(p.actions) == 0 {
		p.actions = []string{"nothing: what uses this secret has its value already"}
	}
	return p.plan(), err
}

// Relaunch gives the value of a secret to what uses an earlier one: the instances get
// a new container, and the apps a new version of the same commit.
func (s *Service) Relaunch(ctx context.Context, req RelaunchRequest) (Relaunched, error) {
	out := Relaunched{Releases: map[string]Release{}}
	s.scaler.lock.Lock() // no replica may appear meanwhile with the old value
	defer s.scaler.lock.Unlock()
	p, again, err := s.planRelaunch(ctx, req)
	if err != nil {
		return out, err
	}
	if len(p.stops) > 0 && !req.Restart {
		return out, p.needsRestart()
	}
	if len(p.steps) > 0 {
		if _, err := s.begin(ctx, p.steps); err != nil {
			return out, err
		}
	}
	for _, step := range p.steps {
		out.Operations = append(out.Operations, step.Operation)
	}
	for _, one := range again {
		r, err := s.addRelease(ctx, one.app, Release{Branch: one.live.Branch, Tag: one.live.Tag, Commit: source.Commit{Hash: one.live.Commit.Hash}})
		if err != nil {
			return out, fmt.Errorf("%s: %w", one.app.Name, err)
		}
		out.Releases[one.app.Name] = r
	}
	return out, nil
}
