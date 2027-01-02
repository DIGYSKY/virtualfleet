// Package proxy is the entrypoint of a node: it receives the traffic of HTTP, TCP
// and UDP clients and shares it between instances (ADR-0016, ADR-0053).
package proxy

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/crypto/acme"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/systemd"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

const (
	headerTimeout = 10 * time.Second
	idleTimeout   = 2 * time.Minute
	dialTimeout   = 5 * time.Second
	closeTimeout  = 30 * time.Second // for the requests in progress when an entrypoint goes away
	drainInterval = 50 * time.Millisecond
)

// Proxy serves the entrypoints of a node.
type Proxy struct {
	// Interface is what answers to the route of the web interface, set before
	// the first call to Set. It may be nil.
	Interface *Interface
	// Cross reaches a program inside an instance, set before the first call to Set.
	Cross func(ctx context.Context, in instance.Managed, address string) (net.Conn, error)

	// Kept holds the listeners from one run to the next, set before the first call to
	// Set. It may be nil.
	Kept *systemd.Store

	// Place says where an address is, set before the first call to Set. It may be nil.
	Place func(netip.Addr) traffic.Place

	log    *slog.Logger
	tries  *tries
	guests *guestbook
	crowd  crowd
	room   room

	mu     sync.Mutex
	set    bool // once
	ports  map[spot]*port
	routes map[string]*route
	closed bool
	ending sync.WaitGroup // the ports that finish their requests
}

// Interface is the web interface of VirtualFleet.
type Interface struct {
	Handler     http.Handler    // for the local network
	Open        http.Handler    // for everyone, once the route is open
	Certificate tls.Certificate // for want of another one
	Networks    []netip.Prefix  // the local ones, or none to recognize them
}

// New returns a proxy that listens to nothing yet.
func New(log *slog.Logger) *Proxy {
	return &Proxy{log: log, tries: newTries(), guests: newGuestbook(), room: room{places: map[netip.Prefix]int{}}, ports: map[spot]*port{}, routes: map[string]*route{}}
}

// route is an entrypoint being served.
type route struct {
	id      string
	pool    pool
	handler http.Handler // for HTTP
	cookie  string
	open    atomic.Bool // the web interface, to the Internet
	dial    func(ctx context.Context, in instance.Managed, address string) (net.Conn, error)
	watch   atomic.Pointer[watch] // nil when nobody counts its visitors
	guests  *guestbook
	limit   atomic.Pointer[limiter] // nil when each visitor may ask as much as they want
	notice  atomic.Pointer[string]  // what to say instead of serving the site, or nil

	// Protected by the lock of the proxy.
	spec      traffic.Route
	problem   string
	redirect  string // why it does not redirect
	keys      *tls.Certificate
	challenge *tls.Certificate
}

// port is a listener, which several entrypoints may share by domain.
type port struct {
	protocol traffic.Protocol
	listener *lobby        // nil in UDP
	desk     *desk         // nil but in UDP
	server   *http.Server  // nil in TCP and UDP
	served   chan struct{} // closed once no visitor is accepted any more
	hall     hall

	mu     sync.RWMutex
	routes map[string]*route // by domain
	guards map[string]guard  // the same, for those that not everybody may use
	gates  map[string]gate   // the same, for those that ask for a password
	relays map[string]guard  // the same, for those behind a relay
	tries  *tries
	// redirects are the domains sent to HTTPS, when no route has them.
	redirects map[string]traffic.Route
	keys      map[string]*tls.Certificate
	proofs    map[string]*tls.Certificate // answers to an authority
}

// guard lists the only clients of an entrypoint.
type guard []netip.Prefix

func (g guard) admits(client string) bool {
	from, err := netip.ParseAddrPort(client)
	if err != nil {
		return false
	}
	address := from.Addr().Unmap().WithZone("")
	return slices.ContainsFunc(g, func(p netip.Prefix) bool { return p.Contains(address) })
}

