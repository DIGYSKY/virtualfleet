package dnstest

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/dns"
)

// Hostinger is a fake one, made from its documentation.
type Hostinger struct {
	Host

	disabled map[string]bool // by ID of the record
}

// NewHostinger starts a Hostinger whose account has these domains.
func NewHostinger(t testing.TB, domains ...string) *Hostinger {
	t.Helper()
	h := &Hostinger{disabled: map[string]bool{}}
	h.start(t, h, dns.Account{Kind: dns.Hostinger, Token: "hostinger-token"}, "", domains)
	return h
}

// Disable keeps a record out of the DNS.
func (h *Hostinger) Disable(domain, id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.disabled[id] = true
	h.publish(domain)
}

func (h *Hostinger) publish(domain string) {
	h.refresh(domain)
	h.online[domain] = slices.DeleteFunc(h.online[domain], func(r dns.Record) bool { return h.disabled[r.ID] })
}

func refuseHostinger(w http.ResponseWriter, status int, message string) {
	fail(w, status, map[string]string{"message": message, "correlation_id": "26a91bd9-f8c8-4a83-9df9-83e23d696fe3"})
}

type hostingerContent struct {
	Content  string `json:"content"`
	Disabled bool   `json:"is_disabled"`
}

type hostingerSet struct {
	Name    string             `json:"name"`
	Type    dns.Type           `json:"type"`
	TTL     int                `json:"ttl"`
	Records []hostingerContent `json:"records"`
}

type hostingerRecord struct {
	Name    string   `json:"name"`
	Type    dns.Type `json:"type"`
	Content string   `json:"content"`
	New     string   `json:"new_content"`
	TTL     int      `json:"ttl"`
}

func (r hostingerRecord) record() dns.Record {
	return dns.Record{Name: name(r.Name), Type: r.Type, Value: r.Content, TTL: r.TTL}
}

// ServeHTTP is the API.
func (h *Hostinger) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+h.Account.Token {
		refuseHostinger(w, http.StatusUnauthorized, "Unauthenticated")
		return
	}
	if r.URL.Path == "/api/domains/v1/portfolio" {
		list := []map[string]any{{"id": 1, "domain": nil, "type": "free_domain", "status": "pending_setup"}}
		for _, d := range h.opened() {
			list = append(list, map[string]any{"id": 2, "domain": d, "type": "domain", "status": "active"})
		}
		answer(w, list)
		return
	}
	domain, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/api/dns/v1/zones/"), "/")
	switch {
	case !h.opens(domain):
		refuseHostinger(w, http.StatusNotFound, "Zone not found")
	case r.Method != http.MethodGet && h.broken:
		w.WriteHeader(http.StatusInternalServerError)
	case rest == "" && r.Method == http.MethodGet:
		h.zone(w, domain)
	case rest == "" && r.Method == http.MethodDelete:
		h.delete(w, r, domain)
	case rest == "records":
		h.record(w, r, domain)
	default: // the other requests replace the records of everybody
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (h *Hostinger) zone(w http.ResponseWriter, domain string) {
	out := []hostingerSet{}
	for _, r := range h.sorted(domain) {
		at := slices.IndexFunc(out, func(s hostingerSet) bool { return s.Name == apex(r.Name) && s.Type == r.Type })
		if at < 0 {
			at = len(out)
			out = append(out, hostingerSet{Name: apex(r.Name), Type: r.Type, TTL: r.TTL})
		}
		out[at].Records = append(out[at].Records, hostingerContent{r.Value, h.disabled[r.ID]})
	}
	answer(w, out)
}

// asleep says whether a name has a disabled value of this type.
func (h *Hostinger) asleep(domain string, r dns.Record) bool {
	return slices.ContainsFunc(h.named(domain, r.Name, r.Type), func(one dns.Record) bool { return h.disabled[one.ID] })
}

func (h *Hostinger) delete(w http.ResponseWriter, r *http.Request, domain string) {
	var sent struct {
		Filters []hostingerRecord `json:"filters"`
	}
	if json.NewDecoder(r.Body).Decode(&sent) != nil || len(sent.Filters) != 1 || sent.Filters[0].Content == "" {
		refuseHostinger(w, http.StatusUnprocessableEntity, "a filter without a content removes the records of everybody")
		return
	}
	one := sent.Filters[0].record()
	switch {
	case h.asleep(domain, one):
		refuseHostinger(w, http.StatusConflict, "A disabled record would be enabled")
	case !h.remove(domain, one):
		refuseHostinger(w, http.StatusNotFound, "Record not found")
	default:
		h.done(w, r, domain)
	}
}

func (h *Hostinger) record(w http.ResponseWriter, r *http.Request, domain string) {
	var sent hostingerRecord
	_ = json.NewDecoder(r.Body).Decode(&sent)
	one := sent.record()
	was := h.named(domain, one.Name, one.Type)
	if len(was) > 0 && one.TTL == 0 {
		one.TTL = was[0].TTL
	}
	switch {
	case h.asleep(domain, one):
		refuseHostinger(w, http.StatusConflict, "A disabled record would be enabled")
		return
	case r.Method == http.MethodPatch && !h.remove(domain, one):
		refuseHostinger(w, http.StatusNotFound, "Record not found")
		return
	case r.Method == http.MethodPatch:
		one.Value = sent.New
	}
	h.add(domain, one)
	h.done(w, r, domain)
}

func (h *Hostinger) done(w http.ResponseWriter, r *http.Request, domain string) {
	h.changed(r, domain)
	h.publish(domain)
	answer(w, map[string]string{"message": "Request accepted"})
}
