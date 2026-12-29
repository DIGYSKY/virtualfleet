package api

import (
	"context"
	"iter"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/catalog"
	"github.com/DIGYSKY/virtualfleet/internal/compose"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/dockerfile"
	"github.com/DIGYSKY/virtualfleet/internal/forge"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/source"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

var oneRelease = core.Release{Number: 3, Status: store.ReleaseLive, Commit: source.Commit{Hash: "abc"}, Actor: access.Actor{Kind: access.Account, Name: "dora"}}

func (f *fakeService) Projects(context.Context) ([]core.Project, error) {
	return []core.Project{{Project: store.Project{Name: "shop"}, Apps: []core.App{{Name: "web", SecretNames: []string{"npm"}, Live: &oneRelease}}}}, f.err
}

func (f *fakeService) Project(_ context.Context, name string) (core.Project, error) {
	_, err := f.keep("project", name)
	return core.Project{}, err
}

func (f *fakeService) CreateProject(_ context.Context, req core.ProjectRequest) (core.Project, error) {
	what, out := []any{req.Name, req.Description}, core.Project{Project: store.Project{Name: req.Name}, Isolated: req.Isolated}
	if !req.Isolated {
		what = append(what, "shared")
	}
	if req.VM != nil {
		what = append(what, *req.VM)
		out.VM = &core.Instance{Observed: instance.Observed{Name: req.Name + "-vm", State: instance.Creating}, Runs: []instance.Kind{instance.VM}}
	}
	_, err := f.keep("create project", what...)
	return out, err
}

func (f *fakeService) ChangeProject(_ context.Context, name string, c core.ProjectChange) (core.Project, error) {
	what := []any{name}
	if c.Description != nil {
		what = append(what, *c.Description)
	}
	if c.Rights != nil {
		what = append(what, strings.Join(*c.Rights, ","))
	}
	_, err := f.keep("change project", what...)
	return core.Project{}, err
}

func (f *fakeService) DeleteProject(_ context.Context, name string) error {
	_, err := f.keep("delete project", name)
	return err
}

func (f *fakeService) Refs(_ context.Context, address, access string) (source.Refs, error) {
	_, err := f.keep("refs", address, access)
	return source.Refs{Default: "main", Branches: map[string]string{"main": "a", "dev": "b"}}, err
}

func (f *fakeService) Outline(_ context.Context, req core.OutlineRequest) (core.Outline, error) {
	_, err := f.keep("outline", req.Repository, req.Branch, req.File)
	return core.Outline{File: req.File, Dockerfiles: []string{"Dockerfile"}, Images: []dockerfile.File{{Name: "Dockerfile", Stages: []dockerfile.Stage{{Ports: []uint16{80}}}}}, Plan: &compose.Plan{Variables: []compose.Variable{{Name: "PASSWORD", Required: true}}}}, err
}

func (f *fakeService) App(_ context.Context, name string) (core.App, error) {
	_, err := f.keep("app", name)
	return core.App{Name: name}, err
}

func (f *fakeService) CreateApp(_ context.Context, req core.AppRequest) (core.App, error) {
	_, err := f.keep("create app", req.Name)
	f.app = &req
	return core.App{Name: req.Name}, err
}

func (f *fakeService) ChangeApp(_ context.Context, req core.AppRequest) (core.App, error) {
	_, err := f.keep("change app", req.Name)
	f.app = &req
	return core.App{Name: req.Name}, err
}

func (f *fakeService) PlanDeleteApp(_ context.Context, name string, keepVolumes bool) (core.Plan, error) {
	return f.keep("plan delete app", name, keepVolumes)
}

func (f *fakeService) DeleteApp(_ context.Context, name string, keepVolumes bool) (core.Operation, error) {
	_, err := f.keep("delete app", name, keepVolumes)
	return core.Operation{}, err
}

func (f *fakeService) Deploy(_ context.Context, name, commit string, _ bool) (core.Release, error) {
	_, err := f.keep("deploy", name, commit)
	return oneRelease, err
}

func (f *fakeService) Catalog() ([]catalog.Template, error) { return catalog.List() }

func (f *fakeService) InstallApp(_ context.Context, req core.InstallRequest) (core.App, error) {
	_, err := f.keep("install", req.Project, req.Name, req.Template, req.Line, req.Answers, req.Domain, req.HTTPS)
	return core.App{Name: req.Name}, err
}

func (f *fakeService) UpdateApp(_ context.Context, req core.UpdateRequest) (core.Release, error) {
	_, err := f.keep("update", req.Name, req.Line, req.Destination, req.NoBackup)
	return oneRelease, err
}

func (f *fakeService) AppAccess(_ context.Context, name string) (core.AppAccess, error) {
	_, err := f.keep("access", name)
	return core.AppAccess{Values: []catalog.Value{{Name: "P", Label: catalog.Text{EN: "Password", FR: "Mot de passe"}, Value: "x", Secret: true}}}, err
}

func (f *fakeService) Releases(_ context.Context, name string) ([]core.Release, error) {
	_, err := f.keep("releases", name)
	return []core.Release{oneRelease}, err
}

func (f *fakeService) Restore(_ context.Context, name string, number int) (core.Release, error) {
	_, err := f.keep("restore", name, number)
	return oneRelease, err
}

func (f *fakeService) CancelRelease(_ context.Context, name string, number int) (core.Release, error) {
	_, err := f.keep("cancel", name, number)
	return oneRelease, err
}

func (f *fakeService) ReleaseLog(_ context.Context, name string, number int, _ time.Time, follow bool) (iter.Seq2[instance.LogLine, error], error) {
	_, err := f.keep("log", name, number, follow)
	return func(yield func(instance.LogLine, error) bool) {
		yield(instance.LogLine{Time: time.Unix(1, 0).UTC(), Text: "made"}, nil)
	}, err
}

func (f *fakeService) Previews(_ context.Context, name string) (core.Previews, error) {
	_, err := f.keep("previews", name)
	return core.Previews{On: true, Domain: "preview.example.org", Most: 3, Days: 7, Missing: []string{"KEY"}, Items: []core.PullPreview{
		{Shown: core.Shown{PullRequest: forge.PullRequest{Number: 12, Title: "A cart"}}, App: &core.App{Name: "web-pr-12"}, Address: "https://web-12.preview.example.org"},
		{Shown: core.Shown{PullRequest: forge.PullRequest{Number: 9, Fork: true}}, Reason: core.PreviewOfFork},
		{Shown: core.Shown{PullRequest: forge.PullRequest{Title: "develop"}, Kind: store.BranchPreview, Ref: "develop"}, Manual: true, Waiting: true},
	}}, err
}

func (f *fakeService) ChangePreviews(_ context.Context, name string, req core.PreviewsRequest) (core.Previews, error) {
	_, err := f.keep("change previews", name, *req.On, *req.Domain, *req.Most, req.Days == nil, *req.Values["KEY"], req.Values["OLD"] == nil)
	return core.Previews{}, err
}

func (f *fakeService) CreatePreview(_ context.Context, name string, req core.PreviewStart) (core.Previews, error) {
	_, err := f.keep("create preview", name, req)
	return core.Previews{}, err
}

func (f *fakeService) StartPreview(_ context.Context, name, key string, fresh bool) (core.Previews, error) {
	_, err := f.keep("start preview", name, key, fresh)
	return core.Previews{}, err
}

func (f *fakeService) DeletePreview(_ context.Context, name, key string) error {
	_, err := f.keep("delete preview", name, key)
	return err
}

func (f *fakeService) PreviewsPassword(_ context.Context, name string) (string, error) {
	_, err := f.keep("password", name)
	return "come in", err
}

func (f *fakeService) SetPreviewsPassword(_ context.Context, name, password string) (string, error) {
	_, err := f.keep("set password", name, password)
	return password, err
}

func (f *fakeService) AnswerSuggestions(_ context.Context, name string, accept, ignore []core.SuggestionAnswer) (core.App, error) {
	words := func(list []core.SuggestionAnswer) string {
		out := []string{}
		for _, a := range list {
			value := ""
			if a.Value != nil {
				value = "=" + *a.Value
			}
			out = append(out, string(a.Kind)+":"+a.Name+value)
		}
		return strings.Join(out, ",")
	}
	_, err := f.keep("answer", name, words(accept), words(ignore))
	return core.App{Name: name, Suggestions: []core.Suggestion{{Kind: core.VariableSuggestion, Name: "KEY", Secret: true, File: ".env.example"}}}, err
}

func TestProjectRoutes(t *testing.T) {
	for _, c := range []struct {
		method, target, body string
		code                 int
		asked, answer        string
	}{
		{"GET", "/projects", "", 200, "", `"secret_names":["npm"]`},
		{"POST", "/projects", `{"name":"shop"}`, 201, "create project shop", `"isolated":true`},
		{"POST", "/projects", `{"name":"shop","isolated":false}`, 201, "create project shop  shared", `"isolated":false`},
		{"POST", "/projects", `{"name":"shop","vm":{}}`, 201, "create project shop  {0 0 0 []}", `"vm":{"name":"shop-vm","runs_vms":true,"state":"creating"}`},
		{"POST", "/projects", `{"name":"shop","vm":{"memory":5,"ssh_keys":["k"]}}`, 201, "create project shop  {0 5 0 [k]}", ""},
		{"PATCH", "/projects/shop", `{"description":"x"}`, 200, "change project shop x", ""},
		{"PATCH", "/projects/shop", `{"rights":["devices","node_ports"]}`, 200, "change project shop devices,node_ports", ""},
		{"POST", "/repositories/outline", `{"repository":"https://a/b","branch":"dev","compose":"c.yaml"}`, 200, "outline https://a/b dev c.yaml", `"required":true`},
		{"POST", "/repositories/outline", `{"repository":"https://a/b"}`, 200, "outline https://a/b", `"images":[{"args":[],"file":"Dockerfile","stages":[{"env":[],"ports":[80],"volumes":[]}],"variables":[]}]`},
		{"DELETE", "/projects/shop", "", 204, "delete project shop", ""},
		{"POST", "/repositories/check", `{"repository":"https://a/b"}`, 200, "refs https://a/b", `"branches":["dev","main"],"default":"main","tags":[]`},
		{"GET", "/forges", "", 200, "", `"apps":["web"]`},
		{"PUT", "/forges/home", `{"type":"gitea","url":"https://a","token":"t"}`, 200, "set forge home gitea https://a t", `"name":"home"`},
		{"DELETE", "/forges/home?dry_run=true", "", 200, "plan delete forge home", ""},
		{"DELETE", "/forges/home", "", 204, "delete forge home", ""},
		{"GET", "/forges/home/repositories?search=we", "", 200, "repositories home we", `"more":true`},
		{"POST", "/github-apps", `{"name":"hub","page":"https://example.com/projects"}`, 200, "register hub  https://example.com/projects", `"state":"s"`},
		{"POST", "/github-apps", `{"name":"hub","page":"https://elsewhere.org/projects"}`, 400, "", "must be on this server"},
		{"POST", "/github-apps/finish", `{"state":"s","code":"c"}`, 201, "finish s c", `"name":"hub"`},
		{"GET", "/apps/web/hook", "", 200, "hook web", `"path":"/api/v1/hooks/secret"`},
		{"POST", "/hooks/secret", `{"ref":"x"}`, 204, "knock secret", ""},
		{"POST", "/projects/shop/apps", `{"name":"web","repository":"https://a/b","port":70000}`, 400, "", "out of range"},
		{"PATCH", "/apps/web", `{"branch":"dev","secrets":{"npm":null}}`, 200, "change app web", ""},
		{"GET", "/apps/web", "", 200, "app web", `"name":"web"`},
		{"DELETE", "/apps/web?dry_run=true", "", 200, "plan delete app web false", "actions"},
		{"DELETE", "/apps/web?keep_volumes=true", "", 204, "delete app web true", ""},
		{"POST", "/apps/web/deploy", "", 202, "deploy web", `"number":3`},
		{"POST", "/apps/web/deploy", `{"commit":"abc"}`, 202, "deploy web abc", `"status":"live"`},
		{"POST", "/apps/web/suggestions", `{"accept":[{"kind":"port"},{"kind":"variable","name":"KEY","value":"v"}],"ignore":[{"kind":"volume","name":"/data"}]}`, 200, "answer web port:,variable:KEY=v volume:/data", `"suggestions":[{"file":".env.example","kind":"variable","name":"KEY","secret":true}]`},
		{"POST", "/apps/web/suggestions", `{"accepts":[]}`, 400, "", ""},
		{"PATCH", "/apps/web", `{"links":[{"app":"data","prefix":"MAIN_"}]}`, 200, "change app web", ""},
		{"GET", "/apps/web/previews", "", 200, "previews web", `"missing":["KEY"],"triggers":{"branches":[],"drafts":true,"follow":true,"label":"","pulls":true,"tags":""},"variables":[]`},
		{"PATCH", "/apps/web/previews", `{"enabled":true,"domain":"p.example.org","max":2,"variables":{"KEY":"v","OLD":null}}`, 200, "change previews web true p.example.org 2 true v true", `"items":[]`},
		{"PATCH", "/apps/web/previews", `{"max":"two"}`, 400, "", ""},
		{"POST", "/apps/web/previews/12", "", 200, "start preview web 12 false", ""},
		{"POST", "/apps/web/previews/12?fresh=true", "", 200, "start preview web 12 true", ""},
		{"POST", "/apps/web/previews/b-develop", "", 200, "start preview web b-develop false", ""},
		{"POST", "/apps/web/previews", `{"branch":"develop"}`, 200, "create preview web {develop  }", ""},
		{"POST", "/apps/web/previews", `{"pull":1}`, 400, "", ""},
		{"GET", "/apps/web/previews", "", 200, "previews web", `"key":"b-develop","kind":"branch","manual":true`},
		{"DELETE", "/apps/web/previews/12", "", 204, "delete preview web 12", ""},
		{"GET", "/apps/web/previews-password", "", 200, "password web", `{"password":"come in"}`},
		{"PUT", "/apps/web/previews-password", `{"password":"another one"}`, 200, "set password web another one", "another one"},
		{"GET", "/catalog", "", 200, "", `"lines":[{"line":"18","version":"18.`},
		{"POST", "/projects/shop/installations", `{"name":"data","template":"postgresql","line":"18","answers":{"DB_NAME":"x"}}`, 201, "install shop data postgresql 18 map[DB_NAME:x]  true", ""},
		{"POST", "/apps/web/update", "", 202, "update web   false", `"number":3`},
		{"POST", "/apps/web/update", `{"line":"35","destination":"nas"}`, 202, "update web 35 nas false", ""},
		{"GET", "/apps/web/access", "", 200, "access web", `"values":[{"label":{"en":"Password","fr":"Mot de passe"},"name":"P","secret":true,"value":"x"}]`},
		{"GET", "/apps/web/releases", "", 200, "releases web", `"commit":"abc"`},
		{"POST", "/apps/web/releases/2/restore", "", 202, "restore web 2", ""},
		{"POST", "/apps/web/releases/2/cancel", "", 202, "cancel web 2", ""},
		{"GET", "/apps/web/releases/2/log", "", 200, "log web 2 false", `"text":"made"`},
		{"GET", "/apps/web/releases/2/log?follow=true", "", 200, "log web 2 true", "event: end\n"},
	} {
		f := &fakeService{}
		rec := do(t, newAPI(t, f), c.method, c.target, c.body)
		if rec.Code != c.code || f.request != c.asked || !strings.Contains(rec.Body.String(), c.answer) {
			t.Errorf("%s %s = %d %q %s", c.method, c.target, rec.Code, f.request, rec.Body)
		}
	}
	f := &fakeService{}
	rec := do(t, newAPI(t, f), "POST", "/projects/shop/apps",
		`{"name":"web","repository":"https://a/b","port":80,"domain":"a.b","secrets":{"npm":"hunter2"},"settings":{"env":{"A":"1"}}}`)
	if rec.Code != 201 || f.app == nil {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	if req := f.app; req.Project != "shop" || !req.HTTPS || *req.Port != 80 || *req.Secrets["npm"] != "hunter2" || req.Spec.Env["A"] != "1" {
		t.Errorf("request = %+v", req)
	}
}

func (f *fakeService) Forges(context.Context) ([]core.Forge, error) {
	return []core.Forge{{Name: "home", Kind: forge.Gitea, URL: "https://git.example.org", Apps: []string{"web"}}}, f.err
}

func (f *fakeService) SetForge(_ context.Context, name string, account forge.Account) (core.Forge, error) {
	_, err := f.keep("set forge", name, account.Kind, account.URL, account.Token)
	return core.Forge{Name: name}, err
}

func (f *fakeService) PlanDeleteForge(_ context.Context, name string) (core.Plan, error) {
	return f.keep("plan delete forge", name)
}

func (f *fakeService) DeleteForge(_ context.Context, name string) error {
	_, err := f.keep("delete forge", name)
	return err
}

func (f *fakeService) ForgeRepositories(_ context.Context, name, search string) ([]forge.Repository, bool, error) {
	_, err := f.keep("repositories", name, search)
	return []forge.Repository{{Name: "me/web", Private: true}}, true, err
}

func (f *fakeService) RegisterApp(_ context.Context, name, organization, page string) (core.AppRegistration, error) {
	_, err := f.keep("register", name, organization, page)
	return core.AppRegistration{State: "s"}, err
}

func (f *fakeService) FinishApp(_ context.Context, state, code string) (core.Forge, error) {
	_, err := f.keep("finish", state, code)
	return core.Forge{Name: "hub"}, err
}

func (f *fakeService) Hook(_ context.Context, name string) (string, error) {
	_, err := f.keep("hook", name)
	return "secret", err
}

func (f *fakeService) Knock(_ context.Context, hook string) error {
	_, err := f.keep("knock", hook)
	return err
}
