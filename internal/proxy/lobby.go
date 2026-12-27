package proxy

import (
	"net"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/host"
)

// visitEvery is how precise the time of a visit is.
const visitEvery = time.Minute

// lobby is a listener that remembers when someone came from the Internet: this
// proves that its port is open from there.
type lobby struct {
	net.Listener

	mu       sync.Mutex
	v4, v6   time.Time
	networks []netip.Prefix // of the node, whose neighbors may have public addresses
	looked   time.Time
}

func (l *lobby) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err == nil {
		if from, ok := conn.RemoteAddr().(*net.TCPAddr); ok {
			l.note(from.AddrPort().Addr().Unmap(), time.Now())
		}
	}
	return conn, err
}

func (l *lobby) note(from netip.Addr, now time.Time) {
	if !host.IsPublic(from) {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	last := &l.v6
	if from.Is4() {
		last = &l.v4
	}
	if now.Sub(*last) < visitEvery {
		return
	}
	if now.Sub(l.looked) >= visitEvery {
		l.networks, l.looked = host.Networks(), now
	}
	if !slices.ContainsFunc(l.networks, func(n netip.Prefix) bool { return n.Contains(from) }) {
		*last = now
	}
}

// visits returns when someone last came from the Internet, in IPv4 and in IPv6.
func (l *lobby) visits() (v4, v6 time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.v4.UTC(), l.v6.UTC()
}
