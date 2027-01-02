package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/accounts"
	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// invitationPath is the page of the web interface. The token is after the #, a
// part that browsers never send: it stays out of the logs of a proxy.
const invitationPath = "/invitation#"

func (h *handler) ListAccounts(w http.ResponseWriter, r *http.Request) {
	list, err := h.keeper.List(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.AccountList{Items: mapSlice(list, toAccount)})
}

func toAccount(a store.Account) apiv1.Account {
	out := apiv1.Account{
		Name: a.Name, Role: apiv1.Role(a.Role), State: apiv1.AccountActive, Totp: a.TOTPOn, CreatedAt: a.CreatedAt,
		LastLoginAt: optionalTime(a.LastLoginAt),
	}
	waiting := a.InvitedUntil.After(time.Now())
	if waiting {
		out.InvitedUntil = &a.InvitedUntil
	}
	if a.Password == "" {
		out.State = apiv1.AccountExpired
		if waiting {
			out.State = apiv1.AccountInvited
		}
	}
	return out
}

func (h *handler) answerInvitation(w http.ResponseWriter, i accounts.Invitation, plan []string, err error) {
	if err != nil || plan != nil {
		h.answerPlan(w, core.Plan{Actions: plan}, err)
		return
	}
	noStore(w)
	writeJSON(w, http.StatusCreated, apiv1.Invitation{
		Account: toAccount(i.Account), Token: i.Token, Path: invitationPath + i.Token, ExpiresAt: i.Account.InvitedUntil,
	})
}

func (h *handler) CreateAccount(w http.ResponseWriter, r *http.Request, p apiv1.CreateAccountParams) {
	var body apiv1.AccountCreate
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).entry.Target = body.Name
	note(w).details("role", string(body.Role))
	made, plan, err := h.keeper.Create(r.Context(), body.Name, access.Role(body.Role), p.DryRun)
	h.answerInvitation(w, made, plan, err)
}

func (h *handler) InviteAgain(w http.ResponseWriter, r *http.Request, name string, p apiv1.InviteAgainParams) {
	made, plan, err := h.keeper.InviteAgain(r.Context(), name, p.DryRun)
	h.answerInvitation(w, made, plan, err)
}

func (h *handler) ChangeAccount(w http.ResponseWriter, r *http.Request, name string, p apiv1.ChangeAccountParams) {
	var body apiv1.AccountChange
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	a, before, plan, err := h.keeper.Change(r.Context(), name, access.Role(body.Role), p.DryRun)
	if before != "" {
		note(w).details("from", string(before))
	}
	note(w).details("role", string(body.Role))
	if err != nil || plan != nil {
		h.answerPlan(w, core.Plan{Actions: plan}, err)
		return
	}
	writeJSON(w, http.StatusOK, toAccount(a))
}

func (h *handler) DeleteAccount(w http.ResponseWriter, r *http.Request, name string, p apiv1.DeleteAccountParams) {
	plan, err := h.keeper.Delete(r.Context(), name, p.DryRun)
	h.answerRemoval(w, plan, err)
}

// answerRemoval answers with a plan, an error or nothing.
func (h *handler) answerRemoval(w http.ResponseWriter, plan []string, err error) {
	if err != nil || plan != nil {
		h.answerPlan(w, core.Plan{Actions: plan}, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) ListTokens(w http.ResponseWriter, r *http.Request) {
	list, err := h.keeper.Tokens(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.TokenList{Items: mapSlice(list, toToken)})
}

func toToken(t store.Token) apiv1.Token {
	return apiv1.Token{
		Name: t.Name, Role: apiv1.Role(t.Role), Owner: t.Owner, CreatedAt: t.CreatedAt,
		ExpiresAt: optionalTime(t.ExpiresAt), LastUsedAt: optionalTime(t.LastUsedAt), Agent: t.Agent, AskToDeploy: t.AsksToDeploy, AskToOperate: t.AsksToOperate,
	}
}

func (h *handler) CreateToken(w http.ResponseWriter, r *http.Request, p apiv1.CreateTokenParams) {
	var body apiv1.TokenCreate
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).entry.Target = body.Name
	note(w).details("role", string(body.Role))
	if body.Agent {
		note(w).details("agent", "true")
		for option, chosen := range map[string]bool{"ask_to_deploy": body.AskToDeploy, "ask_to_operate": body.AskToOperate} {
			if chosen {
				note(w).details(option, "true")
			}
		}
	}
	t, secret, plan, err := h.keeper.CreateToken(r.Context(), accounts.NewToken{
		Name: body.Name, Role: access.Role(body.Role), Days: body.Days, Agent: body.Agent, AsksToDeploy: body.AskToDeploy, AsksToOperate: body.AskToOperate,
	}, p.DryRun)
	if err != nil || plan != nil {
		h.answerPlan(w, core.Plan{Actions: plan}, err)
		return
	}
	expires := "never"
	if !t.ExpiresAt.IsZero() {
		expires = t.ExpiresAt.Format(time.RFC3339)
	}
	note(w).details("expires", expires)
	noStore(w)
	writeJSON(w, http.StatusCreated, apiv1.TokenCreated{Token: toToken(t), Secret: secret})
}

func (h *handler) DeleteToken(w http.ResponseWriter, r *http.Request, name string, p apiv1.DeleteTokenParams) {
	plan, err := h.keeper.DeleteToken(r.Context(), name, p.DryRun)
	h.answerRemoval(w, plan, err)
}

const maxActions = 100

func (h *handler) ListAudit(w http.ResponseWriter, r *http.Request, p apiv1.ListAuditParams) {
	limit := listed
	if r.URL.Query().Has("limit") {
		limit = p.Limit
	}
	var err error
	switch {
	case limit < 1 || limit > maxListed:
		err = instance.Errorf(instance.CodeInvalid, "limit must be between 1 and %d", maxListed)
	case p.ActorKind != "" && !p.ActorKind.Valid():
		err = instance.Errorf(instance.CodeInvalid, "unknown kind of actor %q", p.ActorKind)
	case p.Result != "" && !p.Result.Valid():
		err = instance.Errorf(instance.CodeInvalid, "unknown result %q: use done, running, refused or failed", p.Result)
	case len(p.Action) > maxActions:
		err = instance.Errorf(instance.CodeInvalid, "%d actions at most", maxActions)
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	page, err := h.keeper.Audit(r.Context(), store.AuditFilter{
		Text: strings.TrimSpace(p.Q), Actions: p.Action, Actor: p.Actor, ActorKind: access.Kind(p.ActorKind),
		Result: store.AuditResult(p.Result), Before: p.Before, Limit: limit,
	})
	if err != nil {
		h.fail(w, err)
		return
	}
	out := apiv1.AuditList{
		Items: mapSlice(page.Items, toAuditEntry), Total: page.Total, Refused: page.Refused, Actors: mapSlice(page.Actors, toActor),
	}
	if page.More {
		out.Next = page.Items[len(page.Items)-1].ID
	}
	writeJSON(w, http.StatusOK, out)
}

func toAuditEntry(e store.AuditEntry) apiv1.AuditEntry {
	return apiv1.AuditEntry{
		Id: e.ID, Time: e.At, Actor: toActor(e.Actor), Role: apiv1.Role(e.Actor.Role), Action: e.Action, Target: e.Target,
		Result: apiv1.AuditResult(e.Result), Code: e.Code, Message: e.Message, Operation: e.Operation,
		Via: apiv1.AuditEntryVia(e.Origin.Via), Address: e.Origin.Address, Details: e.Details,
	}
}
