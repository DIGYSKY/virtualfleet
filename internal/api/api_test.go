package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/accounts"
	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/metrics"
	"github.com/DIGYSKY/virtualfleet/internal/nodeupdate"
	"github.com/DIGYSKY/virtualfleet/internal/nodewall"
	"github.com/DIGYSKY/virtualfleet/internal/session"
	"github.com/DIGYSKY/virtualfleet/internal/sharing"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/vault"
)

// fakeService records what it is asked and answers err when it is set.
type fakeService struct {
	request string // on a network, a volume, a pool or an image

	wall    nodewall.State
	walled  *nodewall.Config
	visitor core.WallVisitor
	settled string

	err     error
	created *core.CreateRequest
	acted   *core.ActionRequest
	planned bool
	filter  core.Filter
	limit   int
	events  chan core.Event
	logs    *core.LogRequest
	history core.HistoryRequest
	changed *core.SettingsChange
	broken  bool // the logs stop on an error
	entry   *core.EntrypointRequest
	scale   *core.ScaleRequest
	asked   string
	edited  *core.ChangeRequest
	cloned  *core.CloneRequest
	drift   *core.DriftRequest
	spec    *instance.Spec
	app     *core.AppRequest
	routine *core.RoutineRequest

	consoles bool

	shared   *core.SharingChange
	report   *sharing.Report
	problems []string

	secrets   []string // that no agent reads
	approvals int      // how many times they changed

	updating  bool
	installed string
	security  core.Security
	alerts    []core.Alert
	updates   core.Updates
}

var someTime = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func (f *fakeService) Node(context.Context) core.Node {
	return core.Node{Name: "n", Version: "v", Engines: []instance.EngineStatus{{Engine: instance.Docker, Available: true}}}
}

func (f *fakeService) Instances(_ context.Context, filter core.Filter) (core.InstanceList, error) {
	f.filter = filter
	return core.InstanceList{Warnings: []string{"libvirt is down"}}, f.err
}

func (f *fakeService) Instance(_ context.Context, name string, _ instance.Kind) (core.InstanceDetails, error) {
	out := core.InstanceDetails{Instance: core.Instance{
		Observed:  instance.Observed{Name: name, Kind: instance.Container, State: instance.Running},
		Ownership: core.External,
	}}
	out.Spec = f.spec
	if f.consoles {
		out.Details.Consoles = []instance.ConsoleMode{instance.Shell}
	}
	return out, f.err
}

func (f *fakeService) PlanCreate(context.Context, core.CreateRequest) (core.Plan, error) {
	f.planned = true
	return core.Plan{Actions: []string{"create it"}}, f.err
}

func (f *fakeService) Create(_ context.Context, req core.CreateRequest) (core.Operation, error) {
	f.created = &req
	return core.Operation{ID: "op1", Action: instance.Create, Instance: req.Name, Status: store.Pending, CreatedAt: someTime}, f.err
}

func (f *fakeService) PlanAction(context.Context, core.ActionRequest) (core.Plan, error) {
	f.planned = true
	return core.Plan{}, f.err
}

func (f *fakeService) Act(_ context.Context, req core.ActionRequest) (core.Operation, error) {
	f.acted = &req
	return core.Operation{ID: "op1", Action: req.Action, CreatedAt: someTime}, f.err
}

func (f *fakeService) PlanChange(_ context.Context, req core.ChangeRequest) (core.Plan, error) {
	f.edited, f.planned = &req, true
	after, err := req.Edit(*f.spec)
	return core.Plan{Actions: []string{"change"}, Changes: instance.Compare(instance.Container, *f.spec, after), Interrupts: []string{"web"}}, err
}

func (f *fakeService) Change(_ context.Context, req core.ChangeRequest) (core.Operation, error) {
	f.edited = &req
	after, err := req.Edit(*f.spec)
	f.spec = &after
	return core.Operation{ID: "op1", Action: instance.Change, CreatedAt: someTime}, errors.Join(f.err, err)
}

func (f *fakeService) PlanClone(context.Context, core.CloneRequest) (core.Plan, error) {
	f.planned = true
	return core.Plan{}, f.err
}

