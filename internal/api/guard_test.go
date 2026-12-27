package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/accounts"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const password = "correct horse battery"

// as returns the cookies of a new account with this role.
func as(t *testing.T, h http.Handler, keeper *accounts.Keeper, name string, role access.Role) []*http.Cookie {
	t.Helper()
	i, _, err := keeper.Create(t.Context(), name, role, false)
	if err != nil {
		t.Fatal(err)
	}
	rec := call(t, h, "PUT", "/invitation", `{"token":"`+i.Token+`","password":"`+password+`"}`, nil)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"role":"`+string(role)+`"`) {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body)
	}
	return rec.Result().Cookies() //nolint:bodyclose // a recorder
}

func audit(t *testing.T, keeper *accounts.Keeper) []store.AuditEntry {
	t.Helper()
	page, err := keeper.Audit(t.Context(), store.AuditFilter{Limit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	return page.Items
}

// latest returns the last entry of the audit log.
func latest(t *testing.T, keeper *accounts.Keeper) store.AuditEntry {
	t.Helper()
	items := audit(t, keeper)
	if len(items) == 0 {
		t.Fatal("the audit log is empty")
	}
	return items[0]
}

func TestRulesCoverTheContract(t *testing.T) {
	data, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]yaml.Node `yaml:"paths"`
	}
	if err := yaml.Unmarshal(data, &spec); err != nil {
		t.Fatal(err)
	}
	seen := 0
	for path, methods := range spec.Paths {
		for method, node := range methods {
			if method == "parameters" {
				continue
			}
			var operation struct {
				ID       string `yaml:"operationId"`
				Security *[]any `yaml:"security"`
			}
			if err := node.Decode(&operation); err != nil {
				t.Fatal(err)
			}
			seen++
			key := strings.ToUpper(method) + " " + path
			r, ok := rules[key]
			if !ok || r.operation != operation.ID {
				t.Errorf("%s is %q in the contract and %q in the rules", key, operation.ID, r.operation)
			}
			if r.public != (operation.Security != nil) {
				t.Errorf("%s: public %t, not what the contract says", key, r.public)
			}
			if !r.public && !r.needs.Valid() {
				t.Errorf("%s needs no role", key)
			}
			if method != "get" && !r.logged && !strings.HasSuffix(key, "/check") && operation.ID != "outlineRepository" && operation.ID != "knock" {
				t.Errorf("%s may change something and is not logged", key)
			}
		}
	}
	if seen != len(rules) {
		t.Errorf("%d requests in the contract, %d rules", seen, len(rules))
	}
}

var parameter = regexp.MustCompile(`\{\w+\}`)

// The fourth acceptance criterion of v1: a read-only account changes nothing,
// and each of its attempts is in the audit log.
func TestEveryRequestRespectsTheRoles(t *testing.T) {
	f := &fakeService{}
	h, keeper := newRemote(t, f)
	cookies := map[access.Role][]*http.Cookie{}
	for _, role := range access.Roles {
		cookies[role] = as(t, h, keeper, string(role), role)
	}
	for key, r := range rules {
		method, path, _ := strings.Cut(key, " ")
		path = parameter.ReplaceAllString(path, "thing")
		if r.public || r.operation == "streamEvents" || r.operation == "closeSession" {
			continue
		}
		if rec := call(t, h, method, path, "", nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s without an account: %d %s", key, rec.Code, rec.Body)
		}
		for _, role := range access.Roles {
			if role.Allows(r.needs) {
				continue // the other tests see to it
			}
			for _, query := range []string{"", "?dry_run=true"} {
				before := len(audit(t, keeper))
				rec := call(t, h, method, path+query, "", cookies[role])
				if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"code":"forbidden"`) {
					t.Errorf("%s as %s: %d %s", key, role, rec.Code, rec.Body)
				}
				e := latest(t, keeper)
				if len(audit(t, keeper)) != before+1 || e.Action != r.operation || e.Actor.Name != string(role) || e.Result != store.AuditRefused {
					t.Errorf("%s as %s left %+v", key, role, e)
				}
				if strings.Contains(path, "thing") && e.Target != "thing" && e.Target != "thing/thing" {
					t.Errorf("%s: target %q", key, e.Target)
				}
			}
		}
	}
	if f.created != nil || f.acted != nil || f.entry != nil || f.scale != nil || f.changed != nil || f.planned {
		t.Errorf("the service was reached: %+v", f)
	}
}

