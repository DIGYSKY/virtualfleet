package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/dns"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const maxLeadsTo = 8 // addresses of a subdomain

// nodeAddresses is where a domain leads unless the user says otherwise.
var nodeAddresses = []string{NodeIPv4, NodeIPv6}

// DNSAccess opens domains at a DNS provider. Its keys never come out.
type DNSAccess struct {
	Name      string
	Kind      dns.Kind
	Region    string
	ExpiresAt time.Time
	ChangedAt time.Time
	Domains   []string // that VirtualFleet manages with it
}

// Domain is one whose records VirtualFleet writes.
type Domain struct {
	Name       string
	Access     string
	LeadsTo    []string // addresses, or NodeIPv4 and NodeIPv6
	Addresses  []string // what it stands for now, as far as it is known
	Problem    string   // why an address of the node is not known
	Subdomains int
}

// Subdomain is a name that VirtualFleet makes lead somewhere.
type Subdomain struct {
	Host        string
	Domain      string
	LeadsTo     []string
	Inherits    bool     // it leads where its domain does
	Asked       bool     // by someone, and not only by an entrypoint
	Entrypoints []string // that need it
	Previews    []string // the apps that show their pull requests under it
	Removing    bool     // nobody needs it any more
	State       SubdomainState
	Problem     string
	Since       time.Time    // when it went wrong
	Records     []dns.Record // online, as far as VirtualFleet knows
}

func toDNSAccess(a store.DNSAccess, domains []store.Domain) DNSAccess {
	out := DNSAccess{Name: a.Name, Kind: a.Account.Kind, Region: a.Account.Region, ExpiresAt: a.Account.ExpiresAt, ChangedAt: a.ChangedAt}
	for _, d := range domains {
		if d.AccessID == a.ID {
			out.Domains = append(out.Domains, d.Name)
		}
	}
	return out
}

// DNSAccesses lists the accesses to the DNS providers.
func (s *Service) DNSAccesses(ctx context.Context) ([]DNSAccess, error) {
	list, err := s.store.DNSAccesses(ctx)
	if err != nil {
		return nil, err
	}
	domains, err := s.store.Domains(ctx)
	out := make([]DNSAccess, 0, len(list))
	for _, a := range list {
		out = append(out, toDNSAccess(a, domains))
	}
	return out, err
}

func (s *Service) findDNSAccess(ctx context.Context, name string) (store.DNSAccess, error) {
	list, err := s.store.DNSAccesses(ctx)
	if err != nil {
		return store.DNSAccess{}, err
	}
	i := slices.IndexFunc(list, func(a store.DNSAccess) bool { return a.Name == name })
	if i < 0 {
		return store.DNSAccess{}, instance.Errorf(instance.CodeNotFound, "no access to a DNS provider is named %q", name)
	}
	return list[i], nil
}

// SetDNSAccess keeps an access, once it has worked. It replaces the keys of the
// one that has this name, if they open the same domains.
func (s *Service) SetDNSAccess(ctx context.Context, name string, account dns.Account) (DNSAccess, error) {
	if err := checkName("access", name); err != nil {
		return DNSAccess{}, err
	}
	account, err := dns.CheckAccount(account)
	if err != nil {
		return DNSAccess{}, err
	}
	p := s.registrar.provider(account)
	if _, account.ExpiresAt, err = p.Domains(ctx); err != nil {
		return DNSAccess{}, err
	}
	s.domainLock.Lock()
	defer s.domainLock.Unlock()
	a, err := s.findDNSAccess(ctx, name)
	if instance.CodeOf(err) == instance.CodeNotFound {
		a, err = store.DNSAccess{ID: uuid.NewV4().String(), Name: name}, nil
	}
	if err != nil {
		return DNSAccess{}, err
	}
	domains, err := s.store.Domains(ctx)
	if err != nil {
		return DNSAccess{}, err
	}
	for _, d := range toDNSAccess(a, domains).Domains {
		if err := p.Check(ctx, d); err != nil {
			return DNSAccess{}, fmt.Errorf("%s: %w", d, err)
		}
	}
	a.Account, a.ChangedAt = account, time.Now().UTC().Truncate(time.Millisecond)
	if err := s.store.PutDNSAccess(ctx, a); errors.Is(err, store.ErrNameTaken) {
		return DNSAccess{}, instance.Errorf(instance.CodeNameTaken, "the name %q has just been taken", name)
	} else if err != nil {
		return DNSAccess{}, err
	}
	s.registrar.again()
	s.publish(DomainEvent, "access changed")
	return toDNSAccess(a, domains), nil
}