func (f *fakeService) Clone(_ context.Context, req core.CloneRequest) (core.Operation, error) {
	f.cloned = &req
	return core.Operation{ID: "op1", Action: instance.Clone, CreatedAt: someTime}, f.err
}

func (f *fakeService) PlanDrift(context.Context, core.DriftRequest) (core.Plan, error) {
	f.planned = true
	return core.Plan{}, f.err
}

func (f *fakeService) SettleDrift(_ context.Context, req core.DriftRequest) (*core.Operation, error) {
	f.drift = &req
	if req.Accept {
		return nil, f.err
	}
	return &core.Operation{ID: "op1", Action: instance.Restore, CreatedAt: someTime}, f.err
}

func (f *fakeService) Operations(_ context.Context, limit int) ([]core.Operation, error) {
	f.limit = limit
	return []core.Operation{{ID: "op1", Action: instance.Stop, Instance: "web", CreatedAt: someTime}}, f.err
}

func (f *fakeService) Operation(context.Context, string, time.Duration) (core.Operation, error) {
	return core.Operation{ID: "op1", Status: store.Succeeded, CreatedAt: someTime, FinishedAt: someTime}, f.err
}

func (f *fakeService) Images(_ context.Context, kind instance.Kind, query string) ([]instance.Image, error) {
	return []instance.Image{{Name: string(kind) + "-" + query, Official: true}}, f.err
}

func (f *fakeService) Logs(_ context.Context, req core.LogRequest) (iter.Seq2[instance.LogLine, error], error) {
	f.logs = &req
	return func(yield func(instance.LogLine, error) bool) {
		_ = yield(instance.LogLine{Time: someTime, Source: instance.Stdout, Text: "a\nb"}, nil) &&
			yield(instance.LogLine{Time: someTime.Add(1), Source: instance.Stderr, Text: "\x1b[31mc"}, nil) && f.broken &&
			yield(instance.LogLine{}, errors.New("the engine is gone"))
	}, f.err
}

// Console only fails: package cli tests the consoles on a whole server.
func (f *fakeService) Console(context.Context, core.ConsoleRequest) (*core.Console, error) {
	return nil, f.err
}

func (f *fakeService) Loads(context.Context) (core.Loads, error) {
	cpu := 1.23456
	return core.Loads{
		Time: someTime, Node: &core.NodeLoad{Cores: 4, Rates: core.Rates{CPU: &cpu, Disk: &core.Flow{In: 1, Out: 2}}},
		Storage: []core.StorageLoad{{Storage: instance.Storage{Name: "/", Used: 1, Capacity: 2}}},
	}, f.err
}

func (f *fakeService) NodeHistory(_ context.Context, req core.HistoryRequest) (metrics.History, error) {
	f.history = req
	return metrics.History{From: someTime, Step: time.Minute, Series: []metrics.Series{
		{Metric: metrics.CPU, Mean: []float64{0.12345, math.NaN()}, Peak: []float64{1, math.NaN()}},
	}}, f.err
}

func (f *fakeService) StorageHistory(_ context.Context, name string, req core.HistoryRequest) (metrics.History, error) {
	f.history = req
	return metrics.History{Series: []metrics.Series{{Metric: metrics.Metric(name)}}}, f.err
}

func (f *fakeService) InstanceHistory(_ context.Context, _ string, _ instance.Kind, req core.HistoryRequest) (metrics.History, error) {
	f.history = req
	return metrics.History{}, f.err
}

func (f *fakeService) Alerts(context.Context) ([]core.Alert, error) {
	if f.alerts != nil {
		return f.alerts, f.err
	}
	return []core.Alert{{ID: "a1", Since: someTime, AlertData: core.AlertData{Kind: core.StorageAlert, Storage: "/", Percent: 90}}}, f.err
}

func (f *fakeService) MarkAlert(_ context.Context, id string, seen bool) (core.Alert, error) {
	out := core.Alert{ID: id, Since: someTime, AlertData: core.AlertData{Kind: core.HealthAlert}}
	if seen {
		out.SeenAt = someTime
	}
	return out, f.err
}

func (f *fakeService) Settings(context.Context) (core.Settings, error) {
	return core.Settings{HistoryDays: 365, Alerts: core.AlertSettings{StoragePercent: 85, Drift: true}}, f.err
}

