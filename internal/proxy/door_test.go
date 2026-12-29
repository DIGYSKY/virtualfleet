package proxy

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"testing"
)

func TestTheDoorOfTheInterface(t *testing.T) {
	say := func(text string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(text)) })
	}
	face := &Interface{Handler: say("near"), Open: say("open")}
	for from, near := range map[string]bool{
		"127.0.0.1:5000": true, "192.168.1.20:5000": true, "10.0.0.4:5000": true, "100.64.3.2:5000": true, "[::1]:5000": true,
		"[fd00::4]:5000": true, "[fe80::1%en0]:5000": true, "[::ffff:192.168.1.20]:5000": true,
		"203.0.113.7:5000": false, "[2001:db8::7]:5000": false, "[::ffff:203.0.113.7]:5000": false, "": false, "nobody": false,
	} {
		visit := func(open bool) (int, string) {
			r := httptest.NewRequest(http.MethodGet, "https://virtualfleet.example.org/", nil)
			r.RemoteAddr = from
			r.Header.Set("X-Forwarded-For", "192.168.1.20") // anyone can write it
			rec := httptest.NewRecorder()
			var now atomic.Bool
			now.Store(open)
			face.door(&now).ServeHTTP(rec, r)
			return rec.Code, rec.Body.String()
		}
		if status, body := visit(false); near != (body == "near") || near != (status == http.StatusOK) {
			t.Errorf("closed, from %q: %d %q", from, status, body)
		}
		if _, body := visit(true); body != "open" {
			t.Errorf("open, from %q: %q", from, body)
		}
	}
}

func TestAnInstanceIsNotTheLocalNetwork(t *testing.T) {
	defer func(before func(netip.Addr) bool) { fromGuest = before }(fromGuest)
	fromGuest = func(a netip.Addr) bool {
		return a.Zone() == "docker0" || netip.MustParsePrefix("172.17.0.0/16").Contains(a)
	}
	chosen := []netip.Prefix{netip.MustParsePrefix("192.168.1.0/24"), netip.MustParsePrefix("172.17.0.4/32")}
	for from, want := range map[string][2]bool{ // recognized, then chosen
		"192.168.1.20:5000": {true, true}, "192.168.2.20:5000": {true, false}, "127.0.0.1:5000": {true, true},
		"172.17.0.3:5000": {false, false}, "172.17.0.4:5000": {false, true}, "[::ffff:172.17.0.3]:5000": {false, false},
		"[fe80::3%docker0]:5000": {false, false}, "[fe80::3%eth0]:5000": {true, false},
	} {
		if got := [2]bool{(&Interface{}).nearby(from), (&Interface{Networks: chosen}).nearby(from)}; got != want {
			t.Errorf("from %s: %v, want %v", from, got, want)
		}
	}
}
