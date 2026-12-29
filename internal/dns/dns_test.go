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

// everywhere runs a test at each provider.
func everywhere(t *testing.T, test func(t *testing.T, h *dnstest.Host)) {
	t.Helper()
	for _, kind := range dns.Kinds() {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()
			start := dnstest.Fakes[kind]
			if start == nil {
				t.Fatal("this provider has no fake")
			}
			test(t, start(t, domain, "other.example"))
		})
	}
}

func TestRecords(t *testing.T) {
	everywhere(t, func(t *testing.T, h *dnstest.Host) {
		mine := h.Put(domain, dns.Record{Name: "shop", Type: dns.A, Value: "192.0.2.9"})
		p := h.Provider(h.Account)
		ctx := t.Context()

		made, err := p.Create(ctx, domain, dns.Record{Name: "shop", Type: dns.AAAA, Value: "2001:db8::1", TTL: 300})
		if err != nil || made.ID == "" || made.ID == mine {
			t.Fatalf("made = %+v %v", made, err)
		}
		if got, err := p.Get(ctx, domain, made.ID); err != nil || !got.Same(made) || got.ID != made.ID || got.TTL < 300 {
			t.Errorf("got = %+v %v", got, err)
		}
		found, err := p.Find(ctx, domain, "shop", dns.A, dns.AAAA, dns.CNAME)
		if err != nil || len(found) != 2 || found[0].ID != mine || !found[1].Same(made) {
			t.Errorf("found = %+v %v", found, err)
		}
		made.Value = "2001:db8::2"
		if made, err = p.Update(ctx, domain, made); err != nil || made.ID == "" {
			t.Errorf("updated = %+v %v", made, err)
		}
		if got, err := p.Get(ctx, domain, made.ID); err != nil || !got.Same(made) {
			t.Errorf("got = %+v %v", got, err)
		}
		if got := h.Online(domain, "shop"); !reflect.DeepEqual(got, []string{"A 192.0.2.9", "AAAA 2001:db8::2"}) {
			t.Errorf("online = %v", got)
		}
		for range 2 { // the second time, it is already gone
			if err := p.Delete(ctx, domain, made.ID); err != nil {
				t.Error(err)
			}
		}
		if got := h.Online(domain, "shop"); !reflect.DeepEqual(got, []string{"A 192.0.2.9"}) {
			t.Errorf("online = %v", got)
		}
		if _, err := p.Get(ctx, domain, made.ID); !errors.Is(err, dns.ErrNoRecord) {
			t.Errorf("get = %v", err)
		}
		if _, err := p.Update(ctx, domain, made); !errors.Is(err, dns.ErrNoRecord) {
			t.Errorf("update = %v", err)
		}
		if err := p.Delete(ctx, "gone.example", made.ID); err == nil {
			t.Error("a domain that the key does not open was changed")
		}
	})
}

func TestFindOneName(t *testing.T) {
	everywhere(t, func(t *testing.T, h *dnstest.Host) {
		h.Put(domain, dns.Record{Type: dns.A, Value: "192.0.2.1"})
		h.Put(domain, dns.Record{Type: dns.TXT, Value: `"v=spf1 -all"`})
		h.Put(domain, dns.Record{Name: "www", Type: dns.A, Value: "192.0.2.2"})
		h.Put(domain, dns.Record{Name: "*", Type: dns.A, Value: "192.0.2.3"})
		for name, want := range map[string]string{"": "192.0.2.1", "www": "192.0.2.2", "*": "192.0.2.3"} {
			found, err := h.Provider(h.Account).Find(t.Context(), domain, name, dns.A)
			if err != nil || len(found) != 1 || found[0].Value != want || found[0].Name != name {
				t.Errorf("%q = %+v %v", name, found, err)
			}
		}
	})
}