func (f *fakeService) NodeWall(context.Context) (nodewall.State, error) { return f.wall, f.err }

func (f *fakeService) PlanNodeWall(_ context.Context, _ nodewall.Config, _ string, v core.WallVisitor) (core.WallPlan, error) {
	f.planned, f.visitor = true, v
	return core.WallPlan{Session: true, Closes: []core.WallClosure{{Protocol: "tcp", Port: 22, Families: []nodewall.Family{nodewall.IPv4}, Role: core.WallSSH}}}, f.err
}

func (f *fakeService) ChangeNodeWall(_ context.Context, c nodewall.Config, revision string) (nodewall.State, error) {
	f.walled = &c
	return nodewall.State{Config: c, Revision: revision}, f.err
}

func (f *fakeService) SettleNodeWall(_ context.Context, trial string, keep bool, opened time.Time) (nodewall.State, error) {
	if keep && opened.IsZero() {
		return f.wall, core.ErrOldConnection
	}
	f.settled = fmt.Sprintf("%s %t", trial, keep)
	return f.wall, f.err
}

func (f *fakeService) TranslateNodeWall(_ context.Context, driver string) (nodewall.Config, []string, error) {
	return nodewall.Config{Driver: driver}, []string{"allow vrrp"}, f.err
}

func (f *fakeService) NodeWallLog(context.Context) ([]nodewall.Refusal, error) {
	return []nodewall.Refusal{{At: someTime, From: "203.0.113.9", Protocol: "tcp", Port: 23}}, f.err
}

func (f *fakeService) Security(context.Context) (core.Security, error) { return f.security, f.err }

func (f *fakeService) AcceptRisk(_ context.Context, id, reason string) (core.SecurityPoint, error) {
	return core.SecurityPoint{ID: id, Kind: core.NodeUnfiltered, Accepted: &core.Acceptance{Reason: reason, Current: true}}, f.err
}

func (f *fakeService) ReopenRisk(_ context.Context, id string) (core.SecurityPoint, error) {
	return core.SecurityPoint{ID: id, Kind: core.NodeUnfiltered}, f.err
}

func (f *fakeService) Updates(context.Context) (core.Updates, error) {
	if f.updates.Version != "" {
		return f.updates, f.err
	}
	return core.Updates{Version: "v1.0.0", Published: true, Latest: "1.0.1", Available: true}, f.err
}

func (f *fakeService) Sharing(context.Context) (core.Sharing, error) {
	return core.Sharing{Stats: core.Undecided}, f.err
}

func (f *fakeService) ChangeSharing(_ context.Context, change core.SharingChange) (core.Sharing, error) {
	f.shared = &change
	return core.Sharing{Stats: core.Agreed}, f.err
}

func (f *fakeService) DraftReport(context.Context) (core.ReportDraft, error) {
	return core.ReportDraft{Details: "a line of the log"}, f.err
}

func (f *fakeService) SendReport(_ context.Context, r sharing.Report) error {
	f.report = &r
	return f.err
}

func (f *fakeService) NoteProblem(kind string, where ...string) {
	f.problems = append(f.problems, kind+" "+strings.Join(where, ","))
}

func (f *fakeService) CheckUpdates(ctx context.Context) (core.Updates, error) { return f.Updates(ctx) }

func (f *fakeService) Updating(context.Context) bool { return f.updating }

func (f *fakeService) PlanUpdate(_ context.Context, version string) (core.Plan, error) {
	f.planned = true
	return core.Plan{Actions: []string{"install " + version}}, f.err
}

func (f *fakeService) InstallUpdate(_ context.Context, version string) (core.Updates, error) {
	f.installed = version
	return core.Updates{Version: "v1.0.0", Published: true, Latest: version, Available: true, Installable: true, Attempt: &nodeupdate.Attempt{
		From: "1.0.0", To: version, Phase: nodeupdate.Failed, Cause: nodeupdate.NoDownload, Message: "no route to 10.1.2.3", Started: someTime, Ended: someTime,
	}}, f.err
}

