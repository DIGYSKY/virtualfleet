package proxy

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

// UDP has no connections. A session stands for one: what a visitor, an address and
// a port, exchanges with the instance that got its first datagram. It ends with
// silence, since nobody says goodbye (ADR-0053).
const (
	maxDatagram = 64 << 10
	receiveRoom = 4 << 20 // bytes that wait for us, if the kernel agrees
	maxEarly    = 16      // datagrams that wait for an instance, in each session

	// The delays of the connection tracking of Linux, but for a single question: a
	// resolver asks each one from another port.
	idleOnce     = 5 * time.Second // the visitor sent one datagram
	idleSession  = 2 * time.Minute
	idleDraining = 5 * time.Second // its instance is about to stop
	refusedFor   = time.Second     // a visitor that nobody could serve is not looked at again

	sweepEvery = time.Second
	// silence is how long a check waits for a refusal.
	silence = 500 * time.Millisecond

	// Each session takes a socket. Someone who lies about their address could open
	// them all.
	maxSessions         = 16 << 10
	maxSessionsForPlace = 4 << 10
)

// room counts the sessions of all the ports, and where they come from.
type room struct {
	mu     sync.Mutex
	total  int
	places map[netip.Prefix]int
}

func (r *room) enter(place netip.Prefix) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.total >= maxSessions || r.places[place] >= maxSessionsForPlace {
		return false
	}
	r.total++
	r.places[place]++
	return true
}

func (r *room) leave(place netip.Prefix) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.total--
	if r.places[place]--; r.places[place] == 0 {
		delete(r.places, place)
	}
}

// caller tells the sessions of a port apart.
type caller struct {
	from netip.AddrPort
	to   netip.Addr // of the node: the answer must come from there
	link int        // the network card it came by
}

// desk receives the datagrams of a port.
type desk struct {
	proxy *Proxy
	port  *port
	conn  *net.UDPConn
	ctx   context.Context //nolint:containedctx // it ends with the desk
	stop  context.CancelFunc

	mu       sync.Mutex
	sessions map[caller]*session
	full     time.Time // when the last visitor was turned away for lack of room
}

func (p *Proxy) listenPackets(address string, to *wish) (*port, error) {
	opened := p.Kept.TakePackets(address)
	if opened == nil {
		var lc net.ListenConfig
		var err error
		if opened, err = lc.ListenPacket(context.Background(), "udp", address); err != nil {
			return nil, err
		}
		if err := p.Kept.Keep("udp", address, opened); err != nil {
			p.log.Warn("a restart will lose what comes to this entrypoint for a moment", "address", address, "error", err)
		}
	}
	conn, ok := opened.(*net.UDPConn)
	if !ok {
		_ = opened.Close()
		return nil, errors.New("this is no UDP socket")
	}
	_ = conn.SetReadBuffer(receiveRoom) // the kernel gives what it can
	// Where each datagram was sent to, and the card it came by. One of the two fails,
	// unless the socket is for IPv4 and IPv6.
	_ = ipv4.NewPacketConn(conn).SetControlMessage(ipv4.FlagDst|ipv4.FlagInterface, true)
	_ = ipv6.NewPacketConn(conn).SetControlMessage(ipv6.FlagDst|ipv6.FlagInterface, true)

	d := &desk{proxy: p, conn: conn, sessions: map[caller]*session{}}
	d.ctx, d.stop = context.WithCancel(context.Background())
	out := &port{protocol: to.protocol, desk: d, tries: p.tries}
	d.port = out
	out.share(to)
	go d.receive()
	go d.sweep()
	p.log.Info("entrypoint listening", "address", conn.LocalAddr().String(), "protocol", to.protocol)
	return out, nil
}

// close ends every session: the visitors only know this port.
func (d *desk) close() {
	d.stop()
	_ = d.conn.Close()
}

