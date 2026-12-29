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
	godaddyServer = "https://api.godaddy.com"
	godaddyPage   = 100 // the most that it gives at once
	godaddyTTL    = 600 // the least that it takes
)

var godaddyDriver = driver{
	name: "GoDaddy",
	keys: []key{tokenKey},
	page: func(string, ...string) string { return "https://developer.godaddy.com/en/personal-access-token" },
	advice: func([]string) string {
		return "Create a personal access token with the scopes domains.domain:read and domains.dns:update only. " +
			"It opens all the domains of the account: GoDaddy cannot limit it to some of them. It ends after a year at most: note the date"
	},
	open: func(a Account, server string) Provider {
		g := &godaddy{newCaller("GoDaddy", cmp.Or(server, godaddyServer), explainer("GoDaddy", "token",
			"it needs the scopes domains.domain:read and domains.dns:update, and GoDaddy must open its API to this account", fields("message", "code")))}
		g.sign = bearer(a.Token)
		return g
	},
}

type godaddy struct{ caller }

// Renames implements Renaming: GoDaddy does not promise that an ID lasts.
func (g *godaddy) Renames() {}

type godaddyLink struct {
	Rel  string `json:"rel"`
	Href string `json:"href"`
}

// Domains implements Provider. GoDaddy does not tell when the token ends.
func (g *godaddy) Domains(ctx context.Context) ([]string, time.Time, error) {
	const list = "/v3/domains/domain-names"
	query := url.Values{"lifecycleGroups": {"REGISTERED"}}
	var out []string
	for range maxPages {
		var got struct {
			Items []struct {
				Domain string `json:"domain"`
			} `json:"items"`
			Links []godaddyLink `json:"links"`
		}
		if err := g.call(ctx, http.MethodGet, list+"?"+query.Encode(), nil, &got); err != nil {
			return nil, time.Time{}, err
		}
		for _, d := range got.Items {
			out = append(out, strings.ToLower(d.Domain))
		}
		at := slices.IndexFunc(got.Links, func(l godaddyLink) bool { return l.Rel == "next" })
		if at < 0 {
			break
		}
		next, err := url.Parse(got.Links[at].Href)
		if err != nil {
			return nil, time.Time{}, unreadable("GoDaddy")
		}
		query = next.Query() // and not its server
	}
	slices.Sort(out)
	return slices.Compact(out), time.Time{}, nil
}

func godaddyRecords(domain string) string {
	return "/v3/domains/zones/" + url.PathEscape(domain) + "/dns-records"
}

// Check implements Provider.
func (g *godaddy) Check(ctx context.Context, domain string) error {
	if _, err := g.Servers(ctx, domain); err != nil {
		return err
	}
	return g.probe(ctx, http.MethodDelete, godaddyRecords(domain)+"/"+nowhere(), nil)
}

// Servers implements Provider.
func (g *godaddy) Servers(ctx context.Context, domain string) ([]string, error) {
	return published(ctx, g, domain)
}

type godaddyLine struct {
	ID   string `json:"recordId,omitempty"`
	Name string `json:"name"`
	Type Type   `json:"type"`
	Data string `json:"data"`
	TTL  int    `json:"ttl"`
}

func (l godaddyLine) record() Record {
	return Record{ID: l.ID, Name: fromApex(l.Name), Type: l.Type, Value: l.Data, TTL: l.TTL}
}

func toGoDaddy(r Record) godaddyLine {
	return godaddyLine{Name: toApex(r.Name), Type: r.Type, Data: r.Value, TTL: max(r.TTL, godaddyTTL)}
}

func (g *godaddy) records(ctx context.Context, domain string, query url.Values) ([]Record, error) {
	query.Set("pageSize", strconv.Itoa(godaddyPage))
	var out []Record
	for page := 1; page <= maxPages; page++ {
		query.Set("page", strconv.Itoa(page))
		var got struct {
			Items []godaddyLine `json:"items"`
		}
		if err := g.call(ctx, http.MethodGet, godaddyRecords(domain)+"?"+query.Encode(), nil, &got); err != nil {
			return nil, noZone(err, "GoDaddy", domain)
		}
		for _, l := range got.Items {
			out = append(out, l.record())
		}
		if len(got.Items) < godaddyPage {
			break
		}
	}
	return out, nil
}

// Find implements Provider.
func (g *godaddy) Find(ctx context.Context, domain, name string, types ...Type) ([]Record, error) {
	list, err := g.records(ctx, domain, url.Values{"name": {toApex(name)}})
	return slices.DeleteFunc(list, func(r Record) bool {
		return !strings.EqualFold(r.Name, name) || !slices.Contains(types, r.Type)
	}), err
}

// Get implements Provider. GoDaddy only gives lists.
func (g *godaddy) Get(ctx context.Context, domain, id string) (Record, error) {
	list, err := g.records(ctx, domain, url.Values{})
	if err != nil {
		return Record{}, err
	}
	return oneOf(list, id)
}

// Create implements Provider.
func (g *godaddy) Create(ctx context.Context, domain string, r Record) (Record, error) {
	var made godaddyLine
	if err := g.call(ctx, http.MethodPost, godaddyRecords(domain), toGoDaddy(r), &made); err != nil {
		return Record{}, noZone(err, "GoDaddy", domain)
	}
	if made.ID == "" {
		return Record{}, unknownRecord("GoDaddy")
	}
	r.ID = made.ID
	return r, nil
}

// onRecord returns ErrNoRecord only when the domain is still there.
func (g *godaddy) onRecord(ctx context.Context, method, domain, id string, body, into any) error {
	err := g.call(ctx, method, godaddyRecords(domain)+"/"+url.PathEscape(id), body, into)
	if statusOf(err) != http.StatusNotFound {
		return err
	}
	if _, err := g.Servers(ctx, domain); err != nil {
		return err
	}
	return ErrNoRecord
}

// Update implements Provider.
func (g *godaddy) Update(ctx context.Context, domain string, r Record) (Record, error) {
	var now godaddyLine
	err := g.onRecord(ctx, http.MethodPut, domain, r.ID, toGoDaddy(r), &now)
	r.ID = cmp.Or(now.ID, r.ID)
	return r, err
}

// Delete implements Provider.
func (g *godaddy) Delete(ctx context.Context, domain, id string) error {
	err := g.onRecord(ctx, http.MethodDelete, domain, id, nil, nil)
	if errors.Is(err, ErrNoRecord) {
		return nil
	}
	return err
}
