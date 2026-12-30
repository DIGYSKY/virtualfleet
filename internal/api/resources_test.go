package api

import (
	"context"
	"fmt"
	"iter"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/recipe"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func (f *fakeService) Networks(context.Context) (core.NetworkList, error) {
	return core.NetworkList{Items: []core.Network{{Network: instance.Network{Engine: instance.Docker, Name: "bridge"}, Ownership: core.External}}}, f.err
}

func (f *fakeService) PlanNetwork(_ context.Context, req core.NetworkRequest) (core.Plan, error) {
	return f.keep("plan network", req)
}

func (f *fakeService) CreateNetwork(_ context.Context, req core.NetworkRequest) (core.Network, error) {
	_, err := f.keep("create network", req)
	return core.Network{Network: instance.Network{Name: req.Name}}, err
}

func (f *fakeService) PlanDeleteNetwork(_ context.Context, name string, kind instance.Kind) (core.Plan, error) {
	return f.keep("plan delete network", name, kind)
}

func (f *fakeService) DeleteNetwork(_ context.Context, name string, kind instance.Kind) error {
	_, err := f.keep("delete network", name, kind)
	return err
}

func (f *fakeService) Volumes(context.Context) ([]core.Volume, []string, error) {
	return nil, nil, f.err
}

func (f *fakeService) PlanDeleteVolume(_ context.Context, req core.VolumeRequest) (core.Plan, error) {
	return f.keep("plan delete volume", req)
}

func (f *fakeService) DeleteVolume(_ context.Context, req core.VolumeRequest) error {
	_, err := f.keep("delete volume", req)
	return err
}

func (f *fakeService) PlanVolume(_ context.Context, req core.VolumeRequest) (core.Plan, error) {
	return f.keep("plan volume", req)
}

func (f *fakeService) CreateVolume(_ context.Context, req core.VolumeRequest) (core.Volume, error) {
	_, err := f.keep("create volume", req)
	return core.Volume{Volume: instance.Volume{Name: req.Name, Pool: req.Pool}, Path: "/srv/vm/" + req.Name}, err
}

func (f *fakeService) Pools(context.Context) ([]core.Pool, error) { return nil, f.err }

func (f *fakeService) PlanPool(_ context.Context, name, path string) (core.Plan, error) {
	return f.keep("plan pool", name, path)
}

func (f *fakeService) CreatePool(_ context.Context, name, path string) (core.Pool, error) {
	_, err := f.keep("create pool", name, path)
	return core.Pool{Pool: instance.Pool{Name: name}}, err
}

func (f *fakeService) PlanDeletePool(_ context.Context, name string) (core.Plan, error) {
	return f.keep("plan delete pool", name)
}

func (f *fakeService) DeletePool(_ context.Context, name string) error {
	_, err := f.keep("delete pool", name)
	return err
}

func (f *fakeService) StoredImages(context.Context) ([]core.StoredImage, []string, error) {
	return []core.StoredImage{{StoredImage: instance.StoredImage{Kind: instance.VM, ID: "debian"}, State: core.ImageReady}}, nil, f.err
}

func (f *fakeService) PlanDeleteOldImages(context.Context) (core.Plan, error) {
	return f.keep("plan delete old images")
}

func (f *fakeService) DeleteOldImages(context.Context) error {
	_, err := f.keep("delete old images")
	return err
}

func (f *fakeService) BuildCaches(context.Context) ([]core.BuildCache, []string, error) {
	return []core.BuildCache{{CacheUse: instance.CacheUse{Size: 3, Own: 1}}, {Project: "shop"}}, nil, f.err
}

func (f *fakeService) PlanClearBuildCache(_ context.Context, req core.CacheRequest) (core.Plan, error) {
	return f.keep("plan clear build cache", req)
}

func (f *fakeService) ClearBuildCache(_ context.Context, req core.CacheRequest) (bool, error) {
	_, err := f.keep("clear build cache", req)
	return req.Project == "slow", err
}

func (f *fakeService) PlanUpdateImage(_ context.Context, name string) (core.Plan, error) {
	return f.keep("plan update image", name)
}

func (f *fakeService) UpdateImage(_ context.Context, name string) ([]core.Operation, error) {
	_, err := f.keep("update image", name)
	return []core.Operation{{ID: "one", Instance: "db", Kind: instance.Container, Action: instance.Change}}, err
}

