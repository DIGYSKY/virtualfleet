// Package dnstest runs DNS providers for the tests: an API that behaves like the
// real one, and a DNS server that gives what was put online.
package dnstest

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	mdns "github.com/miekg/dns"

	"github.com/DIGYSKY/virtualfleet/internal/dns"
)

// Fakes starts each provider with these domains. A new one passes the same tests
// as the others once it is here.
var Fakes = map[dns.Kind]func(t testing.TB, domains ...string) *Host{
	dns.OVH:          func(t testing.TB, domains ...string) *Host { return &NewOVH(t, domains...).Host },
	dns.Cloudflare:   func(t testing.TB, domains ...string) *Host { return &NewCloudflare(t, domains...).Host },
	dns.IONOS:        func(t testing.TB, domains ...string) *Host { return &NewIONOS(t, domains...).Host },
	dns.GoDaddy:      func(t testing.TB, domains ...string) *Host { return &NewGoDaddy(t, domains...).Host },
	dns.Hostinger:    func(t testing.TB, domains ...string) *Host { return &NewHostinger(t, domains...).Host },
	dns.Hetzner:      func(t testing.TB, domains ...string) *Host { return &NewHetzner(t, domains...).Host },
	dns.Gandi:        func(t testing.TB, domains ...string) *Host { return &NewGandi(t, domains...).Host },
	dns.Infomaniak:   func(t testing.TB, domains ...string) *Host { return &NewInfomaniak(t, domains...).Host },
	dns.Scaleway:     func(t testing.TB, domains ...string) *Host { return &NewScaleway(t, domains...).Host },
	dns.Route53:      func(t testing.TB, domains ...string) *Host { return &NewRoute53(t, domains...).Host },
	dns.Google:       func(t testing.TB, domains ...string) *Host { return &NewGoogle(t, domains...).Host },
	dns.Azure:        func(t testing.TB, domains ...string) *Host { return &NewAzure(t, domains...).Host },
	dns.DigitalOcean: func(t testing.TB, domains ...string) *Host { return &NewDigitalOcean(t, domains...).Host },
}

// Call is a request that a provider received.
type Call struct{ Method, Path string }

// Host is what the fake providers have in common.
type Host struct {
	URL     string // of the API
	DNS     string // address of the DNS server
	Account dns.Account

	mu     sync.Mutex
	broken bool // it refuses to change anything
	next   int
	format string // of its IDs, empty when they are what the records say
	// readOnly is for keys without the right to change the records.
	readOnly bool
	hidden   map[string]bool // domains that the keys no longer open
	domains  map[string]map[string]dns.Record
	online   map[string][]dns.Record // since the last refresh
	calls    []Call
}

// start opens the API and the DNS server. The keys of the account open these domains.
func (h *Host) start(t testing.TB, api http.Handler, account dns.Account, format string, domains []string) {
	t.Helper()
	h.Account, h.format, h.next = account, format, 1000
	h.hidden = map[string]bool{}
	h.domains, h.online = map[string]map[string]dns.Record{}, map[string][]dns.Record{}
	for _, d := range domains {
		h.domains[d] = map[string]dns.Record{}
		h.Put(d, dns.Record{Type: dns.NS, Value: "127.0.0.1."})
	}
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	h.URL = srv.URL
	h.DNS = h.names(t)
}

// Provider is what core.Service needs to ask it instead of the real one.
func (h *Host) Provider(a dns.Account) dns.Provider { return dns.NewAt(a, h.URL) }

// add keeps a record under a new ID.
func (h *Host) add(domain string, r dns.Record) dns.Record {
	h.next++
	if r.ID = dns.ValueID(r); h.format != "" {
		r.ID = fmt.Sprintf(h.format, h.next)
	}
	h.domains[domain][r.ID] = r
	return r
}

// sorted lists the records of a domain from the oldest to the newest.
func (h *Host) sorted(domain string) []dns.Record {
	return slices.SortedFunc(maps.Values(h.domains[domain]), func(a, b dns.Record) int { return cmp.Compare(a.ID, b.ID) })
}

// Resolver asks its DNS server.
func (h *Host) Resolver() dns.Resolver {
	host, port, _ := net.SplitHostPort(h.DNS)
	return dns.Resolver{Port: port, Every: 10 * time.Millisecond, NS: Servers(host)}
}

// Break makes it refuse every change, or work again.
func (h *Host) Break(broken bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.broken = broken
}

// SetReadOnly takes the right to change the records away from the keys.
func (h *Host) SetReadOnly() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.readOnly = true
}

// Hide closes a domain to the keys.
func (h *Host) Hide(domain string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.hidden[domain] = true
}

// opens says whether the keys open a domain.
func (h *Host) opens(domain string) bool {
	_, ok := h.domains[domain]
	return ok && !h.hidden[domain]
}

// opened lists the domains that the keys open.
func (h *Host) opened() []string {
	out := []string{}
	for _, d := range slices.Sorted(maps.Keys(h.domains)) {
		if !h.hidden[d] {
			out = append(out, d)
		}
	}
	return out
}

// named lists the records of a name, of any type when it is empty.
func (h *Host) named(domain, name string, t dns.Type) []dns.Record {
	return slices.DeleteFunc(h.sorted(domain), func(r dns.Record) bool {
		return !strings.EqualFold(r.Name, name) || t != "" && r.Type != t
	})
}

