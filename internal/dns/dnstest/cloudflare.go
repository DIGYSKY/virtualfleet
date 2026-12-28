package dnstest

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/dns"
)

// Cloudflare is a fake one. Its answers to a wrong token are those of the real one
// in December 2026.
type Cloudflare struct {
	Host

	readOnly bool
	expires  string
	hidden   map[string]bool // domains that the token no longer opens
	kinds    map[string]string
	extra    map[string]cloudflareExtra // by ID of the record
}

type cloudflareExtra struct {
	proxied bool
	comment string
}

type cloudflareLine struct {
	ID      string   `json:"id"`
	Type    dns.Type `json:"type"`
	Name    string   `json:"name"`
	Content string   `json:"content"`
	TTL     int      `json:"ttl"`
	Proxied bool     `json:"proxied"`
	Comment string   `json:"comment"`
}

// NewCloudflare starts a Cloudflare that has these domains, with a token that opens
// them.
func NewCloudflare(t testing.TB, domains ...string) *Cloudflare {
	t.Helper()
	c := &Cloudflare{hidden: map[string]bool{}, kinds: map[string]string{}, extra: map[string]cloudflareExtra{}}
	c.start(t, c, dns.Account{Kind: dns.Cloudflare, Token: "cfut_token"}, "%032x", domains)
	return c
}

// SetReadOnly takes the right to change the records away from the token.
func (c *Cloudflare) SetReadOnly() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.readOnly = true
}

// SetExpiration changes when the token ends.
func (c *Cloudflare) SetExpiration(at string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.expires = at
}

// Hide closes a domain to the token.
func (c *Cloudflare) Hide(domain string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.hidden[domain] = true
}

// SetType makes a domain "partial" or "secondary", instead of "full".
func (c *Cloudflare) SetType(domain, kind string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.kinds[domain] = kind
}

// Dress turns the proxy of a record on and writes a comment, as its owner can do.
func (c *Cloudflare) Dress(id, comment string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.extra[id] = cloudflareExtra{true, comment}
}

// Look tells whether a record goes through the proxy, and its comment.
func (c *Cloudflare) Look(id string) (proxied bool, comment string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.extra[id].proxied, c.extra[id].comment
}

func zoneID(domain string) string { return "zone-" + domain }

func succeed(w http.ResponseWriter, result any) {
	answer(w, map[string]any{"success": true, "errors": []any{}, "messages": []any{}, "result": result})
}

func deny(w http.ResponseWriter, status, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	answer(w, map[string]any{"success": false, "errors": []any{map[string]any{"code": code, "message": message}}, "messages": []any{}, "result": nil})
}

// paged gives the page of a list that was asked for.
func paged[T any](w http.ResponseWriter, r *http.Request, list []T, most int) {
	size, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if size > most {
		deny(w, http.StatusBadRequest, 6003, "Invalid request headers")
		return
	}
	if size == 0 {
		size = min(20, most)
	}
	from := min(max(page-1, 0)*size, len(list))
	succeed(w, append([]T{}, list[from:min(from+size, len(list))]...))
}

// ServeHTTP is the API.
func (c *Cloudflare) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	path := r.URL.Path
	verify := "/user/tokens/verify"
	account := strings.HasPrefix(c.Account.Token, "cfat_")
	if account {
		verify = "/accounts/account-1/tokens/verify"
	}
	right := r.Header.Get("Authorization") == "Bearer "+c.Account.Token
	switch {
	case strings.HasSuffix(path, "/tokens/verify"):
		if !right || path != verify {
			deny(w, http.StatusUnauthorized, 1000, "Invalid API Token")
			return
		}
		out := map[string]string{"id": "token-1", "status": "active"}
		if c.expires != "" {
			out["expires_on"] = c.expires
		}
		succeed(w, out)
	case path == "/zones":
		if !right {
			deny(w, http.StatusForbidden, 9109, "Invalid access token")
			return
		}
		c.zones(w, r)
	default:
		c.records(w, r, strings.Split(strings.TrimPrefix(path, "/zones/"), "/"), right)
	}
}

