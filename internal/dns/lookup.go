package dns

import (
	"cmp"
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	askTimeout = 5 * time.Second
	askEvery   = 5 * time.Second
	netErrors  = 3 // in a row, before a server is left out
)

// Resolver asks the servers of a domain themselves: the others may keep an old
// answer for hours. The zero value is ready to use.
type Resolver struct {
	Port  string                                                      // 53 when empty
	Every time.Duration                                               // between two questions, a few seconds when zero
	NS    func(ctx context.Context, domain string) ([]*net.NS, error) // the system when nil
}

// Servers returns the names of the servers that the whole Internet asks about a
// domain.
func (r Resolver) Servers(ctx context.Context, domain string) ([]string, error) {
	ask := r.NS
	if ask == nil {
		ask = net.DefaultResolver.LookupNS
	}
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	found, err := ask(ctx, domain+".")
	out := make([]string, 0, len(found))
	for _, s := range found {
		out = append(out, strings.ToLower(strings.TrimSuffix(s.Host, ".")))
	}
	return out, err
}

// WaitText waits until every server of a domain gives a text for a host, or ctx
// ends. A server that cannot be reached does not count, if another one can.
func (r Resolver) WaitText(ctx context.Context, domain, host, text string) error {
	servers, err := r.Servers(ctx, domain)
	if err != nil || len(servers) == 0 {
		return instance.Errorf(instance.CodeUnavailable, "cannot find the DNS servers of %s", domain)
	}
	failures := map[string]int{}
	seen := false
	for {
		servers = slices.DeleteFunc(servers, func(server string) bool {
			found, err := r.texts(ctx, server, host)
			if err != nil {
				failures[server]++
				return failures[server] >= netErrors
			}
			failures[server] = 0
			ok := slices.Contains(found, text)
			seen = seen || ok
			return ok
		})
		if len(servers) == 0 {
			if !seen {
				return instance.Errorf(instance.CodeUnavailable, "cannot ask the DNS servers of %s: the node must be able to reach port 53 of the Internet", domain)
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return instance.Errorf(instance.CodeUnavailable, "the DNS servers of %s do not give the new record yet", domain)
		case <-time.After(cmp.Or(r.Every, askEvery)):
		}
	}
}

// texts asks one server. A host that has no text is not an error.
func (r Resolver) texts(ctx context.Context, server, host string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	one := net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, net.JoinHostPort(server, cmp.Or(r.Port, "53")))
	}}
	found, err := one.LookupTXT(ctx, host+".")
	var failed *net.DNSError
	if errors.As(err, &failed) && failed.IsNotFound {
		return nil, nil
	}
	return found, err
}