// route finds who answers to a client for a domain: an entrypoint, with what guards
// it, or a redirect to one. To a client that it is not for, an entrypoint does not
// exist.
func (p *port) route(host, client string) (r *route, at gate, redirect *traffic.Route) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	for _, name := range []string{host, ""} {
		if r := p.routes[name]; r != nil {
			if g, closed := p.guards[name]; closed && !g.admits(client) {
				return nil, gate{}, nil
			}
			return r, p.gates[name], nil
		}
		if to, ok := p.redirects[name]; ok {
			return nil, gate{}, &to
		}
	}
	return nil, gate{}, nil
}

// wish is what an address should serve.
type wish struct {
	protocol          traffic.Protocol
	routes, redirects []*route
}

func addressOf(host string, port uint16) string {
	return net.JoinHostPort(host, strconv.Itoa(int(port)))
}

// spot is where a port listens. TCP and UDP have their own.
type spot struct{ network, address string }

func spotOf(network, host string, port uint16) spot {
	return spot{network, addressOf(host, port)}
}

// addRedirects adds the redirects to what the addresses serve. They give way to
// the entrypoints.
func addRedirects(wanted map[spot]*wish, routes []*route) {
	// The usual port of HTTPS comes first when a domain has several.
	slices.SortStableFunc(routes, func(a, b *route) int { return int(a.spec.Port) - int(b.spec.Port) })
	for _, r := range routes {
		if r.spec.Redirect == 0 || r.spec.Protocol != traffic.HTTPS {
			continue
		}
		at := spotOf("tcp", r.spec.Address, r.spec.Redirect)
		to := wanted[at]
		if to == nil {
			for other := range wanted {
				host, port, _ := net.SplitHostPort(other.address)
				if other.network == at.network && port == strconv.Itoa(int(r.spec.Redirect)) && (host == "" || r.spec.Address == "") {
					r.redirect = "another entrypoint has the port"
				}
			}
			if r.redirect != "" {
				continue
			}
			to = &wish{protocol: traffic.HTTP}
			wanted[at] = to
		}
		same := func(o *route) bool { return o.spec.Host == r.spec.Host }
		switch {
		case to.protocol != traffic.HTTP:
			r.redirect = "another entrypoint has the port"
		case slices.ContainsFunc(to.routes, same), slices.ContainsFunc(to.redirects, same):
			r.redirect = "another entrypoint already answers for this domain"
		default:
			to.redirects = append(to.redirects, r)
		}
	}
}

// Set makes the proxy serve these entrypoints and no other. The requests in
// progress go on.
func (p *Proxy) Set(routes []traffic.Route) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	current := map[string]*route{}
	wanted := map[spot]*wish{}
	var all []*route
	for _, spec := range routes {
		r := p.routes[spec.ID]
		if r == nil {
			r = p.newRoute(spec)
		}
		r.problem, r.redirect = "", ""
		if spec.Certificate == nil {
			r.keys = nil
		} else if r.keys == nil || !same(spec.Certificate, r.spec.Certificate) {
			r.keys, r.problem = load(spec.Certificate)
		}
		if spec.Interface && r.keys == nil && p.Interface != nil {
			r.keys = &p.Interface.Certificate
		}
		if r.challenge = nil; spec.Challenge != nil {
			r.challenge, _ = load(spec.Challenge)
		}
		r.open.Store(spec.Open)
		p.setWatch(r, spec.Counting)
		r.notice.Store(spec.Maintenance)
		if old := r.limit.Load(); spec.VisitorLimit == 0 {
			r.limit.Store(nil)
		} else if old == nil || old.each != spec.VisitorLimit {
			r.limit.Store(newLimiter(spec.VisitorLimit, p.log.With("entrypoint", spec.Name)))
		}
		r.spec = spec
		p.setBackends(r)
		current[spec.ID] = r
		at := spotOf(spec.Protocol.Network(), spec.Address, spec.Port)
		if wanted[at] == nil {
			wanted[at] = &wish{protocol: spec.Protocol}
		}
		wanted[at].routes = append(wanted[at].routes, r)
		all = append(all, r)
	}
	addRedirects(wanted, all)
	for id, r := range p.routes {
		if current[id] == nil {
			r.spec.Backends = nil
			p.setBackends(r)
		}
	}
	p.routes = current
	if !p.set {
		p.set = true
		defer p.Kept.Release()
	}

	for at, open := range p.ports {
		if to := wanted[at]; to == nil || to.protocol != open.protocol {
			delete(p.ports, at)
			p.Kept.Forget(at.network, at.address)
			p.end(open)
		}
	}
	for at, to := range wanted {
		open := p.ports[at]
		if open == nil {
			var err error
			if open, err = p.listen(at.address, to); err != nil {
				for _, r := range to.routes {
					r.problem = explain(err)
				}
				for _, r := range to.redirects {
					r.redirect = explain(err)
				}
				continue
			}
			p.ports[at] = open
			continue
		}
		open.share(to)
	}
}

