package api

import (
	"context"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func (f *fakeService) Snapshots(_ context.Context, name string) ([]core.Snapshot, error) {
	_, err := f.keep("snapshots", name)
	return []core.Snapshot{{Snapshot: store.Snapshot{Name: "before"}, Instance: "web", Status: core.SnapshotReady, Frozen: true}}, err
}

func (f *fakeService) AddSnapshot(_ context.Context, req core.SnapshotRequest) (core.Operation, error) {
	_, err := f.keep("add snapshot", req)
	return core.Operation{ID: "o1", Action: instance.Snapshot, Instance: "web"}, err
}

func (f *fakeService) PlanDeleteSnapshot(_ context.Context, req core.SnapshotRequest) (core.Plan, error) {
	return f.keep("plan delete snapshot", req)
}

func (f *fakeService) DeleteSnapshot(_ context.Context, req core.SnapshotRequest) (core.Operation, error) {
	_, err := f.keep("delete snapshot", req)
	return core.Operation{ID: "o1", Action: instance.DropSnapshot, Instance: "web"}, err
}

func (f *fakeService) PlanRevert(_ context.Context, req core.SnapshotRequest) (core.Plan, error) {
	return f.keep("plan revert", req)
}

func (f *fakeService) RevertSnapshot(_ context.Context, req core.SnapshotRequest) (core.Operation, error) {
	_, err := f.keep("revert", req)
	return core.Operation{ID: "o1", Action: instance.Revert, Instance: "web"}, err
}

func TestSnapshots(t *testing.T) {
	for _, c := range []struct {
		method, target, body string
		code                 int
		asked, answer        string
	}{
		{"GET", "/snapshots", "", 200, "snapshots", `"needed_by":[]`},
		{"GET", "/snapshots?instance=web", "", 200, "snapshots web", `"status":"ready"`},
		{"POST", "/instances/web/snapshots", `{"name":"before"}`, 202, "add snapshot {web before false false}", `"action":"snapshot"`},
		{"POST", "/instances/web/snapshots", `{"memory":true}`, 400, "", "memory"},
		{"DELETE", "/instances/web/snapshots/before?dry_run=true", "", 200, "plan delete snapshot {web before false false}", "actions"},
		{"DELETE", "/instances/web/snapshots/before", "", 202, "delete snapshot {web before false false}", `"action":"drop-snapshot"`},
		{"POST", "/instances/web/snapshots/before/revert?dry_run=true", `{}`, 200, "plan revert {web before false false}", "actions"},
		{"POST", "/instances/web/snapshots/before/revert", `{"safety":false,"restart":true}`, 202, "revert {web before true true}", `"action":"revert"`},
	} {
		f := &fakeService{}
		rec := do(t, newAPI(t, f), c.method, c.target, c.body)
		if rec.Code != c.code || f.request != c.asked || !strings.Contains(rec.Body.String(), c.answer) {
			t.Errorf("%s %s = %d %q %s", c.method, c.target, rec.Code, f.request, rec.Body)
		}
	}
}
