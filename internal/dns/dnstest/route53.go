package dnstest

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/dns"
)

// Route53 is a fake one, made from the documentation of AWS.
type Route53 struct {
	Host

	twice   string // a domain that has two zones
	aliases map[string]string
}

// NewRoute53 starts a Route 53 that has these domains, with a key that opens them.
func NewRoute53(t testing.TB, domains ...string) *Route53 {
	t.Helper()
	r := &Route53{aliases: map[string]string{}}
	r.start(t, r, dns.Account{Kind: dns.Route53, AccessKeyID: "AKIDEXAMPLE", SecretAccessKey: "aws-secret"}, "", domains)
	return r
}

// Double gives a second public zone to a domain.
func (r *Route53) Double(domain string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.twice = domain
}

// Alias makes a name lead to something of AWS, for its A records.
func (r *Route53) Alias(host, target string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.aliases[host] = target
}

func refuseRoute53(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `<?xml version="1.0"?><ErrorResponse xmlns="https://route53.amazonaws.com/doc/2013-04-01/"><Error><Type>Sender</Type><Code>%s</Code><Message>%s</Message></Error><RequestId>b25f48e8</RequestId></ErrorResponse>`, code, message) //nolint:gosec // only tests read it
}

// signature computes the one of a request, as AWS documents it.
func (r *Route53) signature(req *http.Request, body []byte) string {
	mac := func(key []byte, text string) []byte {
		h := hmac.New(sha256.New, key)
		_, _ = io.WriteString(h, text)
		return h.Sum(nil)
	}
	date := req.Header.Get("X-Amz-Date")
	if len(date) < 8 {
		return ""
	}
	sent := sha256.Sum256(body)
	canonical := sha256.Sum256(fmt.Appendf(nil, "%s\n%s\n%s\nhost:%s\nx-amz-date:%s\n\nhost;x-amz-date\n%x",
		req.Method, req.URL.EscapedPath(), req.URL.RawQuery, req.Host, date, sent))
	scope := date[:8] + "/us-east-1/route53/aws4_request"
	key := mac(mac(mac(mac([]byte("AWS4"+r.Account.SecretAccessKey), date[:8]), "us-east-1"), "route53"), "aws4_request")
	return hex.EncodeToString(mac(key, "AWS4-HMAC-SHA256\n"+date+"\n"+scope+"\n"+hex.EncodeToString(canonical[:])))
}

type route53Value struct {
	Value string `xml:"Value"`
}

type route53Set struct {
	Name   string         `xml:"Name"`
	Type   dns.Type       `xml:"Type"`
	TTL    int            `xml:"TTL,omitempty"`
	Values []route53Value `xml:"ResourceRecords>ResourceRecord,omitempty"`
	Alias  string         `xml:"AliasTarget>DNSName,omitempty"`
}

type route53Zone struct {
	ID      string `xml:"Id"`
	Name    string `xml:"Name"`
	Private bool   `xml:"Config>PrivateZone"`
}

type route53Zones struct {
	XMLName   xml.Name      `xml:"ListHostedZonesResponse"`
	Zones     []route53Zone `xml:"HostedZones>HostedZone"`
	Truncated bool          `xml:"IsTruncated"`
	Next      string        `xml:"NextMarker,omitempty"`
}

type route53Sets struct {
	XMLName   xml.Name     `xml:"ListResourceRecordSetsResponse"`
	Sets      []route53Set `xml:"ResourceRecordSets>ResourceRecordSet"`
	Truncated bool         `xml:"IsTruncated"`
}

// ServeHTTP is the API.
func (r *Route53) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	body, _ := io.ReadAll(req.Body)
	auth := req.Header.Get("Authorization")
	if !strings.Contains(auth, "Credential="+r.Account.AccessKeyID+"/") {
		refuseRoute53(w, http.StatusForbidden, "InvalidClientTokenId", "The security token included in the request is invalid.")
		return
	}
	if !strings.HasSuffix(auth, "Signature="+r.signature(req, body)) {
		refuseRoute53(w, http.StatusForbidden, "SignatureDoesNotMatch", "The request signature we calculated does not match the signature you provided.")
		return
	}
	path := strings.TrimPrefix(req.URL.Path, "/2013-04-01/hostedzone")
	if path == "" {
		r.zones(w, req)
		return
	}
	id, _ := strings.CutSuffix(strings.TrimPrefix(path, "/"), "/rrset")
	domain := strings.TrimPrefix(id, "Z-")
	switch {
	case !r.opens(domain):
		refuseRoute53(w, http.StatusNotFound, "NoSuchHostedZone", "No hosted zone found with ID: "+id)
	case req.Method == http.MethodGet:
		r.sets(w, req, domain)
	case r.readOnly:
		refuseRoute53(w, http.StatusForbidden, "AccessDenied", "User is not authorized to perform: route53:ChangeResourceRecordSets")
	case r.broken:
		w.WriteHeader(http.StatusInternalServerError)
	default:
		r.change(w, req, domain, body)
	}
}

