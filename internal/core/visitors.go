package core

import (
	"context"
	"net/netip"
	"slices"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const maxAllowed = 200 // addresses of an entrypoint: each request goes through them

// hashVisitors hides the password of an entrypoint, which nothing gives back.
func hashVisitors(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

// visitorsPassword checks the one that somebody chose, and hides it. An empty one
// stays so: nobody is asked for anything.
func visitorsPassword(password string) (string, error) {
	if password == "" {
		return "", nil
	}
	if len(password) < minPassword || len(password) > maxPassword {
		return "", invalid("the password must have between %d and %d bytes", minPassword, maxPassword)
	}
	return hashVisitors(password)
}

// allowed puts addresses and networks in their usual form.
func allowed(list []string) ([]string, error) {
	var out []string
	for _, text := range list {
		p, err := clientsOf(text)
		if err != nil {
			return nil, err
		}
		if p.IsSingleIP() {
			out = append(out, p.Addr().String())
		} else {
			out = append(out, p.String())
		}
	}
	slices.Sort(out)
	if out = slices.Compact(out); len(out) > maxAllowed {
		return nil, invalid("an entrypoint lets in %d addresses at most: use networks, such as 203.0.113.0/24", maxAllowed)
	}
	return out, nil
}

// clientsOf reads an address, or a network.
func clientsOf(text string) (netip.Prefix, error) {
	text = strings.TrimSpace(text)
	wrong := invalid("%q is neither an IP address, such as 203.0.113.7, nor a network, such as 2001:db8:1::/48", text)
	if !strings.Contains(text, "/") {
		address, err := netip.ParseAddr(text)
		if err != nil || address.Zone() != "" {
			return netip.Prefix{}, wrong
		}
		address = address.Unmap()
		return netip.PrefixFrom(address, address.BitLen()), nil
	}
	p, err := netip.ParsePrefix(text)
	if err != nil || p.Addr().Is4In6() { // clients in IPv4 are compared as such
		return netip.Prefix{}, wrong
	}
	if p.Bits() == 0 {
		return netip.Prefix{}, invalid("%s is everybody: to let everybody in, give no address", text)
	}
	return p.Masked(), nil
}

// visitors gives the clients that a route lets in. An address that cannot be read
// lets nobody in.
func visitors(spec store.EntrypointSpec, groups map[string][]netip.Prefix) (restricted bool, from []netip.Prefix) {
	for _, name := range spec.From {
		from = append(from, groups[name]...)
	}
	for _, text := range spec.Allow {
		if p, err := clientsOf(text); err == nil {
			from = append(from, p)
		}
	}
	return len(spec.From)+len(spec.Allow) > 0, from
}

// protecting says what keeps strangers out.
func protecting(spec store.EntrypointSpec) []string {
	var out []string
	if len(spec.From) > 0 {
		out = append(out, "only let in the instances of "+strings.Join(spec.From, ", "))
	}
	if len(spec.Allow) > 0 {
		out = append(out, "only let in "+strings.Join(spec.Allow, ", "))
	}
	if spec.Password != "" {
		out = append(out, "ask visitors for a password")
	}
	return out
}

// openedPreviews finds the entrypoints that VirtualFleet made for previews, by ID. Their
// password is the one of their project.
func (s *Service) openedPreviews(ctx context.Context, list []store.Entrypoint) (map[string]bool, error) {
	if !slices.ContainsFunc(list, func(e store.Entrypoint) bool { return e.Spec.Password != "" }) {
		return nil, nil //nolint:nilnil // a preview always has one
	}
	apps, err := s.store.Apps(ctx)
	out := map[string]bool{}
	for _, e := range list {
		out[e.ID] = slices.ContainsFunc(apps, func(a store.App) bool { return a.Name == e.Name && opensPreview(a, e) })
	}
	return out, err
}

// opensPreview tells the entrypoint of a preview from one that somebody made with the
// same name.
func opensPreview(a store.App, e store.Entrypoint) bool {
	return a.Config.Preview != nil && e.Spec.Password != "" && e.Spec.Host == a.Config.Domain
}
