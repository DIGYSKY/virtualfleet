package core

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/dns"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	addressEvery = 5 * time.Minute // between two looks at the address of the node
	verifyEvery  = time.Hour       // between two looks at a subdomain that is fine
	firstDNSWait = time.Minute
	maxDNSWait   = time.Hour
	lostAfter    = time.Hour // before an address that the node lost leaves the DNS
	dnsTimeout   = 2 * time.Minute
	settleWait   = 10 * time.Second
	// A provider publishes a record a moment after it takes it, and a resolver
	// remembers for a while what a name was before.
	publishWait = addressTTL * time.Second

	addressTTL = 300 // seconds
	proofTTL   = 60
	proofName  = "_acme-challenge"
)

// The words that stand for the addresses of the node on the Internet.
const (
	NodeIPv4 = "ipv4"
	NodeIPv6 = "ipv6"
)

// SubdomainState says whether a subdomain leads where it should.
type SubdomainState string

// The states of a subdomain.
const (
	SubdomainPending SubdomainState = "pending"
	SubdomainOnline  SubdomainState = "online"
	SubdomainFailed  SubdomainState = "failed"
	SubdomainChanged SubdomainState = "changed" // at the provider, without VirtualFleet
	SubdomainForeign SubdomainState = "foreign" // VirtualFleet did not make its records
)

// registrar keeps the records of the subdomains as the state describes them. It
// only touches those that it made (ADR-0033).
type registrar struct {
	service  *Service
	log      *slog.Logger
	early    chan struct{}
	provider func(dns.Account) dns.Provider
	resolver dns.Resolver

	lock    sync.Mutex // one change of the records at a time
	proving map[int64]bool
	node    map[dns.Type]*nodeAddress

	mu       sync.Mutex
	clients  map[string]dnsClient // by ID of the access
	hosts    map[string]*hostState
	forced   map[string]bool // hosts to put back as they were
	started  int             // rounds
	finished int
	ended    chan struct{} // closed at the end of each round
}

type dnsClient struct {
	dns.Provider
	changed time.Time
}

// nodeAddress is an address of the node on the Internet.
type nodeAddress struct {
	value  string // the last one that was known
	known  bool   // else, the records stay as they are
	looked time.Time
	lost   time.Time // since when there is none
	err    error
}

// hostState is what is known of a subdomain since the start.
type hostState struct {
	state    SubdomainState
	problem  string
	found    []dns.Record // that are not ours, or no longer
	want     string       // what it was judged against
	checked  time.Time
	made     time.Time // since when it has been online as it is wanted
	since    time.Time // when it went wrong
	failures int
	next     time.Time // when to try again
}

// wish is a subdomain that must exist.
type wish struct {
	host        string
	domain      store.Domain
	to          []string
	manual      bool
	own         bool // it does not lead where the domain does
	entrypoints []string
	previews    []string // the apps that show their pull requests there
}

func newRegistrar(s *Service, log *slog.Logger) *registrar {
	return &registrar{
		service: s, log: log, early: make(chan struct{}, 1), provider: dns.New, proving: map[int64]bool{},
		node: map[dns.Type]*nodeAddress{dns.A: {}, dns.AAAA: {}}, clients: map[string]dnsClient{}, hosts: map[string]*hostState{},
		forced: map[string]bool{}, ended: make(chan struct{}),
	}
}

func (r *registrar) wake() { signal(r.early) }

func (r *registrar) run(ctx context.Context) {
	for {
		wait := r.round(ctx)
		select {
		case <-ctx.Done():
			return
		case <-r.early:
		case <-time.After(wait):
		}
	}
}

// zoneOf returns the domain that a host belongs to, the most precise one.
func zoneOf(domains []store.Domain, host string) (store.Domain, bool) {
	var out store.Domain
	for _, d := range domains {
		if _, inside := dns.Split(host, d.Name); inside && len(d.Name) > len(out.Name) {
			out = d
		}
	}
	return out, out.Name != ""
}