// zones gives one page for each domain, with a private zone of the same name.
func (r *Route53) zones(w http.ResponseWriter, req *http.Request) {
	all := r.opened()
	at := max(0, slices.Index(all, strings.TrimPrefix(req.URL.Query().Get("marker"), "Z-")))
	out := route53Zones{}
	if at < len(all) {
		one := route53Zone{"/hostedzone/Z-" + all[at], all[at] + ".", false}
		out.Zones = []route53Zone{one, {"/hostedzone/P-" + all[at], one.Name, true}}
		if all[at] == r.twice {
			out.Zones = append(out.Zones, route53Zone{"/hostedzone/Z-2", one.Name, false})
		}
	}
	if at+1 < len(all) {
		out.Truncated, out.Next = true, "Z-"+all[at+1]
	}
	_ = xml.NewEncoder(w).Encode(out)
}

// sets starts at a name, and also gives what comes after it.
func (r *Route53) sets(w http.ResponseWriter, req *http.Request, domain string) {
	out := route53Sets{}
	host := strings.TrimSuffix(req.URL.Query().Get("name"), ".")
	if target := r.aliases[host]; target != "" {
		out.Sets = append(out.Sets, route53Set{Name: host + ".", Type: dns.A, Alias: target + "."})
	}
	wanted, _ := dns.Split(host, domain)
	for _, first := range []bool{true, false} {
		for _, one := range r.sorted(domain) {
			if (one.Name == wanted) != first {
				continue
			}
			full := strings.ReplaceAll(dns.Join(one.Name, domain), "*", `\052`) + "."
			at := slices.IndexFunc(out.Sets, func(s route53Set) bool { return s.Name == full && s.Type == one.Type })
			if at < 0 {
				at = len(out.Sets)
				out.Sets = append(out.Sets, route53Set{Name: full, Type: one.Type, TTL: one.TTL})
			}
			out.Sets[at].Values = append(out.Sets[at].Values, route53Value{one.Value})
		}
	}
	_ = xml.NewEncoder(w).Encode(out)
}

func (r *Route53) change(w http.ResponseWriter, req *http.Request, domain string, body []byte) {
	var sent struct {
		XMLName xml.Name `xml:"https://route53.amazonaws.com/doc/2013-04-01/ ChangeResourceRecordSetsRequest"`
		Changes []struct {
			Action string     `xml:"Action"`
			Set    route53Set `xml:"ResourceRecordSet"`
		} `xml:"ChangeBatch>Changes>Change"`
	}
	if err := xml.Unmarshal(body, &sent); err != nil || len(sent.Changes) == 0 {
		refuseRoute53(w, http.StatusBadRequest, "MalformedInput", "Unexpected element")
		return
	}
	now := r.sorted(domain)
	for _, c := range sent.Changes {
		short, _ := dns.Split(strings.TrimSuffix(c.Set.Name, "."), domain)
		var err string
		if now, err = replace(now, c.Action == "DELETE", short, c.Set); err != "" {
			refuseRoute53(w, http.StatusBadRequest, "InvalidChangeBatch", "["+err+"]")
			return
		}
	}
	r.keep(domain, now)
	r.changed(req, domain)
	_, _ = io.WriteString(w, `<?xml version="1.0"?><ChangeResourceRecordSetsResponse><ChangeInfo><Id>/change/C1</Id><Status>PENDING</Status></ChangeInfo></ChangeResourceRecordSetsResponse>`)
}

// replace removes or adds a whole set of a list of records. What it removes must
// be what is there.
func replace(list []dns.Record, remove bool, name string, s route53Set) ([]dns.Record, string) {
	in := func(r dns.Record) bool { return r.Name == name && r.Type == s.Type }
	var was, sent []string
	for _, r := range list {
		if in(r) {
			was = append(was, fmt.Sprint(r.TTL, r.Value))
		}
	}
	for _, v := range s.Values {
		if s.Type == dns.TXT && !strings.HasPrefix(v.Value, `"`) {
			return nil, "TXT must be enclosed in quotation marks"
		}
		sent = append(sent, fmt.Sprint(s.TTL, v.Value))
	}
	slices.Sort(was)
	slices.Sort(sent)
	switch {
	case remove && len(was) == 0:
		return nil, "Tried to delete resource record set but it was not found"
	case remove && !slices.Equal(was, sent):
		return nil, "Tried to delete resource record set but the values provided do not match the current values"
	case remove:
		return slices.DeleteFunc(slices.Clone(list), in), ""
	case len(was) > 0:
		return nil, "Tried to create resource record set but it already exists"
	}
	for _, v := range s.Values {
		list = append(list, dns.Record{Name: name, Type: s.Type, Value: v.Value, TTL: s.TTL})
	}
	return list, ""
}

// keep replaces the records of a domain.
func (h *Host) keep(domain string, records []dns.Record) {
	h.domains[domain] = map[string]dns.Record{}
	for _, r := range records {
		h.add(domain, r)
	}
}
