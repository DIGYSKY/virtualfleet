package dnstest

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/dns"
)

// Gandi is a fake one, made from its documentation.
type Gandi struct{ Host }

// NewGandi starts a Gandi that has these domains, with a token that opens them.
func NewGandi(t testing.TB, domains ...string) *Gandi {
	t.Helper()
	g := &Gandi{}
	g.start(t, g, dns.Account{Kind: dns.Gandi, Token: "pat-token"}, "", domains)
	return g
}

func refuseGandi(w http.ResponseWriter, status int, message string) {
	fail(w, status, map[string]any{"code": status, "message": message, "object": "HTTP" + http.StatusText(status), "cause": http.StatusText(status)})
}

type gandiSet struct {
	Name   string   `json:"rrset_name"`
	Type   dns.Type `json:"rrset_type"`
	TTL    int      `json:"rrset_ttl"`
	Values []string `json:"rrset_values"`
}

// ServeHTTP is the API.
func (g *Gandi) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+g.Account.Token {
		refuseGandi(w, http.StatusUnauthorized, "The server could not verify that you are authorized")
		return
	}
	if r.URL.Path == "/domains" {
		list := []map[string]string{}
		for _, d := range g.opened() {
			list = append(list, map[string]string{"fqdn": d})
		}
		answer(w, page(r, list, "per_page", 100))
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/domains/"), "/")
	domain, write := parts[0], r.Method != http.MethodGet
	switch {
	case !g.opens(domain):
		refuseGandi(w, http.StatusNotFound, "Unknown domain")
	case write && g.readOnly:
		refuseGandi(w, http.StatusForbidden, "Access was denied to this resource.")
	case write && g.broken:
		w.WriteHeader(http.StatusInternalServerError)
	case len(parts) == 1:
		answer(w, map[string]string{"fqdn": domain})
	case parts[1] == "nameservers":
		answer(w, []string{"127.0.0.1"})
	case parts[1] == "records" && len(parts) == 3 && !write:
		g.name(w, domain, name(parts[2]))
	case parts[1] == "records" && len(parts) == 4:
		g.set(w, r, domain, name(parts[2]), dns.Type(parts[3]))
	default: // the other requests change the records of everybody
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (g *Gandi) name(w http.ResponseWriter, domain, name string) {
	var out []gandiSet
	for _, r := range g.named(domain, name, "") {
		at := slices.IndexFunc(out, func(s gandiSet) bool { return s.Type == r.Type })
		if at < 0 {
			at = len(out)
			out = append(out, gandiSet{Name: apex(name), Type: r.Type, TTL: r.TTL})
		}
		out[at].Values = append(out[at].Values, r.Value)
	}
	if out == nil {
		refuseGandi(w, http.StatusNotFound, "Can't find the DNS record "+apex(name))
		return
	}
	answer(w, out)
}

func (g *Gandi) set(w http.ResponseWriter, r *http.Request, domain, name string, t dns.Type) {
	was := g.named(domain, name, t)
	var sent struct {
		Values []string `json:"rrset_values"`
		TTL    int      `json:"rrset_ttl"`
		Add    []string `json:"add_rrset_values"`
		Remove []string `json:"remove_rrset_values"`
	}
	_ = json.NewDecoder(r.Body).Decode(&sent)
	switch {
	case r.Method == http.MethodPost && len(was) > 0:
		refuseGandi(w, http.StatusConflict, "A DNS Record already exists with same value")
		return
	case r.Method == http.MethodPost && (sent.TTL < 300 || len(sent.Values) == 0):
		refuseGandi(w, http.StatusBadRequest, "rrset_ttl: 300 is the least")
		return
	case r.Method == http.MethodPost:
		sent.Add = sent.Values
	case r.Method == http.MethodPatch && len(was) > 0:
		sent.TTL = was[0].TTL
	default: // and a DELETE, which takes the values of everybody
		refuseGandi(w, http.StatusNotFound, "Can't find the DNS record")
		return
	}
	for _, v := range sent.Remove {
		g.remove(domain, dns.Record{Name: name, Type: t, Value: v})
	}
	for _, v := range sent.Add {
		g.add(domain, dns.Record{Name: name, Type: t, Value: v, TTL: sent.TTL})
	}
	g.changed(r, domain)
	answer(w, map[string]string{"message": "DNS Record Created"})
}
