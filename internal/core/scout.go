package core

import (
	"context"
	"log/slog"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/dns"
	"github.com/DIGYSKY/virtualfleet/internal/host"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

const (
	reachEvery   = 10 * time.Minute // between two looks at a domain that leads here
	unreachEvery = time.Minute      // at another one: someone may be setting their router
	nowhereEvery = 10 * time.Second // at one without an address: it was just asked for
	visitLasts   = 24 * time.Hour   // how long a visit proves that the port is open
	scouts       = 8                // looks at the same time
)

// ReachState says whether the Internet reaches an entrypoint by its domain.
type ReachState string

// What the node knows of it.
const (
	ReachConfirmed   ReachState = "confirmed"
	ReachUnconfirmed ReachState = "unconfirmed" // some routers do not let the node check
	ReachElsewhere   ReachState = "elsewhere"
	ReachNowhere     ReachState = "nowhere"
)

// Reach is how the Internet gets to an entrypoint.
type Reach struct {
	State     ReachState
	Addresses []string // where the domain leads
	Found     host.Finding
	ForwardTo string   // the private address where a router must send the ports
	Ports     []uint16 // that must be open
	VisitedAt time.Time
	CheckedAt time.Time
}

// scout looks at the entrypoints as their visitors do, by their domain.
type scout struct {
	service *Service
	log     *slog.Logger
	early   chan struct{}

	mu    sync.Mutex
	known map[string]sight // by ID of the entrypoint
}

// sight is what the scout saw of an entrypoint.
type sight struct {
	host      string
	port      uint16
	at        time.Time
	reach     host.Reach
	elsewhere bool
}

func newScout(s *Service, log *slog.Logger) *scout {
	return &scout{service: s, log: log, early: make(chan struct{}, 1), known: map[string]sight{}}
}

func (c *scout) wake() { signal(c.early) }

func (c *scout) run(ctx context.Context) {
	for {
		c.round(ctx)
		select {
		case <-ctx.Done():
			return
		case <-c.early:
		case <-time.After(c.pause()):
		}
	}
}

// pause is how long to wait before the next round.
func (c *scout) pause() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, s := range c.known {
		if len(s.reach.Addresses) == 0 {
			return nowhereEvery
		}
	}
	return unreachEvery
}

// facing says whether the Internet matters to an entrypoint. One that only lets
// the instances of some groups in refuses it on purpose.
func facing(s store.EntrypointSpec) bool {
	address, err := netip.ParseAddr(s.Address)
	return len(s.From) == 0 && strings.Contains(s.Host, ".") && s.Protocol.Web() && (err != nil || !address.IsLoopback())
}

func (c *scout) round(ctx context.Context) {
	list, err := c.service.store.Entrypoints(ctx)
	if err != nil {
		return
	}
	pairs, err := c.service.store.Certificates(ctx)
	if err != nil {
		return
	}
	if f, err := c.service.front(ctx); err == nil && f != nil && f.Open {
		list = append(list, f.entry)
		if f.keys != nil {
			pairs[interfaceID] = f.keys.KeyPair
		}
	}
	list = slices.DeleteFunc(list, func(e store.Entrypoint) bool { return !facing(e.Spec) })
	c.mu.Lock()
	for id := range c.known {
		if !slices.ContainsFunc(list, func(e store.Entrypoint) bool { return e.ID == id }) {
			delete(c.known, id)
		}
	}
	c.mu.Unlock()
	var wg sync.WaitGroup
	room := make(chan struct{}, scouts)
	for _, e := range list {
		if !c.due(e) {
			continue
		}
		room <- struct{}{}
		wg.Go(func() {
			defer func() { <-room }()
			c.see(ctx, e, pairs[e.ID].Chain)
		})
	}
	wg.Wait()
}