// wishes returns the subdomains that must exist, by host.
func (r *registrar) wishes(ctx context.Context) (map[string]*wish, error) {
	domains, err := r.service.store.Domains(ctx)
	if err != nil || len(domains) == 0 {
		return nil, err
	}
	asked, err := r.service.store.Subdomains(ctx)
	if err != nil {
		return nil, err
	}
	entries, err := r.service.listeners(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]*wish{}
	add := func(host string) *wish {
		if w := out[host]; w != nil {
			return w
		}
		d, ok := zoneOf(domains, host)
		if !ok {
			return nil
		}
		w := &wish{host: host, domain: d, to: d.LeadsTo}
		out[host] = w
		return w
	}
	for _, d := range asked {
		if w := add(d.Host); w != nil {
			w.manual = true
			if len(d.LeadsTo) > 0 {
				w.to, w.own = d.LeadsTo, true
			}
		}
	}
	apps, err := r.service.store.Apps(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range apps {
		if p := a.Config.Previews; p != nil && p.On {
			if w := add("*." + p.Domain); w != nil {
				w.previews = append(w.previews, a.Name)
			}
		}
	}
	for _, e := range entries {
		if e.Spec.DNS || e.ID == interfaceID {
			if w := add(e.Spec.Host); w != nil {
				w.entrypoints = append(w.entrypoints, e.Name)
				if e.ID == interfaceID && !w.own {
					if near := r.nearby(ctx); near != "" {
						w.to, w.own = []string{near}, true
					}
				}
			}
		}
	}
	return out, nil
}

// nearby is where the domain of the interface leads while only the local network
// may use it: a router seldom sends its own network back in by the public address.
func (r *registrar) nearby(ctx context.Context) string {
	if face, err := r.service.front(ctx); err != nil || face == nil || face.Open {
		return ""
	}
	return r.service.agent.LocalAddress(ctx)
}

func hostOf(rec store.DNSRecord) string { return dns.Join(rec.Name, rec.Domain) }

// round makes the records what they must be. It returns when to look again.
func (r *registrar) round(ctx context.Context) time.Duration {
	r.lock.Lock()
	defer r.lock.Unlock()
	r.mu.Lock()
	r.started++
	r.mu.Unlock()
	wait, err := r.work(ctx)
	if err != nil && ctx.Err() == nil {
		r.log.Error("cannot look after the subdomains", "error", err)
	}
	r.mu.Lock()
	r.finished = r.started
	close(r.ended)
	r.ended = make(chan struct{})
	r.mu.Unlock()
	return max(wait, time.Second)
}

// await gives a change the time to be carried out, but not more: the state then
// says that it is on its way.
func (r *registrar) await(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, settleWait)
	defer cancel()
	r.mu.Lock()
	next := r.started + 1
	r.mu.Unlock()
	r.wake()
	for {
		r.mu.Lock()
		done, ended := r.finished >= next, r.ended
		r.mu.Unlock()
		if done {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-ended:
		}
	}
}

// force asks to put back what was changed at the provider, or to try again now.
func (r *registrar) force(host string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.forced[host] = true
}

func (r *registrar) isForced(host string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	forced := r.forced[host]
	delete(r.forced, host)
	return forced
}

