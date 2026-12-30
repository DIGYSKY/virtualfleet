package core

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/driver/drivertest"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// shop makes a project with an app named web, and waits for its first version.
func (n *node) shop(f *sourcetest.Forge, req AppRequest) App {
	n.t.Helper()
	f.Repository("web", map[string]string{"Dockerfile": "FROM scratch"})
	return n.shopOf(f, req)
}

// shopOf does the same from a repository named web that exists.
func (n *node) shopOf(f *sourcetest.Forge, req AppRequest) App {
	n.t.Helper()
	if _, err := n.CreateProject(n.t.Context(), ProjectRequest{Name: "shop", Description: "what we sell"}); err != nil {
		n.t.Fatal(err)
	}
	req.Project, req.Name, req.Repository = "shop", "web", new(f.URL+"/web")
	if req.Trigger == nil {
		req.Trigger = new(store.Manual)
	}
	if _, err := n.CreateApp(access.With(n.t.Context(), access.Actor{Kind: access.Account, Name: "dora"}), req); err != nil {
		n.t.Fatal(err)
	}
	return n.settled("web", 1)
}

// settled waits until a version of an app is over.
func (n *node) settled(name string, number int) App {
	n.t.Helper()
	n.eventually("the end of the version", func() bool {
		_, r, err := n.findRelease(n.t.Context(), name, number)
		return err == nil && r.Status.Done()
	})
	a, err := n.App(n.t.Context(), name)
	if err != nil {
		n.t.Fatal(err)
	}
	return a
}

func (n *node) release(r Release, err error) Release {
	n.t.Helper()
	if err != nil {
		n.t.Fatal(err)
	}
	n.settled("web", r.Number)
	_, r, err = n.findRelease(n.t.Context(), "web", r.Number)
	if err != nil {
		n.t.Fatal(err)
	}
	return r
}

func (n *node) log(number int) string {
	n.t.Helper()
	return n.appLog("web", number)
}

func (n *node) appLog(name string, number int) string {
	n.t.Helper()
	lines, err := n.ReleaseLog(n.t.Context(), name, number, time.Time{}, true)
	if err != nil {
		n.t.Fatal(err)
	}
	var out []string
	for line, err := range lines {
		if err != nil {
			n.t.Fatal(err)
		}
		out = append(out, line.Text)
	}
	return strings.Join(out, "\n")
}

func (n *node) images() []string {
	list, _ := n.agent.StoredImages(n.t.Context(), instance.Managed{})
	var out []string
	for _, i := range list {
		out = append(out, i.Name)
	}
	slices.Sort(out)
	return out
}