func TestOperatorsOperate(t *testing.T) {
	f := &fakeService{}
	h, keeper := newRemote(t, f)
	cookies := as(t, h, keeper, "dora", access.Operator)
	if rec := call(t, h, "POST", "/instances/web/stop", "", cookies); rec.Code != http.StatusAccepted || f.acted == nil {
		t.Errorf("stop: %d %s", rec.Code, rec.Body)
	}
	e := latest(t, keeper)
	if e.Action != "stopInstance" || e.Target != "web" || e.Operation != "op1" || e.Actor.Name != "dora" || e.Origin.Via != access.Web || e.Origin.Address != "192.0.2.1" {
		t.Errorf("entry = %+v", e)
	}
	before := len(audit(t, keeper))
	call(t, h, "POST", "/instances/web/stop?dry_run=true", "", cookies)
	call(t, h, "GET", "/instances", "", cookies)
	if n := len(audit(t, keeper)); n != before {
		t.Errorf("%d entries for what changed nothing", n-before)
	}
}

func TestAuditHoldsWhatMattersAndNoSecret(t *testing.T) {
	h, keeper := newRemote(t, &fakeService{})
	bearer := []string{"Authorization", "Bearer good", "User-Agent", AgentPrefix + "1"}
	call(t, h, "POST", "/instances", `{"name":"db","type":"ctr","image":"postgres","env":{"P":"hunter2"},"password":"hunter2"}`, nil, bearer...)
	if e := latest(t, keeper); e.Target != "db" || e.Details["image"] != "postgres" || e.Origin.Via != access.CLI || e.Actor.Kind != access.AdminToken {
		t.Errorf("entry = %+v", e)
	}
	call(t, h, "PATCH", "/settings", `{"interface":{"host":"b.example","certificate":{"chain":"c","key":"hunter2"}}}`, nil, bearer...)
	if e := latest(t, keeper); e.Details["interface"] != `{"certificate":"changed","host":"b.example"}` {
		t.Errorf("the certificate of the interface: %+v", e)
	}
	call(t, h, "PATCH", "/entrypoints/in", `{"host":"a.example","certificate":{"chain":"c","key":"hunter2"}}`, nil, bearer...)
	if e := latest(t, keeper); e.Details["host"] != "a.example" || e.Details["certificate"] != "changed" {
		t.Errorf("entry = %+v", e)
	}
	call(t, h, "PUT", "/instances/web/scaling", `{"replicas":3}`, nil, bearer...)
	if e := latest(t, keeper); e.Details["replicas"] != "3" {
		t.Errorf("entry = %+v", e)
	}
	as(t, h, keeper, "dora", access.Viewer)
	call(t, h, "POST", "/session", `{"account":"dora","password":"hunter2"}`, nil)
	if e := latest(t, keeper); e.Result != store.AuditRefused || e.Target != "dora" || e.Actor.Kind != access.Anonymous || e.Action != "openSession" {
		t.Errorf("entry = %+v", e)
	}
	call(t, h, "POST", "/session", `{"account":"hunter2","password":"dora"}`, nil) // the wrong field
	call(t, h, "POST", "/session", `{"token":"hunter2"}`, nil)
	call(t, h, "POST", "/session", `{"token":"hunter2",}`, nil)
	call(t, h, "POST", "/tokens", `{"name":"ci","role":"viewer"}`, nil, bearer...)
	all, _ := json.Marshal(audit(t, keeper))
	if strings.Contains(string(all), "hunter2") || strings.Contains(string(all), "vf_") {
		t.Errorf("the log holds a secret: %s", all)
	}
}

