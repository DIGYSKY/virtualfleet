package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"iter"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/compose"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/dockerfile"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/recipe"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func toRelease(r core.Release) apiv1.Release {
	return apiv1.Release{
		Number: r.Number, Status: apiv1.ReleaseStatus(r.Status), Branch: r.Branch, Tag: r.Tag, Commit: r.Commit.Hash, Message: r.Commit.Message,
		Author: r.Commit.Author, CommittedAt: optionalTime(r.Commit.Time), Restores: r.Restores, Image: r.Image, Error: r.Error,
		Missing: toRights(slices.DeleteFunc(slices.Clone(r.Missing), func(name string) bool { return name == core.TooMuch })), AsksMore: slices.Contains(r.Missing, core.TooMuch),
		Actor: toActor(r.Actor), CreatedAt: r.CreatedAt, StartedAt: optionalTime(r.StartedAt), FinishedAt: optionalTime(r.FinishedAt),
	}
}

func optionalRelease(r *core.Release) *apiv1.Release {
	if r == nil {
		return nil
	}
	return new(toRelease(*r))
}

func toRights(list []string) apiv1.Rights {
	return mapSlice(list, func(name string) apiv1.Right { return apiv1.Right(name) })
}

func toApp(a core.App) apiv1.App {
	out := apiv1.App{
		Name: a.Name, Project: a.Project, Repository: a.Repository, Branch: a.Branch, Dockerfile: a.Dockerfile, Context: a.Context,
		Target: a.Target, Args: a.Args, SecretNames: a.SecretNames, SharedSecrets: a.Shared, Port: int(a.Port), Keep: a.Keep, Domain: a.Domain, Https: a.HTTPS,
		CreatedAt: a.CreatedAt, Live: optionalRelease(a.Live), Latest: optionalRelease(a.Latest), Next: optionalRelease(a.Next),
	}
	out.Forge, out.Trigger, out.Pattern, out.Approve, out.Paused = a.Forge, apiv1.Trigger(a.Trigger), a.Pattern, a.Approve, a.Paused
	out.LookedAt, out.RepositoryError = optionalTime(a.LookedAt), a.WatchFail
	if a.Offer != nil {
		out.Offer = &apiv1.Offer{Branch: a.Offer.Branch, Tag: a.Offer.Tag, Commit: a.Offer.Commit}
	}
	for _, s := range a.Suggestions {
		out.Suggestions = append(out.Suggestions, apiv1.Suggestion{Kind: apiv1.SuggestionKind(s.Kind), Name: s.Name, Value: s.Value, Before: s.Before, Secret: s.Secret, File: s.File})
	}
	out.Compose, out.Service, out.Script = a.Compose, a.Service, a.Script
	if a.Script != "" {
		m := a.Machine
		out.Vm = &apiv1.AppMachine{Image: m.Image, Vcpu: m.VCPU, Memory: m.Memory, Disk: m.Disk, Data: m.Data, Network: m.Network, SshKeys: m.SSHKeys}
	}
	if out.Previews = a.Previews; a.Preview != nil {
		out.Preview = &apiv1.PreviewOf{App: a.Parent, Key: a.Preview.Key(), Kind: toPreviewKind(a.Preview.Kind), Number: a.Preview.Number, Title: a.Preview.Title, Author: a.Preview.Author, Url: a.Preview.URL, Address: "https://" + a.Address}
	}
	out.Template, out.Line, out.UsedBy = a.Template, a.Line, a.UsedBy
	for _, u := range a.Updates {
		out.Updates = append(out.Updates, apiv1.CatalogLine{Line: u.Line, Version: u.Version})
	}
	for _, l := range a.Links {
		out.Links = append(out.Links, apiv1.AppLink{App: l.App, Prefix: l.Prefix, User: l.User, Variables: append([]string{}, l.Names...)})
	}
	for _, s := range a.Services {
		one := apiv1.AppService{Name: s.Name}
		if s.Instance != nil {
			one.Instance, one.State, one.Health = s.Instance.Name, apiv1.InstanceState(s.Instance.State), apiv1.AppHealth(s.Instance.Health)
		}
		out.Services = append(out.Services, one)
	}
	if a.Instance != nil {
		out.Instance, out.State, out.Health = a.Instance.Name, apiv1.InstanceState(a.Instance.State), apiv1.AppHealth(a.Instance.Health)
	}
	return out
}

