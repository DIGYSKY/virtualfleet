package proxy

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

const browser = "Mozilla/5.0 (X11; Linux x86_64; rv:150.0) Gecko/20100101 Firefox/150.0"

// watched is a proxy that counts the visitors of a site, and what it read so far.
type watched struct {
	t     *testing.T
	proxy *Proxy
	route traffic.Route
	seen  traffic.Visits
}

func watchSite(t *testing.T, route traffic.Route) *watched {
	t.Helper()
	p := start(t)
	p.Place = func(a netip.Addr) traffic.Place { return traffic.Place{Country: "FR", City: a.String()} }
	if route.Counting == nil {
		route.Counting = &traffic.Counting{Key: []byte("key")}
	}
	p.Set([]traffic.Route{route})
	return &watched{t: t, proxy: p, route: route, seen: traffic.Visits{Apart: map[string]traffic.Apart{}}}
}

func (w *watched) read() traffic.Visits {
	got := w.proxy.Visits()
	w.seen.Views = append(w.seen.Views, got.Views...)
	w.seen.Flows = append(w.seen.Flows, got.Flows...)
	for id, n := range got.Apart {
		sum := w.seen.Apart[id]
		sum.Robots, sum.Errors, sum.Files = sum.Robots+n.Robots, sum.Errors+n.Errors, sum.Files+n.Files
		w.seen.Apart[id] = sum
	}
	return w.seen
}

func (w *watched) paths() []string {
	var out []string
	for _, v := range w.read().Views {
		out = append(out, v.Path)
	}
	return out
}

func (w *watched) send(method, path, body string, headers ...string) (reply, string) {
	w.t.Helper()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if !slices.Contains(headers, "User-Agent") {
		headers = append(headers, "User-Agent", browser)
	}
	return send(w.t, client, method, "http://"+address(w.route)+path, body, headers...)
}

func pages(w http.ResponseWriter, r *http.Request) {
	switch {
	case strings.HasPrefix(r.URL.Path, "/missing"):
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusNotFound)
	case strings.HasPrefix(r.URL.Path, "/same"):
		w.WriteHeader(http.StatusNotModified)
	case strings.HasSuffix(r.URL.Path, ".css"):
		w.Header().Set("Content-Type", "text/css")
	case strings.HasPrefix(r.URL.Path, "/old"):
		http.Redirect(w, r, "/", http.StatusMovedPermanently)
	default:
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	}
}

func TestWhatIsAPage(t *testing.T) {
	w := watchSite(t, webRoute(freePort(t), site(t, "a", pages)))
	w.send(http.MethodGet, "/", "")
	w.send(http.MethodGet, "/", "")                                           // a reload
	w.send(http.MethodGet, "/shop?token=secret", "")                          // what follows "?" is not kept
	w.send(http.MethodGet, "/style.css", "")                                  // a file
	w.send(http.MethodPost, "/form", "a=1")                                   // a form
	w.send(http.MethodGet, "/frame", "", "Sec-Fetch-Dest", "iframe")          // a part of a page
	w.send(http.MethodGet, "/later", "", "Sec-Purpose", "prefetch")           // nobody looks at it
	w.send(http.MethodGet, "/old", "")                                        // leads elsewhere
	w.send(http.MethodGet, "/missing", "")                                    // an error
	w.send(http.MethodGet, "/same", "", "Accept", "text/html,*/*")            // from the cache of the browser
	w.send(http.MethodGet, "/same.css", "", "Accept", "text/css,*/*")         // idem
	w.send(http.MethodGet, "/robot", "", "User-Agent", "Googlebot/2.1")       // a robot
	w.send(http.MethodGet, "/opposed", "", "Cookie", "a=b; "+declined+"=yes") // who refused
	until(t, "every request", func() bool {
		w.read()
		n := w.seen.Apart[w.route.ID]
		return n.Files == 6 && n.Errors == 1 && n.Robots == 1 && len(w.seen.Views) == 3
	})
	if got := w.paths(); !slices.Equal(got, []string{"/", "/shop", "/same"}) {
		t.Errorf("pages: %q", got)
	}
	if v := w.seen.Views[0]; v.Entrypoint != w.route.ID || len(v.Mark) != 16 || v.Place.Country != "FR" || v.Place.City != "127.0.0.1" {
		t.Errorf("view: %+v", v)
	}
}

func TestWhoIsNotCounted(t *testing.T) {
	route := webRoute(freePort(t), site(t, "a", pages))
	route.Counting = &traffic.Counting{Key: []byte("key"), Except: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}}
	w := watchSite(t, route)
	w.send(http.MethodGet, "/", "")
	w.send(http.MethodGet, "/style.css", "")
	route.Counting = &traffic.Counting{Key: []byte("key")}
	w.proxy.Set([]traffic.Route{route})
	w.send(http.MethodGet, "/seen", "")
	until(t, "the page", func() bool { return len(w.paths()) > 0 })
	if got := w.paths(); !slices.Equal(got, []string{"/seen"}) || len(w.seen.Apart) > 0 {
		t.Errorf("counted: %q %v", got, w.seen.Apart)
	}
	route.Counting = nil
	w.proxy.Set([]traffic.Route{route})
	if resp, _ := w.send(http.MethodGet, scriptPath, ""); resp.Header.Get("Content-Type") == "text/javascript; charset=utf-8" {
		t.Error("the script is there though nobody counts")
	}
}