func (s *Service) checkDeleteDNSAccess(ctx context.Context, name string) (store.DNSAccess, error) {
	a, err := s.findDNSAccess(ctx, name)
	if err != nil {
		return a, err
	}
	domains, err := s.store.Domains(ctx)
	if err != nil {
		return a, err
	}
	if used := toDNSAccess(a, domains).Domains; len(used) > 0 {
		return a, instance.Errorf(instance.CodeInUse, "the access %q still opens %s: stop managing them first", name, strings.Join(used, ", "))
	}
	return a, nil
}

// PlanDeleteDNSAccess says what DeleteDNSAccess would do.
func (s *Service) PlanDeleteDNSAccess(ctx context.Context, name string) (Plan, error) {
	if _, err := s.checkDeleteDNSAccess(ctx, name); err != nil {
		return Plan{}, err
	}
	return Plan{Actions: []string{"forget the access " + name, "leave its keys as they are: delete them at the provider"}}, nil
}

// DeleteDNSAccess forgets an access that no domain needs.
func (s *Service) DeleteDNSAccess(ctx context.Context, name string) error {
	s.domainLock.Lock()
	defer s.domainLock.Unlock()
	a, err := s.checkDeleteDNSAccess(ctx, name)
	if err != nil {
		return err
	}
	if err := s.store.DeleteDNSAccess(ctx, a.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	s.publish(DomainEvent, "access deleted")
	return nil
}

// OpenedDomains asks the provider for the domains that an access opens.
func (s *Service) OpenedDomains(ctx context.Context, name string) ([]string, error) {
	a, err := s.findDNSAccess(ctx, name)
	if err != nil {
		return nil, err
	}
	list, _, err := s.registrar.clientOf(a).Domains(ctx)
	return list, err
}

func checkHost(what, host string) (string, error) {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if len(host) > maxHost || !hostPattern.MatchString(host) || !strings.Contains(host, ".") || netip.Addr.IsValid(parseAddress(host)) {
		return "", invalid("invalid %s %q: use a full name such as example.org, in its xn-- form if it has accents", what, host)
	}
	return host, nil
}

func parseAddress(text string) netip.Addr {
	address, _ := netip.ParseAddr(text)
	return address
}

// checkLeadsTo reads the addresses of a domain or of a subdomain.
func checkLeadsTo(list []string) ([]string, error) {
	var out []string
	for _, one := range list {
		one = strings.ToLower(strings.TrimSpace(one))
		if one != NodeIPv4 && one != NodeIPv6 {
			address := parseAddress(one).Unmap()
			if !address.IsValid() || address.Zone() != "" || address.IsUnspecified() || address.IsMulticast() || address.IsLinkLocalUnicast() {
				return nil, invalid("invalid address %q: use an IP address, or %s and %s for those of the node", one, NodeIPv4, NodeIPv6)
			}
			one = address.String()
		}
		if !slices.Contains(out, one) {
			out = append(out, one)
		}
	}
	if len(out) > maxLeadsTo {
		return nil, invalid("a subdomain leads to %d addresses at most", maxLeadsTo)
	}
	return out, nil
}

// Domains lists the domains that VirtualFleet manages.
func (s *Service) Domains(ctx context.Context) ([]Domain, error) {
	list, err := s.store.Domains(ctx)
	if err != nil || len(list) == 0 {
		return []Domain{}, err
	}
	accesses, err := s.store.DNSAccesses(ctx)
	if err != nil {
		return nil, err
	}
	wishes, err := s.registrar.wishes(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Domain, 0, len(list))
	for _, d := range list {
		one := Domain{Name: d.Name, LeadsTo: d.LeadsTo}
		one.Addresses, one.Problem = s.registrar.now(d.LeadsTo)
		for _, a := range accesses {
			if a.ID == d.AccessID {
				one.Access = a.Name
			}
		}
		for _, w := range wishes {
			if w.domain.Name == d.Name {
				one.Subdomains++
			}
		}
		out = append(out, one)
	}
	return out, nil
}

// DomainRequest asks to manage a domain, or to change how. What is nil does not
// change.
type DomainRequest struct {
	Name    string
	Access  *string
	LeadsTo *[]string
}

// SetDomain makes VirtualFleet manage a domain. Only the domain of the web interface
// gets records at once, if it is there and has none.
func (s *Service) SetDomain(ctx context.Context, req DomainRequest) (Domain, error) {
	name, err := checkHost("domain", req.Name)
	if err != nil {
		return Domain{}, err
	}
	s.domainLock.Lock()
	defer s.domainLock.Unlock()
	list, err := s.store.Domains(ctx)
	if err != nil {
		return Domain{}, err
	}
	d := store.Domain{Name: name, LeadsTo: nodeAddresses}
	if i := slices.IndexFunc(list, func(d store.Domain) bool { return d.Name == name }); i >= 0 {
		d = list[i]
	}
	if req.LeadsTo != nil {
		if d.LeadsTo, err = checkLeadsTo(*req.LeadsTo); err != nil {
			return Domain{}, err
		}
		if len(d.LeadsTo) == 0 {
			d.LeadsTo = nodeAddresses
		}
	}
	if req.Access != nil {
		a, err := s.findDNSAccess(ctx, *req.Access)
		if err != nil {
			return Domain{}, err
		}
		if d.AccessID != a.ID {
			if err := s.registrar.checkDomain(ctx, a, name); err != nil {
				return Domain{}, err
			}
		}
		d.AccessID = a.ID
	}
	if d.AccessID == "" {
		return Domain{}, invalid("the access that opens %s is missing", name)
	}
	if err := s.store.PutDomain(ctx, d); err != nil {
		return Domain{}, err
	}
	s.publish(DomainEvent, "domain changed")
	s.registrar.await(ctx)
	return s.domain(ctx, name)
}

func (s *Service) domain(ctx context.Context, name string) (Domain, error) {
	list, err := s.Domains(ctx)
	if err != nil {
		return Domain{}, err
	}
	i := slices.IndexFunc(list, func(d Domain) bool { return d.Name == name })
	if i < 0 {
		return Domain{}, instance.Errorf(instance.CodeNotFound, "VirtualFleet does not manage the domain %q", name)
	}
	return list[i], nil
}

// checkDomain makes sure that the records of a domain can be changed there, and
// that the Internet reads them.
func (r *registrar) checkDomain(ctx context.Context, a store.DNSAccess, name string) error {
	p := r.clientOf(a)
	if err := p.Check(ctx, name); err != nil {
		return err
	}
	theirs, err := p.Servers(ctx, name)
	if err != nil || len(theirs) == 0 {
		return err
	}
	used, err := r.resolver.Servers(ctx, name)
	if err != nil || len(used) == 0 {
		return nil //nolint:nilerr // the node cannot tell: this does not make the domain wrong
	}
	if !slices.ContainsFunc(used, func(one string) bool { return slices.Contains(theirs, one) }) {
		return invalid("the DNS servers of %s are %s, and not those of this access (%s): what VirtualFleet writes there would have no effect",
			name, strings.Join(used, ", "), strings.Join(theirs, ", "))
	}
	return nil
}

// needs lists what uses a domain, in words.
func (s *Service) needs(ctx context.Context, name string) ([]string, error) {
	list, err := s.Subdomains(ctx)
	var out []string
	for _, d := range list {
		if d.Domain == name && d.State != SubdomainForeign {
			out = append(out, d.Host)
		}
	}
	return out, err
}

// PlanDeleteDomain says what DeleteDomain would do.
func (s *Service) PlanDeleteDomain(ctx context.Context, name string, forget bool) (Plan, error) {
	hosts, err := s.checkDeleteDomain(ctx, name, forget)
	if err != nil {
		return Plan{}, err
	}
	plan := Plan{Actions: []string{"stop managing the domain " + name + ", which stays at its provider"}}
	if len(hosts) > 0 {
		plan.Actions = append(plan.Actions, "leave the records of "+strings.Join(hosts, ", ")+" at the provider, without looking after them")
	}
	return plan, nil
}

func (s *Service) checkDeleteDomain(ctx context.Context, name string, forget bool) ([]string, error) {
	if _, err := s.domain(ctx, name); err != nil {
		return nil, err
	}
	hosts, err := s.needs(ctx, name)
	if err == nil && len(hosts) > 0 && !forget {
		err = instance.Errorf(instance.CodeInUse, "VirtualFleet still looks after %s: delete them first, or leave their records at the provider", strings.Join(hosts, ", "))
	}
	return hosts, err
}

// DeleteDomain stops managing a domain. With forget, the records that VirtualFleet made
// stay at the provider.
func (s *Service) DeleteDomain(ctx context.Context, name string, forget bool) error {
	s.domainLock.Lock()
	defer s.domainLock.Unlock()
	if _, err := s.checkDeleteDomain(ctx, name, forget); err != nil {
		return err
	}
	s.registrar.lock.Lock() // no record must be made meanwhile
	defer s.registrar.lock.Unlock()
	if err := s.store.DeleteDomain(ctx, name); err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	s.publish(DomainEvent, "domain deleted")
	s.registrar.wake()
	return nil
}

// Subdomains lists the names that VirtualFleet makes lead somewhere.
func (s *Service) Subdomains(ctx context.Context) ([]Subdomain, error) {
	wishes, err := s.registrar.wishes(ctx)
	if err != nil {
		return nil, err
	}
	records, err := s.store.DNSRecords(ctx)
	if err != nil {
		return nil, err
	}
	byHost := map[string]*Subdomain{}
	for host, w := range wishes {
		one := &Subdomain{Host: host, Domain: w.domain.Name, LeadsTo: w.to, Inherits: !w.own, Asked: w.manual, Entrypoints: w.entrypoints, Previews: w.previews}
		byHost[host] = one
	}
	for _, rec := range records {
		if rec.Type == dns.TXT {
			continue
		}
		one := byHost[hostOf(rec)]
		if one == nil {
			one = &Subdomain{Host: hostOf(rec), Domain: rec.Domain, Removing: true}
			byHost[one.Host] = one
		}
		if rec.Record.ID != "" {
			one.Records = append(one.Records, rec.Record)
		}
	}
	out := make([]Subdomain, 0, len(byHost))
	for host, one := range byHost {
		known := s.registrar.known(host)
		one.State, one.Problem, one.Since = known.state, known.problem, known.since
		if known.state == SubdomainForeign || known.state == SubdomainChanged {
			one.Records = known.found
		}
		out = append(out, *one)
	}
	slices.SortFunc(out, func(a, b Subdomain) int { return cmp.Or(cmp.Compare(a.Domain, b.Domain), cmp.Compare(a.Host, b.Host)) })
	return out, nil
}

func (s *Service) subdomain(ctx context.Context, host string) (Subdomain, error) {
	list, err := s.Subdomains(ctx)
	if err != nil {
		return Subdomain{}, err
	}
	i := slices.IndexFunc(list, func(d Subdomain) bool { return d.Host == host })
	if i < 0 {
		return Subdomain{}, instance.Errorf(instance.CodeNotFound, "VirtualFleet does not look after the subdomain %q", host)
	}
	return list[i], nil
}

func foreignError(host string, found []dns.Record) error {
	err := instance.Errorf(instance.CodeDomainInUse, "%s already leads to %s, and VirtualFleet did not make this record: delete it at the provider first, or choose another name",
		host, values(found))
	err.Details = map[string]string{"host": host, "addresses": values(found)}
	return err
}

func values(list []dns.Record) string {
	var out []string
	for _, r := range list {
		out = append(out, r.Value)
	}
	return strings.Join(out, ", ")
}

// SetSubdomain creates a subdomain, or changes where it leads. Without addresses,
// it leads where its domain does.
func (s *Service) SetSubdomain(ctx context.Context, host string, to []string) (Subdomain, error) {
	d, err := s.checkSubdomain(ctx, host, to)
	if err != nil {
		return Subdomain{}, err
	}
	s.domainLock.Lock()
	defer s.domainLock.Unlock()
	if err := s.store.PutSubdomain(ctx, d); err != nil {
		return Subdomain{}, err
	}
	s.publish(DomainEvent, "subdomain changed")
	s.registrar.await(ctx)
	return s.subdomain(ctx, d.Host)
}

// PlanSubdomain says what SetSubdomain would do.
func (s *Service) PlanSubdomain(ctx context.Context, host string, to []string) (Plan, error) {
	d, err := s.checkSubdomain(ctx, host, to)
	if err != nil {
		return Plan{}, err
	}
	where := strings.Join(d.LeadsTo, ", ")
	if where == "" {
		where = "the addresses set for the domain " + d.Domain
	}
	return Plan{Actions: []string{fmt.Sprintf("make %s lead to %s, with records at the provider of %s", d.Host, where, d.Domain)}}, nil
}

func (s *Service) checkSubdomain(ctx context.Context, host string, to []string) (store.Subdomain, error) {
	host, err := checkHost("subdomain", host)
	if err != nil {
		return store.Subdomain{}, err
	}
	out := store.Subdomain{Host: host}
	if out.LeadsTo, err = checkLeadsTo(to); err != nil {
		return out, err
	}
	domains, err := s.store.Domains(ctx)
	if err != nil {
		return out, err
	}
	d, ok := zoneOf(domains, host)
	if !ok {
		return out, invalid("VirtualFleet does not manage the domain of %s", host)
	}
	out.Domain = d.Name
	if _, err := s.subdomain(ctx, host); err == nil {
		return out, nil // it is already ours
	}
	found, err := s.registrar.foreign(ctx, d, host)
	if err != nil {
		return out, err
	}
	if len(found) > 0 {
		return out, foreignError(host, found)
	}
	return out, nil
}

func (s *Service) checkDeleteSubdomain(ctx context.Context, host string) (Subdomain, error) {
	d, err := s.subdomain(ctx, strings.ToLower(host))
	if err != nil {
		return d, err
	}
	if !d.Asked && len(d.Entrypoints) > 0 {
		return d, instance.Errorf(instance.CodeInUse, "%s is there for the entrypoint %s, and goes away with it", d.Host, strings.Join(d.Entrypoints, ", "))
	}
	return d, nil
}

// PlanDeleteSubdomain says what DeleteSubdomain would do.
func (s *Service) PlanDeleteSubdomain(ctx context.Context, host string) (Plan, error) {
	d, err := s.checkDeleteSubdomain(ctx, host)
	switch {
	case err != nil:
		return Plan{}, err
	case len(d.Entrypoints) > 0:
		return Plan{Actions: []string{fmt.Sprintf("make %s lead where its domain does, for the entrypoint %s, which still needs it", d.Host, strings.Join(d.Entrypoints, ", "))}}, nil
	case d.State == SubdomainForeign:
		return Plan{Actions: []string{"stop looking at " + d.Host + ", whose records stay: VirtualFleet did not make them"}}, nil
	default:
		return Plan{Actions: []string{"delete the records of " + d.Host + " at the provider"}}, nil
	}
}

// DeleteSubdomain removes a subdomain that someone asked for. An entrypoint may
// still need it: it then leads where its domain does.
func (s *Service) DeleteSubdomain(ctx context.Context, host string) error {
	s.domainLock.Lock()
	defer s.domainLock.Unlock()
	d, err := s.checkDeleteSubdomain(ctx, host)
	if err != nil {
		return err
	}
	if err := s.store.DeleteSubdomain(ctx, d.Host); err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	s.registrar.force(d.Host) // a removal that failed is tried again
	s.publish(DomainEvent, "subdomain deleted")
	s.registrar.await(ctx)
	return nil
}

// RepairSubdomain puts back the records that were changed at the provider, or
// tries again what failed.
func (s *Service) RepairSubdomain(ctx context.Context, host string) (Subdomain, error) {
	d, err := s.subdomain(ctx, strings.ToLower(host))
	if err != nil {
		return d, err
	}
	s.registrar.force(d.Host)
	s.registrar.await(ctx)
	return s.subdomain(ctx, d.Host)
}

// chooseDNS decides whether an entrypoint needs a subdomain. Unless the user
// said it, it does when VirtualFleet manages its domain and nothing is there yet.
func (s *Service) chooseDNS(ctx context.Context, d *draft, before store.EntrypointSpec, asked *bool) error {
	spec := &d.Spec
	if asked != nil && !*asked || spec.Host == "" && asked == nil {
		spec.DNS = false
		return nil
	}
	domains, err := s.store.Domains(ctx)
	if err != nil {
		return err
	}
	domain, managed := zoneOf(domains, spec.Host)
	switch {
	case !managed && asked != nil:
		return invalid("VirtualFleet does not manage the domain of %q: it cannot make a subdomain", spec.Host)
	case !managed:
		spec.DNS = false
		return nil
	case before.Host == spec.Host && (asked == nil || before.DNS):
		return nil // as it was
	}
	found, err := s.registrar.foreign(ctx, domain, spec.Host)
	if asked != nil && len(found) > 0 {
		return foreignError(spec.Host, found)
	}
	spec.DNS = err != nil || len(found) == 0
	return nil //nolint:nilerr // a provider that does not answer now will do it later
}
