// Package dnstest runs an OVH for the tests: an API that checks the signatures
// and the rights, and a DNS server that gives what was put online.
package dnstest

import (
	"context"
	"crypto/sha1" //nolint:gosec // the signature of OVH
	"encoding/hex"
	"encoding/json"
	"io"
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

// Right is what a key may do.
type Right struct {
	Method string `json:"method"`
	Path   string `json:"path"`
}

// Rights are the four on the records of a domain, as the documentation asks for.
func Rights(domain string) []Right {
	out := []Right{{"GET", "/auth/currentCredential"}}
	for _, method := range []string{"GET", "POST", "PUT", "DELETE"} {
		out = append(out, Right{method, "/domain/zone/" + domain + "/*"})
	}
	return out
}

// Call is a request that OVH received.
type Call struct{ Method, Path string }

// OVH is a fake one. Its fields must not change while it is asked.
type OVH struct {
	URL     string // of the API
	DNS     string // address of the DNS server
	Account dns.Account
	// Behind is what its clock has less than that of the machine.
	Behind time.Duration

	mu      sync.Mutex
	rights  []Right
	broken  bool // it refuses to change anything
	expires string
	next    int64
	domains map[string]map[int64]dns.Record
	online  map[string][]dns.Record // since the last refresh
	calls   []Call
}

// New starts an OVH that has these domains, with a key that opens them.
func New(t testing.TB, domains ...string) *OVH {
	t.Helper()
	o := &OVH{
		Account: dns.Account{Kind: dns.OVH, Region: "eu", ApplicationKey: "app-key", ApplicationSecret: "app-secret", ConsumerKey: "consumer-key"},
		next:    1000, domains: map[string]map[int64]dns.Record{}, online: map[string][]dns.Record{},
	}
	for _, d := range domains {
		o.domains[d] = map[int64]dns.Record{}
		o.rights = append(o.rights, Rights(d)...)
		o.Put(d, dns.Record{Type: dns.NS, Value: "127.0.0.1."})
	}
	srv := httptest.NewServer(o)
	t.Cleanup(srv.Close)
	o.URL = srv.URL
	o.DNS = o.names(t)
	return o
}

// Provider is what core.Service needs to ask it instead of the real one.
func (o *OVH) Provider(a dns.Account) dns.Provider { return dns.NewOVH(a, o.URL) }

// Resolver asks its DNS server.
func (o *OVH) Resolver() dns.Resolver {
	host, port, _ := net.SplitHostPort(o.DNS)
	return dns.Resolver{Port: port, Every: 10 * time.Millisecond, NS: Servers(host)}
}

// SetRights changes what the key may do.
func (o *OVH) SetRights(r ...Right) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.rights = r
}

// SetExpiration changes when the key ends, in the format of OVH.
func (o *OVH) SetExpiration(at string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.expires = at
}

// Break makes it refuse every change, or work again.
func (o *OVH) Break(broken bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.broken = broken
}

// Put adds a record as its owner would do on the site of OVH.
func (o *OVH) Put(domain string, r dns.Record) string {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.next++
	r.ID = strconv.FormatInt(o.next, 10)
	o.domains[domain][o.next] = r
	o.refresh(domain)
	return r.ID
}

// Edit changes the value of a record in the same way, or removes it when the
// value is empty.
func (o *OVH) Edit(domain, id, value string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	n, _ := strconv.ParseInt(id, 10, 64)
	r, ok := o.domains[domain][n]
	if !ok {
		return
	}
	if r.Value = value; value == "" {
		delete(o.domains[domain], n)
	} else {
		o.domains[domain][n] = r
	}
	o.refresh(domain)
}

// Online lists what the Internet sees of a name: "A 192.0.2.1", sorted.
func (o *OVH) Online(domain, name string) []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	var out []string
	for _, r := range o.online[domain] {
		if r.Name == name && r.Type != dns.NS {
			out = append(out, string(r.Type)+" "+r.Value)
		}
	}
	slices.Sort(out)
	return out
}

// Changes lists the requests that changed something, and forgets them.
func (o *OVH) Changes() []Call {
	o.mu.Lock()
	defer o.mu.Unlock()
	out := slices.DeleteFunc(o.calls, func(c Call) bool { return c.Method == http.MethodGet })
	o.calls = nil
	return out
}

func (o *OVH) refresh(domain string) {
	o.online[domain] = nil
	for _, r := range o.domains[domain] {
		o.online[domain] = append(o.online[domain], r)
	}
}

func (o *OVH) allowed(method, path string) bool {
	return slices.ContainsFunc(o.rights, func(r Right) bool {
		start, star := strings.CutSuffix(r.Path, "*")
		return r.Method == method && (r.Path == path || star && strings.HasPrefix(path, start))
	})
}

