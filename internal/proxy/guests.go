package proxy

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"html/template"
	"io"
	"maps"
	"mime"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

// The visitors are counted beside the requests, which never wait for it: what there is
// no room for is lost (ADR-0073).
const (
	maxEvents = 8 << 10
	maxKept   = 50_000 // pages and flows between two readings
	maxRecent = 20_000 // visitors
	maxPath   = 500    // bytes
	longToken = 20     // characters, in a row

	// The same page right after is a reload, or a page that redirects to itself.
	samePage = 10 * time.Second
	// opening is how long a page may need before its script tells that it opened.
	opening = time.Minute
	// Nobody reads more pages than this, but a program may.
	viewWindow = time.Minute
	maxViews   = 60
)

// watch counts the visitors of an entrypoint. It never changes.
type watch struct {
	entrypoint string
	traffic.Counting
}

func (w *watch) mark(from netip.Addr) string {
	mac := hmac.New(sha256.New, w.Key)
	_, _ = mac.Write(placeAt(from).Addr().AsSlice()) // it never fails
	return hex.EncodeToString(mac.Sum(nil)[:8])
}

func (w *watch) excepts(from netip.Addr) bool {
	return slices.ContainsFunc(w.Except, func(p netip.Prefix) bool { return p.Contains(from) })
}

// event is something to write in the guestbook.
type event struct {
	watch  *watch
	time   time.Time
	from   netip.Addr
	what   happening
	path   string
	agent  string
	script bool // the script of the page tells it
	first  bool // when the page opens: the entrypoint may have seen it
	tally  *tally
}

type happening int

const (
	sawPage happening = iota
	gotFile
	gotError
	gotIn // in TCP or in UDP
)

// tally counts what goes through a connection or a session, which may last for days.
type tally struct {
	in, out atomic.Uint64
	over    atomic.Bool
	guest   traffic.Guest // once it is in the guestbook
}

// add does nothing without a tally.
func (t *tally) add(in, out int) {
	if t != nil {
		t.in.Add(uint64(in))   //nolint:gosec // never negative
		t.out.Add(uint64(out)) //nolint:gosec // idem
	}
}

func (t *tally) end() {
	if t != nil {
		t.over.Store(true)
	}
}

// guestbook keeps what the visitors did until the next reading.
type guestbook struct {
	place   func(netip.Addr) traffic.Place // nil when nothing tells
	events  chan event
	lost    atomic.Uint64
	writing sync.Once
	closing sync.Once
	closed  chan struct{}

	mu      sync.Mutex
	visits  traffic.Visits
	recent  map[string]*lately // by entrypoint and mark
	tallies map[*tally]struct{}
}

// lately is what a visitor just did.
type lately struct {
	since time.Time // of the window
	views int
	pages [4]struct { // the last ones, in a circle
		path string
		at   time.Time
	}
	next int
}

func newGuestbook() *guestbook {
	return &guestbook{
		events: make(chan event, maxEvents), closed: make(chan struct{}), recent: map[string]*lately{}, tallies: map[*tally]struct{}{},
	}
}

// open begins to write, once there is somebody to count.
func (g *guestbook) open() {
	g.writing.Do(func() {
		go func() {
			for {
				select {
				case <-g.closed:
					return
				case a := <-g.events:
					g.write(a)
				}
			}
		}()
	})
}

func (g *guestbook) close() { g.closing.Do(func() { close(g.closed) }) }

func (g *guestbook) receive(a event) {
	select {
	case g.events <- a:
	default:
		g.lost.Add(1)
	}
}

// request notes a request that was answered.
func (g *guestbook) request(w *watch, r *http.Request, answer http.Header, status int, at time.Time) {
	if status < http.StatusOK || status == statusCanceled || uncounted(r) {
		return
	}
	from, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return
	}
	a := event{watch: w, time: at, from: from.Addr(), what: gotFile, agent: r.UserAgent()}
	switch {
	case status >= http.StatusBadRequest:
		a.what = gotError
	case isPage(r, answer, status):
		a.what, a.path = sawPage, r.URL.Path
	}
	g.receive(a)
}

