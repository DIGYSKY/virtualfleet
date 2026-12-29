package api

import (
	"net/http"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/sharing"
)

func (h *handler) GetSharing(w http.ResponseWriter, r *http.Request) {
	s, err := h.service.Sharing(r.Context())
	h.answerSharing(w, s, err)
}

func (h *handler) ChangeSharing(w http.ResponseWriter, r *http.Request) {
	var body apiv1.SharingChange
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).changed(body)
	s, err := h.service.ChangeSharing(r.Context(), core.SharingChange{Stats: body.Statistics, Errors: body.Errors})
	h.answerSharing(w, s, err)
}

func (h *handler) answerSharing(w http.ResponseWriter, s core.Sharing, err error) {
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.Sharing{
		Statistics: apiv1.SharingStatistics(s.Stats), Errors: s.Errors, Ask: s.Ask, Published: s.Published, Site: s.Site,
		Report: apiv1.StatisticsReport{
			Format: s.Report.Format, Version: s.Report.Version, System: s.Report.System, Architecture: s.Report.Architecture,
			Vms: s.Report.VMs, Containers: s.Report.Containers, Apps: s.Report.Apps, Features: s.Report.Features, First: s.Report.First,
		},
		Problem: apiv1.ProblemReport{
			Format: s.Example.Format, Version: s.Example.Version, System: s.Example.System, Architecture: s.Example.Architecture,
			Kind: s.Example.Kind, Where: s.Example.Where,
		},
		SentAt: optionalTime(s.SentAt), Error: s.Error, Installations: s.Installations,
	})
}

func (h *handler) DraftReport(w http.ResponseWriter, r *http.Request) {
	d, err := h.service.DraftReport(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.ReportDraft{Version: d.Version, System: d.System, Architecture: d.Architecture, Details: d.Details})
}

// SendReport sends what a person read. The audit log says that it happened, not what it holds.
func (h *handler) SendReport(w http.ResponseWriter, r *http.Request) {
	var body apiv1.Report
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	err := h.service.SendReport(r.Context(), sharing.Report{Message: body.Message, Details: body.Details, Email: body.Email, Language: string(body.Language)})
	if err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
