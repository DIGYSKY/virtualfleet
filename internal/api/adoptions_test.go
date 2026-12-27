package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func (f *fakeService) PlanAdoption(_ context.Context, req core.AdoptionRequest) (core.AdoptionPlan, error) {
	_, err := f.keep("plan adoption", req)
	return core.AdoptionPlan{Group: "home", Pause: 1500 * time.Millisecond, Items: []core.AdoptionItem{{
		Name: "vpn_1", As: "vpn", Adoptable: instance.Adoptable{Kind: instance.Container, Spec: instance.Spec{Env: map[string]string{"KEY": "hunter2"}}},
	}}}, err
}

func (f *fakeService) Adopt(_ context.Context, req core.AdoptionRequest) (core.Adoption, error) {
	_, err := f.keep("adopt", req)
	return adoption, err
}

func (f *fakeService) Adoptions(context.Context) ([]core.Adoption, error) { return nil, f.err }

func (f *fakeService) Adoption(context.Context, string) (core.Adoption, error) {
	return adoption, f.err
}

func (f *fakeService) RetryAdoption(_ context.Context, id string) (core.Adoption, error) {
	_, err := f.keep("retry", id)
	return adoption, err
}

func (f *fakeService) UndoAdoption(_ context.Context, id string) (core.Adoption, error) {
	_, err := f.keep("undo", id)
	return adoption, err
}

var adoption = core.Adoption{
	Adoption: store.Adoption{ID: "a1", Group: "home", Items: []store.Adopted{
		{InstanceID: "1", Name: "vpn", Kind: instance.Container, Step: instance.Adopt},
		{InstanceID: "2", Name: "media", Kind: instance.Container},
	}},
	Status: core.AdoptionRunning, Doing: map[string]instance.Action{"2": instance.Adopt},
}

func TestAdoptions(t *testing.T) {
	f := &fakeService{}
	h := newAPI(t, f)
	body := `{"instances":[{"name":"vpn_1","type":"ctr","as":"vpn"}],"group":"home","restart":true}`
	plan := do(t, h, http.MethodPost, "/adoptions/check", body)
	if plan.Code != http.StatusOK || !strings.Contains(plan.Body.String(), `"variables":1`) || !strings.Contains(plan.Body.String(), `"pause":2`) {
		t.Errorf("plan = %d %s", plan.Code, plan.Body)
	}
	if strings.Contains(plan.Body.String(), "hunter2") {
		t.Error("the plan shows a secret")
	}
	if strings.Contains(plan.Body.String(), "null") {
		t.Errorf("null in %s", plan.Body)
	}
	begun := do(t, h, http.MethodPost, "/adoptions", body)
	if begun.Code != http.StatusAccepted || !strings.Contains(begun.Body.String(), `"adopted"`) || !strings.Contains(begun.Body.String(), `"adopting"`) {
		t.Errorf("adopt = %d %s", begun.Code, begun.Body)
	}
	for path, method := range map[string]string{"/adoptions/a1/retry": http.MethodPost, "/adoptions/a1/undo": http.MethodPost} {
		if got := do(t, h, method, path, ""); got.Code != http.StatusAccepted {
			t.Errorf("%s = %d %s", path, got.Code, got.Body)
		}
	}
	for path, want := range map[string]string{"/adoptions": `"items":[]`, "/adoptions/a1": `"id":"a1"`} {
		if got := do(t, h, http.MethodGet, path, ""); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), want) {
			t.Errorf("%s = %d %s", path, got.Code, got.Body)
		}
	}
	if got := do(t, h, http.MethodPost, "/adoptions", `{"instances":[{"name":"x","type":"pod"}]}`); got.Code != http.StatusBadRequest {
		t.Errorf("unknown type = %d", got.Code)
	}
}