// isPage tells the page that somebody asked for from what it loads.
func isPage(r *http.Request, answer http.Header, status int) bool {
	if r.Method != http.MethodGet || status >= http.StatusMultipleChoices && status != http.StatusNotModified {
		return false
	}
	if strings.Contains(r.Header.Get("Sec-Purpose"), "prefetch") { // maybe nobody will look at it
		return false
	}
	if to := r.Header.Get("Sec-Fetch-Dest"); to != "" && to != "document" {
		return false
	}
	if status == http.StatusNotModified { // it does not say of what
		return strings.Contains(r.Header.Get("Accept"), "text/html")
	}
	kind, _, _ := mime.ParseMediaType(answer.Get("Content-Type"))
	return kind == "text/html" || kind == "application/xhtml+xml"
}

// enter begins to count what a visitor exchanges in TCP or in UDP. It returns nil when
// nobody is counted.
func (g *guestbook) enter(w *watch, from netip.Addr) *tally {
	if w == nil {
		return nil
	}
	t := &tally{}
	g.receive(event{watch: w, time: time.Now(), from: from, what: gotIn, tally: t})
	return t
}

func (g *guestbook) write(a event) {
	from := a.from.Unmap().WithZone("")
	if a.watch.excepts(from) {
		return
	}
	entrypoint := a.watch.entrypoint
	if a.what != gotIn && (a.agent == "" || robots.MatchString(a.agent)) {
		if !a.script {
			g.apart(entrypoint, func(n *traffic.Apart) { n.Robots++ })
		}
		return
	}
	switch a.what {
	case gotFile:
		g.apart(entrypoint, func(n *traffic.Apart) { n.Files++ })
		return
	case gotError:
		g.apart(entrypoint, func(n *traffic.Apart) { n.Errors++ })
		return
	case sawPage, gotIn:
	}
	guest := traffic.Guest{Entrypoint: entrypoint, Mark: a.watch.mark(from)}
	path := plainPath(a.path)
	if a.what == sawPage {
		switch again, tooMany := g.again(entrypoint+guest.Mark, path, a.first, a.time); {
		case tooMany:
			g.apart(entrypoint, func(n *traffic.Apart) { n.Robots++ })
			return
		case again:
			return
		}
	}
	if g.place != nil { // it may read the disk: without the lock
		guest.Place = g.place(from)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.visits.Views)+len(g.visits.Flows) >= maxKept {
		g.lost.Add(1)
		return
	}
	if a.what == gotIn {
		a.tally.guest = guest
		g.tallies[a.tally] = struct{}{}
		g.visits.Flows = append(g.visits.Flows, traffic.Flow{Guest: guest, Time: a.time, Sessions: 1})
		return
	}
	g.visits.Views = append(g.visits.Views, traffic.View{Guest: guest, Time: a.time, Path: path})
}

func (g *guestbook) apart(entrypoint string, add func(*traffic.Apart)) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.visits.Apart == nil {
		g.visits.Apart = map[string]traffic.Apart{}
	}
	n := g.visits.Apart[entrypoint]
	add(&n)
	g.visits.Apart[entrypoint] = n
}

// again says whether a view was already counted, or comes from a program: nobody reads
// that fast.
func (g *guestbook) again(who, path string, first bool, now time.Time) (again, tooMany bool) {
	// Only write uses what follows: no lock.
	seen := g.recent[who]
	if seen == nil {
		if len(g.recent) >= maxRecent {
			maps.DeleteFunc(g.recent, func(_ string, l *lately) bool { return now.Sub(l.since) > viewWindow })
		}
		if len(g.recent) >= maxRecent {
			clear(g.recent)
		}
		seen = &lately{since: now}
		g.recent[who] = seen
	}
	limit := samePage
	if first {
		limit = opening
	}
	for i := range seen.pages {
		if p := &seen.pages[i]; p.path == path && now.Sub(p.at) < limit {
			if !first {
				p.at = now
			}
			return true, false
		}
	}
	if now.Sub(seen.since) >= viewWindow {
		seen.since, seen.views = now, 0
	}
	if seen.views >= maxViews {
		return false, true
	}
	seen.views++
	seen.pages[seen.next].path, seen.pages[seen.next].at = path, now
	seen.next = (seen.next + 1) % len(seen.pages)
	return false, false
}

// read returns what came since the last time.
func (g *guestbook) read(now time.Time) traffic.Visits {
	g.mu.Lock()
	defer g.mu.Unlock()
	for t := range g.tallies {
		over := t.over.Load() // first: what comes before the end must not be lost
		if in, out := t.in.Swap(0), t.out.Swap(0); in+out > 0 {
			g.visits.Flows = append(g.visits.Flows, traffic.Flow{Guest: t.guest, Time: now, In: in, Out: out})
		}
		if over {
			delete(g.tallies, t)
		}
	}
	out := g.visits
	out.Lost = g.lost.Swap(0)
	g.visits = traffic.Visits{}
	return out
}

