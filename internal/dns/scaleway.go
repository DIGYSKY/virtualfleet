package dns

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	scalewayServer = "https://api.scaleway.com/domain/v2beta1"
	scalewayPage   = 100
	scalewayNobody = "00000000-0000-0000-0000-000000000000" // the ID of no record
)

var scalewayDriver = driver{
	name: "Scaleway",
	keys: []key{{name: "secret key", of: func(a *Account) *string { return &a.Token }}},
	page: func(string, ...string) string { return "https://console.scaleway.com/iam/api-keys" },
	advice: func(domains []string) string {
		return "Create an application whose policy only has the permission set DomainsDNSFullAccess, on the project that has " +
			list(domains, "and") + ", then an API key for it. Give its secret key, not its access key"
	},
	open: func(a Account, server string) Provider {
		s := &scaleway{newCaller("Scaleway", cmp.Or(server, scalewayServer), explainer("Scaleway", "secret key",
			"it needs the permission set DomainsDNSFullAccess on the project that has the domain", fields("message", "type")))}
		s.sign = header("X-Auth-Token", a.Token)
		return s
	},
}

type scaleway struct{ caller }

// Renames implements Renaming: a change may give another ID to a record.
func (s *scaleway) Renames() {}

type scalewayZone struct {
	Domain    string   `json:"domain"`
	Subdomain string   `json:"subdomain"`
	Servers   []string `json:"ns"`
}

func (z scalewayZone) name() string { return strings.ToLower(Join(z.Subdomain, z.Domain)) }

func (s *scaleway) zones(ctx context.Context) ([]scalewayZone, error) {
	var out []scalewayZone
	for page := 1; page <= maxPages; page++ {
		var got struct {
			Zones []scalewayZone `json:"dns_zones"`
		}
		query := url.Values{"page": {strconv.Itoa(page)}, "page_size": {strconv.Itoa(scalewayPage)}}
		if err := s.call(ctx, http.MethodGet, "/dns-zones?"+query.Encode(), nil, &got); err != nil {
			return nil, err
		}
		out = append(out, got.Zones...)
		if len(got.Zones) < scalewayPage {
			break
		}
	}
	return out, nil
}

// Domains implements Provider. Scaleway does not tell when the key ends.
func (s *scaleway) Domains(ctx context.Context) ([]string, time.Time, error) {
	zones, err := s.zones(ctx)
	var out []string
	for _, z := range zones {
		out = append(out, z.name())
	}
	slices.Sort(out)
	return slices.Compact(out), time.Time{}, err
}

func scalewayRecords(domain string) string {
	return "/dns-zones/" + url.PathEscape(domain) + "/records"
}

// Check implements Provider.
func (s *scaleway) Check(ctx context.Context, domain string) error {
	if _, err := s.Find(ctx, domain, "", NS); err != nil {
		return err
	}
	body := scalewayPatch(map[string]any{"delete": map[string]string{"id": scalewayNobody}})
	return s.probe(ctx, http.MethodPatch, scalewayRecords(domain), body)
}

// Servers implements Provider.
func (s *scaleway) Servers(ctx context.Context, domain string) ([]string, error) {
	zones, err := s.zones(ctx)
	var out []string
	for _, z := range zones {
		if z.name() == domain {
			for _, name := range z.Servers {
				out = append(out, serverName(name))
			}
		}
	}
	return out, err
}

type scalewayLine struct {
	ID      string `json:"id,omitempty"`
	Name    string `json:"name"`
	Type    Type   `json:"type"`
	Data    string `json:"data"`
	TTL     int    `json:"ttl"`
	Comment string `json:"comment,omitempty"`

	// What makes the answer depend on who asks.
	Geo      json.RawMessage `json:"geo_ip_config,omitempty"`
	HTTP     json.RawMessage `json:"http_service_config,omitempty"`
	Weighted json.RawMessage `json:"weighted_config,omitempty"`
	View     json.RawMessage `json:"view_config,omitempty"`
}

func given(raw json.RawMessage) bool { return len(raw) > 0 && string(raw) != "null" }

