package proxy

import (
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

func hashed(t *testing.T, password string) string {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return string(hash)
}

// reply is what a visitor gets, once its body is read.
type reply struct {
	StatusCode int
	Header     http.Header
	Cookies    []*http.Cookie
}

func TestAPasswordBeforeTheSite(t *testing.T) {
	p := start(t)
	seen := make(chan *http.Request, 20)
	route := webRoute(freePort(t), site(t, "a", func(_ http.ResponseWriter, r *http.Request) { seen <- r }))
	route.Password = hashed(t, "open sesame")
	p.Set([]traffic.Route{route})
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	send := func(method, path, body string, headers ...string) (reply, string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, "http://"+address(route)+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if method == http.MethodPost {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		for i := 0; i < len(headers); i += 2 {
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
	form := func(password string) string { return url.Values{gateField: {password}}.Encode() }

	resp, page := send(http.MethodGet, "/", "", "Accept-Language", "fr-FR,en;q=0.5")
	if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(page, "Ce site est protégé") || resp.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("without a password: %d %s", resp.StatusCode, page)
	}
	if _, page := send(http.MethodGet, "/", "", "Accept-Language", "en,fr"); !strings.Contains(page, "This site is protected") {
		t.Errorf("in English: %s", page)
	}
	if resp, page := send(http.MethodPost, "/", form("nope")); resp.StatusCode != http.StatusUnauthorized || !strings.Contains(page, "This is not the password.") || len(resp.Cookies) > 0 {
		t.Errorf("wrong password: %d %v %s", resp.StatusCode, resp.Cookies, page)
	}
	if resp, _ := send(http.MethodPost, "//evil.example/%2f?a=1", form("open sesame")); resp.Header.Get("Location") != "/evil.example/%2f?a=1" {
		t.Errorf("it leads elsewhere: %q", resp.Header.Get("Location"))
	}
	resp, _ = send(http.MethodPost, "/cart?a=1", form("open sesame"))
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/cart?a=1" || len(resp.Cookies) != 1 {
		t.Fatalf("right password: %d %v", resp.StatusCode, resp.Header)
	}
	pass := resp.Cookies[0]
	if !pass.Secure || !pass.HttpOnly || !strings.HasPrefix(pass.Name, "__Host-") {
		t.Errorf("cookie = %+v", pass)
	}
	if len(seen) > 0 {
		t.Error("the site was reached without the password")
	}

	until(t, "the site answers", func() bool {
		resp, _ := send(http.MethodGet, "/", "", "Cookie", `theme="dark"; `+pass.Name+"="+pass.Value+"; cart=3")
		return resp.StatusCode == http.StatusOK
	})
	if got := (<-seen).Header.Get("Cookie"); got != `theme="dark"; cart=3` {
		t.Errorf("the site receives the cookies %q", got)
	}

	at, _, _ := strings.Cut(pass.Value, ".")
	now, _ := strconv.ParseInt(at, 10, 64)
	for name, value := range map[string]string{
		"forged":  strings.Replace(pass.Value, at, strconv.FormatInt(now+1000, 10), 1),
		"expired": gate{route.ID, route.Password}.sign(strconv.FormatInt(time.Now().Unix()-1, 10)),
		"other":   gate{"r9", route.Password}.sign(at),
	} {
		if resp, _ := send(http.MethodGet, "/", "", "Cookie", pass.Name+"="+value); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s cookie: %d", name, resp.StatusCode)
		}
	}

	// Another password closes what was open.
	route.Password = hashed(t, "another one")
	p.Set([]traffic.Route{route})
	if resp, _ := send(http.MethodGet, "/", "", "Cookie", pass.Name+"="+pass.Value); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("after the change: %d", resp.StatusCode)
	}

	for range gateTries {
		_, _ = send(http.MethodPost, "/", form("guess"))
	}
	if resp, _ := send(http.MethodPost, "/", form("another one")); resp.StatusCode != http.StatusTooManyRequests || resp.Header.Get("Retry-After") == "" {
		t.Errorf("after too many tries: %d", resp.StatusCode)
	}
}