// setWatch keeps the same one until it changes: the UDP sessions look at it.
func (p *Proxy) setWatch(r *route, counting *traffic.Counting) {
	old := r.watch.Load()
	switch {
	case counting == nil:
		r.watch.Store(nil)
	case old == nil || !bytes.Equal(old.Key, counting.Key) || !slices.Equal(old.Except, counting.Except):
		p.guests.place = p.Place
		p.guests.open()
		r.watch.Store(&watch{entrypoint: r.id, Counting: *counting})
	}
}

// Visits returns what the visitors did since the last call.
func (p *Proxy) Visits() traffic.Visits { return p.guests.read(time.Now()) }

func same(a, b *traffic.KeyPair) bool {
	return b != nil && string(a.Chain) == string(b.Chain) && string(a.Key) == string(b.Key)
}

func load(pair *traffic.KeyPair) (*tls.Certificate, string) {
	keys, err := tls.X509KeyPair(pair.Chain, pair.Key)
	if err != nil {
		return nil, fmt.Sprintf("unusable certificate: %s", err)
	}
	return &keys, ""
}

func explain(err error) string {
	switch {
	case errors.Is(err, syscall.EADDRINUSE):
		return "the port is used by another program"
	case errors.Is(err, syscall.EACCES):
		return "VirtualFleet is not allowed to listen on this port"
	case errors.Is(err, syscall.EADDRNOTAVAIL):
		return "this node does not have this address"
	default:
		return err.Error()
	}
}

func (p *port) share(to *wish) {
	guards, gates, relays := map[string]guard{}, map[string]gate{}, map[string]guard{}
	routes, keys, proofs := map[string]*route{}, map[string]*tls.Certificate{}, map[string]*tls.Certificate{}
	for _, r := range to.routes {
		host := r.spec.Host
		routes[host] = r
		if r.spec.Restricted {
			guards[host] = r.spec.From
		}
		if r.spec.Password != "" {
			gates[host] = gate{r.spec.ID, r.spec.Password}
		}
		if len(r.spec.Relays) > 0 {
			relays[host] = r.spec.Relays
		}
		if r.keys != nil {
			keys[host] = r.keys
		}
		if r.challenge != nil {
			proofs[host] = r.challenge
		}
	}
	redirects := map[string]traffic.Route{}
	for _, r := range to.redirects {
		redirects[r.spec.Host] = r.spec
	}
	p.mu.Lock()
	p.routes, p.guards, p.gates, p.relays = routes, guards, gates, relays
	p.keys, p.proofs, p.redirects = keys, proofs, redirects
	p.mu.Unlock()
}

// dial connects to a program, which may run inside an instance.
func (p *Proxy) dial(ctx context.Context, in instance.Managed, address string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	if in.ID() == "" {
		var dialer net.Dialer
		return dialer.DialContext(ctx, "tcp", address)
	}
	if p.Cross == nil {
		return nil, errors.New("this node does not reach what runs inside its instances")
	}
	return p.Cross(ctx, in, address)
}