func (c *scout) due(e store.Entrypoint) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.known[e.ID]
	if !ok || s.host != e.Spec.Host || s.port != e.Spec.Port {
		return true
	}
	every := unreachEvery
	switch {
	case len(s.reach.Addresses) == 0:
		every = nowhereEvery
	case s.reach.Found == host.FoundSelf:
		every = reachEvery
	}
	return time.Since(s.at) >= every-time.Second
}

func (c *scout) see(ctx context.Context, e store.Entrypoint, chain []byte) {
	if e.Spec.Protocol != traffic.HTTPS {
		chain = nil
	}
	seen, err := c.service.agent.Reach(ctx, e.Spec.Host, e.Spec.Port, chain)
	if err != nil { // what was known may still be right
		if ctx.Err() == nil {
			c.log.Warn("cannot look at a domain as its visitors do", "entrypoint", e.Name, "domain", e.Spec.Host, "error", err)
		}
		return
	}
	s := sight{host: e.Spec.Host, port: e.Spec.Port, at: time.Now().UTC(), reach: seen}
	if len(seen.Public) > 0 && !seen.Own && seen.Found != host.FoundSelf {
		s.elsewhere = c.elsewhere(ctx, seen.Public)
	}
	c.mu.Lock()
	before := c.known[e.ID]
	c.known[e.ID] = s
	c.mu.Unlock()
	if before.reach.Found != s.reach.Found || before.elsewhere != s.elsewhere || !slices.Equal(before.reach.Addresses, s.reach.Addresses) {
		event := Event{Time: s.at, Kind: EntrypointEvent, Action: "reach", Entrypoint: e.Name}
		if e.ID == interfaceID {
			event.Kind, event.Entrypoint = SettingsEvent, ""
		}
		c.service.hub.publish(event)
	}
}

// elsewhere says whether none of these addresses is the one of the node on the
// Internet. When that one is not known, nothing says so.
func (c *scout) elsewhere(ctx context.Context, public []string) bool {
	word := NodeIPv4
	if typeOf(public[0]) == dns.AAAA {
		word = NodeIPv6
	}
	mine := c.service.registrar.addresses(ctx, []string{word})
	return !slices.ContainsFunc(mine, func(a string) bool { return strings.HasPrefix(a, unknownAddress) || slices.Contains(public, a) })
}

// reach says what is known of an entrypoint, with its last visits.
func (c *scout) reach(e store.Entrypoint, m measured) *Reach {
	c.mu.Lock()
	s, ok := c.known[e.ID]
	c.mu.Unlock()
	if !ok || !facing(e.Spec) || s.host != e.Spec.Host || s.port != e.Spec.Port || len(s.reach.Addresses) > 0 && len(s.reach.Public) == 0 {
		return nil
	}
	out := &Reach{Addresses: s.reach.Addresses, Found: s.reach.Found, CheckedAt: s.at, Ports: []uint16{e.Spec.Port}}
	if e.Spec.Redirect {
		out.Ports = append(out.Ports, c.service.router.webPort)
	}
	v4 := len(s.reach.Public) > 0 && typeOf(s.reach.Public[0]) == dns.A
	if out.VisitedAt = m.visited6; v4 {
		out.VisitedAt = m.visited4
	}
	switch {
	// What the node saw may date from before the records that it has just made.
	case (len(s.reach.Addresses) == 0 || s.elsewhere) && c.service.registrar.publishing(e.Spec.Host):
		return nil
	case len(s.reach.Addresses) == 0:
		out.State = ReachNowhere
	case s.reach.Found == host.FoundSelf:
		out.State = ReachConfirmed
	case s.elsewhere: // a visit does not say by which domain it came
		out.State = ReachElsewhere
	case time.Since(out.VisitedAt) < visitLasts:
		out.State = ReachConfirmed
	default:
		if out.State = ReachUnconfirmed; v4 && !s.reach.Own {
			out.ForwardTo = s.reach.Local
			if address, err := netip.ParseAddr(e.Spec.Address); err == nil && address.Is4() {
				out.ForwardTo = e.Spec.Address
			}
		}
	}
	return out
}