func (f *fakeService) Heartbeat(context.Context) (core.Heartbeat, error) {
	return core.Heartbeat{Host: "hc.example.org", EveryMinutes: 5, Error: "hc.example.org refuses the call (404 Not Found)"}, nil
}

func (f *fakeService) Interface(context.Context) (core.InterfaceAccess, error) {
	return core.InterfaceAccess{InterfaceSettings: core.InterfaceSettings{Host: "virtualfleet.example.org", Source: core.SourceAuto}, Certificate: &core.Certificate{Auto: true, State: core.CertificatePending}}, nil
}

func (f *fakeService) ChangeSettings(ctx context.Context, change core.SettingsChange) (core.Settings, error) {
	f.changed = &change
	return f.Settings(ctx)
}

// Subscribe gives the prepared events, or none until ctx ends.
func (f *fakeService) Subscribe(ctx context.Context) <-chan core.Event {
	if f.events != nil {
		return f.events
	}
	silent := make(chan core.Event)
	context.AfterFunc(ctx, func() { close(silent) })
	return silent
}

func do(t *testing.T, h http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, BasePath+target, strings.NewReader(body)))
	return rec
}

// newAPI serves the socket of the node, which has every right.
func newAPI(t *testing.T, f *fakeService) http.Handler {
	return newLogged(t, f, slog.New(slog.DiscardHandler))
}

func newLogged(t *testing.T, f *fakeService, log *slog.Logger) http.Handler {
	keeper, sessions := newKeeper(t)
	return Local(func(context.Context) string { return "root" }, keeper, sessions, New(f, keeper, sessions, log))
}

func newKeeper(t *testing.T) (*accounts.Keeper, *session.Sessions) {
	t.Helper()
	secrets, err := vault.New(make([]byte, vault.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	state, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "a.db"), func(bool) (*vault.Vault, error) { return secrets, nil })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = state.Close() })
	sessions, err := session.New(t.Context(), state)
	if err != nil {
		t.Fatal(err)
	}
	return accounts.New(state, "good", slog.New(slog.DiscardHandler)), sessions
}

func TestErrorsBecomeStatuses(t *testing.T) {
	tests := []struct {
		err    error
		status int
		body   string
	}{
		{instance.Errorf(instance.CodeNameTaken, "taken"), 409, `{"code":"name_taken","message":"taken"}`},
		{instance.Errorf(instance.CodeReadOnly, "external"), 403, `{"code":"read_only","message":"external"}`},
		{instance.Errorf(instance.CodeNotFound, "none"), 404, `{"code":"not_found","message":"none"}`},
		{instance.Errorf(instance.CodeUnavailable, "down"), 503, `{"code":"engine_unavailable","message":"down"}`},
		{errors.New("secret path"), 500, `{"code":"internal","message":"internal error, see the server logs"}`},
	}
	for _, tt := range tests {
		rec := do(t, newAPI(t, &fakeService{err: tt.err}), "POST", "/instances/web/start", "")
		if got := strings.TrimSpace(rec.Body.String()); rec.Code != tt.status || got != tt.body {
			t.Errorf("%v: got %d %s, want %d %s", tt.err, rec.Code, got, tt.status, tt.body)
		}
	}
}

func TestAClientThatLeavesIsNotAnError(t *testing.T) {
	for err, logged := range map[error]bool{fmt.Errorf("state: %w", context.Canceled): false, errors.New("broken"): true} {
		var log strings.Builder
		do(t, newLogged(t, &fakeService{err: err}, slog.New(slog.NewTextHandler(&log, nil))), "GET", "/networks", "")
		if strings.Contains(log.String(), "request failed") != logged {
			t.Errorf("%v: log %q, want an error: %t", err, log.String(), logged)
		}
	}
}