func TestPlaceOf(t *testing.T) {
	for client, want := range map[string]string{
		"203.0.113.7:4000": "203.0.113.7/32", "[::ffff:203.0.113.7]:1": "203.0.113.7/32", "[2a01:db8:1:2:3::4]:1": "2a01:db8:1:2::/64",
	} {
		if got := placeOf(client).String(); got != want {
			t.Errorf("%s = %s", client, got)
		}
	}
}

// Many guesses at once are no way around the limit of a place.
func TestGuessesAtOnce(t *testing.T) {
	p := start(t)
	route := webRoute(freePort(t), site(t, "a", nil))
	route.Password = hashed(t, "open sesame")
	p.Set([]traffic.Route{route})
	var compared, refused atomic.Int32
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			resp, err := http.Post("http://"+address(route)+"/", "application/x-www-form-urlencoded", strings.NewReader(url.Values{gateField: {"guess"}}.Encode()))
			if err != nil {
				t.Error(err)
				return
			}
			_ = resp.Body.Close()
			switch resp.StatusCode {
			case http.StatusUnauthorized:
				compared.Add(1)
			case http.StatusTooManyRequests:
				refused.Add(1)
			}
		})
	}
	wg.Wait()
	if compared.Load() != gateTries || refused.Load() != 100-gateTries {
		t.Errorf("%d passwords compared and %d refused, of 100", compared.Load(), refused.Load())
	}
}

// The right password does not use up the tries of those who share an address.
func TestRightPasswordsAreNotGuesses(t *testing.T) {
	p := start(t)
	route := webRoute(freePort(t), site(t, "a", nil))
	route.Password = hashed(t, "open sesame")
	p.Set([]traffic.Route{route})
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for i := range 2 * gateTries {
		resp, err := client.PostForm("http://"+address(route)+"/", url.Values{gateField: {"open sesame"}})
		if err != nil {
			t.Fatal(err)
		}
		if _ = resp.Body.Close(); resp.StatusCode != http.StatusSeeOther {
			t.Fatalf("visitor %d: %d", i, resp.StatusCode)
		}
	}
}

// A browser sends the cookies of a domain to all its ports.
func TestThePassStaysWithTheProxy(t *testing.T) {
	p := start(t)
	got := make(chan string, 1)
	other := webRoute(freePort(t), site(t, "b", func(_ http.ResponseWriter, r *http.Request) { got <- r.Header.Get("Cookie") }))
	p.Set([]traffic.Route{other})
	ready(t, p, 1)
	pass := gate{"r9", hashed(t, "open sesame")}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+address(other)+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Cookie", "a=1; "+pass.cookie()+"="+pass.sign("9999999999")+`; b="2"`)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if cookies := <-got; cookies != `a=1; b="2"` {
		t.Errorf("the program behind another port receives %q", cookies)
	}
}

func TestACrowdDoesNotFreeWhoMustWait(t *testing.T) {
	tried := newTries()
	place := func(i int) netip.Prefix {
		return netip.PrefixFrom(netip.AddrFrom4([4]byte{10, byte(i >> 16), byte(i >> 8), byte(i)}), 32)
	}
	for range gateTries {
		tried.take(place(0))
	}
	for i := 1; i < 2*gateRemember; i++ {
		if !tried.take(place(i)) {
			t.Fatalf("the place %d cannot try", i)
		}
	}
	if tried.take(place(0)) {
		t.Error("a crowd freed a place that must wait")
	}
	if len(tried.failed) > gateRemember {
		t.Errorf("%d places are kept", len(tried.failed))
	}
	for i := range gateRemember { // now everyone waits
		tried.failed[place(i)] = gateTries
	}
	for p, n := range tried.failed {
		if n < gateTries {
			delete(tried.failed, p)
		}
	}
	if tried.take(place(-1)) {
		t.Error("a new place frees another one")
	}
	tried.since = time.Now().Add(-2 * gateWindow)
	if !tried.take(place(0)) {
		t.Error("nobody can try in the next window")
	}
}
