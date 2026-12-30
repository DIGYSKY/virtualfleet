package core

import (
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/certs/certstest"
	"github.com/DIGYSKY/virtualfleet/internal/dns"
	"github.com/DIGYSKY/virtualfleet/internal/dns/dnstest"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/nodeupdate"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

const (
	ourDomain = "example.org"
	ourIPv4   = "203.0.113.7"
	ourIPv6   = "2a01:db8::7"
)

// newRegistrarNode is a node that manages a domain at a fake OVH.
func newRegistrarNode(t *testing.T) *node {
	t.Helper()
	return nodeWith(t, &dnstest.NewOVH(t, ourDomain, "example.net").Host)
}

// atEveryProvider runs a test with each of the DNS providers.
func atEveryProvider(t *testing.T, test func(t *testing.T, n *node)) {
	t.Helper()
	for _, kind := range dns.Kinds() {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()
			test(t, nodeWith(t, dnstest.Fakes[kind](t, ourDomain, "example.net")))
		})
	}
}

func nodeWith(t *testing.T, names *dnstest.Host) *node {
	t.Helper()
	n := newNode(t)
	n.shutdown()
	n.names = names
	n.host.moves(ourIPv4, ourIPv6, nil)
	n.boot()
	if _, err := n.SetDNSAccess(t.Context(), "perso", n.names.Account); err != nil {
		t.Fatal(err)
	}
	if _, err := n.SetDomain(t.Context(), DomainRequest{Name: ourDomain, Access: new("perso")}); err != nil {
		t.Fatal(err)
	}
	return n
}

func (n *node) sub(host string) Subdomain {
	n.t.Helper()
	list, err := n.Subdomains(n.t.Context())
	if err != nil {
		n.t.Fatal(err)
	}
	for _, d := range list {
		if d.Host == host {
			return d
		}
	}
	return Subdomain{}
}

// online waits for what the Internet sees of a name.
func (n *node) online(name string, want ...string) {
	n.t.Helper()
	slices.Sort(want)
	n.eventually(name+" is "+strings.Join(want, ", "), func() bool { return slices.Equal(n.names.Online(ourDomain, name), want) })
}

// ages makes the registrar look at everything again.
func (n *node) ages() {
	n.registrar.mu.Lock()
	for _, a := range n.registrar.node {
		a.looked = time.Time{}
	}
	for _, h := range n.registrar.hosts {
		h.checked, h.next = time.Now().Add(-2*verifyEvery), time.Time{}
	}
	n.registrar.mu.Unlock()
	n.registrar.await(n.t.Context())
}

func TestDNSAccesses(t *testing.T) {
	ovh := dnstest.NewOVH(t, ourDomain, "example.net")
	n := nodeWith(t, &ovh.Host)
	ctx := t.Context()
	list, err := n.DNSAccesses(ctx)
	if err != nil || len(list) != 1 || list[0].Name != "perso" || !reflect.DeepEqual(list[0].Domains, []string{ourDomain}) {
		t.Errorf("accesses = %+v %v", list, err)
	}
	if opened, err := n.OpenedDomains(ctx, "perso"); err != nil || !reflect.DeepEqual(opened, []string{"example.net", ourDomain}) {
		t.Errorf("opened = %v %v", opened, err)
	}
	if list, err := n.Domains(ctx); err != nil || len(list) != 1 || !slices.Equal(list[0].Addresses, []string{ourIPv4, ourIPv6}) {
		t.Errorf("a domain without a subdomain leads to %+v %v", list, err)
	}
	bad := n.names.Account
	bad.ApplicationSecret = "x"
	if _, err := n.SetDNSAccess(ctx, "other", bad); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("a wrong key: %v", err)
	}
	if err := n.DeleteDNSAccess(ctx, "perso"); instance.CodeOf(err) != instance.CodeInUse {
		t.Errorf("delete what is used: %v", err)
	}
	ovh.SetRights(dnstest.Rights("example.net")...)
	if _, err := n.SetDNSAccess(ctx, "perso", n.names.Account); err == nil || !strings.Contains(err.Error(), ourDomain) {
		t.Errorf("keys that no longer open the domain: %v", err)
	}
	if _, err := n.SetDNSAccess(ctx, "second", n.names.Account); err != nil {
		t.Error(err)
	}
	if _, err := n.SetDomain(ctx, DomainRequest{Name: "example.net", Access: new("second")}); err != nil {
		t.Error(err)
	}
	if err := n.DeleteDomain(ctx, ourDomain, false); err != nil {
		t.Error(err)
	}
	if err := n.DeleteDNSAccess(ctx, "perso"); err != nil {
		t.Error(err)
	}
	if list, _ := n.Domains(ctx); len(list) != 1 || list[0].Access != "second" || !slices.Equal(list[0].LeadsTo, nodeAddresses) {
		t.Errorf("domains = %+v", list)
	}
}

