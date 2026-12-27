package core

import (
	"bytes"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/certs"
	"github.com/DIGYSKY/virtualfleet/internal/certs/certstest"
	"github.com/DIGYSKY/virtualfleet/internal/host"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/proxy"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

const face = "virtualfleet" + certstest.Domain

// withInterface restarts the node with a web interface on a free port.
func withInterface(t *testing.T, authority func(port int) certs.Authority) *node {
	t.Helper()
	n := newNode(t)
	n.shutdown()
	n.face = freePort(t)
	pair := selfSigned(t, "localhost")
	keys, err := tls.X509KeyPair(pair.Chain, pair.Key)
	if err != nil {
		t.Fatal(err)
	}
	n.own = proxy.Interface{Certificate: keys, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "virtualfleet") })}
	if authority != nil {
		n.authority = authority(int(n.face))
	}
	n.boot()
	return n
}

func (n *node) setInterface(change InterfaceChange) error {
	_, err := n.ChangeSettings(n.t.Context(), SettingsChange{Interface: &change})
	return err
}

func (n *node) access() InterfaceAccess {
	n.t.Helper()
	a, err := n.Interface(n.t.Context())
	if err != nil {
		n.t.Fatal(err)
	}
	return a
}

// visit opens the page of a domain, and tells who the certificate is for.
func (n *node) visit(host string) (page, certified string) {
	n.t.Helper()
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		DisableKeepAlives: true, TLSClientConfig: &tls.Config{ServerName: host, InsecureSkipVerify: true}, //nolint:gosec // a test
	}}
	req, err := http.NewRequestWithContext(n.t.Context(), http.MethodGet, "https://"+net.JoinHostPort("127.0.0.1", strconv.Itoa(int(n.face))), nil)
	if err != nil {
		n.t.Fatal(err)
	}
	req.Host = host
	resp, err := client.Do(req)
	if err != nil {
		return "", ""
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	return string(body), resp.TLS.PeerCertificates[0].DNSNames[0]
}

func TestInterfaceOnItsDomain(t *testing.T) {
	n := withInterface(t, nil)
	if a := n.access(); a.Host != "" || a.Certificate != nil {
		t.Errorf("at first: %+v", a)
	}
	if err := n.setInterface(InterfaceChange{Host: new("VirtualFleet.Example.org."), Source: new(SourceVirtualFleet)}); err != nil {
		t.Fatal(err)
	}
	if page, who := n.visit(face); page != "virtualfleet" || who != "localhost" {
		t.Errorf("page %q with the certificate of %q", page, who)
	}
	if a := n.access(); a.Host != face || a.Problem != "" || a.Certificate != nil {
		t.Errorf("access = %+v", a)
	}

	// The entrypoints share its port, but not its domain.
	site := n.site(hello)
	n.create("web")
	keys := selfSigned(t, "shop.example.org")
	req := entry("shop", "web", n.face, site)
	req.Address, req.Protocol, req.Host, req.Keys, req.Redirect = nil, new(traffic.HTTPS), new("shop.example.org"), &keys, new(false)
	n.open(req)
	n.eventually("the site answers", func() bool { page, _ := n.visit("shop.example.org"); return page == "hello" })
	if page, _ := n.visit(face); page != "virtualfleet" {
		t.Errorf("the interface shows %q", page)
	}
	_, err := n.ChangeEntrypoint(t.Context(), EntrypointRequest{Name: "shop", Host: new(face)})
	n.refuses(instance.CodeDomainInUse, "interface of VirtualFleet", err)
	n.refuses(instance.CodeDomainInUse, "shop", n.setInterface(InterfaceChange{Host: new("shop.example.org")}))
	if _, err := n.Entrypoint(t.Context(), interfaceName); instance.CodeOf(err) != instance.CodeNotFound {
		t.Errorf("the interface passes for an entrypoint: %v", err)
	}
	_, err = n.PlanCreate(t.Context(), CreateRequest{Name: "other", Kind: instance.Container, Spec: instance.Spec{
		Image: "nginx", Ports: []instance.Port{{Host: n.face, Container: 80, Protocol: "tcp"}},
	}})
	n.refuses(instance.CodePortInUse, "already used", err)

	if err := n.setInterface(InterfaceChange{Host: new("")}); err != nil {
		t.Fatal(err)
	}
	if page, _ := n.visit(face); page == "virtualfleet" {
		t.Error("the interface still answers")
	}
}

func TestInterfaceWithACertificateOfTheUser(t *testing.T) {
	n := withInterface(t, nil)
	good, bad := selfSigned(t, face), selfSigned(t, "other.example.org")
	n.refuses(instance.CodeInvalid, "domain", n.setInterface(InterfaceChange{Keys: &good}))
	n.refuses(instance.CodeInvalid, "missing", n.setInterface(InterfaceChange{Host: new(face), Source: new(SourceOwn)}))
	n.refuses(instance.CodeInvalid, "full domain", n.setInterface(InterfaceChange{Host: new("nas")}))
	if err := n.setInterface(InterfaceChange{Host: new(face), Keys: &good}); err != nil {
		t.Fatal(err)
	}
	// What is refused changes nothing.
	n.refuses(instance.CodeInvalid, "other.example.org", n.setInterface(InterfaceChange{Keys: &bad}))
	n.refuses(instance.CodeInvalid, "not for", n.setInterface(InterfaceChange{Host: new("new.example.org")}))
	if page, who := n.visit(face); page != "virtualfleet" || who != face {
		t.Errorf("page %q with the certificate of %q", page, who)
	}

	n.shutdown()
	if data, err := os.ReadFile(n.path); err != nil || bytes.Contains(data, []byte("PRIVATE KEY")) {
		t.Errorf("the key is in clear in the state: %v", err)
	}
	n.boot()
	n.eventually("the certificate is back", func() bool { _, who := n.visit(face); return who == face })
	if c := n.access().Certificate; c == nil || c.Auto || c.State != CertificateValid || c.NotAfter.IsZero() {
		t.Errorf("certificate = %+v", c)
	}
}

