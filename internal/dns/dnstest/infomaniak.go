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

// Infomaniak is a fake one, made from its documentation.
type Infomaniak struct{ Host }

// NewInfomaniak starts an Infomaniak that has these domains, with a token that
// opens them.
func NewInfomaniak(t testing.TB, domains ...string) *Infomaniak {
	t.Helper()
	i := &Infomaniak{}
	i.start(t, i, dns.Account{Kind: dns.Infomaniak, Token: "infomaniak-token"}, "%d", domains)
	return i
}

func refuseInfomaniak(w http.ResponseWriter, status int, code, description string) {
	fail(w, status, map[string]any{"result": "error", "error": map[string]string{"code": code, "description": description}})
}

func giveInfomaniak(w http.ResponseWriter, status int, data any) {
	fail(w, status, map[string]any{"result": "success", "data": data})
}

type infomaniakLine struct {
	ID     int64    `json:"id"`
	Source string   `json:"source"`
	Type   dns.Type `json:"type"`
	Target string   `json:"target"`
	TTL    int      `json:"ttl"`
}

func toInfomaniak(r dns.Record) infomaniakLine {
	id, _ := strconv.ParseInt(r.ID, 10, 64)
	source := r.Name
	if source == "" {
		source = "."
	}
	return infomaniakLine{id, source, r.Type, r.Value, r.TTL}
}

// ServeHTTP is the API.
func (i *Infomaniak) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+i.Account.Token {
		refuseInfomaniak(w, http.StatusUnauthorized, "not_authorized", "Authorization required")
		return
	}
	if r.URL.Path == "/2/domains/domains" {
		list := []map[string]string{}
		for _, d := range i.opened() {
			list = append(list, map[string]string{"name": d})
		}
		giveInfomaniak(w, http.StatusOK, page(r, list, "per_page", 15))
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/2/zones/"), "/")
	domain, write := parts[0], r.Method != http.MethodGet
	switch {
	case !i.opens(domain):
		refuseInfomaniak(w, http.StatusNotFound, "zone_does_not_exists", "The zone does not exist")
	case write && i.readOnly:
		refuseInfomaniak(w, http.StatusForbidden, "forbidden", "The scope dns:write is missing")
	case write && i.broken:
		w.WriteHeader(http.StatusInternalServerError)
	case len(parts) == 1 && !write:
		giveInfomaniak(w, http.StatusOK, map[string]any{"fqdn": domain, "nameservers": []string{"127.0.0.1"}})
	case len(parts) == 2 && !write:
		q := r.URL.Query()
		list := []infomaniakLine{}
		for _, one := range i.sorted(domain) {
			if l := toInfomaniak(one); strings.Contains(l.Source, q.Get("filter[source]")) && slices.Contains(q["filter[types][]"], string(l.Type)) {
				list = append(list, l)
			}
		}
		giveInfomaniak(w, http.StatusOK, list)
	case len(parts) == 2:
		var l infomaniakLine
		if json.NewDecoder(r.Body).Decode(&l) != nil || l.Target == "" || l.TTL < 60 {
			refuseInfomaniak(w, http.StatusUnprocessableEntity, "validation_failed", "Validation failed")
			return
		}
		one := i.add(domain, dns.Record{Name: strings.TrimSuffix(l.Source, "."), Type: l.Type, Value: l.Target, TTL: l.TTL})
		i.changed(r, domain)
		giveInfomaniak(w, http.StatusCreated, toInfomaniak(one))
	default:
		i.record(w, r, domain, parts[2])
	}
}

func (i *Infomaniak) record(w http.ResponseWriter, r *http.Request, domain, id string) {
	one, ok := i.domains[domain][id]
	if !ok {
		refuseInfomaniak(w, http.StatusNotFound, "object_not_found", "Object not found")
		return
	}
	switch r.Method {
	case http.MethodPut:
		var l infomaniakLine
		_ = json.NewDecoder(r.Body).Decode(&l)
		one.Value, one.TTL = l.Target, l.TTL
		i.domains[domain][id] = one
		i.changed(r, domain)
	case http.MethodDelete:
		delete(i.domains[domain], id)
		i.changed(r, domain)
		giveInfomaniak(w, http.StatusOK, true)
		return
	}
	giveInfomaniak(w, http.StatusOK, toInfomaniak(one))
}
