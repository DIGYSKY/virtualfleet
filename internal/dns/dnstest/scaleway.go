package dnstest

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/dns"
)

// Scaleway is a fake one, made from its documentation. It gives another ID to a
// record that changes, which the real one may do.
type Scaleway struct {
	Host

	dynamic map[string]bool // by ID of the record
}

// NewScaleway starts a Scaleway that has these domains, with a key that opens them.
func NewScaleway(t testing.TB, domains ...string) *Scaleway {
	t.Helper()
	s := &Scaleway{dynamic: map[string]bool{}}
	s.start(t, s, dns.Account{Kind: dns.Scaleway, Token: "scaleway-secret"}, "11111111-2222-3333-4444-%012x", domains)
	return s
}

// Balance makes a record depend on who asks, as its owner can do.
func (s *Scaleway) Balance(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dynamic[id] = true
}

func refuseScaleway(w http.ResponseWriter, status int, kind, message string) {
	fail(w, status, map[string]string{"type": kind, "message": message})
}

type scalewayLine struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Type     dns.Type `json:"type"`
	Data     string   `json:"data"`
	TTL      int      `json:"ttl"`
	Weighted any      `json:"weighted_config"`
}

func (s *Scaleway) line(r dns.Record) scalewayLine {
	out := scalewayLine{ID: r.ID, Name: r.Name, Type: r.Type, Data: r.Value, TTL: r.TTL}
	if s.dynamic[r.ID] {
		out.Weighted = map[string]any{"weighted_ips": []any{}}
	}
	return out
}

// ServeHTTP is the API.
func (s *Scaleway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Header.Get("X-Auth-Token") != s.Account.Token {
		refuseScaleway(w, http.StatusUnauthorized, "denied_authentication", "authentication is denied")
		return
	}
	if r.URL.Path == "/dns-zones" {
		list := []map[string]any{}
		for _, d := range s.opened() {
			zone := map[string]any{"domain": d, "subdomain": "", "ns": []string{"127.0.0.1"}, "status": "active"}
			if parts := strings.SplitN(d, ".", 2); strings.Count(d, ".") == 2 {
				zone["subdomain"], zone["domain"] = parts[0], parts[1]
			}
			list = append(list, zone)
		}
		answer(w, map[string]any{"dns_zones": page(r, list, "page_size", 20)})
		return
	}
	domain, _ := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/dns-zones/"), "/records")
	q := r.URL.Query()
	switch {
	case !s.opens(domain):
		refuseScaleway(w, http.StatusNotFound, "not_found", "resource is not found")
	case r.Method == http.MethodPatch && s.readOnly:
		refuseScaleway(w, http.StatusForbidden, "permissions_denied", "insufficient permissions")
	case r.Method == http.MethodPatch && s.broken:
		w.WriteHeader(http.StatusInternalServerError)
	case r.Method == http.MethodPatch:
		s.change(w, r, domain)
	case r.Method == http.MethodGet:
		list := []scalewayLine{}
		for _, one := range s.sorted(domain) {
			if (q.Get("name") == "" || q.Get("name") == one.Name) && (q.Get("id") == "" || q.Get("id") == one.ID) {
				list = append(list, s.line(one))
			}
		}
		answer(w, map[string]any{"records": page(r, list, "page_size", 20)})
	default: // a DELETE takes the records of everybody
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Scaleway) change(w http.ResponseWriter, r *http.Request, domain string) {
	type records struct {
		ID      string         `json:"id"`
		Records []scalewayLine `json:"records"`
	}
	var sent struct {
		Changes []struct {
			Add    *records `json:"add"`
			Set    *records `json:"set"`
			Delete *records `json:"delete"`
		} `json:"changes"`
		NoZone bool `json:"disallow_new_zone_creation"`
	}
	if json.NewDecoder(r.Body).Decode(&sent) != nil || len(sent.Changes) != 1 || !sent.NoZone {
		refuseScaleway(w, http.StatusBadRequest, "invalid_arguments", "invalid argument(s)")
		return
	}
	c := sent.Changes[0]
	was, now := c.Delete, c.Add
	if c.Set != nil {
		was, now = c.Set, c.Set
	}
	if was != nil {
		if _, ok := s.domains[domain][was.ID]; !ok {
			refuseScaleway(w, http.StatusNotFound, "not_found", "resource is not found")
			return
		}
		delete(s.domains[domain], was.ID)
	}
	made := []scalewayLine{}
	if now != nil {
		for _, l := range now.Records {
			one := dns.Record{Name: l.Name, Type: l.Type, Value: l.Data, TTL: l.TTL}
			if one.Type == dns.TXT {
				one.Value = `"` + strings.Trim(one.Value, `"`) + `"`
			}
			if !slices.ContainsFunc(s.sorted(domain), one.Same) {
				made = append(made, s.line(s.add(domain, one)))
			}
		}
	}
	s.changed(r, domain)
	answer(w, map[string]any{"records": made})
}