// robots are those that say so, and the tools that fetch pages. The words of the
// messaging apps are not there: the browsers that they contain use them too, and their
// own robots also say "bot".
var robots = regexp.MustCompile(`(?i)bot|crawl|spider|slurp|facebookexternalhit|facebookcatalog|embedly|preview|headless|lighthouse|pagespeed|pingdom|uptime|monitor|curl|wget|python|axios|node-fetch|undici|go-http-client|virtualfleet|java/|okhttp|libwww|httpclient|scrapy|phantomjs|selenium|puppeteer|playwright|validator`)

// plainPath makes a path fit to be kept and shown. What looks like a token goes away:
// some sites put those that open an account in the address of a page.
func plainPath(path string) string {
	path = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == utf8.RuneError {
			return -1
		}
		return r
	}, path)
	parts := strings.Split(path, "/")
	for i, part := range parts {
		if slices.ContainsFunc(strings.FieldsFunc(part, func(r rune) bool { return strings.ContainsRune("-_.~=", r) }), isToken) {
			parts[i] = "…"
		}
	}
	path = strings.Join(parts, "/")
	if len(path) > maxPath {
		cut := maxPath
		for !utf8.RuneStart(path[cut]) {
			cut--
		}
		path = path[:cut] + "…"
	}
	return path
}

// isToken says whether a word was drawn at random. The identifiers of MongoDB, of 24
// hexadecimal digits, name the pages of many sites: they stay.
func isToken(word string) bool {
	if len(word) < longToken || len(word) == 24 && strings.Trim(word, "0123456789abcdef") == "" {
		return false
	}
	return strings.ContainsAny(word, "0123456789") && strings.ContainsFunc(word, unicode.IsLetter)
}

// Under this path, the entrypoint answers itself once it counts its visitors.
const (
	ownPath    = "/.virtualfleet/visits"
	scriptPath = ownPath + ".js"
	choicePath = ownPath + "/choice"

	// declined is the cookie of the browsers that nobody counts any more.
	declined     = "virtualfleet-uncounted"
	declinedLife = 365 * 24 * time.Hour
	maxTelling   = 4 << 10
)

func uncounted(r *http.Request) bool {
	return slices.ContainsFunc(r.Header["Cookie"], func(line string) bool { return strings.Contains(line, declined+"=") })
}

// answer deals with what is for the count, and not for the program.
func (g *guestbook) answer(watched *watch, w http.ResponseWriter, r *http.Request) bool {
	if !strings.HasPrefix(r.URL.Path, ownPath) {
		return false
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	switch r.Method + " " + r.URL.Path {
	case "GET " + scriptPath, "HEAD " + scriptPath:
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = io.WriteString(w, script) // the visitor may have left
	case "POST " + ownPath:
		g.hear(watched, w, r)
	case "GET " + ownPath, "HEAD " + ownPath:
		tellVisitor(w, r)
	case "POST " + choicePath:
		choose(w, r)
	default:
		http.NotFound(w, r)
	}
	return true
}

// hear notes a page that the script of the site tells.
func (g *guestbook) hear(watched *watch, w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent) // whatever happens: this must not disturb the page
	from, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || uncounted(r) || !sameSite(r) || r.ContentLength <= 0 || r.ContentLength > maxTelling {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxTelling))
	if err != nil {
		return
	}
	page, err := url.PathUnescape(string(body))
	if err != nil || !strings.HasPrefix(page, "/") || strings.HasPrefix(page, "//") {
		return
	}
	page, _, _ = strings.Cut(page, "?")
	page, _, _ = strings.Cut(page, "#")
	g.receive(event{watch: watched, time: time.Now(), from: from.Addr(), what: sawPage, path: page, agent: r.UserAgent(), script: true, first: r.URL.RawQuery == "first"})
}

// sameSite says whether a request comes from a page of the site itself.
func sameSite(r *http.Request) bool {
	if from := r.Header.Get("Sec-Fetch-Site"); from != "" {
		return from == "same-origin"
	}
	origin := r.Header.Get("Origin")
	from, err := url.Parse(origin)
	return origin == "" || err == nil && strings.EqualFold(from.Host, r.Host)
}