func (p *Proxy) newRoute(spec traffic.Route) *route {
	r := &route{id: spec.ID, cookie: "virtualfleet-" + tokenOf(spec.ID), dial: p.dial, guests: p.guests}
	if !p.set {
		r.pool.patience = time.Now().Add(warmUp)
	}
	switch {
	case !spec.Interface:
		r.handler = p.newHandler(r)
	case p.Interface != nil:
		r.handler = p.Interface.door(&r.open)
	default:
		r.handler = http.NotFoundHandler()
	}
	return r
}

// setBackends keeps what is known of the instances that stay.
func (p *Proxy) setBackends(r *route) {
	r.pool.mu.Lock()
	defer r.pool.mu.Unlock()
	checked := r.pool.rules.Check == r.spec.Rules.Check
	r.pool.rules = r.spec.Rules
	var list []*backend
	for _, b := range r.spec.Backends {
		i := slices.IndexFunc(r.pool.backends, func(old *backend) bool { return old.ID == b.ID && old.Address == b.Address && old.In.ID() == b.In.ID() })
		if i >= 0 {
			old := r.pool.backends[i]
			old.Weight, old.Paused = b.Weight, b.Paused // the rest is the same, and read without the lock
			list = append(list, old)
			if !checked {
				old.stop()
				p.watch(r, old)
			}
			continue
		}
		fresh := &backend{Backend: b, token: tokenOf(r.spec.ID + b.ID), health: traffic.Checking, since: time.Now(), recheck: make(chan struct{}, 1)}
		if slices.ContainsFunc(r.pool.backends, func(old *backend) bool { return old.ID == b.ID && old.available() }) {
			fresh.health = traffic.Ready // its new version, which was awaited: no hole until the first check
		}
		list = append(list, fresh)
		p.watch(r, fresh)
	}
	for _, old := range r.pool.backends {
		if !slices.Contains(list, old) {
			old.stop()
		}
	}
	r.pool.backends = list
	r.pool.advance()
}

func (p *Proxy) listen(address string, to *wish) (*port, error) {
	protocol := to.protocol
	if protocol == traffic.UDP {
		return p.listenPackets(address, to)
	}
	opened := p.Kept.Take(address)
	if opened == nil {
		var lc net.ListenConfig
		var err error
		if opened, err = lc.Listen(context.Background(), "tcp", address); err != nil {
			return nil, err
		}
		if err := p.Kept.Keep("tcp", address, opened); err != nil {
			p.log.Warn("a restart will refuse the visitors of this entrypoint for a moment", "address", address, "error", err)
		}
	}
	listener := &lobby{Listener: opened}
	out := &port{protocol: protocol, listener: listener, tries: p.tries}
	out.share(to) // first: visitors may already be waiting on a port kept during a restart
	if protocol == traffic.TCP {
		go p.accept(out)
	} else {
		out.server = &http.Server{
			Handler: p.counted(out.hall.leave(out.serve)), ConnState: out.hall.watch, ConnContext: withConn,
			ReadHeaderTimeout: headerTimeout, IdleTimeout: idleTimeout,
			ErrorLog: slog.NewLogLogger(p.log.Handler(), slog.LevelDebug),
			TLSConfig: &tls.Config{
				MinVersion: tls.VersionTLS12, GetCertificate: out.certificate,
				NextProtos: []string{"h2", "http/1.1", acme.ALPNProto},
			},
		}
		out.served = make(chan struct{})
		go func() {
			defer close(out.served)
			var err error
			if protocol == traffic.HTTPS {
				err = out.server.ServeTLS(listener, "", "")
			} else {
				err = out.server.Serve(listener)
			}
			if !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
				p.log.Error("entrypoint interrupted", "address", address, "error", err)
			}
		}()
	}
	p.log.Info("entrypoint listening", "address", listener.Addr().String(), "protocol", protocol)
	return out, nil
}

