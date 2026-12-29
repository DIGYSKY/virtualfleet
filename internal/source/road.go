package source

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"syscall"

	"github.com/DIGYSKY/virtualfleet/internal/host"
)

// errPrivate means that a submodule leads to a private network.
var errPrivate = errors.New("this address is on a private network")

// servers are those that gave a repository, the ones where it was redirected included.
// Whoever writes in the repository chooses the addresses of its submodules, and the node
// is what goes there: only these servers may be on a private network.
type servers struct {
	mu   sync.Mutex
	list []string
}

type (
	learnKey struct{}
	onlyKey  struct{}
)

// learn is for the requests to the repository itself.
func (s *servers) learn(ctx context.Context) context.Context {
	return context.WithValue(ctx, learnKey{}, s)
}

// only is for those to its submodules.
func (s *servers) only(ctx context.Context) context.Context {
	return context.WithValue(ctx, onlyKey{}, s)
}

func (s *servers) add(u *url.URL) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if one := serverOf(u); !slices.Contains(s.list, one) {
		s.list = append(s.list, one)
	}
}

func (s *servers) has(u *url.URL) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Contains(s.list, serverOf(u))
}

func serverOf(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	return u.Scheme + "://" + net.JoinHostPort(strings.ToLower(u.Hostname()), port)
}

// road takes each request to its server, redirections included. The two ways share no
// connection: one that is open to a private server must not serve a submodule.
type road struct {
	any, public *http.Transport
}

func newRoad() road {
	way := func() *http.Transport {
		return &http.Transport{Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: answerWait, TLSHandshakeTimeout: answerWait}
	}
	out := road{any: way(), public: way()}
	out.public.Proxy = nil
	// The address is checked once the name is resolved: it cannot change in between.
	out.public.DialContext = (&net.Dialer{Timeout: answerWait, Control: func(_, address string, _ syscall.RawConn) error {
		to, err := netip.ParseAddrPort(address)
		if err != nil || !public(to.Addr()) {
			return errPrivate
		}
		return nil
	}}).DialContext
	return out
}

// RoundTrip implements http.RoundTripper.
func (way road) RoundTrip(r *http.Request) (*http.Response, error) {
	if home, ok := r.Context().Value(learnKey{}).(*servers); ok {
		home.add(r.URL)
	}
	home, submodule := r.Context().Value(onlyKey{}).(*servers)
	if !submodule || home.has(r.URL) {
		return way.any.RoundTrip(r)
	}
	through, err := way.any.Proxy(r)
	if err != nil {
		return nil, err
	}
	if through == nil {
		return way.public.RoundTrip(r)
	}
	// The proxy of the node resolves the names, and says where one can go.
	name := strings.ToLower(strings.TrimSuffix(r.URL.Hostname(), "."))
	if to, err := netip.ParseAddr(name); err == nil && !public(to) {
		return nil, errPrivate
	}
	return way.any.RoundTrip(r)
}

var (
	nat64 = netip.MustParsePrefix("64:ff9b::/96")
	// reserved are for networks as well, or for nothing. The old ways from IPv6 to IPv4
	// are there because they hide a private address.
	reserved = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("240.0.0.0/4"),
		netip.MustParsePrefix("64:ff9b:1::/48"), netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("fec0::/10"),
	}
)

// public says whether an address is out of the node and of its networks. In IPv6, its
// neighbors have public addresses too.
var public = func(a netip.Addr) bool {
	a = a.Unmap().WithZone("")
	if nat64.Contains(a) { // it stands for an IPv4 address, in its last bytes
		full := a.As16()
		a = netip.AddrFrom4([4]byte(full[12:]))
	}
	return host.IsPublic(a) && !slices.ContainsFunc(reserved, func(n netip.Prefix) bool { return n.Contains(a) }) && !near(a, host.Networks())
}

func near(a netip.Addr, own []netip.Prefix) bool {
	return slices.ContainsFunc(own, func(n netip.Prefix) bool { return n.Addr() == a || a.Is6() && n.Contains(a) })
}
