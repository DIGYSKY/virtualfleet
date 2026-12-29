package dnstest

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/dns"
)

// IONOS is a fake one. Its answer to a wrong key is that of the real one in
// December 2026.
type IONOS struct {
	Host

	kinds    map[string]string
	disabled map[string]bool // by ID of the record
}

type ionosLine struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	RootName string   `json:"rootName"`
	Type     dns.Type `json:"type"`
	Content  string   `json:"content"`
	TTL      int      `json:"ttl"`
	Disabled bool     `json:"disabled"`
}

// NewIONOS starts an IONOS whose account has these domains.
func NewIONOS(t testing.TB, domains ...string) *IONOS {
	t.Helper()
	i := &IONOS{kinds: map[string]string{}, disabled: map[string]bool{}}
	i.start(t, i, dns.Account{Kind: dns.IONOS, KeyPrefix: "prefix", KeySecret: "key-secret"}, "22af3414-abbe-9e11-5df5-%012x", domains)
	return i
}

// SetType makes a domain a "SLAVE", instead of "NATIVE".
func (i *IONOS) SetType(domain, kind string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.kinds[domain] = kind
}

// Disable keeps a record out of the DNS, as its owner or another service of IONOS
// can do.
func (i *IONOS) Disable(domain, id string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.disabled[id] = true
	i.publish(domain)
}

func (i *IONOS) publish(domain string) {
	i.refresh(domain)
	i.online[domain] = slices.DeleteFunc(i.online[domain], func(r dns.Record) bool { return i.disabled[r.ID] })
}

func refuseIONOS(w http.ResponseWriter, status int, code, message string) {
	fail(w, status, []map[string]string{{"code": code, "message": message}})
}

func (i *IONOS) line(domain string, r dns.Record) ionosLine {
	return ionosLine{r.ID, dns.Join(r.Name, domain), domain, r.Type, r.Value, r.TTL, i.disabled[r.ID]}
}

// ServeHTTP is the API.
func (i *IONOS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if r.Header.Get("X-API-Key") != i.Account.KeyPrefix+"."+i.Account.KeySecret {
		fail(w, http.StatusUnauthorized, map[string]string{"message": "Missing or invalid API key."})
		return
	}
	if r.URL.Path == "/zones" {
		list := []map[string]string{}
		for domain := range i.domains {
			kind := "NATIVE"
			if i.kinds[domain] != "" {
				kind = i.kinds[domain]
			}
			if !i.hidden[domain] {
				list = append(list, map[string]string{"id": zoneID(domain), "name": domain, "type": kind})
			}
		}
		answer(w, list)
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/zones/"), "/")
	domain := strings.TrimPrefix(parts[0], "zone-")
	switch _, ok := i.domains[domain]; {
	case !ok || i.hidden[domain]:
		refuseIONOS(w, http.StatusUnauthorized, "UNAUTHORIZED", "The customer is not authorized to do this operation.")
	case i.broken && r.Method != http.MethodGet:
		w.WriteHeader(http.StatusInternalServerError)
	case len(parts) == 1 && r.Method == http.MethodGet:
		i.zone(w, r, domain)
	case len(parts) == 2 && r.Method == http.MethodPost:
		i.create(w, r, domain)
	case len(parts) == 3:
		i.record(w, r, domain, parts[2])
	default: // the other requests change the records of everybody
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (i *IONOS) zone(w http.ResponseWriter, r *http.Request, domain string) {
	name, kinds := r.URL.Query().Get("recordName"), r.URL.Query().Get("recordType")
	lines := []ionosLine{}
	for _, one := range i.sorted(domain) {
		l := i.line(domain, one)
		if (name == "" || name == l.Name) && (kinds == "" || slices.Contains(strings.Split(kinds, ","), string(l.Type))) {
			lines = append(lines, l)
		}
	}
	answer(w, map[string]any{"id": zoneID(domain), "name": domain, "type": "NATIVE", "records": lines})
}

func (i *IONOS) create(w http.ResponseWriter, r *http.Request, domain string) {
	var lines []ionosLine
	if json.NewDecoder(r.Body).Decode(&lines) != nil {
		refuseIONOS(w, http.StatusBadRequest, "INVALID_DATA", "The request body is invalid or not supported by the endpoint.")
		return
	}
	made := []ionosLine{}
	for _, l := range lines {
		name, inside := dns.Split(l.Name, domain)
		if !inside || l.Content == "" || l.TTL < 60 {
			refuseIONOS(w, http.StatusBadRequest, "INVALID_RECORD", "Record is invalid.")
			return
		}
		made = append(made, i.line(domain, i.add(domain, dns.Record{Name: name, Type: l.Type, Value: l.Content, TTL: l.TTL})))
	}
	i.changed(r, domain)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	answer(w, made)
}

func (i *IONOS) record(w http.ResponseWriter, r *http.Request, domain, id string) {
	one, ok := i.domains[domain][id]
	if !ok {
		refuseIONOS(w, http.StatusNotFound, "RECORD_NOT_FOUND", "Record does not exist.")
		return
	}
	switch r.Method {
	case http.MethodPut:
		var l ionosLine
		if json.NewDecoder(r.Body).Decode(&l) != nil || l.Content == "" {
			refuseIONOS(w, http.StatusBadRequest, "INVALID_RECORD", "Record is invalid.")
			return
		}
		one.Value, one.TTL, i.disabled[id] = l.Content, l.TTL, l.Disabled
		i.domains[domain][id] = one
		i.changed(r, domain)
	case http.MethodDelete:
		delete(i.domains[domain], id)
		i.changed(r, domain)
		return
	}
	answer(w, i.line(domain, one))
}

// changed puts a change online at once.
func (i *IONOS) changed(r *http.Request, domain string) {
	i.calls = append(i.calls, Call{r.Method, r.URL.Path})
	i.publish(domain)
}
