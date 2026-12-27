package api

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func (f *fakeService) Groups(context.Context) ([]core.Group, error) {
	return []core.Group{{
		Group: store.Group{Name: "lab", Config: store.GroupConfig{Isolated: true, Limits: core.Limits{VCPU: 4}}},
		Usage: core.Limits{VCPU: 1.5, Instances: 2}, Networks: []core.GroupNetwork{{Name: "group-lab", Kind: instance.VM}},
	}}, f.err
}

func (f *fakeService) Group(_ context.Context, name string) (core.Group, error) {
	_, err := f.keep("group", name)
	return core.Group{}, err
}

func (f *fakeService) CreateGroup(_ context.Context, req core.GroupRequest) (core.Group, error) {
	return core.Group{Group: store.Group{Name: req.Name}}, f.keepGroup("create", req)
}

func (f *fakeService) PlanGroup(_ context.Context, req core.GroupRequest) (core.Plan, error) {
	return core.Plan{Actions: []string{"plan"}}, f.keepGroup("plan", req)
}

func (f *fakeService) ChangeGroup(_ context.Context, req core.GroupRequest) (core.Group, []core.Operation, error) {
	return core.Group{}, []core.Operation{{ID: "o1"}}, f.keepGroup("change", req)
}

func (f *fakeService) DeleteGroup(_ context.Context, name string) error {
	_, err := f.keep("delete group", name)
	return err
}

func (f *fakeService) keepAction(what string, req core.GroupActionRequest) error {
	args := []any{req.Action, req.Name}
	if req.Timeout != nil {
		args = append(args, *req.Timeout)
	}
	_, err := f.keep(what, args...)
	return err
}

func (f *fakeService) PlanGroupAction(_ context.Context, req core.GroupActionRequest) (core.Plan, error) {
	return core.Plan{Actions: []string{"plan"}}, f.keepAction("plan", req)
}

func (f *fakeService) ActOnGroup(_ context.Context, req core.GroupActionRequest) ([]core.Operation, error) {
	return []core.Operation{{ID: "o1"}}, f.keepAction("do", req)
}

func (f *fakeService) PlanGroupCopy(_ context.Context, req core.GroupCopyRequest) (core.Plan, error) {
	_, err := f.keep("plan copy", req.Source, req.Name)
	return core.Plan{Actions: []string{"plan"}}, err
}

func (f *fakeService) CopyGroup(_ context.Context, req core.GroupCopyRequest) (core.Group, []core.Operation, error) {
	_, err := f.keep("copy", req.Source, req.Name)
	return core.Group{}, []core.Operation{{ID: "o1"}}, err
}

func (f *fakeService) keepGroup(what string, req core.GroupRequest) error {
	args := []any{req.Name}
	add := func(name string, given bool, value func() any) {
		if given {
			args = append(args, fmt.Sprintf("%s=%v", name, value()))
		}
	}
	add("pool", req.Pool != nil, func() any { return *req.Pool })
	add("vm", req.VMNetwork != nil, func() any { return *req.VMNetwork })
	add("vcpu", req.VCPU != nil, func() any { return *req.VCPU })
	add("memory", req.Memory != nil, func() any { return *req.Memory })
	add("isolated", req.Isolated != nil, func() any { return *req.Isolated })
	add("internet", req.Internet != nil, func() any { return *req.Internet })
	add("restart", req.Restart, func() any { return true })
	add("timeout", req.Timeout != nil, func() any { return *req.Timeout })
	_, err := f.keep(what+" group", args...)
	return err
}

func TestGroups(t *testing.T) {
	for _, c := range []struct {
		method, target, body string
		code                 int
		asked, answer        string
	}{
		{"GET", "/groups", "", 200, "", `"max_vcpu":4`},
		{"GET", "/groups", "", 200, "", `"networks":[{"name":"group-lab","type":"vm"}]`},
		{"GET", "/groups/lab", "", 200, "group lab", `"internet":true`},
		{"POST", "/groups", `{"name":"lab","pool":"nas","max_vcpu":2.5,"isolated":true,"internet":false}`, 201, "create group lab pool=nas vcpu=2.5 isolated=true internet=false", `"name":"lab"`},
		{"PATCH", "/groups/lab?dry_run=true", `{"vm_network":""}`, 200, "plan group lab vm=", "actions"},
		{"PATCH", "/groups/lab?restart=true&timeout=3", `{"max_memory":0}`, 202, "change group lab memory=0 restart=true timeout=3s", `"id":"o1"`},
		{"PATCH", "/groups/lab?timeout=-3", `{}`, 400, "", "timeout"},
		{"PATCH", "/groups/lab", `{"name":"other"}`, 400, "", "name"},
		{"DELETE", "/groups/lab", "", 204, "delete group lab", ""},
		{"POST", "/groups/lab/start", "", 202, "do start lab", `"id":"o1"`},
		{"POST", "/groups/lab/stop?timeout=5", "", 202, "do stop lab 5s", `"id":"o1"`},
		{"POST", "/groups/lab/restart?dry_run=true", "", 200, "plan restart lab", "actions"},
		{"POST", "/groups/lab/restart?timeout=-1", "", 400, "", "timeout"},
		{"POST", "/groups/lab/copy", `{"name":"essai"}`, 202, "copy lab essai", `"id":"o1"`},
		{"POST", "/groups/lab/copy?dry_run=true", `{"name":"essai"}`, 200, "plan copy lab essai", "actions"},
	} {
		f := &fakeService{}
		rec := do(t, newAPI(t, f), c.method, c.target, c.body)
		if rec.Code != c.code || f.request != c.asked || !strings.Contains(rec.Body.String(), c.answer) {
			t.Errorf("%s %s = %d %q %s", c.method, c.target, rec.Code, f.request, rec.Body)
		}
	}
	f := &fakeService{err: instance.Errorf(instance.CodeQuota, "full")}
	if rec := do(t, newAPI(t, f), "PATCH", "/groups/lab", `{}`); rec.Code != 409 || !strings.Contains(rec.Body.String(), "quota_exceeded") {
		t.Errorf("quota = %d %s", rec.Code, rec.Body)
	}
}