func TestDeployThenGoBack(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.ctrs.OnBuild(func(_ instance.Build, log func(string)) error { log("made"); return nil })
	a := n.shop(f, AppRequest{
		Port: new(uint16(8080)), Domain: "shop.example.org", Keep: new(1), Secrets: map[string]*string{"npm": new("hunter2")},
		Spec: instance.Spec{Env: map[string]string{"MODE": "live"}},
	})
	if a.Live == nil || a.Live.Number != 1 || a.Live.Error != "" || a.Live.Commit.Author != "Dora" || a.Live.Actor.Name != "dora" || a.Branch != "main" || a.Domain != "" {
		t.Fatalf("app = %+v, live = %+v", a, a.Live)
	}
	if !slices.Equal(a.SecretNames, []string{"npm"}) || a.Instance == nil || a.Instance.Group != "shop" || a.Instance.Image != "localhost/virtualfleet/web:1" {
		t.Errorf("app = %+v, instance = %+v", a, a.Instance)
	}
	if b := n.ctrs.Builds()[0]; b.Secrets["npm"] != "hunter2" || b.Image != "localhost/virtualfleet/web:1" {
		t.Errorf("build = %+v", b)
	}
	if op := n.get("web").Operations[0]; op.Actor.Name != "dora" {
		t.Errorf("operation = %+v", op)
	}
	if e, err := n.Entrypoint(t.Context(), "web"); err != nil || e.Spec.Host != "shop.example.org" || e.Spec.TargetPort != 8080 {
		t.Errorf("entrypoint = %+v %v", e, err)
	}
	if log := n.log(1); !strings.Contains(log, "=> clone ") || !strings.Contains(log, "first") || !strings.Contains(log, "\nmade\n") || !strings.HasSuffix(log, "=> online") {
		t.Errorf("log:\n%s", log)
	}

	// The settings changed on the instance stay.
	n.wait(n.Change(t.Context(), ChangeRequest{Name: "web", Restart: true, Edit: func(s instance.Spec) (instance.Spec, error) {
		s.Env["MODE"] = "test"
		return s, nil
	}}))
	first := a.Live.Commit.Hash
	second := f.Commit("web", "second", map[string]string{"index": "2"})
	if r := n.release(n.Deploy(t.Context(), "web", "", false)); r.Status != store.ReleaseLive || r.Commit.Hash != second {
		t.Fatalf("release = %+v", r)
	}
	if d := n.get("web"); d.Image != "localhost/virtualfleet/web:2" || d.Spec.Env["MODE"] != "test" {
		t.Errorf("instance = %+v", d)
	}
	builds := len(n.ctrs.Builds())
	r := n.release(n.Restore(t.Context(), "web", 1))
	if r.Number != 3 || r.Restores != 1 || r.Commit.Hash != first || r.Image != "localhost/virtualfleet/web:1" || len(n.ctrs.Builds()) != builds {
		t.Errorf("restored = %+v", r)
	}
	if d := n.get("web"); d.Image != "localhost/virtualfleet/web:1" || d.Spec.Env["MODE"] != "test" {
		t.Errorf("instance = %+v", d)
	}
	if _, err := n.Restore(t.Context(), "web", 3); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("the one online: %v", err)
	}

	// One earlier version is kept, and the images of the others go away.
	n.release(n.Deploy(t.Context(), "web", "", false))
	n.release(n.Deploy(t.Context(), "web", first, false))
	n.eventually("the end of the old images", func() bool {
		return slices.Equal(n.images(), []string{"localhost/virtualfleet/web:4", "localhost/virtualfleet/web:5"})
	})
	if r := n.release(n.Restore(t.Context(), "web", 2)); r.Status != store.ReleaseLive || r.Commit.Hash != second || r.Image != "localhost/virtualfleet/web:6" {
		t.Errorf("a version without its image must be built again: %+v", r)
	}
}

func (n *node) config(name string) store.AppConfig {
	n.t.Helper()
	a, err := n.findApp(n.t.Context(), name)
	if err != nil {
		n.t.Fatal(err)
	}
	return a.Config
}

// A version runs with the secrets and the rights of its project: who may only deploy
// does not choose its code. The forges give any commit, even one that no branch has.
func TestOperatorsDeployWhatTheAppFollows(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.shop(f, AppRequest{})
	dir := filepath.Join(f.Root, "web")
	first := f.Git(dir, "rev-parse", "HEAD")
	second := f.Commit("web", "second", map[string]string{"index": "2"})
	f.Git(dir, "checkout", "-q", "-b", "mine")
	mine := f.Commit("web", "mine", map[string]string{"Dockerfile": "FROM mine"})
	f.Git(dir, "checkout", "-q", "main")
	f.Git(dir, "update-ref", "refs/pull/1/head", mine)
	f.Git(dir, "branch", "-q", "-D", "mine")
	f.Git(dir, "config", "uploadpack.allowAnySHA1InWant", "true") // as the forges do

	as := func(role access.Role) context.Context {
		return access.With(t.Context(), access.Actor{Kind: access.Account, Name: "dora", Role: role})
	}
	builds := len(n.ctrs.Builds())
	_, err := n.Deploy(as(access.Operator), "web", mine, false)
	n.refuses(instance.CodeForbidden, "administrator", err)
	_, err = n.Deploy(as(access.Operator), "web", strings.ToUpper(mine), false)
	n.refuses(instance.CodeForbidden, "administrator", err)
	// A routine is no way around it, even when an administrator wrote it.
	routine := access.With(t.Context(), access.Actor{Kind: access.Routine, Name: "tidy", Role: access.Operator})
	_, err = n.Deploy(routine, "web", mine, false)
	n.refuses(instance.CodeForbidden, "administrator", err)
	if list, err := n.Releases(t.Context(), "web"); err != nil || len(list) != 1 || len(n.ctrs.Builds()) != builds {
		t.Errorf("a refused commit left %+v %v", list, err)
	}
	for _, commit := range []string{second, first, ""} { // one that is late, too
		if r := n.release(n.Deploy(as(access.Operator), "web", commit, false)); r.Status != store.ReleaseLive || commit != "" && r.Commit.Hash != commit {
			t.Errorf("%q: %+v", commit, r)
		}
	}
	if r := n.release(n.Deploy(as(access.Admin), "web", mine, false)); r.Status != store.ReleaseLive || r.Commit.Hash != mine {
		t.Errorf("an administrator: %+v", r)
	}
}

