package dnstest

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/dns"
)

// Hetzner is a fake one, made from its documentation. A change only ends when it
// is asked for.
type Hetzner struct {
	Host

	modes map[string]string
	fails bool
	ready func() // puts the last change online
}

// NewHetzner starts a Hetzner that has these domains, with a token that opens them.
func NewHetzner(t testing.TB, domains ...string) *Hetzner {
	t.Helper()
	h := &Hetzner{modes: map[string]string{}}
	h.start(t, h, dns.Account{Kind: dns.Hetzner, Token: "hetzner-token"}, "", domains) //nolint:gosec // not a real one
	return h
}

// SetMode makes a domain "secondary", instead of "primary".
func (h *Hetzner) SetMode(domain, mode string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.modes[domain] = mode
}

// Fail makes the changes start, and then fail.
func (h *Hetzner) Fail() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.fails = true
}

func refuseHetzner(w http.ResponseWriter, status int, code, message string) {
	fail(w, status, map[string]any{"error": map[string]any{"code": code, "message": message, "details": nil}})
}

type hetznerRecord struct {
	Value string `json:"value"`
}

type hetznerSet struct {
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Type    dns.Type        `json:"type"`
	TTL     int             `json:"ttl"`
	Records []hetznerRecord `json:"records"`
}

func (h *Hetzner) zone(domain string) map[string]any {
	mode := "primary"
	if h.modes[domain] != "" {
		mode = h.modes[domain]
	}
	return map[string]any{"id": 42, "name": domain, "mode": mode, "authoritative_nameservers": map[string]any{"assigned": []string{"127.0.0.1."}}}
}

// ServeHTTP is the API.
func (h *Hetzner) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+h.Account.Token {
		refuseHetzner(w, http.StatusUnauthorized, "unauthorized", "unable to authenticate")
		return
	}
	if r.URL.Path == "/zones" {
		list := []map[string]any{}
		for _, d := range h.opened() {
			list = append(list, h.zone(d))
		}
		answer(w, map[string]any{"zones": page(r, list, "per_page", 25)})
		return
	}
	if r.URL.Path == "/zones/actions/7" {
		if h.fails {
			answer(w, map[string]any{"action": map[string]any{"id": 7, "status": "error", "error": map[string]string{"code": "action_failed", "message": "Action failed"}}})
			return
		}
		h.ready()
		answer(w, map[string]any{"action": map[string]any{"id": 7, "status": "success", "error": nil}})
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/zones/"), "/")
	domain, write := parts[0], r.Method != http.MethodGet
	switch {
	case !h.opens(domain):
		refuseHetzner(w, http.StatusNotFound, "not_found", "zone not found")
	case write && h.readOnly:
		refuseHetzner(w, http.StatusForbidden, "forbidden", "insufficient permissions for this request")
	case write && h.broken:
		w.WriteHeader(http.StatusInternalServerError)
	case len(parts) == 1 && !write:
		answer(w, map[string]any{"zone": h.zone(domain)})
	case len(parts) == 2 && parts[1] == "rrsets" && !write:
		h.sets(w, r, domain)
	case len(parts) == 6 && parts[4] == "actions" && write:
		h.act(w, r, domain, name(parts[2]), dns.Type(parts[3]), parts[5])
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (h *Hetzner) sets(w http.ResponseWriter, r *http.Request, domain string) {
	out := []hetznerSet{}
	for _, t := range r.URL.Query()["type"] {
		wanted := r.URL.Query().Get("name")
		one := hetznerSet{ID: wanted + "/" + t, Name: wanted, Type: dns.Type(t)}
		for _, rec := range h.named(domain, name(wanted), dns.Type(t)) {
			one.TTL = rec.TTL
			one.Records = append(one.Records, hetznerRecord{rec.Value})
		}
		if len(one.Records) > 0 {
			out = append(out, one)
		}
	}
	answer(w, map[string]any{"rrsets": out})
}

func (h *Hetzner) act(w http.ResponseWriter, r *http.Request, domain, name string, t dns.Type, action string) {
	var sent struct {
		TTL     *int            `json:"ttl"`
		Records []hetznerRecord `json:"records"`
	}
	_ = json.NewDecoder(r.Body).Decode(&sent)
	was := h.named(domain, name, t)
	for _, one := range sent.Records {
		if t == dns.TXT && !strings.HasPrefix(one.Value, `"`) {
			refuseHetzner(w, http.StatusUnprocessableEntity, "invalid_input", "TXT records must be fully quoted with double quotes")
			return
		}
	}
	switch {
	case action == "add_records":
		ttl := 3600
		if sent.TTL != nil {
			ttl = *sent.TTL
		}
		if len(was) > 0 && sent.TTL != nil && ttl != was[0].TTL {
			refuseHetzner(w, http.StatusUnprocessableEntity, "invalid_input", "the TTL is not that of the RRSet")
			return
		}
		if len(was) > 0 {
			ttl = was[0].TTL
		}
		for _, one := range sent.Records {
			h.add(domain, dns.Record{Name: name, Type: t, Value: one.Value, TTL: ttl})
		}
	case action == "remove_records" && len(was) > 0:
		for _, one := range sent.Records {
			if !slices.ContainsFunc(was, func(r dns.Record) bool { return r.Value == one.Value }) {
				refuseHetzner(w, http.StatusNotFound, "not_found", "record not found")
				return
			}
			h.remove(domain, dns.Record{Name: name, Type: t, Value: one.Value})
		}
	case action == "remove_records":
		refuseHetzner(w, http.StatusNotFound, "not_found", "rrset not found")
		return
	default: // set_records replaces those of everybody
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	h.calls = append(h.calls, Call{r.Method, r.URL.Path})
	h.ready = func() { h.refresh(domain) }
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	answer(w, map[string]any{"action": map[string]any{"id": 7, "status": "running", "error": nil}})
}
