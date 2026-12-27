package api

import (
	"net/http"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
)

func toSnapshot(s core.Snapshot) apiv1.Snapshot {
	return apiv1.Snapshot{
		Name: s.Name, Instance: s.Instance, Status: apiv1.SnapshotStatus(s.Status), Auto: s.Auto, Frozen: s.Frozen, Off: s.Off,
		Parent: s.Parent, Current: s.Current, NeededBy: list(s.NeededBy), CreatedAt: s.CreatedAt, ExpiresAt: optionalTime(s.ExpiresAt),
	}
}

func (h *handler) ListSnapshots(w http.ResponseWriter, r *http.Request, p apiv1.ListSnapshotsParams) {
	items, err := h.service.Snapshots(r.Context(), p.Instance)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.SnapshotList{Items: mapSlice(items, toSnapshot)})
}

func (h *handler) AddSnapshot(w http.ResponseWriter, r *http.Request, name string) {
	var body apiv1.SnapshotCreate
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).details("snapshot", body.Name)
	op, err := h.service.AddSnapshot(r.Context(), core.SnapshotRequest{Instance: name, Name: body.Name})
	h.answerOperation(w, op, err)
}

func (h *handler) DeleteSnapshot(w http.ResponseWriter, r *http.Request, name, snapshot string, p apiv1.DeleteSnapshotParams) {
	req := core.SnapshotRequest{Instance: name, Name: snapshot}
	if p.DryRun {
		plan, err := h.service.PlanDeleteSnapshot(r.Context(), req)
		h.answerPlan(w, plan, err)
		return
	}
	note(w).details("snapshot", snapshot)
	op, err := h.service.DeleteSnapshot(r.Context(), req)
	h.answerOperation(w, op, err)
}

func (h *handler) RevertSnapshot(w http.ResponseWriter, r *http.Request, name, snapshot string, p apiv1.RevertSnapshotParams) {
	var body apiv1.SnapshotRevert
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	req := core.SnapshotRequest{Instance: name, Name: snapshot, NoSafety: body.Safety != nil && !*body.Safety, Restart: body.Restart}
	if p.DryRun {
		plan, err := h.service.PlanRevert(r.Context(), req)
		h.answerPlan(w, plan, err)
		return
	}
	note(w).details("snapshot", snapshot)
	if req.NoSafety {
		note(w).details("safety", "false")
	}
	op, err := h.service.RevertSnapshot(r.Context(), req)
	h.answerOperation(w, op, err)
}