func TestFailedDeployment(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.ctrs.OnRollout(func(r instance.Rollout) error {
		if r.Port != 80 || r.Wait == 0 {
			t.Errorf("rollout = %+v", r)
		}
		return nil
	})
	n.shop(f, AppRequest{Port: new(uint16(80))})
	n.ctrs.OnBuild(func(instance.Build, func(string)) error {
		return instance.Errorf(instance.CodeInvalid, "the build failed: exit code: 1")
	})
	r := n.release(n.Deploy(t.Context(), "web", "", false))
	if r.Status != store.ReleaseFailed || r.Error != "the build failed: exit code: 1" || !strings.HasSuffix(n.log(2), "ERROR: "+r.Error) {
		t.Errorf("release = %+v\n%s", r, n.log(2))
	}
	alerts := func() []Alert {
		list, err := n.Alerts(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return slices.DeleteFunc(list, func(a Alert) bool { return a.Kind != DeploymentAlert })
	}
	n.eventually("an alert", func() bool { l := alerts(); return len(l) == 1 && l[0].App == "web" && l[0].Release == 2 })

	n.ctrs.OnBuild(nil)
	n.ctrs.OnRollout(func(instance.Rollout) error {
		return instance.Errorf(instance.CodeInvalid, "the new version ends at once, with the code 1\nno config\nbye")
	})
	r = n.release(n.Deploy(t.Context(), "web", "", false))
	if r.Error != "the new version ends at once, with the code 1" || !strings.Contains(n.log(3), "\nno config\nbye\nERROR: ") {
		t.Errorf("release = %+v\n%s", r, n.log(3))
	}
	a, err := n.App(t.Context(), "web")
	if err != nil || a.Live == nil || a.Live.Number != 1 || a.Latest.Number != 3 || a.Instance.Image != "localhost/virtualfleet/web:1" {
		t.Errorf("the version that worked must stay: %+v %v", a, err)
	}
	if _, err := n.Restore(t.Context(), "web", 3); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("restore what failed: %v", err)
	}
	n.ctrs.OnRollout(nil)
	n.release(n.Deploy(t.Context(), "web", "", false))
	n.eventually("the end of the alert", func() bool { return len(alerts()) == 0 })
	n.eventually("the end of the failed images", func() bool {
		return slices.Equal(n.images(), []string{"localhost/virtualfleet/web:1", "localhost/virtualfleet/web:4"})
	})
}

// Two servers may use the same engine, such as one that is being tried.
func TestImagesOfAnotherServerStay(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.ctrs.SetStoredImages(instance.StoredImage{Kind: instance.Container, ID: "sha256:other", Name: "localhost/virtualfleet/other/web:3", Version: "0"})
	n.shop(f, AppRequest{})
	n.eventually("the first version", func() bool { return len(n.images()) == 2 })
	if _, err := n.DeleteApp(t.Context(), "web", false); err != nil {
		t.Fatal(err)
	}
	n.eventually("the end of its images only", func() bool { return slices.Equal(n.images(), []string{"localhost/virtualfleet/other/web:3"}) })
}

