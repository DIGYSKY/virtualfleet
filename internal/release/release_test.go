package release

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		latest, installed string
		want              bool
	}{
		{"1.0.1", "v1.0.0", true},
		{"1.10.0", "v1.9.3", true},
		{"2.0.0", "v1.9.3", true},
		{"1.1.0", "v1.1.0-rc.1", true},
		{"1.0.1", "v1.0.1", false},
		{"1.0.1", "v1.1.0-rc.1", false},
		{"1.0.1", "v1.1.0", false},
		{"1.0.1", "91280a2", false},
		{"1.0.1", "v1.0.0-3-g91280a2", false},
		{"1.0.1", "v1.0.0-dirty", false},
		{"1.0.1", "dev", false},
		{"", "v1.0.0", false},
	} {
		if got := Newer(c.latest, c.installed); got != c.want {
			t.Errorf("%q after %q: %t", c.latest, c.installed, got)
		}
	}
}

func TestLatest(t *testing.T) {
	answer, status := "", http.StatusOK
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.String() != index || r.Header.Get("User-Agent") != "virtualfleet" || r.Header.Get("Cookie") != "" {
			t.Errorf("asked %s with %v", r.URL, r.Header)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	defer site.Close()
	answer = `Package: virtualfleet
Version: 1.9.0
Description: manager of virtual machines
 Version: 8.0.0

Package: virtualfleet
Version: 1.10.0

Package: virtualfleet
Version: 1.11.0~rc.1

Package: other
Version: 9.0.0
`
	if got, err := Latest(t.Context(), site.URL); got != "1.10.0" || err != nil {
		t.Errorf("latest = %q %v", got, err)
	}
	answer = "<html>Log in to the hotel</html>"
	if got, err := Latest(t.Context(), site.URL); got != "" || err == nil {
		t.Errorf("another page: %q %v", got, err)
	}
	status = http.StatusNotFound
	if _, err := Latest(t.Context(), site.URL); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("missing: %v", err)
	}
	site.Close()
	if _, err := Latest(t.Context(), site.URL); err == nil || strings.Contains(err.Error(), index) {
		t.Errorf("closed: %v", err)
	}
}
