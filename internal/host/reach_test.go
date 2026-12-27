package host

import (
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"testing"
)

func TestClassify(t *testing.T) {
	parse := func(list ...string) (out []netip.Addr) {
		for _, a := range list {
			out = append(out, netip.MustParseAddr(a))
		}
		return out
	}
	for name, c := range map[string]struct {
		found, own    []netip.Addr
		public, visit []string
		isOwn         bool
	}{
		"behind a router":         {parse("203.0.113.7", "2a01:db8::7"), parse("192.168.1.20", "2a01:db8::7"), []string{"203.0.113.7"}, []string{"203.0.113.7"}, false},
		"on the Internet":         {parse("203.0.113.7"), parse("203.0.113.7"), []string{"203.0.113.7"}, nil, true},
		"in IPv6 only":            {parse("2a01:db8::7"), parse("2a01:db8::7"), []string{"2a01:db8::7"}, nil, true},
		"on the local network":    {parse("192.168.1.20"), parse("192.168.1.20"), nil, nil, false},
		"written in another form": {parse("::ffff:203.0.113.7"), nil, []string{"203.0.113.7"}, []string{"203.0.113.7"}, false},
	} {
		got, visit := classify(c.found, c.own)
		var to []string
		for _, a := range visit {
			to = append(to, a.String())
		}
		if len(got.Addresses) != len(c.found) || !slices.Equal(got.Public, c.public) || !slices.Equal(to, c.visit) || got.Own != c.isOwn {
			t.Errorf("%s: %+v, visit %v", name, got, to)
		}
	}
}

func TestKnock(t *testing.T) {
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	defer srv.Close()
	at := srv.Listener.Addr().(*net.TCPAddr).AddrPort()
	mine := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	another := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("another")})
	plain := httptest.NewServer(http.NotFoundHandler())
	defer plain.Close()
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	nobody := closed.Addr().(*net.TCPAddr).AddrPort()
	_ = closed.Close()
	for name, c := range map[string]struct {
		at    netip.AddrPort
		chain []byte
		want  Finding
	}{
		"itself":                {at, mine, FoundSelf},
		"another certificate":   {at, another, FoundOther},
		"no TLS":                {plain.Listener.Addr().(*net.TCPAddr).AddrPort(), mine, FoundOther},
		"nothing to compare to": {at, nil, FoundOpen},
		"nobody":                {nobody, mine, FoundRefused},
	} {
		if got := knock(t.Context(), c.at, "example.com", c.chain); got != c.want {
			t.Errorf("%s: %q", name, got)
		}
	}
	if better(FoundSilent, FoundRefused) != FoundRefused || better("", FoundSilent) != FoundSilent || better(FoundSelf, FoundOther) != FoundSelf {
		t.Error("the findings are in the wrong order")
	}
}
