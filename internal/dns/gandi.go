package dns

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	gandiServer = "https://api.gandi.net/v5/livedns"
	gandiPage   = 100
	gandiTTL    = 300 // the least that it takes
)

var gandiDriver = driver{
	name: "Gandi",
	keys: []key{tokenKey},
	page: func(string, ...string) string { return "https://admin.gandi.net/organizations/account/pat" },
	advice: func(domains []string) string {
		return "Create a personal access token, limit it to " + list(domains, "and") +
			" and give it the right to manage the technical configuration of the domains. It always ends: note the date"
	},
	open: func(a Account, server string) Provider {
		g := &gandi{caller: newCaller("Gandi", cmp.Or(server, gandiServer), explainer("Gandi", "token",
			"it needs the right to manage the technical configuration of the domain, and must not have expired", fields("message", "cause")))}
		g.sign = bearer(a.Token)
		g.of = g
		return g
	},
}

type gandi struct {
	caller
	sets
}

func gandiDomain(domain string) string { return "/domains/" + url.PathEscape(domain) }

func gandiSetPath(domain, name string, t Type) string {
	return gandiDomain(domain) + "/records/" + url.PathEscape(toApex(name)) + "/" + url.PathEscape(string(t))
}

// Domains implements Provider. Gandi does not tell when the token ends.
func (g *gandi) Domains(ctx context.Context) ([]string, time.Time, error) {
	var out []string
	for page := 1; page <= maxPages; page++ {
		var list []struct {
			Name string `json:"fqdn"`
		}
		query := url.Values{"page": {strconv.Itoa(page)}, "per_page": {strconv.Itoa(gandiPage)}}
		if err := g.call(ctx, http.MethodGet, "/domains?"+query.Encode(), nil, &list); err != nil {
			return nil, time.Time{}, err
		}
		for _, d := range list {
			out = append(out, strings.ToLower(d.Name))
		}
		if len(list) < gandiPage {
			break
		}
	}
	slices.Sort(out)
	return slices.Compact(out), time.Time{}, nil
}

// Check implements Provider.
func (g *gandi) Check(ctx context.Context, domain string) error {
	if err := g.call(ctx, http.MethodGet, gandiDomain(domain), nil, nil); err != nil {
		return noZone(err, "Gandi", domain)
	}
	return g.probe(ctx, http.MethodDelete, gandiSetPath(domain, nowhere(), TXT), nil)
}

// Servers implements Provider.
func (g *gandi) Servers(ctx context.Context, domain string) ([]string, error) {
	var out []string
	err := g.call(ctx, http.MethodGet, gandiDomain(domain)+"/nameservers", nil, &out)
	for i, name := range out {
		out[i] = serverName(name)
	}
	return out, err
}

type gandiSet struct {
	Name   string   `json:"rrset_name"`
	Type   Type     `json:"rrset_type"`
	TTL    int      `json:"rrset_ttl"`
	Values []string `json:"rrset_values"`
}

func (g *gandi) read(ctx context.Context, domain, name string, _ []Type) ([]set, error) {
	var got []gandiSet
	err := g.call(ctx, http.MethodGet, gandiDomain(domain)+"/records/"+url.PathEscape(toApex(name)), nil, &got)
	if statusOf(err) == http.StatusNotFound { // the name or the domain
		return nil, g.call(ctx, http.MethodGet, gandiDomain(domain), nil, nil)
	}
	var out []set
	for _, s := range got {
		out = append(out, withAlias(set{Name: fromApex(s.Name), Type: s.Type, TTL: s.TTL, Values: s.Values}))
	}
	return out, err
}

// withAlias shows an ALIAS, which some providers have for the domain itself, as
// the CNAME that it replaces.
func withAlias(s set) set {
	if s.Type == alias {
		s.Type, s.Special, s.Values = CNAME, "alias of "+strings.Join(s.Values, ", "), nil
	}
	return s
}

func (g *gandi) change(ctx context.Context, domain string, c change) error {
	path := gandiSetPath(domain, c.was.Name, c.was.Type)
	if len(c.was.Values) == 0 { // Gandi refuses when someone has just made it
		body := map[string]any{"rrset_values": quotes(c.was.Type, c.add), "rrset_ttl": max(c.was.TTL, gandiTTL)}
		return g.call(ctx, http.MethodPost, path, body, nil)
	}
	body := map[string]json.RawMessage{}
	for name, values := range map[string][]string{"add_rrset_values": quotes(c.was.Type, c.add), "remove_rrset_values": c.remove} {
		if len(values) > 0 {
			body[name], _ = json.Marshal(values)
		}
	}
	return g.call(ctx, http.MethodPatch, path, body, nil)
}

func quotes(t Type, values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		out = append(out, quote(t, v))
	}
	return out
}
