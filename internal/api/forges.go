package api

import (
	"net/http"
	"net/url"
	"strings"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/forge"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func toForge(f core.Forge) apiv1.Forge {
	return apiv1.Forge{
		Name: f.Name, Type: apiv1.ForgeKind(f.Kind), Url: f.URL, Account: f.Account, App: f.IsApp, InstallUrl: f.InstallURL,
		ExpiresAt: optionalTime(f.ExpiresAt), ChangedAt: f.ChangedAt, Apps: f.Apps,
	}
}

func (h *handler) ListForges(w http.ResponseWriter, r *http.Request) {
	list, err := h.service.Forges(r.Context())
	answer(h, w, http.StatusOK, list, err, func(list []core.Forge) apiv1.ForgeList {
		return apiv1.ForgeList{Items: mapSlice(list, toForge)}
	})
}

func (h *handler) SetForge(w http.ResponseWriter, r *http.Request, name string) {
	var body apiv1.ForgeChange
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	entry := note(w) // the token is a secret
	entry.details("type", string(body.Type))
	if body.Url != "" && !strings.Contains(body.Url, "@") { // else, perhaps a password, and it is refused
		entry.details("url", body.Url)
	}
	f, err := h.service.SetForge(r.Context(), name, forge.Account{Kind: forge.Kind(body.Type), URL: body.Url, Token: body.Token})
	answer(h, w, http.StatusOK, f, err, toForge)
}

func (h *handler) DeleteForge(w http.ResponseWriter, r *http.Request, name string, p apiv1.DeleteForgeParams) {
	if p.DryRun {
		plan, err := h.service.PlanDeleteForge(r.Context(), name)
		h.answerPlan(w, plan, err)
		return
	}
	h.answerGone(w, h.service.DeleteForge(r.Context(), name))
}

func (h *handler) ListRepositories(w http.ResponseWriter, r *http.Request, name string, p apiv1.ListRepositoriesParams) {
	list, more, err := h.service.ForgeRepositories(r.Context(), name, p.Search)
	answer(h, w, http.StatusOK, list, err, func(list []forge.Repository) apiv1.RepositoryList {
		return apiv1.RepositoryList{More: more, Items: mapSlice(list, func(r forge.Repository) apiv1.Repository {
			return apiv1.Repository{
				Address: r.Address, Name: r.Name, Description: r.Description, Branch: r.Branch, Private: r.Private, ChangedAt: optionalTime(r.ChangedAt),
			}
		})}
	})
}

func (h *handler) RegisterGithubApp(w http.ResponseWriter, r *http.Request) {
	var body apiv1.GithubAppCreate
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	// GitHub sends the code there, and it gives the key of the App.
	if page, err := url.Parse(body.Page); err != nil || page.Host != r.Host {
		h.fail(w, instance.Errorf(instance.CodeInvalid, "the page to come back to must be on this server"))
		return
	}
	made, err := h.service.RegisterApp(r.Context(), body.Name, body.Organization, body.Page)
	answer(h, w, http.StatusOK, made, err, func(a core.AppRegistration) apiv1.GithubAppManifest {
		return apiv1.GithubAppManifest{Url: a.URL, Manifest: a.Manifest, State: a.State}
	})
}

func (h *handler) FinishGithubApp(w http.ResponseWriter, r *http.Request) {
	var body apiv1.GithubAppFinish
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	f, err := h.service.FinishApp(r.Context(), body.State, body.Code)
	if err == nil {
		note(w).entry.Target = f.Name
	}
	answer(h, w, http.StatusCreated, f, err, toForge)
}

func (h *handler) GetHook(w http.ResponseWriter, r *http.Request, name string) {
	token, err := h.service.Hook(r.Context(), name)
	answer(h, w, http.StatusOK, token, err, func(token string) apiv1.Hook {
		return apiv1.Hook{Path: BasePath + "/hooks/" + token}
	})
}

func (h *handler) Knock(w http.ResponseWriter, r *http.Request, token string) {
	h.answerGone(w, h.service.Knock(r.Context(), token))
}
