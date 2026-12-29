package dns

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// Many providers have no records with an ID, but a set of values for each name and
// type. sets makes records of them: the ID of a record is what it says. To change
// one, it always says which value leaves the set and which one enters it: the
// others, which are not ours, stay.
type sets struct{ of setKeeper }

type setKeeper interface {
	// read returns the sets of a name, of these types at least.
	read(ctx context.Context, domain, name string, types []Type) ([]set, error)
	// change makes one change in a set.
	change(ctx context.Context, domain string, c change) error
}

// set is what a name says for one type.
type set struct {
	Name   string
	Type   Type
	TTL    int
	Values []string // as the provider writes them
	// Special says what answers instead of plain values, such as a load balancer.
	// VirtualFleet shows such a set, and never changes it.
	Special string

	tag   string          // the version of the set, where there is one
	extra json.RawMessage // what a change must give back
}

// change takes some values out of a set, as they are written in it, and adds
// others. The set may not exist yet, or no longer after that.
type change struct {
	was         set
	remove, add []string
}

// after returns the values that the set must have.
func (c change) after() []string {
	left := slices.DeleteFunc(slices.Clone(c.was.Values), func(v string) bool { return slices.Contains(c.remove, v) })
	return append(left, c.add...)
}

// apexName is how most providers write the domain itself.
const apexName = "@"

func toApex(name string) string {
	if name == "" {
		return apexName
	}
	return name
}

func fromApex(name string) string {
	if name == apexName {
		return ""
	}
	return strings.ToLower(name)
}

// ValueID is the ID of a record at a provider that gives none.
func ValueID(r Record) string {
	return string(r.Type) + " " + toApex(strings.ToLower(r.Name)) + " " + value(r)
}

func (s set) record(text string) Record {
	r := Record{Name: s.Name, Type: s.Type, Value: text, TTL: s.TTL}
	r.ID = ValueID(r)
	return r
}

// has returns the value of a set that says the same as a record.
func (s set) has(r Record) (string, bool) {
	at := slices.IndexFunc(s.Values, func(v string) bool { return s.record(v).ID == ValueID(r) })
	if at < 0 {
		return "", false
	}
	return s.Values[at], true
}

// Renames implements Renaming.
func (sets) Renames() {}

// Find implements Provider.
func (s sets) Find(ctx context.Context, domain, name string, types ...Type) ([]Record, error) {
	list, err := s.of.read(ctx, domain, name, types)
	if err != nil {
		return nil, err
	}
	var out []Record
	for _, t := range types {
		for _, one := range list {
			if one.Type != t || !strings.EqualFold(one.Name, name) {
				continue
			}
			for _, v := range one.Values {
				out = append(out, one.record(v))
			}
			if one.Special != "" {
				out = append(out, one.record(one.Special))
			}
		}
	}
	return out, nil
}

// set returns the one that a record belongs to, which may have nothing.
func (s sets) set(ctx context.Context, domain string, r Record) (set, error) {
	list, err := s.of.read(ctx, domain, r.Name, []Type{r.Type})
	if err != nil {
		return set{}, err
	}
	for _, one := range list {
		if one.Type == r.Type && strings.EqualFold(one.Name, r.Name) {
			return one, nil
		}
	}
	return set{Name: r.Name, Type: r.Type, TTL: r.TTL}, nil
}

// plain is set, for a change.
func (s sets) plain(ctx context.Context, domain string, r Record) (set, error) {
	one, err := s.set(ctx, domain, r)
	if err == nil && one.Special != "" {
		err = invalid("%s leads to something that VirtualFleet does not change (%s): remove it at the provider first", Join(r.Name, domain), one.Special)
	}
	return one, err
}

// readID turns an ID back into what it says.
func readID(id string) (Record, bool) {
	parts := strings.SplitN(id, " ", 3)
	if len(parts) != 3 {
		return Record{}, false
	}
	return Record{ID: id, Type: Type(parts[0]), Name: fromApex(parts[1]), Value: parts[2]}, true
}

// Get implements Provider.
func (s sets) Get(ctx context.Context, domain, id string) (Record, error) {
	r, ok := readID(id)
	if !ok {
		return Record{}, ErrNoRecord
	}
	one, err := s.set(ctx, domain, r)
	if err != nil {
		return Record{}, err
	}
	text, ok := one.has(r)
	if !ok {
		return Record{}, ErrNoRecord
	}
	return one.record(text), nil
}

// Create implements Provider. A set that exists keeps its TTL.
func (s sets) Create(ctx context.Context, domain string, r Record) (Record, error) {
	one, err := s.plain(ctx, domain, r)
	if err != nil {
		return Record{}, err
	}
	if _, there := one.has(r); there {
		return Record{}, invalid("%s already has the value %s", Join(r.Name, domain), r.Value)
	}
	if err := s.of.change(ctx, domain, change{was: one, add: []string{r.Value}}); err != nil {
		return Record{}, err
	}
	r.ID = ValueID(r)
	return r, nil
}

// Update implements Provider. The new value may already be there: the answer to
// the same change was then lost.
func (s sets) Update(ctx context.Context, domain string, r Record) (Record, error) {
	old, ok := readID(r.ID)
	if !ok {
		return r, ErrNoRecord
	}
	one, err := s.plain(ctx, domain, r)
	if err != nil {
		return r, err
	}
	c := change{was: one}
	before, had := one.has(old)
	_, there := one.has(r)
	switch {
	case !had && !there:
		return r, ErrNoRecord
	case had && ValueID(r) != r.ID:
		c.remove = []string{before}
	}
	if !there {
		c.add = []string{r.Value}
	}
	if len(c.add)+len(c.remove) > 0 {
		if err := s.of.change(ctx, domain, c); err != nil {
			return r, err
		}
	}
	r.ID = ValueID(r)
	return r, nil
}

// Delete implements Provider.
func (s sets) Delete(ctx context.Context, domain, id string) error {
	r, ok := readID(id)
	if !ok {
		return nil
	}
	one, err := s.set(ctx, domain, r)
	if err != nil {
		return err
	}
	text, there := one.has(r)
	if !there {
		return nil
	}
	err = s.of.change(ctx, domain, change{was: one, remove: []string{text}})
	if errors.Is(err, ErrNoRecord) {
		return nil
	}
	return err
}

// quote writes a text as in a file of a domain, which some providers want.
func quote(t Type, text string) string {
	if t != TXT || strings.HasPrefix(text, `"`) {
		return text
	}
	return `"` + text + `"`
}

// nowhere is a name that no domain has, for probe.
func nowhere() string { return "_virtualfleet-" + strings.ToLower(rand.Text()) }
