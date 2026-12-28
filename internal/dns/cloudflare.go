package dns

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	cloudflareServer = "https://api.cloudflare.com/client/v4"
	// cloudflareNote tells the owner of the domain who made a record.
	cloudflareNote = "VirtualFleet"
	// accountToken starts a token that belongs to an account, and not to a person.
	accountToken = "cfat_"
	// noRecord is the ID of no record.
	noRecord = "00000000000000000000000000000000"
	fullZone = "full" // Cloudflare is where its records are written
	zonePage = 50     // the most that Cloudflare gives at once
	namePage = 100
	maxPages = 100
)

var cloudflareDriver = driver{
	name: "Cloudflare",
	keys: []key{{"token", func(a *Account) *string { return &a.Token }}},
	page: cloudflarePage,
	open: func(a Account, server string) Provider {
		return &cloudflare{
			caller: newCaller("Cloudflare", cmp.Or(server, cloudflareServer), explainCloudflare),
			token:  a.Token, zones: map[string]string{},
		}
	},
}

// cloudflarePage opens the form of a token with the two rights that VirtualFleet
// needs. The address cannot choose the domains: the person does it there.
func cloudflarePage(string, ...string) string {
	return "https://dash.cloudflare.com/profile/api-tokens?permissionGroupKeys=" +
		url.QueryEscape(`[{"key":"zone","type":"read"},{"key":"dns","type":"edit"}]`) + "&accountId=*&zoneId=all&name=VirtualFleet"
}

type cloudflare struct {
	caller
	token string

	mu    sync.Mutex
	zones map[string]string // the ID of a domain
}

type cloudflareError struct {
	Message string            `json:"message"`
	Chain   []cloudflareError `json:"error_chain"`
}

func explainCloudflare(resp *http.Response, answer io.Reader) error {
	var said struct {
		Errors []cloudflareError `json:"errors"`
	}
	_ = json.NewDecoder(answer).Decode(&said) // the status is enough
	var all []string
	for _, e := range said.Errors {
		all = append(all, e.Message)
		for _, why := range e.Chain {
			all = append(all, why.Message)
		}
	}
	message := quoted(strings.Join(all, ", "))
	about := func(text string) bool { return strings.Contains(strings.ToLower(message), text) }
	out := &refusal{status: resp.StatusCode}
	switch {
	case about("invalid access token"), about("invalid api token"), about("invalid request headers"):
		out.err = invalid("Cloudflare does not know this token: check it, it may also have expired or been deleted")
	case resp.StatusCode == http.StatusUnauthorized, resp.StatusCode == http.StatusForbidden:
		// It says the same of a token that has ended and of one that lacks a right.
		out.rights = true
		out.err = invalid("Cloudflare refuses this token here (%s): it needs the rights Zone Read and DNS Edit on the domain, and must not have expired", message)
	default:
		out.err = refused("Cloudflare", resp, message)
	}
	return out
}

func (c *cloudflare) call(ctx context.Context, method, path string, body, into any) error {
	var data []byte
	if body != nil {
		var err error
		if data, err = json.Marshal(body); err != nil {
			return err
		}
	}
	return c.send(ctx, method, path, data, into, func(req *http.Request) { req.Header.Set("Authorization", "Bearer "+c.token) })
}

type cloudflareZone struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Servers []string `json:"name_servers"`
	Vanity  []string `json:"vanity_name_servers"`
	Account struct {
		ID string `json:"id"`
	} `json:"account"`
}

// listed reads every page of a list.
func listed[T any](ctx context.Context, c *cloudflare, path string, query url.Values, perPage int) ([]T, error) {
	query.Set("per_page", fmt.Sprint(perPage))
	var out []T
	for page := 1; page <= maxPages; page++ {
		query.Set("page", fmt.Sprint(page))
		var answer struct {
			Result []T `json:"result"`
		}
		if err := c.call(ctx, http.MethodGet, path+"?"+query.Encode(), nil, &answer); err != nil {
			return nil, err
		}
		out = append(out, answer.Result...)
		if len(answer.Result) < perPage {
			break
		}
	}
	return out, nil
}

