package api

import (
	"cmp"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func toPreviewKind(k store.PreviewKind) apiv1.PreviewKind {
	return cmp.Or(apiv1.PreviewKind(k), apiv1.PreviewKindPull)
}

func toPreviews(p core.Previews) apiv1.Previews {
	out := apiv1.Previews{
		Enabled: p.On, Domain: p.Domain, Max: p.Most, Days: p.Days, Variables: mapSlice(p.Names, same), Missing: mapSlice(p.Missing, same), Group: p.Group,
		Databases: mapSlice(p.Databases, func(d core.PreviewDatabase) apiv1.PreviewDatabase {
			return apiv1.PreviewDatabase{
				Name: d.Name, Engine: string(d.Engine), Mode: apiv1.PreviewDatabaseMode(d.Mode), From: d.From, Renew: d.Renew, Script: d.Script, Clean: d.Clean, Limit: d.Limit,
			}
		}),
		Triggers: apiv1.PreviewTriggers{
			Pulls: !p.Triggers.NoPulls, Drafts: !p.Triggers.NoDrafts, Label: p.Triggers.Label, Branches: mapSlice(p.Triggers.Branches, same), Tags: p.Triggers.Tags,
			Follow: !p.Triggers.OnDemand,
		},
		Error: p.Error, LookedAt: optionalTime(p.LookedAt), Certificate: toCertificate(p.Certificate),
		Items: mapSlice(p.Items, func(i core.PullPreview) apiv1.PullRequest {
			one := apiv1.PullRequest{
				Key: i.Key(), Kind: toPreviewKind(i.Kind), Manual: i.Manual, Waiting: i.Waiting, Number: i.Number, Title: i.Title, Author: i.Author, Url: i.URL, Branch: i.Branch, Commit: i.Commit, Fork: i.Fork, UpdatedAt: i.UpdatedAt,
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
	var triggers core.PreviewTriggersRequest
	if t := body.Triggers; t != nil {
		triggers = core.PreviewTriggersRequest{Pulls: t.Pulls, Drafts: t.Drafts, Label: t.Label, Branches: t.Branches, Tags: t.Tags, Follow: t.Follow}
		for key, value := range map[string]*bool{"pulls": t.Pulls, "drafts": t.Drafts, "follow": t.Follow} {
			if value != nil {
				entry.details(key, strconv.FormatBool(*value))
			}
		}
		for key, value := range map[string]*string{"label": t.Label, "tags": t.Tags} {
			if value != nil {
				entry.details(key, *value)
			}
		}
		if t.Branches != nil {
			entry.details("branches", strings.Join(*t.Branches, ", "))
		}
	}
	if len(body.Variables) > 0 { // never the values
		entry.details("variables", strings.Join(slices.Sorted(maps.Keys(body.Variables)), ", "))
	}
	var databases []core.PreviewDatabaseRequest
	for _, d := range body.Databases {
		one := core.PreviewDatabaseRequest{Name: d.Name, From: d.From, Renew: d.Renew, Script: d.Script, Clean: d.Clean, Limit: d.Limit}
		how := "changed"
		if d.Mode != nil {
			one.Mode, how = new(store.PreviewData(*d.Mode)), string(*d.Mode)
		}
		entry.details("database "+d.Name, how)
		databases = append(databases, one)
	}
	p, err := h.service.ChangePreviews(r.Context(), name, core.PreviewsRequest{
		Databases: databases, Triggers: triggers, On: body.Enabled, Domain: body.Domain, Most: body.Max, Days: body.Days, Values: body.Variables,
	})
	answer(h, w, http.StatusOK, p, err, toPreviews)
}

func (h *handler) CreatePreview(w http.ResponseWriter, r *http.Request, name string) {
	var body apiv1.PreviewStart
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	entry := note(w)
	for key, value := range map[string]string{"branch": body.Branch, "tag": body.Tag, "commit": body.Commit} {
		if value != "" {
			entry.details(key, value)
		}
	}
	p, err := h.service.CreatePreview(r.Context(), name, core.PreviewStart{Branch: body.Branch, Tag: body.Tag, Commit: body.Commit})
	answer(h, w, http.StatusOK, p, err, toPreviews)
}

func (h *handler) StartPreview(w http.ResponseWriter, r *http.Request, name string, key apiv1.PreviewKey, params apiv1.StartPreviewParams) {
	entry := note(w)
	entry.details("preview", key)
	if params.Fresh {
		entry.details("fresh", "true")
	}
	p, err := h.service.StartPreview(r.Context(), name, key, params.Fresh)
	answer(h, w, http.StatusOK, p, err, toPreviews)
}

func (h *handler) DeletePreview(w http.ResponseWriter, r *http.Request, name string, key apiv1.PreviewKey) {
	note(w).details("preview", key)
	h.answerGone(w, h.service.DeletePreview(r.Context(), name, key))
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