// remove takes a value out of a domain.
func (h *Host) remove(domain string, r dns.Record) bool {
	_, ok := h.domains[domain][dns.ValueID(r)]
	delete(h.domains[domain], dns.ValueID(r))
	return ok
}

// changed remembers a change, and puts it online at once.
func (h *Host) changed(r *http.Request, domain string) {
	h.calls = append(h.calls, Call{r.Method, r.URL.Path})
	h.refresh(domain)
}

// page returns a part of a list, as the query asks for it.
func page[T any](r *http.Request, list []T, size string, usual int) []T {
	number := func(name string, usual int) int {
		if n, err := strconv.Atoi(r.URL.Query().Get(name)); err == nil && n > 0 {
			return n
		}
		return usual
	}
	many := number(size, usual)
	from := min((number("page", 1)-1)*many, len(list))
	return list[from:min(from+many, len(list))]
}

// apex is how a provider writes the domain itself, and name does the contrary.
func apex(name string) string { return cmp.Or(name, "@") }

func name(text string) string {
	if text == "@" {
		return ""
	}
	return text
}

// Put adds a record as its owner would do on the site of the provider.
func (h *Host) Put(domain string, r dns.Record) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	r = h.add(domain, r)
	h.refresh(domain)
	return r.ID
}

// Edit changes the value of a record in the same way, or removes it when the
// value is empty.
func (h *Host) Edit(domain, id, value string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r, ok := h.domains[domain][id]
	if !ok {
		return
	}
	if r.Value = value; value == "" {
		delete(h.domains[domain], id)
	} else {
		if h.format == "" {
			delete(h.domains[domain], id)
			r.ID = dns.ValueID(r)
		}
		h.domains[domain][r.ID] = r
	}
	h.refresh(domain)
}

// Online lists what the Internet sees of a name: "A 192.0.2.1", sorted.
func (h *Host) Online(domain, name string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []string
	for _, r := range h.online[domain] {
		if r.Name == name && r.Type != dns.NS {
			out = append(out, string(r.Type)+" "+r.Value)
		}
	}
	slices.Sort(out)
	return out
}

// Changes lists the requests that changed something, and forgets them.
func (h *Host) Changes() []Call {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := slices.DeleteFunc(h.calls, func(c Call) bool { return c.Method == http.MethodGet })
	h.calls = nil
	return out
}

func (h *Host) refresh(domain string) {
	h.online[domain] = nil
	for _, r := range h.domains[domain] {
		h.online[domain] = append(h.online[domain], r)
	}
}

func fail(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func answer(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

// names starts the DNS server.
func (h *Host) names(t testing.TB) string {
	t.Helper()
	var lc net.ListenConfig
	var conn net.PacketConn
	var listener net.Listener // for Pebble
	for range 20 {            // the port may be free for UDP only
		var err error
		if conn, err = lc.ListenPacket(t.Context(), "udp", "127.0.0.1:0"); err != nil {
			t.Fatal(err)
		}
		if listener, err = lc.Listen(t.Context(), "tcp", conn.LocalAddr().String()); err == nil {
			break
		}
		_ = conn.Close()
	}
	if listener == nil {
		t.Fatal("no free port")
	}
	for _, server := range []*mdns.Server{{PacketConn: conn}, {Listener: listener}} {
		server.Handler = mdns.HandlerFunc(h.resolve)
		go func() { _ = server.ActivateAndServe() }()
		t.Cleanup(func() { _ = server.Shutdown() })
	}
	return conn.LocalAddr().String()
}

// resolve follows RFC 4592: a star does not speak for a name that has something
// under it.
func (h *Host) resolve(w mdns.ResponseWriter, question *mdns.Msg) {
	h.mu.Lock()
	defer h.mu.Unlock()
	reply := new(mdns.Msg).SetReply(question)
	reply.Authoritative = true
	reply.Rcode = mdns.RcodeNameError
	for _, q := range question.Question {
		host := strings.ToLower(strings.TrimSuffix(q.Name, "."))
		for domain, records := range h.online {
			name, ok := dns.Split(host, domain)
			if !ok {
				continue
			}
			var star []dns.Record
			exists := false
			for _, r := range records {
				switch {
				case r.Name == name:
					exists = true
					reply.Answer = append(reply.Answer, resource(q, r)...)
				case strings.HasSuffix(r.Name, "."+name):
					exists = true
				case r.Name == "*":
					star = append(star, r)
				}
			}
			for _, r := range star {
				if !exists {
					reply.Answer = append(reply.Answer, resource(q, r)...)
				}
			}
			if exists || len(star) > 0 {
				reply.Rcode = mdns.RcodeSuccess
			}
		}
	}
	_ = w.WriteMsg(reply)
}

func resource(q mdns.Question, r dns.Record) []mdns.RR {
	if mdns.TypeToString[q.Qtype] != string(r.Type) {
		return nil
	}
	value := r.Value
	rr, err := mdns.NewRR(q.Name + " 60 IN " + string(r.Type) + " " + value)
	if err != nil || rr == nil {
		return nil
	}
	return []mdns.RR{rr}
}

// Servers says that a domain has only one server.
func Servers(host string) func(context.Context, string) ([]*net.NS, error) {
	return func(context.Context, string) ([]*net.NS, error) { return []*net.NS{{Host: host}}, nil }
}
