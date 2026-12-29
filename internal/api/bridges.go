package api

import (
	"net/http"
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/nodebridge"
)

func toBridges(l core.BridgeList) apiv1.BridgeList {
	out := apiv1.BridgeList{Items: mapSlice(l.Items, func(b core.NodeBridge) apiv1.Bridge {
		return apiv1.Bridge{Name: b.Name, Card: b.Card, Manager: b.Manager, Files: list(b.Files), Networks: list(b.Networks), CreatedAt: b.Since}
	})}
	if t := l.Trial; t != nil {
		out.Trial = &apiv1.BridgeTrial{
			Bridge: t.Bridge, Card: t.Card, Action: apiv1.BridgeTrialAction(t.Action), Phase: apiv1.BridgeTrialPhase(t.Phase), Reason: t.Reason, Cause: apiv1.BridgeTrialCause(t.Cause),
		}
		if t.Phase == nodebridge.Waiting {
			out.Trial.Remaining = max(0, int(time.Until(t.Deadline).Seconds()))
		}
	}
	return out
}

func (h *handler) answerBridges(w http.ResponseWriter, status int, l core.BridgeList, err error) {
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, status, toBridges(l))
}

func (h *handler) ListBridges(w http.ResponseWriter, r *http.Request) {
	l, err := h.service.Bridges(r.Context())
	h.answerBridges(w, http.StatusOK, l, err)
}

func (h *handler) CreateBridge(w http.ResponseWriter, r *http.Request, p apiv1.CreateBridgeParams) {
	var body apiv1.BridgeCreate
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).entry.Target = body.Card
	if p.DryRun {
		plan, err := h.service.PlanBridge(r.Context(), body.Card)
		h.answerPlan(w, plan, err)
		return
	}
	l, err := h.service.CreateBridge(r.Context(), body.Card, body.AcceptFirewall)
	h.answerBridges(w, http.StatusAccepted, l, err)
}

func (h *handler) DeleteBridge(w http.ResponseWriter, r *http.Request, name string, p apiv1.DeleteBridgeParams) {
	if p.DryRun {
		plan, err := h.service.PlanRemoveBridge(r.Context(), name)
		h.answerPlan(w, plan, err)
		return
	}
	l, err := h.service.RemoveBridge(r.Context(), name)
	h.answerBridges(w, http.StatusAccepted, l, err)
}

func (h *handler) KeepBridge(w http.ResponseWriter, r *http.Request, name string) {
	l, err := h.service.SettleBridge(r.Context(), name, true)
	h.answerBridges(w, http.StatusOK, l, err)
}

func (h *handler) UndoBridge(w http.ResponseWriter, r *http.Request, name string) {
	l, err := h.service.SettleBridge(r.Context(), name, false)
	h.answerBridges(w, http.StatusOK, l, err)
}
