package api

import (
	"net/http"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/recipe"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func toScript(s core.Script) apiv1.Script {
	return apiv1.Script{
		Name: s.Name, Description: s.Description, Text: s.Body, ChangedAt: s.ChangedAt,
		Inputs: mapSlice(s.Inputs, toScriptInput),
	}
}

func toScriptInput(i recipe.Input) apiv1.ScriptInput {
	return apiv1.ScriptInput{Name: i.Name, Description: i.About, Default: i.Default, Required: !i.Optional, Secret: i.Secret}
}

func toScriptRun(r store.Run) apiv1.ScriptRun {
	return apiv1.ScriptRun{
		Number: r.Number, Script: r.Script, Status: apiv1.ScriptRunStatus(r.Status), Error: r.Error,
		StartedAt: optionalTime(r.StartedAt), FinishedAt: optionalTime(r.FinishedAt),
	}
}

func (h *handler) ListScripts(w http.ResponseWriter, r *http.Request) {
	items, err := h.service.Scripts(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	out := apiv1.ScriptList{Items: mapSlice(items, toScript)}
	if isAgent(r.Context()) {
		for i := range out.Items {
			out.Items[i].Text = hidden
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) SetScript(w http.ResponseWriter, r *http.Request, name string) {
	var body apiv1.ScriptChange
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	kept, err := h.service.PutScript(r.Context(), store.Script{Name: name, Description: body.Description, Body: body.Text})
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toScript(kept))
}

func (h *handler) DeleteScript(w http.ResponseWriter, r *http.Request, name string, p apiv1.DeleteScriptParams) {
	if p.DryRun {
		plan, err := h.service.PlanDeleteScript(r.Context(), name)
		h.answerPlan(w, plan, err)
		return
	}
	h.answerGone(w, h.service.DeleteScript(r.Context(), name))
}

func (h *handler) RetryScripts(w http.ResponseWriter, r *http.Request, name string) {
	runs, err := h.service.RetryScripts(r.Context(), name)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, apiv1.ScriptRunList{Items: mapSlice(runs, toScriptRun)})
}

func (h *handler) GetScriptLog(w http.ResponseWriter, r *http.Request, name string, number int, p apiv1.GetScriptLogParams) {
	h.sendLog(w, r, name, number, p.Follow, h.service.ScriptLog)
}
