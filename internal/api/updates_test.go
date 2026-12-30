package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func TestInstallUpdate(t *testing.T) {
	f := &fakeService{}
	h, keeper := newRemote(t, f)
	admin := as(t, h, keeper, "camille", access.Admin)
	const path = "/updates/install"

	for name, c := range map[string]struct {
		query, body string
		status      int
		code        string
	}{
		"nothing":            {"", ``, http.StatusBadRequest, "invalid_request"},
		"unknown field":      {"", `{"version":"1.0.1","password":"` + password + `","force":true}`, http.StatusBadRequest, "invalid_request"},
		"no password":        {"", `{"version":"1.0.1"}`, http.StatusForbidden, "forbidden"},
		"wrong password":     {"", `{"version":"1.0.1","password":"hunter2"}`, http.StatusForbidden, "forbidden"},
		"dry run, no secret": {"?dry_run=true", `{"version":"1.0.1"}`, http.StatusOK, ""},
	} {
		rec := call(t, h, "POST", path+c.query, c.body, admin)
		if rec.Code != c.status || c.code != "" && !strings.Contains(rec.Body.String(), `"code":"`+c.code+`"`) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	if f.installed != "" || !f.planned {
		t.Fatalf("installed %q, planned %t", f.installed, f.planned)
	}

	// Neither a token, even of an administrator, nor the command line.
	bearer := []string{"Authorization", "Bearer good"}
	if rec := call(t, h, "POST", path, `{"version":"1.0.1","password":"`+password+`"}`, nil, bearer...); rec.Code != http.StatusForbidden {
		t.Errorf("the administration token: %d %s", rec.Code, rec.Body)
	}
	var made struct{ Secret string }
	rec := call(t, h, "POST", "/tokens", `{"name":"ci","role":"admin"}`, admin)
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil || made.Secret == "" {
		t.Fatalf("token: %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, h, "POST", path, `{"version":"1.0.1","password":"`+password+`"}`, nil, "Authorization", "Bearer "+made.Secret); rec.Code != http.StatusForbidden {
		t.Errorf("a token: %d %s", rec.Code, rec.Body)
	}
	if f.installed != "" {
		t.Fatal("a token installed an update")
	}

	// What cannot begin does not spend the code.
	f.err = instance.Errorf(instance.CodeBusy, "a backup is in progress")
	if rec := call(t, h, "POST", path, `{"version":"1.0.1","password":"`+password+`"}`, admin); rec.Code != http.StatusConflict || f.installed != "" {
		t.Errorf("busy: %d %s", rec.Code, rec.Body)
	}
	f.err = nil
	rec = call(t, h, "POST", path, `{"version":"1.0.1","password":"`+password+`"}`, admin)
	if rec.Code != http.StatusAccepted || f.installed != "1.0.1" || !strings.Contains(rec.Body.String(), `"phase":"failed"`) || !strings.Contains(rec.Body.String(), "10.1.2.3") {
		t.Errorf("install: %d %s", rec.Code, rec.Body)
	}
	if e := latest(t, keeper); e.Action != "installUpdate" || e.Target != "1.0.1" || e.Actor.Name != "camille" || e.Result != store.AuditDone {
		t.Errorf("entry = %+v", e)
	}
	all, _ := json.Marshal(audit(t, keeper))
	if strings.Contains(string(all), password) || strings.Contains(string(all), "hunter2") {
		t.Errorf("the log holds a password: %s", all)
	}
}

func TestNothingChangesDuringAnUpdate(t *testing.T) {
	f := &fakeService{updating: true}
	h, keeper := newRemote(t, f)
	admin := as(t, h, keeper, "camille", access.Admin)
	before := len(audit(t, keeper))
	for key, body := range map[string]string{
		"POST /instances/web/stop": "",
		"PATCH /settings":          `{"check_updates":false}`,
		"POST /updates/install":    `{"version":"1.0.1","password":"` + password + `"}`,
		"PUT /session/password":    `{"current":"` + password + `","next":"another long enough one"}`,
	} {
		method, path, _ := strings.Cut(key, " ")
		if rec := call(t, h, method, path, body, admin); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"busy":"update"`) {
			t.Errorf("%s: %d %s", key, rec.Code, rec.Body)
		}
	}
	if f.acted != nil || f.changed != nil || f.installed != "" || len(audit(t, keeper)) != before {
		t.Errorf("the service was reached: %+v", f)
	}
	for _, key := range []string{"GET /updates", "GET /instances", "POST /instances/web/stop?dry_run=true"} {
		method, path, _ := strings.Cut(key, " ")
		if rec := call(t, h, method, path, "", admin); rec.Code != http.StatusOK {
			t.Errorf("%s: %d %s", key, rec.Code, rec.Body)
		}
	}
	if rec := call(t, h, "DELETE", "/session", "", admin); rec.Code != http.StatusNoContent {
		t.Errorf("log out: %d %s", rec.Code, rec.Body)
	}
}

// What apt says may name the machines of the network.
func TestOnlyAdministratorsReadWhatTheNodeSays(t *testing.T) {
	f := &fakeService{}
	h, keeper := newRemote(t, f)
	f.updates, _ = f.InstallUpdate(t.Context(), "1.0.1")
	for role, want := range map[access.Role]bool{access.Admin: true, access.Operator: false, access.Viewer: false} {
		rec := call(t, h, "GET", "/updates", "", as(t, h, keeper, string(role), role))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"cause":"download"`) || strings.Contains(rec.Body.String(), "10.1.2.3") != want {
			t.Errorf("%s: %d %s", role, rec.Code, rec.Body)
		}
	}
}
