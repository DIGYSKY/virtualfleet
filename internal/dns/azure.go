package dns

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	azureServer  = "https://management.azure.com"
	azureTokens  = "https://login.microsoftonline.com" //nolint:gosec // an address
	azureVersion = "?api-version=2018-05-01"
)

var azureDriver = driver{
	name: "Azure DNS",
	keys: []key{
		{name: "tenant ID", of: func(a *Account) *string { return &a.TenantID }},
		{name: "client ID", of: func(a *Account) *string { return &a.ClientID }},
		{name: "client secret", of: func(a *Account) *string { return &a.ClientSecret }},
	},
	page: func(string, ...string) string {
		return "https://portal.azure.com/#view/Microsoft_AAD_RegisteredApps/ApplicationsListBlade"
	},
	advice: func(domains []string) string {
		return "Register an application, whose page gives the tenant ID and the client ID, and create a client secret: it is its value, not its ID. " +
			"Then, in the access control of the DNS zone of " + list(domains, "and") + ", give it the role DNS Zone Contributor. The secret ends: note the date"
	},
	open: func(a Account, server string) Provider {
		z := &azure{caller: newCaller("Azure", cmp.Or(server, azureServer), explainer("Azure", "application",
			"it needs the role DNS Zone Contributor on the DNS zone", fields("error.message", "message", "error.code", "code")))}
		z.tokens = newTokens("Azure", "this application", cmp.Or(server, azureTokens), "/"+url.PathEscape(a.TenantID)+"/oauth2/v2.0/token",
			func(time.Time) (url.Values, error) {
				return url.Values{
					"grant_type": {"client_credentials"}, "client_id": {a.ClientID}, "client_secret": {a.ClientSecret},
					"scope": {azureServer + "/.default"},
				}, nil
			})
		z.of = z
		z.zones.find = func(ctx context.Context, domain string) (string, error) {
			one, err := z.find(ctx, domain)
			return one.ID, err
		}
		return z
	},
}

type azure struct {
	caller
	sets
	tokens *tokens
	zones  zones
}

// The ID of a zone is its path, with its subscription and its group.
type azureZone struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Properties struct {
		Servers []string `json:"nameServers"`
		Type    string   `json:"zoneType"`
	} `json:"properties"`
}

func (z *azure) ask(ctx context.Context, method, path string, body, into any, more ...func(*http.Request)) error {
	return z.tokens.callWith(ctx, z.caller, method, path, body, into, more...)
}

// azureList reads every page of a list.
func azureList[T any](ctx context.Context, z *azure, path string) ([]T, error) {
	var out []T
	for range maxPages {
		var got struct {
			Value []T    `json:"value"`
			Next  string `json:"nextLink"`
		}
		if err := z.ask(ctx, http.MethodGet, path, nil, &got); err != nil {
			return nil, err
		}
		out = append(out, got.Value...)
		if got.Next == "" {
			break
		}
		next, err := url.Parse(got.Next)
		if err != nil {
			return nil, unreadable("Azure")
		}
		path = next.RequestURI() // and not its server, which would receive the token
	}
	return out, nil
}

// all lists the zones of every subscription that the application sees.
func (z *azure) all(ctx context.Context) ([]azureZone, error) {
	type subscription struct {
		ID string `json:"subscriptionId"`
	}
	subscriptions, err := azureList[subscription](ctx, z, "/subscriptions?api-version=2022-12-01")
	if err != nil {
		return nil, err
	}
	var out []azureZone
	for _, s := range subscriptions {
		list, err := azureList[azureZone](ctx, z, "/subscriptions/"+url.PathEscape(s.ID)+"/providers/Microsoft.Network/dnszones"+azureVersion)
		if err != nil {
			return nil, err
		}
		for _, one := range list {
			if one.Name = serverName(one.Name); one.Properties.Type != "Private" {
				out = append(out, one)
			}
		}
	}
	return out, nil
}

// Domains implements Provider. Azure does not tell when the secret ends.
func (z *azure) Domains(ctx context.Context) ([]string, time.Time, error) {
	list, err := z.all(ctx)
	var out []string
	for _, one := range list {
		out = append(out, one.Name)
	}
	slices.Sort(out)
	return slices.Compact(out), time.Time{}, err
}

func (z *azure) find(ctx context.Context, domain string) (azureZone, error) {
	list, err := z.all(ctx)
	if err != nil {
		return azureZone{}, err
	}
	list = slices.DeleteFunc(list, func(one azureZone) bool { return one.Name != domain })
	var ids []string
	for _, one := range list {
		ids = append(ids, one.ID)
	}
	if _, err := onlyZone("Azure", domain, ids); err != nil {
		return azureZone{}, err
	}
	return list[0], nil
}

// Check implements Provider. To remove what does not exist changes nothing.
func (z *azure) Check(ctx context.Context, domain string) error {
	if _, err := z.read(ctx, domain, "", []Type{NS}); err != nil {
		return err
	}
	return z.onSet(ctx, http.MethodDelete, domain, nowhere(), TXT, nil)
}

