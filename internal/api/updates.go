package api

import (
	"net/http"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
)

func (h *handler) GetUpdates(w http.ResponseWriter, r *http.Request) {
	updates, err := h.service.Updates(r.Context())
	h.answerUpdates(w, r, http.StatusOK, updates, err)
}

func (h *handler) CheckUpdates(w http.ResponseWriter, r *http.Request) {
	updates, err := h.service.CheckUpdates(r.Context())
	h.answerUpdates(w, r, http.StatusOK, updates, err)
}

func (h *handler) InstallUpdate(w http.ResponseWriter, r *http.Request, p apiv1.InstallUpdateParams) {
	var body apiv1.UpdateInstall
	actor, ok := h.forSelf(w, r, &body)
	if !ok {
		return
	}
	note(w).entry.Target = body.Version
	plan, err := h.service.PlanUpdate(r.Context(), body.Version)
	if p.DryRun {
		h.answerPlan(w, plan, err)
		return
	}
	if err == nil { // a code only serves once: not for what is refused anyway
		err = h.keeper.Confirm(r.Context(), actor.AccountID, body.Password, body.Code)
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	updates, err := h.service.InstallUpdate(r.Context(), body.Version)
	h.answerUpdates(w, r, http.StatusAccepted, updates, err)
}

func (h *handler) answerUpdates(w http.ResponseWriter, r *http.Request, status int, u core.Updates, err error) {
	if err != nil {
		h.fail(w, err)
		return
	}
	out := apiv1.Updates{
		Version: u.Version, Commit: u.Commit, Published: u.Published, Latest: u.Latest, Available: u.Available,
		Repository: u.Repository, Automatic: u.Automatic, CheckedAt: optionalTime(u.CheckedAt), Error: u.Error, Installable: u.Installable,
	}
	if a := u.Attempt; a != nil {
		out.Attempt = &apiv1.UpdateAttempt{
			From: a.From, To: a.To, Phase: apiv1.UpdateAttemptPhase(a.Phase), Cause: apiv1.UpdateAttemptCause(a.Cause),
			StartedAt: a.Started, EndedAt: optionalTime(a.Ended),
		}
		// What apt says may name the machines of the network.
		if actor, _ := access.Of(r.Context()); actor.Role.Allows(access.Admin) && actor.Kind != access.Agent {
			out.Attempt.Message = a.Message
		}
	}
	writeJSON(w, status, out)
}
