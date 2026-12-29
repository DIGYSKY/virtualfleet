package dnstest

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/dns"
)

// DigitalOcean is a fake one, made from its documentation.
type DigitalOcean struct{ Host }

// NewDigitalOcean starts a DigitalOcean that has these domains, with a token that
// opens them.
func NewDigitalOcean(t testing.TB, domains ...string) *DigitalOcean {
	t.Helper()
	d := &DigitalOcean{}
	d.start(t, d, dns.Account{Kind: dns.DigitalOcean, Token: "do-token"}, "%d", domains)
	return d
}

func refuseDigitalOcean(w http.ResponseWriter, status int, id, message string) {
	fail(w, status, map[string]string{"id": id, "message": message})
}

type digitaloceanLine struct {
	ID   int64    `json:"id"`
	Type dns.Type `json:"type"`
	Name string   `json:"name"`
	Data string   `json:"data"`
	TTL  int      `json:"ttl"`
}

func toDigitalOcean(r dns.Record) digitaloceanLine {
	id, _ := strconv.ParseInt(r.ID, 10, 64)
	return digitaloceanLine{id, r.Type, apex(r.Name), r.Value, r.TTL}
}

// ServeHTTP is the API.
func (d *DigitalOcean) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+d.Account.Token {
		refuseDigitalOcean(w, http.StatusUnauthorized, "Unauthorized", "Unable to authenticate you")
		return
	}
	if r.URL.Path == "/domains" {
		list := []map[string]string{}
		for _, one := range d.opened() {
			list = append(list, map[string]string{"name": one})
		}
		answer(w, map[string]any{"domains": page(r, list, "per_page", 20)})
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/domains/"), "/")
	domain, write := parts[0], r.Method != http.MethodGet
	var l digitaloceanLine
	_ = json.NewDecoder(r.Body).Decode(&l)
	switch {
	case !d.opens(domain) || len(parts) < 2:
		refuseDigitalOcean(w, http.StatusNotFound, "not_found", "The resource you were accessing could not be found.")
	case write && d.readOnly:
		refuseDigitalOcean(w, http.StatusForbidden, "Forbidden", "You are not authorized to perform this operation")
	case write && d.broken:
		w.WriteHeader(http.StatusInternalServerError)
	case len(parts) == 2 && !write:
		list := []digitaloceanLine{}
		for _, one := range d.sorted(domain) {
			if q := r.URL.Query().Get("name"); q == "" || q == dns.Join(one.Name, domain) {
				list = append(list, toDigitalOcean(one))
			}
		}
		answer(w, map[string]any{"domain_records": page(r, list, "per_page", 20)})
	case len(parts) == 2 && (l.Data == "" || l.TTL < 30):
		refuseDigitalOcean(w, http.StatusUnprocessableEntity, "unprocessable_entity", "Data can't be blank.")
	case len(parts) == 2:
		one := d.add(domain, dns.Record{Name: name(l.Name), Type: l.Type, Value: l.Data, TTL: l.TTL})
		d.changed(r, domain)
		fail(w, http.StatusCreated, map[string]any{"domain_record": toDigitalOcean(one)})
	default:
		d.record(w, r, domain, parts[2], l)
	}
}

func (d *DigitalOcean) record(w http.ResponseWriter, r *http.Request, domain, id string, l digitaloceanLine) {
	one, ok := d.domains[domain][id]
	if !ok {
		refuseDigitalOcean(w, http.StatusNotFound, "not_found", "The resource you were accessing could not be found.")
		return
	}
	switch r.Method {
	case http.MethodPatch:
		one.Value, one.TTL = l.Data, l.TTL
		d.domains[domain][id] = one
		d.changed(r, domain)
	case http.MethodDelete:
		delete(d.domains[domain], id)
		d.changed(r, domain)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	answer(w, map[string]any{"domain_record": toDigitalOcean(one)})
}
