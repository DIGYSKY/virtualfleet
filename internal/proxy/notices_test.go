package proxy

import (
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

// answer is what a visitor gets.
type answer struct {
	StatusCode int
	Header     http.Header
}

// visit asks for a page with some headers.
func visit(t *testing.T, method, url string, headers ...string) (answer, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	return answer{resp.StatusCode, resp.Header}, string(body)
}

func TestMaintenance(t *testing.T) {
	p := start(t)
	asked := 0
	r := webRoute(freePort(t), site(t, "a", func(http.ResponseWriter, *http.Request) { asked++ }))
	r.Password, r.Counting = "a hash", &traffic.Counting{Key: []byte("key")}
	r.Maintenance = new("Back at <b>6 pm</b>")
	p.Set([]traffic.Route{r})

	page := "http://" + address(r) + "/shop?a=1&b=2"
	for _, c := range []struct {
		method  string
		headers []string
		has     []string
		hasNot  string
	}{
		{"GET", []string{"Accept", "text/html", "Accept-Language", "fr-FR,fr"}, []string{`<html lang="fr">`, "Ce site est en maintenance", "Back at &lt;b&gt;6 pm&lt;/b&gt;", `href="/shop?a=1&amp;b=2"`}, "<b>"},
		{"GET", []string{"Accept", "text/html,*/*"}, []string{"This site is in maintenance", "Try again"}, "<b>"},
		{"POST", []string{"Accept", "text/html"}, []string{"This site is in maintenance"}, "Try again"},
		{"GET", []string{"Accept", "text/html", "Sec-Fetch-Dest", "empty"}, []string{"503 This site is in maintenance: Back at"}, "<html"},
		{"GET", nil, []string{"503 This site is in maintenance: Back at"}, "<html"},
		{"HEAD", []string{"Accept", "text/html"}, nil, "html"},
	} {
		resp, body := visit(t, c.method, page, c.headers...)
		if resp.StatusCode != http.StatusServiceUnavailable || resp.Header.Get("Retry-After") != "600" || resp.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s %v: %d %v", c.method, c.headers, resp.StatusCode, resp.Header)
		}
		for _, has := range c.has {
			if !strings.Contains(body, has) {
				t.Errorf("%s %v: no %q in %s", c.method, c.headers, has, body)
			}
		}
		if strings.Contains(body, c.hasNot) {
			t.Errorf("%s %v: %q in %s", c.method, c.headers, c.hasNot, body)
		}
	}
	if asked > 0 {
		t.Errorf("the instance got %d requests", asked)
	}

	r.Maintenance = new("")
	p.Set([]traffic.Route{r})
	if _, body := visit(t, "GET", page, "Accept", "text/html"); !strings.Contains(body, "It will be back soon.") {
		t.Errorf("the usual words: %s", body)
	}
	r.Maintenance, r.Password = nil, ""
	p.Set([]traffic.Route{r})
	until(t, "the site is back", func() bool { resp, _ := visit(t, "GET", page); return resp.StatusCode == http.StatusOK })
}

// TestPageWhenNobodyAnswers looks at what people and programs see.
func TestPageWhenNobodyAnswers(t *testing.T) {
	p := start(t)
	r := webRoute(freePort(t))
	p.Set([]traffic.Route{r})
	p.mu.Lock()
	p.routes["r1"].pool.patience = time.Time{} // as long after the start
	p.mu.Unlock()
	resp, body := visit(t, "GET", "http://"+address(r)+"/", "Accept", "text/html", "Accept-Language", "fr")
	if resp.StatusCode != http.StatusServiceUnavailable || resp.Header.Get("Retry-After") != "5" || !strings.Contains(body, "pas disponible pour le moment") {
		t.Errorf("people: %d %s", resp.StatusCode, body)
	}
	if _, body := visit(t, "GET", "http://"+address(r)+"/"); !strings.HasPrefix(body, "503 This site is not available right now") {
		t.Errorf("programs: %s", body)
	}

	cut := site(t, "cut", func(w http.ResponseWriter, _ *http.Request) {
		conn, _, _ := http.NewResponseController(w).Hijack()
		_ = conn.Close()
	})
	r.Backends = []traffic.Backend{cut}
	p.Set([]traffic.Route{r})
	until(t, "the instance is ready", func() bool { return reading(p, "r1").Backends[0].Health == traffic.Ready })
	if resp, body := visit(t, "POST", "http://"+address(r)+"/", "Accept", "text/html"); resp.StatusCode != http.StatusBadGateway || !strings.Contains(body, "not available right now") {
		t.Errorf("an answer that is cut: %d %s", resp.StatusCode, body)
	}
}

