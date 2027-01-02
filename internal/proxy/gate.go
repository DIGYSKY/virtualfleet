package proxy

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"html/template"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	gateField    = "virtualfleet-password"
	gateCookie   = "__Host-virtualfleet-"
	gateLife     = 7 * 24 * time.Hour
	gateForm     = 4 << 10 // bytes
	gateTries    = 10      // wrong passwords in a window, from the same place
	gateWindow   = time.Minute
	gateChecks   = 2 // passwords compared at once: it is slow on purpose
	gateRemember = 10_000
	gateLook     = 100 // places to compare before forgetting one
)

// gate asks for a password before an entrypoint. A cookie then opens it, until the
// password changes.
type gate struct {
	id   string // of the entrypoint
	hash string // of the password, with bcrypt
}

// tries bounds the guesses at the passwords of all the gates of a proxy.
type tries struct {
	slots chan struct{}

	mu     sync.Mutex
	since  time.Time
	failed map[netip.Prefix]int
}

func newTries() *tries {
	return &tries{slots: make(chan struct{}, gateChecks), failed: map[netip.Prefix]int{}}
}

// placeOf is where a client comes from. Someone who has IPv6 has a whole network.
func placeOf(client string) netip.Prefix {
	from, err := netip.ParseAddrPort(client)
	if err != nil {
		return netip.Prefix{}
	}
	return placeAt(from.Addr().Unmap().WithZone(""))
}

func placeAt(address netip.Addr) netip.Prefix {
	bits := 32
	if address.Is6() {
		bits = 64
	}
	out, _ := address.Prefix(bits) // these are right
	return out
}

// take counts one more try, or says that a place must wait.
func (t *tries) take(place netip.Prefix) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if now := time.Now(); now.Sub(t.since) > gateWindow {
		t.since, t.failed = now, map[netip.Prefix]int{}
	}
	if t.failed[place] >= gateTries {
		return false
	}
	// Full of other places, it makes room among those that may still try: a crowd must
	// not free the ones that wait.
	if _, known := t.failed[place]; !known && len(t.failed) >= gateRemember && !t.forget() {
		return false
	}
	t.failed[place]++
	return true
}

// forget makes room for one place, unless all of them wait.
func (t *tries) forget() bool {
	fewest, tried := netip.Prefix{}, gateTries
	seen := 0
	for place, n := range t.failed {
		if n < tried {
			fewest, tried = place, n
		}
		if seen++; tried <= 1 || seen >= gateLook && tried < gateTries {
			break
		}
	}
	if tried == gateTries {
		return false
	}
	delete(t.failed, fewest)
	return true
}

// giveBack forgets a try that was right.
func (t *tries) giveBack(place netip.Prefix) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.failed[place] > 0 { // else the window has ended meanwhile
		t.failed[place]--
	}
}

// compare checks a password, unless its place must wait. A try counts from the start:
// many at once would else all pass before the first failure.
func (t *tries) compare(ctx context.Context, place netip.Prefix, hash, password string) (right, checked bool) {
	if !t.take(place) {
		return false, false
	}
	select {
	case t.slots <- struct{}{}:
	case <-ctx.Done():
		return false, true // nobody will read the answer
	}
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	<-t.slots
	if err == nil {
		t.giveBack(place)
	}
	return err == nil, true
}

func (g gate) cookie() string { return gateCookie + tokenOf("gate "+g.id) }

func (g gate) sign(until string) string {
	mac := hmac.New(sha256.New, []byte(g.hash))
	_, _ = mac.Write([]byte(g.id + " " + until)) // it never fails
	return until + "." + hex.EncodeToString(mac.Sum(nil))
}

// opened says whether a request has the cookie.
func (g gate) opened(r *http.Request) bool {
	return slices.ContainsFunc(r.CookiesNamed(g.cookie()), func(c *http.Cookie) bool {
		until, _, _ := strings.Cut(c.Value, ".")
		at, err := strconv.ParseInt(until, 10, 64)
		return err == nil && time.Now().Unix() < at && hmac.Equal([]byte(c.Value), []byte(g.sign(until)))
	})
}

// hidePasses takes the cookies of the gates out of a request. A browser sends them to
// every port of a domain: a program behind another entrypoint could use them.
func hidePasses(h http.Header) {
	lines := h.Values("Cookie")
	if !slices.ContainsFunc(lines, func(line string) bool { return strings.Contains(line, gateCookie) }) {
		return
	}
	var kept []string
	for _, line := range lines {
		for one := range strings.SplitSeq(line, ";") {
			if one = strings.TrimSpace(one); !strings.HasPrefix(one, gateCookie) {
				kept = append(kept, one)
			}
		}
	}
	if h.Del("Cookie"); len(kept) > 0 {
		h.Set("Cookie", strings.Join(kept, "; "))
	}
}

