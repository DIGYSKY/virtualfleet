package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/accounts"
	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func (f *fakeService) SecretValues(context.Context) ([]string, error) { return f.secrets, f.err }

func (f *fakeService) ApprovalsChanged() { f.approvals++ }

// closedToAgents holds what an agent never does, whatever anyone accepts. What is new must
// be there or in forAgents, unless a viewer reads it.
var closedToAgents = strings.Fields(`
	getSetupCode setUp readInvitation acceptInvitation openSession closeSession changePassword prepareTotp enableTotp disableTotp
	listAccounts createAccount changeAccount deleteAccount inviteAgain listTokens createToken deleteToken listAudit acceptApproval refuseApproval
	openConsole downloadBackupExport listBackupFiles readBackupFiles downloadBackupFile addBackupDestination deleteBackupDestination scanBackupDestination
	takeBackupKey downloadState backUpState listChannels setChannel deleteChannel testChannel setForge deleteForge setDNSAccess deleteDNSAccess
	registerGithubApp finishGithubApp getHook knock createSecret changeSecret deleteSecret readSecret relaunchSecret getPreviewsPassword setPreviewsPassword
	getAppAccess createBridge deleteBridge keepBridge undoBridge setRegistry deleteRegistry hideAlert showAlert changeSettings checkUpdates installUpdate
	getSharing changeSharing draftReport sendReport getSecurity acceptRisk reopenRisk
	getFirewall checkFirewall changeFirewall keepFirewall undoFirewall translateFirewall getFirewallLog
	listDatabaseUsers createDatabaseUser changeDatabaseUser deleteDatabaseUser renewDatabasePassword createDatabaseRole changeDatabaseRole deleteDatabaseRole`)

func TestEveryRequestIsDecidedForAgents(t *testing.T) {
	data, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	type parameter struct {
		Ref  string `yaml:"$ref"`
		Name string `yaml:"name"`
	}
	var spec struct {
		Paths map[string]map[string]yaml.Node `yaml:"paths"`
	}
	if err := yaml.Unmarshal(data, &spec); err != nil {
		t.Fatal(err)
	}
	dry := map[string]bool{}
	for _, methods := range spec.Paths {
		for method, node := range methods {
			var operation struct {
				ID         string      `yaml:"operationId"`
				Parameters []parameter `yaml:"parameters"`
			}
			if method == "parameters" {
				continue
			}
			if err := node.Decode(&operation); err != nil {
				t.Fatal(err)
			}
			dry[operation.ID] = slices.ContainsFunc(operation.Parameters, func(p parameter) bool {
				return p.Name == "dry_run" || strings.HasSuffix(p.Ref, "/DryRun")
			})
		}
	}
	known := map[string]bool{}
	for key, r := range rules {
		known[r.operation] = true
		given, open := r.forAgent()
		if closed := slices.Contains(closedToAgents, r.operation); closed == open {
			t.Errorf("%s (%s): open to the agents %t, and closed %t", r.operation, key, open, closed)
		}
		if given.asks && (given.does == "") != dry[r.operation] {
			t.Errorf("%s: it has a dry run %t, and says %q", r.operation, dry[r.operation], given.does)
		}
		if given.deploys && given.does == "" {
			t.Errorf("%s says nothing of what it does", r.operation)
		}
		if !strings.HasPrefix(key, "GET ") && open && !given.asks && !given.deploys && r.logged && r.needs == access.Admin {
			t.Errorf("%s changes something as an administrator, and nobody is asked", r.operation)
		}
	}
	for operation := range forAgents {
		if !known[operation] {
			t.Errorf("%s does not exist", operation)
		}
	}
}

// anAgent returns the headers of the token of an agent, and the cookies of an administrator.
func anAgent(t *testing.T, h http.Handler, keeper *accounts.Keeper, role access.Role, more string) ([]string, []*http.Cookie) {
	t.Helper()
	admin := as(t, h, keeper, "camille", access.Admin)
	rec := call(t, h, "POST", "/tokens", `{"name":"claude","role":"`+string(role)+`","agent":true`+more+`}`, admin)
	var made struct{ Secret string }
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("token: %d %s", rec.Code, rec.Body)
	}
	return []string{"Authorization", "Bearer " + made.Secret}, admin
}