func toProject(p core.Project) apiv1.Project {
	out := apiv1.Project{Name: p.Name, Description: p.Description, Rights: toRights(p.Rights), Isolated: p.Isolated, CreatedAt: p.CreatedAt, Apps: mapSlice(p.Apps, toApp)}
	if p.VM != nil {
		out.Vm = &apiv1.ProjectVm{Name: p.VM.Name, State: apiv1.InstanceState(p.VM.State), RunsVms: slices.Contains(p.VM.Runs, instance.VM)}
	}
	return out
}

// answer writes what a request made, or why it failed.
func answer[A, B any](h *handler, w http.ResponseWriter, status int, value A, err error, convert func(A) B) {
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, status, convert(value))
}

func (h *handler) ListProjects(w http.ResponseWriter, r *http.Request) {
	list, err := h.service.Projects(r.Context())
	answer(h, w, http.StatusOK, list, err, func(list []core.Project) apiv1.ProjectList {
		return apiv1.ProjectList{Items: mapSlice(list, toProject)}
	})
}

func (h *handler) CreateProject(w http.ResponseWriter, r *http.Request) {
	var body apiv1.ProjectCreate
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).entry.Target = body.Name
	req := core.ProjectRequest{Name: body.Name, Description: body.Description, Isolated: body.Isolated == nil || *body.Isolated}
	if !req.Isolated {
		note(w).details("isolated", "no")
	}
	if vm := body.Vm; vm != nil {
		req.VM = &core.HomeRequest{VCPU: vm.Vcpu, Memory: vm.Memory, Disk: vm.Disk, SSHKeys: vm.SshKeys}
		note(w).details("vm", "own")
	}
	p, err := h.service.CreateProject(r.Context(), req)
	answer(h, w, http.StatusCreated, p, err, toProject)
}

func (h *handler) GetProject(w http.ResponseWriter, r *http.Request, name string) {
	p, err := h.service.Project(r.Context(), name)
	answer(h, w, http.StatusOK, p, err, toProject)
}

func (h *handler) ChangeProject(w http.ResponseWriter, r *http.Request, name string) {
	var body apiv1.ProjectChange
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	change := core.ProjectChange{Description: body.Description}
	if body.Description != nil {
		note(w).details("description", *body.Description)
	}
	if body.Rights != nil {
		names := make([]string, len(*body.Rights))
		for i, right := range *body.Rights {
			names[i] = string(right)
		}
		change.Rights = &names
		note(w).details("rights", strings.Join(names, ", "))
	}
	p, err := h.service.ChangeProject(r.Context(), name, change)
	answer(h, w, http.StatusOK, p, err, toProject)
}

func (h *handler) DeleteProject(w http.ResponseWriter, r *http.Request, name string) {
	h.answerGone(w, h.service.DeleteProject(r.Context(), name))
}

func (h *handler) CheckRepository(w http.ResponseWriter, r *http.Request) {
	var body apiv1.RepositoryCheck
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	refs, err := h.service.Refs(r.Context(), body.Repository, body.Forge)
	if err != nil {
		h.fail(w, err)
		return
	}
	names := func(list map[string]string) []string {
		out := slices.AppendSeq([]string{}, maps.Keys(list))
		slices.Sort(out)
		return out
	}
	writeJSON(w, http.StatusOK, apiv1.RepositoryRefs{Default: refs.Default, Branches: names(refs.Branches), Tags: names(refs.Tags)})
}

func (h *handler) OutlineRepository(w http.ResponseWriter, r *http.Request) {
	var body apiv1.OutlineRequest
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	o, err := h.service.Outline(r.Context(), core.OutlineRequest{
		Repository: body.Repository, Forge: body.Forge, Branch: body.Branch, Tag: body.Tag, File: body.Compose,
	})
	answer(h, w, http.StatusOK, o, err, toOutline)
}