func (f *fakeService) FetchImage(_ context.Context, req core.ImageRequest) error {
	_, err := f.keep("fetch image", req)
	return err
}

func (f *fakeService) CheckImages(ctx context.Context) ([]core.StoredImage, []string, error) {
	return f.StoredImages(ctx)
}

func (f *fakeService) PlanDeleteImage(_ context.Context, req core.ImageRequest) (core.Plan, error) {
	return f.keep("plan delete image", req)
}

func (f *fakeService) DeleteImage(_ context.Context, req core.ImageRequest) error {
	_, err := f.keep("delete image", req)
	return err
}

func (f *fakeService) Registries(context.Context) ([]core.Registry, error) {
	return []core.Registry{{Host: "ghcr.io", Username: "camille"}}, f.err
}

func (f *fakeService) SetRegistry(_ context.Context, a instance.RegistryAccount) (core.Registry, error) {
	_, err := f.keep("set registry", a)
	return core.Registry{Host: a.Host, Username: a.Username}, err
}

func (f *fakeService) PlanDeleteRegistry(_ context.Context, host string) (core.Plan, error) {
	return f.keep("plan delete registry", host)
}

func (f *fakeService) DeleteRegistry(_ context.Context, host string) error {
	_, err := f.keep("delete registry", host)
	return err
}

func (f *fakeService) Scripts(context.Context) ([]core.Script, error) {
	return []core.Script{{
		Script: store.Script{Name: "docker", Body: "echo"},
		Inputs: []recipe.Input{{Name: "TOKEN", Secret: true}, {Name: "PORT", Default: "80", Optional: true}},
	}}, f.err
}

func (f *fakeService) PutScript(_ context.Context, s store.Script) (core.Script, error) {
	_, err := f.keep("put script", s.Name, s.Description, s.Body)
	return core.Script{Script: s}, err
}

func (f *fakeService) PlanDeleteScript(_ context.Context, name string) (core.Plan, error) {
	return f.keep("plan delete script", name)
}

func (f *fakeService) DeleteScript(_ context.Context, name string) error {
	_, err := f.keep("delete script", name)
	return err
}

func (f *fakeService) RetryScripts(_ context.Context, name string) ([]store.Run, error) {
	_, err := f.keep("retry scripts", name)
	return []store.Run{{Number: 1, Script: "docker", Status: store.RunWaiting, Work: store.Work{Secrets: map[string]string{"TOKEN": "hunter2"}}}}, err
}

func (f *fakeService) ScriptLog(ctx context.Context, name string, number int, after time.Time, follow bool) (iter.Seq2[instance.LogLine, error], error) {
	lines, _ := f.ReleaseLog(ctx, name, number, after, follow)
	_, err := f.keep("script log", name, number, follow)
	return lines, err
}

// keep remembers the last request on a resource.
func (f *fakeService) keep(what string, args ...any) (core.Plan, error) {
	f.request = strings.TrimSpace(what + " " + fmt.Sprintln(args...))
	return core.Plan{Actions: []string{what}}, f.err
}