// Each domain is written at its own provider.
func TestTwoProviders(t *testing.T) {
	n := newRegistrarNode(t)
	ctx := t.Context()
	other := dnstest.NewCloudflare(t, ourDomain, "example.net")
	n.registrar.lock.Lock()
	at := n.registrar.provider
	n.registrar.provider = func(a dns.Account) dns.Provider {
		if a.Kind == dns.Cloudflare {
			return other.Provider(a)
		}
		return at(a)
	}
	n.registrar.lock.Unlock()
	if _, err := n.SetDNSAccess(ctx, "cf", other.Account); err != nil {
		t.Fatal(err)
	}
	if _, err := n.SetDomain(ctx, DomainRequest{Name: "example.net", Access: new("cf")}); err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"blog." + ourDomain, "blog.example.net"} {
		if d, err := n.SetSubdomain(ctx, host, []string{ourIPv4}); err != nil || d.State != SubdomainOnline {
			t.Errorf("%s = %+v %v", host, d, err)
		}
	}
	n.online("blog", "A "+ourIPv4)
	if got := other.Online("example.net", "blog"); !slices.Equal(got, []string{"A " + ourIPv4}) {
		t.Errorf("at the other = %v", got)
	}
	if got := other.Online(ourDomain, "blog"); len(got) != 0 {
		t.Errorf("the other provider got the records of a domain that it does not manage: %v", got)
	}
}

func TestADomainServedElsewhere(t *testing.T) {
	n := newRegistrarNode(t)
	n.registrar.lock.Lock()
	n.registrar.resolver.NS = dnstest.Servers("ns1.cloudflare.example")
	n.registrar.lock.Unlock()
	_, err := n.SetDomain(t.Context(), DomainRequest{Name: "example.net", Access: new("perso")})
	if instance.CodeOf(err) != instance.CodeInvalid || !strings.Contains(err.Error(), "ns1.cloudflare.example") {
		t.Errorf("error = %v", err)
	}
}

func TestLifeOfASubdomain(t *testing.T) { atEveryProvider(t, lifeOfASubdomain) }

func lifeOfASubdomain(t *testing.T, n *node) {
	ctx := t.Context()
	n.names.Put(ourDomain, dns.Record{Name: "mail", Type: dns.A, Value: "192.0.2.25"})
	n.names.Changes()

	if _, err := n.PlanSubdomain(ctx, "blog."+ourDomain, nil); err != nil || len(n.names.Changes()) != 0 {
		t.Errorf("plan = %v", err)
	}
	d, err := n.SetSubdomain(ctx, "Blog."+ourDomain, nil)
	if err != nil || d.State != SubdomainOnline || !d.Inherits || len(d.Records) != 2 || !d.Asked {
		t.Fatalf("subdomain = %+v %v", d, err)
	}
	n.online("blog", "A "+ourIPv4, "AAAA "+ourIPv6)

	if d, err = n.SetSubdomain(ctx, "blog."+ourDomain, []string{"192.168.1.10"}); err != nil || d.Inherits {
		t.Fatalf("changed = %+v %v", d, err)
	}
	n.online("blog", "A 192.168.1.10")

	for host, code := range map[string]instance.Code{
		"mail." + ourDomain:   instance.CodeDomainInUse,
		"blog.example.net":    instance.CodeInvalid, // it is not managed
		"a b." + ourDomain:    instance.CodeInvalid,
		"192.168.1.1":         instance.CodeInvalid,
		"*." + ourDomain:      instance.CodeInvalid,
		"notexample.org.test": instance.CodeInvalid,
	} {
		if _, err := n.SetSubdomain(ctx, host, nil); instance.CodeOf(err) != code {
			t.Errorf("%s: %v", host, err)
		}
	}
	if _, err := n.SetSubdomain(ctx, "x."+ourDomain, []string{"127.0.0.300"}); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("a wrong address: %v", err)
	}
	if err := n.DeleteDomain(ctx, ourDomain, false); instance.CodeOf(err) != instance.CodeInUse {
		t.Errorf("delete a domain in use: %v", err)
	}
	if err := n.DeleteSubdomain(ctx, "blog."+ourDomain); err != nil {
		t.Fatal(err)
	}
	n.online("blog")
	n.online("mail", "A 192.0.2.25")
	if d := n.sub("blog." + ourDomain); d.Host != "" {
		t.Errorf("it stays: %+v", d)
	}
}

