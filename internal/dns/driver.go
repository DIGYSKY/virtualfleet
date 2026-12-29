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
}{
	{OVH, ovhDriver},
	{Cloudflare, cloudflareDriver},
	{GoDaddy, godaddyDriver},
	{Hostinger, hostingerDriver},
	{IONOS, ionosDriver},
	{Hetzner, hetznerDriver},
	{Gandi, gandiDriver},
	{Infomaniak, infomaniakDriver},
	{Scaleway, scalewayDriver},
	{Route53, route53Driver},
	{Google, googleDriver},
	{Azure, azureDriver},
	{DigitalOcean, digitaloceanDriver},
}

// driver is what differs from one provider to another.
type driver struct {
	name    string
	keys    []key    // in the order of their page, all of them required
	regions []string // the first one is the default, none when it has no regions
	// page is where a person creates keys.
	page func(region string, domains ...string) string
	// advice says what to do there for the keys to open these domains only, or that
	// they cannot. There is none when the page already knows it.
	advice func(domains []string) string
	// open talks to the real server unless another one is given.
	open func(a Account, server string) Provider
}

type key struct {
	name string
	of   func(*Account) *string
	// read is for a key that is a whole file: it says what is wrong with it, or
	// returns what to keep.
	read func(text string) (string, error)
}

const maxFile = 20_000 // bytes, of a key that is a whole file

var tokenKey = key{name: "token", of: func(a *Account) *string { return &a.Token }}

func driverOf(kind Kind) (driver, error) {
	for _, d := range drivers {
		if d.kind == kind {
			return d.driver, nil
		}
	}
	return driver{}, invalid("unknown DNS provider %q: use %s", kind, choice(Kinds()))
}

func choice[T ~string](from []T) string {
	out := make([]string, 0, len(from))
	for _, one := range from {
		out = append(out, string(one))
	}
	return list(out, "or")
}

// list writes "a, b and c".
func list(words []string, last string) string {
	if len(words) < 2 {
		return strings.Join(words, "")
	}
	end := len(words) - 1
	return strings.Join(words[:end], ", ") + " " + last + " " + words[end]
}

// KindList names the providers in a sentence.
func KindList() string { return choice(Kinds()) }

// KeyList says which keys each provider needs, in the order of ReadKeys.
func KeyList() string {
	var needs []string
	names := map[string][]string{}
	for _, d := range drivers {
		keys := list(d.keyNames(), "and")
		if names[keys] == nil {
			needs = append(needs, keys)
		}
		names[keys] = append(names[keys], d.name)
	}
	var out []string
	for _, keys := range needs {
		out = append(out, "For "+list(names[keys], "and")+": "+keys)
	}
	return strings.Join(out, ". ")
}

func (d driver) keyNames() []string {
	var out []string
	for _, k := range d.keys {
		out = append(out, "the "+k.name)
	}
	return out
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
func (n nobody) Update(context.Context, string, Record) (Record, error) { return Record{}, n.err }
func (n nobody) Delete(context.Context, string, string) error           { return n.err }
func (n nobody) Find(context.Context, string, string, ...Type) ([]Record, error) {
	return nil, n.err
}

// KeysPage is the page where a person creates keys, and what to do there when it
// does not already know the domains.
func KeysPage(kind Kind, region string, domains ...string) (page, advice string, err error) {
	d, err := driverOf(kind)
	if err != nil {
		return "", "", err
	}
	if region, err = d.region(region); err != nil {
		return "", "", err
	}
	if d.advice != nil {
		advice = d.advice(domains)
	}
	return d.page(region, domains...), advice, nil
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
	if d.keys[0].read != nil {
		*d.keys[0].of(&a) = text
		return a, nil
	}
	words := strings.Fields(text)
	if len(words) != len(d.keys) {
		return a, invalid("the file of the keys of %s must hold %s, one per line and nothing else", d.name, list(d.keyNames(), "and"))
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
		if k.read != nil && len(value) <= maxFile {
			if value, err = k.read(value); err != nil {
				return a, err
			}
			*k.of(&out) = value
			continue
		}
		if len(value) > 200 || strings.ContainsFunc(value, func(r rune) bool { return r <= ' ' || r > '~' }) {
			return a, invalid("the %s cannot be right: copy it again", k.name)
		}
		*k.of(&out) = value
	}
	return out, nil
}
