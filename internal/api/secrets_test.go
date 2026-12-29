package api

import (
	"context"
	"encoding/json"
	"maps"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func (f *fakeService) Secrets(_ context.Context, group string) ([]core.Secret, error) {
	_, err := f.keep("secrets", group)
	return []core.Secret{{Group: "lab", Name: "db", Uses: []core.SecretUse{{Instance: "web", Variables: []string{"P"}, Stale: true}}}, {Group: "lab", Name: "free"}}, err
}

func (f *fakeService) Secret(_ context.Context, group, name string) (core.Secret, error) {
	_, err := f.keep("secret", group, name)
	return core.Secret{Group: group, Name: name}, err
}

func (f *fakeService) SecretValue(_ context.Context, group, name string) (string, error) {
	_, err := f.keep("value", group, name)
	return "hunter2", err
}

func (f *fakeService) keepSecret(what string, req core.SecretRequest) (core.Secret, error) {
	args := []any{req.Group, req.Name}
	if req.Value != nil {
		args = append(args, "value="+*req.Value)
	}
	if req.Description != nil {
		args = append(args, "description="+*req.Description)
	}
	_, err := f.keep(what, args...)
	return core.Secret{Group: req.Group, Name: req.Name}, err
}

func (f *fakeService) CreateSecret(_ context.Context, req core.SecretRequest) (core.Secret, error) {
	return f.keepSecret("create", req)
}

func (f *fakeService) ChangeSecret(_ context.Context, req core.SecretRequest) (core.Secret, error) {
	return f.keepSecret("change", req)
}

func (f *fakeService) DeleteSecret(_ context.Context, group, name string) error {
	_, err := f.keep("delete secret", group, name)
	return err
}

func (f *fakeService) keepRelaunch(what string, req core.RelaunchRequest) error {
	args := []any{req.Group, req.Name, req.Instances == nil, req.Instances, req.Apps == nil, req.Apps, req.Restart}
	if req.Timeout != nil {
		args = append(args, *req.Timeout)
	}
	_, err := f.keep(what, args...)
	return err
}

func (f *fakeService) PlanRelaunch(_ context.Context, req core.RelaunchRequest) (core.Plan, error) {
	return core.Plan{Actions: []string{"plan"}}, f.keepRelaunch("plan", req)
}

func (f *fakeService) Relaunch(_ context.Context, req core.RelaunchRequest) (core.Relaunched, error) {
	release := core.Release{}
	release.Number = 4
	return core.Relaunched{Operations: []core.Operation{{ID: "o1"}}, Releases: map[string]core.Release{"shop": release}}, f.keepRelaunch("relaunch", req)
}

func TestSecrets(t *testing.T) {
	for _, c := range []struct {
		method, target, body string
		code                 int
		asked, answer        string
	}{
		{"GET", "/secrets", "", 200, "secrets", `"uses":[{"instance":"web","stale":true,"variables":["P"]}]`},
		{"GET", "/secrets?group=lab", "", 200, "secrets lab", `"name":"free","uses":[]`},
		{"POST", "/groups/lab/secrets", `{"name":"db","value":"v","description":"d"}`, 201, "create lab db value=v description=d", `"name":"db"`},
		{"POST", "/groups/lab/secrets", `{"name":"db","secret":"v"}`, 400, "", "secret"},
		{"GET", "/groups/lab/secrets/db", "", 200, "secret lab db", `"group":"lab"`},
		{"GET", "/groups/lab/secrets/db/value", "", 200, "value lab db", `{"value":"hunter2"}`},
		{"PATCH", "/groups/lab/secrets/db", `{"value":"v"}`, 200, "change lab db value=v", `"name":"db"`},
		{"PATCH", "/groups/lab/secrets/db", `{"description":""}`, 200, "change lab db description=", `"name":"db"`},
		{"PATCH", "/groups/lab/secrets/db", `{"name":"x"}`, 400, "", "name"},
		{"DELETE", "/groups/lab/secrets/db", "", 204, "delete secret lab db", ""},
		{"POST", "/groups/lab/secrets/db/relaunch?dry_run=true", "", 200, "plan lab db true [] true [] false", `"actions":["plan"]`},
		{"POST", "/groups/lab/secrets/db/relaunch?restart=true&timeout=5", `{"instances":["web"],"apps":[]}`, 202, "relaunch lab db false [web] false [] true 5s", `"releases":[{"app":"shop","release":{`},
		{"POST", "/groups/lab/secrets/db/relaunch", `{"vms":[]}`, 400, "", "vms"},
		{"POST", "/groups/lab/secrets/db/relaunch?timeout=-1", "", 400, "", "timeout"},
	} {
		f := &fakeService{}
		rec := do(t, newAPI(t, f), c.method, c.target, c.body)
		if rec.Code != c.code || f.request != c.asked || !strings.Contains(rec.Body.String(), c.answer) {
			t.Errorf("%s %s: %d, asked %q, %s", c.method, c.target, rec.Code, f.request, rec.Body)
		}
	}
	rec := do(t, newAPI(t, &fakeService{}), "GET", "/groups/lab/secrets/db/value", "")
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("a browser may keep the value")
	}
}