func TestInvalidRequestsNeverReachTheService(t *testing.T) {
	tests := []struct{ method, target, body string }{
		{"POST", "/instances", `{"name":"a","type":"ctr","image":"x","nope":1}`},
		{"POST", "/instances", `{"name":"a","type":"pod","image":"x"}`},
		{"POST", "/instances", `{"name":"a","type":"ctr","image":"x","ports":[{"container":70000}]}`},
		{"POST", "/instances", `not json`},
		{"POST", "/instances/a/stop?timeout=-1", ""},
		{"POST", "/instances/a/stop?timeout=soon", ""},
		{"POST", "/instances/a/start?type=pod", ""},
		{"POST", "/instances/a/start?dry_run=maybe", ""},
		{"POST", "/entrypoints", `{"name":"a"`},
		{"POST", "/entrypoints", `{"name":"a","entrypoint":{"port":70000}}`},
		{"PATCH", "/entrypoints/a", `{"target_port":0}`},
		{"PATCH", "/entrypoints/a", `{"name":"b"}`},
		{"PATCH", "/entrypoints/a", `{"certificate":{}}`},
		{"PATCH", "/entrypoints/a", `{"certificate":{"auto":true,"chain":"x","key":"y"}}`},
		{"PUT", "/instances/a/scaling", `{"replicas":"many"}`},
	}
	for _, tt := range tests {
		f := &fakeService{}
		rec := do(t, newAPI(t, f), tt.method, tt.target, tt.body)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"invalid_request"`) {
			t.Errorf("%s %s %s: got %d %s", tt.method, tt.target, tt.body, rec.Code, rec.Body)
		}
		if f.created != nil || f.acted != nil || f.planned || f.entry != nil || f.scale != nil {
			t.Errorf("%s %s reached the service", tt.method, tt.target)
		}
	}
}

func TestCreate(t *testing.T) {
	f := &fakeService{}
	rec := do(t, newAPI(t, f), "POST", "/instances",
		`{"name":"web","type":"ctr","image":"nginx","ports":[{"host":8080,"container":80}],"volumes":[{"source":"d","target":"/d"}]}`)
	if rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), `"id":"op1"`) {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if f.created.Spec.Ports[0].Host != 8080 || f.created.Spec.Mounts[0].Target != "/d" {
		t.Errorf("the request was altered: %+v", f.created)
	}
}

// A dry run that changes something would be the worst of surprises.
func TestDryRunOnlyPlans(t *testing.T) {
	for _, tt := range []struct{ method, target, body string }{
		{"POST", "/instances?dry_run=true", `{"name":"web","type":"ctr","image":"nginx"}`},
		{"DELETE", "/instances/web?dry_run=true", ""},
		{"POST", "/instances/web/start?dry_run=true", ""},
		{"POST", "/instances/web/stop?dry_run=true", ""},
		{"POST", "/instances/web/restart?dry_run=true", ""},
		{"POST", "/entrypoints?dry_run=true", `{"name":"a","entrypoint":{}}`},
		{"PATCH", "/entrypoints/a?dry_run=true", `{}`},
		{"DELETE", "/entrypoints/a?dry_run=true", ""},
		{"PUT", "/instances/web/scaling?dry_run=true", `{"replicas":2}`},
	} {
		f := &fakeService{}
		rec := do(t, newAPI(t, f), tt.method, tt.target, tt.body)
		if rec.Code != http.StatusOK || !f.planned || f.created != nil || f.acted != nil || f.entry != nil || f.scale != nil || f.asked != "" {
			t.Errorf("%s %s: status %d, planned %t, service %+v", tt.method, tt.target, rec.Code, f.planned, f)
		}
	}
}

func TestActions(t *testing.T) {
	f := &fakeService{}
	do(t, newAPI(t, f), "POST", "/instances/web/stop?timeout=0&type=vm", "")
	if f.acted.Action != instance.Stop || f.acted.Kind != instance.VM || f.acted.Timeout == nil || *f.acted.Timeout != 0 {
		t.Errorf("stop: %+v", f.acted)
	}
	do(t, newAPI(t, f), "POST", "/instances/web/stop", "")
	if f.acted.Timeout != nil {
		t.Error("a missing timeout must stay different from 0")
	}
	do(t, newAPI(t, f), "DELETE", "/instances/web?keep_volumes=true", "")
	if f.acted.Action != instance.Delete || !f.acted.KeepVolumes {
		t.Errorf("delete: %+v", f.acted)
	}
}

func TestListShowsAnEmptyArrayAndWarnings(t *testing.T) {
	f := &fakeService{}
	rec := do(t, newAPI(t, f), "GET", "/instances?type=ctr&ownership=external&group=lab", "")
	if got, want := strings.TrimSpace(rec.Body.String()), `{"items":[],"warnings":["libvirt is down"]}`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if f.filter != (core.Filter{Kind: instance.Container, Ownership: core.External, Group: "lab"}) {
		t.Errorf("filter = %+v", f.filter)
	}
}

func TestOperationsAreLimited(t *testing.T) {
	for query, want := range map[string]int{"": 50, "?limit=1": 1, "?limit=200": 200, "?limit=0": 0, "?limit=201": 0, "?limit=x": 0} {
		f := &fakeService{}
		rec := do(t, newAPI(t, f), "GET", "/operations"+query, "")
		if f.limit != want || (rec.Code == http.StatusOK) != (want > 0) {
			t.Errorf("%q: %d, limit %d, want %d", query, rec.Code, f.limit, want)
		}
	}
}

func TestReads(t *testing.T) {
	for target, want := range map[string]string{
		"/node":               `"available":true`,
		"/instances/My_Old-1": `"name":"My_Old-1"`,
		"/operations":         `"action":"stop"`,
		"/operations/op1":     `"status":"succeeded"`,
		"/networks":           `"name":"bridge"`,
		"/volumes":            `"items":[]`,

		"/alerts":                       `{"items":[{"id":"a1","kind":"storage","percent":90,"since":"2026-12-22T12:00:00Z","storage":"/"}]}`,
		"/settings":                     `"drift":true,"entrypoint":false,"health":false`,
		"/load":                         `"node":{"cores":4,"cpu":1.235,"disk":{"read":2,"written":1}`,
		"/node/history":                 `"step":60`,
		"/storage/history?name=%2Fdata": `"metric":"/data"`,
		"/instances/web/history":        `"series":[]`,
	} {
		rec := do(t, newAPI(t, &fakeService{}), "GET", target, "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("GET %s = %d %s, want %s", target, rec.Code, rec.Body, want)
		}
	}
	if rec := do(t, newAPI(t, &fakeService{}), "GET", "/nope", ""); rec.Code != 404 || !strings.Contains(rec.Body.String(), "not_found") {
		t.Errorf("unknown endpoint: %d %s", rec.Code, rec.Body)
	}
}

func TestHistory(t *testing.T) {
	f := &fakeService{}
	rec := do(t, newAPI(t, f), "GET", "/node/history?period=1h&until=2026-12-22T12:00:00Z", "")
	if !strings.Contains(rec.Body.String(), `"mean":[0.123,null],"metric":"cpu","peak":[1,null]`) {
		t.Errorf("history = %s", rec.Body)
	}
	if f.history.Period != "1h" || !f.history.Until.Equal(someTime) {
		t.Errorf("request = %+v", f.history)
	}
	do(t, newAPI(t, f), "GET", "/instances/web/history", "")
	if f.history.Period != "24h" || !f.history.Until.IsZero() {
		t.Errorf("default request = %+v", f.history)
	}
	for _, target := range []string{"/instances/web/history?type=x", "/storage/history", "/node/history?until=yesterday"} {
		if rec := do(t, newAPI(t, f), "GET", target, ""); rec.Code != http.StatusBadRequest {
			t.Errorf("GET %s = %d", target, rec.Code)
		}
	}
}

func TestAlertsAndSettings(t *testing.T) {
	f := &fakeService{}
	if rec := do(t, newAPI(t, f), "PUT", "/alerts/a1/seen", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"seen_at"`) {
		t.Errorf("hide: %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, newAPI(t, f), "DELETE", "/alerts/a1/seen", ""); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"seen_at"`) {
		t.Errorf("show: %d %s", rec.Code, rec.Body)
	}
	rec := do(t, newAPI(t, f), "PATCH", "/settings", `{"alerts":{"storage_percent":80,"drift":false}}`)
	if rec.Code != http.StatusOK || *f.changed.StoragePercent != 80 || *f.changed.Drift || f.changed.Health != nil || f.changed.HistoryDays != nil {
		t.Errorf("change: %d %s, %+v", rec.Code, rec.Body, f.changed)
	}
	rec = do(t, newAPI(t, f), "PATCH", "/settings", `{"interface":{"host":"a.example.org","certificate":{"chain":"C","key":"K"}}}`)
	if i := f.changed.Interface; rec.Code != http.StatusOK || *i.Host != "a.example.org" || string(i.Keys.Key) != "K" || i.Source != nil ||
		!strings.Contains(rec.Body.String(), `"source":"auto"`) || !strings.Contains(rec.Body.String(), `"state":"pending"`) {
		t.Errorf("interface: %d %s", rec.Code, rec.Body)
	}
	for body, want := range map[string]core.InterfaceSource{`{}`: core.SourceVirtualFleet, `{"auto":true}`: core.SourceAuto} {
		do(t, newAPI(t, f), "PATCH", "/settings", `{"interface":{"certificate":`+body+`}}`)
		if i := f.changed.Interface; i.Host != nil || i.Keys != nil || *i.Source != want {
			t.Errorf("certificate %s: %+v", body, i)
		}
	}
	f.changed = nil
	for _, body := range []string{"", "[]", `{"interface":{"certificate":{"auto":true,"key":"K"}}}`, `{"interface":{"x":1}}`, `{"alerts":{"storage":80}}`, `{"history_days":"x"}`} {
		if rec := do(t, newAPI(t, f), "PATCH", "/settings", body); rec.Code != http.StatusBadRequest || f.changed != nil {
			t.Errorf("change with %q: %d", body, rec.Code)
		}
	}
}

func TestEvents(t *testing.T) {
	f := &fakeService{events: make(chan core.Event, 1)}
	f.events <- core.Event{Time: someTime, Kind: core.InstanceEvent, Action: "start", Instance: "web", Type: instance.Container}
	close(f.events)
	rec := do(t, newAPI(t, f), "GET", "/events", "")
	want := ": connected\n\nevent: instance\n" +
		`data: {"action":"start","instance":"web","kind":"instance","time":"2026-12-22T12:00:00Z","type":"ctr"}` + "\n\n"
	if rec.Body.String() != want || rec.Header().Get("Content-Type") != "text/event-stream" {
		t.Errorf("got %q (%s), want %q", rec.Body, rec.Header().Get("Content-Type"), want)
	}
}

func TestImages(t *testing.T) {
	rec := do(t, newAPI(t, &fakeService{}), "GET", "/images?type=ctr&q=ng", "")
	if got := strings.TrimSpace(rec.Body.String()); got != `{"items":[{"name":"ctr-ng","official":true}]}` {
		t.Errorf("got %s", got)
	}
	if rec := do(t, newAPI(t, &fakeService{}), "GET", "/images?q=ng", ""); rec.Code != 400 {
		t.Errorf("without a type: %d", rec.Code)
	}
}

func TestLogs(t *testing.T) {
	f := &fakeService{}
	rec := do(t, newAPI(t, f), "GET", "/instances/web/logs?tail=20", "")
	want := `{"items":[{"source":"stdout","text":"a\nb","time":"2026-12-22T12:00:00Z"},` +
		`{"source":"stderr","text":"\u001b[31mc","time":"2026-12-22T12:00:00.000000001Z"}]}`
	if got := strings.TrimSpace(rec.Body.String()); got != want || f.logs.Tail != 20 || f.logs.Follow {
		t.Errorf("got %s for %+v, want %s", got, f.logs, want)
	}
	for _, query := range []string{"tail=0", "tail=2001", "type=pod"} {
		if rec := do(t, newAPI(t, f), "GET", "/instances/web/logs?"+query, ""); rec.Code != 400 {
			t.Errorf("%s: %d", query, rec.Code)
		}
	}
}

func TestDownloadedLogs(t *testing.T) {
	f := &fakeService{}
	rec := do(t, newAPI(t, f), "GET", "/instances/web/logs?download=true&tail=5", "")
	want := "2026-12-22T12:00:00Z stdout a\nb\n2026-12-22T12:00:00.000000001Z stderr \x1b[31mc\n"
	if rec.Body.String() != want || f.logs.Tail != instance.AllLines || rec.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Errorf("got %q (%v) for %+v", rec.Body, rec.Header(), f.logs)
	}
	if d := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(d, "attachment; filename=web-2") || !strings.HasSuffix(d, ".log") {
		t.Errorf("Content-Disposition = %s", d)
	}
	if rec := do(t, newAPI(t, f), "GET", "/instances/web/logs?download=true&follow=true", ""); rec.Code != 400 {
		t.Errorf("with follow: %d", rec.Code)
	}
	f.broken = true
	defer func() {
		if recover() != http.ErrAbortHandler { //nolint:errorlint // the very value
			t.Error("a part of the logs was given for the whole")
		}
	}()
	do(t, newAPI(t, f), "GET", "/instances/web/logs?download=true", "")
}

func TestFollowedLogs(t *testing.T) {
	f := &fakeService{}
	follow := func(last string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, BasePath+"/instances/web/logs?follow=true", nil)
		if last != "" {
			req.Header.Set("Last-Event-ID", last)
		}
		rec := httptest.NewRecorder()
		newAPI(t, f).ServeHTTP(rec, req)
		return rec
	}
	rec := follow("")
	want := ": connected\n\n" +
		"event: log\nid: 2026-12-22T12:00:00Z\n" + `data: {"source":"stdout","text":"a\nb","time":"2026-12-22T12:00:00Z"}` + "\n\n" +
		"event: log\nid: 2026-12-22T12:00:00.000000001Z\n" + `data: {"source":"stderr","text":"\u001b[31mc","time":"2026-12-22T12:00:00.000000001Z"}` + "\n\n"
	if rec.Body.String() != want || rec.Header().Get("Content-Type") != "text/event-stream" || !f.logs.Follow || f.logs.Tail != 200 {
		t.Errorf("got %q for %+v, want %q", rec.Body, f.logs, want)
	}
	// A browser that connects again says what it has already received.
	if follow("2026-12-22T12:00:00.000000001Z"); !f.logs.After.Equal(someTime.Add(1)) {
		t.Errorf("connected again after %v", f.logs.After)
	}
	if follow("4096"); f.logs.Position != 4096 || !f.logs.After.IsZero() {
		t.Errorf("connected again at %+v", f.logs)
	}
	if rec := follow("-3"); rec.Code != 400 {
		t.Errorf("a wrong position gives %d", rec.Code)
	}
	if rec := follow("yesterday"); rec.Code != 400 {
		t.Errorf("a wrong id gives %d", rec.Code)
	}
	f.err = instance.Errorf(instance.CodeNotFound, "none")
	if rec := follow(""); rec.Code != 404 { // the browser then gives up
		t.Errorf("a missing instance gives %d", rec.Code)
	}
}

