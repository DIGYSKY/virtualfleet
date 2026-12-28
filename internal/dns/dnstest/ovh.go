package dnstest

import (
	"crypto/sha1" //nolint:gosec // the signature of OVH
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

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

// OVH is a fake one. Its fields must not change while it is asked.
type OVH struct {
	Host
	// Behind is what its clock has less than that of the machine.
	Behind time.Duration

	rights  []Right
	expires string
}

// NewOVH starts an OVH that has these domains, with a key that opens them.
func NewOVH(t testing.TB, domains ...string) *OVH {
	t.Helper()
	o := &OVH{}
	for _, d := range domains {
		o.rights = append(o.rights, Rights(d)...)
	}
	o.start(t, o, dns.Account{
		Kind: dns.OVH, Region: "eu", ApplicationKey: "app-key", ApplicationSecret: "app-secret", ConsumerKey: "consumer-key",
	}, "%d", domains)
	return o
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

func toLine(domain string, r dns.Record) line {
	id, _ := strconv.ParseInt(r.ID, 10, 64)
	return line{id, r.Type, r.Name, r.Value, r.TTL, domain}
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
			one := dns.Record{Name: sent.Name, Type: sent.Type, Value: sent.Target, TTL: sent.TTL}
			if one.Type == dns.TXT {
				one.Value = `"` + one.Value + `"` // it answers with quotes
			}
			answer(w, toLine(domain, o.add(domain, one)))
			return
		}
		ids := []int64{}
		q := r.URL.Query()
		for _, one := range o.sorted(domain) {
			// An empty name is no filter.
			if (q.Get("fieldType") == "" || q.Get("fieldType") == string(one.Type)) && (q.Get("subDomain") == "" || q.Get("subDomain") == one.Name) {
				ids = append(ids, toLine(domain, one).ID)
			}
		}
		answer(w, ids)
		return
	}
	id := ""
	if parts[1] == "record" && len(parts) == 3 {
		id = parts[2]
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
		answer(w, toLine(domain, one))
	}
}

// refuse answers like the servers of December 2026, without an errorCode.
func refuse(w http.ResponseWriter, status int, message string) {
	class := map[int]string{http.StatusBadRequest: "Client::BadRequest", http.StatusForbidden: "Client::Forbidden", http.StatusNotFound: "Client::NotFound"}
	w.WriteHeader(status)
	answer(w, map[string]string{"class": class[status], "message": message})
}