func toOutline(o core.Outline) apiv1.Outline {
	out := apiv1.Outline{
		ComposeFiles: append([]string{}, o.Files...), Dockerfiles: append([]string{}, o.Dockerfiles...), Compose: o.File, Problem: o.Problem,
	}
	out.Scripts = mapSlice(o.Scripts, func(s recipe.Script) apiv1.OutlineScript {
		r := s.Recipe
		return apiv1.OutlineScript{File: s.File, Image: r.Image, Vcpu: r.VCPU, Memory: r.Memory, Disk: r.Disk, Data: r.Data, Port: int(r.Port), Problem: s.Problem}
	})
	out.Images = mapSlice(o.Images, toOutlineImage)
	plan := compose.Plan{}
	if o.Plan != nil {
		plan = *o.Plan
	}
	out.Services = mapSlice(plan.Services, func(s compose.Service) apiv1.OutlineService {
		one := apiv1.OutlineService{Name: s.Name, Image: s.Spec.Image, Builds: s.Build != nil, Ports: mapSlice(s.Ports, func(p uint16) int { return int(p) })}
		if s.Spec.Pull == "never" { // the name of what is not built yet says nothing
			one.Image = ""
		}
		return one
	})
	out.Variables = mapSlice(plan.Variables, func(v compose.Variable) apiv1.OutlineVariable {
		return apiv1.OutlineVariable{Name: v.Name, Default: v.Default, Required: v.Required}
	})
	out.Needs = mapSlice(plan.Needs, func(n compose.Need) apiv1.OutlineNeed {
		return apiv1.OutlineNeed{Right: apiv1.Right(n.Right), Service: n.Service, What: n.What}
	})
	out.Notes = mapSlice(plan.Notes, func(n compose.Note) apiv1.OutlineNote {
		return apiv1.OutlineNote{Code: apiv1.OutlineNotesCode(n.Code), Service: n.Service, What: n.What}
	})
	return out
}

func toOutlineImage(f dockerfile.File) apiv1.OutlineImage {
	return apiv1.OutlineImage{
		File: f.Name, Problem: f.Problem, Example: f.Example,
		Args: mapSlice(f.Args, func(a dockerfile.Arg) apiv1.OutlineArg {
			return apiv1.OutlineArg{Name: a.Name, Default: a.Default, Optional: a.Optional}
		}),
		Stages: mapSlice(f.Stages, func(s dockerfile.Stage) apiv1.OutlineStage {
			return apiv1.OutlineStage{
				Name: s.Name, Ports: mapSlice(s.Ports, func(p uint16) int { return int(p) }),
				Volumes: append([]string{}, s.Volumes...), Env: append([]string{}, s.Env...),
			}
		}),
		Variables: mapSlice(f.Variables, func(v dockerfile.Variable) apiv1.OutlineExample {
			return apiv1.OutlineExample{Name: v.Name, Default: v.Default, Secret: v.Secret}
		}),
	}
}

func (h *handler) AnswerSuggestions(w http.ResponseWriter, r *http.Request, name string) {
	var body apiv1.SuggestionAnswers
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	read := func(what string, list []apiv1.SuggestionAnswer) []core.SuggestionAnswer {
		names := make([]string, len(list)) // never the values
		for i, a := range list {
			names[i] = strings.TrimSpace(string(a.Kind) + " " + a.Name)
		}
		if len(list) > 0 {
			note(w).details(what, strings.Join(names, ", "))
		}
		return mapSlice(list, func(a apiv1.SuggestionAnswer) core.SuggestionAnswer {
			return core.SuggestionAnswer{Kind: core.SuggestionKind(a.Kind), Name: a.Name, Value: a.Value, Secret: a.Secret}
		})
	}
	a, err := h.service.AnswerSuggestions(r.Context(), name, read("accept", body.Accept), read("ignore", body.Ignore))
	answer(h, w, http.StatusOK, a, err, toApp)
}