// pass lets a request in, or answers it with the page that asks for the password.
func (g gate) pass(w http.ResponseWriter, r *http.Request, t *tries) bool {
	if g.opened(r) {
		return true
	}
	ownPage(w.Header())
	w.Header().Set("Referrer-Policy", "no-referrer")
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if r.Method != http.MethodPost || kind != "application/x-www-form-urlencoded" {
		ask(w, r, http.StatusUnauthorized, "")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, gateForm)
	password := r.PostFormValue(gateField)
	place := placeOf(r.RemoteAddr)
	if password == "" { // a form of the program itself, once the cookie has ended
		ask(w, r, http.StatusUnauthorized, "")
		return false
	}
	right, checked := t.compare(r.Context(), place, g.hash, password)
	switch {
	case !checked:
		w.Header().Set("Retry-After", strconv.Itoa(int(gateWindow.Seconds())))
		ask(w, r, http.StatusTooManyRequests, "wait")
		return false
	case !right:
		ask(w, r, http.StatusUnauthorized, "wrong")
		return false
	}
	until := time.Now().Add(gateLife)
	http.SetCookie(w, &http.Cookie{
		Name: g.cookie(), Value: g.sign(strconv.FormatInt(until.Unix(), 10)), Path: "/", Expires: until,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, here(r), http.StatusSeeOther) //nolint:gosec // always a page of the same site
	return false
}

// here is the page that was asked for. "//other.org" would lead elsewhere.
func here(r *http.Request) string {
	out := "/" + strings.TrimLeft(r.URL.EscapedPath(), `/\`)
	if r.URL.RawQuery != "" {
		out += "?" + r.URL.RawQuery
	}
	return out
}

type gateWords struct {
	Lang, Title, Why, Label, Open, Problem string
	Site, Field                            string
}

// ask shows the page, in French or in English.
func ask(w http.ResponseWriter, r *http.Request, status int, problem string) {
	words := gateWords{Lang: "en", Title: "This site is protected", Why: "Type the password that you were given to open it.", Label: "Password", Open: "Open"}
	problems := map[string]string{"wrong": "This is not the password.", "wait": "Too many tries. Wait a minute."}
	if speaksFrench(r.Header.Get("Accept-Language")) {
		words = gateWords{Lang: "fr", Title: "Ce site est protégé", Why: "Saisissez le mot de passe qui vous a été donné pour l'ouvrir.", Label: "Mot de passe", Open: "Ouvrir"}
		problems = map[string]string{"wrong": "Ce n'est pas le bon mot de passe.", "wait": "Trop d'essais. Attendez une minute."}
	}
	words.Problem, words.Field = problems[problem], gateField
	words.Site = siteOf(r)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_ = gatePage.Execute(w, words) // the client may have left
	}
}

// siteOf is the domain that the visitor sees.
func siteOf(r *http.Request) string {
	if name, _, err := net.SplitHostPort(r.Host); err == nil {
		return name
	}
	return r.Host
}

// speaksFrench says whether French is the first of French and English.
func speaksFrench(accepted string) bool {
	for language := range strings.SplitSeq(strings.ToLower(accepted), ",") {
		switch language = strings.TrimSpace(language); {
		case strings.HasPrefix(language, "fr"):
			return true
		case strings.HasPrefix(language, "en"):
			return false
		}
	}
	return false
}

// pageStyle is the look of the few pages that an entrypoint shows itself.
const pageStyle = `<style>
:root { color-scheme: light dark; --page: #f6f7f9; --card: #fff; --text: #16181d; --soft: #5b6270; --line: #c9ced8; --strong: #1f4fd8; --on: #fff; --bad: #b42318 }
@media (prefers-color-scheme: dark) { :root { --page: #101216; --card: #191c22; --text: #eceef2; --soft: #a3aab8; --line: #3b414d; --strong: #8fb0ff; --on: #101216; --bad: #ff9b8f } }
* { box-sizing: border-box }
body { margin: 0; min-height: 100vh; display: grid; place-items: center; padding: 24px; background: var(--page); color: var(--text); font: 16px/1.5 system-ui, sans-serif }
main { width: 100%; max-width: 380px; padding: 28px; background: var(--card); border: 1px solid var(--line); border-radius: 12px }
h1 { margin: 0 0 4px; font-size: 20px; line-height: 1.3 }
p { margin: 0 0 20px; color: var(--soft) }
.site { margin: 0 0 16px; font: 13px/1.5 ui-monospace, monospace; overflow-wrap: anywhere }
label { display: block; margin-bottom: 6px; font-weight: 600 }
input, button, .button { width: 100%; min-height: 44px; padding: 0 12px; border-radius: 8px; font: inherit }
input { background: transparent; color: inherit; border: 1px solid var(--line) }
.button { display: grid; place-items: center; text-decoration: none }
button, .button { margin-top: 16px; border: 0; background: var(--strong); color: var(--on); font-weight: 600; cursor: pointer }
:focus-visible { outline: 2px solid var(--strong); outline-offset: 2px }
.bad { margin: 8px 0 0; color: var(--bad) }
</style>
`

var gatePage = template.Must(template.New("gate").Parse(`<!doctype html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
` + pageStyle + `</head>
<body>
<main>
<p class="site">{{.Site}}</p>
<h1>{{.Title}}</h1>
<p>{{.Why}}</p>
<form method="post">
<label for="password">{{.Label}}</label>
<input id="password" name="{{.Field}}" type="password" autocomplete="current-password" required autofocus{{if .Problem}} aria-invalid="true" aria-describedby="problem"{{end}}>
{{if .Problem}}<p class="bad" id="problem" role="alert">{{.Problem}}</p>{{end}}
<button>{{.Open}}</button>
</form>
</main>
</body>
</html>
`))