// Every code of the business layer must exist in the contract.
func TestCodesMatchTheContract(t *testing.T) {
	for code := range statusOf {
		if !apiv1.ErrorCode(code).Valid() {
			t.Errorf("%s is not in api/openapi.yaml", code)
		}
	}
}

func (f *fakeService) SetupScript(context.Context, string) (string, error) { return "#!/bin/sh\n", nil }

// The web interface offers to set a password when this is false: it must not be left out.
func TestPasswordLogin(t *testing.T) {
	for want, d := range map[string]core.InstanceDetails{
		`"password_login":false`: {Instance: core.Instance{Observed: instance.Observed{Kind: instance.VM}}, Spec: &instance.Spec{}},
		`"password_login":true`:  {Instance: core.Instance{Observed: instance.Observed{Kind: instance.VM}}, Spec: &instance.Spec{}, PasswordLogin: true},
	} {
		if got, err := json.Marshal(toDetail(d)); err != nil || !strings.Contains(string(got), want) {
			t.Errorf("%s is missing: %s %v", want, got, err)
		}
	}
	for name, d := range map[string]core.InstanceDetails{
		"container": {Instance: core.Instance{Observed: instance.Observed{Kind: instance.Container}}, Spec: &instance.Spec{}},
		"adopted":   {Instance: core.Instance{Observed: instance.Observed{Kind: instance.VM}}, Spec: &instance.Spec{Source: instance.SourceDisk}},
		"external":  {Instance: core.Instance{Observed: instance.Observed{Kind: instance.VM}}},
	} {
		if got, err := json.Marshal(toDetail(d)); err != nil || strings.Contains(string(got), "password_login") {
			t.Errorf("%s: %s %v", name, got, err)
		}
	}
}
