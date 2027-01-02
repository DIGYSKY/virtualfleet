package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/certs"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/metrics"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
	"github.com/DIGYSKY/virtualfleet/internal/visits"
)

func (f *fakeService) Entrypoints(ctx context.Context) (core.EntrypointList, error) {
	e, err := f.Entrypoint(ctx, "front")
	return core.EntrypointList{Items: []core.Entrypoint{e}, Taken: []core.PortHolder{{Port: 443, Holder: "caddy"}}, Authority: "Let's Encrypt"}, err
}

func (f *fakeService) Entrypoint(_ context.Context, name string) (core.Entrypoint, error) {
	return core.Entrypoint{
		Entrypoint: store.Entrypoint{Name: name, CreatedAt: someTime, Spec: store.EntrypointSpec{
			Protocol: traffic.HTTPS, Port: 443, TargetPort: 80, Allow: []string{"203.0.113.7"}, Password: "$2a$10$hash",
			Rules: traffic.Rules{Check: traffic.Check{Kind: traffic.CheckHTTP, Path: "/ok", Every: 10 * time.Second}},
		}},
		Target: "web", State: core.Serving, Traffic: core.Traffic{Requests: 1.23456, Latency: new(1500 * time.Microsecond)},
		Certificate: &core.Certificate{Auto: true, State: core.CertificateFailed, Reason: certs.Domain, Failure: "no answer", NextTry: someTime},
		Instances:   []core.EntrypointInstance{{Name: "web", Role: core.Receiving}},
	}, f.err
}

func (f *fakeService) plan() (core.Plan, error) {
	f.planned = true
	return core.Plan{}, f.err
}

func (f *fakeService) PlanEntrypoint(context.Context, core.EntrypointRequest) (core.Plan, error) {
	return f.plan()
}

func (f *fakeService) PlanChangeEntrypoint(context.Context, core.EntrypointRequest) (core.Plan, error) {
	return f.plan()
}

func (f *fakeService) PlanDeleteEntrypoint(context.Context, string) (core.Plan, error) {
	return f.plan()
}

func (f *fakeService) PlanScale(context.Context, core.ScaleRequest) (core.Plan, error) {
	return f.plan()
}

func (f *fakeService) CreateEntrypoint(ctx context.Context, req core.EntrypointRequest) (core.Entrypoint, error) {
	f.entry = &req
	return f.Entrypoint(ctx, req.Name)
}

func (f *fakeService) ChangeEntrypoint(ctx context.Context, req core.EntrypointRequest) (core.Entrypoint, error) {
	return f.CreateEntrypoint(ctx, req)
}

func (f *fakeService) DeleteEntrypoint(_ context.Context, name string) error {
	f.asked = "delete " + name
	return f.err
}

func (f *fakeService) CheckEntrypoint(_ context.Context, req core.EntrypointRequest) ([]core.CheckResult, error) {
	f.entry = &req
	return []core.CheckResult{{Subject: "port", Status: "failed", Reason: "port_taken", Details: map[string]string{"holder": "caddy"}}}, f.err
}

func (f *fakeService) RenewCertificate(ctx context.Context, name string) (core.Entrypoint, error) {
	f.asked = "renew " + name
	return f.Entrypoint(ctx, name)
}

func (f *fakeService) EntrypointHistory(_ context.Context, _ string, req core.HistoryRequest) (metrics.History, error) {
	f.history = req
	return metrics.History{Series: []metrics.Series{{Metric: metrics.Latency, Mean: []float64{0.0123456789}}}}, f.err
}

func (f *fakeService) Visits(_ context.Context, name string, period core.VisitPeriod) (core.VisitReport, error) {
	f.asked = "visits " + name + " " + string(period)
	out := core.VisitReport{Counting: true, Located: true, Places: traffic.PlacesState{Month: "2027-01"}}
	out.Total, out.Apart = visits.Count{Visitors: 2, Visits: 3, Views: 4}, traffic.Apart{Robots: 5}
	out.Days = []visits.Day{{Date: "2027-01-01", Count: out.Total}}
	out.Countries = []visits.Group{{Place: traffic.Place{Country: "FR"}, Count: out.Total}}
	return out, f.err
}

func (f *fakeService) VisitTrail(_ context.Context, name, visitor string, period core.VisitPeriod) (core.VisitTrail, error) {
	f.asked = "visitor " + name + " " + visitor + " " + string(period)
	return core.VisitTrail{Visitor: visits.Visitor{Mark: visitor}, Steps: []visits.Step{{Path: "/", Begins: true}}}, f.err
}

func (f *fakeService) PlanEraseVisits(context.Context, string) (core.Plan, error) {
	return core.Plan{Actions: []string{"erase"}}, f.err
}

func (f *fakeService) EraseVisits(_ context.Context, name string) error {
	f.asked = "erase " + name
	return f.err
}

