package dns_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/dns"
	"github.com/DIGYSKY/virtualfleet/internal/dns/dnstest"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const domain = "example.org"

func TestOVHRecords(t *testing.T) {
	o := dnstest.New(t, domain)
	o.Behind = 5 * time.Minute // the clock of the node is wrong
	mine := o.Put(domain, dns.Record{Name: "shop", Type: dns.A, Value: "192.0.2.9"})
	p := o.Provider(o.Account)
	ctx := t.Context()

	made, err := p.Create(ctx, domain, dns.Record{Name: "shop", Type: dns.AAAA, Value: "2001:db8::1", TTL: 300})
	if err != nil || made.ID == "" || made.ID == mine {
		t.Fatalf("made = %+v %v", made, err)
	}
	found, err := p.Find(ctx, domain, "shop", dns.A, dns.AAAA, dns.CNAME)
	if err != nil || len(found) != 2 || found[0].ID != mine || !found[1].Same(made) {
		t.Errorf("found = %+v %v", found, err)
	}
	made.Value = "2001:db8::2"
	if err := p.Update(ctx, domain, made); err != nil {
		t.Error(err)
	}
	if got := o.Online(domain, "shop"); !reflect.DeepEqual(got, []string{"A 192.0.2.9", "AAAA 2001:db8::2"}) {
		t.Errorf("online = %v", got)
	}
	for range 2 { // the second time, it is already gone
		if err := p.Delete(ctx, domain, made.ID); err != nil {
			t.Error(err)
		}
	}
	if got := o.Online(domain, "shop"); !reflect.DeepEqual(got, []string{"A 192.0.2.9"}) {
		t.Errorf("online = %v", got)
	}
	if _, err := p.Get(ctx, domain, made.ID); !errors.Is(err, dns.ErrNoRecord) {
		t.Errorf("get = %v", err)
	}
	if err := p.Update(ctx, domain, made); !errors.Is(err, dns.ErrNoRecord) {
		t.Errorf("update = %v", err)
	}
	if err := p.Delete(ctx, "gone.example", "12"); err == nil {
		t.Error("a domain that the key does not open was changed")
	}
}

func TestOVHFindsTheDomainItself(t *testing.T) {
	o := dnstest.New(t, domain)
	o.Put(domain, dns.Record{Type: dns.A, Value: "192.0.2.1"})
	o.Put(domain, dns.Record{Name: "www", Type: dns.A, Value: "192.0.2.2"})
	found, err := o.Provider(o.Account).Find(t.Context(), domain, "", dns.A)
	if err != nil || len(found) != 1 || found[0].Value != "192.0.2.1" {
		t.Errorf("found = %+v %v", found, err)
	}
}

func TestOVHDomains(t *testing.T) {
	o := dnstest.New(t, "b.example", "a.example", "hidden.example")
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
	o := dnstest.New(t, domain, "other.example")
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
	o := dnstest.New(t, domain)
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
	if _, _, err := dns.NewOVH(a, "http://127.0.0.1:1").Domains(t.Context()); instance.CodeOf(err) != instance.CodeUnavailable {
		t.Errorf("unreachable = %v", err)
	}
}

func TestCheckAccount(t *testing.T) {
	good := dns.Account{Kind: dns.OVH, ApplicationKey: " k\n", ApplicationSecret: "s", ConsumerKey: "c"}
	if a, err := dns.CheckAccount(good); err != nil || a.Region != "eu" || a.ApplicationKey != "k" {
		t.Errorf("account = %+v %v", a, err)
	}
	for _, change := range []func(*dns.Account){
		func(a *dns.Account) { a.Kind = "gandi" },
		func(a *dns.Account) { a.Region = "us" },
		func(a *dns.Account) { a.ConsumerKey = " " },
		func(a *dns.Account) { a.ApplicationSecret = "a b" },
	} {
		a := good
		change(&a)
		if _, err := dns.CheckAccount(a); instance.CodeOf(err) != instance.CodeInvalid {
			t.Errorf("%+v is accepted", a)
		}
	}
}

func TestTokenURL(t *testing.T) {
	want := "https://www.ovh.com/auth/api/createToken?GET=/auth/currentCredential" +
		"&GET=/domain/zone/a.example/*&POST=/domain/zone/a.example/*&PUT=/domain/zone/a.example/*&DELETE=/domain/zone/a.example/*"
	if got := dns.TokenURL("eu", "a.example"); got != want {
		t.Errorf("url = %s", got)
	}
}

func TestSplit(t *testing.T) {
	for _, c := range []struct {
		host, name string
		inside     bool
	}{{"example.org", "", true}, {"a.b.example.org", "a.b", true}, {"myexample.org", "", false}, {"org", "", false}} {
		if name, inside := dns.Split(c.host, domain); inside != c.inside || inside && name != c.name {
			t.Errorf("%s = %q %v", c.host, name, inside)
		}
	}
}

func TestWaitText(t *testing.T) {
	o := dnstest.New(t, domain)
	go func() {
		time.Sleep(30 * time.Millisecond)
		o.Put(domain, dns.Record{Name: "_acme-challenge.shop", Type: dns.TXT, Value: `"proof"`})
	}()
	if err := o.Resolver().WaitText(t.Context(), domain, "_acme-challenge.shop."+domain, "proof"); err != nil {
		t.Error(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if err := o.Resolver().WaitText(ctx, domain, "_acme-challenge.shop."+domain, "another"); err == nil || !strings.Contains(err.Error(), "yet") {
		t.Errorf("wait = %v", err)
	}
}