// Domains implements Provider. It leaves out those whose records are written
// somewhere else than at Cloudflare.
func (c *cloudflare) Domains(ctx context.Context) ([]string, time.Time, error) {
	zones, err := listed[cloudflareZone](ctx, c, "/zones", url.Values{}, zonePage)
	if err != nil {
		return nil, time.Time{}, err
	}
	var out []string
	account := ""
	for _, z := range zones {
		account = z.Account.ID
		if z.Type == fullZone {
			out = append(out, strings.ToLower(z.Name))
		}
	}
	slices.Sort(out)
	return slices.Compact(out), c.expiration(ctx, account), nil
}

// expiration returns when the token ends, if Cloudflare tells it.
func (c *cloudflare) expiration(ctx context.Context, account string) time.Time {
	path := "/user/tokens/verify"
	if strings.HasPrefix(c.token, accountToken) {
		if account == "" {
			return time.Time{}
		}
		path = "/accounts/" + url.PathEscape(account) + "/tokens/verify"
	}
	var answer struct {
		Result struct {
			Expires time.Time `json:"expires_on"`
		} `json:"result"`
	}
	if err := c.call(ctx, http.MethodGet, path, nil, &answer); err != nil {
		return time.Time{} // the token has just worked: this is only for information
	}
	return answer.Result.Expires.UTC()
}

func (c *cloudflare) find(ctx context.Context, domain string) (cloudflareZone, error) {
	zones, err := listed[cloudflareZone](ctx, c, "/zones", url.Values{"name": {domain}}, zonePage)
	if err != nil {
		return cloudflareZone{}, err
	}
	i := slices.IndexFunc(zones, func(z cloudflareZone) bool { return strings.EqualFold(z.Name, domain) })
	if i < 0 {
		return cloudflareZone{}, instance.Errorf(instance.CodeNotFound, "this Cloudflare token does not open the domain %s", domain)
	}
	return zones[i], nil
}

// Check implements Provider.
func (c *cloudflare) Check(ctx context.Context, domain string) error {
	z, err := c.find(ctx, domain)
	if err != nil {
		return err
	}
	if z.Type != fullZone {
		return invalid("the records of %s are not written at Cloudflare, which only follows another provider for it", domain)
	}
	records := "/zones/" + url.PathEscape(z.ID) + "/dns_records"
	if err := c.call(ctx, http.MethodGet, records+"?per_page=1", nil, nil); err != nil {
		return err
	}
	// A token cannot tell its rights. To change nothing in a record that does not
	// exist is refused in another way when it may not write.
	err = c.call(ctx, http.MethodPatch, records+"/"+noRecord, struct{}{}, nil)
	var r *refusal
	if err == nil || errors.As(err, &r) && !r.rights && r.status/100 == 4 && r.status != http.StatusTooManyRequests {
		return nil
	}
	return err
}

// Servers implements Provider.
func (c *cloudflare) Servers(ctx context.Context, domain string) ([]string, error) {
	z, err := c.find(ctx, domain)
	var out []string
	for _, server := range slices.Concat(z.Servers, z.Vanity) {
		out = append(out, strings.ToLower(strings.TrimSuffix(server, ".")))
	}
	return out, err
}

// records is where the records of a domain are.
func (c *cloudflare) records(ctx context.Context, domain string) (string, error) {
	c.mu.Lock()
	id := c.zones[domain]
	c.mu.Unlock()
	if id == "" {
		z, err := c.find(ctx, domain)
		if err != nil {
			return "", err
		}
		id = z.ID
		c.mu.Lock()
		c.zones[domain] = id
		c.mu.Unlock()
	}
	return "/zones/" + url.PathEscape(id) + "/dns_records", nil
}

// forget looks at a refusal about a domain, which may have been taken out of
// Cloudflare and put back with another ID: the next request asks for it again.
func (c *cloudflare) forget(domain string, err error) error {
	if statusOf(err)/100 == 4 {
		c.mu.Lock()
		delete(c.zones, domain)
		c.mu.Unlock()
	}
	return err
}

