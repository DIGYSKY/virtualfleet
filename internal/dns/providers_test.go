package dns_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/dns"
	"github.com/DIGYSKY/virtualfleet/internal/dns/dnstest"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// What the owner of the domain wrote for the same name and type stays, whatever
// happens to our record.
func TestTheRecordsOfOthersStay(t *testing.T) {
	everywhere(t, func(t *testing.T, h *dnstest.Host) {
		for kind, values := range map[dns.Type][3]string{
			dns.A:   {"192.0.2.9", "192.0.2.1", "192.0.2.2"},
			dns.TXT: {`"theirs"`, "ours", "changed"},
		} {
			theirs, name := values[0], strings.ToLower(string(kind))
			h.Put(domain, dns.Record{Name: name, Type: kind, Value: theirs, TTL: 3600})
			p := h.Provider(h.Account)
			made, err := p.Create(t.Context(), domain, dns.Record{Name: name, Type: kind, Value: values[1], TTL: 300})
			if err != nil {
				t.Fatal(err)
			}
			online := func(ours string) {
				t.Helper()
				var got []string
				for _, one := range h.Online(domain, name) {
					got = append(got, strings.ReplaceAll(one, `"`, ""))
				}
				want := []string{string(kind) + " " + strings.Trim(theirs, `"`)}
				if ours != "" {
					want = append(want, string(kind)+" "+ours)
				}
				slices.Sort(want)
				slices.Sort(got)
				if !slices.Equal(got, want) {
					t.Errorf("online = %q, not %q", got, want)
				}
			}
			online(values[1])
			made.Value = values[2]
			if made, err = p.Update(t.Context(), domain, made); err != nil {
				t.Fatal(err)
			}
			online(values[2])
			if err := p.Delete(t.Context(), domain, made.ID); err != nil {
				t.Fatal(err)
			}
			online("")
		}
	})
}

// A key that may only read is refused before anything depends on it.
func TestAKeyThatOnlyReads(t *testing.T) {
	everywhere(t, func(t *testing.T, h *dnstest.Host) {
		switch h.Account.Kind {
		case dns.OVH: // it has its own test
			t.Skip("its keys have a list of rights")
		case dns.IONOS, dns.Hostinger:
			t.Skip("its keys may do everything")
		}
		h.SetReadOnly()
		if err := h.Provider(h.Account).Check(t.Context(), domain); instance.CodeOf(err) != instance.CodeInvalid {
			t.Errorf("check = %v", err)
		}
	})
}

func TestDomainsAndWrongKeys(t *testing.T) {
	everywhere(t, func(t *testing.T, h *dnstest.Host) {
		list, _, err := h.Provider(h.Account).Domains(t.Context())
		if err != nil || !reflect.DeepEqual(list, []string{domain, "other.example"}) {
			t.Errorf("domains = %v %v", list, err)
		}
		wrong := h.Account
		for _, key := range []*string{&wrong.ApplicationSecret, &wrong.Token, &wrong.KeySecret, &wrong.SecretAccessKey, &wrong.ClientSecret} {
			if *key != "" {
				*key = "wrong-one"
			}
		}
		if wrong.ServiceAccount != "" {
			wrong.ServiceAccount = strings.Replace(wrong.ServiceAccount, "virtualfleet@", "someone@", 1)
		}
		_, _, err = h.Provider(wrong).Domains(t.Context())
		if instance.CodeOf(err) != instance.CodeInvalid || strings.Contains(err.Error(), "wrong-one") {
			t.Errorf("a wrong key: %v", err)
		}
	})
}

// A domain that the key no longer opens says nothing of its records.
func TestAClosedDomain(t *testing.T) {
	everywhere(t, func(t *testing.T, h *dnstest.Host) {
		if h.Account.Kind == dns.OVH {
			t.Skip("its keys have a list of rights")
		}
		p := h.Provider(h.Account)
		made, err := p.Create(t.Context(), domain, dns.Record{Name: "shop", Type: dns.A, Value: "192.0.2.1", TTL: 300})
		if err != nil {
			t.Fatal(err)
		}
		h.Hide(domain)
		for range 2 {
			if _, err := p.Get(t.Context(), domain, made.ID); err == nil || errors.Is(err, dns.ErrNoRecord) {
				t.Errorf("get = %v", err)
			}
			if err := p.Delete(t.Context(), domain, made.ID); err == nil {
				t.Error("a removal that did not happen is a success")
			}
		}
	})
}