func (d *desk) receive() {
	buffer, control := make([]byte, maxDatagram), make([]byte, 256)
	var last []byte // the control message of the previous datagram: most are the same
	var to netip.Addr
	var link int
	for {
		n, m, _, from, err := d.conn.ReadMsgUDPAddrPort(buffer, control)
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			d.proxy.log.Warn("cannot receive a datagram", "error", err)
			time.Sleep(drainInterval)
			continue
		}
		if last == nil || !bytes.Equal(last, control[:m]) {
			last = append([]byte{}, control[:m]...)
			to, link = arrival(last)
		}
		if s := d.sessionOf(caller{from, to, link}); s != nil {
			s.send(buffer[:n])
		}
	}
}

// arrival reads the address of the node that a datagram was sent to, and the
// number of the network card it came by.
func arrival(control []byte) (netip.Addr, int) {
	var to net.IP
	link := 0
	var six ipv6.ControlMessage
	var four ipv4.ControlMessage
	if six.Parse(control) == nil && six.Dst != nil {
		to, link = six.Dst, six.IfIndex
	} else if four.Parse(control) == nil {
		to, link = four.Dst, four.IfIndex
	}
	address, _ := netip.AddrFromSlice(to)
	return address.Unmap(), link
}

// departure makes an answer leave from the address that the visitor wrote to: the
// kernel would choose the one of the way back, which the visitor does not expect.
func departure(from netip.Addr) []byte {
	switch {
	case !from.IsValid(), from.IsMulticast(), from.IsUnspecified():
		return nil
	case from.Is4():
		return (&ipv4.ControlMessage{Src: from.AsSlice()}).Marshal()
	default:
		return (&ipv6.ControlMessage{Src: from.AsSlice()}).Marshal()
	}
}

// arrivedFrom says whether a datagram may really come from an address. Anyone can
// write the one of another, but not come by its network. Nothing proves an address
// that is beyond the networks of the node, such as those of the Internet.
func arrivedFrom(link int, from netip.Addr) bool {
	card, err := net.InterfaceByIndex(link)
	if err != nil {
		return false
	}
	if card.Flags&net.FlagLoopback != 0 {
		return true // the node itself
	}
	if addresses, err := card.Addrs(); err == nil && holds(addresses, from) {
		return true
	}
	all, err := net.InterfaceAddrs()
	return err == nil && !holds(all, from)
}

// holds says whether an address is in the network of one of these.
func holds(cards []net.Addr, address netip.Addr) bool {
	return slices.ContainsFunc(cards, func(a net.Addr) bool {
		network, err := netip.ParsePrefix(a.String())
		return err == nil && network.Contains(address)
	})
}

// sessionOf finds the session of a visitor, or opens it. It returns nil for one that
// may not come in.
func (d *desk) sessionOf(c caller) *session {
	d.mu.Lock()
	s := d.sessions[c]
	d.mu.Unlock()
	if s != nil {
		return s
	}
	client := c.from.String()
	r, _, _ := d.port.route("", client)
	if r == nil || d.port.guarded() && !arrivedFrom(c.link, c.from.Addr().Unmap().WithZone("")) {
		return nil
	}
	place := placeOf(client)
	if !d.proxy.room.enter(place) {
		if now := time.Now(); now.Sub(d.full) > time.Minute { // only receive comes here
			d.full = now
			d.proxy.log.Warn("too many UDP sessions: some visitors are turned away", "from", place)
		}
		r.pool.refused(outcome{failed: true})
		return nil
	}
	s = &session{desk: d, route: r, caller: c, control: departure(c.to)}
	s.ctx, s.stop = context.WithCancel(d.ctx)
	s.last.Store(time.Now().UnixNano())
	s.count()
	d.mu.Lock()
	d.sessions[c] = s
	d.mu.Unlock()
	go func() {
		s.run()
		s.stop()
		s.tally.Load().end()
		d.mu.Lock()
		delete(d.sessions, c)
		d.mu.Unlock()
		d.proxy.room.leave(place)
	}()
	return s
}

// sweep ends the sessions that are over.
func (d *desk) sweep() {
	tick := time.NewTicker(sweepEvery)
	defer tick.Stop()
	for {
		select {
		case <-d.ctx.Done():
			return
		case now := <-tick.C:
			var list []*session
			d.mu.Lock()
			for _, s := range d.sessions {
				list = append(list, s)
			}
			d.mu.Unlock()
			guarded := d.port.guarded()
			for _, s := range list {
				s.count()
				if s.over(now) || guarded && !d.admits(s.caller) {
					s.stop()
				}
			}
		}
	}
}

