package host

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/pem"
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	lookupTimeout = 5 * time.Second
	knockTimeout  = 5 * time.Second
)

// Finding is what the node meets at the public address where a name leads.
type Finding string

// The findings.
const (
	FoundSelf    Finding = "self"    // it came back to itself through the Internet
	FoundOther   Finding = "other"   // another program answers
	FoundOpen    Finding = "open"    // something answers, but nothing says what
	FoundRefused Finding = "refused" // nothing listens there
	FoundSilent  Finding = "silent"
)

// Reach is what the node sees of a name that should lead to it. When the name has
// IPv4 addresses, Public, Own and Found only speak of them: they are those that a
// router has to be set for.
type Reach struct {
	Addresses []string `json:"addresses,omitempty"` // where the name leads
	Public    []string `json:"public,omitempty"`    // those that the whole Internet may reach
	Own       bool     `json:"own,omitempty"`       // the node itself has one of them
	// Local is the private address of the node on its way to the Internet. It is
	// empty when a public one goes out.
	Local string  `json:"local,omitempty"`
	Found Finding `json:"found,omitempty"` // empty when the node did not look
}

// Reach looks at where a name leads, and what answers there on a port. chain is
// the certificate that this node shows for the name, in PEM, if it has one.
func (Machine) Reach(ctx context.Context, name string, port uint16, chain []byte) (Reach, error) {
	looking, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	found, err := net.DefaultResolver.LookupNetIP(looking, "ip", name)
	var failed *net.DNSError
	if errors.As(err, &failed) && failed.IsNotFound {
		return Reach{}, nil
	}
	if err != nil {
		return Reach{}, err
	}
	out, visit := classify(found, ownAddresses())
	if local, ok := (Machine{}).LocalAddress(ctx); ok {
		out.Local = local.String()
	}
	for _, a := range visit {
		if out.Found = better(out.Found, knock(ctx, netip.AddrPortFrom(a, port), name, chain)); out.Found == FoundSelf {
			break
		}
	}
	return out, nil
}

// classify tells which addresses of a name matter, and which ones to visit: to go to
// its own would not leave the node.
func classify(found, own []netip.Addr) (out Reach, visit []netip.Addr) {
	var v4, v6 []netip.Addr
	for _, a := range found {
		a = a.Unmap()
		out.Addresses = append(out.Addresses, a.String())
		switch {
		case !IsPublic(a):
		case a.Is4():
			v4 = append(v4, a)
		default:
			v6 = append(v6, a)
		}
	}
	if len(v4) == 0 {
		v4 = v6
	}
	for _, a := range v4 {
		out.Public = append(out.Public, a.String())
		if contains(own, a) {
			out.Own = true
		} else {
			visit = append(visit, a)
		}
	}
	return out, visit
}

func contains(list []netip.Addr, a netip.Addr) bool {
	for _, one := range list {
		if one == a {
			return true
		}
	}
	return false
}

// better keeps what says the most.
func better(a, b Finding) Finding {
	for _, f := range []Finding{FoundSelf, FoundOther, FoundOpen, FoundRefused, FoundSilent} {
		if a == f || b == f {
			return f
		}
	}
	return ""
}

func knock(ctx context.Context, at netip.AddrPort, name string, chain []byte) Finding {
	ctx, cancel := context.WithTimeout(ctx, knockTimeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", at.String())
	if err != nil {
		if errors.Is(err, syscall.ECONNREFUSED) {
			return FoundRefused
		}
		return FoundSilent
	}
	defer func() { _ = conn.Close() }()
	leaf, _ := pem.Decode(chain)
	if leaf == nil {
		return FoundOpen
	}
	// Whether the certificate is trusted does not matter: it must be the same.
	client := tls.Client(conn, &tls.Config{ServerName: name, InsecureSkipVerify: true}) //nolint:gosec // see above
	if err := client.HandshakeContext(ctx); err != nil {
		return FoundOther
	}
	if shown := client.ConnectionState().PeerCertificates; len(shown) > 0 && bytes.Equal(shown[0].Raw, leaf.Bytes) {
		return FoundSelf
	}
	return FoundOther
}

// LocalAddress returns the private address of the machine on its way to the
// Internet, in IPv4, if it has one.
func (Machine) LocalAddress(ctx context.Context) (netip.Addr, bool) {
	local, err := outgoing(ctx, false)
	return local, err == nil && !IsPublic(local)
}

// outgoing returns the address that the machine takes to go to the Internet.
func outgoing(ctx context.Context, v6 bool) (netip.Addr, error) {
	family := "4"
	if v6 {
		family = "6"
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "udp"+family, net.JoinHostPort(seers[v6], strconv.Itoa(443))) // it sends nothing
	if err != nil {
		return netip.Addr{}, ErrNoRoute
	}
	defer func() { _ = conn.Close() }()
	return conn.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap(), nil
}

func ownAddresses() []netip.Addr {
	var out []netip.Addr
	for _, n := range Networks() {
		out = append(out, n.Addr())
	}
	return out
}

// Networks returns the addresses of the machine, each with the size of its
// network.
func Networks() []netip.Prefix {
	var out []netip.Prefix
	interfaces, _ := net.InterfaceAddrs()
	for _, a := range interfaces {
		if n, ok := a.(*net.IPNet); ok {
			if address, ok := netip.AddrFromSlice(n.IP); ok {
				ones, _ := n.Mask.Size()
				out = append(out, netip.PrefixFrom(address.Unmap(), ones))
			}
		}
	}
	return out
}

// FromGuest says whether an address is the one of an instance: it comes from a bridge
// that no physical card joins, such as those of Docker and of libvirt.
func FromGuest(a netip.Addr) bool {
	a = a.Unmap()
	zone := a.Zone()
	a = a.WithZone("")
	interfaces, _ := net.Interfaces()
	for _, i := range interfaces {
		if zone != "" && zone != i.Name || !guestBridge(classNet, i.Name) {
			continue
		}
		if zone != "" {
			return true
		}
		found, _ := i.Addrs()
		for _, one := range found {
			n, ok := one.(*net.IPNet)
			if !ok || n.IP.IsLinkLocalUnicast() { // every interface has this network
				continue
			}
			if own, ok := netip.AddrFromSlice(n.IP); ok {
				ones, _ := n.Mask.Size()
				if netip.PrefixFrom(own.Unmap(), ones).Contains(a) {
					return true
				}
			}
		}
	}
	return false
}

const classNet = "/sys/class/net"

// guestBridge says whether an interface is a bridge that leads to instances only. A
// bridge with a physical card, a VLAN or a bond in it is the local network.
func guestBridge(dir, name string) bool {
	if _, err := os.Stat(filepath.Join(dir, name, "bridge")); err != nil {
		return false
	}
	members, _ := os.ReadDir(filepath.Join(dir, name, "brif"))
	for _, m := range members {
		if _, err := os.Stat(filepath.Join(dir, m.Name(), "device")); err == nil {
			return false
		}
		about, _ := os.ReadFile(filepath.Join(dir, m.Name(), "uevent")) //nolint:gosec // an interface of the machine
		if strings.Contains(string(about), "DEVTYPE=vlan") || strings.Contains(string(about), "DEVTYPE=bond") {
			return false
		}
	}
	return true
}