// Each page is the same as in web/src/app/dnsProviders.ts.
func TestKeysPages(t *testing.T) {
	for _, kind := range dns.Kinds() {
		page, advice, err := dns.KeysPage(kind, "", domain)
		if err != nil || !strings.HasPrefix(page, "https://") || (advice == "") != (kind == dns.OVH) {
			t.Errorf("%s: %s %q %v", kind, page, advice, err)
		}
	}
	for _, kind := range []dns.Kind{dns.GoDaddy, dns.Hostinger, dns.IONOS, dns.Infomaniak, dns.DigitalOcean, dns.Google, dns.Hetzner} {
		if _, advice, _ := dns.KeysPage(kind, "", domain); !strings.Contains(advice, "opens") {
			t.Errorf("%s does not say what the key opens: %s", kind, advice)
		}
	}
}

// What answers instead of plain values is shown, and stays.
func TestSpecialRecords(t *testing.T) {
	put := func(h *dnstest.Host, t dns.Type, value string) {
		h.Put(domain, dns.Record{Name: "shop", Type: t, Value: value, TTL: 600})
	}
	for name, start := range map[string]func(t *testing.T) *dnstest.Host{
		"route53": func(t *testing.T) *dnstest.Host {
			r := dnstest.NewRoute53(t, domain)
			r.Alias("shop."+domain, "lb.example.net")
			return &r.Host
		},
		"google": func(t *testing.T) *dnstest.Host {
			g := dnstest.NewGoogle(t, domain)
			put(&g.Host, dns.A, "192.0.2.1")
			g.Route("shop")
			return &g.Host
		},
		"azure": func(t *testing.T) *dnstest.Host {
			a := dnstest.NewAzure(t, domain)
			a.Alias("shop", "/subscriptions/sub-1/resourceGroups/web/providers/Microsoft.Network/publicIPAddresses/front")
			return &a.Host
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := start(t)
			p := h.Provider(h.Account)
			found, err := p.Find(t.Context(), domain, "shop", dns.A)
			if err != nil || len(found) != 1 || found[0].Value == "" || found[0].Value == "192.0.2.1" {
				t.Fatalf("found = %+v %v", found, err)
			}
			one := dns.Record{ID: found[0].ID, Name: "shop", Type: dns.A, Value: "192.0.2.7", TTL: 300}
			if _, err := p.Create(t.Context(), domain, one); instance.CodeOf(err) != instance.CodeInvalid {
				t.Errorf("create = %v", err)
			}
			if _, err := p.Update(t.Context(), domain, one); instance.CodeOf(err) != instance.CodeInvalid {
				t.Errorf("update = %v", err)
			}
			if err := p.Delete(t.Context(), domain, one.ID); err != nil {
				t.Errorf("delete = %v", err)
			}
			if changes := h.Changes(); len(changes) != 0 {
				t.Errorf("changes = %v", changes)
			}
		})
	}
	for name, h := range map[string]*dnstest.Host{
		"gandi": &dnstest.NewGandi(t, domain).Host, "hostinger": &dnstest.NewHostinger(t, domain).Host, "scaleway": &dnstest.NewScaleway(t, domain).Host,
	} {
		put(h, "ALIAS", "lb.example.net.")
		found, err := h.Provider(h.Account).Find(t.Context(), domain, "shop", dns.A, dns.AAAA, dns.CNAME)
		if err != nil || len(found) != 1 || found[0].Type != dns.CNAME || !strings.Contains(found[0].Value, "alias of lb.example.net") {
			t.Errorf("%s: found = %+v %v", name, found, err)
		}
	}
}

func TestScalewayDynamic(t *testing.T) {
	s := dnstest.NewScaleway(t, domain, "dev.example.net")
	p := s.Provider(s.Account)
	made, err := p.Create(t.Context(), domain, dns.Record{Name: "shop", Type: dns.A, Value: "192.0.2.1", TTL: 300})
	if err != nil {
		t.Fatal(err)
	}
	s.Balance(made.ID)
	if got, err := p.Get(t.Context(), domain, made.ID); err != nil || got.Same(made) {
		t.Errorf("got = %+v %v", got, err)
	}
	if list, _, err := p.Domains(t.Context()); err != nil || !slices.Contains(list, "dev.example.net") {
		t.Errorf("a zone of a subdomain is missing: %v %v", list, err)
	}
}

