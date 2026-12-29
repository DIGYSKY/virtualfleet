package dns

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	digitaloceanServer = "https://api.digitalocean.com/v2"
	digitaloceanPage   = 200 // the most that it gives at once
)

var digitaloceanDriver = driver{
	name: "DigitalOcean",
	keys: []key{tokenKey},
	page: func(string, ...string) string { return "https://cloud.digitalocean.com/account/api/tokens/new" },
	advice: func([]string) string {
		return "Choose \"Custom Scopes\" and only the four scopes of \"domain\": create, read, update and delete. " +
			"The token opens all the domains of the team: DigitalOcean cannot limit it to some of them"
	},
	open: func(a Account, server string) Provider {
		d := &digitalocean{newCaller("DigitalOcean", cmp.Or(server, digitaloceanServer), explainer("DigitalOcean", "token",
			"it needs the four scopes of domain: create, read, update and delete", fields("message", "id")))}
		d.sign = bearer(a.Token)
		return d
	},
}

type digitalocean struct{ caller }

// Domains implements Provider. DigitalOcean does not tell when the token ends.
func (d *digitalocean) Domains(ctx context.Context) ([]string, time.Time, error) {
	var out []string
	for page := 1; page <= maxPages; page++ {
		var got struct {
			Domains []struct {
				Name string `json:"name"`
			} `json:"domains"`
		}
		query := url.Values{"page": {strconv.Itoa(page)}, "per_page": {strconv.Itoa(digitaloceanPage)}}
		if err := d.call(ctx, http.MethodGet, "/domains?"+query.Encode(), nil, &got); err != nil {
			return nil, time.Time{}, err
		}
		for _, one := range got.Domains {
			out = append(out, strings.ToLower(one.Name))
		}
		if len(got.Domains) < digitaloceanPage {
			break
		}
	}
	slices.Sort(out)
	return slices.Compact(out), time.Time{}, nil
}

func digitaloceanRecords(domain string) string {
	return "/domains/" + url.PathEscape(domain) + "/records"
}

// Check implements Provider. No record has the ID 0, and an empty one is refused.
func (d *digitalocean) Check(ctx context.Context, domain string) error {
	if _, err := d.Servers(ctx, domain); err != nil {
		return err
	}
	records := digitaloceanRecords(domain)
	return errors.Join(
		d.probe(ctx, http.MethodPost, records, struct{}{}),
		d.probe(ctx, http.MethodPatch, records+"/0", struct{}{}),
		d.probe(ctx, http.MethodDelete, records+"/0", nil),
	)
}

// Servers implements Provider.
func (d *digitalocean) Servers(ctx context.Context, domain string) ([]string, error) {
	return published(ctx, d, domain)
}

type digitaloceanLine struct {
	ID   int64  `json:"id,omitempty"`
	Type Type   `json:"type"`
	Name string `json:"name"`
	Data string `json:"data"`
	TTL  int    `json:"ttl"`
}

type digitaloceanAnswer struct {
	Record digitaloceanLine `json:"domain_record"`
}

func (l digitaloceanLine) record() Record {
	return Record{ID: strconv.FormatInt(l.ID, 10), Name: fromApex(l.Name), Type: l.Type, Value: l.Data, TTL: l.TTL}
}

func toDigitalOcean(r Record) digitaloceanLine {
	return digitaloceanLine{Type: r.Type, Name: toApex(r.Name), Data: r.Value, TTL: r.TTL}
}

// Find implements Provider.
func (d *digitalocean) Find(ctx context.Context, domain, name string, types ...Type) ([]Record, error) {
	query := url.Values{"name": {Join(name, domain)}, "per_page": {strconv.Itoa(digitaloceanPage)}}
	var got struct {
		Records []digitaloceanLine `json:"domain_records"`
	}
	if err := d.call(ctx, http.MethodGet, digitaloceanRecords(domain)+"?"+query.Encode(), nil, &got); err != nil {
		return nil, noZone(err, "DigitalOcean", domain)
	}
	var out []Record
	for _, l := range got.Records {
		if r := l.record(); strings.EqualFold(r.Name, name) && slices.Contains(types, r.Type) {
			out = append(out, r)
		}
	}
	return out, nil
}

// onRecord returns ErrNoRecord only when the domain is still there.
func (d *digitalocean) onRecord(ctx context.Context, method, domain, id string, body, into any) error {
	err := d.call(ctx, method, digitaloceanRecords(domain)+"/"+url.PathEscape(id), body, into)
	if statusOf(err) != http.StatusNotFound {
		return err
	}
	if _, err := d.Servers(ctx, domain); err != nil {
		return err
	}
	return ErrNoRecord
}

// Get implements Provider.
func (d *digitalocean) Get(ctx context.Context, domain, id string) (Record, error) {
	var got digitaloceanAnswer
	if err := d.onRecord(ctx, http.MethodGet, domain, id, nil, &got); err != nil {
		return Record{}, err
	}
	return got.Record.record(), nil
}

// Create implements Provider.
func (d *digitalocean) Create(ctx context.Context, domain string, r Record) (Record, error) {
	var made digitaloceanAnswer
	if err := d.call(ctx, http.MethodPost, digitaloceanRecords(domain), toDigitalOcean(r), &made); err != nil {
		return Record{}, noZone(err, "DigitalOcean", domain)
	}
	if made.Record.ID == 0 {
		return Record{}, unknownRecord("DigitalOcean")
	}
	r.ID = strconv.FormatInt(made.Record.ID, 10)
	return r, nil
}

// Update implements Provider.
func (d *digitalocean) Update(ctx context.Context, domain string, r Record) (Record, error) {
	return r, d.onRecord(ctx, http.MethodPatch, domain, r.ID, toDigitalOcean(r), nil)
}

// Delete implements Provider.
func (d *digitalocean) Delete(ctx context.Context, domain, id string) error {
	err := d.onRecord(ctx, http.MethodDelete, domain, id, nil, nil)
	if errors.Is(err, ErrNoRecord) {
		return nil
	}
	return err
}