func (r *registrar) work(ctx context.Context) (time.Duration, error) {
	if r.service.Updating(ctx) { // after a return, a record made now would look like one of someone else
		return installCheck, nil
	}
	wait := addressEvery
	wishes, err := r.wishes(ctx)
	if err != nil {
		return wait, err
	}
	records, err := r.service.store.DNSRecords(ctx)
	if err != nil {
		return wait, err
	}
	domains, err := r.service.store.Domains(ctx)
	if err != nil {
		return wait, err
	}
	for _, d := range domains { // even without a subdomain, one wants to know where it leads
		r.addresses(ctx, d.LeadsTo)
	}
	byHost := map[string][]store.DNSRecord{}
	for _, rec := range records {
		if rec.Type != dns.TXT {
			byHost[hostOf(rec)] = append(byHost[hostOf(rec)], rec)
		} else if !r.proving[rec.ID] { // the server stopped before the end
			byHost[hostOf(rec)] = append(byHost[hostOf(rec)], rec)
		}
	}
	hosts := map[string]bool{}
	for host := range wishes {
		hosts[host] = true
	}
	for host := range byHost {
		hosts[host] = true
	}
	r.forgetOthers(hosts)
	for host := range hosts {
		if ctx.Err() != nil {
			return wait, ctx.Err()
		}
		w := wishes[host]
		want := ""
		if w != nil {
			want = strings.Join(r.addresses(ctx, w.to), " ")
		}
		force := r.isForced(host)
		if left, due := r.due(host, want); !due && !force {
			wait = min(wait, left)
			continue
		}
		wait = min(wait, r.attempt(ctx, host, want, w, byHost[host], force))
	}
	return wait, nil
}

// attempt changes one host, and remembers how it went.
func (r *registrar) attempt(ctx context.Context, host, want string, w *wish, mine []store.DNSRecord, force bool) time.Duration {
	short, cancel := context.WithTimeout(ctx, dnsTimeout)
	defer cancel()
	var state SubdomainState
	var found []dns.Record
	var err error
	if w == nil {
		err = r.clear(short, mine)
	} else {
		state, found, err = r.apply(short, w, mine, force)
	}
	if ctx.Err() != nil {
		return addressEvery
	}
	r.mu.Lock()
	h := r.hosts[host]
	if h == nil {
		h = &hostState{}
	}
	before := *h
	h.want, h.checked, h.found, h.state, h.problem = want, time.Now(), found, state, ""
	if state == SubdomainOnline && (before.state != state || before.want != want) {
		h.made = h.checked
	}
	wait := verifyEvery
	if err != nil {
		wait = min(firstDNSWait<<min(h.failures, 10), maxDNSWait)
		h.state, h.problem = SubdomainFailed, err.Error()
		h.failures++
		h.next = time.Now().Add(wait)
	} else {
		h.failures, h.next = 0, time.Time{}
	}
	if h.state != before.state {
		if h.since = (time.Time{}); h.state == SubdomainFailed || h.state == SubdomainChanged {
			h.since = h.checked.UTC().Truncate(time.Millisecond)
		}
	}
	if r.hosts[host] = h; w == nil && err == nil {
		delete(r.hosts, host)
	}
	changed := before.state != h.state || before.problem != h.problem || before.want != h.want || w == nil && err == nil
	now := cmp.Or(h.state, "removed")
	r.mu.Unlock()
	if err != nil {
		r.log.Warn("cannot change a subdomain", "host", host, "error", err)
	}
	if changed {
		r.service.hub.publish(Event{Time: time.Now().UTC(), Kind: DomainEvent, Action: "subdomain " + string(now)})
		r.service.monitor.wake()
	}
	return wait
}

// due says whether a host must be looked at now, or else how long to wait.
func (r *registrar) due(host, want string) (time.Duration, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	h := r.hosts[host]
	if h == nil || h.want != want {
		return 0, true
	}
	next := h.next
	if next.IsZero() {
		next = h.checked.Add(verifyEvery)
	}
	left := time.Until(next)
	return left, left <= 0
}

func (r *registrar) forgetOthers(hosts map[string]bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for host := range r.hosts {
		if !hosts[host] {
			delete(r.hosts, host)
		}
	}
}

// known returns what is known of a host.
func (r *registrar) known(host string) hostState {
	r.mu.Lock()
	defer r.mu.Unlock()
	if h := r.hosts[host]; h != nil {
		return *h
	}
	return hostState{state: SubdomainPending}
}

// publishing says whether the records of a host were just made: the Internet may
// not have them yet.
func (r *registrar) publishing(host string) bool {
	h := r.known(host)
	return h.state == SubdomainOnline && time.Since(h.made) < publishWait
}

