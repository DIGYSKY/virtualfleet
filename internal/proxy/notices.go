package proxy

import (
	"html/template"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The pages that an entrypoint shows when the site does not answer by itself, and the
// limit of each visitor (ADR-0075).
const (
	maxAsking    = 50_000           // addresses followed at once by an entrypoint
	tidyEvery    = time.Second      // when there are too many
	maintainWait = 10 * time.Minute // what programs are told
)

// limiter bounds the requests that one address sends. An address that was quiet may send
// at once what it may send in a minute: a page loads many files together.
type limiter struct {
	each int // in a minute
	log  *slog.Logger

	mu      sync.Mutex
	known   map[netip.Prefix]allowance
	swept   time.Time
	refused int // since the journal was told
	told    time.Time
}

// allowance is what an address may still send.
type allowance struct {
	left float64
	at   time.Time
}

func newLimiter(each int, log *slog.Logger) *limiter {
	return &limiter{each: each, log: log, known: map[netip.Prefix]allowance{}}
}

func (l *limiter) refill(a allowance, now time.Time) float64 {
	return min(float64(l.each), a.left+now.Sub(a.at).Minutes()*float64(l.each))
}

// take counts one more request. Else it says how long to wait for the next one.
func (l *limiter) take(from netip.Prefix, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	a, known := l.known[from]
	if !known {
		if len(l.known) >= maxAsking && !l.sweep(now) {
			return 0 // a crowd is not one visitor who asks too much
		}
		a = allowance{left: float64(l.each), at: now}
	}
	a.left, a.at = l.refill(a, now), now
	if a.left < 1 {
		l.known[from] = a
		l.tellRefusal(now)
		return time.Duration((1 - a.left) / float64(l.each) * float64(time.Minute))
	}
	a.left--
	l.known[from] = a
	return 0
}

// tellRefusal leaves a trace for whoever wonders why visitors are refused, without their
// address.
func (l *limiter) tellRefusal(now time.Time) {
	l.refused++
	if now.Sub(l.told) < time.Minute {
		return
	}
	l.log.Warn("visitors sent more requests than the limit of this entrypoint", "refused", l.refused, "limit", l.each)
	l.refused, l.told = 0, now
}

// sweep forgets those who have everything back, and says whether that made room.
func (l *limiter) sweep(now time.Time) bool {
	if now.Sub(l.swept) < tidyEvery {
		return false
	}
	l.swept = now
	for from, a := range l.known {
		if l.refill(a, now) >= float64(l.each) {
			delete(l.known, from)
		}
	}
	return len(l.known) < maxAsking
}

// ownPage is for the pages that the entrypoint writes itself: nobody keeps them.
func ownPage(h http.Header) {
	h.Set("Cache-Control", "no-store")
	h.Set("X-Robots-Tag", "noindex, nofollow")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'")
}

type noticeWords struct {
	Lang, Title, Why, Again string
	Site, Here              string
}

func tellMaintenance(w http.ResponseWriter, r *http.Request, message string) {
	w.Header().Set("Retry-After", seconds(maintainWait))
	plain := "503 This site is in maintenance"
	if message != "" {
		plain += ": " + message
	}
	words := noticeWords{Lang: "en", Title: "This site is in maintenance", Why: "It will be back soon.", Again: "Try again"}
	if speaksFrench(r.Header.Get("Accept-Language")) {
		words = noticeWords{Lang: "fr", Title: "Ce site est en maintenance", Why: "Il revient bientôt.", Again: "Réessayer"}
	}
	if message != "" {
		words.Why = message
	}
	tell(w, r, http.StatusServiceUnavailable, plain, words)
}

func tellUnavailable(w http.ResponseWriter, r *http.Request, status int, plain string) {
	words := noticeWords{Lang: "en", Title: "This site is not available right now", Why: "Try again in a moment.", Again: "Try again"}
	if speaksFrench(r.Header.Get("Accept-Language")) {
		words = noticeWords{Lang: "fr", Title: "Ce site n'est pas disponible pour le moment", Why: "Réessayez dans quelques instants.", Again: "Réessayer"}
	}
	tell(w, r, status, plain, words)
}

func tellToWait(w http.ResponseWriter, r *http.Request, wait time.Duration) {
	w.Header().Set("Retry-After", seconds(wait))
	words := noticeWords{Lang: "en", Title: "Too many requests", Why: "Your address sent a lot of them to this site. Wait a moment, then try again.", Again: "Try again"}
	if speaksFrench(r.Header.Get("Accept-Language")) {
		words = noticeWords{Lang: "fr", Title: "Trop de requêtes", Why: "Votre adresse en a envoyé beaucoup à ce site. Attendez un instant, puis réessayez.", Again: "Réessayer"}
	}
	tell(w, r, http.StatusTooManyRequests, "429 Too many requests from your address", words)
}

// seconds rounds up: coming back too early would be for nothing.
func seconds(d time.Duration) string { return strconv.Itoa(max(1, int(math.Ceil(d.Seconds())))) }

// tell shows a page to people, and a line to programs.
func tell(w http.ResponseWriter, r *http.Request, status int, plain string, words noticeWords) {
	ownPage(w.Header())
	if !forPeople(r) {
		http.Error(w, plain, status)
		return
	}
	words.Site = siteOf(r)
	if r.Method == http.MethodGet { // the rest must not be sent again by a link
		words.Here = here(r)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_ = noticePage.Execute(w, words) // the visitor may have left
	}
}

// forPeople says whether somebody will look at the answer: a page also loads files and
// data.
func forPeople(r *http.Request) bool {
	to := r.Header.Get("Sec-Fetch-Dest")
	return strings.Contains(r.Header.Get("Accept"), "text/html") && (to == "" || to == "document" || to == "iframe")
}

var noticePage = template.Must(template.New("notice").Parse(`<!doctype html>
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
<p style="margin: 0; white-space: pre-line; overflow-wrap: anywhere">{{.Why}}</p>
{{if .Here}}<a class="button" href="{{.Here}}">{{.Again}}</a>
{{end}}</main>
</body>
</html>
`))
