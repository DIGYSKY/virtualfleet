package api

import (
	"net/http"
	"strings"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
)

func toSecurity(s core.Security) apiv1.Security {
	return apiv1.Security{
		CheckedAt: s.CheckedAt, Nameless: s.Nameless, Problem: s.Problem, PublicAddresses: list(s.Public),
		Firewall: apiv1.NodeFirewall{
			Manager: s.Firewall.Manager, Ipv4: apiv1.FirewallVerdict(s.Firewall.V4), Ipv6: apiv1.FirewallVerdict(s.Firewall.V6), Problem: s.Firewall.Problem,
		},
		VmFirewallProblem: s.GuardProblem,
		Ports: mapSlice(s.Ports, func(p core.ExposedPort) apiv1.ExposedPort {
			return apiv1.ExposedPort{
				Protocol: apiv1.ExposedPortProtocol(p.Protocol), Port: int(p.Port.Port), Addresses: list(p.Addresses), Link: p.Link,
				Program: p.Program, Unit: p.Unit, Instance: p.Instance, Database: p.Database, Entrypoints: p.Entrypoints, Interface: p.Interface,
				Zone: apiv1.SecurityZone(p.Zone), Partly: p.Partly, Filtered: p.Filtered,
			}
		}),
		Networks: mapSlice(s.Networks, func(n core.ExposedNetwork) apiv1.ExposedNetwork {
			return apiv1.ExposedNetwork{Name: n.Name, Engine: apiv1.Engine(n.Engine), Kind: apiv1.NetworkKind(n.Kind), Direct: n.Direct}
		}),
		Vms: mapSlice(s.VMs, func(v core.GuardedVM) apiv1.GuardedVM {
			return apiv1.GuardedVM{Name: v.Name, Managed: v.Managed, Guarded: v.Guarded, Open: v.Open, Direct: list(v.Networks)}
		}),
		Points:   mapSlice(s.Points, toSecurityPoint),
		Warnings: s.Warnings,
	}
}

func toSecurityPoint(p core.SecurityPoint) apiv1.SecurityPoint {
	out := apiv1.SecurityPoint{
		Id: p.ID, Kind: apiv1.SecurityPointKind(p.Kind), Severity: apiv1.SecurityPointSeverity(p.Severity),
		Instance: p.Instance, Type: apiv1.InstanceType(p.Type), Entrypoint: p.Entrypoint, Account: p.Account, Token: p.Token,
		Program: p.Program, Database: p.Database, Ports: p.Ports, Zone: apiv1.SecurityZone(p.Zone), Partly: p.Partly, Networks: p.Networks,
		Power: apiv1.SecurityPointPower(p.Power), Version: p.Version, Images: p.Images,
	}
	if a := p.Accepted; a != nil {
		out.Accepted = &apiv1.RiskAcceptance{Reason: a.Reason, By: toActor(a.By), At: a.At, Current: a.Current}
	}
	return out
}

func (h *handler) GetSecurity(w http.ResponseWriter, r *http.Request) {
	s, err := h.service.Security(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toSecurity(s))
}

func (h *handler) answerPoint(w http.ResponseWriter, p core.SecurityPoint, err error) {
	if err != nil {
		h.fail(w, err)
		return
	}
	note(w).entry.Target = strings.TrimSpace(string(p.Kind) + " " + p.Subject())
	writeJSON(w, http.StatusOK, toSecurityPoint(p))
}

func (h *handler) AcceptRisk(w http.ResponseWriter, r *http.Request, id string) {
	note(w).entry.Target = id
	var body apiv1.AcceptRiskJSONRequestBody
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	p, err := h.service.AcceptRisk(r.Context(), id, body.Reason)
	h.answerPoint(w, p, err)
}

func (h *handler) ReopenRisk(w http.ResponseWriter, r *http.Request, id string) {
	note(w).entry.Target = id
	p, err := h.service.ReopenRisk(r.Context(), id)
	h.answerPoint(w, p, err)
}
