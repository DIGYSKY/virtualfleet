package dns

import (
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // the signature that the API of OVH wants
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	timeout    = 30 * time.Second
	maxAnswer  = 4 << 20   // bytes
	clockEvery = time.Hour // between two looks at the clock of OVH
)

// ovhHosts are where the regions of OVH answer.
var ovhHosts = map[string]string{"eu": "api.eu.ovhcloud.com", "ca": "api.ca.ovhcloud.com"}

// ovhNeeds are the methods that VirtualFleet uses on the records of a domain.
var ovhNeeds = []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete}

// TokenURL is the page of OVH that creates keys that only open these domains.
func TokenURL(region string, domains ...string) string {
	host := "https://www.ovh.com"
	if region == "ca" {
		host = "https://ca.ovh.com"
	}
	rights := []string{"GET=/auth/currentCredential"}
	for _, domain := range domains {
		for _, method := range ovhNeeds {
			rights = append(rights, method+"=/domain/zone/"+url.PathEscape(domain)+"/*")
		}
	}
	return host + "/auth/api/createToken?" + strings.Join(rights, "&")
}

type ovh struct {
	account Account
	server  string
	http    *http.Client

	mu     sync.Mutex
	behind time.Duration // what the clock of OVH has more than ours
	looked time.Time
}

// NewOVH talks to another server than the one of OVH, for the tests.
func NewOVH(a Account, server string) Provider { return newOVH(a, server) }

func newOVH(a Account, server string) *ovh {
	return &ovh{account: a, server: server, http: &http.Client{
		Timeout: timeout,
		// The keys must not follow to another server.
		CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("OVH redirects to another address") },
	}}
}

// refusal is an answer of OVH that is not the one expected.
type refusal struct {
	status int
	rights bool // the key works, but not for this request
	late   bool // the request seems too old
	err    error
}

func (r *refusal) Error() string { return r.err.Error() }
func (r *refusal) Unwrap() error { return r.err }

func statusOf(err error) int {
	var r *refusal
	if errors.As(err, &r) {
		return r.status
	}
	return 0
}

// notGranted says that the key works, but not for this request.
func notGranted(err error) bool {
	var r *refusal
	return errors.As(err, &r) && r.rights
}

func (o *ovh) call(ctx context.Context, method, path string, body, into any) error {
	at, err := o.clock(ctx)
	if err != nil {
		return err
	}
	var data []byte
	if body != nil {
		if data, err = json.Marshal(body); err != nil {
			return err
		}
	}
	err = o.send(ctx, method, path, data, into, func(req *http.Request) {
		stamp := strconv.FormatInt(at.Unix(), 10)
		sum := sha1.Sum([]byte(strings.Join([]string{ //nolint:gosec // see above
			o.account.ApplicationSecret, o.account.ConsumerKey, method, req.URL.String(), string(data), stamp,
		}, "+")))
		req.Header.Set("X-Ovh-Application", o.account.ApplicationKey)
		req.Header.Set("X-Ovh-Consumer", o.account.ConsumerKey)
		req.Header.Set("X-Ovh-Timestamp", stamp)
		req.Header.Set("X-Ovh-Signature", "$1$"+hex.EncodeToString(sum[:]))
	})
	var r *refusal
	if errors.As(err, &r) && r.late { // a clock has just been set
		o.mu.Lock()
		o.looked = time.Time{}
		o.mu.Unlock()
	}
	return err
}

// clock returns the time at OVH, which refuses a request that seems too old.
func (o *ovh) clock(ctx context.Context) (time.Time, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.looked.IsZero() || time.Since(o.looked) > clockEvery {
		var seconds int64
		if err := o.send(ctx, http.MethodGet, "/auth/time", nil, &seconds, func(*http.Request) {}); err != nil {
			return time.Time{}, err
		}
		o.looked = time.Now()
		o.behind = time.Unix(seconds, 0).Sub(o.looked)
	}
	return time.Now().Add(o.behind), nil
}