type visitWords struct {
	Lang, Title, Site string
	What              []string
	Now, Button       string
	Refuse            bool // what the button does
	Choice            string
}

// tellVisitor explains what is counted, and lets each one refuse. An administrator also
// stops counting themselves there.
func tellVisitor(w http.ResponseWriter, r *http.Request) {
	words := visitWords{
		Lang: "en", Title: "Visits to this site are counted", Site: siteOf(r), Refuse: !uncounted(r), Choice: choicePath,
		What: []string{
			"This site counts its visitors to know which pages are useful. It uses no cookie for that, and tells nobody else.",
			"Your address is not kept. A fingerprint replaces it, which means nothing on another site. The pages that you open, your city and your Internet provider, guessed from this address, are kept with it.",
		},
		Now: "Your visits are counted in this browser.", Button: "Do not count my visits",
	}
	if !words.Refuse {
		words.Now, words.Button = "Your visits are not counted in this browser. A cookie remembers it for a year.", "Count my visits again"
	}
	if speaksFrench(r.Header.Get("Accept-Language")) {
		words.Lang, words.Title = "fr", "Les visites de ce site sont comptées"
		words.What = []string{
			"Ce site compte ses visiteurs pour savoir quelles pages sont utiles. Il n'utilise aucun cookie pour cela, et ne transmet rien à personne.",
			"Votre adresse n'est pas conservée. Une empreinte la remplace, qui ne veut rien dire sur un autre site. Les pages que vous ouvrez, votre ville et votre fournisseur d'accès, devinés d'après cette adresse, sont conservés avec elle.",
		}
		words.Now, words.Button = "Vos visites sont comptées dans ce navigateur.", "Ne pas compter mes visites"
		if !words.Refuse {
			words.Now, words.Button = "Vos visites ne sont pas comptées dans ce navigateur. Un cookie s'en souvient pendant un an.", "Compter de nouveau mes visites"
		}
	}
	ownPage(w.Header())
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Method != http.MethodHead {
		_ = visitPage.Execute(w, words) // the visitor may have left
	}
}

var visitPage = template.Must(template.New("visits").Parse(`<!doctype html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
` + pageStyle + `</head>
<body>
<main style="max-width: 480px">
<p class="site">{{.Site}}</p>
<h1>{{.Title}}</h1>
{{range .What}}<p>{{.}}</p>
{{end}}<p style="margin: 0; color: inherit; font-weight: 600">{{.Now}}</p>
<form method="post" action="{{.Choice}}">
<button{{if .Refuse}} name="refuse" value="yes"{{end}}>{{.Button}}</button>
</form>
</main>
</body>
</html>
`))

// choose remembers in the browser whether its visits are counted.
func choose(w http.ResponseWriter, r *http.Request) {
	if !sameSite(r) {
		http.Error(w, "403 This comes from another site", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxTelling)
	cookie := http.Cookie{ //nolint:gosec // Secure would lose it over plain HTTP
		Name: declined, Value: "yes", Path: "/", MaxAge: int(declinedLife.Seconds()),
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil,
	}
	if r.PostFormValue("refuse") == "" {
		cookie.Value, cookie.MaxAge = "", -1
	}
	http.SetCookie(w, &cookie)
	http.Redirect(w, r, ownPath, http.StatusSeeOther)
}

// script tells each page of a site that changes them without loading anything, with
// its path only. The entrypoint saw the first one, unless it comes from a cache: it
// tells them apart.
const script = `(function () {
  "use strict";
  var last;
  var to = "` + ownPath + `?first";
  function tell() {
    var path = location.pathname;
    if (navigator.webdriver || path === last) return;
    last = path;
    var where = to;
    to = "` + ownPath + `";
    try {
      if (navigator.sendBeacon(where, path)) return;
    } catch (e) {}
    try {
      fetch(where, { method: "POST", body: path, keepalive: true }).catch(function () {});
    } catch (e) {}
  }
  ["pushState", "replaceState"].forEach(function (name) {
    var original = history[name];
    history[name] = function () {
      var result = original.apply(this, arguments);
      tell();
      return result;
    };
  });
  addEventListener("popstate", tell);
  addEventListener("pageshow", function (event) {
    if (event.persisted) {
      last = undefined;
      tell();
    }
  });
  if (document.prerendering) document.addEventListener("prerenderingchange", tell, { once: true });
  else tell();
})();
`
