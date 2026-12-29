package dns_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/dns"
	"github.com/DIGYSKY/virtualfleet/internal/dns/dnstest"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func TestOVHClock(t *testing.T) {
	o := dnstest.NewOVH(t, domain)
	o.Behind = 5 * time.Minute // the clock of the node is wrong
	if _, _, err := o.Provider(o.Account).Domains(t.Context()); err != nil {
		t.Error(err)
	}
}

func TestOVHDomains(t *testing.T) {
	o := dnstest.NewOVH(t, "b.example", "a.example", "hidden.example")
	o.SetExpiration("2027-01-31T10:00:00+01:00")
	p := o.Provider(o.Account)

	o.SetRights(append(dnstest.Rights("b.example"), dnstest.Rights("a.example")...)...)
	list, expires, err := p.Domains(t.Context())
	if err != nil || !reflect.DeepEqual(list, []string{"a.example", "b.example"}) || expires.Format(time.RFC3339) != "2027-01-31T09:00:00Z" {
		t.Errorf("limited = %v %v %v", list, expires, err)
	}
	o.SetRights(dnstest.Right{Method: "GET", Path: "/domain/zone"}) // it may not describe itself
	if list, _, err := p.Domains(t.Context()); err != nil || len(list) != 3 {
		t.Errorf("whole account = %v %v", list, err)
	}
	o.SetRights()
	if list, _, err := p.Domains(t.Context()); err != nil || len(list) != 0 {
		t.Errorf("nothing = %v %v", list, err)
	}
}

func TestOVHCheck(t *testing.T) {
	o := dnstest.NewOVH(t, domain, "other.example")
	all := dnstest.Rights(domain)
	for _, c := range []struct {
		name   string
		rights []dnstest.Right
		domain string
		want   string
	}{
		{"enough", all, domain, ""},
		{"everything", []dnstest.Right{{Method: "GET", Path: "/*"}, {Method: "POST", Path: "/*"}, {Method: "PUT", Path: "/*"}, {Method: "DELETE", Path: "/*"}}, domain, ""},
		{"no change", all[:4], domain, "lacks the right DELETE on"},
		{"another domain", all, "other.example", "lacks the right GET, POST, PUT, DELETE"},
		{"unknown domain", dnstest.Rights("gone.example"), "gone.example", "no DNS zone for gone.example"},
	} {
		o.SetRights(c.rights...)
		err := o.Provider(o.Account).Check(t.Context(), c.domain)
		if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	if changes := o.Changes(); len(changes) != 0 {
		t.Errorf("a check changed something: %v", changes)
	}
}

func TestOVHRefusals(t *testing.T) {
	o := dnstest.NewOVH(t, domain)
	for _, c := range []struct {
		change func(*dns.Account)
		want   string
	}{
		{func(a *dns.Account) { a.ApplicationKey = "x" }, "does not know this application key"},
		{func(a *dns.Account) { a.ApplicationSecret = "x" }, "refuses the signature"},
		{func(a *dns.Account) { a.ConsumerKey = "x" }, "may have expired"},
	} {
		a := o.Account
		c.change(&a)
		_, _, err := o.Provider(a).Domains(t.Context())
		if instance.CodeOf(err) != instance.CodeInvalid || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "app-") {
			t.Errorf("%s: %v", c.want, err)
		}
	}
	a := o.Account
	if _, _, err := dns.NewAt(a, "http://127.0.0.1:1").Domains(t.Context()); instance.CodeOf(err) != instance.CodeUnavailable {
		t.Errorf("unreachable = %v", err)
	}
}

func TestOVHKeysPage(t *testing.T) {
	want := "https://www.ovh.com/auth/api/createToken?GET=/auth/currentCredential" +
		"&GET=/domain/zone/a.example/*&POST=/domain/zone/a.example/*&PUT=/domain/zone/a.example/*&DELETE=/domain/zone/a.example/*"
	if got, advice, err := dns.KeysPage(dns.OVH, "", "a.example"); err != nil || got != want || advice != "" {
		t.Errorf("url = %s %q %v", got, advice, err)
	}
}