func (f *fakeService) PauseInstance(ctx context.Context, entrypoint, name string, paused bool) (core.Entrypoint, error) {
	f.asked = "resume " + name
	if paused {
		f.asked = "pause " + name
	}
	return f.Entrypoint(ctx, entrypoint)
}

func (f *fakeService) Scaling(_ context.Context, name string) (core.Scaling, error) {
	return core.Scaling{
		Origin: name, Instances: []string{name}, Measures: map[store.Measure]float64{store.CPU: 12.34567, store.Active: 1},
		Auto: &store.Scaling{Min: 1, Max: 3, For: time.Minute, Thresholds: []store.Threshold{{Measure: store.CPU, Value: 70}, {Measure: store.Active, Value: 50}}},
		Last: &core.ScaleEvent{Time: someTime, Instances: 2, Added: true, Cause: core.Quiet},
	}, f.err
}

func (f *fakeService) Scale(ctx context.Context, req core.ScaleRequest) (core.Scaling, []core.Operation, error) {
	f.scale = &req
	s, err := f.Scaling(ctx, req.Name)
	return s, nil, err
}

func TestEntrypointReads(t *testing.T) {
	for target, wanted := range map[string][]string{
		"/entrypoints": {`"authority":"Let's Encrypt","busy_ports":[{"holder":"caddy","port":443}]`, `"name":"front"`},
		"/entrypoints/front": {
			`"certificate":{"auto":true,"failure":"no answer","next_try":"2026-12-22T12:00:00Z","reason":"domain","state":"failed"}`,
			`"allow":["203.0.113.7"]`, `"password":true`, `"check":{"every":10,"kind":"http","path":"/ok"}`, `"latency":0.0015`, `"requests":1.235`, `"state":"receiving"`,
		},
		"/entrypoints/front/history": {`"mean":[0.012346]`},
		"/entrypoints/front/visits": {
			`"total":{"in":0,"out":0,"views":4,"visitors":2,"visits":3}`, `"apart":{"errors":0,"files":0,"robots":5}`, `"counting":true`,
			`"countries":[{"count":{"in":0,"out":0,"views":4,"visitors":2,"visits":3},"place":{"country":"FR"}}]`, `"cities":[]`, `"places":{"month":"2027-01","wanted":true}`,
		},
		"/entrypoints/front/visits/a1": {`"id":"a1"`, `"steps":[{"begins":true,"path":"/"`},
		"/instances/web/scaling": {
			`"measures":[{"measure":"conn","value":1},{"measure":"cpu","value":12.346}]`, `"local_state":[]`, `"cause":"quiet"`,
			`"when":[{"measure":"conn","value":50},{"measure":"cpu","value":70}]`, `"for":60`,
		},
	} {
		rec := do(t, newAPI(t, &fakeService{}), "GET", target, "")
		for _, want := range wanted {
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
				t.Errorf("GET %s = %d %s, want %s", target, rec.Code, rec.Body, want)
			}
		}
	}
}

