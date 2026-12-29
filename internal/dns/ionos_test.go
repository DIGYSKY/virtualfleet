package dns_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/dns"
	"github.com/DIGYSKY/virtualfleet/internal/dns/dnstest"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func TestIONOSDomains(t *testing.T) {
	i := dnstest.NewIONOS(t, "b.example", "a.example", "copied.example")
	i.SetType("copied.example", "SLAVE")
	p := i.Provider(i.Account)
	list, expires, err := p.Domains(t.Context())
	if err != nil || !reflect.DeepEqual(list, []string{"a.example", "b.example"}) || !expires.IsZero() {
		t.Errorf("domains = %v %v %v", list, expires, err)
	}
	if err := p.Check(t.Context(), "copied.example"); err == nil || !strings.Contains(err.Error(), "not written at IONOS") {
		t.Errorf("a domain that is not hosted there: %v", err)
	}
	wrong := i.Account
	wrong.KeySecret = "wrong-one"
	_, _, err = i.Provider(wrong).Domains(t.Context())
	if instance.CodeOf(err) != instance.CodeInvalid || !strings.Contains(err.Error(), "does not know this key") || strings.Contains(err.Error(), "wrong-one") {
		t.Errorf("a wrong key: %v", err)
	}
}

// A record that is disabled is kept by IONOS, but is not in the DNS.
func TestIONOSDisabled(t *testing.T) {
	i := dnstest.NewIONOS(t, domain)
	p := i.Provider(i.Account)
	made, err := p.Create(t.Context(), domain, dns.Record{Name: "shop", Type: dns.A, Value: "192.0.2.1", TTL: 300})
	if err != nil {
		t.Fatal(err)
	}
	i.Disable(domain, made.ID)
	if got, err := p.Get(t.Context(), domain, made.ID); err != nil || got.Same(made) || !strings.Contains(got.Value, "disabled") {
		t.Errorf("got = %+v %v", got, err)
	}
	if found, err := p.Find(t.Context(), domain, "shop", dns.A); err != nil || len(found) != 0 {
		t.Errorf("found = %+v %v", found, err)
	}
	if _, err := p.Update(t.Context(), domain, made); err != nil {
		t.Fatal(err)
	}
	if got := i.Online(domain, "shop"); !reflect.DeepEqual(got, []string{"A 192.0.2.1"}) {
		t.Errorf("online = %v", got)
	}
}