func TestResources(t *testing.T) {
	for _, c := range []struct {
		method, target, body string
		code                 int
		asked, answer        string
	}{
		{"GET", "/networks", "", 200, "", `"members":[]`},
		{"POST", "/networks", `{"name":"labo","type":"vm","kind":"nat","range":"10.84.1.0/24","range6":"fd00:1::/64"}`, 201, "create network {labo vm {nat 10.84.1.0/24 fd00:1::/64  false  }   0}", `"name":"labo"`},
		{"POST", "/networks?dry_run=true", `{"name":"labo","type":"ctr","kind":"bridge","interface":"eth0"}`, 200, "plan network {labo ctr {bridge   eth0 false  }   0}", "actions"},
		{"POST", "/networks", `{"name":"labo","gateway":"10.0.0.1"}`, 400, "", "gateway"},
		{"DELETE", "/networks/labo?type=vm", "", 204, "delete network labo vm", ""},
		{"DELETE", "/networks/labo?type=pod", "", 400, "", "pod"},
		{"DELETE", "/networks/labo?dry_run=true", "", 200, "plan delete network labo", "actions"},
		{"POST", "/volumes", `{"name":"data","pool":"nas"}`, 201, "create volume {data nas}", `"path":"/srv/vm/data"`},
		{"POST", "/volumes?dry_run=true", `{"name":"data"}`, 200, "plan volume {data }", "actions"},
		{"DELETE", "/volumes/data", "", 204, "delete volume {data }", ""},
		{"DELETE", "/volumes/disk.qcow2?pool=virtualfleet&dry_run=true", "", 200, "plan delete volume {disk.qcow2 virtualfleet}", "actions"},
		{"GET", "/pools", "", 200, "", `"items":[]`},
		{"POST", "/pools", `{"name":"data","path":"/srv/vm"}`, 201, "create pool data /srv/vm", `"name":"data"`},
		{"POST", "/pools?dry_run=true", `{"name":"data","path":"/srv/vm"}`, 200, "plan pool data /srv/vm", "actions"},
		{"DELETE", "/pools/data", "", 204, "delete pool data", ""},
		{"GET", "/stored-images", "", 200, "", `"used_by":[]`},
		{"POST", "/stored-images", `{"type":"ctr","name":"nginx"}`, 202, "fetch image {ctr nginx}", ""},
		{"POST", "/stored-images/check", "", 200, "", `"state":"ready"`},
		{"DELETE", "/stored-images?type=ctr&id=ghcr.io/a/b:1", "", 204, "delete image {ctr ghcr.io/a/b:1}", ""},
		{"DELETE", "/stored-images?type=ctr", "", 400, "", "id"},
		{"DELETE", "/stored-images/old", "", 204, "delete old images", ""},
		{"DELETE", "/stored-images/old?dry_run=true", "", 200, "plan delete old images", "actions"},
		{"POST", "/stored-images/update?dry_run=true", `{"name":"postgres:18"}`, 200, "plan update image postgres:18", "actions"},
		{"POST", "/stored-images/update", `{"name":"postgres:18"}`, 202, "update image postgres:18", `"instance":"db"`},
		{"GET", "/build-cache", "", 200, "", `{"items":[{"own":1,"size":3},{"own":0,"project":"shop","size":0}],"limit":0}`},
		{"DELETE", "/build-cache", "", 204, "clear build cache { false}", ""},
		{"DELETE", "/build-cache?project=slow", "", 202, "clear build cache {slow false}", ""},
		{"DELETE", "/build-cache?project=shop&all=true&dry_run=true", "", 200, "plan clear build cache {shop true}", "actions"},
		{"GET", "/registries", "", 200, "", `"username":"camille"`},
		{"PUT", "/registries/git.lan:5000", `{"username":"camille","password":"hunter2"}`, 200, "set registry {git.lan:5000 camille hunter2}", `"host":"git.lan:5000"`},
		{"DELETE", "/registries/ghcr.io?dry_run=true", "", 200, "plan delete registry ghcr.io", "actions"},
		{"DELETE", "/registries/ghcr.io", "", 204, "delete registry ghcr.io", ""},
		{"GET", "/scripts", "", 200, "", `"inputs":[{"name":"TOKEN","required":true,"secret":true},{"default":"80","name":"PORT","required":false,"secret":false}]`},
		{"PUT", "/scripts/docker", `{"description":"Docker","text":"echo"}`, 200, "put script docker Docker echo", `"name":"docker"`},
		{"DELETE", "/scripts/docker?dry_run=true", "", 200, "plan delete script docker", "actions"},
		{"DELETE", "/scripts/docker", "", 204, "delete script docker", ""},
		{"POST", "/instances/web/scripts/retry", "", 202, "retry scripts web", `{"items":[{"number":1,"script":"docker","status":"waiting"}]}`},
		{"GET", "/instances/web/scripts/2/log", "", 200, "script log web 2 false", `"made"`},
		{"GET", "/instances/web/scripts/2/log?follow=true", "", 200, "script log web 2 true", "event: end"},
	} {
		f := &fakeService{}
		rec := do(t, newAPI(t, f), c.method, c.target, c.body)
		if rec.Code != c.code || f.request != c.asked || !strings.Contains(rec.Body.String(), c.answer) {
			t.Errorf("%s %s = %d %q %s", c.method, c.target, rec.Code, f.request, rec.Body)
		}
	}
	f := &fakeService{err: instance.Errorf(instance.CodeInUse, "used")}
	if rec := do(t, newAPI(t, f), "DELETE", "/volumes/data", ""); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"in_use"`) {
		t.Errorf("used volume = %d %s", rec.Code, rec.Body)
	}
}