func (o *ovh) send(ctx context.Context, method, path string, data []byte, into any, sign func(*http.Request)) error {
	req, err := http.NewRequestWithContext(ctx, method, o.server+"/1.0"+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "virtualfleet")
	req.Header.Set("Accept", "application/json")
	if data != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	sign(req)
	resp, err := o.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var failed *url.Error // it repeats the address
		if errors.As(err, &failed) {
			err = failed.Err
		}
		return instance.Errorf(instance.CodeUnavailable, "cannot reach OVH: %s", err)
	}
	defer func() { _ = resp.Body.Close() }()
	answer := io.LimitReader(resp.Body, maxAnswer)
	if resp.StatusCode/100 != 2 {
		return explain(resp, answer)
	}
	if into == nil {
		_, _ = io.Copy(io.Discard, answer) // to use the connection again
		return nil
	}
	if err := json.NewDecoder(answer).Decode(into); err != nil {
		return instance.Errorf(instance.CodeUnavailable, "OVH gives an answer that VirtualFleet does not understand")
	}
	return nil
}

func explain(resp *http.Response, answer io.Reader) error {
	// The oldest servers also give a code, but the newest ones only a text.
	var said struct {
		Message string `json:"message"`
		Details struct {
			Missing string `json:"unauthorizedActionsByAuthentication"`
		} `json:"details"`
	}
	_ = json.NewDecoder(answer).Decode(&said) // the status is enough
	message := strings.Join(strings.Fields(said.Message), " ")
	if len(message) > 300 {
		message = message[:300]
	}
	about := func(text string) bool { return strings.Contains(strings.ToLower(message), text) }
	out := &refusal{status: resp.StatusCode}
	denied := resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden
	switch {
	case denied && (about("not been granted") || said.Details.Missing != ""):
		out.rights = true
		out.err = invalid("this key is not allowed to do that: create one with the four rights GET, POST, PUT and DELETE on the domain")
	case denied && about("application key"):
		out.err = invalid("OVH does not know this application key: check it, and the region of the account")
	case about("invalid signature"):
		out.err = invalid("OVH refuses the signature: check the application secret and the consumer key")
	case about("out of time"):
		out.late = true
		out.err = instance.Errorf(instance.CodeUnavailable, "OVH finds that the request took too long: try again")
	case denied:
		out.err = invalid("OVH refuses this key: it may have expired, or been revoked")
	case resp.StatusCode == http.StatusTooManyRequests:
		out.err = instance.Errorf(instance.CodeUnavailable, "OVH received too many requests with this key: it will answer again later")
	case resp.StatusCode == http.StatusNotFound:
		out.err = instance.Errorf(instance.CodeNotFound, "OVH does not know that: %s", message)
	case resp.StatusCode/100 == 4:
		out.err = invalid("OVH refuses: %s", message)
	default:
		out.err = instance.Errorf(instance.CodeUnavailable, "OVH answers %s", resp.Status)
	}
	return out
}

// right is what a key may do. A star in its path is for anything.
type right struct {
	Method string `json:"method"`
	Path   string `json:"path"`
}

func (r right) allows(method, path string) bool {
	if r.Method != method {
		return false
	}
	parts := strings.Split(r.Path, "*")
	rest, ok := strings.CutPrefix(path, parts[0])
	if !ok || len(parts) == 1 {
		return ok && rest == ""
	}
	for _, part := range parts[1 : len(parts)-1] {
		at := strings.Index(rest, part)
		if at < 0 {
			return false
		}
		rest = rest[at+len(part):]
	}
	return strings.HasSuffix(rest, parts[len(parts)-1])
}

type credential struct {
	Rules      []right    `json:"rules"`
	Expiration *time.Time `json:"expiration"`
}

// credential describes the key. known is false when it may not say it.
func (o *ovh) credential(ctx context.Context) (c credential, known bool, err error) {
	err = o.call(ctx, http.MethodGet, "/auth/currentCredential", nil, &c)
	if notGranted(err) {
		return c, false, nil
	}
	return c, err == nil, err
}

// Domains implements Provider. A key made for one domain may not list them: its
// rights name it.
func (o *ovh) Domains(ctx context.Context) ([]string, time.Time, error) {
	c, _, err := o.credential(ctx)
	if err != nil {
		return nil, time.Time{}, err
	}
	var expires time.Time
	if c.Expiration != nil {
		expires = c.Expiration.UTC()
	}
	var out []string
	if err := o.call(ctx, http.MethodGet, "/domain/zone", nil, &out); err != nil && !notGranted(err) {
		return nil, expires, err
	}
	for _, r := range c.Rules {
		rest, ok := strings.CutPrefix(r.Path, "/domain/zone/")
		if name, _, _ := strings.Cut(rest, "/"); ok && name != "" && !strings.Contains(name, "*") {
			out = append(out, strings.ToLower(name))
		}
	}
	slices.Sort(out)
	return slices.Compact(out), expires, nil
}