func TestOnlyTheLastVersionWaits(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.shop(f, AppRequest{})
	building, goOn := make(chan struct{}, 9), make(chan struct{})
	n.ctrs.OnBuild(func(instance.Build, func(string)) error { building <- struct{}{}; <-goOn; return nil })
	deploy := func() Release {
		r, err := n.Deploy(t.Context(), "web", "", false)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	deploy()
	<-building
	deploy()
	last := deploy()
	if a, err := n.App(t.Context(), "web"); err != nil || a.Latest.Number != 2 || a.Next == nil || a.Next.Number != 4 || a.Live.Number != 1 {
		t.Errorf("app = %+v %v", a, err)
	}
	if _, err := n.CancelRelease(t.Context(), "web", 2); err != nil {
		t.Error(err)
	}
	close(goOn)
	n.settled("web", last.Number)
	list, err := n.Releases(t.Context(), "web")
	if err != nil {
		t.Fatal(err)
	}
	var got []store.ReleaseStatus
	for _, r := range list {
		got = append(got, r.Status)
	}
	if want := []store.ReleaseStatus{store.ReleaseLive, store.ReleaseSkipped, store.ReleaseCanceled, store.ReleasePrevious}; !slices.Equal(got, want) {
		t.Errorf("statuses = %v, want %v", got, want)
	}
	if _, err := n.CancelRelease(t.Context(), "web", 4); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("cancel what is online: %v", err)
	}
}

func TestDeploymentSurvivesARestart(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.shop(f, AppRequest{})
	building := make(chan struct{})
	n.ctrs.OnBuild(func(instance.Build, func(string)) error { close(building); n.stop(); return errors.New("killed") })
	if _, err := n.Deploy(t.Context(), "web", "", false); err != nil {
		t.Fatal(err)
	}
	<-building
	n.shutdown()
	n.ctrs.OnBuild(nil)
	n.boot()
	if a := n.settled("web", 2); a.Live.Number != 2 || a.Live.Error != "" {
		t.Errorf("live = %+v", a.Live)
	}
}

func TestStoppedOrDeletedInstance(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.shop(f, AppRequest{Spec: instance.Spec{Env: map[string]string{"A": "1"}}})
	n.act(instance.Stop, "web")
	n.release(n.Deploy(t.Context(), "web", "", false))
	if d := n.get("web"); d.State != instance.Running || d.Image != "localhost/virtualfleet/web:2" {
		t.Errorf("a deployment puts online: %+v", d)
	}
	n.act(instance.Delete, "web")
	n.release(n.Deploy(t.Context(), "web", "", false))
	if d := n.get("web"); d.State != instance.Running || d.Spec.Env["A"] != "1" || d.Group != "shop" {
		t.Errorf("the instance must be made again as it was: %+v", d)
	}
	if err := n.DeleteProject(t.Context(), "shop"); instance.CodeOf(err) != instance.CodeInUse {
		t.Errorf("a project with an app: %v", err)
	}
	if plan, err := n.PlanDeleteApp(t.Context(), "web", false); err != nil || len(plan.Actions) < 3 {
		t.Errorf("plan = %+v %v", plan, err)
	}
	n.wait(n.DeleteApp(t.Context(), "web", false))
	if _, err := n.Instance(t.Context(), "web", ""); instance.CodeOf(err) != instance.CodeNotFound {
		t.Errorf("the instance stays: %v", err)
	}
	n.eventually("the end of the images", func() bool { return len(n.images()) == 0 })
	if err := n.DeleteProject(t.Context(), "shop"); err != nil {
		t.Error(err)
	}
}

