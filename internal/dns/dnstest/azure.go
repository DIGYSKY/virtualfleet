package dnstest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/dns"
)

// Azure is a fake one, made from the documentation of Microsoft.
type Azure struct {
	Host

	version  int
	targets  map[string]string // of the names that lead to something of Azure
	metadata map[string]any    // by name
	hurried  bool
}

// NewAzure starts an Azure where an application opens these domains.
func NewAzure(t testing.TB, domains ...string) *Azure {
	t.Helper()
	a := &Azure{targets: map[string]string{}, metadata: map[string]any{}}
	a.start(t, a, dns.Account{Kind: dns.Azure, TenantID: "tenant-1", ClientID: "client-1", ClientSecret: "azure+secret"}, "", domains)
	return a
}

// Alias makes the A records of a name follow a resource of Azure.
func (a *Azure) Alias(name, resource string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.targets[name] = resource
}

// Label puts metadata on the records of a name, as their owner can do.
func (a *Azure) Label(name string, metadata any) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.metadata[name] = metadata
}

// Metadata returns that of a name.
func (a *Azure) Metadata(name string) any {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.metadata[name]
}

// Hurry makes someone else change a set between the look and the change.
func (a *Azure) Hurry(on bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.hurried = on
}

func refuseAzure(w http.ResponseWriter, status int, code, message string) {
	fail(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

const azureGroup = "/subscriptions/sub-1/resourceGroups/web/providers/Microsoft.Network/dnszones/"

func azureZone(domain string) map[string]any {
	return map[string]any{"id": azureGroup + domain, "name": domain, "properties": map[string]any{"nameServers": []string{"127.0.0.1."}, "zoneType": "Public"}}
}

// ServeHTTP is the API, and the server that gives the tokens.
func (a *Azure) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if r.URL.Path == "/tenant-1/oauth2/v2.0/token" {
		_ = r.ParseForm()
		f := r.PostForm
		if f.Get("client_id") != a.Account.ClientID || f.Get("client_secret") != a.Account.ClientSecret || f.Get("scope") != "https://management.azure.com/.default" {
			fail(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client", "error_description": "AADSTS7000215: Invalid client secret provided."})
			return
		}
		answer(w, map[string]any{"token_type": "Bearer", "expires_in": 3599, "access_token": "azure-token"})
		return
	}
	version := r.URL.Query().Get("api-version")
	switch {
	case r.Header.Get("Authorization") != "Bearer azure-token":
		refuseAzure(w, http.StatusUnauthorized, "InvalidAuthenticationToken", "The access token is invalid.")
	case r.URL.Path == "/subscriptions" && version == "2022-12-01":
		answer(w, map[string]any{"value": []map[string]string{{"subscriptionId": "sub-0"}, {"subscriptionId": "sub-1"}}})
	case version != "2018-05-01":
		refuseAzure(w, http.StatusBadRequest, "InvalidApiVersionParameter", "The api-version is invalid.")
	case r.URL.Path == "/subscriptions/sub-0/providers/Microsoft.Network/dnszones":
		answer(w, map[string]any{"value": []any{}})
	case r.URL.Path == "/subscriptions/sub-1/providers/Microsoft.Network/dnszones":
		a.zones(w, r)
	case strings.HasPrefix(r.URL.Path, azureGroup):
		a.zone(w, r, strings.Split(strings.TrimPrefix(r.URL.Path, azureGroup), "/"))
	default:
		refuseAzure(w, http.StatusNotFound, "ResourceNotFound", "The resource was not found.")
	}
}

// zones gives one domain at a time.
func (a *Azure) zones(w http.ResponseWriter, r *http.Request) {
	all := a.opened()
	at := max(0, slices.Index(all, r.URL.Query().Get("$skipToken")))
	out := map[string]any{"value": []any{}}
	if at < len(all) {
		out["value"] = []any{azureZone(all[at])}
	}
	if at+1 < len(all) {
		out["nextLink"] = "https://somewhere.example" + r.URL.Path + "?api-version=2018-05-01&$skipToken=" + all[at+1]
	}
	answer(w, out)
}

func (a *Azure) zone(w http.ResponseWriter, r *http.Request, parts []string) {
	domain, write := parts[0], r.Method != http.MethodGet
	switch {
	case !a.opens(domain):
		refuseAzure(w, http.StatusNotFound, "ResourceNotFound", "The Resource 'Microsoft.Network/dnszones/"+domain+"' was not found.")
	case write && a.readOnly:
		refuseAzure(w, http.StatusForbidden, "AuthorizationFailed", "The client does not have authorization to perform action.")
	case write && a.broken:
		w.WriteHeader(http.StatusInternalServerError)
	case len(parts) == 1 && !write:
		answer(w, azureZone(domain))
	case len(parts) == 3:
		a.set(w, r, domain, dns.Type(parts[1]), name(parts[2]))
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// azureLine is a value in its field.
type azureLine struct {
	IPv4 string   `json:"ipv4Address,omitempty"`
	IPv6 string   `json:"ipv6Address,omitempty"`
	Text []string `json:"value,omitempty"`
	NS   string   `json:"nsdname,omitempty"`
	Name string   `json:"cname,omitempty"`
}

func (a *Azure) set(w http.ResponseWriter, r *http.Request, domain string, t dns.Type, name string) {
	was := a.named(domain, name, t)
	target := a.targets[name]
	if t != dns.A {
		target = ""
	}
	tag := fmt.Sprint("tag-", a.version)
	exists := len(was) > 0 || target != ""
	if match := r.Header.Get("If-Match"); a.hurried && r.Method != http.MethodGet || match != "" && (match != tag || !exists) ||
		r.Header.Get("If-None-Match") == "*" && exists && r.Method == http.MethodPut {
		refuseAzure(w, http.StatusPreconditionFailed, "PreconditionFailed", "The condition set in the request was not satisfied.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		if !exists {
			refuseAzure(w, http.StatusNotFound, "NotFound", "The resource record '"+name+"' does not exist.")
			return
		}
		properties := map[string]any{"TTL": 3600, "metadata": a.metadata[name]}
		if target != "" {
			properties["targetResource"] = map[string]string{"id": target}
		}
		var lines []azureLine
		for _, one := range was {
			properties["TTL"] = one.TTL
			lines = append(lines, map[dns.Type]azureLine{
				dns.A: {IPv4: one.Value}, dns.AAAA: {IPv6: one.Value}, dns.TXT: {Text: []string{one.Value}}, dns.NS: {NS: one.Value}, dns.CNAME: {Name: one.Value},
			}[t])
		}
		if properties[string(t)+"Records"] = lines; t == dns.CNAME {
			delete(properties, "CNAMERecords")
			properties["CNAMERecord"] = lines[0]
		}
		answer(w, map[string]any{"etag": tag, "name": name, "properties": properties})
	case http.MethodDelete:
		if !exists {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		a.write(r, domain, was, nil)
	case http.MethodPut:
		var sent struct {
			Properties struct {
				TTL      int         `json:"TTL"`
				Metadata any         `json:"metadata"`
				A        []azureLine `json:"ARecords"`
				AAAA     []azureLine `json:"AAAARecords"`
				TXT      []azureLine `json:"TXTRecords"`
			} `json:"properties"`
		}
		_ = json.NewDecoder(r.Body).Decode(&sent)
		p := sent.Properties
		var now []dns.Record
		for _, l := range slices.Concat(p.A, p.AAAA, p.TXT) {
			now = append(now, dns.Record{Name: name, Type: t, TTL: p.TTL, Value: l.IPv4 + l.IPv6 + strings.Join(l.Text, "")})
		}
		if len(now) == 0 || p.TTL < 1 {
			refuseAzure(w, http.StatusBadRequest, "BadRequest", "The record set has no records.")
			return
		}
		a.metadata[name] = p.Metadata
		a.write(r, domain, was, now)
		answer(w, map[string]any{"name": name})
	}
}

func (a *Azure) write(r *http.Request, domain string, was, now []dns.Record) {
	for _, one := range was {
		a.remove(domain, one)
	}
	for _, one := range now {
		a.add(domain, one)
	}
	a.version++
	a.changed(r, domain)
}