func TestBehindARelay(t *testing.T) {
	route := webRoute(freePort(t), site(t, "a", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.Header.Get("X-Forwarded-For"))
	}))
	w := watchSite(t, route)
	seen := func(header string) string {
		t.Helper()
		_, body := w.send(http.MethodGet, "/", "", "X-Forwarded-For", header)
		return body[strings.LastIndex(body, ":")+1:]
	}
	if got := seen("203.0.113.7"); got != "127.0.0.1" {
		t.Errorf("a stranger chose its address: %q", got)
	}
	route.Relays = []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32"), netip.MustParsePrefix("198.51.100.0/24")}
	w.proxy.Set([]traffic.Route{route})
	for header, want := range map[string]string{
		"203.0.113.7":               "203.0.113.7",
		"203.0.113.7:4711":          "203.0.113.7",
		"192.0.2.1, 203.0.113.7":    "203.0.113.7", // the first was written by the visitor
		"203.0.113.7, 198.51.100.4": "203.0.113.7", // through two relays
		"198.51.100.4":              "198.51.100.4",
		"junk":                      "127.0.0.1",
		"junk, 198.51.100.4":        "198.51.100.4",
		"":                          "127.0.0.1",
	} {
		if got := seen(header); got != want {
			t.Errorf("X-Forwarded-For %q: %q instead of %q", header, got, want)
		}
	}
	// The list of addresses follows.
	route.Restricted, route.From = true, []netip.Prefix{netip.MustParsePrefix("203.0.113.7/32")}
	w.proxy.Set([]traffic.Route{route})
	for header, want := range map[string]int{"203.0.113.7": http.StatusOK, "203.0.113.8": http.StatusNotFound, "": http.StatusNotFound} {
		if resp, _ := w.send(http.MethodGet, "/", "", "X-Forwarded-For", header); resp.StatusCode != want {
			t.Errorf("from %q: %d instead of %d", header, resp.StatusCode, want)
		}
	}
}

func TestTheScript(t *testing.T) {
	w := watchSite(t, webRoute(freePort(t), site(t, "a", pages)))
	resp, body := w.send(http.MethodGet, scriptPath, "")
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "sendBeacon") {
		t.Fatalf("script: %d %s", resp.StatusCode, body)
	}
	w.send(http.MethodGet, "/", "")
	until(t, "the first page", func() bool { return len(w.paths()) == 1 })
	tell := func(path, query string, headers ...string) {
		t.Helper()
		if resp, _ := w.send(http.MethodPost, ownPath+query, path, headers...); resp.StatusCode != http.StatusNoContent {
			t.Errorf("%s: %d", path, resp.StatusCode)
		}
	}
	tell("/", "?first") // the entrypoint saw it
	tell("/a", "?first")
	tell("/b%20c?x=1#y", "")
	tell("/other", "", "Sec-Fetch-Site", "cross-site")
	tell("/other", "", "Origin", "https://elsewhere.example")
	tell("//elsewhere", "")
	tell("no path", "")
	tell("/"+strings.Repeat("x", maxTelling), "")
	tell("/robot", "", "User-Agent", "HeadlessChrome")
	tell("/end", "", "Origin", "http://"+address(w.route))
	until(t, "the last page", func() bool { return slices.Contains(w.paths(), "/end") })
	if got := w.paths(); !slices.Equal(got, []string{"/", "/a", "/b c", "/end"}) {
		t.Errorf("pages: %q", got)
	}
}

func TestRefusingToBeCounted(t *testing.T) {
	w := watchSite(t, webRoute(freePort(t), site(t, "a", pages)))
	if _, page := w.send(http.MethodGet, ownPath, "", "Accept-Language", "fr"); !strings.Contains(page, "Ne pas compter mes visites") {
		t.Errorf("page: %s", page)
	}
	form := []string{"Content-Type", "application/x-www-form-urlencoded"}
	if resp, _ := w.send(http.MethodPost, choicePath, "refuse=yes", append(form, "Sec-Fetch-Site", "cross-site")...); resp.StatusCode != http.StatusForbidden {
		t.Errorf("from another site: %d", resp.StatusCode)
	}
	resp, _ := w.send(http.MethodPost, choicePath, "refuse=yes", form...)
	if resp.StatusCode != http.StatusSeeOther || len(resp.Cookies) != 1 || resp.Cookies[0].MaxAge <= 0 {
		t.Fatalf("refusal: %d %v", resp.StatusCode, resp.Cookies)
	}
	cookie := resp.Cookies[0].Name + "=" + resp.Cookies[0].Value
	if _, page := w.send(http.MethodGet, ownPath, "", "Cookie", cookie); !strings.Contains(page, "Count my visits again") {
		t.Errorf("page once refused: %s", page)
	}
	if resp, _ := w.send(http.MethodPost, choicePath, "", form...); len(resp.Cookies) != 1 || resp.Cookies[0].MaxAge >= 0 {
		t.Errorf("counted again: %v", resp.Cookies)
	}
}