func TestInterfaceWithAnAutomaticCertificate(t *testing.T) {
	n := withInterface(t, func(port int) certs.Authority { return certstest.New(t, port) })
	// A domain that the authority does not find: the previous certificate stays.
	lost := "virtualfleet.example.net"
	mine := selfSigned(t, lost)
	if err := n.setInterface(InterfaceChange{Host: &lost, Keys: &mine}); err != nil {
		t.Fatal(err)
	}
	if err := n.setInterface(InterfaceChange{Source: new(SourceAuto)}); err != nil {
		t.Fatal(err)
	}
	n.eventually("the authority refuses", func() bool { return n.access().Certificate.State == CertificateFailed })
	if c := n.access().Certificate; c.Reason != certs.Domain || c.NextTry.IsZero() {
		t.Errorf("certificate = %+v", c)
	}
	if page, who := n.visit(lost); page != "virtualfleet" || who != lost {
		t.Errorf("page %q with the certificate of %q", page, who)
	}
	n.eventually("an alert tells it", func() bool {
		list, err := n.Alerts(t.Context())
		return err == nil && len(list) == 1 && list[0].Kind == CertificateAlert && list[0].Entrypoint == ""
	})

	if err := n.setInterface(InterfaceChange{Host: new(face)}); err != nil {
		t.Fatal(err)
	}
	n.eventually("the certificate is there", func() bool { return n.access().Certificate.State == CertificateValid })
	n.eventually("the page has it", func() bool { page, who := n.visit(face); return page == "virtualfleet" && who == face })
	if c := n.access().Certificate; !c.Auto || !strings.HasPrefix(c.Issuer, "Pebble") {
		t.Errorf("certificate = %+v", c)
	}
}

func TestInterfaceOpenToTheInternet(t *testing.T) {
	n := withInterface(t, nil)
	n.own.Open = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "open") })
	n.shutdown()
	n.boot()
	keys := selfSigned(t, face)
	n.refuses(instance.CodeInvalid, "give the domain", n.setInterface(InterfaceChange{Open: new(true)}))
	n.refuses(instance.CodeInvalid, "certificate that the browsers know", n.setInterface(InterfaceChange{Host: new(face), Source: new(SourceVirtualFleet), Open: new(true)}))
	if err := n.setInterface(InterfaceChange{Host: new(face), Keys: &keys}); err != nil {
		t.Fatal(err)
	}
	if page, _ := n.visit(face); page != "virtualfleet" || n.access().Open {
		t.Errorf("the interface opened by itself: %q", page)
	}
	n.host.sees(host.Reach{Addresses: []string{ourIPv4}, Public: []string{ourIPv4}, Local: "192.168.1.20", Found: host.FoundRefused})
	if err := n.setInterface(InterfaceChange{Open: new(true)}); err != nil {
		t.Fatal(err)
	}
	if page, _ := n.visit(face); page != "open" {
		t.Errorf("once open: %q", page)
	}
	n.eventually("the scout looks at it", func() bool { r := n.access().Reach; return r != nil && r.ForwardTo == "192.168.1.20" })
	n.refuses(instance.CodeInvalid, "certificate that the browsers know", n.setInterface(InterfaceChange{Source: new(SourceVirtualFleet)}))

	if err := n.setInterface(InterfaceChange{Open: new(false)}); err != nil {
		t.Fatal(err)
	}
	if page, _ := n.visit(face); page != "virtualfleet" || n.access().Reach != nil {
		t.Errorf("once closed: %q", page)
	}
	if err := n.setInterface(InterfaceChange{Open: new(true)}); err != nil {
		t.Fatal(err)
	}
	if err := n.setInterface(InterfaceChange{Host: new("")}); err != nil {
		t.Fatal(err)
	}
	if err := n.setInterface(InterfaceChange{Host: new(face), Keys: &keys}); err != nil {
		t.Fatal(err)
	}
	if n.access().Open {
		t.Error("a new domain must be opened again")
	}
}

// The network of the home does not always come back in by its public address.
func TestTheSubdomainOfTheInterfaceFollowsItsOpening(t *testing.T) {
	n := newRegistrarNode(t)
	n.shutdown()
	n.face = freePort(t)
	say := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "virtualfleet") })
	n.own = proxy.Interface{Handler: say, Open: say}
	n.boot()
	keys := selfSigned(t, face)
	name := strings.TrimSuffix(face, "."+ourDomain)
	change := func(c InterfaceChange) {
		t.Helper()
		if err := n.setInterface(c); err != nil {
			t.Fatal(err)
		}
	}
	change(InterfaceChange{Host: new(face), Keys: &keys})
	n.online(name, "A 192.168.1.20")
	if d := n.sub(face); d.Inherits || len(d.LeadsTo) != 1 {
		t.Errorf("subdomain = %+v", d)
	}
	change(InterfaceChange{Open: new(true)})
	n.online(name, "A "+ourIPv4, "AAAA "+ourIPv6)
	change(InterfaceChange{Open: new(false)})
	n.online(name, "A 192.168.1.20")
	if _, err := n.SetSubdomain(t.Context(), face, []string{"10.0.0.9"}); err != nil {
		t.Fatal(err)
	}
	n.online(name, "A 10.0.0.9")
	change(InterfaceChange{Host: new("")})
	n.online(name, "A 10.0.0.9") // someone asked for it
}
