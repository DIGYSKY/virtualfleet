package dns

import (
	"cmp"
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

const hostingerServer = "https://developers.hostinger.com"

var hostingerDriver = driver{
	name: "Hostinger",
	keys: []key{tokenKey},
	page: func(string, ...string) string { return "https://hpanel.hostinger.com/profile/api" },
	advice: func([]string) string {
		return "A token of Hostinger opens the whole account, its servers and its purchases included: it cannot be limited to some domains. Give it an end date"
	},
	open: func(a Account, server string) Provider {
		h := &hostinger{caller: newCaller("Hostinger", cmp.Or(server, hostingerServer), explainer("Hostinger", "token",
			"check that it belongs to the account that has the domain", fields("message", "error")))}
		h.sign = bearer(a.Token)
		h.of = h
		return h
	},
}

type hostinger struct {
	caller
	sets
}

// Domains implements Provider. Hostinger does not tell when the token ends.
func (h *hostinger) Domains(ctx context.Context) ([]string, time.Time, error) {
	var list []struct {
		Domain string `json:"domain"` // null for one that is not chosen yet
		Status string `json:"status"`
	}
	if err := h.call(ctx, http.MethodGet, "/api/domains/v1/portfolio", nil, &list); err != nil {
		return nil, time.Time{}, err
	}
	var out []string
	for _, d := range list {
		if d.Domain != "" && d.Status == "active" {
			out = append(out, strings.ToLower(d.Domain))
		}
	}
	slices.Sort(out)
	return slices.Compact(out), time.Time{}, nil
}

func hostingerZone(domain string) string { return "/api/dns/v1/zones/" + url.PathEscape(domain) }

type hostingerSet struct {
	Name    string `json:"name"`
	Type    Type   `json:"type"`
	TTL     int    `json:"ttl"`
	Records []struct {
		Content  string `json:"content"`
		Disabled bool   `json:"is_disabled"` // it is kept, but nobody sees it
	} `json:"records"`
}

// read ignores what is disabled: it is not in the DNS. Hostinger refuses a change
// that would put it back.
func (h *hostinger) read(ctx context.Context, domain, name string, _ []Type) ([]set, error) {
	var got []hostingerSet
	if err := h.call(ctx, http.MethodGet, hostingerZone(domain), nil, &got); err != nil {
		return nil, noZone(err, "Hostinger", domain)
	}
	var out []set
	for _, s := range got {
		short, _ := Split(strings.ToLower(strings.TrimSuffix(s.Name, ".")), domain)
		if short = fromApex(short); !strings.EqualFold(short, name) {
			continue
		}
		one := set{Name: short, Type: s.Type, TTL: s.TTL}
		for _, r := range s.Records {
			if !r.Disabled {
				one.Values = append(one.Values, r.Content)
			}
		}
		if len(one.Values) > 0 {
			out = append(out, withAlias(one))
		}
	}
	return out, nil
}

// Check implements Provider. A token may do everything in its account.
func (h *hostinger) Check(ctx context.Context, domain string) error {
	_, err := h.read(ctx, domain, "", nil)
	return err
}

// Servers implements Provider. It has none when the domain does not name them.
func (h *hostinger) Servers(ctx context.Context, domain string) ([]string, error) {
	return published(ctx, h, domain)
}

type hostingerRecord struct {
	Name    string `json:"name"`
	Type    Type   `json:"type"`
	Content string `json:"content"`
	New     string `json:"new_content,omitempty"`
	TTL     int    `json:"ttl,omitempty"` // that of the set stays without it
}

// change uses the requests that touch one value. The others replace a whole set,
// or the whole domain.
func (h *hostinger) change(ctx context.Context, domain string, c change) error {
	line := hostingerRecord{Name: toApex(c.was.Name), Type: c.was.Type}
	zone := hostingerZone(domain)
	if len(c.add) == 1 && len(c.remove) == 1 {
		line.Content, line.New = c.remove[0], c.add[0]
		return h.call(ctx, http.MethodPatch, zone+"/records", line, nil)
	}
	for _, v := range c.add {
		line.Content = v
		if len(c.was.Values) == 0 {
			line.TTL = c.was.TTL
		}
		if err := h.call(ctx, http.MethodPost, zone+"/records", line, nil); err != nil {
			return err
		}
	}
	for _, v := range c.remove {
		line.Content, line.TTL = v, 0
		err := h.call(ctx, http.MethodDelete, zone, map[string]any{"filters": []hostingerRecord{line}}, nil)
		if err != nil && statusOf(err) != http.StatusNotFound { // it has just gone
			return err
		}
	}
	return nil
}