// addresses replaces the words with the addresses of the node. A family that is
// not known now has a star.
func (r *registrar) addresses(ctx context.Context, to []string) []string {
	for _, one := range to {
		if t, word := nodeWords[one]; word {
			r.look(ctx, t)
		}
	}
	out, _ := r.now(to)
	return out
}

var nodeWords = map[string]dns.Type{NodeIPv4: dns.A, NodeIPv6: dns.AAAA}

const unknownAddress = "*"

// now does the same without looking. problem says why an address is not known.
func (r *registrar) now(to []string) (out []string, problem string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, one := range to {
		t, word := nodeWords[one]
		if !word {
			out = append(out, one)
			continue
		}
		a := r.node[t]
		switch {
		case !a.known:
			out = append(out, unknownAddress+string(t))
		case a.value != "":
			out = append(out, a.value)
		}
		if a.err != nil {
			problem = a.err.Error()
		}
	}
	slices.Sort(out)
	return slices.Compact(out), problem
}

// look finds an address of the node on the Internet, if the last look is old.
func (r *registrar) look(ctx context.Context, t dns.Type) {
	r.mu.Lock()
	a := r.node[t]
	recent := !a.looked.IsZero() && time.Since(a.looked) < addressEvery-time.Second
	r.mu.Unlock()
	if recent {
		return
	}
	value, err := r.service.agent.PublicAddress(ctx, t == dns.AAAA)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		r.log.Warn("cannot find the address of the node on the Internet", "type", t, "error", err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	a.looked, a.err = time.Now(), err
	switch {
	case err != nil: // the last one may still be right
	case value != "":
		if a.known && a.value != value {
			r.log.Info("the node has another address on the Internet", "address", value)
		}
		a.value, a.known, a.lost = value, true, time.Time{}
	case a.lost.IsZero(): // the network may only be starting
		a.lost = time.Now()
	case time.Since(a.lost) > lostAfter:
		a.value, a.known = "", true
	}
}

// again forgets the failures: they may be over.
func (r *registrar) again() {
	r.mu.Lock()
	for host, h := range r.hosts {
		if h.failures > 0 {
			r.forced[host] = true
		}
	}
	r.mu.Unlock()
	r.wake()
}

func typeOf(address string) dns.Type {
	if strings.Contains(address, ":") {
		return dns.AAAA
	}
	return dns.A
}

func (r *registrar) client(ctx context.Context, domain string) (dns.Provider, error) {
	domains, err := r.service.store.Domains(ctx)
	if err != nil {
		return nil, err
	}
	accesses, err := r.service.store.DNSAccesses(ctx)
	if err != nil {
		return nil, err
	}
	for _, d := range domains {
		for _, a := range accesses {
			if d.Name == domain && d.AccessID == a.ID {
				return r.clientOf(a), nil
			}
		}
	}
	return nil, instance.Errorf(instance.CodeNotFound, "VirtualFleet does not manage the domain %q", domain)
}

func (r *registrar) clientOf(a store.DNSAccess) dns.Provider {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.clients[a.ID]
	if !ok || !c.changed.Equal(a.ChangedAt) {
		c = dnsClient{r.provider(a.Account), a.ChangedAt}
		r.clients[a.ID] = c
	}
	return c.Provider
}

// recall finds the ID of a record that the provider may have made before the
// server stopped. It forgets it when it was not made.
func (r *registrar) recall(ctx context.Context, p dns.Provider, rec store.DNSRecord) (store.DNSRecord, bool, error) {
	if rec.Record.ID != "" {
		return rec, true, nil
	}
	found, err := p.Find(ctx, rec.Domain, rec.Name, rec.Type)
	if err != nil {
		return rec, false, err
	}
	for _, f := range found {
		if f.Same(rec.Record) {
			rec.Record.ID = f.ID
			rec, err = r.service.store.PutDNSRecord(ctx, rec)
			return rec, true, err
		}
	}
	return rec, false, r.service.store.DeleteDNSRecord(ctx, rec.ID)
}

// clear removes the records that VirtualFleet made for a host. One that someone changed
// since stays: it is no longer ours.
func (r *registrar) clear(ctx context.Context, mine []store.DNSRecord) error {
	for _, rec := range mine {
		p, err := r.client(ctx, rec.Domain)
		if err != nil {
			return err
		}
		if err := r.remove(ctx, p, rec); err != nil {
			return err
		}
	}
	return nil
}

func (r *registrar) remove(ctx context.Context, p dns.Provider, rec store.DNSRecord) error {
	rec, made, err := r.recall(ctx, p, rec)
	if err != nil || !made {
		return err
	}
	now, err := p.Get(ctx, rec.Domain, rec.Record.ID)
	if errors.Is(err, dns.ErrNoRecord) {
		var others []dns.Record
		if others, err = r.renamed(ctx, p, rec, nil); err == nil {
			err = dns.ErrNoRecord
		}
		if at := slices.IndexFunc(others, rec.Same); at >= 0 {
			now, rec.Record.ID, err = others[at], others[at].ID, nil
		}
	}
	switch {
	case err != nil && !errors.Is(err, dns.ErrNoRecord):
		return err
	case err == nil && !now.Same(rec.Record):
		r.log.Warn("a record was changed without VirtualFleet, which leaves it", "host", hostOf(rec), "type", rec.Type, "value", now.Value)
	default: // even when it is gone, to put it offline
		if err := p.Delete(ctx, rec.Domain, rec.Record.ID); err != nil {
			return err
		}
	}
	return r.service.store.DeleteDNSRecord(ctx, rec.ID)
}

// apply makes a host lead where it must. force puts back what was changed at the
// provider.
func (r *registrar) apply(ctx context.Context, w *wish, mine []store.DNSRecord, force bool) (SubdomainState, []dns.Record, error) {
	p, err := r.client(ctx, w.domain.Name)
	if err != nil {
		return "", nil, err
	}
	want, keep := map[string]bool{}, map[dns.Type]bool{}
	for _, address := range r.addresses(ctx, w.to) {
		if t, unknown := strings.CutPrefix(address, unknownAddress); unknown {
			keep[dns.Type(t)] = true
		} else {
			want[address] = true
		}
	}
	mine, err = r.mine(ctx, p, mine)
	if err != nil {
		return "", nil, err
	}
	name, _ := dns.Split(w.host, w.domain.Name)
	if len(mine) == 0 {
		found, err := p.Find(ctx, w.domain.Name, name, dns.A, dns.AAAA, dns.CNAME)
		if err != nil {
			return "", nil, err
		}
		if len(found) > 0 {
			return SubdomainForeign, found, nil
		}
	}
	mine, found, err := r.verify(ctx, p, mine, want, force)
	if err != nil {
		return "", nil, err
	}
	if found != nil {
		return SubdomainChanged, found, nil
	}
	if len(want) == 0 && !slices.ContainsFunc(mine, func(rec store.DNSRecord) bool { return keep[rec.Type] }) {
		return "", nil, instance.Errorf(instance.CodeUnavailable, "cannot find the address of the node on the Internet: give the one to use")
	}
	var spare []store.DNSRecord
	for _, rec := range mine {
		if want[rec.Value] {
			delete(want, rec.Value)
		} else if !keep[rec.Type] {
			spare = append(spare, rec)
		}
	}
	if len(want)+len(spare) == 0 && len(mine) > 0 && r.known(w.host).failures > 0 {
		// The provider has these records, but may not have put them online.
		return SubdomainOnline, nil, r.replace(ctx, p, mine[0], mine[0].Record)
	}
	for address := range want {
		one := dns.Record{Name: name, Type: typeOf(address), Value: address, TTL: addressTTL}
		at := slices.IndexFunc(spare, func(rec store.DNSRecord) bool { return rec.Type == one.Type })
		if at < 0 {
			if _, err := r.make(ctx, p, w.domain.Name, one); err != nil {
				return "", nil, err
			}
			continue
		}
		rec := spare[at]
		spare = slices.Delete(spare, at, at+1)
		if err := r.replace(ctx, p, rec, one); err != nil {
			return "", nil, err
		}
	}
	for _, rec := range spare {
		if err := r.remove(ctx, p, rec); err != nil {
			return "", nil, err
		}
	}
	return SubdomainOnline, nil, nil
}

// mine finishes what a stop of the server interrupted.
func (r *registrar) mine(ctx context.Context, p dns.Provider, list []store.DNSRecord) ([]store.DNSRecord, error) {
	var out []store.DNSRecord
	for _, rec := range list {
		rec, made, err := r.recall(ctx, p, rec)
		if err != nil {
			return nil, err
		}
		if made {
			out = append(out, rec)
		}
	}
	return out, nil
}

// verify looks for what was changed at the provider. It returns what is there
// now, or puts ours back.
func (r *registrar) verify(ctx context.Context, p dns.Provider, list []store.DNSRecord, want map[string]bool, force bool) (mine []store.DNSRecord, now []dns.Record, err error) {
	changed := false
	now = []dns.Record{}
	var taken []string // the IDs of ours
	for _, rec := range list {
		taken = append(taken, rec.Record.ID)
	}
	for _, rec := range list {
		current, err := p.Get(ctx, rec.Domain, rec.Record.ID)
		if errors.Is(err, dns.ErrNoRecord) {
			var others []dns.Record
			if others, err = r.renamed(ctx, p, rec, taken); err == nil {
				err = dns.ErrNoRecord
			}
			if len(others) > 0 {
				current, err = others[max(0, slices.IndexFunc(others, rec.Same))], nil
				rec.Record.ID = current.ID
				if current.Same(rec.Record) {
					if rec, err = r.service.store.PutDNSRecord(ctx, rec); err != nil {
						return nil, nil, err
					}
				}
			}
		}
		taken = append(taken, rec.Record.ID)
		switch {
		case errors.Is(err, dns.ErrNoRecord):
			changed = true
			if force {
				if err := r.service.store.DeleteDNSRecord(ctx, rec.ID); err != nil {
					return nil, nil, err
				}
				continue // it will be made again
			}
		case err != nil:
			return nil, nil, err
		case !current.Same(rec.Record) && current.Type == rec.Type && want[current.Value]: // the answer to a change was lost
			if rec, err = r.replaced(ctx, p, rec, current); err != nil {
				return nil, nil, err
			}
		case !current.Same(rec.Record):
			changed = true
			now = append(now, current)
			if force {
				if rec, err = r.replaced(ctx, p, rec, rec.Record); err != nil {
					return nil, nil, err
				}
			}
		default:
			now = append(now, current)
		}
		mine = append(mine, rec)
	}
	if changed && !force {
		return mine, now, nil
	}
	return mine, nil, nil
}

// renamed lists what may be a record that is gone, at a provider where a change
// gives it another ID: those of the same name and type that are not ours.
func (r *registrar) renamed(ctx context.Context, p dns.Provider, rec store.DNSRecord, ours []string) ([]dns.Record, error) {
	if _, ok := p.(dns.Renaming); !ok {
		return nil, nil
	}
	found, err := p.Find(ctx, rec.Domain, rec.Name, rec.Type)
	return slices.DeleteFunc(found, func(f dns.Record) bool { return slices.Contains(ours, f.ID) }), err
}

// make creates a record. It is written first, so that one that was made is never
// lost.
func (r *registrar) make(ctx context.Context, p dns.Provider, domain string, one dns.Record) (store.DNSRecord, error) {
	rec, err := r.service.store.PutDNSRecord(ctx, store.DNSRecord{Domain: domain, Record: one})
	if err != nil {
		return rec, err
	}
	made, err := p.Create(ctx, domain, one)
	if made.ID != "" {
		rec.Record.ID = made.ID
		saved, failed := r.service.store.PutDNSRecord(context.WithoutCancel(ctx), rec)
		return saved, errors.Join(err, failed)
	}
	return rec, err // it stays, in case the answer was lost
}

// replace gives another value to a record.
func (r *registrar) replace(ctx context.Context, p dns.Provider, rec store.DNSRecord, one dns.Record) error {
	_, err := r.replaced(ctx, p, rec, one)
	return err
}

// replaced does the same, and returns the record as it is now.
func (r *registrar) replaced(ctx context.Context, p dns.Provider, rec store.DNSRecord, one dns.Record) (store.DNSRecord, error) {
	one.ID, one.TTL = rec.Record.ID, addressTTL
	now, err := p.Update(ctx, rec.Domain, one)
	if err != nil {
		return rec, err
	}
	rec.Record = now
	return r.service.store.PutDNSRecord(context.WithoutCancel(ctx), rec)
}

// prove publishes a proof that a host is ours, and waits until it is online. undo
// removes it.
func (r *registrar) prove(ctx context.Context, domain, host, text string) (undo func(), err error) {
	p, err := r.client(ctx, domain)
	if err != nil {
		return nil, err
	}
	name, _ := dns.Split(proofName+"."+host, domain)
	rec, err := r.makeProof(ctx, p, domain, dns.Record{Name: name, Type: dns.TXT, Value: text, TTL: proofTTL})
	undo = func() {
		r.lock.Lock()
		defer r.lock.Unlock()
		delete(r.proving, rec.ID)
		short, cancel := context.WithTimeout(context.WithoutCancel(ctx), dnsTimeout)
		defer cancel()
		if err := r.remove(short, p, rec); err != nil { // the next round tries again
			r.log.Warn("cannot remove the proof of a certificate", "host", host, "error", err)
		}
	}
	if err != nil {
		if rec.ID != 0 {
			undo()
		}
		return nil, err
	}
	if err := r.resolver.WaitText(ctx, domain, proofName+"."+host, text); err != nil {
		undo()
		return nil, err
	}
	return undo, nil
}

func (r *registrar) makeProof(ctx context.Context, p dns.Provider, domain string, one dns.Record) (store.DNSRecord, error) {
	r.lock.Lock()
	defer r.lock.Unlock()
	rec, err := r.make(ctx, p, domain, one)
	if rec.ID != 0 {
		r.proving[rec.ID] = true
	}
	return rec, err
}

// provable says whether a proof can be published for a host, and in which domain.
// It must have its own record: under a star such as *.example.org, the proof
// would make the host disappear for a time (RFC 4592).
func (r *registrar) provable(ctx context.Context, host string) (string, bool) {
	domains, err := r.service.store.Domains(ctx)
	if err != nil {
		return "", false
	}
	d, ok := zoneOf(domains, host)
	if !ok {
		return "", false
	}
	r.await(ctx) // it may have just been asked for
	found, err := r.find(ctx, d, host)
	return d.Name, err != nil || len(found) > 0 // without an answer, the failure will say why
}

// find returns the records that make a host lead somewhere.
func (r *registrar) find(ctx context.Context, d store.Domain, host string) ([]dns.Record, error) {
	p, err := r.client(ctx, d.Name)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, settleWait)
	defer cancel()
	name, _ := dns.Split(host, d.Name)
	return p.Find(ctx, d.Name, name, dns.A, dns.AAAA, dns.CNAME)
}

// foreign returns the records of a host that VirtualFleet did not make.
func (r *registrar) foreign(ctx context.Context, d store.Domain, host string) ([]dns.Record, error) {
	found, err := r.find(ctx, d, host)
	if err != nil {
		return nil, err
	}
	mine, err := r.service.store.DNSRecords(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(found, func(f dns.Record) bool {
		return slices.ContainsFunc(mine, func(rec store.DNSRecord) bool {
			return rec.Domain == d.Name && (rec.Record.ID == f.ID || rec.Record.ID == "" && rec.Same(f))
		})
	}), nil
}
