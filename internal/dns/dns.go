// Package dns changes the records of a domain at the provider that hosts it
// (ADR-0033).
package dns

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// Kind is a provider.
type Kind string

// OVH is the first provider, with its French name OVHcloud.
const OVH Kind = "ovh"

// Account opens the domains of an account at a provider. It holds secrets.
type Account struct {
	Kind Kind `json:"kind"`
	// Region is the part of OVH that has the account, eu or ca.
	Region            string    `json:"region,omitempty"`
	ApplicationKey    string    `json:"application_key,omitempty"`
	ApplicationSecret string    `json:"application_secret,omitempty"`
	ConsumerKey       string    `json:"consumer_key,omitempty"`
	ExpiresAt         time.Time `json:"expires_at,omitzero"` // when it is known
}

// Type is what a record says.
type Type string

// The records that VirtualFleet knows. It only writes A, AAAA and TXT.
const (
	A     Type = "A"
	AAAA  Type = "AAAA"
	CNAME Type = "CNAME"
	TXT   Type = "TXT"
	NS    Type = "NS"
)

// Record is a line of a domain.
type Record struct {
	ID    string // given by the provider
	Name  string // before the domain, empty for the domain itself
	Type  Type
	Value string
	TTL   int // seconds
}

// Same says whether two records tell the same thing.
func (r Record) Same(o Record) bool {
	return strings.EqualFold(r.Name, o.Name) && r.Type == o.Type && value(r) == value(o)
}

// value ignores the ways to write it that change nothing.
func value(r Record) string {
	switch r.Type {
	case A, AAAA:
		if address, err := netip.ParseAddr(r.Value); err == nil {
			return address.String()
		}
	case TXT:
		return strings.Trim(r.Value, `"`)
	}
	return strings.ToLower(strings.TrimSuffix(r.Value, "."))
}

// ErrNoRecord means that the provider no longer has a record.
var ErrNoRecord = errors.New("this record no longer exists")

// Provider changes the records of the domains that an account opens. What it
// changes is online when it returns, or soon after.
type Provider interface {
	// Domains lists the domains that the account opens, by name. It also returns
	// when the account expires, if it is known.
	Domains(ctx context.Context) ([]string, time.Time, error)
	// Check makes sure that the account may do everything that VirtualFleet needs on a
	// domain. It changes nothing.
	Check(ctx context.Context, domain string) error
	// Servers returns the names of the servers that the provider publishes a
	// domain on.
	Servers(ctx context.Context, domain string) ([]string, error)
	// Find returns the records of these types that have exactly this name.
	Find(ctx context.Context, domain, name string, types ...Type) ([]Record, error)
	// Get returns ErrNoRecord when the record is gone.
	Get(ctx context.Context, domain, id string) (Record, error)
	// Create returns the record with its ID, which it may have even with an error:
	// the record is then made, but perhaps not online.
	Create(ctx context.Context, domain string, r Record) (Record, error)
	// Update changes the value of a record. It returns ErrNoRecord when it is gone.
	Update(ctx context.Context, domain string, r Record) error
	// Delete does nothing when the record is already gone.
	Delete(ctx context.Context, domain, id string) error
}

// New returns what talks to the provider of an account. Nothing is asked yet.
func New(a Account) Provider { return newOVH(a, "https://"+ovhHosts[a.Region]) }

// CheckAccount returns an account without the spaces that come with a copy, or
// says what is wrong with it.
func CheckAccount(a Account) (Account, error) {
	if a.Kind != OVH {
		return a, invalid("unknown DNS provider %q: use ovh", a.Kind)
	}
	if a.Region == "" {
		a.Region = "eu"
	}
	if ovhHosts[a.Region] == "" {
		return a, invalid("unknown region %q of OVH: use eu or ca", a.Region)
	}
	for _, field := range []struct {
		name  string
		value *string
	}{{"application key", &a.ApplicationKey}, {"application secret", &a.ApplicationSecret}, {"consumer key", &a.ConsumerKey}} {
		*field.value = strings.TrimSpace(*field.value)
		if *field.value == "" {
			return a, invalid("the %s is missing", field.name)
		}
		if len(*field.value) > 200 || strings.ContainsFunc(*field.value, func(r rune) bool { return r <= ' ' || r > '~' }) {
			return a, invalid("this is not an %s", field.name)
		}
	}
	return a, nil
}

// Split returns the name of a host in a domain, which is empty for the domain
// itself.
func Split(host, domain string) (name string, inside bool) {
	if host == domain {
		return "", true
	}
	return strings.CutSuffix(host, "."+domain)
}

// Join does the contrary of Split.
func Join(name, domain string) string {
	if name == "" {
		return domain
	}
	return name + "." + domain
}

func invalid(format string, args ...any) error {
	return instance.Errorf(instance.CodeInvalid, format, args...)
}