// Who read or changed a secret is in the log, and never what it is.
func TestAuditOfSecrets(t *testing.T) {
	h, keeper := newRemote(t, &fakeService{spec: &instance.Spec{Image: "x"}})
	admin := as(t, h, keeper, "camille", access.Admin)
	for _, c := range []struct{ method, path, body, action string }{
		{"POST", "/groups/lab/secrets", `{"name":"db","value":"hunter2"}`, "createSecret"},
		{"GET", "/groups/lab/secrets/db/value", "", "readSecret"},
		{"PATCH", "/groups/lab/secrets/db", `{"value":"hunter2"}`, "changeSecret"},
		{"POST", "/groups/lab/secrets/db/relaunch", `{"apps":["shop"]}`, "relaunchSecret"},
		{"DELETE", "/groups/lab/secrets/db", "", "deleteSecret"},
	} {
		call(t, h, c.method, c.path, c.body, admin)
		if e := latest(t, keeper); e.Action != c.action || e.Target != "lab/db" || e.Actor.Name != "camille" {
			t.Errorf("%s left %+v", c.action, e)
		}
	}
	before := len(audit(t, keeper))
	call(t, h, "GET", "/secrets", "", admin)
	call(t, h, "GET", "/groups/lab/secrets/db", "", admin)
	if after := audit(t, keeper); len(after) != before {
		t.Errorf("the lists hold no value, and leave no trace: %+v", after[0])
	}
	call(t, h, "PATCH", "/instances/web", `{"env_secrets":{"P":"db"}}`, admin)
	if e := latest(t, keeper); e.Details["env_secrets"] != "P" {
		t.Errorf("entry = %+v", e)
	}
	if all, _ := json.Marshal(audit(t, keeper)); strings.Contains(string(all), "hunter2") {
		t.Errorf("the log holds a secret: %s", all)
	}
}

func TestVariablesThatAreSecrets(t *testing.T) {
	spec := instance.Spec{Image: "x", Env: map[string]string{"A": "1", "P": "hunter2"}, EnvSecrets: map[string]string{"P": "db"}, FileSecrets: map[string]string{"/a": "db"}, FileValues: map[string]string{"/a": "hunter2"}}
	f := &fakeService{spec: &spec}
	h := newAPI(t, f)
	if rec := do(t, h, "GET", "/instances/web", ""); strings.Contains(rec.Body.String(), "hunter2") || !strings.Contains(rec.Body.String(), `"env_secrets":{"P":"db"}`) {
		t.Errorf("shown: %s", rec.Body)
	}
	if rec := do(t, h, "GET", "/instances/web", ""); !strings.Contains(rec.Body.String(), `"file_secrets":{"/a":"db"}`) || strings.Contains(rec.Body.String(), "file_values") {
		t.Errorf("shown: %s", rec.Body)
	}
	for _, c := range []struct {
		body         string
		env, secrets map[string]string
	}{
		{`{"env":{"B":"2"}}`, map[string]string{"A": "1", "B": "2"}, map[string]string{"P": "db"}},
		{`{"env_secrets":{"A":"other"}}`, map[string]string{"B": "2"}, map[string]string{"A": "other", "P": "db"}},
		{`{"env":{"P":"plain"}}`, map[string]string{"B": "2", "P": "plain"}, map[string]string{"A": "other"}},
		{`{"env_secrets":{"A":null}}`, map[string]string{"B": "2", "P": "plain"}, nil},
	} {
		if rec := do(t, h, "PATCH", "/instances/web", c.body); rec.Code != 202 {
			t.Fatalf("%s: %d %s", c.body, rec.Code, rec.Body)
		}
		got := f.spec.Shown()
		if !maps.Equal(got.Env, c.env) || !maps.Equal(got.EnvSecrets, c.secrets) {
			t.Errorf("%s: env = %v, secrets = %v", c.body, got.Env, got.EnvSecrets)
		}
	}
	for _, bad := range []string{`{"env":{"X":"1"},"env_secrets":{"X":"db"}}`, `{"env_secrets":{"X":""}}`, `{"file_secrets":{"/x":""}}`, `{"file_values":{"/x":"y"}}`} {
		if rec := do(t, h, "PATCH", "/instances/web", bad); rec.Code != 400 {
			t.Errorf("%s: %d %s", bad, rec.Code, rec.Body)
		}
	}
	if rec := do(t, h, "POST", "/instances", `{"name":"b","type":"ctr","image":"x","env":{"X":"1"},"env_secrets":{"X":"db"}}`); rec.Code != 400 {
		t.Errorf("creation: %d %s", rec.Code, rec.Body)
	}
}
