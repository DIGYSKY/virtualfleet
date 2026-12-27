package core

import (
	"cmp"
	"context"
	"errors"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/dockerfile"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/source"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// SuggestionKind says which setting of an app a suggestion is about.
type SuggestionKind string

// The kinds of suggestions.
const (
	PortSuggestion     SuggestionKind = "port"
	ArgumentSuggestion SuggestionKind = "argument" // of the build
	VariableSuggestion SuggestionKind = "variable" // of the container
	VolumeSuggestion   SuggestionKind = "volume"
)

// Suggestion is a setting that the repository now asks for, and that the app does not
// have. Nothing changes until someone answers.
type Suggestion struct {
	Kind   SuggestionKind
	Name   string // of the argument or of the variable, or the path of the volume
	Value  string // what the repository gives, or the name of a volume
	Before string // the port that the app has
	Secret bool
	File   string // that asks for it
}

// SuggestionAnswer takes a suggestion, or not. Value is what to give instead of the
// value of the suggestion.
type SuggestionAnswer struct {
	Kind  SuggestionKind
	Name  string
	Value *string
	// Secret names a secret of the group of the project, instead of a value.
	Secret string
}

func (s Suggestion) answeredBy(a SuggestionAnswer) bool { return s.Kind == a.Kind && s.Name == a.Name }

// needsOf keeps what an app has to know of its Dockerfile. It is nil when the file does
// not tell.
func needsOf(f *dockerfile.File, target string) *store.Needs {
	if f == nil || f.Problem != "" {
		return nil
	}
	stage, ok := f.Stage(target)
	if !ok {
		return nil
	}
	out := &store.Needs{File: f.Name, Volumes: stage.Volumes, Example: f.Example}
	if len(stage.Ports) > 0 {
		out.Port = stage.Ports[0]
	}
	for _, a := range f.Args {
		if !a.Optional {
			out.Args = append(out.Args, a.Name)
		}
	}
	for _, v := range f.Variables {
		if !slices.Contains(stage.Env, v.Name) { // the image gives it already
			out.Variables = append(out.Variables, v)
		}
	}
	return out
}

func hasVariable(list []dockerfile.Variable, name string) bool {
	return slices.ContainsFunc(list, func(v dockerfile.Variable) bool { return v.Name == name })
}

func mounts(spec instance.Spec, target string) bool {
	return slices.ContainsFunc(spec.Mounts, func(m instance.Mount) bool { return path.Clean(m.Target) == target })
}

// suggestions compares what the repository asks for with what the app has, and with
// what someone already answered. spec is the one of its container.
func suggestions(name string, c store.AppConfig, spec instance.Spec) []Suggestion {
	if c.Needs == nil || c.Answered == nil || c.Preview != nil { // a preview has the settings of its app
		return nil
	}
	now, before := *c.Needs, *c.Answered
	var out []Suggestion
	// An app whose port was chosen by hand does not follow the file.
	if now.Port != 0 && now.Port != before.Port && c.Port == before.Port {
		one := Suggestion{Kind: PortSuggestion, Value: strconv.Itoa(int(now.Port)), File: now.File}
		if c.Port != 0 {
			one.Before = strconv.Itoa(int(c.Port))
		}
		out = append(out, one)
	}
	for _, arg := range now.Args {
		_, plain := c.Args[arg]
		_, secret := c.Secrets[arg]
		_, shared := c.Shared[arg]
		if !plain && !secret && !shared && !slices.Contains(before.Args, arg) {
			out = append(out, Suggestion{Kind: ArgumentSuggestion, Name: arg, File: now.File})
		}
	}
	waiting := spec.Clone()
	c.Next.PutIn(&waiting)
	for _, v := range now.Variables {
		if !waiting.HasVariable(v.Name) && !hasVariable(before.Variables, v.Name) {
			out = append(out, Suggestion{Kind: VariableSuggestion, Name: v.Name, Value: v.Default, Secret: v.Secret, File: now.Example})
		}
	}
	for _, target := range now.Volumes {
		if !mounts(waiting, target) && !slices.Contains(before.Volumes, target) {
			out = append(out, Suggestion{Kind: VolumeSuggestion, Name: target, Value: volumeName(name, target), File: now.File})
		}
	}
	return out
}

var notInVolume = regexp.MustCompile(`[^a-z0-9]+`)

// volumeName gives « web-var-lib-shop » for /var/lib/shop in web.
func volumeName(app, target string) string {
	return app + "-" + cmp.Or(strings.Trim(notInVolume.ReplaceAllString(strings.ToLower(target), "-"), "-"), "data")
}

// learn records what a version says of its Dockerfile. What the app already has is as
// good as answered, and the first version asks nothing: its settings were just chosen.
func learn(c *store.AppConfig, now store.Needs, spec instance.Spec) {
	if c.Answered == nil || c.Needs == nil {
		c.Needs, c.Answered = &now, new(now.Clone())
		return
	}
	done := c.Answered.Clone()
	if c.Port == c.Needs.Port {
		done.Port = c.Port
	}
	// What the file no longer asks for would be new again.
	done.Args = slices.DeleteFunc(done.Args, func(name string) bool { return !slices.Contains(now.Args, name) })
	done.Volumes = slices.DeleteFunc(done.Volumes, func(target string) bool { return !slices.Contains(now.Volumes, target) })
	done.Variables = slices.DeleteFunc(done.Variables, func(v dockerfile.Variable) bool { return !hasVariable(now.Variables, v.Name) })
	for _, target := range now.Volumes {
		if mounts(spec, target) && !slices.Contains(done.Volumes, target) {
			done.Volumes = append(done.Volumes, target)
		}
	}
	for _, v := range now.Variables {
		if _, there := spec.Env[v.Name]; there && !hasVariable(done.Variables, v.Name) {
			done.Variables = append(done.Variables, v)
		}
	}
	c.Needs, c.Answered = &now, &done
}

// specOf gives the settings of the container of an app, or those that it would have.
func (s *Service) specOf(ctx context.Context, a store.App) (instance.Spec, error) {
	i, err := s.store.InstanceByID(ctx, a.InstanceID)
	if errors.Is(err, store.ErrNotFound) {
		return a.Config.Spec, nil
	}
	return i.Spec, err
}

// learn records what the Dockerfile of a version asks for, and says what is new.
func (d *deployer) learn(ctx context.Context, a store.App, f *dockerfile.File, out *journal) error {
	now := needsOf(f, a.Config.Target)
	if now == nil {
		return nil
	}
	spec, err := d.service.specOf(ctx, a)
	if err != nil {
		return err
	}
	a, err = d.edit(ctx, a.ID, func(a *store.App) { learn(&a.Config, *now, spec) })
	if err != nil {
		return err
	}
	for _, one := range suggestions(a.Name, a.Config, spec) {
		out.say("=> " + one.File + " asks for " + one.String() + ", which the app does not have: see its suggestions")
	}
	return nil
}

func (s Suggestion) String() string {
	switch s.Kind {
	case PortSuggestion:
		return "the port " + s.Value
	case VolumeSuggestion:
		return "a volume at " + s.Name
	default:
		return "the " + string(s.Kind) + " " + s.Name
	}
}

// AnswerSuggestions gives to an app what its repository asks for, and forgets what
// nobody wants. The version that asked for it is then deployed again.
func (s *Service) AnswerSuggestions(ctx context.Context, name string, accept, ignore []SuggestionAnswer) (App, error) {
	if len(accept)+len(ignore) == 0 {
		return App{}, invalid("say which suggestions to accept, or to ignore")
	}
	a, err := s.answer(ctx, name, accept, ignore)
	if err != nil {
		return App{}, err
	}
	s.publishApp("changed", a.Name)
	defer s.monitor.wake() // for the alerts
	if len(accept) > 0 {
		list, err := s.store.Releases(ctx, a.ID)
		if err != nil {
			return App{}, err
		}
		// An earlier version that is back does not have what the file asks for.
		r := Release{Branch: a.Config.Branch}
		if i := slices.IndexFunc(list, func(r Release) bool { return r.Restores == 0 && r.Commit.Hash != "" }); i >= 0 {
			r = Release{Branch: list[i].Branch, Tag: list[i].Tag, Commit: source.Commit{Hash: list[i].Commit.Hash}}
		}
		if _, err := s.addRelease(ctx, a, r); err != nil {
			return App{}, err
		}
	}
	return s.App(ctx, a.Name)
}

func (s *Service) answer(ctx context.Context, name string, accept, ignore []SuggestionAnswer) (store.App, error) {
	s.deployer.lock.Lock()
	defer s.deployer.lock.Unlock()
	a, err := s.findApp(ctx, name)
	if err != nil {
		return a, err
	}
	spec, err := s.specOf(ctx, a)
	if err != nil {
		return a, err
	}
	offered := suggestions(a.Name, a.Config, spec)
	c := &a.Config
	if c.Answered != nil {
		c.Answered = new(c.Answered.Clone())
	}
	c.Next = c.Next.Clone()
	var done []SuggestionAnswer
	for n, one := range slices.Concat(accept, ignore) {
		i := slices.IndexFunc(offered, func(o Suggestion) bool { return o.answeredBy(one) })
		if i < 0 || slices.ContainsFunc(done, offered[max(i, 0)].answeredBy) {
			return a, invalid("the repository does not suggest %s to %q, or no longer does: look again", Suggestion{Kind: one.Kind, Name: one.Name, Value: "again"}, name)
		}
		done = append(done, one)
		if n < len(accept) {
			value := offered[i].Value
			set(&value, one.Value)
			if one.Secret != "" {
				err = s.acceptSecret(ctx, &a, one)
			} else {
				err = s.accept(ctx, &a, offered[i], value)
			}
			if err != nil {
				return a, err
			}
		}
		switch one.Kind {
		case PortSuggestion:
			c.Answered.Port = c.Needs.Port
		case ArgumentSuggestion:
			c.Answered.Args = append(c.Answered.Args, one.Name)
		case VolumeSuggestion:
			c.Answered.Volumes = append(c.Answered.Volumes, one.Name)
		case VariableSuggestion:
			c.Answered.Variables = append(c.Answered.Variables, dockerfile.Variable{Name: one.Name})
		}
	}
	if len(accept) > 0 { // what would only fail once the image is built
		c.Next.PutIn(&spec)
		if _, err := normalize(CreateRequest{Name: a.Name, Kind: instance.Container, Group: a.Group(), Spec: spec}); err != nil {
			return a, err
		}
	}
	return a, s.store.PutApp(ctx, a)
}

// acceptSecret makes a variable that the repository asks for a secret of the group.
func (s *Service) acceptSecret(ctx context.Context, a *store.App, one SuggestionAnswer) error {
	if one.Value != nil {
		return invalid("%s has a value and a secret: choose one", one.Name)
	}
	if err := s.checkSecrets(ctx, a.Project, map[string]string{one.Name: one.Secret}); err != nil {
		return err
	}
	switch one.Kind {
	case ArgumentSuggestion:
		return share(&a.Config, AppRequest{Shared: map[string]*string{one.Name: &one.Secret}})
	case VariableSuggestion:
		a.Config.Next.EnvSecrets[one.Name] = one.Secret
		return nil
	default:
		return invalid("only a variable can be a secret")
	}
}

func (s *Service) accept(ctx context.Context, a *store.App, one Suggestion, value string) error {
	c := &a.Config
	switch one.Kind {
	case PortSuggestion:
		port, err := strconv.ParseUint(value, 10, 16)
		if err != nil || port == 0 {
			return invalid("invalid port %q", value)
		}
		movePort(c, uint16(port))
	case ArgumentSuggestion:
		if value == "" {
			return invalid("the argument %s needs a value", one.Name)
		}
		var err error
		c.Args, err = editVariables("build argument", c.Args, map[string]*string{one.Name: &value})
		return err
	case VariableSuggestion:
		if value == "" && one.Secret {
			return invalid("the variable %s is a secret, whose value is not in the repository: give it", one.Name)
		}
		c.Next.Env[one.Name] = value
	case VolumeSuggestion:
		if value == one.Value { // the name is ours: it must not take the data of something else
			free, err := s.freeVolume(ctx, *a, value)
			if err != nil {
				return err
			}
			value = free
		}
		c.Next.Mounts = append(c.Next.Mounts, instance.Mount{Source: value, Target: one.Name})
	}
	return nil
}

// movePort changes the port of an app. Its entrypoints follow with the next version.
func movePort(c *store.AppConfig, port uint16) {
	if c.Next.Port == 0 {
		c.Next.Port = c.Port
	}
	if c.Port = port; c.Next.Port == port {
		c.Next.Port = 0
	}
}

func (s *Service) freeVolume(ctx context.Context, a store.App, name string) (string, error) {
	if a.ProjectVM != "" { // only the apps of the project are there
		return name, nil
	}
	list, _, err := s.Volumes(ctx)
	if err != nil {
		return "", err
	}
	out := name
	for n := 2; slices.ContainsFunc(list, func(v Volume) bool { return v.Engine == instance.Docker && v.Name == out }); n++ {
		out = name + "-" + strconv.Itoa(n)
	}
	return out, nil
}

// followPort makes the entrypoints of an app lead to the port of its new version.
func (d *deployer) followPort(ctx context.Context, a store.App, i store.Instance, port uint16) error {
	if a.Config.Next.Port == 0 || port == 0 {
		return nil
	}
	list, err := d.service.store.Entrypoints(ctx)
	if err != nil {
		return err
	}
	for _, e := range list {
		if e.TargetID != i.ID || e.Spec.TargetPort != a.Config.Next.Port {
			continue
		}
		if _, changed := d.service.ChangeEntrypoint(ctx, EntrypointRequest{Name: e.Name, TargetPort: &port}); changed != nil {
			err = errors.Join(err, of(e.Name, changed))
		}
	}
	return err
}
