package api

import (
	"errors"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
)

func toSecret(s core.Secret) apiv1.SharedSecret {
	return apiv1.SharedSecret{
		Group: s.Group, Name: s.Name, Description: s.Description, CreatedAt: s.CreatedAt, ChangedAt: s.ChangedAt,
		Uses: mapSlice(s.Uses, func(u core.SecretUse) apiv1.SharedSecretUse {
			return apiv1.SharedSecretUse{Instance: u.Instance, App: u.App, Variables: list(u.Variables), Files: u.Files, Stale: u.Stale}
		}),
	}
}

func (h *handler) ListSecrets(w http.ResponseWriter, r *http.Request, p apiv1.ListSecretsParams) {
	list, err := h.service.Secrets(r.Context(), p.Group)
	answer(h, w, http.StatusOK, list, err, func(list []core.Secret) apiv1.SharedSecretList {
		return apiv1.SharedSecretList{Items: mapSlice(list, toSecret)}
	})
}

func (h *handler) CreateSecret(w http.ResponseWriter, r *http.Request, name string) {
	var body apiv1.SharedSecretCreate
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).entry.Target = name + "/" + body.Name
	if body.Description != "" {
		note(w).details("description", body.Description)
	}
	s, err := h.service.CreateSecret(r.Context(), core.SecretRequest{Group: name, Name: body.Name, Value: &body.Value, Description: &body.Description})
	answer(h, w, http.StatusCreated, s, err, toSecret)
}

func (h *handler) GetSecret(w http.ResponseWriter, r *http.Request, name, secret string) {
	s, err := h.service.Secret(r.Context(), name, secret)
	answer(h, w, http.StatusOK, s, err, toSecret)
}

func (h *handler) ChangeSecret(w http.ResponseWriter, r *http.Request, name, secret string) {
	var body apiv1.SharedSecretChange
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	if body.Value != nil {
		note(w).details("value", "changed")
	}
	if body.Description != nil {
		note(w).details("description", *body.Description)
	}
	s, err := h.service.ChangeSecret(r.Context(), core.SecretRequest{Group: name, Name: secret, Value: body.Value, Description: body.Description})
	answer(h, w, http.StatusOK, s, err, toSecret)
}

func (h *handler) DeleteSecret(w http.ResponseWriter, r *http.Request, name, secret string) {
	h.answerGone(w, h.service.DeleteSecret(r.Context(), name, secret))
}

func (h *handler) ReadSecret(w http.ResponseWriter, r *http.Request, name, secret string) {
	w.Header().Set("Cache-Control", "no-store")
	value, err := h.service.SecretValue(r.Context(), name, secret)
	answer(h, w, http.StatusOK, value, err, func(value string) apiv1.SharedSecretValue { return apiv1.SharedSecretValue{Value: value} })
}

func (h *handler) RelaunchSecret(w http.ResponseWriter, r *http.Request, name, secret string, p apiv1.RelaunchSecretParams) {
	var body apiv1.SecretRelaunch
	if r.ContentLength != 0 {
		if err := readJSON(w, r, &body); err != nil && !errors.Is(err, io.EOF) {
			h.fail(w, err)
			return
		}
	}
	req := core.RelaunchRequest{Group: name, Name: secret, Restart: p.Restart}
	for key, list := range map[string]*[]string{"instances": body.Instances, "apps": body.Apps} {
		if list != nil {
			note(w).details(key, strings.Join(*list, ", "))
		}
	}
	if body.Instances != nil {
		req.Instances = append([]string{}, *body.Instances...)
	}
	if body.Apps != nil {
		req.Apps = append([]string{}, *body.Apps...)
	}
	var err error
	if req.Timeout, err = gracePeriod(p.Timeout); err != nil {
		h.fail(w, err)
		return
	}
	if p.DryRun {
		plan, err := h.service.PlanRelaunch(r.Context(), req)
		h.answerPlan(w, plan, err)
		return
	}
	done, err := h.service.Relaunch(r.Context(), req)
	answer(h, w, http.StatusAccepted, done, err, func(done core.Relaunched) apiv1.SecretRelaunched {
		out := apiv1.SecretRelaunched{Operations: mapSlice(done.Operations, toOperation), Releases: []apiv1.SecretRelease{}}
		for _, app := range slices.Sorted(maps.Keys(done.Releases)) {
			out.Releases = append(out.Releases, apiv1.SecretRelease{App: app, Release: toRelease(done.Releases[app])})
		}
		return out
	})
}
