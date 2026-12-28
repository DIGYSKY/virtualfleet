package api

import (
	"context"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/dns"
)

func (f *fakeService) DNSAccesses(context.Context) ([]core.DNSAccess, error) {
	return []core.DNSAccess{{Name: "perso", Kind: dns.OVH, Region: "eu"}}, f.err
}

func (f *fakeService) SetDNSAccess(_ context.Context, name string, a dns.Account) (core.DNSAccess, error) {
	_, err := f.keep("set dns", name, a.Kind, a.Region, a.ApplicationKey, a.ApplicationSecret, a.ConsumerKey+a.Token)
	return core.DNSAccess{Name: name}, err
}

func (f *fakeService) PlanDeleteDNSAccess(_ context.Context, name string) (core.Plan, error) {
	return f.keep("plan delete dns", name)
}

func (f *fakeService) DeleteDNSAccess(_ context.Context, name string) error {
	_, err := f.keep("delete dns", name)
	return err
}

func (f *fakeService) OpenedDomains(_ context.Context, name string) ([]string, error) {
	_, err := f.keep("opened", name)
	return []string{"example.org"}, err
}

func (f *fakeService) Domains(context.Context) ([]core.Domain, error) {
	return []core.Domain{{Name: "example.org", Access: "perso", LeadsTo: []string{"ipv4"}, Addresses: []string{"192.0.2.1"}}}, f.err
}

func (f *fakeService) SetDomain(_ context.Context, req core.DomainRequest) (core.Domain, error) {
	words := []any{req.Name}
	if req.Access != nil {
		words = append(words, *req.Access)
	}
	if req.LeadsTo != nil {
		words = append(words, *req.LeadsTo)
	}
	_, err := f.keep("set domain", words...)
	return core.Domain{Name: req.Name}, err
}

func (f *fakeService) PlanDeleteDomain(_ context.Context, name string, forget bool) (core.Plan, error) {
	return f.keep("plan delete domain", name, forget)
}

func (f *fakeService) DeleteDomain(_ context.Context, name string, forget bool) error {
	_, err := f.keep("delete domain", name, forget)
	return err
}

func (f *fakeService) Subdomains(context.Context) ([]core.Subdomain, error) {
	return []core.Subdomain{{
		Host: "blog.example.org", Domain: "example.org", State: core.SubdomainOnline, Entrypoints: []string{"front"},
		Records: []dns.Record{{ID: "1", Type: dns.A, Value: "192.0.2.1"}},
	}}, f.err
}

func (f *fakeService) PlanSubdomain(_ context.Context, host string, to []string) (core.Plan, error) {
	return f.keep("plan subdomain", host, to)
}

func (f *fakeService) SetSubdomain(_ context.Context, host string, to []string) (core.Subdomain, error) {
	_, err := f.keep("set subdomain", host, to)
	return core.Subdomain{Host: host, State: core.SubdomainPending}, err
}

func (f *fakeService) PlanDeleteSubdomain(_ context.Context, host string) (core.Plan, error) {
	return f.keep("plan delete subdomain", host)
}

func (f *fakeService) DeleteSubdomain(_ context.Context, host string) error {
	_, err := f.keep("delete subdomain", host)
	return err
}

func (f *fakeService) RepairSubdomain(_ context.Context, host string) (core.Subdomain, error) {
	_, err := f.keep("repair", host)
	return core.Subdomain{Host: host, State: core.SubdomainOnline}, err
}

func TestDomainRoutes(t *testing.T) {
	keys := `"application_key":"k","application_secret":"s","consumer_key":"c"`
	for _, c := range []struct {
		method, target, body string
		code                 int
		asked, answer        string
	}{
		{"GET", "/dns-accesses", "", 200, "", `"region":"eu"`},
		{"PUT", "/dns-accesses/perso", `{"type":"ovh","region":"ca",` + keys + `}`, 200, "set dns perso ovh ca k s c", `"name":"perso"`},
		{"PUT", "/dns-accesses/perso", `{"type":"cloudflare","token":"t"}`, 200, "set dns perso cloudflare    t", `"name":"perso"`},
		{"PUT", "/dns-accesses/perso", `{"type":"ovh","password":"x"}`, 400, "", "password"},
		{"DELETE", "/dns-accesses/perso?dry_run=true", "", 200, "plan delete dns perso", "actions"},
		{"DELETE", "/dns-accesses/perso", "", 204, "delete dns perso", ""},
		{"GET", "/dns-accesses/perso/domains", "", 200, "opened perso", `"items":["example.org"]`},
		{"GET", "/domains", "", 200, "", `"addresses":["192.0.2.1"]`},
		{"PUT", "/domains/example.org", `{"access":"perso"}`, 200, "set domain example.org perso", `"leads_to":[]`},
		{"PUT", "/domains/example.org", `{"leads_to":["ipv6"]}`, 200, "set domain example.org [ipv6]", ""},
		{"DELETE", "/domains/example.org?dry_run=true&forget=true", "", 200, "plan delete domain example.org true", ""},
		{"DELETE", "/domains/example.org", "", 204, "delete domain example.org false", ""},
		{"GET", "/subdomains", "", 200, "", `"records":[{"type":"A","value":"192.0.2.1"}]`},
		{"PUT", "/subdomains/blog.example.org?dry_run=true", `{}`, 200, "plan subdomain blog.example.org []", "actions"},
		{"PUT", "/subdomains/blog.example.org", `{"leads_to":["192.0.2.2"]}`, 200, "set subdomain blog.example.org [192.0.2.2]", `"state":"pending"`},
		{"DELETE", "/subdomains/blog.example.org?dry_run=true", "", 200, "plan delete subdomain blog.example.org", ""},
		{"DELETE", "/subdomains/blog.example.org", "", 204, "delete subdomain blog.example.org", ""},
		{"POST", "/subdomains/blog.example.org/repair", "", 200, "repair blog.example.org", `"state":"online"`},
	} {
		f := &fakeService{}
		rec := do(t, newAPI(t, f), c.method, c.target, c.body)
		if rec.Code != c.code || f.request != c.asked || !strings.Contains(rec.Body.String(), c.answer) {
			t.Errorf("%s %s = %d %q %s", c.method, c.target, rec.Code, f.request, rec.Body)
		}
	}
}
