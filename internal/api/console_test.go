package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// The browser lets any page open a WebSocket here, with the cookie of the user.
func TestConsoleRefusesOtherSites(t *testing.T) {
	h := newProtected(t, &fakeService{err: instance.Errorf(instance.CodeInvalid, "stopped")})
	upgrade := []string{"Connection", "Upgrade", "Upgrade", "websocket"}
	cookies := login(t, h)
	for _, tt := range []struct {
		cookies []*http.Cookie
		headers []string
		want    int
	}{
		{nil, nil, 401},
		{cookies, []string{"Origin", "https://evil.example"}, 403},
		{cookies, []string{"Origin", "https://example.com:8443"}, 403}, // same host, other port
		{cookies, []string{"Origin", "null"}, 403},
		{cookies, []string{"Origin", "https://example.com", "Sec-Fetch-Site", "same-site"}, 403},
		{nil, []string{"Origin", "https://evil.example", "Authorization", "Bearer good"}, 403},
		// A recorder cannot become a WebSocket: going that far is enough.
		{cookies, []string{"Origin", "https://example.com", "Sec-Fetch-Site", "same-origin"}, 426},
		{cookies, []string{"Origin", "https://example.com"}, 426},
	} {
		rec := call(t, h, "GET", "/instances/web/console", "", tt.cookies, append(tt.headers, upgrade...)...)
		if rec.Code != tt.want && (tt.want != 426 || rec.Code == 401 || rec.Code == 403) {
			t.Errorf("%v: %d %s, want %d", tt.headers, rec.Code, rec.Body, tt.want)
		}
	}
}

func TestConsoleChecksItsRequest(t *testing.T) {
	for _, query := range []string{"mode=x", "columns=-1", "rows=1001", "columns=a", "type=pod"} {
		rec := httptest.NewRecorder()
		newAPI(t, &fakeService{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, BasePath+"/instances/web/console?"+query, nil))
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), "invalid_request") {
			t.Errorf("%s: %d %s", query, rec.Code, rec.Body)
		}
	}
}

func TestCloseReasonFits(t *testing.T) {
	got := closeReason(strings.Repeat("é", 100))
	if len(got) > maxCloseReason || !utf8.ValidString(got) || len(got) < maxCloseReason-1 {
		t.Errorf("%d bytes: %q", len(got), got)
	}
}
