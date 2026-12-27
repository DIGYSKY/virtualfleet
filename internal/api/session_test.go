package api

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/accounts"
	"github.com/DIGYSKY/virtualfleet/internal/session"
)

func newProtected(t *testing.T, f *fakeService) http.Handler {
	h, _ := newRemote(t, f)
	return h
}

func newRemote(t *testing.T, f *fakeService) (http.Handler, *accounts.Keeper) {
	keeper, sessions := newKeeper(t)
	return Protect(keeper, sessions, New(f, keeper, sessions, slog.New(slog.DiscardHandler))), keeper
}

func call(t *testing.T, h http.Handler, method, target, body string, cookies []*http.Cookie, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, BasePath+target, strings.NewReader(body))
	for _, c := range cookies {
		req.AddCookie(c)
	}
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// The sessions outlive the server, whose administration token may change.
func TestAnotherAdminTokenClosesItsSessions(t *testing.T) {
	keeper, sessions := newKeeper(t)
	serve := func(k *accounts.Keeper) http.Handler {
		return Protect(k, sessions, New(&fakeService{}, k, sessions, slog.New(slog.DiscardHandler)))
	}
	cookies := login(t, serve(keeper))
	same, other := accounts.New(nil, "good", slog.New(slog.DiscardHandler)), accounts.New(nil, "other", slog.New(slog.DiscardHandler))
	if rec := call(t, serve(same), "GET", "/session", "", cookies); rec.Code != http.StatusOK {
		t.Errorf("same token: %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, serve(other), "GET", "/session", "", cookies); rec.Code != http.StatusUnauthorized {
		t.Errorf("another token: %d %s", rec.Code, rec.Body)
	}
}

func login(t *testing.T, h http.Handler) []*http.Cookie {
	t.Helper()
	rec := call(t, h, "POST", "/session", `{"token":"good"}`, nil)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), "expires_at") {
		t.Fatalf("login: %d %s", rec.Code, rec.Body)
	}
	return rec.Result().Cookies() //nolint:bodyclose // a recorder
}

func TestTokenIsRequired(t *testing.T) {
	h := newProtected(t, &fakeService{})
	for header, want := range map[string]int{
		"": 401, "Bearer": 401, "Bearer ": 401, "Bearer bad": 401, "Basic good": 401, "Bearer good": 200, "bearer good": 200,
	} {
		if rec := call(t, h, "GET", "/node", "", nil, "Authorization", header); rec.Code != want {
			t.Errorf("Authorization %q: %d, want %d", header, rec.Code, want)
		}
	}
}

func TestSessionReplacesTheToken(t *testing.T) {
	f := &fakeService{}
	h := newProtected(t, f)
	cookies := login(t, h)
	c := cookies[0]
	if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || strings.Contains(c.Value, "good") {
		t.Errorf("cookie = %v", c)
	}
	if rec := call(t, h, "GET", "/session", "", cookies); rec.Code != 200 || !strings.Contains(rec.Body.String(), "expires_at") {
		t.Errorf("session: %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, h, "POST", "/instances/web/stop", "", cookies, "Sec-Fetch-Site", "same-origin"); rec.Code != 202 {
		t.Errorf("stop: %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, h, "DELETE", "/session", "", cookies); rec.Code != 204 || rec.Result().Cookies()[0].MaxAge >= 0 { //nolint:bodyclose // a recorder
		t.Errorf("logout: %d", rec.Code)
	}
	f.acted = nil
	for _, target := range []string{"/session", "/node", "/events"} {
		if rec := call(t, h, "GET", target, "", cookies); rec.Code != 401 {
			t.Errorf("GET %s after the logout: %d", target, rec.Code)
		}
	}
	if call(t, h, "POST", "/instances/web/stop", "", cookies); f.acted != nil {
		t.Error("a closed session acted")
	}
}

func TestLoginRefusals(t *testing.T) {
	h := newProtected(t, &fakeService{})
	for body, want := range map[string]int{
		`{"token":""}`: 401, `{}`: 401, `{"token":"goo"}`: 401, `{"token":"good","x":1}`: 400, `good`: 400, "": 400,
	} {
		rec := call(t, h, "POST", "/session", body, nil)
		if rec.Code != want || len(rec.Header().Values("Set-Cookie")) != 0 || strings.Contains(rec.Body.String(), "goo") {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body)
		}
	}
	for _, method := range []string{"GET", "DELETE"} { // only opening is free
		if rec := call(t, h, method, "/session", "", nil); rec.Code != 401 {
			t.Errorf("%s /session: %d", method, rec.Code)
		}
	}
}

func TestOtherSitesCannotAct(t *testing.T) {
	f := &fakeService{}
	h := newProtected(t, f)
	cookies := login(t, h)
	for _, headers := range [][]string{{"Sec-Fetch-Site", "cross-site"}, {"Sec-Fetch-Site", "same-site"}, {"Origin", "https://evil.example"}} {
		for _, target := range []string{"/instances/web/stop", "/session"} {
			rec := call(t, h, "POST", target, `{"token":"good"}`, cookies, headers...)
			if rec.Code != 403 || !strings.Contains(rec.Body.String(), `"cross_origin"`) {
				t.Errorf("%s %v: %d %s", target, headers, rec.Code, rec.Body)
			}
		}
	}
	if f.acted != nil {
		t.Error("another site stopped the instance")
	}
}

func TestLogoutEndsTheEventStream(t *testing.T) {
	h := newProtected(t, &fakeService{})
	cookies := login(t, h)
	ended := make(chan string, 1)
	go func() { ended <- call(t, h, "GET", "/events", "", cookies).Body.String() }()
	select {
	case <-ended:
		t.Fatal("the stream ended before the logout")
	case <-time.After(50 * time.Millisecond):
	}
	call(t, h, "DELETE", "/session", "", cookies)
	select {
	case body := <-ended:
		if !strings.Contains(body, ": connected") {
			t.Errorf("the stream never started: %q", body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the stream outlived the session")
	}
}

// On the socket too, a session gives the rights of its account and no others.
func TestASessionOnTheSocket(t *testing.T) {
	h := newAPI(t, &fakeService{})
	for cookie, want := range map[string]int{"": http.StatusOK, session.CookieName + "=closed": http.StatusUnauthorized} {
		r := httptest.NewRequest(http.MethodGet, BasePath+"/session", nil)
		if cookie != "" {
			r.Header.Set("Cookie", cookie)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != want {
			t.Errorf("with %q: %d, want %d", cookie, rec.Code, want)
		}
	}
}
