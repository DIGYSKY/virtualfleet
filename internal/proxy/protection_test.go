package proxy

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/credentials"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

// These tests attack what keeps strangers out of an entrypoint (ADR-0056), from
// outside, as a visitor would.

// secured is an HTTPS entrypoint of the machine for a domain.
func secured(t *testing.T, id, host string, handler http.HandlerFunc) traffic.Route {
	t.Helper()
	keys, err := credentials.Certificate(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	pair := pem(t, keys)
	r := webRoute(freePort(t), site(t, id, handler))
	r.ID, r.Protocol, r.Host, r.Certificate = id, traffic.HTTPS, host, &pair
	return r
}

// visitor sends requests to a port, whatever their domain. Its TLS says `sni`.
func visitor(t *testing.T, at, sni string) *http.Client {
	t.Helper()
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{ServerName: sni, InsecureSkipVerify: true}, ForceAttemptHTTP2: true, //nolint:gosec // looks at what answers
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "tcp", at)
		},
	}
	t.Cleanup(transport.CloseIdleConnections)
	return &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func send(t *testing.T, client *http.Client, method, page, body string, headers ...string) (reply, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, page, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(headers); i += 2 {
		if headers[i] == "Host" {
			req.Host = headers[i+1]
			continue
		}
		req.Header.Add(headers[i], headers[i+1])
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	text, _ := io.ReadAll(resp.Body)
	return reply{resp.StatusCode, resp.Header, resp.Cookies()}, string(text)
}

var formType = []string{"Content-Type", "application/x-www-form-urlencoded"}

func passwordForm(password string) string { return url.Values{gateField: {password}}.Encode() }

// The address of a visitor is the one of its connection. Nothing that it writes
// changes that, and the program behind only hears about the true one.
func TestForgedAddresses(t *testing.T) {
	p := start(t)
	var reached atomic.Int32
	seen := make(chan string, 10)
	route := webRoute(freePort(t), site(t, "a", func(_ http.ResponseWriter, r *http.Request) {
		reached.Add(1)
		seen <- r.Header.Get("X-Forwarded-For")
	}))
	route.Address = "" // in IPv4 and in IPv6 on the same port, as in public
	set := func(from ...string) {
		route.Restricted, route.From = true, nil
		for _, f := range from {
			route.From = append(route.From, netip.MustParsePrefix(f))
		}
		p.Set([]traffic.Route{route})
	}
	four, six := fmt.Sprintf("127.0.0.1:%d", route.Port), fmt.Sprintf("[::1]:%d", route.Port)
	const allowed = "203.0.113.7"
	set(allowed+"/32", "2001:db8::/32")
	ready(t, p, 1)
	for _, at := range []string{four, six} {
		client := visitor(t, at, "")
		for _, name := range []string{
			"X-Forwarded-For", "X-Real-IP", "Forwarded", "True-Client-IP", "CF-Connecting-IP", "X-Client-IP", "X-Originating-IP", "X-Remote-Addr", "Via",
		} {
			value := allowed
			if name == "Forwarded" {
				value = "for=" + allowed
			}
			if resp, _ := send(t, client, "GET", "http://shop.example.org/", "", name, value); resp.StatusCode != http.StatusNotFound {
				t.Errorf("%s from %s: %d", name, at, resp.StatusCode)
			}
		}
	}
	if n := reached.Load(); n > 0 {
		t.Fatalf("%d requests went through", n)
	}

	// Each family needs its own address: an IPv4 one on a port for both is still one.
	set("127.0.0.1/32")
	if resp, _ := send(t, visitor(t, four, ""), "GET", "http://shop.example.org/", "", "X-Forwarded-For", allowed); resp.StatusCode != http.StatusOK {
		t.Errorf("from an allowed address: %d", resp.StatusCode)
	} else if got := <-seen; got != "127.0.0.1" {
		t.Errorf("the program believes that the visitor is %q", got)
	}
	if resp, _ := send(t, visitor(t, six, ""), "GET", "http://shop.example.org/", ""); resp.StatusCode != http.StatusNotFound {
		t.Errorf("in IPv6, with only an address in IPv4: %d", resp.StatusCode)
	}
	set("::1/128")
	if resp, _ := send(t, visitor(t, six, ""), "GET", "http://shop.example.org/", ""); resp.StatusCode != http.StatusOK {
		t.Errorf("from an allowed address in IPv6: %d", resp.StatusCode)
	}
}

// A connection that stays open does not keep the rights of its first request.
func TestAnAddressTakenAwayFromAnOpenConnection(t *testing.T) {
	p := start(t)
	route := secured(t, "r1", "shop.example.org", nil)
	route.Restricted, route.From = true, []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
	p.Set([]traffic.Route{route})
	ready(t, p, 1)
	client := visitor(t, address(route), "shop.example.org")
	if resp, _ := send(t, client, "GET", "https://shop.example.org/", ""); resp.StatusCode != http.StatusOK {
		t.Fatalf("from an allowed address: %d", resp.StatusCode)
	}
	route.From = []netip.Prefix{netip.MustParsePrefix("203.0.113.7/32")}
	p.Set([]traffic.Route{route})
	if resp, _ := send(t, client, "GET", "https://shop.example.org/", ""); resp.StatusCode != http.StatusNotFound {
		t.Errorf("on the same connection, afterwards: %d", resp.StatusCode)
	}
}

// Nothing reaches the program before the password, however the request is written.
func TestNoWayAroundThePassword(t *testing.T) {
	p := start(t)
	var reached atomic.Int32
	closed := secured(t, "closed", "shop.example.org", func(http.ResponseWriter, *http.Request) { reached.Add(1) })
	closed.Password = hashed(t, "open sesame")
	open := secured(t, "open", "blog.example.org", nil)
	open.Port = closed.Port
	p.Set([]traffic.Route{closed, open})
	until(t, "the sites are ready", func() bool {
		return !slices.ContainsFunc([]string{"closed", "open"}, func(id string) bool { return reading(p, id).Backends[0].Health != traffic.Ready })
	})
	client := visitor(t, address(closed), "shop.example.org")
	const page = "https://shop.example.org/admin"
	for _, method := range []string{"GET", "HEAD", "PUT", "PATCH", "DELETE", "OPTIONS", "PROPFIND", "POST"} {
		if resp, _ := send(t, client, method, page, ""); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s: %d", method, resp.StatusCode)
		}
	}
	for name, headers := range map[string][]string{
		"upper case":            {"Host", "SHOP.Example.ORG"},
		"trailing dot":          {"Host", "shop.example.org."},
		"port":                  {"Host", fmt.Sprintf("shop.example.org:%d", closed.Port)},
		"password as Basic":     {"Authorization", "Basic b3BlbjpvcGVuIHNlc2FtZQ=="},
		"local address":         {"X-Forwarded-For", "127.0.0.1"},
		"another URL":           {"X-Original-URL", "/health", "X-Rewrite-URL", "/health"},
		"empty cookie":          {"Cookie", gate{id: "closed"}.cookie() + "="},
		"cookie without a hash": {"Cookie", gate{id: "closed"}.cookie() + "=" + gate{id: "closed"}.sign("9999999999")},
		"challenge page":        {"User-Agent", "Let's Encrypt validation server"},
	} {
		if resp, _ := send(t, client, "GET", page, "", headers...); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s: %d", name, resp.StatusCode)
		}
	}
	// The TLS of a site that is open, then the domain of the one that is not.
	other := visitor(t, address(closed), "blog.example.org")
	if resp, _ := send(t, other, "GET", "https://blog.example.org/", ""); resp.StatusCode != http.StatusOK {
		t.Errorf("the site that is open: %d", resp.StatusCode)
	}
	if resp, _ := send(t, other, "GET", "https://blog.example.org/", "", "Host", "shop.example.org"); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("another domain than the one of TLS: %d", resp.StatusCode)
	}
	if n := reached.Load(); n > 0 {
		t.Errorf("%d requests went through", n)
	}

	// Once in, the program gets the credentials that are for it.
	resp, _ := send(t, client, "POST", page, passwordForm("open sesame"), formType...)
	if len(resp.Cookies) != 1 || resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("right password: %d", resp.StatusCode)
	}
	pass := resp.Cookies[0].Name + "=" + resp.Cookies[0].Value
	if resp, _ := send(t, client, "DELETE", page, "", "Cookie", pass); resp.StatusCode != http.StatusOK || reached.Load() != 1 {
		t.Errorf("with the cookie: %d", resp.StatusCode)
	}
}

