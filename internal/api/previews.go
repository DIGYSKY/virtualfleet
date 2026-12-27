package api

import (
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
)

func toPreviews(p core.Previews) apiv1.Previews {
	out := apiv1.Previews{
		Enabled: p.On, Domain: p.Domain, Max: p.Most, Days: p.Days, Variables: mapSlice(p.Names, same), Missing: mapSlice(p.Missing, same), Group: p.Group,
		Error: p.Error, LookedAt: optionalTime(p.LookedAt), Certificate: toCertificate(p.Certificate),
		Items: mapSlice(p.Items, func(i core.PullPreview) apiv1.PullRequest {
			one := apiv1.PullRequest{
				Number: i.Number, Title: i.Title, Author: i.Author, Url: i.URL, Branch: i.Branch, Commit: i.Commit, Fork: i.Fork, UpdatedAt: i.UpdatedAt,
				Address: i.Address, Until: optionalTime(i.Until), Reason: apiv1.PullRequestReason(i.Reason), Problem: i.Problem,
			}
			if i.App != nil {
				one.App = new(toApp(*i.App))
			}
			return one
		}),
	}
	if p.Subdomain != nil {
		out.Subdomain = new(toSubdomain(*p.Subdomain))
	}
	return out
}

func (h *handler) GetPreviews(w http.ResponseWriter, r *http.Request, name string) {
	p, err := h.service.Previews(r.Context(), name)
	answer(h, w, http.StatusOK, p, err, toPreviews)
}

func (h *handler) ChangePreviews(w http.ResponseWriter, r *http.Request, name string) {
	var body apiv1.PreviewsChange
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	entry := note(w)
	if body.Enabled != nil {
		entry.details("enabled", strconv.FormatBool(*body.Enabled))
	}
	if body.Domain != nil {
		entry.details("domain", *body.Domain)
	}
	for key, value := range map[string]*int{"max": body.Max, "days": body.Days} {
		if value != nil {
			entry.details(key, strconv.Itoa(*value))
		}
	}
	if len(body.Variables) > 0 { // never the values
		entry.details("variables", strings.Join(slices.Sorted(maps.Keys(body.Variables)), ", "))
	}
	p, err := h.service.ChangePreviews(r.Context(), name, core.PreviewsRequest{
		On: body.Enabled, Domain: body.Domain, Most: body.Max, Days: body.Days, Values: body.Variables,
	})
	answer(h, w, http.StatusOK, p, err, toPreviews)
}

func (h *handler) StartPreview(w http.ResponseWriter, r *http.Request, name string, number apiv1.PullNumber) {
	note(w).details("pull_request", strconv.Itoa(number))
	p, err := h.service.StartPreview(r.Context(), name, number)
	answer(h, w, http.StatusOK, p, err, toPreviews)
}

func (h *handler) DeletePreview(w http.ResponseWriter, r *http.Request, name string, number apiv1.PullNumber) {
	note(w).details("pull_request", strconv.Itoa(number))
	h.answerGone(w, h.service.DeletePreview(r.Context(), name, number))
}

func toPreviewsPassword(password string) apiv1.PreviewsPassword {
	return apiv1.PreviewsPassword{Password: password}
}

func (h *handler) GetPreviewsPassword(w http.ResponseWriter, r *http.Request, name string) {
	password, err := h.service.PreviewsPassword(r.Context(), name)
	answer(h, w, http.StatusOK, password, err, toPreviewsPassword)
}

func (h *handler) SetPreviewsPassword(w http.ResponseWriter, r *http.Request, name string) {
	var body apiv1.PreviewsPassword
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	password, err := h.service.SetPreviewsPassword(r.Context(), name, body.Password)
	answer(h, w, http.StatusOK, password, err, toPreviewsPassword)
}