// admits says whether a visitor may still use the port: the list may have changed
// since its session began.
func (d *desk) admits(c caller) bool {
	r, _, _ := d.port.route("", c.from.String())
	return r != nil
}

// guarded says whether only some clients may use the port.
func (p *port) guarded() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	_, closed := p.guards[""]
	return closed
}

// session is what a visitor exchanges with an instance.
type session struct {
	desk    *desk
	route   *route
	caller  caller
	control []byte          // of the answers
	ctx     context.Context //nolint:containedctx // it ends with the session
	stop    context.CancelFunc

	last    atomic.Int64 // when something last went through
	many    atomic.Bool  // the visitor sent more than one datagram
	backend atomic.Pointer[backend]
	watch   *watch // that counts its visitor; only sweep changes it, once the session is known
	tally   atomic.Pointer[tally]

	mu     sync.Mutex
	begun  bool
	early  [][]byte // until there is an instance
	server *net.UDPConn
	broken error // what the instance answered to a datagram
}

// count follows the choice of the administrator: a session may last for months.
func (s *session) count() {
	if w := s.route.watch.Load(); w != s.watch {
		s.watch = w
		s.tally.Swap(s.route.guests.enter(w, s.caller.from.Addr())).end()
	}
	if s.ctx.Err() != nil { // it ended meanwhile
		s.tally.Load().end()
	}
}

// over says whether a session has nothing more to do, or nobody to do it with.
func (s *session) over(now time.Time) bool {
	b := s.backend.Load()
	if b == nil {
		return false // it waits for its turn, which has its own limit
	}
	limit := idleOnce
	if s.many.Load() {
		limit = idleSession
	}
	gone, leaving := s.route.pool.fate(b)
	if leaving {
		limit = min(limit, idleDraining)
	}
	return gone || now.Sub(time.Unix(0, s.last.Load())) > limit
}

// fate says whether an instance no longer answers, or soon will not.
func (p *pool) fate(b *backend) (gone, leaving bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return b.health == traffic.Failing || !slices.Contains(p.backends, b), b.draining || b.Paused
}

// send gives a datagram of the visitor to the instance. It only comes from receive,
// so that the order stays.
func (s *session) send(datagram []byte) {
	s.last.Store(time.Now().UnixNano())
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.begun {
		s.many.Store(true)
	}
	s.begun = true
	if s.server == nil {
		if len(s.early) < maxEarly {
			s.early = append(s.early, bytes.Clone(datagram))
		}
		return
	}
	s.pass(datagram)
}

// pass must be called with the lock held.
func (s *session) pass(datagram []byte) {
	// Unlike Write, it also sends an empty one.
	_, _, err := s.server.WriteMsgUDPAddrPort(datagram, nil, netip.AddrPort{})
	switch {
	case err == nil:
		for _, m := range []*meter{&s.route.pool.meter, &s.backend.Load().meter} {
			m.in.Add(uint64(len(datagram)))
		}
		s.tally.Load().add(len(datagram), 0)
	case refusal(err): // of an earlier one: the socket says it only once
		s.broken = err
		_ = s.server.SetReadDeadline(time.Now())
	}
	// Any other one is lost, as datagrams may be.
}

// refusal says whether an error comes from the instance, or from the way to it.
func refusal(err error) bool {
	return errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.EHOSTUNREACH) || errors.Is(err, syscall.ENETUNREACH)
}

// run lasts as long as the session.
func (s *session) run() {
	began := time.Now()
	pool := &s.route.pool
	var tried []*backend
	for {
		chosen, err := pool.acquire(s.ctx, addressKey+s.caller.from.Addr().Unmap().String(), tried)
		if err != nil {
			if s.ctx.Err() == nil {
				pool.refused(outcome{failed: true, rejected: errors.Is(err, errFull)})
				select {
				case <-s.ctx.Done():
				case <-time.After(refusedFor):
				}
			}
			return
		}
		server, err := s.desk.proxy.dialPackets(s.ctx, chosen.In, chosen.Address)
		if err != nil {
			pool.abandon(chosen)
			if s.ctx.Err() != nil {
				return
			}
			pool.failed(chosen, err)
			tried = append(tried, chosen)
			continue
		}
		pool.release(chosen, s.exchange(chosen, server, began))
		return
	}
}