// onRecord sends a request about one record. It only returns ErrNoRecord when the
// domain is still there: a domain that the token no longer opens proves nothing.
func (c *cloudflare) onRecord(ctx context.Context, method, domain, id string, body, into any) error {
	records, err := c.records(ctx, domain)
	if err != nil {
		return err
	}
	err = c.forget(domain, c.call(ctx, method, records+"/"+url.PathEscape(id), body, into))
	if statusOf(err) != http.StatusNotFound {
		return err
	}
	if _, err := c.records(ctx, domain); err != nil {
		return err
	}
	return ErrNoRecord
}

// cloudflareLine is a record, as Cloudflare describes it. A change leaves what it
// does not say: the owner may have turned the proxy on, or written a comment.
type cloudflareLine struct {
	ID      string `json:"id,omitempty"`
	Type    Type   `json:"type"`
	Name    string `json:"name"` // with the domain
	Content string `json:"content"`
	TTL     int    `json:"ttl,omitempty"`
	Proxied *bool  `json:"proxied,omitempty"`
	Comment string `json:"comment,omitempty"`
}

func (l cloudflareLine) record(domain string) Record {
	name, _ := Split(strings.ToLower(l.Name), domain)
	return Record{ID: l.ID, Name: name, Type: l.Type, Value: l.Content, TTL: l.TTL}
}

func toCloudflare(domain string, r Record) cloudflareLine {
	out := cloudflareLine{Type: r.Type, Name: Join(r.Name, domain), Content: r.Value}
	if r.Type == TXT {
		out.Content = `"` + strings.Trim(r.Value, `"`) + `"`
	}
	return out
}

// Find implements Provider.
func (c *cloudflare) Find(ctx context.Context, domain, name string, types ...Type) ([]Record, error) {
	records, err := c.records(ctx, domain)
	if err != nil {
		return nil, err
	}
	lines, err := listed[cloudflareLine](ctx, c, records, url.Values{"name": {Join(name, domain)}}, namePage)
	if err != nil {
		return nil, c.forget(domain, err)
	}
	var out []Record
	for _, l := range lines {
		if r := l.record(domain); strings.EqualFold(l.Name, Join(name, domain)) && slices.Contains(types, r.Type) {
			out = append(out, r)
		}
	}
	return out, nil
}

type cloudflareAnswer struct {
	Result cloudflareLine `json:"result"`
}

// Get implements Provider.
func (c *cloudflare) Get(ctx context.Context, domain, id string) (Record, error) {
	var got cloudflareAnswer
	if err := c.onRecord(ctx, http.MethodGet, domain, id, nil, &got); err != nil {
		return Record{}, err
	}
	return got.Result.record(domain), nil
}

// Create implements Provider. The name leads to the address itself, and not to
// the proxy of Cloudflare.
func (c *cloudflare) Create(ctx context.Context, domain string, r Record) (Record, error) {
	records, err := c.records(ctx, domain)
	if err != nil {
		return Record{}, err
	}
	l := toCloudflare(domain, r)
	l.TTL, l.Proxied, l.Comment = r.TTL, new(false), cloudflareNote
	var made cloudflareAnswer
	if err := c.forget(domain, c.call(ctx, http.MethodPost, records, l, &made)); err != nil {
		return Record{}, err
	}
	r.ID = made.Result.ID
	return r, nil
}

// Update implements Provider.
func (c *cloudflare) Update(ctx context.Context, domain string, r Record) error {
	return c.onRecord(ctx, http.MethodPatch, domain, r.ID, toCloudflare(domain, r), nil)
}

// Delete implements Provider.
func (c *cloudflare) Delete(ctx context.Context, domain, id string) error {
	err := c.onRecord(ctx, http.MethodDelete, domain, id, nil, nil)
	if errors.Is(err, ErrNoRecord) {
		return nil
	}
	return err
}
