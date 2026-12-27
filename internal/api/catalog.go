package api

import (
	"cmp"
	"errors"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/catalog"
	"github.com/DIGYSKY/virtualfleet/internal/core"
)

// toText gives the English one when nobody has translated it, as for the community.
func toText(t catalog.Text) apiv1.Text { return apiv1.Text{En: t.EN, Fr: cmp.Or(t.FR, t.EN)} }

func optionalText(t catalog.Text) *apiv1.Text {
	if t == (catalog.Text{}) {
		return nil
	}
	return new(toText(t))
}

func toCatalogApp(t catalog.Template) apiv1.CatalogApp {
	out := apiv1.CatalogApp{
		Name: t.Name, Title: t.Title, Summary: toText(t.Summary), Category: apiv1.CatalogAppCategory(t.Category), Website: t.Website,
		License: t.License, Community: t.Community(), Source: t.Source, Logo: t.Logo, Images: t.Images, Volumes: t.Volumes,
		Domain: apiv1.CatalogAppDomain(cmp.Or(t.Domain, "none")), Https: t.HTTPS, Note: optionalText(t.Note), Gives: []string{},
	}
	out.Lines = mapSlice(t.Lines, func(l catalog.Line) apiv1.CatalogLine { return apiv1.CatalogLine{Line: l.Name, Version: t.Label(l)} })
	out.Questions = mapSlice(t.Questions, func(q catalog.Question) apiv1.CatalogQuestion {
		return apiv1.CatalogQuestion{Name: q.Name, Label: toText(q.Label), Hint: optionalText(q.Hint), Default: q.Default, Option: q.Option, Fixed: q.Fixed, Optional: q.Optional}
	})
	for _, v := range t.Gives {
		if !slices.Contains(out.Gives, v.Name) {
			out.Gives = append(out.Gives, v.Name)
		}
	}
	return out
}

func (h *handler) ListCatalog(w http.ResponseWriter, _ *http.Request) {
	list, err := h.service.Catalog()
	answer(h, w, http.StatusOK, list, err, func(list []catalog.Template) apiv1.Catalog {
		return apiv1.Catalog{Items: mapSlice(list, toCatalogApp)}
	})
}

func (h *handler) InstallApp(w http.ResponseWriter, r *http.Request, project string) {
	var body apiv1.Installation
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	entry := note(w)
	entry.entry.Target = body.Name
	entry.details("project", project)
	entry.details("template", body.Template)
	for key, value := range map[string]string{"line": body.Line, "domain": body.Domain, "answers": strings.Join(slices.Sorted(maps.Keys(body.Answers)), ", ")} {
		if value != "" {
			entry.details(key, value)
		}
	}
	a, err := h.service.InstallApp(r.Context(), core.InstallRequest{
		Project: project, Name: body.Name, Template: body.Template, Line: body.Line, Answers: body.Answers,
		Domain: strings.TrimSpace(body.Domain), HTTPS: body.Https == nil || *body.Https,
	})
	answer(h, w, http.StatusCreated, a, err, toApp)
}

func (h *handler) UpdateApp(w http.ResponseWriter, r *http.Request, name string) {
	var body apiv1.AppUpdateStart
	if r.ContentLength != 0 {
		if err := readJSON(w, r, &body); err != nil && !errors.Is(err, io.EOF) {
			h.fail(w, err)
			return
		}
	}
	for key, value := range map[string]string{"line": body.Line, "destination": body.Destination} {
		if value != "" {
			note(w).details(key, value)
		}
	}
	if body.WithoutBackup {
		note(w).details("without_backup", "true")
	}
	made, err := h.service.UpdateApp(r.Context(), core.UpdateRequest{Name: name, Line: body.Line, Destination: body.Destination, NoBackup: body.WithoutBackup})
	answer(h, w, http.StatusAccepted, made, err, toRelease)
}

func (h *handler) GetAppAccess(w http.ResponseWriter, r *http.Request, name string) {
	way, err := h.service.AppAccess(r.Context(), name)
	answer(h, w, http.StatusOK, way, err, func(way core.AppAccess) apiv1.AppAccess {
		values := func(list []catalog.Value) []apiv1.AccessValue {
			return mapSlice(list, func(v catalog.Value) apiv1.AccessValue {
				return apiv1.AccessValue{Name: v.Name, Label: optionalText(v.Label), Value: v.Value, Secret: v.Secret}
			})
		}
		return apiv1.AppAccess{Url: way.URL, Values: values(way.Values), Gives: values(way.Gives)}
	})
}
