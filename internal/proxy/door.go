package proxy

import (
	"net"
	"net/http"
	"net/netip"
	"slices"
	"sync/atomic"

	"github.com/DIGYSKY/virtualfleet/internal/host"
)

// door answers to the domain of the interface: to everyone once it is open to the
// Internet, else to the local network.
func (i *Interface) door(open *atomic.Bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case open.Load():
			i.Open.ServeHTTP(w, r)
		case nearby(r.RemoteAddr):
			i.Handler.ServeHTTP(w, r)
		default:
			http.Error(w, "403 This address only answers its local network", http.StatusForbidden)
		}
	})
}

// nearby says whether a visitor is on a local network. In IPv6, the machines of a
// home have public addresses, in the network of the node. In IPv4, the neighbors of
// a node with a public address are strangers.
func nearby(remote string) bool {
	from, _, err := net.SplitHostPort(remote)
	if err != nil {
		return false
	}
	address, err := netip.ParseAddr(from)
	if err != nil {
		return false
	}
	address = address.Unmap().WithZone("")
	if !host.IsPublic(address) {
		return true
	}
	return address.Is6() && slices.ContainsFunc(host.Networks(), func(n netip.Prefix) bool { return n.Contains(address) })
}
