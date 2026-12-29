package dns_test

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/dns"
	"github.com/DIGYSKY/virtualfleet/internal/dns/dnstest"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func TestCloudflareDomains(t *testing.T) {
	var names []string
	for i := range 60 { // more than one page
		names = append(names, fmt.Sprintf("d%02d.example", i))
	}
	c := dnstest.NewCloudflare(t, names...)
	c.SetExpiration("2027-01-31T10:00:00Z")
	c.SetType("d03.example", "secondary")
	c.Hide("d04.example")
	want := append(append([]string{}, names[:3]...), names[5:]...)
	for _, token := range []string{"cfut_token", "cfat_token"} { // of a person, and of an account
		c.Account.Token = token
		list, expires, err := c.Provider(c.Account).Domains(t.Context())
		if err != nil || !reflect.DeepEqual(list, want) || expires.Format(time.RFC3339) != "2027-01-31T10:00:00Z" {
			t.Errorf("%s = %v %v %v", token, list, expires, err)
		}
	}
	c.SetExpiration("")
	if _, expires, err := c.Provider(c.Account).Domains(t.Context()); err != nil || !expires.IsZero() {
		t.Errorf("a token without an end = %v %v", expires, err)
	}
}

func TestCloudflareCheck(t *testing.T) {
	c := dnstest.NewCloudflare(t, domain, "half.example")
	c.SetType("half.example", "partial")
	p := c.Provider(c.Account)
	if err := p.Check(t.Context(), "half.example"); err == nil || !strings.Contains(err.Error(), "not written at Cloudflare") {
		t.Errorf("a domain that is not hosted there: %v", err)
	}
	c.SetReadOnly()
	if err := p.Check(t.Context(), domain); err == nil || !strings.Contains(err.Error(), "DNS Edit") {
		t.Errorf("read only: %v", err)
	}
	wrong := c.Account
	wrong.Token = "secret-one"
	_, _, err := c.Provider(wrong).Domains(t.Context())
	if instance.CodeOf(err) != instance.CodeInvalid || !strings.Contains(err.Error(), "does not know this token") || strings.Contains(err.Error(), "secret-one") {
		t.Errorf("a wrong token: %v", err)
	}
}

func TestCloudflareKeepsWhatItsOwnerSet(t *testing.T) {
	c := dnstest.NewCloudflare(t, domain)
	p := c.Provider(c.Account)
	made, err := p.Create(t.Context(), domain, dns.Record{Name: "shop", Type: dns.A, Value: "192.0.2.1", TTL: 300})
	if err != nil {
		t.Fatal(err)
	}
	if proxied, comment := c.Look(made.ID); proxied || comment != "VirtualFleet" {
		t.Errorf("made with %v %q", proxied, comment)
	}
	c.Dress(made.ID, "mine")
	made.Value = "192.0.2.2"
	if _, err := p.Update(t.Context(), domain, made); err != nil {
		t.Fatal(err)
	}
	if proxied, comment := c.Look(made.ID); !proxied || comment != "mine" {
		t.Errorf("kept %v %q", proxied, comment)
	}
}

// A token that no longer opens a domain says nothing of its records.
func TestCloudflareClosedDomain(t *testing.T) {
	c := dnstest.NewCloudflare(t, domain)
	p := c.Provider(c.Account)
	made, err := p.Create(t.Context(), domain, dns.Record{Name: "shop", Type: dns.A, Value: "192.0.2.1", TTL: 300})
	if err != nil {
		t.Fatal(err)
	}
	c.Hide(domain)
	for range 2 {
		if _, err := p.Get(t.Context(), domain, made.ID); err == nil || errors.Is(err, dns.ErrNoRecord) {
			t.Errorf("get = %v", err)
		}
		if err := p.Delete(t.Context(), domain, made.ID); err == nil {
			t.Error("a removal that did not happen is a success")
		}
	}
}

func TestCloudflareKeysPage(t *testing.T) {
	// The same address as web/src/app/dnsProviders.ts.
	want := "https://dash.cloudflare.com/profile/api-tokens?permissionGroupKeys=" +
		"%5B%7B%22key%22%3A%22zone%22%2C%22type%22%3A%22read%22%7D%2C%7B%22key%22%3A%22dns%22%2C%22type%22%3A%22edit%22%7D%5D" +
		"&accountId=*&zoneId=all&name=VirtualFleet"
	if got, advice, err := dns.KeysPage(dns.Cloudflare, "", domain); err != nil || got != want || !strings.Contains(advice, "choose only "+domain) {
		t.Errorf("url = %s %q %v", got, advice, err)
	}
}
