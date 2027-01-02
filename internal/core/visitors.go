package core

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	maxAllowed      = 200 // addresses of an entrypoint: each request goes through them
	maxWords        = 500 // characters
	minVisitorLimit = 10  // requests in a minute
	maxVisitorLimit = 100_000
)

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

// allowed puts the addresses and networks that may come in in their usual form.
func allowed(list []string) ([]string, error) {
	return networks(list, "%s is everybody: to let everybody in, give no address")
}

// uncounted does the same for those who are not counted.
func uncounted(list []string) ([]string, error) {
	return networks(list, "%s is everybody: to count nobody, stop counting the visits")
}

// Cloudflare stands for all the addresses of its relays.
const Cloudflare = "cloudflare"

// trusted does the same for the relays.
func trusted(list []string) ([]string, error) {
	named := func(text string) bool { return strings.EqualFold(strings.TrimSpace(text), Cloudflare) }
	out, err := networks(slices.DeleteFunc(slices.Clone(list), named), "%s is everybody: anyone could then choose their address. Give those of the relay")
	if err == nil && slices.ContainsFunc(list, named) {
		out = append(out, Cloudflare)
	}
	return out, err
}

// networks reads a list. everybody is what to say of a network that has all of them.
func networks(list []string, everybody string) ([]string, error) {
	var out []string
	for _, text := range list {
		p, err := clientsOf(text)
		if err != nil {
			return nil, err
		}
		if p.Bits() == 0 {
			return nil, invalid(everybody, p)
		}
		if p.IsSingleIP() {
			out = append(out, p.Addr().String())
		} else {
			out = append(out, p.String())
		}
	}
	slices.Sort(out)
	if out = slices.Compact(out); len(out) > maxAllowed {
		return nil, invalid("an entrypoint takes %d addresses at most: use networks, such as 203.0.113.0/24", maxAllowed)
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
	return p.Masked(), nil
}

// cloudflareNetworks come from https://www.cloudflare.com/ips-v4 and ips-v6. They
// rarely change.
var cloudflareNetworks = []string{
	"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22", "141.101.64.0/18", "108.162.192.0/18",
	"190.93.240.0/20", "188.114.96.0/20", "197.234.240.0/22", "198.41.128.0/17", "162.158.0.0/15", "104.16.0.0/13",
	"104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22",
	"2400:cb00::/32", "2606:4700::/32", "2803:f800::/32", "2405:b500::/32", "2405:8100::/32", "2a06:98c0::/29", "2c0f:f248::/32",
}

// networksOf reads a list that was checked. What cannot be read is nobody.
func networksOf(list []string) []netip.Prefix {
	var out []netip.Prefix
	for _, text := range list {
		if p, err := clientsOf(text); err == nil {
			out = append(out, p)
		}
	}
	return out
}

// relays gives those that a route believes about the address of a visitor.
func relays(spec store.EntrypointSpec) []netip.Prefix {
	list := slices.Clone(spec.Relays)
	if i := slices.Index(list, Cloudflare); i >= 0 {
		list = slices.Concat(list[:i], list[i+1:], cloudflareNetworks)
	}
	return networksOf(list)
}

// visitors gives the clients that a route lets in. An address that cannot be read
// lets nobody in.
func visitors(spec store.EntrypointSpec, groups map[string][]netip.Prefix) (restricted bool, from []netip.Prefix) {
	for _, name := range spec.From {
		from = append(from, groups[name]...)
	}
	from = append(from, networksOf(spec.Allow)...)
	return len(spec.From)+len(spec.Allow) > 0, from
}

// protecting says what keeps strangers out, and what becomes of the visitors.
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
	if len(spec.Relays) > 0 {
		out = append(out, "believe "+strings.Join(spec.Relays, ", ")+" about the address of the visitors")
	}
	if spec.Visits {
		out = append(out, "count the visitors")
	}
	if spec.VisitorLimit > 0 {
		out = append(out, fmt.Sprintf("take %d requests a minute from each address", spec.VisitorLimit))
	}
	if spec.Maintenance {
		out = append(out, "show the maintenance page instead of the site")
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
