package api

import (
	"math"
	"net/http"
	"strings"
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func wholeSeconds(d time.Duration) int { return int(math.Ceil(d.Seconds())) }

func toAdoptionPlan(p core.AdoptionPlan) apiv1.AdoptionPlan {
	return apiv1.AdoptionPlan{
		Group: p.Group, Pause: wholeSeconds(p.Pause),
		Items: mapSlice(p.Items, toAdoptionItem),
		Problems: mapSlice(p.Problems, func(p core.AdoptionProblem) apiv1.AdoptionProblem {
			return apiv1.AdoptionProblem{Code: apiv1.AdoptionProblemCode(p.Code), Instance: p.Instance, Other: p.Other, Message: p.Message}
		}),
		Projects: mapSlice(p.Projects, func(c core.ComposeProject) apiv1.ComposeProject {
			return apiv1.ComposeProject{Name: c.Name, Files: list(c.Files), Rest: list(c.Rest)}
		}),
	}
}

// toAdoptionItem leaves out the values of the variables, which may be secrets.
func toAdoptionItem(i core.AdoptionItem) apiv1.AdoptionItem {
	return apiv1.AdoptionItem{
		Name: i.Name, As: i.As, Type: apiv1.InstanceType(i.Kind), Project: i.Project, Recreated: i.Recreated, Running: i.Origin.Running,
		Pause: wholeSeconds(i.Pause), Holder: i.Holder, Sharers: list(i.Sharers), Variables: len(i.Spec.Env), Networks: list(i.Networks),
		Volumes: mapSlice(i.Volumes, toMount), Owned: i.Owned, Ports: mapSlice(i.Spec.Ports, toPort),
		Image: i.Spec.Image, ImageMoved: i.ImageMoved, Lost: i.Lost, LostCount: i.LostCount, Warning: i.Warning,
	}
}

func toAdoption(a core.Adoption) apiv1.Adoption {
	return apiv1.Adoption{
		Id: a.ID, Group: a.Group, Status: apiv1.AdoptionStatus(a.Status), Undoing: a.Goal == store.ToUndo, CanUndo: a.CanUndo,
		Actor: toActor(a.Actor), CreatedAt: a.CreatedAt, FinishedAt: optionalTime(a.FinishedAt),
		Items: mapSlice(a.Items, func(i store.Adopted) apiv1.AdoptionStep {
			return apiv1.AdoptionStep{
				Name: i.Name, Former: i.Origin.Name, Type: apiv1.InstanceType(i.Kind), Recreated: i.Origin.Recreated,
				Status: stepOf(i.Step, a.Doing[i.InstanceID]), Failure: i.Failure,
			}
		}),
	}
}

func stepOf(last, doing instance.Action) apiv1.AdoptionStepStatus {
	switch doing {
	case instance.Adopt:
		return apiv1.StepAdopting
	case instance.Settle:
		return apiv1.StepSettling
	case instance.Release:
		return apiv1.StepReleasing
	}
	switch last {
	case instance.Adopt:
		return apiv1.StepAdopted
	case instance.Settle:
		return apiv1.StepSettled
	case instance.Release:
		return apiv1.StepReleased
	}
	return apiv1.StepWaiting
}

func (h *handler) readAdoption(w http.ResponseWriter, r *http.Request) (core.AdoptionRequest, error) {
	var body apiv1.AdoptionCreate
	if err := readJSON(w, r, &body); err != nil {
		return core.AdoptionRequest{}, err
	}
	req := core.AdoptionRequest{Group: body.Group, Restart: body.Restart}
	names := make([]string, 0, len(body.Instances))
	for _, c := range body.Instances {
		if err := checkType(c.Type); err != nil {
			return req, err
		}
		req.Instances = append(req.Instances, core.AdoptionChoice{Name: c.Name, Kind: instance.Kind(c.Type), As: c.As})
		names = append(names, c.Name)
	}
	note(w).entry.Target = strings.Join(names, ", ")
	if body.Group != "" {
		note(w).details("group", body.Group)
	}
	return req, nil
}

func (h *handler) CheckAdoption(w http.ResponseWriter, r *http.Request) {
	req, err := h.readAdoption(w, r)
	if err != nil {
		h.fail(w, err)
		return
	}
	plan, err := h.service.PlanAdoption(r.Context(), req)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAdoptionPlan(plan))
}

func (h *handler) AdoptInstances(w http.ResponseWriter, r *http.Request) {
	req, err := h.readAdoption(w, r)
	if err != nil {
		h.fail(w, err)
		return
	}
	a, err := h.service.Adopt(r.Context(), req)
	h.answerAdoption(w, http.StatusAccepted, a, err)
}

func (h *handler) answerAdoption(w http.ResponseWriter, status int, a core.Adoption, err error) {
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, status, toAdoption(a))
}

func (h *handler) ListAdoptions(w http.ResponseWriter, r *http.Request) {
	found, err := h.service.Adoptions(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.AdoptionList{Items: mapSlice(found, toAdoption)})
}

func (h *handler) GetAdoption(w http.ResponseWriter, r *http.Request, id string) {
	a, err := h.service.Adoption(r.Context(), id)
	h.answerAdoption(w, http.StatusOK, a, err)
}

func (h *handler) RetryAdoption(w http.ResponseWriter, r *http.Request, id string) {
	a, err := h.service.RetryAdoption(r.Context(), id)
	noteAdoption(w, a)
	h.answerAdoption(w, http.StatusAccepted, a, err)
}

func (h *handler) UndoAdoption(w http.ResponseWriter, r *http.Request, id string) {
	a, err := h.service.UndoAdoption(r.Context(), id)
	noteAdoption(w, a)
	h.answerAdoption(w, http.StatusAccepted, a, err)
}

func noteAdoption(w http.ResponseWriter, a core.Adoption) {
	names := make([]string, 0, len(a.Items))
	for _, i := range a.Items {
		names = append(names, i.Name)
	}
	note(w).entry.Target = strings.Join(names, ", ")
}