// fromAppChange also keeps, for the audit log, the choices and the names of the
// secrets.
func fromAppChange(entry *observed, name string, c apiv1.AppChange) (core.AppRequest, error) {
	req := core.AppRequest{
		Name: name, Repository: c.Repository, Branch: c.Branch, Dockerfile: c.Dockerfile, Context: c.Context, Target: c.Target,
		Args: c.Args, Secrets: c.Secrets, Shared: c.SharedSecrets, Keep: c.Keep, Compose: c.Compose, Service: c.Service, Script: c.Script,
		Forge: c.Forge, Trigger: (*store.Trigger)(c.Trigger), Pattern: c.Pattern, Approve: c.Approve, Paused: c.Paused,
	}
	for key, value := range map[string]*string{
		"branch": c.Branch, "compose": c.Compose, "service": c.Service, "script": c.Script, "dockerfile": c.Dockerfile, "context": c.Context, "target": c.Target,
		"forge": c.Forge, "trigger": (*string)(c.Trigger), "pattern": c.Pattern,
	} {
		if value != nil {
			entry.details(key, *value)
		}
	}
	if c.Repository != nil && !strings.Contains(*c.Repository, "@") { // else, perhaps a password, and it is refused
		entry.details("repository", *c.Repository)
	}
	for key, list := range map[string]map[string]*string{"args": c.Args, "secrets": c.Secrets, "shared_secrets": c.SharedSecrets} {
		if len(list) > 0 {
			entry.details(key, strings.Join(slices.Sorted(maps.Keys(list)), ", "))
		}
	}
	for key, value := range map[string]*bool{"approve": c.Approve, "paused": c.Paused} {
		if value != nil {
			entry.details(key, strconv.FormatBool(*value))
		}
	}
	if c.Links != nil {
		list, names := []core.AppLinkRequest{}, []string{}
		for _, l := range *c.Links {
			list, names = append(list, core.AppLinkRequest{App: l.App, Prefix: l.Prefix, User: l.User}), append(names, linkName(l))
		}
		req.Links = &list
		entry.details("links", strings.Join(names, ", "))
	}
	if c.Vm != nil {
		req.Machine = func(m *store.Machine) { changeMachine(m, *c.Vm) }
		if data, err := json.Marshal(c.Vm); err == nil {
			entry.details("vm", string(data))
		}
	}
	if c.Keep != nil {
		entry.details("keep", strconv.Itoa(*c.Keep))
	}
	if c.Port != nil {
		if *c.Port < 0 || *c.Port > 65535 {
			return req, instance.Errorf(instance.CodeInvalid, "the port %d is out of range", *c.Port)
		}
		req.Port = new(uint16(*c.Port)) //nolint:gosec // checked above
		entry.details("port", strconv.Itoa(*c.Port))
	}
	return req, nil
}

// changeMachine leaves the largest values to the checks of core.
func changeMachine(m *store.Machine, c apiv1.AppMachineChange) {
	if c.Vcpu != nil {
		m.VCPU = *c.Vcpu
	}
	for to, from := range map[*int64]*int64{&m.Memory: c.Memory, &m.Disk: c.Disk, &m.Data: c.Data} {
		if from != nil {
			*to = *from
		}
	}
	for to, from := range map[*string]*string{&m.Image: c.Image, &m.Network: c.Network} {
		if from != nil {
			*to = *from
		}
	}
	if c.SshKeys != nil {
		m.SSHKeys = *c.SshKeys
	}
}