func TestEntrypointWrites(t *testing.T) {
	f := &fakeService{}
	rec := do(t, newAPI(t, f), "POST", "/entrypoints", `{"name":"front","entrypoint":{"target":"web","protocol":"https","port":8443,
		"max_active":0,"certificate":{"auto":true},"check":{"kind":"http","every":5}},"scaling":{"replicas":2,"force":true}}`)
	e := f.entry
	if rec.Code != http.StatusCreated || e.Name != "front" || *e.Target != "web" || *e.Protocol != traffic.HTTPS || *e.Port != 8443 ||
		*e.MaxActive != 0 || !*e.AutoCertificate || e.Check.Every != 5*time.Second || e.Queue != nil || *e.Scale.Replicas != 2 || !e.Scale.Force {
		t.Errorf("created %d %+v", rec.Code, e)
	}
	rec = do(t, newAPI(t, f), "PATCH", "/entrypoints/front", `{"certificate":{"chain":"a","key":"b"},"host":""}`)
	if e := f.entry; rec.Code != http.StatusOK || string(e.Keys.Key) != "b" || e.AutoCertificate != nil || *e.Host != "" || e.Target != nil {
		t.Errorf("changed %d %+v", rec.Code, e)
	}
	rec = do(t, newAPI(t, f), "PATCH", "/entrypoints/front", `{"visits":true,"uncounted":[],"relays":["cloudflare"]}`)
	if e := f.entry; rec.Code != http.StatusOK || !*e.Visits || len(*e.Uncounted) != 0 || (*e.Relays)[0] != core.Cloudflare || e.Allow != nil {
		t.Errorf("counted %d %+v", rec.Code, e)
	}
	rec = do(t, newAPI(t, f), "PATCH", "/entrypoints/front", `{"maintenance":true,"message":"Back soon","visitor_limit":300}`)
	if e := f.entry; rec.Code != http.StatusOK || !*e.Maintenance || *e.Message != "Back soon" || *e.VisitorLimit != 300 || e.Visits != nil {
		t.Errorf("closed for a while %d %+v", rec.Code, e)
	}
	rec = do(t, newAPI(t, f), "POST", "/entrypoints/check?entrypoint=front", `{"port":80}`)
	if rec.Code != http.StatusOK || f.entry.Name != "front" || !strings.Contains(rec.Body.String(), `"reason":"port_taken"`) {
		t.Errorf("checked %d %s", rec.Code, rec.Body)
	}
	rec = do(t, newAPI(t, f), "PUT", "/instances/web/scaling", `{"auto":{"min":1,"max":4,"when":[{"measure":"lat","value":200}],"for":30}}`)
	if a := f.scale.Auto; rec.Code != http.StatusAccepted || a.Max != 4 || a.For != 30*time.Second || a.Thresholds[0].Measure != store.Latency ||
		!strings.Contains(rec.Body.String(), `"operations":[]`) {
		t.Errorf("scaled %d %+v", rec.Code, f.scale)
	}
	for _, c := range []struct {
		method, target, asked string
		status                int
	}{
		{"DELETE", "/entrypoints/front", "delete front", http.StatusNoContent},
		{"GET", "/entrypoints/front/visits", "visits front 30d", http.StatusOK},
		{"GET", "/entrypoints/front/visits?period=12mo", "visits front 12mo", http.StatusOK},
		{"GET", "/entrypoints/front/visits/a1?period=all", "visitor front a1 all", http.StatusOK},
		{"DELETE", "/entrypoints/front/visits", "erase front", http.StatusNoContent},
		{"POST", "/entrypoints/front/certificate", "renew front", http.StatusAccepted},
		{"PUT", "/entrypoints/front/instances/web/paused", "pause web", http.StatusOK},
		{"DELETE", "/entrypoints/front/instances/web/paused", "resume web", http.StatusOK},
	} {
		if rec := do(t, newAPI(t, f), c.method, c.target, ""); rec.Code != c.status || f.asked != c.asked {
			t.Errorf("%s %s = %d, asked %s", c.method, c.target, rec.Code, f.asked)
		}
	}
	f.err = instance.Errorf(instance.CodeLocalState, "shared")
	if rec := do(t, newAPI(t, f), "PUT", "/instances/web/scaling", `{"replicas":1}`); rec.Code != http.StatusConflict {
		t.Errorf("shared files: %d", rec.Code)
	}
}

// Nothing gives back the password of an entrypoint, nor its hash: neither the API, nor
// the audit log.
func TestThePasswordOfVisitorsStaysHidden(t *testing.T) {
	f := &fakeService{}
	h, keeper := newRemote(t, f)
	admin := as(t, h, keeper, "camille", access.Admin)
	change := `{"password":"hunter2 again","allow":["203.0.113.7"]}`
	for _, c := range []struct{ method, target, body string }{
		{"POST", "/entrypoints", `{"name":"front","entrypoint":` + change + `}`},
		{"POST", "/entrypoints?dry_run=true", `{"name":"front","entrypoint":` + change + `}`},
		{"PATCH", "/entrypoints/front", change},
		{"POST", "/entrypoints/check?entrypoint=front", change},
		{"GET", "/entrypoints", ""},
		{"GET", "/entrypoints/front", ""},
	} {
		rec := call(t, h, c.method, c.target, c.body, admin)
		if text := rec.Body.String(); rec.Code >= http.StatusBadRequest || strings.Contains(text, "hunter2") || strings.Contains(text, "$2a$") {
			t.Errorf("%s %s = %d %s", c.method, c.target, rec.Code, text)
		}
	}
	if f.entry == nil || *f.entry.Password != "hunter2 again" || (*f.entry.Allow)[0] != "203.0.113.7" {
		t.Errorf("asked for %+v", f.entry)
	}
	call(t, h, "PATCH", "/entrypoints/front", change, admin)
	if e := latest(t, keeper); e.Details["password"] != "changed" || e.Details["allow"] != `["203.0.113.7"]` {
		t.Errorf("entry = %+v", e)
	}
	call(t, h, "PATCH", "/entrypoints/front", `{"password":""}`, admin)
	if e := latest(t, keeper); e.Details["password"] != "removed" {
		t.Errorf("entry = %+v", e)
	}
	if all, _ := json.Marshal(audit(t, keeper)); strings.Contains(string(all), "hunter2") {
		t.Errorf("the log holds the password: %s", all)
	}
	for _, role := range []access.Role{access.Viewer, access.Operator} {
		if rec := call(t, h, "PATCH", "/entrypoints/front", `{"password":""}`, as(t, h, keeper, string(role), role)); rec.Code != http.StatusForbidden {
			t.Errorf("%s: %d", role, rec.Code)
		}
	}
}
