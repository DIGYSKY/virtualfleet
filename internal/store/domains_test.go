package store

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/dns"
)

func TestDomains(t *testing.T) {
	s, _ := temporary(t)
	ctx := t.Context()
	a := DNSAccess{ID: "a1", Name: "perso", ChangedAt: time.UnixMilli(1000).UTC(), Account: dns.Account{Kind: dns.OVH, Region: "eu", ApplicationKey: "k", ApplicationSecret: "very secret"}}
	must(t, s.PutDNSAccess(ctx, a))
	if err := s.PutDNSAccess(ctx, DNSAccess{ID: "a2", Name: "perso"}); !errors.Is(err, ErrNameTaken) {
		t.Errorf("same name: %v", err)
	}
	a.ChangedAt = time.UnixMilli(2000).UTC()
	must(t, s.PutDNSAccess(ctx, a))
	if list, err := s.DNSAccesses(ctx); err != nil || !reflect.DeepEqual(list, []DNSAccess{a}) {
		t.Errorf("accesses = %+v %v", list, err)
	}
	var config string
	must(t, s.db.QueryRowContext(ctx, `SELECT config FROM dns_accesses`).Scan(&config))
	if config == "" || strings.Contains(config, "very secret") {
		t.Errorf("the keys are in clear: %s", config)
	}

	d := Domain{Name: "example.org", AccessID: "a1", LeadsTo: []string{"ipv4"}}
	if err := s.PutDomain(ctx, Domain{Name: "example.net", AccessID: "none"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("no such access: %v", err)
	}
	must(t, s.PutDomain(ctx, d))
	if err := s.DeleteDNSAccess(ctx, "a1"); !errors.Is(err, ErrNotEmpty) {
		t.Errorf("an access in use: %v", err)
	}
	if err := s.PutSubdomain(ctx, Subdomain{Host: "a.example.net", Domain: "example.net"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("no such domain: %v", err)
	}
	sub := Subdomain{Host: "blog.example.org", Domain: d.Name, LeadsTo: []string{"192.0.2.1"}}
	must(t, s.PutSubdomain(ctx, sub))
	if list, err := s.Subdomains(ctx); err != nil || !reflect.DeepEqual(list, []Subdomain{sub}) {
		t.Errorf("subdomains = %+v %v", list, err)
	}

	rec, err := s.PutDNSRecord(ctx, DNSRecord{Domain: d.Name, Record: dns.Record{Name: "blog", Type: dns.A, Value: "192.0.2.1"}})
	must(t, err)
	rec.Record.ID, rec.Value = "77", "192.0.2.2"
	_, err = s.PutDNSRecord(ctx, rec)
	must(t, err)
	if list, err := s.DNSRecords(ctx); err != nil || !reflect.DeepEqual(list, []DNSRecord{rec}) || list[0].ID == 0 {
		t.Errorf("records = %+v %v", list, err)
	}
	must(t, s.DeleteDNSRecord(ctx, rec.ID))
	must(t, s.DeleteDNSRecord(ctx, rec.ID)) // twice is not an error
	must(t, s.DeleteSubdomain(ctx, sub.Host))
	must(t, s.PutSubdomain(ctx, sub))
	must(t, s.DeleteDomain(ctx, d.Name))
	if list, err := s.Subdomains(ctx); err != nil || len(list) != 0 {
		t.Errorf("subdomains of no domain = %+v %v", list, err)
	}
	must(t, s.DeleteDNSAccess(ctx, "a1"))
}