func TestDeletedAppLeavesNoCache(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.shop(f, AppRequest{})
	f.Repository("api", map[string]string{"Dockerfile": "FROM scratch"})
	n.ctrs.OnBuild(func(b instance.Build, _ func(string)) error {
		if strings.Contains(b.Image, "api") {
			return errors.New("it fails")
		}
		return nil
	})
	if _, err := n.CreateApp(t.Context(), AppRequest{Project: "shop", Name: "api", Repository: new(f.URL + "/api"), Trigger: new(store.Manual)}); err != nil {
		t.Fatal(err)
	}
	want := []string{"base", "localhost/virtualfleet/api:1", "localhost/virtualfleet/web:1"}
	n.eventually("the builds", func() bool { return slices.Equal(n.ctrs.Cache(), want) })
	if a := n.settled("api", 1); a.Latest.Status != store.ReleaseFailed {
		t.Fatalf("app = %+v", a)
	}

	n.ctrs.SetDown(errors.New("docker is down")) // it is for the next time
	if _, err := n.DeleteApp(t.Context(), "api", false); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	if got := n.ctrs.Cache(); !slices.Equal(got, want) {
		t.Errorf("cache = %v", got)
	}
	n.ctrs.SetDown(nil)
	n.deployer.wake()
	n.eventually("the end of its cache", func() bool { return slices.Equal(n.ctrs.Cache(), []string{"base", "localhost/virtualfleet/web:1"}) })
	n.wait(n.DeleteApp(t.Context(), "web", false))
	n.eventually("the end of all the cache", func() bool { return len(n.ctrs.Cache()) == 0 })
}

func TestClearBuildCache(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.shop(f, AppRequest{})
	n.settled("web", 1)
	n.ctrs.BuildElsewhere("theirs")
	use := func() instance.CacheUse {
		t.Helper()
		list, warnings, err := n.BuildCaches(t.Context())
		if err != nil || len(warnings) > 0 || len(list) != 1 || list[0].Project != "" {
			t.Fatalf("cache = %+v %v %v", list, warnings, err)
		}
		return list[0].CacheUse
	}
	const step = drivertest.StepSize
	if got := use(); got != (instance.CacheUse{Size: 3 * step, Own: 2 * step}) {
		t.Errorf("use = %+v", got)
	}
	plan := func(req CacheRequest) string {
		t.Helper()
		p, err := n.PlanClearBuildCache(t.Context(), req)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(p.Actions, "; ")
	}
	if got := plan(CacheRequest{}); !strings.Contains(got, "builds of VirtualFleet left on the node") || !strings.Contains(got, "free 2M") {
		t.Errorf("plan = %s", got)
	}
	if got := plan(CacheRequest{All: true}); !strings.Contains(got, "whole") || !strings.Contains(got, "free 3M") {
		t.Errorf("plan of all = %s", got)
	}
	if len(n.ctrs.Cache()) != 3 {
		t.Error("a plan changed the cache")
	}
	if _, err := n.ClearBuildCache(t.Context(), CacheRequest{}); err != nil || !slices.Equal(n.ctrs.Cache(), []string{"theirs"}) {
		t.Errorf("cache = %v %v", n.ctrs.Cache(), err)
	}
	if got := plan(CacheRequest{}); !strings.HasPrefix(got, "nothing") {
		t.Errorf("plan of nothing = %s", got)
	}
	if _, err := n.ClearBuildCache(t.Context(), CacheRequest{All: true}); err != nil || use().Size != 0 {
		t.Errorf("cache = %v %v", n.ctrs.Cache(), err)
	}
	for project, want := range map[string]instance.Code{"shop": instance.CodeInvalid, "none": instance.CodeNotFound} {
		if _, err := n.ClearBuildCache(t.Context(), CacheRequest{Project: project}); instance.CodeOf(err) != want {
			t.Errorf("%s: %v", project, err)
		}
	}

	building, end := make(chan struct{}), make(chan struct{})
	n.ctrs.OnBuild(func(instance.Build, func(string)) error { close(building); <-end; return nil })
	if _, err := n.Deploy(t.Context(), "web", "", false); err != nil {
		t.Fatal(err)
	}
	<-building
	_, err := n.ClearBuildCache(t.Context(), CacheRequest{All: true})
	close(end)
	if instance.CodeOf(err) != instance.CodeBusy {
		t.Errorf("during a build: %v", err)
	}
	n.settled("web", 2)

	n.ctrs.SetDown(errors.New("docker is down"))
	if list, warnings, err := n.BuildCaches(t.Context()); err != nil || len(list) != 0 || len(warnings) != 1 || !strings.Contains(warnings[0], "the node") {
		t.Errorf("down: %v %v %v", list, warnings, err)
	}
}

