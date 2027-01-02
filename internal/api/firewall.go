package api

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/nodewall"
)

// recast turns a value into another type with the same fields in JSON.
func recast[T any](from any) (T, error) {
	var out T
	data, err := json.Marshal(from)
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(data, &out)
}

func toFirewall(s nodewall.State) (apiv1.Firewall, error) {
	out, err := recast[apiv1.Firewall](struct {
		nodewall.State
		// The state is flat for the helper, and not for the API.
		Config nodewall.Config   `json:"config"`
		Others []nodewall.Others `json:"others"`
		Trial  *nodewall.Trial   `json:"trial,omitempty"`
	}{s, s.Config, append([]nodewall.Others{}, s.Others...), s.Trial})
	if t := s.Trial; err == nil && t != nil && t.Phase == nodewall.Waiting {
		out.Trial.Remaining = max(0, int(time.Until(t.Deadline).Seconds()))
	}
	return out, err
}

func (h *handler) answerFirewall(w http.ResponseWriter, status int, s nodewall.State, err error) {
	var out apiv1.Firewall
	if err == nil {
		out, err = toFirewall(s)
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, status, out)
}

func (h *handler) GetFirewall(w http.ResponseWriter, r *http.Request) {
	s, err := h.service.NodeWall(r.Context())
	h.answerFirewall(w, http.StatusOK, s, err)
}

// visitorOf tells where a request comes from, as the firewall sees it.
func visitorOf(r *http.Request) core.WallVisitor {
	from, err := netip.ParseAddrPort(r.RemoteAddr)
	to, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	if err != nil || !ok {
		return core.WallVisitor{}
	}
	return core.WallVisitor{Address: from.Addr().Unmap().WithZone(""), Port: to.AddrPort().Port()}
}

// draftFirewall reads a change, and says what it closes.
func (h *handler) draftFirewall(w http.ResponseWriter, r *http.Request) (body apiv1.FirewallChange, c nodewall.Config, plan core.WallPlan, err error) {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil { // the cause may hold a part of the password
		return body, c, plan, instance.Errorf(instance.CodeInvalid, "invalid request body")
	}
	if c, err = recast[nodewall.Config](body.Config); err != nil {
		return body, c, plan, err
	}
	note(w).entry.Target = c.Driver
	plan, err = h.service.PlanNodeWall(r.Context(), c, body.Revision, visitorOf(r))
	return body, c, plan, err
}

func (h *handler) CheckFirewall(w http.ResponseWriter, r *http.Request) {
	_, _, plan, err := h.draftFirewall(w, r)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toFirewallPlan(plan))
}

// someoneHere refuses the administration token, which the other rules let in: it may be in a
// script.
func someoneHere(r *http.Request) (access.Actor, error) {
	actor, _ := access.Of(r.Context())
	if actor.Kind != access.Account && actor.Kind != access.Local {
		return actor, instance.Errorf(instance.CodeForbidden, "only a person logged in with their account can do this, or the socket of the node")
	}
	return actor, nil
}

func (h *handler) ChangeFirewall(w http.ResponseWriter, r *http.Request) {
	actor, err := someoneHere(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	body, config, _, err := h.draftFirewall(w, r)
	if err == nil && actor.Kind == access.Account { // a code only serves once: not for what is refused anyway
		err = h.keeper.Confirm(r.Context(), actor.AccountID, body.Password, body.Code)
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	s, err := h.service.ChangeNodeWall(r.Context(), config, body.Revision)
	h.answerFirewall(w, http.StatusAccepted, s, err)
}

func toFirewallPlan(p core.WallPlan) apiv1.FirewallPlan {
	return apiv1.FirewallPlan{
		Session: p.Session, Outgoing: p.Outgoing,
		Closes: mapSlice(p.Closes, func(c core.WallClosure) apiv1.FirewallClosure {
			return apiv1.FirewallClosure{
				Protocol: c.Protocol, Port: int(c.Port), Role: apiv1.FirewallClosureRole(c.Role), Name: c.Name, Partly: c.Partly,
				Families: mapSlice(c.Families, func(f nodewall.Family) apiv1.FirewallFamily { return apiv1.FirewallFamily(f) }),
			}
		}),
	}
}

func (h *handler) settleFirewall(w http.ResponseWriter, r *http.Request, keep bool) {
	var body apiv1.FirewallAnswer
	_, err := someoneHere(r)
	if err == nil {
		err = readJSON(w, r, &body)
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	s, err := h.service.SettleNodeWall(r.Context(), body.Trial, keep, access.OpenedAt(r.Context()))
	if errors.Is(err, core.ErrOldConnection) {
		w.Header().Set("Connection", "close") // the next request opens another one
	}
	h.answerFirewall(w, http.StatusOK, s, err)
}

func (h *handler) KeepFirewall(w http.ResponseWriter, r *http.Request) { h.settleFirewall(w, r, true) }

func (h *handler) UndoFirewall(w http.ResponseWriter, r *http.Request) {
	h.settleFirewall(w, r, false)
}

func (h *handler) TranslateFirewall(w http.ResponseWriter, r *http.Request, p apiv1.TranslateFirewallParams) {
	c, lost, err := h.service.TranslateNodeWall(r.Context(), p.Driver)
	var out struct {
		Config apiv1.FirewallConfig `json:"config"`
		Lost   []string             `json:"lost"`
	}
	if err == nil {
		out.Config, err = recast[apiv1.FirewallConfig](c)
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	out.Lost = list(lost)
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) GetFirewallLog(w http.ResponseWriter, r *http.Request) {
	log, err := h.service.NodeWallLog(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	var out struct {
		Items []apiv1.FirewallEntry `json:"items"`
	}
	out.Items = mapSlice(log, func(e nodewall.Refusal) apiv1.FirewallEntry {
		return apiv1.FirewallEntry{At: e.At, Passed: e.Passed, Enter: e.Enter, Leave: e.Leave, From: e.From, To: e.To, Protocol: e.Protocol, Port: e.Port}
	})
	writeJSON(w, http.StatusOK, out)
}