func TestTheNodeMoves(t *testing.T) { atEveryProvider(t, theNodeMoves) }

func theNodeMoves(t *testing.T, n *node) {
	if _, err := n.SetSubdomain(t.Context(), "blog."+ourDomain, nil); err != nil {
		t.Fatal(err)
	}
	id := n.sub("blog." + ourDomain).Records[0].ID
	n.host.moves("203.0.113.8", ourIPv6, nil)
	n.ages()
	n.online("blog", "A 203.0.113.8", "AAAA "+ourIPv6)
	_, renames := n.names.Provider(n.names.Account).(dns.Renaming)
	if again := n.sub("blog." + ourDomain).Records[0].ID; again != id && !renames {
		t.Errorf("the record %s became %s", id, again)
	}

	n.host.moves("", "", errors.New("no answer"))
	n.ages()
	n.host.moves("203.0.113.8", "", nil) // IPv6 is lost, perhaps for a moment
	n.ages()
	n.online("blog", "A 203.0.113.8", "AAAA "+ourIPv6)
	n.registrar.mu.Lock()
	n.registrar.node[dns.AAAA].lost = time.Now().Add(-2 * lostAfter)
	n.registrar.mu.Unlock()
	n.ages()
	n.online("blog", "A 203.0.113.8")
}

func TestARestartKeepsTheRecords(t *testing.T) {
	n := newRegistrarNode(t)
	if _, err := n.SetSubdomain(t.Context(), "blog."+ourDomain, nil); err != nil {
		t.Fatal(err)
	}
	n.names.Changes()
	n.shutdown()
	n.host.moves("", "", errors.New("the network is not there yet"))
	n.boot()
	n.eventually("it is judged", func() bool { return n.sub("blog."+ourDomain).State == SubdomainOnline })
	n.online("blog", "A "+ourIPv4, "AAAA "+ourIPv6)
	if changes := n.names.Changes(); len(changes) != 0 {
		t.Errorf("changes = %v", changes)
	}
}

func TestChangedAtTheProvider(t *testing.T) { atEveryProvider(t, changedAtTheProvider) }

func changedAtTheProvider(t *testing.T, n *node) {
	ctx, host := t.Context(), "blog."+ourDomain
	d, err := n.SetSubdomain(ctx, host, []string{ourIPv4})
	if err != nil {
		t.Fatal(err)
	}
	n.names.Edit(ourDomain, d.Records[0].ID, "192.0.2.99")
	n.ages()
	if d = n.sub(host); d.State != SubdomainChanged || len(d.Records) != 1 || d.Records[0].Value != "192.0.2.99" {
		t.Errorf("changed = %+v", d)
	}
	n.online("blog", "A 192.0.2.99") // VirtualFleet does not write over it
	n.eventually("an alert says it", func() bool {
		list, err := n.Alerts(ctx)
		return err == nil && slices.ContainsFunc(list, func(a Alert) bool { return a.Kind == SubdomainAlert && a.Host == host })
	})
	if d, err = n.RepairSubdomain(ctx, host); err != nil || d.State != SubdomainOnline {
		t.Errorf("repaired = %+v %v", d, err)
	}
	n.online("blog", "A "+ourIPv4)

	n.names.Edit(ourDomain, d.Records[0].ID, "")
	n.ages()
	if d = n.sub(host); d.State != SubdomainChanged || len(d.Records) != 0 {
		t.Errorf("deleted there = %+v", d)
	}
	if d, err = n.RepairSubdomain(ctx, host); err != nil || d.State != SubdomainOnline {
		t.Errorf("made again = %+v %v", d, err)
	}
	n.online("blog", "A "+ourIPv4)

	n.names.Edit(ourDomain, d.Records[0].ID, "192.0.2.99")
	if err := n.DeleteSubdomain(ctx, host); err != nil {
		t.Fatal(err)
	}
	n.online("blog", "A 192.0.2.99") // it is no longer ours
}

func TestAProviderThatFails(t *testing.T) { atEveryProvider(t, aProviderThatFails) }