func TestBuildCacheLimit(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	const step = drivertest.StepSize
	limit := func(bytes int64) {
		t.Helper()
		if _, err := n.ChangeSettings(t.Context(), SettingsChange{BuildCacheLimit: &bytes}); err != nil {
			t.Fatal(err)
		}
	}
	if s, err := n.Settings(t.Context()); err != nil || s.BuildCacheLimit != 10<<30 {
		t.Fatalf("by default: %d %v", s.BuildCacheLimit, err)
	}
	n.ctrs.BuildElsewhere("theirs")
	limit(2 * step)
	n.shop(f, AppRequest{}) // it builds a step of its own, on one that all builds share
	n.settled("web", 1)
	if got := n.ctrs.Cache(); len(got) != 3 {
		t.Fatalf("within the limit: %v", got)
	}
	if _, err := n.Deploy(t.Context(), "web", "", false); err != nil {
		t.Fatal(err)
	}
	n.settled("web", 2)
	// The oldest goes. What was built without VirtualFleet and the images stay.
	n.eventually("the trim after a build", func() bool { return len(n.ctrs.Cache()) == 3 })
	if got := n.ctrs.Cache(); !slices.Contains(got, "localhost/virtualfleet/web:2") || !slices.Contains(got, "theirs") {
		t.Errorf("trimmed: %v", got)
	}
	limit(step) // a lower limit applies at once
	n.eventually("the trim after a new limit", func() bool { return len(n.ctrs.Cache()) == 2 })
	limit(0)
	if _, err := n.Deploy(t.Context(), "web", "", false); err != nil {
		t.Fatal(err)
	}
	n.settled("web", 3)
	if got := n.ctrs.Cache(); len(got) < 3 {
		t.Errorf("without a limit: %v", got)
	}
	bad := int64(-1)
	if _, err := n.ChangeSettings(t.Context(), SettingsChange{BuildCacheLimit: &bad}); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("negative: %v", err)
	}
}

func TestTrimLittleByLittle(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	const step = drivertest.StepSize
	limit := func(bytes int64) {
		t.Helper()
		if _, err := n.ChangeSettings(t.Context(), SettingsChange{BuildCacheLimit: &bytes}); err != nil {
			t.Fatal(err)
		}
	}
	limit(0)
	n.shop(f, AppRequest{})
	n.settled("web", 1)
	for release := 2; release <= 4; release++ {
		if _, err := n.Deploy(t.Context(), "web", "", false); err != nil {
			t.Fatal(err)
		}
		n.settled("web", release)
	}
	// One step built by each version, and the one that they share. Room for one: four
	// have to go, one at a time.
	all := len(n.ctrs.Cache())
	n.trimBatch, n.trimPause = step, time.Hour
	limit(step)
	n.eventually("the first deletion", func() bool { return len(n.ctrs.Cache()) == all-1 })
	time.Sleep(200 * time.Millisecond)
	if got := len(n.ctrs.Cache()); got != all-1 {
		t.Errorf("the next one waits: %d of %d", got, all)
	}
}

func TestTrimGoesOnUntilTheLimit(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	const step = drivertest.StepSize
	limit := func(bytes int64) {
		t.Helper()
		if _, err := n.ChangeSettings(t.Context(), SettingsChange{BuildCacheLimit: &bytes}); err != nil {
			t.Fatal(err)
		}
	}
	limit(0)
	n.shop(f, AppRequest{})
	n.settled("web", 1)
	for release := 2; release <= 4; release++ {
		if _, err := n.Deploy(t.Context(), "web", "", false); err != nil {
			t.Fatal(err)
		}
		n.settled("web", release)
	}
	all := len(n.ctrs.Cache())
	n.trimBatch, n.trimPause = step, time.Millisecond
	limit(step)
	n.eventually("the trim down to the limit", func() bool { return len(n.ctrs.Cache()) == all-4 })
}

