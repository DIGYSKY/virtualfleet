package dns

import (
	"context"
	"slices"
	"strings"
	"time"
)

// drivers are the providers that VirtualFleet knows, in the order to show them.
// ADR-0047 tells how to add one.
var drivers = []struct {
	kind Kind
	driver
}{{OVH, ovhDriver}, {Cloudflare, cloudflareDriver}}

// driver is what differs from one provider to another.
type driver struct {
	name    string
	keys    []key    // in the order of their page, all of them required
	regions []string // the first one is the default, none when it has no regions
	// page is where a person creates keys. scoped says that the page only opens the
	// domains that it is given: else, the person chooses them there.
	page   func(region string, domains ...string) string
	scoped bool
	// open talks to the real server unless another one is given.
	open func(a Account, server string) Provider
}

type key struct {
	name string
	of   func(*Account) *string
}

func driverOf(kind Kind) (driver, error) {
	for _, d := range drivers {
		if d.kind == kind {
			return d.driver, nil
		}
	}
	return driver{}, invalid("unknown DNS provider %q: use %s", kind, choice(Kinds()))
}

func choice[T ~string](list []T) string {
	out := make([]string, 0, len(list))
	for _, one := range list {
		out = append(out, string(one))
	}
	return strings.Join(out, " or ")
}

// Kinds lists the providers.
func Kinds() []Kind {
	out := make([]Kind, 0, len(drivers))
	for _, d := range drivers {
		out = append(out, d.kind)
	}
	return out
}

// New returns what talks to the provider of an account that CheckAccount has
// accepted. Nothing is asked yet.
func New(a Account) Provider { return NewAt(a, "") }

// NewAt talks to another server than the one of the provider, for the tests.
func NewAt(a Account, server string) Provider {
	d, err := driverOf(a.Kind)
	if err != nil {
		return nobody{err}
	}
	return d.open(a, server)
}

// nobody stands for a provider of a newer VirtualFleet.
type nobody struct{ err error }

func (n nobody) Domains(context.Context) ([]string, time.Time, error) {
	return nil, time.Time{}, n.err
}
func (n nobody) Check(context.Context, string) error                    { return n.err }
func (n nobody) Servers(context.Context, string) ([]string, error)      { return nil, n.err }
func (n nobody) Get(context.Context, string, string) (Record, error)    { return Record{}, n.err }
func (n nobody) Create(context.Context, string, Record) (Record, error) { return Record{}, n.err }
func (n nobody) Update(context.Context, string, Record) error           { return n.err }
func (n nobody) Delete(context.Context, string, string) error           { return n.err }
func (n nobody) Find(context.Context, string, string, ...Type) ([]Record, error) {
	return nil, n.err
}

// KeysPage is the page where a person creates keys. When it is not scoped, the
// person must choose the domains there.
func KeysPage(kind Kind, region string, domains ...string) (page string, scoped bool, err error) {
	d, err := driverOf(kind)
	if err != nil {
		return "", false, err
	}
	if region, err = d.region(region); err != nil {
		return "", false, err
	}
	return d.page(region, domains...), d.scoped, nil
}

func (d driver) region(asked string) (string, error) {
	switch {
	case len(d.regions) == 0 && asked != "":
		return "", invalid("%s has no regions", d.name)
	case len(d.regions) == 0:
		return "", nil
	case asked == "":
		return d.regions[0], nil
	case !slices.Contains(d.regions, asked):
		return "", invalid("unknown region %q of %s: use %s", asked, d.name, choice(d.regions))
	}
	return asked, nil
}

// ReadKeys puts the keys of a text, one per line, in an account.
func ReadKeys(a Account, text string) (Account, error) {
	d, err := driverOf(a.Kind)
	if err != nil {
		return a, err
	}
	words := strings.Fields(text)
	if len(words) != len(d.keys) {
		var names []string
		for _, k := range d.keys {
			names = append(names, "the "+k.name)
		}
		return a, invalid("the file of the keys of %s must hold %s, one per line and nothing else", d.name, strings.Join(names, ", "))
	}
	for i, k := range d.keys {
		*k.of(&a) = words[i]
	}
	return a, nil
}

// CheckAccount returns an account without the spaces that come with a copy, or
// says what is wrong with it.
func CheckAccount(a Account) (Account, error) {
	d, err := driverOf(a.Kind)
	if err != nil {
		return a, err
	}
	if a.Region, err = d.region(a.Region); err != nil {
		return a, err
	}
	out := Account{Kind: a.Kind, Region: a.Region, ExpiresAt: a.ExpiresAt}
	for _, k := range d.keys {
		value := strings.TrimSpace(*k.of(&a))
		if value == "" {
			return a, invalid("the %s is missing", k.name)
		}
		if len(value) > 200 || strings.ContainsFunc(value, func(r rune) bool { return r <= ' ' || r > '~' }) {
			return a, invalid("the %s cannot be right: copy it again", k.name)
		}
		*k.of(&out) = value
	}
	return out, nil
}