func TestPlainPath(t *testing.T) {
	for path, want := range map[string]string{
		"/": "/",
		"/blog/2027-01-01-une-tres-longue-adresse-de-page": "/blog/2027-01-01-une-tres-longue-adresse-de-page",
		"/reset/9f86d081884c7d659a2feaa0c55ad015":          "/reset/…",
		"/invite/abc-Zk3v9QpX72LmN0aWqE5t/accept":          "/invite/…/accept",
		"/item/507f1f77bcf86cd799439011":                   "/item/507f1f77bcf86cd799439011",
		"/a\x00b\n":                                        "/ab",
		"/" + strings.Repeat("é", 400):                     "/" + strings.Repeat("é", 249) + "…",
	} {
		if got := plainPath(path); got != want {
			t.Errorf("%q: %q instead of %q", path, got, want)
		}
	}
}

func TestTooManyPagesIsARobot(t *testing.T) {
	g := newGuestbook()
	w := &watch{entrypoint: "a", Counting: traffic.Counting{Key: []byte("key")}}
	now := time.Now()
	for i := range maxViews + 5 {
		g.write(event{watch: w, time: now, from: netip.MustParseAddr("203.0.113.7"), what: sawPage, path: fmt.Sprint("/", i), agent: browser})
	}
	g.write(event{watch: w, time: now.Add(viewWindow), from: netip.MustParseAddr("203.0.113.7"), what: sawPage, path: "/later", agent: browser})
	if got := g.read(now); len(got.Views) != maxViews+1 || got.Apart["a"].Robots != 5 {
		t.Errorf("%d views, %+v", len(got.Views), got.Apart)
	}
}

func TestNobodyWaitsForTheCount(t *testing.T) {
	g := newGuestbook() // nobody writes in it
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range maxEvents + 10 {
			g.receive(event{})
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a request waits")
	}
	if got := g.read(time.Now()); got.Lost != 10 {
		t.Errorf("lost: %d", got.Lost)
	}
}

func TestMark(t *testing.T) {
	w, other := &watch{Counting: traffic.Counting{Key: []byte("a")}}, &watch{Counting: traffic.Counting{Key: []byte("b")}}
	mark := func(w *watch, a string) string { return w.mark(netip.MustParseAddr(a)) }
	if mark(w, "2001:db8:1:2::3") != mark(w, "2001:db8:1:2:aaaa::4") {
		t.Error("a browser changes its IPv6 address: this is the same home")
	}
	if mark(w, "203.0.113.7") == mark(w, "203.0.113.8") || mark(w, "203.0.113.7") == mark(other, "203.0.113.7") {
		t.Error("two visitors, or two entrypoints, give the same fingerprint")
	}
}

// flows sums up what the visitors exchanged.
func flows(w *watched) (sessions int, in, out uint64) {
	for _, f := range w.read().Flows {
		sessions, in, out = sessions+f.Sessions, in+f.In, out+f.Out
	}
	return sessions, in, out
}

func TestVisitorsOfTCP(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() { _, _ = io.Copy(conn, conn); _ = conn.Close() }()
		}
	}()
	route := webRoute(freePort(t), traffic.Backend{ID: "a", Address: listener.Addr().String(), Weight: 1})
	route.Protocol, route.Rules.Check.Kind = traffic.TCP, traffic.CheckTCP
	w := watchSite(t, route)
	ready(t, w.proxy, 1)
	conn, err := net.Dial("tcp", address(route))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_, _ = conn.Write([]byte("hello"))
	_, _ = io.ReadFull(conn, make([]byte, 5))
	until(t, "the volume of a connection that lasts", func() bool {
		n, in, out := flows(w)
		return n == 1 && in == 5 && out == 5
	})
	_, _ = conn.Write([]byte("bye"))
	_ = conn.Close()
	until(t, "the end", func() bool {
		n, in, _ := flows(w)
		w.proxy.guests.mu.Lock()
		defer w.proxy.guests.mu.Unlock()
		return n == 1 && in == 8 && len(w.proxy.guests.tallies) == 0
	})
}

func TestVisitorsOfUDP(t *testing.T) {
	backend, _ := answerer(t, "a", "127.0.0.1:0")
	route := packetRoute(t, backend)
	w := watchSite(t, route)
	route.Counting = nil
	w.proxy.Set([]traffic.Route{route})
	ready(t, w.proxy, 1)
	visitor := join(t, route)
	if got := visitor.say("hello", time.Second); got != "a:hello" {
		t.Fatalf("answer: %q", got)
	}
	if n, in, out := flows(w); n+int(in+out) != 0 { //nolint:gosec // small
		t.Errorf("counted though nobody asked: %d %d %d", n, in, out)
	}
	// A session that is already there joins the count.
	route.Counting = &traffic.Counting{Key: []byte("key")}
	w.proxy.Set([]traffic.Route{route})
	until(t, "the session", func() bool {
		visitor.say("again", time.Second)
		n, in, out := flows(w)
		return n == 1 && in > 0 && out > in
	})
}