func aProviderThatFails(t *testing.T, n *node) {
	ctx, host := t.Context(), "blog."+ourDomain
	n.names.Break(true)
	d, err := n.SetSubdomain(ctx, host, nil)
	if err != nil || d.State != SubdomainFailed || !strings.Contains(d.Problem, "500") {
		t.Fatalf("broken = %+v %v", d, err)
	}
	n.names.Break(false)
	if d, err = n.RepairSubdomain(ctx, host); err != nil || d.State != SubdomainOnline {
		t.Errorf("repaired = %+v %v", d, err)
	}
	n.online("blog", "A "+ourIPv4, "AAAA "+ourIPv6)

	n.names.Break(true)
	if err := n.DeleteSubdomain(ctx, host); err != nil {
		t.Fatal(err)
	}
	if d = n.sub(host); !d.Removing || d.State != SubdomainFailed {
		t.Errorf("a removal that fails = %+v", d)
	}
	if err := n.DeleteDomain(ctx, ourDomain, true); err != nil {
		t.Errorf("forget = %v", err)
	}
	if list, err := n.Subdomains(ctx); err != nil || len(list) != 0 {
		t.Errorf("subdomains = %+v %v", list, err)
	}
	n.names.Break(false)
	n.registrar.await(ctx)
	n.online("blog", "A "+ourIPv4, "AAAA "+ourIPv6) // left there, as asked
}

// A record is made, and the server stops before it knows it.
func TestAnAnswerThatWasLost(t *testing.T) { atEveryProvider(t, anAnswerThatWasLost) }

func anAnswerThatWasLost(t *testing.T, n *node) {
	host := "blog." + ourDomain
	if _, err := n.SetSubdomain(t.Context(), host, []string{ourIPv4}); err != nil {
		t.Fatal(err)
	}
	list, err := n.state.DNSRecords(t.Context())
	if err != nil || len(list) != 1 {
		t.Fatalf("records = %+v %v", list, err)
	}
	n.shutdown()
	n.boot()
	list[0].Record.ID = ""
	if _, err := n.state.PutDNSRecord(t.Context(), list[0]); err != nil {
		t.Fatal(err)
	}
	n.ages()
	n.eventually("it is found again", func() bool { return n.sub(host).State == SubdomainOnline && len(n.sub(host).Records) == 1 })
	n.online("blog", "A "+ourIPv4)
}

func TestAnEntrypointWithItsSubdomain(t *testing.T) {
	n := newRegistrarNode(t)
	ctx := t.Context()
	site, port := n.site(hello), freePort(t)
	n.create("web")
	n.names.Put(ourDomain, dns.Record{Name: "old", Type: dns.CNAME, Value: "elsewhere.example.net."})

	req := entry("front", "web", port, site)
	req.Host = new("shop." + ourDomain)
	checks, err := n.CheckEntrypoint(ctx, EntrypointRequest{Target: req.Target, TargetPort: req.TargetPort, Protocol: req.Protocol, Port: req.Port, Host: req.Host})
	if err != nil || !slices.ContainsFunc(checks, func(c CheckResult) bool { return c.Reason == "domain_managed" }) {
		t.Errorf("checks = %+v %v", checks, err)
	}
	plan, err := n.PlanEntrypoint(ctx, req)
	if err != nil || !strings.Contains(strings.Join(plan.Actions, " "), "shop."+ourDomain+" lead to this node") {
		t.Errorf("plan = %+v %v", plan, err)
	}
	n.open(req)
	n.online("shop", "A "+ourIPv4, "AAAA "+ourIPv6)
	n.eventually("the entrypoint knows it", func() bool {
		d := n.entrypoint("front").Subdomain
		return d != nil && d.State == SubdomainOnline && slices.Equal(d.Entrypoints, []string{"front"})
	})
	if err := n.DeleteSubdomain(ctx, "shop."+ourDomain); instance.CodeOf(err) != instance.CodeInUse {
		t.Errorf("delete what an entrypoint needs: %v", err)
	}

	// A record that VirtualFleet did not make stays, and the entrypoint does without.
	old := entry("old", "web", port, site)
	old.Host, old.DNS = new("old."+ourDomain), new(true)
	if _, err := n.CreateEntrypoint(ctx, old); instance.CodeOf(err) != instance.CodeDomainInUse {
		t.Errorf("a name that is taken: %v", err)
	}
	old.DNS = nil
	if e := n.open(old); e.Spec.DNS || e.Subdomain != nil {
		t.Errorf("by default: %+v", e)
	}
	outside := entry("outside", "web", port, site)
	outside.Host, outside.DNS = new("shop.example.com"), new(true)
	if _, err := n.CreateEntrypoint(ctx, outside); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("a domain that is not managed: %v", err)
	}

	if _, err := n.ChangeEntrypoint(ctx, EntrypointRequest{Name: "front", Host: new("store." + ourDomain)}); err != nil {
		t.Fatal(err)
	}
	n.online("store", "A "+ourIPv4, "AAAA "+ourIPv6)
	n.online("shop")
	n.act(instance.Delete, "web") // and its entrypoints with it
	n.online("store")
	n.online("old", "CNAME elsewhere.example.net.")
}