func TestVisitorLimit(t *testing.T) {
	p := start(t)
	r := webRoute(freePort(t), site(t, "a", nil))
	r.VisitorLimit, r.Relays = 10, []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
	p.Set([]traffic.Route{r})
	until(t, "the instance is ready", func() bool { return reading(p, "r1").Backends[0].Health == traffic.Ready })
	ask := func(from string) answer {
		resp, _ := visit(t, "GET", "http://"+address(r)+"/", "X-Forwarded-For", from)
		return resp
	}
	for i := range 10 {
		if resp := ask("203.0.113.7"); resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d: %d", i, resp.StatusCode)
		}
	}
	if resp := ask("203.0.113.7"); resp.StatusCode != http.StatusTooManyRequests || resp.Header.Get("Retry-After") != "6" {
		t.Errorf("one too many: %d, again in %q s", resp.StatusCode, resp.Header.Get("Retry-After"))
	}
	if resp := ask("203.0.113.8"); resp.StatusCode != http.StatusOK {
		t.Errorf("somebody else: %d", resp.StatusCode)
	}
	p.Set([]traffic.Route{r}) // nothing changed: the count goes on
	if resp := ask("203.0.113.7"); resp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("after another setting: %d", resp.StatusCode)
	}
	r.VisitorLimit = 0
	p.Set([]traffic.Route{r})
	if resp := ask("203.0.113.7"); resp.StatusCode != http.StatusOK {
		t.Errorf("without a limit: %d", resp.StatusCode)
	}
}

func TestLimiter(t *testing.T) {
	var journal strings.Builder
	now, l := time.Now(), newLimiter(60, slog.New(slog.NewTextHandler(&journal, nil)))
	home := placeOf(net.JoinHostPort("2001:db8:1:2::3", "1"))
	for range 60 {
		if wait := l.take(home, now); wait != 0 {
			t.Fatalf("waits %s", wait)
		}
	}
	// The same home, with another address.
	if wait := l.take(placeOf(net.JoinHostPort("2001:db8:1:2::4", "1")), now); wait != time.Second {
		t.Errorf("waits %s", wait)
	}
	if wait := l.take(home, now.Add(time.Second)); wait != 0 {
		t.Errorf("waits %s a second later", wait)
	}

	if said := journal.String(); strings.Count(said, "\n") != 1 || !strings.Contains(said, "refused=1") || strings.Contains(said, "2001") {
		t.Errorf("the journal: %s", said)
	}

	// A crowd takes no more room, and is let through. Those who asked too much still wait.
	for i := range maxAsking + 10 {
		if wait := l.take(netip.MustParsePrefix(fmt.Sprintf("10.%d.%d.%d/32", i>>16, i>>8&255, i&255)), now.Add(time.Second)); wait != 0 {
			t.Fatalf("number %d waits", i)
		}
	}
	if len(l.known) > maxAsking {
		t.Errorf("%d addresses", len(l.known))
	}
	if l.take(home, now.Add(time.Second)) == 0 {
		t.Error("a crowd freed the one who asked too much")
	}
	l.take(netip.MustParsePrefix("192.0.2.1/32"), now.Add(time.Hour))
	if len(l.known) != 1 {
		t.Errorf("%d addresses an hour later", len(l.known))
	}
}
