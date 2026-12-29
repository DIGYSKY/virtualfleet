package dns

import (
	"bytes"
	"cmp"
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/sigv4"
)

const (
	route53Server = "https://route53.amazonaws.com"
	route53Region = "us-east-1" // the only one that signs, wherever the servers are
	route53Space  = "https://route53.amazonaws.com/doc/2013-04-01/"
)

var route53Driver = driver{
	name: "AWS Route 53",
	keys: []key{
		{name: "access key ID", of: func(a *Account) *string { return &a.AccessKeyID }},
		{name: "secret access key", of: func(a *Account) *string { return &a.SecretAccessKey }},
	},
	page: func(string, ...string) string { return "https://console.aws.amazon.com/iam/home#/users" },
	advice: func(domains []string) string {
		return "Create a user for VirtualFleet, and never use the keys of the root user. Its policy only needs route53:ListHostedZones on everything, " +
			"and route53:ListResourceRecordSets and route53:ChangeResourceRecordSets on the hosted zone of " + list(domains, "and")
	},
	open: func(a Account, server string) Provider {
		r := &route53{caller: newCaller("AWS Route 53", cmp.Or(server, route53Server)+"/2013-04-01", explainRoute53), account: a}
		r.of = r
		r.zones.find = r.find
		return r
	},
}

type route53 struct {
	caller
	sets
	account Account
	zones   zones
}

func explainRoute53(resp *http.Response, answer io.Reader) error {
	var said struct {
		Code     string   `xml:"Error>Code"`
		Message  string   `xml:"Error>Message"`
		Messages []string `xml:"Messages>Message"` // of InvalidChangeBatch
	}
	_ = xml.NewDecoder(answer).Decode(&said) // the status is enough
	message := quoted(cmp.Or(said.Message, strings.Join(said.Messages, ", "), said.Code, resp.Status))
	out := &refusal{status: resp.StatusCode}
	switch {
	case said.Code == "InvalidClientTokenId":
		out.err = invalid("AWS does not know this access key: check its ID, it may also have been deleted")
	case said.Code == "SignatureDoesNotMatch" && !strings.Contains(message, "expired") && !strings.Contains(message, "not yet"):
		out.err = invalid("AWS refuses the signature: check the secret access key")
	case said.Code == "SignatureDoesNotMatch", said.Code == "RequestExpired":
		out.err = instance.Errorf(instance.CodeUnavailable, "AWS finds that the request has a wrong date: check the clock of the node (%s)", message)
	case said.Code == "Throttling", said.Code == "PriorRequestNotComplete":
		out.err = instance.Errorf(instance.CodeUnavailable, "AWS Route 53 is busy with another request: it will answer again later")
	case resp.StatusCode == http.StatusForbidden:
		out.rights = true
		out.err = invalid("AWS refuses this key here: %s", message)
	default:
		out.err = refused("AWS Route 53", resp, message)
	}
	return out
}

// ask sends and reads XML.
func (r *route53) ask(ctx context.Context, method, path string, body, into any) error {
	var data, text []byte
	if body != nil {
		var err error
		if data, err = xml.Marshal(body); err != nil {
			return err
		}
	}
	err := r.send(ctx, method, path, data, &text, func(req *http.Request) {
		req.Header.Set("Accept", "text/xml")
		if data != nil {
			req.Header.Set("Content-Type", "text/xml")
		}
		sigv4.Sign(req, sigv4.Sum(data), sigv4.Keys{ID: r.account.AccessKeyID, Secret: r.account.SecretAccessKey}, route53Region, "route53", time.Now())
	})
	if err != nil || into == nil {
		return err
	}
	if err := xml.NewDecoder(bytes.NewReader(text)).Decode(into); err != nil {
		return instance.Errorf(instance.CodeUnavailable, "AWS Route 53 gives an answer that VirtualFleet does not understand")
	}
	return nil
}

type route53Zone struct {
	ID      string `xml:"Id"`
	Name    string `xml:"Name"`
	Private bool   `xml:"Config>PrivateZone"`
}

// public lists the zones that the Internet may see.
func (r *route53) public(ctx context.Context) ([]route53Zone, error) {
	var out []route53Zone
	query := url.Values{"maxitems": {"100"}}
	for range maxPages {
		var got struct {
			Zones     []route53Zone `xml:"HostedZones>HostedZone"`
			Truncated bool          `xml:"IsTruncated"`
			Next      string        `xml:"NextMarker"`
		}
		if err := r.ask(ctx, http.MethodGet, "/hostedzone?"+sigv4.Query(query), nil, &got); err != nil {
			return nil, err
		}
		for _, z := range got.Zones {
			if z.Name = serverName(z.Name); !z.Private {
				z.ID = strings.TrimPrefix(z.ID, "/hostedzone/")
				out = append(out, z)
			}
		}
		if !got.Truncated || got.Next == "" {
			break
		}
		query.Set("marker", got.Next)
	}
	return out, nil
}

// Domains implements Provider. A key has no end.
func (r *route53) Domains(ctx context.Context) ([]string, time.Time, error) {
	zones, err := r.public(ctx)
	var out []string
	for _, z := range zones {
		out = append(out, z.Name)
	}
	slices.Sort(out)
	return slices.Compact(out), time.Time{}, err
}

func (r *route53) find(ctx context.Context, domain string) (string, error) {
	all, err := r.public(ctx)
	if err != nil {
		return "", err
	}
	var ids []string
	for _, z := range all {
		if z.Name == domain {
			ids = append(ids, z.ID)
		}
	}
	return onlyZone("AWS", domain, ids)
}