// A new version that does not answer goes, and its state with it: a record that it made
// would no longer be known as ours.
func TestAReturnToTheOldVersionKeepsTheRecords(t *testing.T) {
	n := newRegistrarNode(t)
	n.names.Break(true)
	if d, err := n.SetSubdomain(t.Context(), "shop."+ourDomain, nil); err != nil || d.State != SubdomainFailed {
		t.Fatalf("subdomain = %+v %v", d, err)
	}
	rows, err := n.state.DNSRecords(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows { // as if the provider had stopped answering just before the first one
		if err := n.state.DeleteDNSRecord(t.Context(), row.ID); err != nil {
			t.Fatal(err)
		}
	}
	n.shutdown()
	before, err := os.ReadFile(n.path)
	if err != nil {
		t.Fatal(err)
	}
	n.names.Break(false)
	n.updates(nodeupdate.Installing)
	n.boot() // the new version
	n.registrar.await(t.Context())
	n.online("shop")

	n.shutdown()
	if err := os.WriteFile(n.path, before, 0o600); err != nil {
		t.Fatal(err)
	}
	n.boot() // the old one, that must answer before the update ends
	n.updates(nodeupdate.Returned)
	n.online("shop", "A "+ourIPv4, "AAAA "+ourIPv6)
	if d := n.sub("shop." + ourDomain); d.State != SubdomainOnline {
		t.Errorf("subdomain = %+v", d)
	}
}

func TestACertificateByTheDNS(t *testing.T) {
	for _, kind := range dns.Kinds() { // one at a time: the authority is in the environment
		t.Run(string(kind), func(t *testing.T) {
			aCertificateByTheDNS(t, nodeWith(t, dnstest.Fakes[kind](t, ourDomain, "example.net")))
		})
	}
}

func aCertificateByTheDNS(t *testing.T, n *node) {
	n.shutdown()
	n.authority = certstest.NewWith(t, 1, n.names.DNS) // nobody can come through the port of HTTPS
	n.boot()
	site, port := n.site(hello), freePort(t)
	n.create("web")
	req := entry("front", "web", port, site)
	req.Protocol, req.Host = new(traffic.HTTPS), new("shop."+ourDomain)
	n.open(req)
	n.eventually("the certificate is there", func() bool { return n.entrypoint("front").Certificate.State == CertificateValid })
	n.online("_acme-challenge.shop")
	n.online("shop", "A "+ourIPv4, "AAAA "+ourIPv6)
	n.eventually("nothing is left", func() bool {
		list, err := n.state.DNSRecords(t.Context())
		return err == nil && !slices.ContainsFunc(list, func(r store.DNSRecord) bool { return r.Type == dns.TXT })
	})
	n.eventually("HTTPS answers", func() bool { return n.serial(port, *req.Host) != "" })
}

func TestCertificatesWaitForTheEndOfAnUpdate(t *testing.T) {
	n := newRegistrarNode(t)
	n.shutdown()
	n.authority = certstest.NewWith(t, 1, n.names.DNS)
	n.boot()
	site := n.site(hello)
	n.create("web")
	n.updates(nodeupdate.Installing)
	req := entry("front", "web", freePort(t), site)
	req.Protocol, req.Host = new(traffic.HTTPS), new("shop."+ourDomain)
	n.open(req)
	if wait := n.certifier.round(t.Context()); wait != installCheck {
		t.Errorf("it looks again after %s", wait)
	}
	if key, err := n.state.Secret(t.Context(), "acme-account "+n.certifier.directory()); err != nil || key != "" {
		t.Errorf("it already has an account at the authority: %v", err)
	}
	n.updates(nodeupdate.Done)
	n.eventually("the certificate is there", func() bool { return n.entrypoint("front").Certificate.State == CertificateValid })
}

func TestAProofNeverHidesAName(t *testing.T) {
	n := newRegistrarNode(t)
	n.names.Put(ourDomain, dns.Record{Name: "*", Type: dns.A, Value: ourIPv4})
	if _, ok := n.registrar.provable(t.Context(), "shop."+ourDomain); ok {
		t.Error("a proof would hide shop, that only the star makes exist")
	}
	if _, ok := n.registrar.provable(t.Context(), "shop.example.com"); ok {
		t.Error("a proof for a domain that is not managed")
	}
	n.names.Put(ourDomain, dns.Record{Name: "shop", Type: dns.A, Value: ourIPv4})
	if domain, ok := n.registrar.provable(t.Context(), "shop."+ourDomain); !ok || domain != ourDomain {
		t.Errorf("provable = %s %v", domain, ok)
	}
}
