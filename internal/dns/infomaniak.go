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
	infomaniakServer = "https://api.infomaniak.com"
	infomaniakPage   = 100
)

var infomaniakDriver = driver{
	name: "Infomaniak",
	keys: []key{tokenKey},
	page: func(string, ...string) string { return "https://manager.infomaniak.com/v3/ng/profile/user/token/list" },
	advice: func([]string) string {
		return "Create a token with the scopes domain:read, dns:read and dns:write only. " +
			"It opens all the domains that you manage: Infomaniak cannot limit it to some of them"
	},
	open: func(a Account, server string) Provider {
		i := &infomaniak{newCaller("Infomaniak", cmp.Or(server, infomaniakServer), explainer("Infomaniak", "token",
			"it needs the scopes domain:read, dns:read and dns:write", fields("error.description", "error.code")))}
		i.sign = bearer(a.Token)
		return i
	},
}

type infomaniak struct{ caller }

type infomaniakAnswer[T any] struct {
	Data T `json:"data"`
}

// Domains implements Provider. Infomaniak does not tell when the token ends.
func (i *infomaniak) Domains(ctx context.Context) ([]string, time.Time, error) {
	var out []string
	for page := 1; page <= maxPages; page++ {
		var got infomaniakAnswer[[]struct {
			Name string `json:"name"`
		}]
		query := url.Values{"page": {strconv.Itoa(page)}, "per_page": {strconv.Itoa(infomaniakPage)}}
		if err := i.call(ctx, http.MethodGet, "/2/domains/domains?"+query.Encode(), nil, &got); err != nil {
			return nil, time.Time{}, err
		}
		for _, d := range got.Data {
			out = append(out, strings.ToLower(d.Name))
		}
		if len(got.Data) < infomaniakPage {
			break
		}
	}
	slices.Sort(out)
	return slices.Compact(out), time.Time{}, nil
}

func infomaniakZone(domain string) string { return "/2/zones/" + url.PathEscape(domain) }

// Check implements Provider. No record has the ID 0.
func (i *infomaniak) Check(ctx context.Context, domain string) error {
	if _, err := i.Servers(ctx, domain); err != nil {
		return err
	}
	return i.probe(ctx, http.MethodDelete, infomaniakZone(domain)+"/records/0", nil)
}

// Servers implements Provider.
func (i *infomaniak) Servers(ctx context.Context, domain string) ([]string, error) {
	var got infomaniakAnswer[struct {
		Servers []string `json:"nameservers"`
	}]
	err := i.call(ctx, http.MethodGet, infomaniakZone(domain), nil, &got)
	var out []string
	for _, name := range got.Data.Servers {
		out = append(out, serverName(name))
	}
	return out, noZone(err, "Infomaniak", domain)
}

type infomaniakLine struct {
	ID     int64  `json:"id,omitempty"`
	Source string `json:"source,omitempty"`
	Type   Type   `json:"type,omitempty"`
	Target string `json:"target"`
	TTL    int    `json:"ttl"`
}

const infomaniakApex = "."

func (l infomaniakLine) record(domain string) Record {
	name := fromApex(strings.TrimSuffix(l.Source, "."))
	if short, inside := Split(name, domain); inside {
		name = short
	}
	return Record{ID: strconv.FormatInt(l.ID, 10), Name: name, Type: l.Type, Value: l.Target, TTL: l.TTL}
}

// Find implements Provider.
func (i *infomaniak) Find(ctx context.Context, domain, name string, types ...Type) ([]Record, error) {
	query := url.Values{}
	if name != "" {
		query.Set("filter[source]", name)
	}
	for _, t := range types {
		query.Add("filter[types][]", string(t))
	}
	var got infomaniakAnswer[[]infomaniakLine]
	if err := i.call(ctx, http.MethodGet, infomaniakZone(domain)+"/records?"+query.Encode(), nil, &got); err != nil {
		return nil, noZone(err, "Infomaniak", domain)
	}
	var out []Record
	for _, l := range got.Data {
		if r := l.record(domain); strings.EqualFold(r.Name, name) && slices.Contains(types, r.Type) {
			out = append(out, r)
		}
	}
	return out, nil
}

// onRecord returns ErrNoRecord only when the domain is still there.
func (i *infomaniak) onRecord(ctx context.Context, method, domain, id string, body, into any) error {
	err := i.call(ctx, method, infomaniakZone(domain)+"/records/"+url.PathEscape(id), body, into)
	if statusOf(err) != http.StatusNotFound {
		return err
	}
	if _, err := i.Servers(ctx, domain); err != nil {
		return err
	}
	return ErrNoRecord
}

// Get implements Provider.
func (i *infomaniak) Get(ctx context.Context, domain, id string) (Record, error) {
	var got infomaniakAnswer[infomaniakLine]
	if err := i.onRecord(ctx, http.MethodGet, domain, id, nil, &got); err != nil {
		return Record{}, err
	}
	return got.Data.record(domain), nil
}

// Create implements Provider.
func (i *infomaniak) Create(ctx context.Context, domain string, r Record) (Record, error) {
	var made infomaniakAnswer[infomaniakLine]
	l := infomaniakLine{Source: cmp.Or(r.Name, infomaniakApex), Type: r.Type, Target: r.Value, TTL: r.TTL}
	if err := i.call(ctx, http.MethodPost, infomaniakZone(domain)+"/records", l, &made); err != nil {
		return Record{}, noZone(err, "Infomaniak", domain)
	}
	r.ID = strconv.FormatInt(made.Data.ID, 10)
	return r, nil
}

// Update implements Provider.
func (i *infomaniak) Update(ctx context.Context, domain string, r Record) (Record, error) {
	return r, i.onRecord(ctx, http.MethodPut, domain, r.ID, infomaniakLine{Target: r.Value, TTL: r.TTL}, nil)
}

// Delete implements Provider.
func (i *infomaniak) Delete(ctx context.Context, domain, id string) error {
	err := i.onRecord(ctx, http.MethodDelete, domain, id, nil, nil)
	if errors.Is(err, ErrNoRecord) {
		return nil
	}
	return err
}