// ServeHTTP is the API.
func (o *OVH) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	o.mu.Lock()
	defer o.mu.Unlock()
	path := strings.TrimPrefix(r.URL.Path, "/1.0")
	now := time.Now().Add(-o.Behind).Unix()
	if path == "/auth/time" {
		answer(w, now)
		return
	}
	body, _ := io.ReadAll(r.Body)
	stamp := r.Header.Get("X-Ovh-Timestamp")
	sum := sha1.Sum([]byte(strings.Join([]string{ //nolint:gosec // see above
		o.Account.ApplicationSecret, o.Account.ConsumerKey, r.Method, o.URL + r.URL.RequestURI(), string(body), stamp,
	}, "+")))
	at, _ := strconv.ParseInt(stamp, 10, 64)
	switch {
	case r.Header.Get("X-Ovh-Application") != o.Account.ApplicationKey:
		refuse(w, http.StatusForbidden, "This application key is invalid")
		return
	case r.Header.Get("X-Ovh-Consumer") != o.Account.ConsumerKey:
		refuse(w, http.StatusForbidden, "This credential does not exist")
		return
	case r.Header.Get("X-Ovh-Signature") != "$1$"+hex.EncodeToString(sum[:]):
		refuse(w, http.StatusBadRequest, "Invalid signature")
		return
	case max(at-now, now-at) > 30:
		refuse(w, http.StatusBadRequest, "Query out of time")
		return
	case !o.allowed(r.Method, path):
		refuse(w, http.StatusForbidden, "This call has not been granted")
		return
	}
	o.calls = append(o.calls, Call{r.Method, path})
	if o.broken && r.Method != http.MethodGet {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	switch path {
	case "/auth/currentCredential":
		out := map[string]any{"status": "validated", "rules": o.rights, "expiration": nil}
		if o.expires != "" {
			out["expiration"] = o.expires
		}
		answer(w, out)
	case "/domain/zone":
		names := []string{}
		for name := range o.domains {
			names = append(names, name)
		}
		answer(w, names)
	default:
		o.zone(w, r, strings.Split(strings.TrimPrefix(path, "/domain/zone/"), "/"), body)
	}
}

type line struct {
	ID     int64    `json:"id"`
	Type   dns.Type `json:"fieldType"`
	Name   string   `json:"subDomain"`
	Target string   `json:"target"`
	TTL    int      `json:"ttl"`
	Zone   string   `json:"zone"`
}

func (o *OVH) zone(w http.ResponseWriter, r *http.Request, parts []string, body []byte) {
	domain := parts[0]
	records, ok := o.domains[domain]
	if !ok || len(parts) < 2 {
		refuse(w, http.StatusNotFound, "This service does not exist")
		return
	}
	var sent line
	if len(body) > 0 && json.Unmarshal(body, &sent) != nil {
		refuse(w, http.StatusBadRequest, "Invalid JSON")
		return
	}
	if parts[1] == "refresh" && r.Method == http.MethodPost {
		o.refresh(domain)
		answer(w, nil)
		return
	}
	if parts[1] == "record" && len(parts) == 2 {
		if r.Method == http.MethodPost {
			o.next++
			one := dns.Record{ID: strconv.FormatInt(o.next, 10), Name: sent.Name, Type: sent.Type, Value: sent.Target, TTL: sent.TTL}
			if one.Type == dns.TXT {
				one.Value = `"` + one.Value + `"` // it answers with quotes
			}
			records[o.next] = one
			answer(w, line{o.next, one.Type, one.Name, one.Value, one.TTL, domain})
			return
		}
		ids := []int64{}
		q := r.URL.Query()
		for id, one := range records {
			// An empty name is no filter.
			if (q.Get("fieldType") == "" || q.Get("fieldType") == string(one.Type)) && (q.Get("subDomain") == "" || q.Get("subDomain") == one.Name) {
				ids = append(ids, id)
			}
		}
		slices.Sort(ids)
		answer(w, ids)
		return
	}
	id := int64(0)
	if parts[1] == "record" && len(parts) == 3 {
		id, _ = strconv.ParseInt(parts[2], 10, 64)
	}
	one, ok := records[id]
	if !ok {
		refuse(w, http.StatusNotFound, "The requested object (id = "+parts[len(parts)-1]+") does not exist")
		return
	}
	switch r.Method {
	case http.MethodPut:
		one.Name, one.Value, one.TTL = sent.Name, sent.Target, sent.TTL
		records[id] = one
		answer(w, nil)
	case http.MethodDelete:
		delete(records, id)
		answer(w, nil)
	default:
		answer(w, line{id, one.Type, one.Name, one.Value, one.TTL, domain})
	}
}

func answer(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

// refuse answers like the servers of December 2026, without an errorCode.
func refuse(w http.ResponseWriter, status int, message string) {
	class := map[int]string{http.StatusBadRequest: "Client::BadRequest", http.StatusForbidden: "Client::Forbidden", http.StatusNotFound: "Client::NotFound"}
	w.WriteHeader(status)
	answer(w, map[string]string{"class": class[status], "message": message})
}

// names starts the DNS server.
func (o *OVH) names(t testing.TB) string {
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
		server.Handler = mdns.HandlerFunc(o.resolve)
		go func() { _ = server.ActivateAndServe() }()
		t.Cleanup(func() { _ = server.Shutdown() })
	}
	return conn.LocalAddr().String()
}

// resolve follows RFC 4592: a star does not speak for a name that has something
// under it.
func (o *OVH) resolve(w mdns.ResponseWriter, question *mdns.Msg) {
	o.mu.Lock()
	defer o.mu.Unlock()
	reply := new(mdns.Msg).SetReply(question)
	reply.Authoritative = true
	reply.Rcode = mdns.RcodeNameError
	for _, q := range question.Question {
		host := strings.ToLower(strings.TrimSuffix(q.Name, "."))
		for domain, records := range o.online {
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
