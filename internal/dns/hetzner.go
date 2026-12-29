package dns

import (
	"cmp"
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	hetznerServer = "https://api.hetzner.cloud/v1"
	hetznerPage   = 50 // the most that it gives at once
	hetznerWait   = time.Second
)

var hetznerDriver = driver{
	name: "Hetzner",
	keys: []key{tokenKey},
	page: func(string, ...string) string { return "https://console.hetzner.com/projects" },
	advice: func(domains []string) string {
		return "Open the project that has " + list(domains, "and") + ", then Security and API Tokens, and create a token with the right Read & Write. " +
			"It opens the whole project, servers included: a project that only has the DNS is safer"
	},
	open: func(a Account, server string) Provider {
		h := &hetzner{caller: newCaller("Hetzner", cmp.Or(server, hetznerServer), explainer("Hetzner", "token",
			"it needs the right Read & Write", fields("error.message", "error.code")))}
		h.sign = bearer(a.Token)
		h.of = h
		return h
	},
}

type hetzner struct {
	caller
	sets
}

type hetznerZone struct {
	Name    string `json:"name"`
	Mode    string `json:"mode"`
	Servers struct {
		Assigned []string `json:"assigned"`
	} `json:"authoritative_nameservers"`
}

const hetznerPrimary = "primary" // the records are written at Hetzner

// Domains implements Provider. It leaves out those that Hetzner only copies from
// another provider. A token has no end.
func (h *hetzner) Domains(ctx context.Context) ([]string, time.Time, error) {
	var out []string
	for page := 1; page <= maxPages; page++ {
		var got struct {
			Zones []hetznerZone `json:"zones"`
		}
		query := url.Values{"page": {strconv.Itoa(page)}, "per_page": {strconv.Itoa(hetznerPage)}}
		if err := h.call(ctx, http.MethodGet, "/zones?"+query.Encode(), nil, &got); err != nil {
			return nil, time.Time{}, err
		}
		for _, z := range got.Zones {
			if z.Mode == hetznerPrimary {
				out = append(out, strings.ToLower(z.Name))
			}
		}
		if len(got.Zones) < hetznerPage {
			break
		}
	}
	slices.Sort(out)
	return slices.Compact(out), time.Time{}, nil
}

func hetznerZonePath(domain string) string { return "/zones/" + url.PathEscape(domain) }

func hetznerAction(domain, name string, t Type, action string) string {
	return hetznerZonePath(domain) + "/rrsets/" + url.PathEscape(toApex(name)) + "/" + url.PathEscape(string(t)) + "/actions/" + action
}

func (h *hetzner) zone(ctx context.Context, domain string) (hetznerZone, error) {
	var got struct {
		Zone hetznerZone `json:"zone"`
	}
	err := h.call(ctx, http.MethodGet, hetznerZonePath(domain), nil, &got)
	return got.Zone, noZone(err, "Hetzner", domain)
}

// Check implements Provider.
func (h *hetzner) Check(ctx context.Context, domain string) error {
	z, err := h.zone(ctx, domain)
	if err != nil {
		return err
	}
	if z.Mode != hetznerPrimary {
		return invalid("the records of %s are not written at Hetzner, which only copies them from another provider", domain)
	}
	return h.probe(ctx, http.MethodPost, hetznerAction(domain, nowhere(), TXT, "remove_records"), hetznerRecords(TXT, []string{"none"}))
}

// Servers implements Provider.
func (h *hetzner) Servers(ctx context.Context, domain string) ([]string, error) {
	z, err := h.zone(ctx, domain)
	var out []string
	for _, name := range z.Servers.Assigned {
		out = append(out, serverName(name))
	}
	return out, err
}

type hetznerRecord struct {
	Value   string `json:"value"`
	Comment string `json:"comment,omitempty"`
}

func hetznerRecords(t Type, values []string) map[string]any {
	records := []hetznerRecord{}
	for _, v := range values {
		records = append(records, hetznerRecord{Value: quote(t, v)})
	}
	return map[string]any{"records": records}
}

func (h *hetzner) read(ctx context.Context, domain, name string, types []Type) ([]set, error) {
	query := url.Values{"name": {toApex(name)}, "per_page": {strconv.Itoa(hetznerPage)}}
	for _, t := range types {
		query.Add("type", string(t))
	}
	var got struct {
		Sets []struct {
			Name    string          `json:"name"`
			Type    Type            `json:"type"`
			TTL     int             `json:"ttl"` // null when it is that of the domain
			Records []hetznerRecord `json:"records"`
		} `json:"rrsets"`
	}
	err := h.call(ctx, http.MethodGet, hetznerZonePath(domain)+"/rrsets?"+query.Encode(), nil, &got)
	var out []set
	for _, s := range got.Sets {
		one := set{Name: fromApex(s.Name), Type: s.Type, TTL: s.TTL}
		for _, r := range s.Records {
			one.Values = append(one.Values, r.Value)
		}
		out = append(out, one)
	}
	return out, noZone(err, "Hetzner", domain)
}

// change adds before it removes: the name always leads somewhere.
func (h *hetzner) change(ctx context.Context, domain string, c change) error {
	if len(c.add) > 0 {
		body := hetznerRecords(c.was.Type, c.add)
		for i := range c.add {
			body["records"].([]hetznerRecord)[i].Comment = providerNote
		}
		if len(c.was.Values) == 0 { // else, it must be that of the set
			body["ttl"] = c.was.TTL
		}
		if err := h.act(ctx, hetznerAction(domain, c.was.Name, c.was.Type, "add_records"), body); err != nil {
			return err
		}
	}
	if len(c.remove) == 0 {
		return nil
	}
	return h.act(ctx, hetznerAction(domain, c.was.Name, c.was.Type, "remove_records"), hetznerRecords(c.was.Type, c.remove))
}

type hetznerActed struct {
	Action struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
		Error  struct {
			Message string `json:"message"`
		} `json:"error"`
	} `json:"action"`
}

// act waits for the end of what it starts.
func (h *hetzner) act(ctx context.Context, path string, body any) error {
	var got hetznerActed
	if err := h.call(ctx, http.MethodPost, path, body, &got); err != nil {
		return err
	}
	for {
		switch got.Action.Status {
		case "success":
			return nil
		case "error":
			return instance.Errorf(instance.CodeUnavailable, "Hetzner could not make the change: %s", quoted(got.Action.Error.Message))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(hetznerWait):
		}
		if err := h.call(ctx, http.MethodGet, "/zones/actions/"+strconv.FormatInt(got.Action.ID, 10), nil, &got); err != nil {
			return err
		}
	}
}
