package cli

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestVisitsFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<p>hello</p>")
	}))
	defer site.Close()
	h.ctrs.SetAddress("127.0.0.1")
	_, sitePort, _ := net.SplitHostPort(site.Listener.Addr().String())
	port := freePort(t)
	h.ok("add ctr shop image=x")
	h.ok("add entrypoint shop-in proto=http listen=127.0.0.1:" + port + " target=shop:" + sitePort)
	if _, out, stderr := h.run("", "visits shop-in"); !strings.Contains(stderr, "vfctl set entrypoint shop-in visits=on") || !strings.Contains(out, "0 (0 today)") {
		t.Errorf("before: %s %s", out, stderr)
	}
	h.ok("set entrypoint shop-in visits=on relays=cloudflare,127.0.0.1 uncounted=203.0.113.9 visitor-limit=300 message=Soon")
	out := h.ok("status entrypoint shop-in")
	for _, want := range []string{"behind the relays  127.0.0.1, cloudflare", `counted, see "vfctl visits shop-in", but those of 203.0.113.9`, "limit per visitor  300 requests a minute", "maintenance says   Soon"} {
		if !strings.Contains(out, want) {
			t.Errorf("status = %s, want %s", out, want)
		}
	}
	browse := func(path string) int {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+port+path, nil)
		req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0")
		req.Header.Set("Accept", "text/html")
		req.Header.Set("X-Forwarded-For", "203.0.113.7")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0
		}
		_ = res.Body.Close()
		return res.StatusCode
	}
	for range 100 {
		if browse("/menu") == http.StatusOK {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	browse("/order")
	for range 100 {
		if out = h.ok("visits shop-in --period 7d"); strings.Contains(out, "2 (2 today)") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	for _, want := range []string{"visitors     1 (1 today)", "pages seen   2 (2 today)", "/menu", "/order", "VISITOR"} {
		if !strings.Contains(out, want) {
			t.Errorf("visits = %s, want %s", out, want)
		}
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	visitor, _, _ := strings.Cut(lines[len(lines)-1], " ")
	if out := h.ok("visits shop-in --visitor " + visitor); !strings.Contains(out, "/menu") || strings.Index(out, "/menu") > strings.Index(out, "/order") {
		t.Errorf("visitor = %s", out)
	}
	if code, _, _ := h.run("", "visits shop-in --visitor nobody"); code != ExitNotFound {
		t.Errorf("an unknown visitor: exit %d", code)
	}
	if code, _, _ := h.run("", "visits shop-in --period 1h"); code != ExitUsage {
		t.Errorf("an unknown period: exit %d", code)
	}
	if code, _, stderr := h.run("n\n", "delete visits shop-in"); code != ExitError || !strings.Contains(stderr, "erase everything that is known of the visitors of shop-in") {
		t.Errorf("reply n: exit %d, %s", code, stderr)
	}
	h.ok("delete visits shop-in --yes")
	if out := h.ok("visits shop-in"); !strings.Contains(out, "0 (0 today)") {
		t.Errorf("once erased: %s", out)
	}
	h.ok("settings visits-history=3mo visits-limit=50M visits-places=off")
	out = h.ok("settings")
	for _, want := range []string{"3mo", "50M"} {
		if !strings.Contains(out, want) {
			t.Errorf("settings = %s, want %s", out, want)
		}
	}
	if code, _, _ := h.run("", "settings visits-history=3"); code != ExitUsage {
		t.Errorf("without a unit: exit %d", code)
	}
}

func TestMaintenance(t *testing.T) {
	h := newHost(t)
	h.ctrs.SetAddress("127.0.0.1")
	h.ok("add ctr shop image=x")
	h.ok("add entrypoint shop-in proto=http listen=127.0.0.1:" + freePort(t) + " target=shop:80 maintenance=on visitor-limit=300")
	if out := h.ok("list entrypoint"); !strings.Contains(out, "maintenance") {
		t.Errorf("list = %s", out)
	}
	h.ok("set entrypoint shop-in maintenance=off visitor-limit=none")
	if out := h.ok("status entrypoint shop-in"); strings.Contains(out, "maintenance") || strings.Contains(out, "per visitor") {
		t.Errorf("status = %s", out)
	}
}