// onlyZone refuses to choose between two zones: only one of them is on the
// Internet, and nothing here says which one.
func onlyZone(name, domain string, ids []string) (string, error) {
	switch len(ids) {
	case 0:
		return "", instance.Errorf(instance.CodeNotFound, "this %s account has no public DNS zone for %s", name, domain)
	case 1:
		return ids[0], nil
	}
	return "", invalid("this %s account has %d public DNS zones for %s: keep only the one that the domain uses", name, len(ids), domain)
}

// Check implements Provider. To remove what does not exist changes nothing.
func (r *route53) Check(ctx context.Context, domain string) error {
	if _, err := r.read(ctx, domain, "", nil); err != nil {
		return err
	}
	nothing := set{Name: nowhere(), Type: TXT, TTL: 60, Values: []string{`"none"`}}
	err := r.change(ctx, domain, change{was: nothing, remove: nothing.Values})
	if statusOf(err) == http.StatusBadRequest {
		return nil
	}
	return err
}

// Servers implements Provider.
func (r *route53) Servers(ctx context.Context, domain string) ([]string, error) {
	return published(ctx, r, domain)
}

type route53Set struct {
	Name    string         `xml:"Name"`
	Type    Type           `xml:"Type"`
	ID      string         `xml:"SetIdentifier,omitempty"` // of one of several sets, chosen by a policy
	TTL     int            `xml:"TTL,omitempty"`
	Values  []route53Value `xml:"ResourceRecords>ResourceRecord,omitempty"`
	Alias   string         `xml:"AliasTarget>DNSName,omitempty"`
	Healthy string         `xml:"HealthCheckId,omitempty"`
}

type route53Value struct {
	Value string `xml:"Value"`
}

type route53Change struct {
	Action string     `xml:"Action"`
	Set    route53Set `xml:"ResourceRecordSet"`
}

type route53Batch struct {
	XMLName xml.Name        `xml:"ChangeResourceRecordSetsRequest"`
	Space   string          `xml:"xmlns,attr"`
	Comment string          `xml:"ChangeBatch>Comment"`
	Changes []route53Change `xml:"ChangeBatch>Changes>Change"`
}

func route53Records(zone string) string { return "/hostedzone/" + url.PathEscape(zone) + "/rrset" }

// The list starts at a name, in an order where the names under it come next.
func (r *route53) read(ctx context.Context, domain, name string, _ []Type) ([]set, error) {
	host := Join(name, domain)
	query := url.Values{"name": {host + "."}, "maxitems": {"100"}}
	var out []set
	for range maxPages {
		var got struct {
			Sets      []route53Set `xml:"ResourceRecordSets>ResourceRecordSet"`
			Truncated bool         `xml:"IsTruncated"`
			Name      string       `xml:"NextRecordName"`
			Type      string       `xml:"NextRecordType"`
			ID        string       `xml:"NextRecordIdentifier"`
		}
		err := r.zones.on(ctx, domain, func(zone string) error {
			return r.ask(ctx, http.MethodGet, route53Records(zone)+"?"+sigv4.Query(query), nil, &got)
		})
		if err != nil {
			return nil, err
		}
		for _, s := range got.Sets {
			if route53Name(s.Name) == host {
				out = append(out, s.set(name))
			}
		}
		if !got.Truncated || route53Name(got.Name) != host {
			break
		}
		query = url.Values{"name": {got.Name}, "type": {got.Type}, "maxitems": {"100"}}
		if got.ID != "" {
			query.Set("identifier", got.ID)
		}
	}
	return out, nil
}

// route53Name reads a name, where AWS writes a star in octal.
func route53Name(text string) string { return serverName(strings.ReplaceAll(text, `\052`, "*")) }

func (s route53Set) set(name string) set {
	out := set{Name: name, Type: s.Type, TTL: s.TTL}
	for _, v := range s.Values {
		out.Values = append(out.Values, v.Value)
	}
	switch {
	case s.Alias != "":
		out.Special = "alias of " + serverName(s.Alias)
	case s.ID != "":
		out.Special = strings.Join(out.Values, ", ") + " (routing policy " + s.ID + ")"
	case s.Healthy != "":
		out.Special = strings.Join(out.Values, ", ") + " (health check)"
	}
	if out.Special != "" {
		out.Values = nil
	}
	return out
}

func toRoute53(domain string, s set, values []string) route53Set {
	out := route53Set{Name: Join(s.Name, domain) + ".", Type: s.Type, TTL: s.TTL}
	for _, v := range values {
		out.Values = append(out.Values, route53Value{quote(s.Type, v)})
	}
	return out
}

// change replaces the set at once. AWS refuses it all when the set is no longer
// the one that was read.
func (r *route53) change(ctx context.Context, domain string, c change) error {
	batch := route53Batch{Space: route53Space, Comment: providerNote}
	if len(c.was.Values) > 0 {
		batch.Changes = append(batch.Changes, route53Change{"DELETE", toRoute53(domain, c.was, c.was.Values)})
	}
	if left := c.after(); len(left) > 0 {
		batch.Changes = append(batch.Changes, route53Change{"CREATE", toRoute53(domain, c.was, left)})
	}
	return r.zones.on(ctx, domain, func(zone string) error {
		return r.ask(ctx, http.MethodPost, route53Records(zone), batch, nil)
	})
}