func TestHostingerDisabled(t *testing.T) {
	h := dnstest.NewHostinger(t, domain)
	h.Disable(domain, h.Put(domain, dns.Record{Name: "shop", Type: dns.A, Value: "192.0.2.1", TTL: 300}))
	p := h.Provider(h.Account)
	if found, err := p.Find(t.Context(), domain, "shop", dns.A); err != nil || len(found) != 0 {
		t.Errorf("found = %+v %v", found, err)
	}
	if _, err := p.Create(t.Context(), domain, dns.Record{Name: "shop", Type: dns.A, Value: "192.0.2.2", TTL: 300}); err == nil {
		t.Error("a change that Hostinger refuses is a success")
	}
}

func TestHetzner(t *testing.T) {
	h := dnstest.NewHetzner(t, domain, "copied.example")
	h.SetMode("copied.example", "secondary")
	p := h.Provider(h.Account)
	if list, _, err := p.Domains(t.Context()); err != nil || !reflect.DeepEqual(list, []string{domain}) {
		t.Errorf("domains = %v %v", list, err)
	}
	if err := p.Check(t.Context(), "copied.example"); err == nil || !strings.Contains(err.Error(), "not written at Hetzner") {
		t.Errorf("a copy: %v", err)
	}
	h.Fail()
	if _, err := p.Create(t.Context(), domain, dns.Record{Name: "shop", Type: dns.A, Value: "192.0.2.1", TTL: 300}); err == nil || !strings.Contains(err.Error(), "Action failed") {
		t.Errorf("a change that fails later: %v", err)
	}
}

func TestRoute53TwoZones(t *testing.T) {
	r := dnstest.NewRoute53(t, domain)
	r.Double(domain)
	if err := r.Provider(r.Account).Check(t.Context(), domain); err == nil || !strings.Contains(err.Error(), "2 public DNS zones") {
		t.Errorf("check = %v", err)
	}
}

func TestGoogleTokens(t *testing.T) {
	g := dnstest.NewGoogle(t, domain)
	p := g.Provider(g.Account)
	for range 3 {
		if err := p.Check(t.Context(), domain); err != nil {
			t.Fatal(err)
		}
	}
	if n := g.Given(); n != 1 {
		t.Errorf("%d tokens", n)
	}
	g.Expire()
	if err := p.Check(t.Context(), domain); err == nil {
		t.Error("an ended token still works")
	}
	if err := p.Check(t.Context(), domain); err != nil {
		t.Errorf("no other token was asked for: %v", err)
	}
}

func TestServiceAccount(t *testing.T) {
	file := dnstest.ServiceAccount("our-project")
	read, err := dns.ReadKeys(dns.Account{Kind: dns.Google}, file)
	if err != nil {
		t.Fatal(err)
	}
	a, err := dns.CheckAccount(read)
	if err != nil || strings.Contains(a.ServiceAccount, "token_uri") || strings.Contains(a.ServiceAccount, "\n") {
		t.Errorf("account = %v", err)
	}
	if again, err := dns.CheckAccount(a); err != nil || again != a {
		t.Errorf("the second time: %v", err)
	}
	for _, text := range []string{"", "hello", `{"type":"authorized_user"}`, strings.Replace(file, "BEGIN PRIVATE", "BEGIN", 1), strings.Repeat("x", 30_000)} {
		if _, err := dns.CheckAccount(dns.Account{Kind: dns.Google, ServiceAccount: text}); instance.CodeOf(err) != instance.CodeInvalid {
			t.Errorf("%.20q: %v", text, err)
		}
	}
}

// The metadata of a set stays, and nobody is written over.
func TestAzureKeepsTheRest(t *testing.T) {
	a := dnstest.NewAzure(t, domain)
	a.Put(domain, dns.Record{Name: "shop", Type: dns.A, Value: "192.0.2.9", TTL: 600})
	a.Label("shop", map[string]any{"owner": "web"})
	p := a.Provider(a.Account)
	ours := dns.Record{Name: "shop", Type: dns.A, Value: "192.0.2.1", TTL: 300}
	made, err := p.Create(t.Context(), domain, ours)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := json.Marshal(a.Metadata("shop")); string(got) != `{"owner":"web"}` {
		t.Errorf("metadata = %s", got)
	}
	a.Hurry(true)
	if err := p.Delete(t.Context(), domain, made.ID); instance.CodeOf(err) != instance.CodeUnavailable {
		t.Errorf("a change at the same time: %v", err)
	}
	if got := a.Online(domain, "shop"); len(got) != 2 {
		t.Errorf("online = %v", got)
	}
}