func (c *Cloudflare) zones(w http.ResponseWriter, r *http.Request) {
	list := []map[string]any{}
	for domain := range c.domains {
		if asked := r.URL.Query().Get("name"); c.hidden[domain] || asked != "" && asked != domain {
			continue
		}
		kind := "full"
		if c.kinds[domain] != "" {
			kind = c.kinds[domain]
		}
		list = append(list, map[string]any{
			"id": zoneID(domain), "name": domain, "type": kind, "status": "active",
			"name_servers": []string{"127.0.0.1"}, "account": map[string]string{"id": "account-1"},
		})
	}
	slices.SortFunc(list, func(a, b map[string]any) int { return strings.Compare(a["name"].(string), b["name"].(string)) })
	paged(w, r, list, 50)
}

func (c *Cloudflare) line(domain string, r dns.Record) cloudflareLine {
	return cloudflareLine{r.ID, r.Type, dns.Join(r.Name, domain), r.Value, r.TTL, c.extra[r.ID].proxied, c.extra[r.ID].comment}
}

func (c *Cloudflare) records(w http.ResponseWriter, r *http.Request, parts []string, right bool) {
	domain := strings.TrimPrefix(parts[0], "zone-")
	records, ok := c.domains[domain]
	if !right || !ok || c.hidden[domain] || c.readOnly && r.Method != http.MethodGet {
		deny(w, http.StatusForbidden, 10000, "Authentication error")
		return
	}
	if c.broken && r.Method != http.MethodGet {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	body, _ := io.ReadAll(r.Body)
	if len(parts) == 2 {
		if r.Method == http.MethodPost {
			c.create(w, domain, body)
			return
		}
		list := []cloudflareLine{}
		for _, one := range c.sorted(domain) {
			l := c.line(domain, one)
			if asked := r.URL.Query().Get("name"); asked == "" || strings.EqualFold(asked, l.Name) {
				list = append(list, l)
			}
		}
		paged(w, r, list, 5000)
		return
	}
	one, ok := records[parts[2]]
	if !ok {
		deny(w, http.StatusNotFound, 81044, "Record does not exist.")
		return
	}
	switch r.Method {
	case http.MethodPatch: // what is not sent stays
		l := c.line(domain, one)
		if json.Unmarshal(body, &l) != nil {
			deny(w, http.StatusBadRequest, 9207, "Request body is invalid.")
			return
		}
		one.Value, one.TTL = l.Content, l.TTL
		records[one.ID] = one
		c.extra[one.ID] = cloudflareExtra{l.Proxied, l.Comment}
	case http.MethodDelete:
		delete(records, one.ID)
	default:
		succeed(w, c.line(domain, one))
		return
	}
	c.changed(r.Method, r.URL.Path, domain)
	succeed(w, c.line(domain, one))
}

func (c *Cloudflare) create(w http.ResponseWriter, domain string, body []byte) {
	var l cloudflareLine
	if json.Unmarshal(body, &l) != nil {
		deny(w, http.StatusBadRequest, 9207, "Request body is invalid.")
		return
	}
	name, inside := dns.Split(l.Name, domain)
	if !inside || l.TTL != 1 && l.TTL < 60 {
		deny(w, http.StatusBadRequest, 1004, "DNS Validation Error")
		return
	}
	one := dns.Record{Name: name, Type: l.Type, Value: l.Content, TTL: l.TTL}
	for _, r := range c.domains[domain] {
		if r.Name != name {
			continue
		}
		if r.Same(one) {
			deny(w, http.StatusBadRequest, 81058, "An identical record already exists.")
			return
		}
		if r.Type == dns.CNAME {
			deny(w, http.StatusBadRequest, 81053, "An A, AAAA, or CNAME record with that host already exists.")
			return
		}
	}
	one = c.add(domain, one)
	c.extra[one.ID] = cloudflareExtra{l.Proxied, l.Comment}
	c.changed(http.MethodPost, "/zones/"+zoneID(domain)+"/dns_records", domain)
	succeed(w, c.line(domain, one))
}

// changed puts a change online at once.
func (c *Cloudflare) changed(method, path, domain string) {
	c.calls = append(c.calls, Call{method, path})
	c.refresh(domain)
}
