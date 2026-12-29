package api

import (
	"net/http"
	"strings"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/dns"
)

func same(s string) string { return s }

func toDNSAccess(a core.DNSAccess) apiv1.DnsAccess {
	return apiv1.DnsAccess{
		Name: a.Name, Type: apiv1.DnsProvider(a.Kind), Region: apiv1.DnsRegion(a.Region),
		ExpiresAt: optionalTime(a.ExpiresAt), ChangedAt: a.ChangedAt, Domains: mapSlice(a.Domains, same),
	}
}

func toDomain(d core.Domain) apiv1.Domain {
	return apiv1.Domain{
		Name: d.Name, Access: d.Access, LeadsTo: mapSlice(d.LeadsTo, same), Addresses: mapSlice(d.Addresses, same),
		Problem: d.Problem, Subdomains: d.Subdomains,
	}
}

func toSubdomain(d core.Subdomain) apiv1.Subdomain {
	return apiv1.Subdomain{
		Host: d.Host, Domain: d.Domain, LeadsTo: mapSlice(d.LeadsTo, same), Inherits: d.Inherits, Asked: d.Asked,
		Entrypoints: mapSlice(d.Entrypoints, same), Previews: d.Previews, Removing: d.Removing, State: apiv1.SubdomainState(d.State), Problem: d.Problem,
		Records: mapSlice(d.Records, func(r dns.Record) apiv1.DnsRecord { return apiv1.DnsRecord{Type: string(r.Type), Value: r.Value} }),
	}
}

func (h *handler) ListDNSAccesses(w http.ResponseWriter, r *http.Request) {
	list, err := h.service.DNSAccesses(r.Context())
	answer(h, w, http.StatusOK, list, err, func(list []core.DNSAccess) apiv1.DnsAccessList {
		return apiv1.DnsAccessList{Items: mapSlice(list, toDNSAccess)}
	})
}

func (h *handler) SetDNSAccess(w http.ResponseWriter, r *http.Request, name string) {
	var body apiv1.DnsAccessChange
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).details("type", string(body.Type)) // the rest is secret
	a, err := h.service.SetDNSAccess(r.Context(), name, dns.Account{
		Kind: dns.Kind(body.Type), Region: string(body.Region),
		ApplicationKey: body.ApplicationKey, ApplicationSecret: body.ApplicationSecret, ConsumerKey: body.ConsumerKey,
		Token: body.Token, KeyPrefix: body.KeyPrefix, KeySecret: body.KeySecret,
		AccessKeyID: body.AccessKeyId, SecretAccessKey: body.SecretAccessKey, ServiceAccount: body.ServiceAccount,
		TenantID: body.TenantId, ClientID: body.ClientId, ClientSecret: body.ClientSecret,
	})
	answer(h, w, http.StatusOK, a, err, toDNSAccess)
}

func (h *handler) DeleteDNSAccess(w http.ResponseWriter, r *http.Request, name string, p apiv1.DeleteDNSAccessParams) {
	if p.DryRun {
		plan, err := h.service.PlanDeleteDNSAccess(r.Context(), name)
		h.answerPlan(w, plan, err)
		return
	}
	h.answerGone(w, h.service.DeleteDNSAccess(r.Context(), name))
}

func (h *handler) ListOpenedDomains(w http.ResponseWriter, r *http.Request, name string) {
	list, err := h.service.OpenedDomains(r.Context(), name)
	answer(h, w, http.StatusOK, list, err, func(list []string) apiv1.OpenedDomainList {
		return apiv1.OpenedDomainList{Items: mapSlice(list, same)}
	})
}

func (h *handler) ListDomains(w http.ResponseWriter, r *http.Request) {
	list, err := h.service.Domains(r.Context())
	answer(h, w, http.StatusOK, list, err, func(list []core.Domain) apiv1.DomainList {
		return apiv1.DomainList{Items: mapSlice(list, toDomain)}
	})
}

func (h *handler) SetDomain(w http.ResponseWriter, r *http.Request, domain string) {
	var body apiv1.DomainChange
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	entry := note(w)
	entry.changed(body)
	if body.LeadsTo != nil {
		entry.details("leads_to", strings.Join(*body.LeadsTo, " "))
	}
	d, err := h.service.SetDomain(r.Context(), core.DomainRequest{Name: domain, Access: body.Access, LeadsTo: body.LeadsTo})
	answer(h, w, http.StatusOK, d, err, toDomain)
}

func (h *handler) DeleteDomain(w http.ResponseWriter, r *http.Request, domain string, p apiv1.DeleteDomainParams) {
	if p.DryRun {
		plan, err := h.service.PlanDeleteDomain(r.Context(), domain, p.Forget)
		h.answerPlan(w, plan, err)
		return
	}
	h.answerGone(w, h.service.DeleteDomain(r.Context(), domain, p.Forget))
}

func (h *handler) ListSubdomains(w http.ResponseWriter, r *http.Request) {
	list, err := h.service.Subdomains(r.Context())
	answer(h, w, http.StatusOK, list, err, func(list []core.Subdomain) apiv1.SubdomainList {
		return apiv1.SubdomainList{Items: mapSlice(list, toSubdomain)}
	})
}

func (h *handler) SetSubdomain(w http.ResponseWriter, r *http.Request, host string, p apiv1.SetSubdomainParams) {
	var body apiv1.SubdomainChange
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).details("leads_to", strings.Join(body.LeadsTo, " "))
	if p.DryRun {
		plan, err := h.service.PlanSubdomain(r.Context(), host, body.LeadsTo)
		h.answerPlan(w, plan, err)
		return
	}
	d, err := h.service.SetSubdomain(r.Context(), host, body.LeadsTo)
	answer(h, w, http.StatusOK, d, err, toSubdomain)
}

func (h *handler) DeleteSubdomain(w http.ResponseWriter, r *http.Request, host string, p apiv1.DeleteSubdomainParams) {
	if p.DryRun {
		plan, err := h.service.PlanDeleteSubdomain(r.Context(), host)
		h.answerPlan(w, plan, err)
		return
	}
	h.answerGone(w, h.service.DeleteSubdomain(r.Context(), host))
}

func (h *handler) RepairSubdomain(w http.ResponseWriter, r *http.Request, host string) {
	d, err := h.service.RepairSubdomain(r.Context(), host)
	answer(h, w, http.StatusOK, d, err, toSubdomain)
}