// asked returns the approval that an answer names.
func asked(t *testing.T, code int, body []byte) string {
	t.Helper()
	var out apiv1.Error
	if err := json.Unmarshal(body, &out); err != nil || code != http.StatusForbidden || out.Code != apiv1.ApprovalRequired || out.Details["approval"] == "" {
		t.Fatalf("no approval was asked for: %d %s", code, body)
	}
	return out.Details["approval"]
}

func approvalOf(t *testing.T, body []byte) apiv1.Approval {
	t.Helper()
	var out apiv1.Approval
	if err := json.Unmarshal(body, &out); err != nil || out.Id == "" {
		t.Fatalf("not an approval: %s", body)
	}
	return out
}

func TestAgentsNeverReachWhatIsClosed(t *testing.T) {
	f := &fakeService{}
	h, keeper := newRemote(t, f)
	bearer, _ := anAgent(t, h, keeper, access.Admin, "")
	for key, r := range rules {
		if !slices.Contains(closedToAgents, r.operation) {
			continue
		}
		method, path, _ := strings.Cut(key, " ")
		path = parameter.ReplaceAllString(path, "thing")
		for _, query := range []string{"", "?dry_run=true"} {
			rec := call(t, h, method, path+query, `{}`, nil, bearer...)
			if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"code":"forbidden"`) {
				t.Errorf("%s: %d %s", key, rec.Code, rec.Body)
			}
			if e := latest(t, keeper); e.Action != r.operation || e.Result != store.AuditRefused || e.Actor.Kind != access.Agent || e.Actor.Name != "claude" {
				t.Errorf("%s left %+v", key, e)
			}
		}
	}
	if list, err := keeper.Approvals(t.Context(), ""); err != nil || len(list) != 0 {
		t.Errorf("approvals: %+v %v", list, err)
	}
}

func TestAgentsOperateAlone(t *testing.T) {
	f := &fakeService{}
	h, keeper := newRemote(t, f)
	bearer, _ := anAgent(t, h, keeper, access.Operator, "")
	if rec := call(t, h, "POST", "/instances/web/restart", "", nil, bearer...); rec.Code != http.StatusAccepted || f.acted == nil {
		t.Errorf("restart: %d %s", rec.Code, rec.Body)
	}
	if e := latest(t, keeper); e.Actor.Kind != access.Agent || e.Actor.Name != "claude" || e.Action != "restartInstance" {
		t.Errorf("entry = %+v", e)
	}
	if rec := call(t, h, "POST", "/apps/web/deploy", "", nil, bearer...); rec.Code != http.StatusAccepted {
		t.Errorf("deploy: %d %s", rec.Code, rec.Body)
	}
	// Its role stays its limit: it does not even ask.
	if rec := call(t, h, "DELETE", "/instances/web", "", nil, bearer...); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"code":"forbidden"`) {
		t.Errorf("delete: %d %s", rec.Code, rec.Body)
	}
}

func TestAgentsThatAskToDeploy(t *testing.T) {
	f := &fakeService{}
	h, keeper := newRemote(t, f)
	bearer, admin := anAgent(t, h, keeper, access.Operator, `,"ask_to_deploy":true`)
	rec := call(t, h, "POST", "/apps/web/deploy", `{"commit":"abc"}`, nil, bearer...)
	id := asked(t, rec.Code, rec.Body.Bytes())
	a := approvalOf(t, call(t, h, "GET", "/approvals/"+id, "", admin).Body.Bytes())
	if a.Plan.Actions[0] != "deploy the app web, at the commit abc" || a.Agent != "claude" || a.Target != "web" || a.Body["commit"] != "abc" {
		t.Errorf("approval = %+v", a)
	}
	a = approvalOf(t, call(t, h, "POST", "/approvals/"+id+"/accept", "", admin).Body.Bytes())
	if a.Status != apiv1.ApprovalDone {
		t.Errorf("accepted: %+v", a)
	}
	if rec := call(t, h, "POST", "/instances/web/stop", "", nil, bearer...); rec.Code != http.StatusAccepted {
		t.Errorf("stop: %d", rec.Code)
	}
}

func TestAgentsThatAskToOperate(t *testing.T) {
	f := &fakeService{}
	h, keeper := newRemote(t, f)
	bearer, admin := anAgent(t, h, keeper, access.Operator, `,"ask_to_operate":true`)
	var who apiv1.Session
	if err := json.Unmarshal(call(t, h, "GET", "/session", "", nil, bearer...).Body.Bytes(), &who); err != nil || who.Agent == nil || who.Agent.AskToDeploy || !who.Agent.AskToOperate {
		t.Errorf("session: %+v %v", who.Agent, err)
	}
	rec := call(t, h, "POST", "/instances/web/stop", "", nil, bearer...)
	id := asked(t, rec.Code, rec.Body.Bytes())
	if f.acted != nil {
		t.Fatalf("it was stopped: %+v", f.acted)
	}
	if a := approvalOf(t, call(t, h, "POST", "/approvals/"+id+"/accept", "", admin).Body.Bytes()); a.Status != apiv1.ApprovalDone || f.acted == nil {
		t.Errorf("accepted: %+v, did %+v", a, f.acted)
	}
	for method, path := range map[string]string{"PUT": "/entrypoints/site/instances/web/paused", "POST": "/apps/web/releases/3/cancel"} {
		rec := call(t, h, method, path, "", nil, bearer...)
		a := approvalOf(t, call(t, h, "GET", "/approvals/"+asked(t, rec.Code, rec.Body.Bytes()), "", admin).Body.Bytes())
		if len(a.Plan.Actions) != 1 || strings.Contains(a.Plan.Actions[0], "{") {
			t.Errorf("%s: %+v", path, a.Plan)
		}
	}
	if rec := call(t, h, "POST", "/apps/web/deploy", "", nil, bearer...); rec.Code != http.StatusAccepted {
		t.Errorf("deploy: %d %s", rec.Code, rec.Body)
	}
}

func TestAnApprovalIsDoneOnce(t *testing.T) {
	f := &fakeService{}
	h, keeper := newRemote(t, f)
	bearer, admin := anAgent(t, h, keeper, access.Admin, "")
	rec := call(t, h, "DELETE", "/instances/web?keep_volumes=true", "", nil, bearer...)
	id := asked(t, rec.Code, rec.Body.Bytes())
	if f.acted != nil || f.approvals != 1 {
		t.Fatalf("something was done: %+v, told %d times", f.acted, f.approvals)
	}
	if e := latest(t, keeper); e.Action != askOperation || e.Details["request"] != "deleteInstance" || e.Details["approval"] != id || e.Target != "web" || e.Result != store.AuditDone {
		t.Errorf("entry = %+v", e)
	}
	// The same request is the same approval, and only a person accepts it.
	before := len(audit(t, keeper))
	rec = call(t, h, "DELETE", "/instances/web?keep_volumes=true", "", nil, bearer...)
	if again := asked(t, rec.Code, rec.Body.Bytes()); again != id || len(audit(t, keeper)) != before {
		t.Errorf("asked again: %s, not %s", again, id)
	}
	plain := call(t, h, "POST", "/tokens", `{"name":"ci","role":"admin"}`, admin)
	var ci struct{ Secret string }
	_ = json.Unmarshal(plain.Body.Bytes(), &ci)
	for _, headers := range [][]string{bearer, {"Authorization", "Bearer " + ci.Secret}} {
		if rec := call(t, h, "POST", "/approvals/"+id+"/accept", "", nil, headers...); rec.Code != http.StatusForbidden {
			t.Errorf("a token accepts: %d %s", rec.Code, rec.Body)
		}
	}
	for _, role := range []access.Role{access.Viewer, access.Operator} {
		cookies := as(t, h, keeper, "a"+string(role), role)
		for _, path := range []string{"/approvals", "/approvals/" + id} {
			if rec := call(t, h, "GET", path, "", cookies); rec.Code != http.StatusForbidden {
				t.Errorf("%s as %s: %d", path, role, rec.Code)
			}
		}
	}

	a := approvalOf(t, call(t, h, "POST", "/approvals/"+id+"/accept", "", admin).Body.Bytes())
	if a.Status != apiv1.ApprovalDone || a.Operation != "op1" || a.DecidedBy == nil || a.DecidedBy.Name != "camille" {
		t.Errorf("accepted: %+v", a)
	}
	if f.acted == nil || f.acted.Action != instance.Delete || !f.acted.KeepVolumes {
		t.Errorf("acted = %+v", f.acted)
	}
	items := audit(t, keeper)
	if e := items[0]; e.Action != "acceptApproval" || e.Actor.Name != "camille" || e.Target != "web" || e.Details["agent"] != "claude" {
		t.Errorf("the person: %+v", e)
	}
	if e := items[1]; e.Action != "deleteInstance" || e.Actor.Kind != access.Agent || e.Details["approved_by"] != "camille" || e.Details["approval"] != id || e.Operation != "op1" {
		t.Errorf("the agent: %+v", e)
	}
	f.acted = nil
	if rec := call(t, h, "POST", "/approvals/"+id+"/accept", "", admin); rec.Code != http.StatusConflict || f.acted != nil {
		t.Errorf("twice: %d %s", rec.Code, rec.Body)
	}
	if a := approvalOf(t, call(t, h, "GET", "/approvals/"+id+"?wait=1", "", nil, bearer...).Body.Bytes()); a.Status != apiv1.ApprovalDone {
		t.Errorf("the agent sees %+v", a)
	}
}

func TestAnApprovalOfAnotherSituation(t *testing.T) {
	f := &fakeService{spec: &instance.Spec{Image: "nginx:1", Memory: 1 << 20}}
	h, keeper := newRemote(t, f)
	bearer, admin := anAgent(t, h, keeper, access.Admin, "")
	rec := call(t, h, "PATCH", "/instances/web", `{"memory":2097152}`, nil, bearer...)
	id := asked(t, rec.Code, rec.Body.Bytes())
	f.spec = &instance.Spec{Image: "nginx:1", Memory: 1 << 22}
	a := approvalOf(t, call(t, h, "POST", "/approvals/"+id+"/accept", "", admin).Body.Bytes())
	if a.Status != apiv1.ApprovalOutdated || f.edited == nil {
		t.Errorf("accepted: %+v", a)
	}

	// What no longer exists is not an error of the person.
	rec = call(t, h, "POST", "/instances/web/snapshots", `{"name":"before"}`, nil, bearer...)
	id = asked(t, rec.Code, rec.Body.Bytes())
	f.err = instance.Errorf(instance.CodeNotFound, "no instance web")
	defer func() { f.err = nil }()
	if rec := call(t, h, "POST", "/approvals/"+id+"/accept", "", admin); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"outdated"`) {
		t.Errorf("gone: %d %s", rec.Code, rec.Body)
	}
}

func TestRefuseAnApproval(t *testing.T) {
	h, keeper := newRemote(t, &fakeService{})
	bearer, admin := anAgent(t, h, keeper, access.Admin, "")
	rec := call(t, h, "POST", "/groups", `{"name":"shop"}`, nil, bearer...)
	id := asked(t, rec.Code, rec.Body.Bytes())
	if rec := call(t, h, "POST", "/approvals/"+id+"/refuse", `{"reason":"`+strings.Repeat("é", 501)+`"}`, admin); rec.Code != http.StatusBadRequest {
		t.Errorf("a long reason: %d", rec.Code)
	}
	a := approvalOf(t, call(t, h, "POST", "/approvals/"+id+"/refuse", `{"reason":"not today"}`, admin).Body.Bytes())
	if a.Status != apiv1.ApprovalRefused || a.Reason != "not today" || a.Plan.Actions[0] != "create the group shop" {
		t.Errorf("refused: %+v", a)
	}
	if rec := call(t, h, "GET", "/approvals?status=waiting", "", nil, bearer...); strings.Contains(rec.Body.String(), id) {
		t.Errorf("still waits: %s", rec.Body)
	}
}

func TestWhatAnAgentMayNotAskFor(t *testing.T) {
	f := &fakeService{spec: &instance.Spec{}}
	h, keeper := newRemote(t, f)
	bearer, _ := anAgent(t, h, keeper, access.Admin, "")
	for _, one := range []struct{ method, path, body, want string }{
		{"PATCH", "/instances/web", `{"firewall":false}`, "forbidden"},
		{"PATCH", "/instances/web", `{"Firewall":false}`, "forbidden"}, // as encoding/json reads it
		{"PATCH", "/instances/web?dry_run=true", `{"password":"x"}`, "forbidden"},
		{"POST", "/projects/p/apps", `{"name":"a","repository":"r","settings":{"open":["22"]}}`, "forbidden"},
		{"PATCH", "/apps/web", `{"secrets":{"A":"b"}}`, "forbidden"},
		{"PATCH", "/entrypoints/in", `{"password":""}`, "forbidden"},
		{"POST", "/entrypoints", `{"name":"in","entrypoint":{"certificate":{"chain":"c","key":"k"}}}`, "forbidden"},
		{"PATCH", "/instances/web", `{"env":{"A":"(hidden)"}}`, "invalid_request"},
		{"PATCH", "/apps/web", `{"nonsense":1}`, "invalid_request"},
		{"PATCH", "/apps/web", `[1]`, "invalid_request"},
		{"PATCH", "/apps/web", `{} {}`, "invalid_request"},
	} {
		rec := call(t, h, one.method, one.path, one.body, nil, bearer...)
		if !strings.Contains(rec.Body.String(), `"code":"`+one.want+`"`) {
			t.Errorf("%s %s: %d %s", one.path, one.body, rec.Code, rec.Body)
		}
	}
	// A variable may have any of these names.
	rec := call(t, h, "PATCH", "/instances/web", `{"env":{"password":"x"}}`, nil, bearer...)
	asked(t, rec.Code, rec.Body.Bytes())
}

func TestAgentsReadNoSecret(t *testing.T) {
	f := &fakeService{secrets: []string{"hunter2hunter2", "s3cret", "two\nlines of a key"}, spec: &instance.Spec{
		Env: map[string]string{"GREETING": "hello"}, Command: []string{"run", "--api-key", "abc", "--dsn=postgres://u:pw@db/x", "password=abc"}, CloudConfig: "users: []",
	}}
	h, keeper := newRemote(t, f)
	bearer, admin := anAgent(t, h, keeper, access.Admin, "")
	rec := call(t, h, "GET", "/instances/hunter2hunter2", "", nil, bearer...)
	for _, text := range []string{"hunter2", "hello", "abc", "pw@", "users"} {
		if strings.Contains(rec.Body.String(), text) {
			t.Errorf("the agent reads %q: %s", text, rec.Body)
		}
	}
	if !strings.Contains(rec.Body.String(), `"GREETING":"(hidden)"`) {
		t.Errorf("settings: %s", rec.Body)
	}
	if rec := call(t, h, "GET", "/instances/web", "", admin); !strings.Contains(rec.Body.String(), "hello") {
		t.Errorf("the administrator: %s", rec.Body)
	}
	for _, path := range []string{"/scripts", "/routines", "/routines/r"} {
		if rec := call(t, h, "GET", path, "", nil, bearer...); rec.Code != 200 || !strings.Contains(rec.Body.String(), hidden) {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
	veil := hiding(f.secrets, shortestInLogs)
	if got := veil.Replace("a s3cret, lines of a key\n"); got != "a (hidden), (hidden)\n" {
		t.Errorf("a log: %q", got)
	}
}

func TestTheSameRequestInAnotherForm(t *testing.T) {
	h, keeper := newRemote(t, &fakeService{})
	bearer, _ := anAgent(t, h, keeper, access.Admin, "")
	first := call(t, h, "POST", "/projects", `{"name":"a","description":"b"}`, nil, bearer...)
	second := call(t, h, "POST", "/projects", `{ "description":"b", "name":"a" }`, nil, bearer...)
	if a, b := asked(t, first.Code, first.Body.Bytes()), asked(t, second.Code, second.Body.Bytes()); a != b {
		t.Errorf("%s and %s", a, b)
	}
	for i := range 19 {
		asked(t, 403, call(t, h, "POST", "/projects", `{"name":"p`+strings.Repeat("x", i)+`"}`, nil, bearer...).Body.Bytes())
	}
	if rec := call(t, h, "POST", "/projects", `{"name":"toomany"}`, nil, bearer...); rec.Code != http.StatusConflict {
		t.Errorf("one too many: %d %s", rec.Code, rec.Body)
	}
}
