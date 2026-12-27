package host

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

const publicTimeout = 10 * time.Second

// seers answer with the address that a request comes from. They are given by
// their own address, to choose between IPv4 and IPv6. They belong to Cloudflare,
// and learn nothing else.
var seers = map[bool]string{false: "1.1.1.1", true: "2606:4700:4700::1111"}

// carrier is the range that some providers put their customers behind, and that
// Tailscale uses.
var carrier = netip.MustParsePrefix("100.64.0.0/10")

// ErrNoRoute means that the machine cannot reach the Internet that way.
var ErrNoRoute = errors.New("no route to the Internet")

// IsPublic says whether the whole Internet may reach an address.
func IsPublic(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsGlobalUnicast() && !a.IsPrivate() && !carrier.Contains(a)
}

// PublicAddress returns the address of the machine on the Internet, in IPv4 or in
// IPv6. Behind a router, it asks a server which address it sees. It returns
// ErrNoRoute when the machine has no such address.
func (Machine) PublicAddress(ctx context.Context, v6 bool) (netip.Addr, error) {
	ctx, cancel := context.WithTimeout(ctx, publicTimeout)
	defer cancel()
	local, err := outgoing(ctx, v6)
	if err != nil || IsPublic(local) {
		return local, err
	}
	if v6 { // nothing translates it
		return netip.Addr{}, ErrNoRoute
	}
	return ask(ctx, "https://"+seers[v6]+"/cdn-cgi/trace", "tcp4")
}

func ask(ctx context.Context, where, network string) (netip.Addr, error) {
	transport := &http.Transport{DialContext: func(ctx context.Context, _, address string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, address)
	}}
	defer transport.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, where, nil)
	if err != nil {
		return netip.Addr{}, err
	}
	resp, err := (&http.Client{Transport: transport}).Do(req)
	if err != nil {
		return netip.Addr{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	lines := bufio.NewScanner(io.LimitReader(resp.Body, 4096))
	for lines.Scan() {
		if text, ok := strings.CutPrefix(lines.Text(), "ip="); ok {
			address, err := netip.ParseAddr(text)
			if err == nil && !IsPublic(address) {
				err = errors.New("the address seen from the Internet is not public")
			}
			return address, err
		}
	}
	return netip.Addr{}, errors.New("no answer about the address of this machine")
}