func TestBlockedLoginsDoNotFillTheLog(t *testing.T) {
	h, keeper := newRemote(t, &fakeService{})
	for range 20 {
		call(t, h, "POST", "/session", `{"account":"x","password":"y"}`, nil)
	}
	items := audit(t, keeper)
	if len(items) != 5 || items[0].Details["blocked"] == "" || items[1].Details["blocked"] != "" {
		t.Errorf("entries = %+v", items)
	}
	if rec := call(t, h, "POST", "/session", `{"account":"x","password":"y"}`, nil); rec.Code != http.StatusTooManyRequests {
		t.Errorf("blocked: %d", rec.Code)
	}
	if rec := call(t, h, "POST", "/session", `{"token":"good"}`, nil); rec.Code != http.StatusCreated {
		t.Errorf("the administration token: %d", rec.Code)
	}
}

// Anyone reaches the public requests: they must not fill the disk.
func TestStrangersDoNotFillTheLog(t *testing.T) {
	h, keeper := newRemote(t, &fakeService{})
	as(t, h, keeper, "camille", access.Admin)
	before := len(audit(t, keeper))
	for _, r := range [][3]string{
		{"POST", "/session", `{`},
		{"POST", "/setup", `{"code":"x","name":"eve","password":"` + password + `"}`},
		{"POST", "/invitation", `{"unknown":1}`},
		{"PUT", "/invitation", ``},
	} {
		if rec := call(t, h, r[0], r[1], r[2], nil); rec.Code < http.StatusBadRequest {
			t.Errorf("%s %s: %d", r[0], r[1], rec.Code)
		}
	}
	if got := len(audit(t, keeper)); got != before {
		t.Errorf("%d entries, there were %d", got, before)
	}
	call(t, h, "POST", "/session", `{"account":"camille","password":"wrong"}`, nil)
	if got := latest(t, keeper); got.Action != "openSession" || got.Result != store.AuditRefused {
		t.Errorf("a wrong password must be logged: %+v", got)
	}
}

// A token that leaks must not become an account, nor a token that lasts longer.
func TestTokensDoNotAdmitAnyone(t *testing.T) {
	h, keeper := newRemote(t, &fakeService{})
	admin := as(t, h, keeper, "camille", access.Admin)
	rec := call(t, h, "POST", "/tokens", `{"name":"ci","role":"admin","days":1}`, admin)
	var made struct{ Secret string }
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil {
		t.Fatal(err)
	}
	for key, r := range rules {
		if !r.noTokens {
			continue
		}
		method, path, _ := strings.Cut(key, " ")
		path = strings.Replace(path, "{name}", "camille", 1)
		rec := call(t, h, method, path, `{"name":"x","role":"admin"}`, nil, "Authorization", "Bearer "+made.Secret)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s: %d %s", key, rec.Code, rec.Body)
		}
		if got := latest(t, keeper); got.Action != r.operation || got.Result != store.AuditRefused {
			t.Errorf("%s: logged %+v", key, got)
		}
	}
	// Nor can it fill the log with logouts.
	before := len(audit(t, keeper))
	call(t, h, "DELETE", "/session", "", nil, "Authorization", "Bearer "+made.Secret)
	if got := len(audit(t, keeper)); got != before {
		t.Errorf("%d entries, there were %d", got, before)
	}
	// What is not a WebSocket opens no console.
	call(t, h, "GET", "/instances/web/console", "", admin)
	if got := latest(t, keeper); got.Action != "openConsole" || got.Result != store.AuditFailed {
		t.Errorf("a console that did not open: %+v", got)
	}
}

// Whoever lost their phone may still have a session in this browser.
func TestInvitationAcceptedWithASession(t *testing.T) {
	h, keeper := newRemote(t, &fakeService{})
	cookies := as(t, h, keeper, "camille", access.Admin)
	i, _, err := keeper.InviteAgain(t.Context(), "camille", false)
	if err != nil {
		t.Fatal(err)
	}
	rec := call(t, h, "PUT", "/invitation", `{"token":"`+i.Token+`","password":"a much better one"}`, cookies)
	if rec.Code != http.StatusCreated {
		t.Errorf("accept: %d %s", rec.Code, rec.Body)
	}
}