func TestProof(t *testing.T) {
	everywhere(t, func(t *testing.T, h *dnstest.Host) {
		p := h.Provider(h.Account)
		made, err := p.Create(t.Context(), domain, dns.Record{Name: "_acme-challenge.shop", Type: dns.TXT, Value: "proof", TTL: 60})
		if err != nil {
			t.Fatal(err)
		}
		if got, err := p.Get(t.Context(), domain, made.ID); err != nil || !got.Same(made) {
			t.Errorf("got = %+v %v", got, err)
		}
		if err := h.Resolver().WaitText(t.Context(), domain, "_acme-challenge.shop."+domain, "proof"); err != nil {
			t.Error(err)
		}
	})
}

func TestCheckChangesNothing(t *testing.T) {
	everywhere(t, func(t *testing.T, h *dnstest.Host) {
		p := h.Provider(h.Account)
		if err := p.Check(t.Context(), domain); err != nil {
			t.Error(err)
		}
		if err := p.Check(t.Context(), "gone.example"); err == nil {
			t.Error("a domain that the key does not open is accepted")
		}
		if servers, err := p.Servers(t.Context(), domain); err != nil || !reflect.DeepEqual(servers, []string{"127.0.0.1"}) {
			t.Errorf("servers = %v %v", servers, err)
		}
		if changes := h.Changes(); len(changes) != 0 {
			t.Errorf("changes = %v", changes)
		}
	})
}

func TestProviderOutOfReach(t *testing.T) {
	everywhere(t, func(t *testing.T, h *dnstest.Host) {
		_, _, err := dns.NewAt(h.Account, "http://127.0.0.1:1").Domains(t.Context())
		if instance.CodeOf(err) != instance.CodeUnavailable {
			t.Errorf("error = %v", err)
		}
	})
}

func TestCheckAccount(t *testing.T) {
	good := dns.Account{Kind: dns.OVH, ApplicationKey: " k\n", ApplicationSecret: "s", ConsumerKey: "c", Token: "of another"}
	if a, err := dns.CheckAccount(good); err != nil || a.Region != "eu" || a.ApplicationKey != "k" || a.Token != "" {
		t.Errorf("account = %+v %v", a, err)
	}
	if a, err := dns.CheckAccount(dns.Account{Kind: dns.Cloudflare, Token: " t "}); err != nil || a != (dns.Account{Kind: dns.Cloudflare, Token: "t"}) {
		t.Errorf("account = %+v %v", a, err)
	}
	for want, a := range map[string]dns.Account{
		`use ovh, cloudflare, `:   {Kind: "nobody", Token: "t"},
		`region "us" of OVH`:      {Kind: dns.OVH, Region: "us"},
		`consumer key is missing`: {Kind: dns.OVH, ApplicationKey: "k", ApplicationSecret: "s", ConsumerKey: " "},
		`copy it again`:           {Kind: dns.OVH, ApplicationKey: "k", ApplicationSecret: "a b", ConsumerKey: "c"},
		`has no regions`:          {Kind: dns.Cloudflare, Region: "eu", Token: "t"},
		`token is missing`:        {Kind: dns.Cloudflare, ConsumerKey: "c"},
	} {
		if _, err := dns.CheckAccount(a); instance.CodeOf(err) != instance.CodeInvalid || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
}

func TestUnknownProvider(t *testing.T) {
	if _, _, err := dns.New(dns.Account{Kind: "nobody"}).Domains(t.Context()); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("error = %v", err)
	}
}

func TestReadKeys(t *testing.T) {
	if a, err := dns.ReadKeys(dns.Account{Kind: dns.OVH}, "k\ns\nc\n"); err != nil || a.ApplicationKey != "k" || a.ApplicationSecret != "s" || a.ConsumerKey != "c" {
		t.Errorf("account = %+v %v", a, err)
	}
	if a, err := dns.ReadKeys(dns.Account{Kind: dns.Cloudflare}, "t\n"); err != nil || a.Token != "t" {
		t.Errorf("account = %+v %v", a, err)
	}
	if _, err := dns.ReadKeys(dns.Account{Kind: dns.Cloudflare}, "a b"); err == nil || !strings.Contains(err.Error(), "must hold the token") {
		t.Errorf("error = %v", err)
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
	o := dnstest.NewOVH(t, domain)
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
