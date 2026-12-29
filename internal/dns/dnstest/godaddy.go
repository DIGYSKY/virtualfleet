package dnstest

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/dns"
)

// GoDaddy is a fake one, made from its documentation. It gives another ID to a
// record that changes, which the real one may do.
type GoDaddy struct{ Host }

// NewGoDaddy starts a GoDaddy whose account has these domains.
func NewGoDaddy(t testing.TB, domains ...string) *GoDaddy {
	t.Helper()
	g := &GoDaddy{}
	g.start(t, g, dns.Account{Kind: dns.GoDaddy, Token: "gd_pat_token"}, "rec-%08d", domains) //nolint:gosec // not a real one
	return g
}

func refuseGoDaddy(w http.ResponseWriter, status int, code, message string) {
	fail(w, status, map[string]string{"code": code, "message": message})
}

type godaddyLine struct {
	ID   string   `json:"recordId"`
	Name string   `json:"name"`
	Type dns.Type `json:"type"`
	Data string   `json:"data"`
	TTL  int      `json:"ttl"`
}

func toGoDaddy(r dns.Record) godaddyLine {
	return godaddyLine{r.ID, apex(r.Name), r.Type, r.Value, r.TTL}
}

// ServeHTTP is the API.
func (g *GoDaddy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+g.Account.Token {
		refuseGoDaddy(w, http.StatusUnauthorized, "UNABLE_TO_AUTHENTICATE", "Unauthorized : Could not authenticate")
		return
	}
	if r.URL.Path == "/v3/domains/domain-names" {
		g.list(w, r)
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/v3/domains/zones/"), "/")
	domain, write := parts[0], r.Method != http.MethodGet
	switch {
	case !g.opens(domain):
		refuseGoDaddy(w, http.StatusNotFound, "NOT_FOUND", "The zone was not found")
	case write && g.readOnly:
		refuseGoDaddy(w, http.StatusForbidden, "ACCESS_DENIED", "Missing scope domains.dns:update")
	case write && g.broken:
		w.WriteHeader(http.StatusInternalServerError)
	case len(parts) == 2 && !write:
		q := r.URL.Query()
		list := []godaddyLine{}
		for _, one := range g.sorted(domain) {
			if l := toGoDaddy(one); q.Get("name") == "" || q.Get("name") == l.Name {
				list = append(list, l)
			}
		}
		answer(w, map[string]any{"items": page(r, list, "pageSize", 25)})
	case len(parts) == 2:
		g.write(w, r, domain, http.StatusCreated)
	case len(parts) == 3 && write:
		if _, ok := g.domains[domain][parts[2]]; !ok {
			refuseGoDaddy(w, http.StatusNotFound, "NOT_FOUND", "The record was not found")
			return
		}
		if r.Method == http.MethodPut {
			if g.write(w, r, domain, http.StatusOK) {
				delete(g.domains[domain], parts[2])
				g.refresh(domain)
			}
			return
		}
		delete(g.domains[domain], parts[2])
		g.changed(r, domain)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// list gives one domain at a time.
func (g *GoDaddy) list(w http.ResponseWriter, r *http.Request) {
	all := g.opened()
	at, _ := strconv.Atoi(r.URL.Query().Get("pageToken"))
	items, links := []map[string]string{}, []map[string]string{{"rel": "self", "href": r.URL.String()}}
	if at < len(all) {
		items = append(items, map[string]string{"domain": all[at], "status": "ACTIVE"})
	}
	if at+1 < len(all) {
		links = append(links, map[string]string{"rel": "next", "href": "/v3/domains/domain-names?pageToken=" + strconv.Itoa(at+1)})
	}
	answer(w, map[string]any{"items": items, "links": links})
}

func (g *GoDaddy) write(w http.ResponseWriter, r *http.Request, domain string, status int) bool {
	var l godaddyLine
	if json.NewDecoder(r.Body).Decode(&l) != nil || l.Data == "" || l.TTL < 600 {
		refuseGoDaddy(w, http.StatusUnprocessableEntity, "INVALID_VALUE", "ttl must be 600 or more")
		return false
	}
	one := dns.Record{Name: name(l.Name), Type: l.Type, Value: l.Data, TTL: l.TTL}
	if r.Method == http.MethodPost && slices.ContainsFunc(g.sorted(domain), one.Same) {
		refuseGoDaddy(w, http.StatusUnprocessableEntity, "DUPLICATE_RECORD", "Another record with the same attributes already exists")
		return false
	}
	one = g.add(domain, one)
	g.changed(r, domain)
	fail(w, status, toGoDaddy(one))
	return true
}
