package dnstest

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/dns"
)

// Google is a fake one, made from the documentation of Google Cloud.
type Google struct {
	Host

	policies map[string]bool // names whose A records depend on who asks
	given    int             // tokens
}

// googleKey takes time to make: every test uses the same one.
var googleKey = sync.OnceValue(func() *rsa.PrivateKey {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return key
})

// ServiceAccount is the file of a key, as Google Cloud gives it.
func ServiceAccount(project string) string {
	der, err := x509.MarshalPKCS8PrivateKey(googleKey())
	if err != nil {
		panic(err)
	}
	text, _ := json.MarshalIndent(map[string]string{ //nolint:gosec // not a real one
		"type": "service_account", "project_id": project, "private_key_id": "key-1",
		"private_key":  string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		"client_email": "virtualfleet@" + project + ".iam.gserviceaccount.com",
		"token_uri":    "https://somewhere.example/token", // nobody must ask it
	}, "", "  ")
	return string(text)
}

// NewGoogle starts a Google Cloud whose project has these domains.
func NewGoogle(t testing.TB, domains ...string) *Google {
	t.Helper()
	g := &Google{policies: map[string]bool{}}
	account, err := dns.CheckAccount(dns.Account{Kind: dns.Google, ServiceAccount: ServiceAccount("our-project")})
	if err != nil {
		t.Fatal(err)
	}
	g.start(t, g, account, "", domains)
	return g
}

// Route makes the A records of a name depend on who asks.
func (g *Google) Route(name string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.policies[name] = true
}

// Expire ends the tokens that were given.
func (g *Google) Expire() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.given++
}

// Given counts the tokens.
func (g *Google) Given() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.given
}

func refuseGoogle(w http.ResponseWriter, status int, kind, message string) {
	fail(w, status, map[string]any{"error": map[string]any{"code": status, "message": message, "status": kind}})
}

func (g *Google) bearer() string { return "ya29." + strings.Repeat("x", g.given) }

// token checks the statement that asks for one.
func (g *Google) token(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	parts := strings.Split(r.PostForm.Get("assertion"), ".")
	var said struct {
		Email    string `json:"iss"`
		Scope    string `json:"scope"`
		Audience string `json:"aud"`
		Issued   int64  `json:"iat"`
		Expires  int64  `json:"exp"`
	}
	good := len(parts) == 3 && r.PostForm.Get("grant_type") == "urn:ietf:params:oauth:grant-type:jwt-bearer"
	if good {
		signature, _ := base64.RawURLEncoding.DecodeString(parts[2])
		sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
		claims, _ := base64.RawURLEncoding.DecodeString(parts[1])
		good = json.Unmarshal(claims, &said) == nil && rsa.VerifyPKCS1v15(&googleKey().PublicKey, crypto.SHA256, sum[:], signature) == nil
	}
	now := time.Now().Unix()
	if !good || said.Audience != "https://oauth2.googleapis.com/token" || said.Expires-said.Issued > 3600 || said.Issued > now+60 || said.Expires < now ||
		!strings.HasSuffix(said.Scope, "/ndev.clouddns.readwrite") || !strings.HasPrefix(said.Email, "virtualfleet@our-project.") {
		fail(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant", "error_description": "Invalid JWT Signature."})
		return
	}
	g.given++
	answer(w, map[string]any{"access_token": g.bearer(), "expires_in": 3599, "token_type": "Bearer"})
}

type googleSet struct {
	Name   string         `json:"name"`
	Type   dns.Type       `json:"type"`
	TTL    int            `json:"ttl"`
	Values []string       `json:"rrdatas,omitempty"`
	Policy map[string]any `json:"routingPolicy,omitempty"`
}

// ServeHTTP is the API.
func (g *Google) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if r.URL.Path == "/token" {
		g.token(w, r)
		return
	}
	if g.given == 0 || r.Header.Get("Authorization") != "Bearer "+g.bearer() {
		refuseGoogle(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Request had invalid authentication credentials.")
		return
	}
	path, ok := strings.CutPrefix(r.URL.Path, "/dns/v1/projects/our-project/managedZones")
	if !ok {
		refuseGoogle(w, http.StatusForbidden, "PERMISSION_DENIED", "Forbidden")
		return
	}
	if path == "" {
		zones := []map[string]any{}
		for _, d := range g.opened() {
			if q := r.URL.Query().Get("dnsName"); q == "" || q == d+"." {
				zones = append(zones,
					map[string]any{"id": "zone-" + d, "dnsName": d + ".", "visibility": "public", "nameServers": []string{"127.0.0.1."}},
					map[string]any{"id": "inside-" + d, "dnsName": d + ".", "visibility": "private"})
			}
		}
		answer(w, map[string]any{"managedZones": zones})
		return
	}
	id, rest, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	domain := strings.TrimPrefix(id, "zone-")
	switch {
	case !g.opens(domain):
		refuseGoogle(w, http.StatusNotFound, "NOT_FOUND", "The 'parameters.managedZone' resource named '"+id+"' does not exist.")
	case rest == "rrsets" && r.Method == http.MethodGet:
		g.sets(w, r, domain)
	case rest != "changes" || r.Method != http.MethodPost:
		w.WriteHeader(http.StatusMethodNotAllowed)
	case g.readOnly:
		refuseGoogle(w, http.StatusForbidden, "PERMISSION_DENIED", "The caller does not have permission dns.changes.create")
	case g.broken:
		w.WriteHeader(http.StatusInternalServerError)
	default:
		g.change(w, r, domain)
	}
}

func (g *Google) sets(w http.ResponseWriter, r *http.Request, domain string) {
	out := []googleSet{}
	host := r.URL.Query().Get("name")
	wanted, _ := dns.Split(strings.TrimSuffix(host, "."), domain)
	for _, one := range g.named(domain, wanted, "") {
		at := slices.IndexFunc(out, func(s googleSet) bool { return s.Type == one.Type })
		if at < 0 {
			at = len(out)
			out = append(out, googleSet{Name: host, Type: one.Type, TTL: one.TTL})
		}
		if one.Type == dns.A && g.policies[wanted] {
			out[at].Policy = map[string]any{"wrr": map[string]any{}}
			continue
		}
		out[at].Values = append(out[at].Values, one.Value)
	}
	answer(w, map[string]any{"rrsets": out})
}

func (g *Google) change(w http.ResponseWriter, r *http.Request, domain string) {
	var sent struct {
		Additions []googleSet `json:"additions"`
		Deletions []googleSet `json:"deletions"`
	}
	_ = json.NewDecoder(r.Body).Decode(&sent)
	now := g.sorted(domain)
	for i, s := range slices.Concat(sent.Deletions, sent.Additions) {
		short, _ := dns.Split(strings.TrimSuffix(s.Name, "."), domain)
		one := route53Set{Type: s.Type, TTL: s.TTL}
		for _, v := range s.Values {
			one.Values = append(one.Values, route53Value{v})
		}
		var problem string
		if now, problem = replace(now, i < len(sent.Deletions), short, one); problem != "" {
			refuseGoogle(w, http.StatusPreconditionFailed, "FAILED_PRECONDITION", problem)
			return
		}
	}
	g.keep(domain, now)
	g.changed(r, domain)
	answer(w, map[string]string{"id": "1", "status": "pending"})
}