func TestClearingWarnsOfDiscard(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.shop(f, AppRequest{})
	n.settled("web", 1)
	plan := func() Plan {
		t.Helper()
		p, err := n.PlanClearBuildCache(t.Context(), CacheRequest{})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if got := plan(); len(got.Warnings) != 1 {
		t.Errorf("warnings = %v", got.Warnings)
	}
	n.host.mu.Lock()
	n.host.discard = true
	n.host.mu.Unlock()
	if got := plan(); !slices.Contains(got.Warnings, discardWarning) {
		t.Errorf("warnings = %v", got.Warnings)
	}
	list, _, err := n.BuildCaches(t.Context())
	if err != nil || !list[0].Discard {
		t.Errorf("caches = %+v %v", list, err)
	}
}

func TestClearingGoesOn(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.shop(f, AppRequest{})
	n.settled("web", 1)
	end := make(chan struct{})
	n.ctrs.OnClear(func() { <-end })
	n.clearWait = 10 * time.Millisecond
	going, err := n.ClearBuildCache(t.Context(), CacheRequest{All: true})
	if err != nil || !going {
		t.Fatalf("still going: %v %v", going, err)
	}
	if _, err := n.ClearBuildCache(t.Context(), CacheRequest{All: true}); instance.CodeOf(err) != instance.CodeBusy {
		t.Errorf("a second one: %v", err)
	}
	close(end)
	n.eventually("the end of the clearing", func() bool { return len(n.ctrs.Cache()) == 0 })
}

func TestRefusedApps(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.shop(f, AppRequest{})
	n.create("db")
	f.Repository("private", nil)
	base := func() AppRequest { return AppRequest{Project: "shop", Name: "api", Repository: new(f.URL + "/web")} }
	for what, change := range map[string]func(*AppRequest){
		"unknown project":   func(r *AppRequest) { r.Project = "nope" },
		"name of an app":    func(r *AppRequest) { r.Name = "web" },
		"name of another":   func(r *AppRequest) { r.Name = "db" },
		"bad name":          func(r *AppRequest) { r.Name = "Api" },
		"no repository":     func(r *AppRequest) { r.Repository = nil },
		"private":           func(r *AppRequest) { r.Repository = new(f.URL + "/private") },
		"file":              func(r *AppRequest) { r.Repository = new("file:///etc") },
		"unknown branch":    func(r *AppRequest) { r.Branch = new("nope") },
		"outside":           func(r *AppRequest) { r.Dockerfile = new("../Dockerfile") },
		"domain, no port":   func(r *AppRequest) { r.Domain = "a.example.org" },
		"bad domain":        func(r *AppRequest) { r.Domain, r.Port = "a b", new(uint16(80)) },
		"image":             func(r *AppRequest) { r.Spec.Image = "nginx" },
		"bad secret":        func(r *AppRequest) { r.Secrets = map[string]*string{"a b": new("x")} },
		"too many versions": func(r *AppRequest) { r.Keep = new(1000) },
	} {
		req := base()
		change(&req)
		if _, err := n.CreateApp(t.Context(), req); err == nil || instance.CodeOf(err) == "" {
			t.Errorf("%s: %v", what, err)
		}
	}
	if _, err := n.CreateProject(t.Context(), ProjectRequest{Name: "default"}); err == nil {
		t.Error("the default group cannot be a project")
	}
	if _, err := n.CreateProject(t.Context(), ProjectRequest{Name: "shop"}); instance.CodeOf(err) != instance.CodeNameTaken {
		t.Errorf("the same project twice: %v", err)
	}
	a, err := n.ChangeApp(t.Context(), AppRequest{Name: "web", Context: new("./src/"), Secrets: map[string]*string{"k": new("v")}, Port: new(uint16(90))})
	if err != nil || a.Context != "src" || a.Port != 90 || !slices.Equal(a.SecretNames, []string{"k"}) {
		t.Errorf("app = %+v %v", a, err)
	}
	if a, err = n.ChangeApp(t.Context(), AppRequest{Name: "web", Secrets: map[string]*string{"k": nil}}); err != nil || len(a.SecretNames) != 0 || a.Context != "src" {
		t.Errorf("app = %+v %v", a, err)
	}
}
