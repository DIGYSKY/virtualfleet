package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/nodebridge"
)

var someBridges = core.BridgeList{
	Items: []core.NodeBridge{{Bridge: nodebridge.Bridge{Name: "vfbr0", Card: "enp1s0", Manager: "ifupdown", Since: someTime}, Networks: []string{"lan"}}},
	Trial: &nodebridge.Trial{Action: nodebridge.Create, Bridge: "vfbr1", Card: "enp2s0", Phase: nodebridge.Waiting},
}

func (f *fakeService) bridges(words string, args ...any) (core.BridgeList, error) {
	_, err := f.keep(words, args...)
	out := someBridges
	trial := *out.Trial
	trial.Deadline = time.Now().Add(time.Minute)
	out.Trial = &trial
	return out, err
}

func (f *fakeService) Bridges(context.Context) (core.BridgeList, error) { return f.bridges("bridges") }

func (f *fakeService) PlanBridge(_ context.Context, card string) (core.Plan, error) {
	return f.keep("plan bridge", card)
}

func (f *fakeService) CreateBridge(_ context.Context, card string, _ bool) (core.BridgeList, error) {
	return f.bridges("create bridge", card)
}

func (f *fakeService) PlanRemoveBridge(_ context.Context, name string) (core.Plan, error) {
	return f.keep("plan remove bridge", name)
}

func (f *fakeService) RemoveBridge(_ context.Context, name string) (core.BridgeList, error) {
	return f.bridges("remove bridge", name)
}

func (f *fakeService) SettleBridge(_ context.Context, name string, keep bool) (core.BridgeList, error) {
	return f.bridges("settle bridge", name, keep)
}

func TestBridges(t *testing.T) {
	for _, c := range []struct {
		method, path, body string
		status             int
		request            string
	}{
		{"GET", "/bridges", "", http.StatusOK, "bridges"},
		{"POST", "/bridges?dry_run=true", `{"card":"enp1s0"}`, http.StatusOK, "plan bridge enp1s0"},
		{"POST", "/bridges", `{"card":"enp1s0"}`, http.StatusAccepted, "create bridge enp1s0"},
		{"DELETE", "/bridges/vfbr0?dry_run=true", "", http.StatusOK, "plan remove bridge vfbr0"},
		{"DELETE", "/bridges/vfbr0", "", http.StatusAccepted, "remove bridge vfbr0"},
		{"POST", "/bridges/vfbr0/keep", "", http.StatusOK, "settle bridge vfbr0 true"},
		{"POST", "/bridges/vfbr0/undo", "", http.StatusOK, "settle bridge vfbr0 false"},
	} {
		service := &fakeService{}
		rec := do(t, newAPI(t, service), c.method, c.path, c.body)
		if rec.Code != c.status || service.request != c.request {
			t.Errorf("%s %s = %d %s, asked %q", c.method, c.path, rec.Code, rec.Body, service.request)
		}
	}
	rec := do(t, newAPI(t, &fakeService{}), "GET", "/bridges", "")
	for _, want := range []string{`"networks":["lan"]`, `"phase":"waiting"`, `"remaining":5`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("no %s in %s", want, rec.Body)
		}
	}
}
