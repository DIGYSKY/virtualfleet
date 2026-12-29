package dns

import (
	"cmp"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/url"
	"slices"
	"time"
)

const (
	googleServer = "https://dns.googleapis.com"
	googleTokens = "https://oauth2.googleapis.com" //nolint:gosec // an address, and never the one that the file of the key gives
	googleScope  = "https://www.googleapis.com/auth/ndev.clouddns.readwrite"
	googlePublic = "public"
)

var googleDriver = driver{
	name: "Google Cloud DNS",
	keys: []key{{name: "JSON key of a service account", of: func(a *Account) *string { return &a.ServiceAccount }, read: readServiceAccount}},
	page: func(string, ...string) string { return "https://console.cloud.google.com/iam-admin/serviceaccounts" },
	advice: func([]string) string {
		return "In the project that has the domain, create a service account with the role DNS Administrator only, then a key of the type JSON for it. " +
			"It opens all the DNS zones of the project. The API \"Cloud DNS\" must be enabled there"
	},
	open: func(a Account, server string) Provider {
		s, private, err := parseServiceAccount(a.ServiceAccount)
		if err != nil {
			return nobody{err}
		}
		g := &google{account: s, caller: newCaller("Google Cloud", cmp.Or(server, googleServer), explainer("Google Cloud", "key",
			"the service account needs the role DNS Administrator on the project that has the domain", fields("error.message", "error.status")))}
		g.tokens = newTokens("Google Cloud", "this key of a service account", cmp.Or(server, googleTokens), "/token",
			func(now time.Time) (url.Values, error) { return s.form(private, now) })
		g.of = g
		g.zones.find = g.find
		return g
	},
}

// serviceAccount is what VirtualFleet needs of the file of a key.
type serviceAccount struct {
	Type    string `json:"type"`
	Project string `json:"project_id"`
	KeyID   string `json:"private_key_id"`
	Key     string `json:"private_key"`
	Email   string `json:"client_email"`
}