func (h *handler) CreateApp(w http.ResponseWriter, r *http.Request, project string) {
	var body apiv1.AppCreate
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	entry := note(w)
	entry.entry.Target = body.Name
	entry.details("project", project)
	if body.Domain != "" {
		entry.details("domain", body.Domain)
	}
	if body.Settings.Privileged {
		entry.details("privileged", "true")
	}
	req, err := fromAppChange(entry, body.Name, apiv1.AppChange{
		Repository: &body.Repository, Branch: body.Branch, Compose: body.Compose, Service: body.Service, Script: body.Script, Vm: body.Vm, Dockerfile: body.Dockerfile, Context: body.Context, Target: body.Target,
		Args: body.Args, Secrets: body.Secrets, SharedSecrets: body.SharedSecrets, Port: body.Port, Keep: body.Keep,
		Forge: body.Forge, Trigger: body.Trigger, Pattern: body.Pattern, Approve: body.Approve, Links: body.Links,
	})
	if err == nil {
		req.Project, req.Domain, req.HTTPS = project, strings.TrimSpace(body.Domain), body.Https == nil || *body.Https
		req.Spec, err = fromInstanceSettings(body.Settings)
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	a, err := h.service.CreateApp(r.Context(), req)
	answer(h, w, http.StatusCreated, a, err, toApp)
}

func (h *handler) GetApp(w http.ResponseWriter, r *http.Request, name string) {
	a, err := h.service.App(r.Context(), name)
	answer(h, w, http.StatusOK, a, err, toApp)
}

func (h *handler) ChangeApp(w http.ResponseWriter, r *http.Request, name string) {
	var body apiv1.AppChange
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	req, err := fromAppChange(note(w), name, body)
	if err != nil {
		h.fail(w, err)
		return
	}
	a, err := h.service.ChangeApp(r.Context(), req)
	answer(h, w, http.StatusOK, a, err, toApp)
}

func (h *handler) DeleteApp(w http.ResponseWriter, r *http.Request, name string, p apiv1.DeleteAppParams) {
	if p.KeepVolumes {
		note(w).details("keep_volumes", "true")
	}
	if p.DryRun {
		plan, err := h.service.PlanDeleteApp(r.Context(), name, p.KeepVolumes)
		h.answerPlan(w, plan, err)
		return
	}
	op, err := h.service.DeleteApp(r.Context(), name, p.KeepVolumes)
	if err != nil || op.ID == "" {
		h.answerGone(w, err)
		return
	}
	h.answerOperation(w, op, nil)
}

func (h *handler) DeployApp(w http.ResponseWriter, r *http.Request, name string) {
	var body apiv1.Deployment
	if r.ContentLength != 0 {
		if err := readJSON(w, r, &body); err != nil && !errors.Is(err, io.EOF) {
			h.fail(w, err)
			return
		}
	}
	if body.Commit != "" {
		note(w).details("commit", body.Commit)
	}
	if body.Accept {
		note(w).details("accept", "true")
		if actor, _ := access.Of(r.Context()); !actor.Role.Allows(access.Admin) {
			h.fail(w, instance.Errorf(instance.CodeForbidden, "only an administrator can accept what a script asks for"))
			return
		}
	}
	made, err := h.service.Deploy(r.Context(), name, body.Commit, body.Accept)
	answer(h, w, http.StatusAccepted, made, err, toRelease)
}

func (h *handler) ListReleases(w http.ResponseWriter, r *http.Request, name string) {
	list, err := h.service.Releases(r.Context(), name)
	answer(h, w, http.StatusOK, list, err, func(list []core.Release) apiv1.ReleaseList {
		return apiv1.ReleaseList{Items: mapSlice(list, toRelease)}
	})
}

func (h *handler) RestoreRelease(w http.ResponseWriter, r *http.Request, name string, number int) {
	note(w).details("version", strconv.Itoa(number))
	made, err := h.service.Restore(r.Context(), name, number)
	answer(h, w, http.StatusAccepted, made, err, toRelease)
}

func (h *handler) CancelRelease(w http.ResponseWriter, r *http.Request, name string, number int) {
	note(w).details("version", strconv.Itoa(number))
	canceled, err := h.service.CancelRelease(r.Context(), name, number)
	answer(h, w, http.StatusAccepted, canceled, err, toRelease)
}

func (h *handler) GetReleaseLog(w http.ResponseWriter, r *http.Request, name string, number int, p apiv1.GetReleaseLogParams) {
	h.sendLog(w, r, name, number, p.Follow, h.service.ReleaseLog)
}

type logReader func(ctx context.Context, name string, number int, after time.Time, follow bool) (iter.Seq2[instance.LogLine, error], error)

// sendLog answers with the log of a version, or of a script.
func (h *handler) sendLog(w http.ResponseWriter, r *http.Request, name string, number int, follow bool, read logReader) {
	var after time.Time
	if last := r.Header.Get("Last-Event-ID"); last != "" && follow {
		at, err := time.Parse(time.RFC3339Nano, last)
		if err != nil {
			h.fail(w, instance.Errorf(instance.CodeInvalid, "Last-Event-ID is not a time: %q", last))
			return
		}
		after = at
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	lines, err := read(ctx, name, number, after, follow)
	if err != nil {
		h.fail(w, err)
		return
	}
	if !follow {
		items := []apiv1.LogLine{}
		for line, err := range lines {
			if err != nil {
				h.fail(w, err)
				return
			}
			items = append(items, toLogLine(line))
		}
		writeJSON(w, http.StatusOK, apiv1.LogList{Items: items})
		return
	}
	sent := make(chan *instance.LogLine, streamBuffer) // nil at the end
	go func() {
		defer close(sent)
		send := func(line *instance.LogLine) bool {
			select {
			case sent <- line:
				return true
			case <-ctx.Done():
				return false
			}
		}
		for line, err := range lines {
			if err != nil {
				h.log.Warn("log interrupted", "name", name, "error", err)
				return
			}
			if !send(&line) {
				return
			}
		}
		send(nil)
	}()
	stream(w, sent, func(l *instance.LogLine) (string, string, any) {
		if l == nil {
			return "end", "", struct{}{}
		}
		return "log", l.Time.Format(time.RFC3339Nano), toLogLine(*l)
	})
}

// linkName tells an app that another one is linked to, and the user of its database.
func linkName(l apiv1.AppLinkCreate) string {
	if l.User == "" {
		return l.App
	}
	return l.App + " as " + l.User
}
