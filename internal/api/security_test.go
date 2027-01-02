package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/nodeguard"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func TestSecurity(t *testing.T) {
	f := &fakeService{security: core.Security{
		State:     nodeguard.State{Firewall: nodeguard.Firewall{Manager: "ufw", V4: nodeguard.Closed}},
		CheckedAt: someTime, Public: []string{"203.0.113.7"},
		Ports: []core.ExposedPort{{Port: nodeguard.Port{Protocol: "tcp", Port: 5432, Program: "postgres", Zone: nodeguard.Internet}, Database: "PostgreSQL"}},
		Points: []core.SecurityPoint{{
			ID: "0a1b2c3d", Kind: core.DatabaseExposed, Severity: core.High, Program: "postgres", Zone: nodeguard.Internet,
			Accepted: &core.Acceptance{Reason: "a client", By: access.Actor{Kind: access.Account, Name: "camille"}, At: someTime},
		}},
	}}
	rec := do(t, newAPI(t, f), "GET", "/security", "")
	for _, want := range []string{
		`"firewall":{"ipv4":"closed","manager":"ufw"}`, `"public_addresses":["203.0.113.7"]`, `"database":"PostgreSQL"`, `"addresses":[]`,
		`"zone":"internet"`, `"kind":"database_exposed"`, `"severity":"high"`, `"reason":"a client"`, `"current":false`, `"vms":[]`, `"networks":[]`,
	} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("no %s in %s", want, rec.Body)
		}
	}
}

func TestAcceptRiskNeedsAPerson(t *testing.T) {
	f := &fakeService{}
	h, keeper := newRemote(t, f)
	admin := as(t, h, keeper, "camille", access.Admin)
	const path = "/security/points/0a1b2c3d/acceptance"
	var made struct{ Secret string }
	rec := call(t, h, "POST", "/tokens", `{"name":"ci","role":"admin"}`, admin)
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil || made.Secret == "" {
		t.Fatalf("token: %d %s", rec.Code, rec.Body)
	}
	bearer := []string{"Authorization", "Bearer " + made.Secret}
	if rec := call(t, h, "GET", "/security", "", nil, bearer...); rec.Code != http.StatusOK {
		t.Errorf("a token may look: %d %s", rec.Code, rec.Body)
	}
	for _, method := range []string{"PUT", "DELETE"} {
		if rec := call(t, h, method, path, `{"reason":"x"}`, nil, bearer...); rec.Code != http.StatusForbidden {
			t.Errorf("%s with a token: %d %s", method, rec.Code, rec.Body)
		}
	}
	if rec := call(t, h, "PUT", path, `{"why":"x"}`, admin); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown field: %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, h, "PUT", path, `{"reason":"my network"}`, admin); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"reason":"my network"`) {
		t.Errorf("accept: %d %s", rec.Code, rec.Body)
	}
	if e := latest(t, keeper); e.Action != "acceptRisk" || e.Target != "node_unfiltered" || e.Actor.Name != "camille" || e.Result != store.AuditDone {
		t.Errorf("the audit log has %+v", e)
	}
	if rec := call(t, h, "DELETE", path, "", admin); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "accepted") {
		t.Errorf("reopen: %d %s", rec.Code, rec.Body)
	}
}

// What is open would tell where to attack.
func TestOnlyAdministratorsReadThePointsOfAnAlert(t *testing.T) {
	alert := core.Alert{ID: "s1", Since: someTime, AlertData: core.AlertData{Kind: core.SecurityAlert, Points: "database_exposed db"}}
	h, keeper := newRemote(t, &fakeService{alerts: []core.Alert{alert}})
	for _, role := range access.Roles {
		body := call(t, h, "GET", "/alerts", "", as(t, h, keeper, string(role), role)).Body.String()
		if !strings.Contains(body, `"kind":"security"`) || strings.Contains(body, "database_exposed") != (role == access.Admin) {
			t.Errorf("as %s: %s", role, body)
		}
	}
	agent, _ := anAgent(t, h, keeper, access.Admin, "")
	if body := call(t, h, "GET", "/alerts", "", nil, agent...).Body.String(); !strings.Contains(body, `"kind":"security"`) || strings.Contains(body, "database_exposed") {
		t.Errorf("as an agent: %s", body)
	}
}