func TestAPITokens(t *testing.T) {
	h, keeper := newRemote(t, &fakeService{})
	admin := as(t, h, keeper, "camille", access.Admin)
	rec := call(t, h, "POST", "/tokens", `{"name":"ci","role":"operator","days":0}`, admin)
	var made struct{ Secret string }
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil || rec.Code != http.StatusCreated || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	bearer := []string{"Authorization", "Bearer " + made.Secret}
	if rec := call(t, h, "GET", "/session", "", nil, bearer...); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"name":"ci"`) || strings.Contains(rec.Body.String(), "expires_at") {
		t.Errorf("session: %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, h, "POST", "/instances/web/stop", "", nil, bearer...); rec.Code != http.StatusAccepted {
		t.Errorf("stop: %d", rec.Code)
	}
	if e := latest(t, keeper); e.Actor.Kind != access.Token || e.Actor.Name != "ci" || e.Origin.Via != access.API {
		t.Errorf("entry = %+v", e)
	}
	// It is not a person: it cannot change the password of its owner, nor open a session.
	if rec := call(t, h, "PUT", "/session/password", `{"current":"`+password+`","new":"another password"}`, nil, bearer...); rec.Code != http.StatusForbidden {
		t.Errorf("password: %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, h, "POST", "/session", `{"token":"`+made.Secret+`"}`, nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("a session with an API token: %d", rec.Code)
	}
	if rec := call(t, h, "GET", "/tokens", "", admin); strings.Contains(rec.Body.String(), made.Secret) || !strings.Contains(rec.Body.String(), "last_used_at") {
		t.Errorf("list: %s", rec.Body)
	}
	ended := listen(t, h, nil, bearer...)
	if rec := call(t, h, "DELETE", "/tokens/ci", "", admin); rec.Code != http.StatusNoContent {
		t.Errorf("revoke: %d", rec.Code)
	}
	ended()
	if rec := call(t, h, "GET", "/node", "", admin, bearer...); rec.Code != http.StatusUnauthorized { // the cookie does not stand in for it
		t.Errorf("a revoked token: %d", rec.Code)
	}
}

// listen opens an event stream and returns what checks that it has ended.
func listen(t *testing.T, h http.Handler, cookies []*http.Cookie, headers ...string) func() {
	t.Helper()
	ended := make(chan struct{})
	go func() { call(t, h, "GET", "/events", "", cookies, headers...); close(ended) }()
	select {
	case <-ended:
		t.Error("the stream ended too early")
	case <-time.After(50 * time.Millisecond):
	}
	return func() {
		t.Helper()
		select {
		case <-ended:
		case <-time.After(5 * time.Second):
			t.Error("the stream outlived the rights")
		}
	}
}

func TestLosingRightsEndsTheStreams(t *testing.T) {
	h, keeper := newRemote(t, &fakeService{})
	admin := as(t, h, keeper, "camille", access.Admin)
	dora := as(t, h, keeper, "dora", access.Operator)

	ended := listen(t, h, dora)
	if rec := call(t, h, "PATCH", "/accounts/dora", `{"role":"viewer"}`, admin); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"viewer"`) {
		t.Errorf("change: %d %s", rec.Code, rec.Body)
	}
	ended()
	if e := latest(t, keeper); e.Details["from"] != "operator" || e.Details["role"] != "viewer" || e.Target != "dora" {
		t.Errorf("entry = %+v", e)
	}
	// The session stays, with the new role.
	if rec := call(t, h, "GET", "/session", "", dora); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"role":"viewer"`) {
		t.Errorf("session: %d %s", rec.Code, rec.Body)
	}

	// A new password closes the other sessions, not this one.
	second := call(t, h, "POST", "/session", `{"account":"dora","password":"`+password+`"}`, nil).Result().Cookies() //nolint:bodyclose // a recorder
	if rec := call(t, h, "PUT", "/session/password", `{"current":"`+password+`","new":"another good password"}`, dora); rec.Code != http.StatusNoContent {
		t.Errorf("password: %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, h, "GET", "/session", "", dora); rec.Code != 200 {
		t.Errorf("this session: %d", rec.Code)
	}
	if rec := call(t, h, "GET", "/session", "", second); rec.Code != 401 {
		t.Errorf("the other session: %d", rec.Code)
	}

	ended = listen(t, h, dora)
	if rec := call(t, h, "DELETE", "/accounts/dora", "", admin); rec.Code != http.StatusNoContent {
		t.Errorf("remove: %d %s", rec.Code, rec.Body)
	}
	ended()
	if rec := call(t, h, "GET", "/node", "", dora); rec.Code != 401 {
		t.Errorf("a removed account: %d", rec.Code)
	}
}

func TestSetUpFromTheWeb(t *testing.T) {
	h, keeper := newRemote(t, &fakeService{})
	if rec := call(t, h, "GET", "/access", "", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"setup":true`) {
		t.Errorf("access: %d %s", rec.Code, rec.Body)
	}
	body := `{"code":"` + keeper.SetupCode() + `","name":"camille","password":"` + password + `"}`
	rec := call(t, h, "POST", "/setup", body, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body)
	}
	cookies := rec.Result().Cookies() //nolint:bodyclose // a recorder
	if e := latest(t, keeper); e.Action != "setUp" || e.Actor.Name != "camille" || e.Result != store.AuditDone {
		t.Errorf("entry = %+v", e)
	}
	if rec := call(t, h, "GET", "/accounts", "", cookies); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"state":"active"`) {
		t.Errorf("accounts: %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, h, "GET", "/access", "", nil); !strings.Contains(rec.Body.String(), `"setup":false`) {
		t.Errorf("access: %s", rec.Body)
	}
	if rec := call(t, h, "POST", "/setup", body, nil); rec.Code != http.StatusForbidden {
		t.Errorf("a second setup: %d", rec.Code)
	}
}

func TestViewersHaveNoConsole(t *testing.T) {
	h, keeper := newRemote(t, &fakeService{consoles: true})
	if rec := call(t, h, "GET", "/instances/web", "", as(t, h, keeper, "dora", access.Operator)); !strings.Contains(rec.Body.String(), `"consoles":["shell"]`) {
		t.Errorf("operator: %s", rec.Body)
	}
	if rec := call(t, h, "GET", "/instances/web", "", as(t, h, keeper, "eve", access.Viewer)); strings.Contains(rec.Body.String(), "consoles") {
		t.Errorf("viewer: %s", rec.Body)
	}
}

func TestAuditList(t *testing.T) {
	h, keeper := newRemote(t, &fakeService{})
	admin := as(t, h, keeper, "camille", access.Admin)
	for range 3 {
		call(t, h, "POST", "/instances/web/stop", "", admin)
	}
	rec := call(t, h, "GET", "/audit?limit=2&action=stopInstance", "", admin)
	var page struct {
		Items []struct{ ID int64 }
		Next  int64
		Total int
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || len(page.Items) != 2 || page.Next != page.Items[1].ID || page.Total != 3 {
		t.Errorf("page: %s", rec.Body)
	}
	for _, query := range []string{"limit=0", "limit=201", "result=x", "actor_kind=x"} {
		if rec := call(t, h, "GET", "/audit?"+query, "", admin); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", query, rec.Code)
		}
	}
}

// Without Protect or Local, nobody has any right.
func TestNoActorNoRight(t *testing.T) {
	keeper, sessions := newKeeper(t)
	h := New(&fakeService{}, keeper, sessions, slog.New(slog.DiscardHandler))
	if rec := do(t, h, "GET", "/node", ""); rec.Code != http.StatusInternalServerError {
		t.Errorf("no actor: %d", rec.Code)
	}
	ctx := access.With(context.Background(), access.Actor{Kind: access.Account})
	if a, _ := access.Of(ctx); a.Role.Allows(access.Viewer) {
		t.Error("an actor without a role may read")
	}
}

func TestOnlyAdministratorsAcceptALargerVM(t *testing.T) {
	h, keeper := newRemote(t, &fakeService{})
	for role, code := range map[access.Role]int{access.Operator: 403, access.Admin: 202} {
		cookies := as(t, h, keeper, "a"+string(role), role)
		if rec := call(t, h, "POST", "/apps/web/deploy", `{"accept":true}`, cookies); rec.Code != code {
			t.Errorf("%s = %d %s", role, rec.Code, rec.Body)
		}
	}
}