// Whoever is not on the list does not even learn that there is a password.
func TestAddressesThenPassword(t *testing.T) {
	p := start(t)
	route := secured(t, "r1", "shop.example.org", nil)
	route.Password, route.Restricted = hashed(t, "open sesame"), true
	route.From = []netip.Prefix{netip.MustParsePrefix("203.0.113.7/32")}
	p.Set([]traffic.Route{route})
	client := visitor(t, address(route), "shop.example.org")
	if resp, _ := send(t, client, "POST", "https://shop.example.org/", passwordForm("open sesame"), formType...); resp.StatusCode != http.StatusNotFound || len(resp.Cookies) > 0 {
		t.Errorf("a stranger with the password: %d", resp.StatusCode)
	}
	route.From = []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}
	p.Set([]traffic.Route{route})
	if resp, _ := send(t, client, "GET", "https://shop.example.org/", ""); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("an allowed address without the password: %d", resp.StatusCode)
	}
}

func TestWebSocketBehindAPassword(t *testing.T) {
	p := start(t)
	var reached atomic.Int32
	route := webRoute(freePort(t), site(t, "a", func(w http.ResponseWriter, _ *http.Request) {
		reached.Add(1)
		w.Header().Set("Connection", "Upgrade")
		w.Header().Set("Upgrade", "websocket")
		w.WriteHeader(http.StatusSwitchingProtocols)
		conn, rw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_, _ = io.Copy(conn, rw)
		_ = conn.Close()
	}))
	route.Password = hashed(t, "open sesame")
	p.Set([]traffic.Route{route})
	ready(t, p, 1)
	upgrade := func(headers string) (net.Conn, *bufio.Reader, int) {
		t.Helper()
		conn, err := net.Dial("tcp", address(route))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		_, _ = io.WriteString(conn, "GET /live HTTP/1.1\r\nHost: x\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n"+headers+"\r\n")
		in := bufio.NewReader(conn)
		resp, err := http.ReadResponse(in, nil)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return conn, in, resp.StatusCode
	}
	if _, _, code := upgrade(""); code != http.StatusUnauthorized || reached.Load() > 0 {
		t.Errorf("without the password: %d", code)
	}
	resp, _ := send(t, visitor(t, address(route), ""), "POST", "http://x/", passwordForm("open sesame"), formType...)
	conn, in, code := upgrade("Cookie: " + resp.Cookies[0].Name + "=" + resp.Cookies[0].Value + "\r\n")
	if code != http.StatusSwitchingProtocols {
		t.Fatalf("with the password: %d", code)
	}
	_, _ = io.WriteString(conn, "hello\n")
	if line, _ := in.ReadString('\n'); line != "hello\n" {
		t.Errorf("echo = %q", line)
	}
}

// The authority that certifies the domain and the health checks still come in.
func TestWhatAProtectionLetsThrough(t *testing.T) {
	p := start(t)
	route := secured(t, "r1", "shop.example.org", nil)
	route.Password, route.Restricted = hashed(t, "open sesame"), true
	route.From = []netip.Prefix{netip.MustParsePrefix("203.0.113.7/32")}
	route.Challenge = route.Certificate
	p.Set([]traffic.Route{route})
	ready(t, p, 1)                                                                                                                                          // by an HTTP check of /health
	conn, err := tls.Dial("tcp", address(route), &tls.Config{ServerName: "shop.example.org", NextProtos: []string{"acme-tls/1"}, InsecureSkipVerify: true}) //nolint:gosec // looks at the certificate
	if err != nil {
		t.Fatal(err)
	}
	if conn.ConnectionState().NegotiatedProtocol != "acme-tls/1" {
		t.Error("the challenge was not negotiated")
	}
	_ = conn.Close()
}
