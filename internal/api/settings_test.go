package api

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func jsonNames(t reflect.Type) []string {
	var out []string
	for f := range t.Fields() {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

// A setting that only one side knows would be lost, or refused, in silence.
func TestSettingsHaveTheSameNamesEverywhere(t *testing.T) {
	ours := jsonNames(reflect.TypeFor[instance.Spec]())
	ours = slices.DeleteFunc(ours, func(n string) bool { return n == hiddenHash || n == "file_values" || n == coreVolumes })
	ours = append(ours, apiVolumes)
	slices.Sort(ours)
	if theirs := jsonNames(reflect.TypeFor[apiv1.InstanceSettings]()); !slices.Equal(ours, theirs) {
		t.Errorf("core has %v\nthe API has %v", ours, theirs)
	}
	create := jsonNames(reflect.TypeFor[apiv1.InstanceCreate]())
	for _, name := range ours {
		if !slices.Contains(create, name) {
			t.Errorf("a creation has no %s", name)
		}
	}
}

func TestSettingsGoBackAndForth(t *testing.T) {
	spec := instance.Spec{
		Image: "x", VCPU: 0.5, Env: map[string]string{"A": ""}, Mounts: []instance.Mount{{Source: "a", Target: "/a", ReadOnly: true}},
		Ports: []instance.Port{{HostIP: "::1", Host: 1, Container: 2, Protocol: "udp"}}, Swap: new(int64(0)), NoNewPrivileges: new(true),
		Health: &instance.HealthCheck{Command: "true", Retries: 2}, Disks: []*instance.Disk{{Name: "d", Size: 3, Pool: "p"}},
	}
	hidden := spec
	hidden.PasswordHash = "$2a$secret"
	settings, err := toInstanceSettings(hidden)
	if err != nil {
		t.Fatal(err)
	}
	if text, _ := json.Marshal(settings); strings.Contains(string(text), "secret") {
		t.Errorf("the hash of the password is shown: %s", text)
	}
	if back, err := fromInstanceSettings(*settings); err != nil || !reflect.DeepEqual(back, spec) {
		t.Errorf("back = %+v %v", back, err)
	}
}

func TestChangeInstance(t *testing.T) {
	spec := instance.Spec{
		Image: "nginx", Memory: 1 << 30, Restart: "no", Env: map[string]string{"A": "1", "B": "2"}, PasswordHash: "h",
		Health: &instance.HealthCheck{Command: "true", Interval: 5},
	}
	f := &fakeService{spec: &spec}
	h := newAPI(t, f)
	const body = `{"image":"nginx:2","restart":null,"env":{"A":null,"C":"3"},"health_check":{"interval":9},"group":"shop"}`
	rec := do(t, h, "PATCH", "/instances/web?dry_run=true", body)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"interrupts":["web"]`) ||
		!strings.Contains(rec.Body.String(), `{"after":"nginx:2","before":"nginx","effect":"recreate","setting":"image"}`) {
		t.Errorf("plan: %d %s", rec.Code, rec.Body)
	}
	if f.spec.Image != "nginx" {
		t.Error("a dry run changed something")
	}
	if rec := do(t, h, "PATCH", "/instances/web?restart=true&timeout=5", body); rec.Code != 202 {
		t.Fatalf("change: %d %s", rec.Code, rec.Body)
	}
	want := instance.Spec{
		Image: "nginx:2", Memory: 1 << 30, Env: map[string]string{"B": "2", "C": "3"}, Health: &instance.HealthCheck{Command: "true", Interval: 9},
	}
	if !reflect.DeepEqual(*f.spec, want) || f.edited.Group != "shop" || !f.edited.Restart || f.edited.Timeout.Seconds() != 5 {
		t.Errorf("spec = %+v, request = %+v", f.spec, f.edited)
	}
	for _, bad := range []string{
		`{"nope":1}`, `{"password_hash":"x"}`, `{"mounts":[]}`, `{"password":""}`, `{"password":null}`, `{"type":"vm"}`, `{"memory":"1G"}`, `{"env":{"A":1}}`,
		`{"ports":[{"container":70000}]}`, `{"group":3}`, `[]`, `{`,
	} {
		if rec := do(t, h, "PATCH", "/instances/web", bad); rec.Code != 400 {
			t.Errorf("%s: %d %s", bad, rec.Code, rec.Body)
		}
	}
	if rec := do(t, h, "PATCH", "/instances/web", `{"password":"hunter2!"}`); rec.Code != 202 || f.edited.Password != "hunter2!" {
		t.Errorf("password: %d %s %+v", rec.Code, rec.Body, f.edited)
	}
	if rec := do(t, h, "PATCH", "/instances/web?timeout=-1", `{}`); rec.Code != 400 {
		t.Errorf("timeout: %d", rec.Code)
	}
}

func TestCloneAndDrift(t *testing.T) {
	f := &fakeService{}
	h := newAPI(t, f)
	if rec := do(t, h, "POST", "/instances/web/clone", `{"name":"copy","group":"lab"}`); rec.Code != 202 || f.cloned.Source != "web" || f.cloned.Name != "copy" || f.cloned.Group != "lab" {
		t.Errorf("clone: %d %+v", rec.Code, f.cloned)
	}
	if rec := do(t, h, "POST", "/instances/web/drift", `{"choice":"accept"}`); rec.Code != 204 || !f.drift.Accept {
		t.Errorf("accept: %d %+v", rec.Code, f.drift)
	}
	if rec := do(t, h, "POST", "/instances/web/drift", `{"choice":"restore"}`); rec.Code != 202 || f.drift.Accept {
		t.Errorf("restore: %d %+v", rec.Code, f.drift)
	}
	if rec := do(t, h, "POST", "/instances/web/drift", `{"choice":"nothing"}`); rec.Code != 400 {
		t.Errorf("wrong choice: %d", rec.Code)
	}
}

// The environment of a container often holds passwords.
func TestOnlyAdminsSeeTheSettings(t *testing.T) {
	h, keeper := newRemote(t, &fakeService{spec: &instance.Spec{Image: "x", Env: map[string]string{"P": "hunter2"}}})
	for role, sees := range map[access.Role]bool{access.Admin: true, access.Operator: false, access.Viewer: false} {
		rec := call(t, h, "GET", "/instances/web", "", as(t, h, keeper, "a"+string(role), role))
		if rec.Code != 200 || strings.Contains(rec.Body.String(), "hunter2") != sees {
			t.Errorf("%s: %d %s", role, rec.Code, rec.Body)
		}
	}
}

func TestAuditOfAChangeHoldsNoSecret(t *testing.T) {
	h, keeper := newRemote(t, &fakeService{spec: &instance.Spec{Image: "x"}})
	admin := as(t, h, keeper, "camille", access.Admin)
	call(t, h, "PATCH", "/instances/web", `{"image":"y","memory":null,"tags":["a"],"env":{"P":"hunter2"},"command":["run","--password=hunter2"],"cloud_config":"hunter2"}`, admin)
	text := ""
	for _, e := range audit(t, keeper) {
		line, _ := json.Marshal(e)
		text += string(line)
	}
	if strings.Contains(text, "hunter2") {
		t.Errorf("a secret is in the log: %s", text)
	}
	for _, kept := range []string{"changeInstance", `"image":"y"`, `"memory":"default"`, `"env":"P"`, `"command":"changed"`} {
		if !strings.Contains(text, kept) {
			t.Errorf("%s is not in the log: %s", kept, text)
		}
	}
}