// Servers implements Provider.
func (z *azure) Servers(ctx context.Context, domain string) ([]string, error) {
	one, err := z.find(ctx, domain)
	var out []string
	for _, name := range one.Properties.Servers {
		out = append(out, serverName(name))
	}
	return out, err
}

func (z *azure) onSet(ctx context.Context, method, domain, name string, t Type, body any, more ...func(*http.Request)) error {
	return z.zones.on(ctx, domain, func(zone string) error {
		return z.ask(ctx, method, azureSetPath(zone, name, t), body, nil, more...)
	})
}

func azureSetPath(zone, name string, t Type) string {
	return zone + "/" + string(t) + "/" + url.PathEscape(toApex(name)) + azureVersion
}

// azureSet is what a name says for one type, in the field of this type.
type azureSet struct {
	Tag        string          `json:"etag,omitempty"`
	Properties azureProperties `json:"properties"`
}

type azureProperties struct {
	Metadata json.RawMessage `json:"metadata,omitempty"`
	TTL      int             `json:"TTL"`
	Target   *struct {
		ID string `json:"id"`
	} `json:"targetResource,omitempty"`
	A []struct {
		Address string `json:"ipv4Address"`
	} `json:"ARecords,omitempty"`
	AAAA []struct {
		Address string `json:"ipv6Address"`
	} `json:"AAAARecords,omitempty"`
	CNAME *struct {
		Name string `json:"cname"`
	} `json:"CNAMERecord,omitempty"`
	TXT []struct {
		Parts []string `json:"value"`
	} `json:"TXTRecords,omitempty"`
	NS []struct {
		Name string `json:"nsdname"`
	} `json:"NSRecords,omitempty"`
}

func (p azureProperties) values() []string {
	var out []string
	for _, r := range p.A {
		out = append(out, r.Address)
	}
	for _, r := range p.AAAA {
		out = append(out, r.Address)
	}
	if p.CNAME != nil && p.CNAME.Name != "" {
		out = append(out, p.CNAME.Name)
	}
	for _, r := range p.TXT {
		out = append(out, strings.Join(r.Parts, ""))
	}
	for _, r := range p.NS {
		out = append(out, r.Name)
	}
	return out
}

func (z *azure) read(ctx context.Context, domain, name string, types []Type) ([]set, error) {
	if types == nil {
		types = []Type{A, AAAA, CNAME, TXT}
	}
	var out []set
	err := z.zones.on(ctx, domain, func(zone string) error {
		there := false
		for _, t := range types {
			var got azureSet
			err := z.ask(ctx, http.MethodGet, azureSetPath(zone, name, t), nil, &got)
			if statusOf(err) == http.StatusNotFound { // the set or the domain
				if !there {
					if err := z.ask(ctx, http.MethodGet, zone+azureVersion, nil, nil); err != nil {
						return err
					}
				}
				there = true
				continue
			}
			if err != nil {
				return err
			}
			there = true
			one := set{Name: name, Type: t, TTL: got.Properties.TTL, Values: got.Properties.values(), tag: got.Tag, extra: got.Properties.Metadata}
			if target := got.Properties.Target; target != nil && target.ID != "" {
				one.Values, one.Special = nil, "alias of "+target.ID[strings.LastIndex(target.ID, "/")+1:]
			}
			out = append(out, one)
		}
		return nil
	})
	return out, noZone(err, "Azure", domain)
}

// change replaces the set, unless someone else has just changed it.
func (z *azure) change(ctx context.Context, domain string, c change) error {
	guard := header("If-None-Match", "*")
	if c.was.tag != "" {
		guard = header("If-Match", c.was.tag)
	}
	left := c.after()
	var err error
	if len(left) == 0 {
		err = z.onSet(ctx, http.MethodDelete, domain, c.was.Name, c.was.Type, nil, guard)
	} else {
		properties := map[string]any{"TTL": c.was.TTL}
		if given(c.was.extra) {
			properties["metadata"] = c.was.extra
		}
		var lines []any
		field, of := azureField(c.was.Type)
		for _, v := range left {
			lines = append(lines, of(v))
		}
		properties[field] = lines
		err = z.onSet(ctx, http.MethodPut, domain, c.was.Name, c.was.Type, map[string]any{"properties": properties}, guard)
	}
	if statusOf(err) == http.StatusPreconditionFailed {
		return instance.Errorf(instance.CodeUnavailable, "someone else has just changed %s at Azure: VirtualFleet will try again", Join(c.was.Name, domain))
	}
	return err
}

// azureField says how to write the values of the types that VirtualFleet writes.
func azureField(t Type) (field string, of func(string) any) {
	switch t {
	case AAAA:
		return "AAAARecords", func(v string) any { return map[string]string{"ipv6Address": v} }
	case TXT:
		return "TXTRecords", func(v string) any { return map[string][]string{"value": {v}} }
	default:
		return "ARecords", func(v string) any { return map[string]string{"ipv4Address": v} }
	}
}