// exchange passes the datagrams until the session ends, or the instance refuses.
func (s *session) exchange(chosen *backend, server *net.UDPConn, began time.Time) (out outcome) {
	defer func() { _ = server.Close() }()
	defer context.AfterFunc(s.ctx, func() { _ = server.Close() })()
	s.backend.Store(chosen)
	s.mu.Lock()
	s.server = server
	for _, datagram := range s.early {
		s.pass(datagram)
	}
	s.early = nil
	s.mu.Unlock()

	raw, err := server.SyscallConn()
	if err != nil {
		return outcome{failed: true}
	}
	control := s.control
	for {
		err := readPacket(raw, func(datagram []byte) {
			if out.latency == 0 {
				out.latency = time.Since(began)
			}
			s.last.Store(time.Now().UnixNano())
			_, _, err := s.desk.conn.WriteMsgUDPAddrPort(datagram, control, s.caller.from)
			if err != nil && control != nil { // written to everyone, for instance: no answer leaves from there
				control = nil
				_, _, err = s.desk.conn.WriteMsgUDPAddrPort(datagram, nil, s.caller.from)
			}
			if err == nil {
				s.route.pool.meter.out.Add(uint64(len(datagram)))
				chosen.meter.out.Add(uint64(len(datagram)))
				s.tally.Load().add(0, len(datagram))
			}
		})
		if err == nil {
			continue
		}
		if s.ctx.Err() != nil {
			return out
		}
		if errors.Is(err, os.ErrDeadlineExceeded) {
			s.mu.Lock()
			err = s.broken
			s.mu.Unlock()
		}
		out.failed = out.latency == 0
		if refusal(err) {
			s.route.pool.failed(chosen, err)
		}
		return out
	}
}

// packets holds buffers. A session only has one while it reads, or thousands of quiet
// ones would take a gigabyte.
var packets = sync.Pool{New: func() any { return new([maxDatagram]byte) }}

// readPacket waits for a datagram and gives it to use.
func readPacket(raw syscall.RawConn, use func([]byte)) error {
	var failure error
	err := raw.Read(func(fd uintptr) bool {
		buffer := packets.Get().(*[maxDatagram]byte) //nolint:forcetypeassert // nothing else is there
		defer packets.Put(buffer)
		for {
			n, err := syscall.Read(int(fd), buffer[:]) //nolint:gosec // a file descriptor
			switch {
			case errors.Is(err, syscall.EINTR):
				continue
			case errors.Is(err, syscall.EAGAIN):
				return false
			case err != nil:
				failure = err
			default:
				use(buffer[:n])
			}
			return true
		}
	})
	return errors.Join(err, failure)
}

// dialPackets prepares a socket that only knows a program. Nothing is sent.
func (p *Proxy) dialPackets(ctx context.Context, in instance.Managed, address string) (*net.UDPConn, error) {
	if in.ID() != "" {
		return nil, errors.New("this node only reaches what runs inside its instances in TCP")
	}
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "udp", address)
	if err != nil {
		return nil, err
	}
	return conn.(*net.UDPConn), nil //nolint:forcetypeassert // what udp gives
}

// ask says whether a port refuses datagrams. An empty one means nothing to a program,
// but the system answers for a port that nobody listens to. Silence is no failure:
// most programs only answer what they understand.
func (p *Proxy) ask(ctx context.Context, in instance.Managed, address string) error {
	conn, err := p.dialPackets(ctx, in, address)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	if _, _, err := conn.WriteMsgUDPAddrPort(nil, nil, netip.AddrPort{}); err != nil {
		return err
	}
	_ = conn.SetReadDeadline(time.Now().Add(silence))
	if _, err := conn.Read(make([]byte, 1)); refusal(err) {
		return err
	}
	return ctx.Err()
}