func parseServiceAccount(text string) (serviceAccount, *rsa.PrivateKey, error) {
	var s serviceAccount
	if json.Unmarshal([]byte(text), &s) != nil || s.Type != "service_account" || s.Project == "" || s.Key == "" || s.Email == "" {
		return s, nil, invalid("this is not the JSON key of a service account of Google Cloud: give the whole file, as it was downloaded")
	}
	broken := invalid("the private key in the JSON key of the service account cannot be read: give the whole file, as it was downloaded")
	block, _ := pem.Decode([]byte(s.Key))
	if block == nil {
		return s, nil, broken
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	private, ok := parsed.(*rsa.PrivateKey)
	if err != nil || !ok {
		return s, nil, broken
	}
	return s, private, nil
}

// readServiceAccount keeps only what is needed of the file.
func readServiceAccount(text string) (string, error) {
	s, _, err := parseServiceAccount(text)
	if err != nil {
		return "", err
	}
	out, err := json.Marshal(s) //nolint:gosec // it is encrypted before it is kept
	return string(out), err
}

// form asks for a token with a statement that the key signs.
func (s serviceAccount) form(private *rsa.PrivateKey, now time.Time) (url.Values, error) {
	part := func(v any) string {
		text, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(text)
	}
	statement := part(map[string]string{"alg": "RS256", "typ": "JWT", "kid": s.KeyID}) + "." + part(map[string]any{
		"iss": s.Email, "scope": googleScope, "aud": googleTokens + "/token", "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	})
	sum := sha256.Sum256([]byte(statement))
	signature, err := rsa.SignPKCS1v15(rand.Reader, private, crypto.SHA256, sum[:])
	if err != nil {
		return nil, err
	}
	return url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
		"assertion":  {statement + "." + base64.RawURLEncoding.EncodeToString(signature)},
	}, nil
}

type google struct {
	caller
	sets
	account serviceAccount
	tokens  *tokens
	zones   zones
}

func (g *google) ask(ctx context.Context, method, path string, body, into any) error {
	return g.tokens.callWith(ctx, g.caller, method, "/dns/v1/projects/"+url.PathEscape(g.account.Project)+"/managedZones"+path, body, into)
}

type googleZone struct {
	ID         string   `json:"id"`
	DNSName    string   `json:"dnsName"`
	Visibility string   `json:"visibility"`
	Servers    []string `json:"nameServers"`
}

// public lists the zones that the Internet may see.
func (g *google) public(ctx context.Context, query url.Values) ([]googleZone, error) {
	var out []googleZone
	for range maxPages {
		var got struct {
			Zones []googleZone `json:"managedZones"`
			Next  string       `json:"nextPageToken"`
		}
		if err := g.ask(ctx, http.MethodGet, "?"+query.Encode(), nil, &got); err != nil {
			return nil, err
		}
		for _, z := range got.Zones {
			if z.DNSName = serverName(z.DNSName); cmp.Or(z.Visibility, googlePublic) == googlePublic {
				out = append(out, z)
			}
		}
		if got.Next == "" {
			break
		}
		query.Set("pageToken", got.Next)
	}
	return out, nil
}

// Domains implements Provider. A key has no end that Google tells.
func (g *google) Domains(ctx context.Context) ([]string, time.Time, error) {
	list, err := g.public(ctx, url.Values{})
	var out []string
	for _, z := range list {
		out = append(out, z.DNSName)
	}
	slices.Sort(out)
	return slices.Compact(out), time.Time{}, err
}

func (g *google) named(ctx context.Context, domain string) ([]googleZone, error) {
	list, err := g.public(ctx, url.Values{"dnsName": {domain + "."}})
	return slices.DeleteFunc(list, func(z googleZone) bool { return z.DNSName != domain }), err
}

func (g *google) find(ctx context.Context, domain string) (string, error) {
	list, err := g.named(ctx, domain)
	if err != nil {
		return "", err
	}
	var ids []string
	for _, z := range list {
		ids = append(ids, z.ID)
	}
	return onlyZone("Google Cloud", domain, ids)
}

// Check implements Provider. To remove what does not exist changes nothing.
func (g *google) Check(ctx context.Context, domain string) error {
	if _, err := g.read(ctx, domain, "", nil); err != nil {
		return err
	}
	nothing := set{Name: nowhere(), Type: TXT, TTL: 60, Values: []string{`"none"`}}
	err := g.change(ctx, domain, change{was: nothing, remove: nothing.Values})
	if status := statusOf(err); status/100 == 4 && status != http.StatusUnauthorized && status != http.StatusForbidden && status != http.StatusTooManyRequests {
		return nil
	}
	return err
}

// Servers implements Provider.
func (g *google) Servers(ctx context.Context, domain string) ([]string, error) {
	list, err := g.named(ctx, domain)
	var out []string
	for _, z := range list {
		for _, name := range z.Servers {
			out = append(out, serverName(name))
		}
	}
	return out, err
}

type googleSet struct {
	Name   string          `json:"name"`
	Type   Type            `json:"type"`
	TTL    int             `json:"ttl"`
	Values []string        `json:"rrdatas"`
	Policy json.RawMessage `json:"routingPolicy,omitempty"`
}

func (g *google) read(ctx context.Context, domain, name string, _ []Type) ([]set, error) {
	host := Join(name, domain)
	query := url.Values{"name": {host + "."}}
	var got struct {
		Sets []googleSet `json:"rrsets"`
	}
	err := g.zones.on(ctx, domain, func(zone string) error {
		return g.ask(ctx, http.MethodGet, "/"+url.PathEscape(zone)+"/rrsets?"+query.Encode(), nil, &got)
	})
	var out []set
	for _, s := range got.Sets {
		one := set{Name: name, Type: s.Type, TTL: s.TTL, Values: s.Values}
		if given(s.Policy) {
			one.Values, one.Special = nil, "routing policy"
		}
		if serverName(s.Name) == host {
			out = append(out, withAlias(one))
		}
	}
	return out, err
}

// change replaces the set at once. Google refuses it all when the set is no longer
// the one that was read.
func (g *google) change(ctx context.Context, domain string, c change) error {
	line := func(values []string) []googleSet {
		if len(values) == 0 {
			return nil
		}
		return []googleSet{{Name: Join(c.was.Name, domain) + ".", Type: c.was.Type, TTL: c.was.TTL, Values: quotes(c.was.Type, values)}}
	}
	body := map[string]any{}
	if old := line(c.was.Values); old != nil {
		body["deletions"] = old
	}
	if now := line(c.after()); now != nil {
		body["additions"] = now
	}
	return g.zones.on(ctx, domain, func(zone string) error {
		return g.ask(ctx, http.MethodPost, "/"+url.PathEscape(zone)+"/changes", body, nil)
	})
}