func (l scalewayLine) record() Record {
	r := Record{ID: l.ID, Name: fromApex(l.Name), Type: l.Type, Value: l.Data, TTL: l.TTL}
	switch {
	case l.Type == alias:
		r.Type, r.Value = CNAME, "alias of "+l.Data
	case given(l.Geo), given(l.HTTP), given(l.Weighted), given(l.View):
		r.Value += " (dynamic)"
	}
	return r
}

func (s *scaleway) records(ctx context.Context, domain string, query url.Values) ([]Record, error) {
	query.Set("page_size", strconv.Itoa(scalewayPage))
	var out []Record
	for page := 1; page <= maxPages; page++ {
		query.Set("page", strconv.Itoa(page))
		var got struct {
			Records []scalewayLine `json:"records"`
		}
		if err := s.call(ctx, http.MethodGet, scalewayRecords(domain)+"?"+query.Encode(), nil, &got); err != nil {
			return nil, noZone(err, "Scaleway", domain)
		}
		for _, l := range got.Records {
			out = append(out, l.record())
		}
		if len(got.Records) < scalewayPage {
			break
		}
	}
	return out, nil
}

// Find implements Provider.
func (s *scaleway) Find(ctx context.Context, domain, name string, types ...Type) ([]Record, error) {
	query := url.Values{}
	if name != "" { // an empty one is no filter
		query.Set("name", name)
	}
	list, err := s.records(ctx, domain, query)
	return slices.DeleteFunc(list, func(r Record) bool {
		return !strings.EqualFold(r.Name, name) || !slices.Contains(types, r.Type)
	}), err
}

// Get implements Provider.
func (s *scaleway) Get(ctx context.Context, domain, id string) (Record, error) {
	list, err := s.records(ctx, domain, url.Values{"id": {id}})
	if err != nil {
		return Record{}, err
	}
	return oneOf(list, id)
}

func scalewayPatch(change map[string]any) map[string]any {
	return map[string]any{"changes": []any{change}, "return_all_records": false, "disallow_new_zone_creation": true}
}

// write returns the ID of the record that a change made.
func (s *scaleway) write(ctx context.Context, domain string, r Record, change func([]scalewayLine) map[string]any) (Record, error) {
	line := scalewayLine{Name: r.Name, Type: r.Type, Data: r.Value, TTL: r.TTL, Comment: providerNote}
	var got struct {
		Records []scalewayLine `json:"records"`
	}
	err := s.call(ctx, http.MethodPatch, scalewayRecords(domain), scalewayPatch(change([]scalewayLine{line})), &got)
	if err != nil {
		return r, noZone(err, "Scaleway", domain)
	}
	for _, l := range got.Records {
		if one := l.record(); one.Same(r) && one.ID != "" {
			r.ID = one.ID
			return r, nil
		}
	}
	found, err := s.Find(ctx, domain, r.Name, r.Type)
	if err != nil {
		return r, err
	}
	for _, one := range found {
		if one.Same(r) {
			r.ID = one.ID
		}
	}
	return r, nil
}

// Create implements Provider.
func (s *scaleway) Create(ctx context.Context, domain string, r Record) (Record, error) {
	r.ID = ""
	made, err := s.write(ctx, domain, r, func(lines []scalewayLine) map[string]any {
		return map[string]any{"add": map[string]any{"records": lines}}
	})
	if err == nil && made.ID == "" {
		return Record{}, unknownRecord("Scaleway")
	}
	return made, err
}

// Update implements Provider.
func (s *scaleway) Update(ctx context.Context, domain string, r Record) (Record, error) {
	if _, err := s.Get(ctx, domain, r.ID); err != nil {
		return r, err
	}
	return s.write(ctx, domain, r, func(lines []scalewayLine) map[string]any {
		return map[string]any{"set": map[string]any{"id": r.ID, "records": lines}}
	})
}

// Delete implements Provider.
func (s *scaleway) Delete(ctx context.Context, domain, id string) error {
	switch _, err := s.Get(ctx, domain, id); {
	case errors.Is(err, ErrNoRecord):
		return nil
	case err != nil:
		return err
	}
	body := scalewayPatch(map[string]any{"delete": map[string]string{"id": id}})
	return s.call(ctx, http.MethodPatch, scalewayRecords(domain), body, nil)
}