// Check implements Provider.
func (o *ovh) Check(ctx context.Context, domain string) error {
	c, known, err := o.credential(ctx)
	if err != nil {
		return err
	}
	if known {
		var missing []string
		for _, method := range ovhNeeds {
			path := zone(domain) + "/record"
			if method == http.MethodPut || method == http.MethodDelete {
				path += "/1"
			}
			if !slices.ContainsFunc(c.Rules, func(r right) bool { return r.allows(method, path) }) {
				missing = append(missing, method)
			}
		}
		if len(missing) > 0 {
			return invalid("this key lacks the right %s on %s/*", strings.Join(missing, ", "), zone(domain))
		}
	}
	_, err = o.Servers(ctx, domain)
	if statusOf(err) == http.StatusNotFound {
		return instance.Errorf(instance.CodeNotFound, "this OVH account has no DNS zone for %s", domain)
	}
	return err
}

func zone(domain string) string { return "/domain/zone/" + url.PathEscape(domain) }

// Servers implements Provider.
func (o *ovh) Servers(ctx context.Context, domain string) ([]string, error) {
	found, err := o.Find(ctx, domain, "", NS)
	var out []string
	for _, r := range found {
		out = append(out, strings.ToLower(strings.TrimSuffix(r.Value, ".")))
	}
	return out, err
}

// line is a record, as OVH describes it.
type line struct {
	ID     int64  `json:"id,omitempty"`
	Type   Type   `json:"fieldType,omitempty"` // it never changes
	Name   string `json:"subDomain"`
	Target string `json:"target"`
	TTL    int    `json:"ttl"`
}

func (l line) record() Record {
	return Record{ID: strconv.FormatInt(l.ID, 10), Name: l.Name, Type: l.Type, Value: l.Target, TTL: l.TTL}
}

// Find implements Provider.
func (o *ovh) Find(ctx context.Context, domain, name string, types ...Type) ([]Record, error) {
	var out []Record
	for _, t := range types {
		var ids []int64
		query := url.Values{"fieldType": {string(t)}, "subDomain": {name}}
		if err := o.call(ctx, http.MethodGet, zone(domain)+"/record?"+query.Encode(), nil, &ids); err != nil {
			return nil, err
		}
		for _, id := range ids {
			r, err := o.Get(ctx, domain, strconv.FormatInt(id, 10))
			if errors.Is(err, ErrNoRecord) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if strings.EqualFold(r.Name, name) { // an empty name may be taken for no filter
				out = append(out, r)
			}
		}
	}
	return out, nil
}

// Get implements Provider.
func (o *ovh) Get(ctx context.Context, domain, id string) (Record, error) {
	var l line
	err := o.call(ctx, http.MethodGet, zone(domain)+"/record/"+url.PathEscape(id), nil, &l)
	if statusOf(err) == http.StatusNotFound {
		return Record{}, ErrNoRecord
	}
	return l.record(), err
}

// Create implements Provider.
func (o *ovh) Create(ctx context.Context, domain string, r Record) (Record, error) {
	var made line
	err := o.call(ctx, http.MethodPost, zone(domain)+"/record", line{Type: r.Type, Name: r.Name, Target: r.Value, TTL: r.TTL}, &made)
	if err != nil {
		return Record{}, err
	}
	r.ID = strconv.FormatInt(made.ID, 10)
	return r, o.publish(ctx, domain)
}

// Update implements Provider.
func (o *ovh) Update(ctx context.Context, domain string, r Record) error {
	err := o.call(ctx, http.MethodPut, zone(domain)+"/record/"+url.PathEscape(r.ID), line{Name: r.Name, Target: r.Value, TTL: r.TTL}, nil)
	if statusOf(err) == http.StatusNotFound {
		return ErrNoRecord
	}
	if err != nil {
		return err
	}
	return o.publish(ctx, domain)
}

// Delete implements Provider.
func (o *ovh) Delete(ctx context.Context, domain, id string) error {
	err := o.call(ctx, http.MethodDelete, zone(domain)+"/record/"+url.PathEscape(id), nil, nil)
	if err != nil && statusOf(err) != http.StatusNotFound {
		return err
	}
	// Even when it was already gone: this may be what failed the last time.
	if err = o.publish(ctx, domain); statusOf(err) == http.StatusNotFound {
		return nil // the whole domain is gone
	}
	return err
}

// publish puts the changes online.
func (o *ovh) publish(ctx context.Context, domain string) error {
	return o.call(ctx, http.MethodPost, zone(domain)+"/refresh", nil, nil)
}