// end stops listening at once, then leaves some time to the requests in progress.
func (p *Proxy) end(open *port) {
	if open.desk != nil {
		open.desk.close()
		return
	}
	_ = open.listener.Close()
	if open.server == nil {
		return
	}
	p.ending.Go(func() {
		<-open.served
		open.hall.empty(greeting)
		ctx, cancel := context.WithTimeout(context.Background(), closeTimeout)
		defer cancel()
		if err := open.server.Shutdown(ctx); err != nil {
			_ = open.server.Close()
		}
	})
}

// certificate chooses the certificate for a domain.
func (p *port) certificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	host := strings.ToLower(strings.TrimSuffix(hello.ServerName, "."))
	p.mu.RLock()
	defer p.mu.RUnlock()
	if slices.Equal(hello.SupportedProtos, []string{acme.ALPNProto}) {
		if proof := p.proofs[host]; proof != nil {
			return proof, nil
		}
		return nil, fmt.Errorf("no challenge for %q", host)
	}
	if keys := p.keys[host]; keys != nil {
		return keys, nil
	}
	if p.routes[host] == nil && p.keys[""] != nil {
		return p.keys[""], nil
	}
	return nil, fmt.Errorf("no certificate for %q", host)
}

// Read returns what was measured on each entrypoint.
func (p *Proxy) Read() []traffic.Reading {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	out := make([]traffic.Reading, 0, len(p.routes))
	for id, r := range p.routes {
		reading := r.pool.reading(now)
		reading.ID, reading.Problem, reading.RedirectProblem = id, r.problem, r.redirect
		if open := p.ports[spotOf(r.spec.Protocol.Network(), r.spec.Address, r.spec.Port)]; open != nil && open.listener != nil {
			reading.Visited4, reading.Visited6 = open.listener.visits()
		}
		out = append(out, reading)
	}
	return out
}

// Drain sends nothing more to an instance, then waits for the end of what it is
// doing, at most for the given time. Resume undoes it.
func (p *Proxy) Drain(ctx context.Context, id string, timeout time.Duration) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	tick := time.NewTicker(drainInterval)
	defer tick.Stop()
	p.setDraining(id, true)
	for p.active(id) > 0 {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// Resume sends traffic again to an instance, once it has passed a health check:
// it may have started again, or be gone. One that was not drained goes on serving
// until a check says otherwise: a new version took over without a stop.
func (p *Proxy) Resume(id string) {
	p.each(id, func(b *backend) {
		if b.draining {
			b.draining = false
			b.health, b.failure, b.since = traffic.Checking, "", time.Now()
		}
		select {
		case b.recheck <- struct{}{}:
		default:
		}
	})
}

func (p *Proxy) setDraining(id string, draining bool) {
	p.each(id, func(b *backend) { b.draining = draining })
}

func (p *Proxy) active(id string) int {
	n := 0
	p.each(id, func(b *backend) { n += b.meter.active })
	return n
}

func (p *Proxy) each(id string, do func(*backend)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, r := range p.routes {
		r.pool.mu.Lock()
		for _, b := range r.pool.backends {
			if b.ID == id {
				do(b)
			}
		}
		r.pool.advance()
		r.pool.mu.Unlock()
	}
}

// Holds says whether an entrypoint listens on a port of a network, tcp or udp.
func (p *Proxy) Holds(network, address string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.ports[spot{network, address}] != nil
}

// Close stops listening and waits for the requests in progress, at most until
// ctx ends.
func (p *Proxy) Close(ctx context.Context) {
	if p.Kept.Active() {
		p.linger(ctx)
	}
	p.mu.Lock()
	p.closed = true
	for _, open := range p.ports {
		p.end(open)
	}
	p.ports = map[spot]*port{}
	routes := p.routes
	p.mu.Unlock()

	done := make(chan struct{})
	go func() {
		p.ending.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
	p.guests.close()
	for _, r := range routes {
		r.pool.mu.Lock()
		for _, b := range r.pool.backends {
			b.stop()
		}
		r.pool.mu.Unlock()
	}
}
