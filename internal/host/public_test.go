package host

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestIsPublic(t *testing.T) {
	for address, want := range map[string]bool{
		"8.8.4.4": true, "192.168.1.10": false, "100.101.102.103": false, "127.0.0.1": false, "169.254.1.1": false,
		"2a01:e0a::1": true, "fd00::1": false, "fe80::1": false, "::ffff:10.0.0.1": false,
	} {
		if got := IsPublic(netip.MustParseAddr(address)); got != want {
			t.Errorf("%s = %v", address, got)
		}
	}
}

func TestAsk(t *testing.T) {
	said := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, said) }))
	defer srv.Close()
	for text, want := range map[string]string{"fl=1\nip=8.8.4.4\nts=2\n": "8.8.4.4", "ip=10.0.0.1\n": "", "hello": "", "ip=x": ""} {
		said = text
		got, err := ask(t.Context(), srv.URL, "tcp4")
		if (err == nil) != (want != "") || want != "" && got.String() != want {
			t.Errorf("%q = %v %v", text, got, err)
		}
	}
}
