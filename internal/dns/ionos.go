package dns

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	ionosServer = "https://api.hosting.ionos.com/dns/v1"
	ionosNative = "NATIVE" // IONOS is where its records are written
)

var ionosDriver = driver{
	name: "IONOS",
	keys: []key{
		{name: "public prefix", of: func(a *Account) *string { return &a.KeyPrefix }},
		{name: "secret", of: func(a *Account) *string { return &a.KeySecret }},
	},
	page: func(string, ...string) string { return "https://developer.hosting.ionos.com/keys" },
	advice: func([]string) string {
		return "A key of IONOS opens the whole account: it cannot be limited to some domains. It has two parts, the public prefix and the secret"
	},
	open: func(a Account, server string) Provider {
		i := &ionos{caller: newCaller("IONOS", cmp.Or(server, ionosServer), explainIONOS)}
		i.sign = header("X-API-Key", a.KeyPrefix+"."+a.KeySecret)
		i.zones.find = func(ctx context.Context, domain string) (string, error) {
			z, err := i.find(ctx, domain)
			return z.ID, err
		}
		return i
	},
}

type ionos struct {
	caller
	zones zones
}

func explainIONOS(resp *http.Response, answer io.Reader) error {
	type problem struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	// The API gives a list, and what stands before it only one.
	text, _ := io.ReadAll(answer) // the status is enough
	var all []problem
	if json.Unmarshal(text, &all) != nil {
		var one problem
		_ = json.Unmarshal(text, &one)
		all = []problem{one}
	}
	var said []string
	for _, p := range all {
		said = append(said, cmp.Or(p.Message, p.Code))
	}
	message := quoted(strings.Join(said, ", "))
	out := &refusal{status: resp.StatusCode}
	switch {
	case resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusForbidden:
		out.err = refused("IONOS", resp, message)
	case strings.Contains(strings.ToLower(message), "invalid"):
		out.err = invalid("IONOS does not know this key: check its public prefix and its secret, it may also have been deleted")
	default:
		out.rights = true
		out.err = invalid("IONOS refuses this key here (%s): check that it belongs to the account that has the domain", message)
	}
	return out
}

type ionosZone struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

func (i *ionos) list(ctx context.Context) (out []ionosZone, err error) {
	return out, i.call(ctx, http.MethodGet, "/zones", nil, &out)
}

// Domains implements Provider. It leaves out those that IONOS only copies from
// another provider. A key has no end.
func (i *ionos) Domains(ctx context.Context) ([]string, time.Time, error) {
	list, err := i.list(ctx)
	if err != nil {
		return nil, time.Time{}, err
	}
	var out []string
	for _, z := range list {
		if z.Type == ionosNative {
			out = append(out, strings.ToLower(z.Name))
		}
	}
	slices.Sort(out)
	return slices.Compact(out), time.Time{}, nil
}

func (i *ionos) find(ctx context.Context, domain string) (ionosZone, error) {
	list, err := i.list(ctx)
	if err != nil {
		return ionosZone{}, err
	}
	at := slices.IndexFunc(list, func(z ionosZone) bool { return strings.EqualFold(z.Name, domain) })
	if at < 0 {
		return ionosZone{}, instance.Errorf(instance.CodeNotFound, "this IONOS account has no DNS zone for %s", domain)
	}
	return list[at], nil
}

// Check implements Provider. A key has no rights of its own: it may do everything
// in its account.
func (i *ionos) Check(ctx context.Context, domain string) error {
	z, err := i.find(ctx, domain)
	if err != nil {
		return err
	}
	if z.Type != ionosNative {
		return invalid("the records of %s are not written at IONOS, which only copies them from another provider", domain)
	}
	return i.call(ctx, http.MethodGet, ionosZonePath(z.ID)+"?recordType=NS", nil, nil)
}

// Servers implements Provider.
func (i *ionos) Servers(ctx context.Context, domain string) ([]string, error) {
	return published(ctx, i, domain)
}

func ionosZonePath(zone string) string { return "/zones/" + url.PathEscape(zone) }

// ionosLine is a record, as IONOS describes it.
type ionosLine struct {
	ID       string `json:"id,omitempty"`
	Name     string `json:"name,omitempty"` // with the domain
	Type     Type   `json:"type,omitempty"`
	Content  string `json:"content"`
	TTL      int    `json:"ttl,omitempty"`
	Disabled bool   `json:"disabled"` // it is kept, but nobody sees it
}

func (l ionosLine) record(domain string) Record {
	name, _ := Split(strings.ToLower(strings.TrimSuffix(l.Name, ".")), domain)
	return Record{ID: l.ID, Name: name, Type: l.Type, Value: l.Content, TTL: l.TTL}
}

// Find implements Provider. A disabled record is not in the DNS: the name is free.
func (i *ionos) Find(ctx context.Context, domain, name string, types ...Type) ([]Record, error) {
	kinds := make([]string, 0, len(types))
	for _, t := range types {
		kinds = append(kinds, string(t))
	}
	query := url.Values{"recordName": {Join(name, domain)}, "recordType": {strings.Join(kinds, ",")}}
	var got struct {
		Records []ionosLine `json:"records"`
	}
	err := i.zones.on(ctx, domain, func(zone string) error {
		return i.call(ctx, http.MethodGet, ionosZonePath(zone)+"?"+query.Encode(), nil, &got)
	})
	if err != nil {
		return nil, err
	}
	var out []Record
	for _, l := range got.Records {
		if r := l.record(domain); !l.Disabled && strings.EqualFold(r.Name, name) && slices.Contains(types, r.Type) {
			out = append(out, r)
		}
	}
	return out, nil
}

// onRecord sends a request about one record.
func (i *ionos) onRecord(ctx context.Context, method, domain, id string, body, into any) error {
	return i.zones.onRecord(ctx, domain, func(zone string) error {
		return i.call(ctx, method, ionosZonePath(zone)+"/records/"+url.PathEscape(id), body, into)
	})
}

// Get implements Provider. The value of a record that was disabled says it: it is
// then not the one that VirtualFleet wrote.
func (i *ionos) Get(ctx context.Context, domain, id string) (Record, error) {
	var l ionosLine
	if err := i.onRecord(ctx, http.MethodGet, domain, id, nil, &l); err != nil {
		return Record{}, err
	}
	r := l.record(domain)
	if l.Disabled {
		r.Value += " (disabled)"
	}
	return r, nil
}

// Create implements Provider.
func (i *ionos) Create(ctx context.Context, domain string, r Record) (Record, error) {
	var made []ionosLine
	err := i.zones.on(ctx, domain, func(zone string) error {
		body := []ionosLine{{Name: Join(r.Name, domain), Type: r.Type, Content: r.Value, TTL: r.TTL}}
		return i.call(ctx, http.MethodPost, ionosZonePath(zone)+"/records", body, &made)
	})
	if err != nil {
		return Record{}, err
	}
	if len(made) != 1 || made[0].ID == "" {
		return Record{}, unknownRecord("IONOS")
	}
	r.ID = made[0].ID
	return r, nil
}

// Update implements Provider. It also puts a record that was disabled back online.
func (i *ionos) Update(ctx context.Context, domain string, r Record) (Record, error) {
	return r, i.onRecord(ctx, http.MethodPut, domain, r.ID, ionosLine{Content: r.Value, TTL: r.TTL}, nil)
}

// Delete implements Provider.
func (i *ionos) Delete(ctx context.Context, domain, id string) error {
	err := i.onRecord(ctx, http.MethodDelete, domain, id, nil, nil)
	if errors.Is(err, ErrNoRecord) {
		return nil
	}
	return err
}
