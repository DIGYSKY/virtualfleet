package proxy

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"os"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

func TestOnlySomeClients(t *testing.T) {
	p := start(t)
	route := webRoute(freePort(t), site(t, "a", nil))
	ask := func() int {
		t.Helper()
		resp, err := http.Get("http://" + address(route) + "/")
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	set := func(from ...string) {
		route.Restricted, route.From = true, nil
		for _, f := range from {
			route.From = append(route.From, netip.MustParsePrefix(f))
		}
		p.Set([]traffic.Route{route})
	}
	set("10.84.1.0/24", "127.0.0.0/8")
	until(t, "the site answers", func() bool { return ask() == http.StatusOK })
	set("10.84.1.0/24")
	if code := ask(); code != http.StatusNotFound {
		t.Errorf("another client: %d", code)
	}
	set() // its network does not exist: nobody
	if code := ask(); code != http.StatusNotFound {
		t.Errorf("no client at all: %d", code)
	}

	route.ID, route.Protocol, route.Port = "r2", traffic.TCP, freePort(t)
	route.Rules.Check = traffic.Check{Kind: traffic.CheckTCP, Every: 50 * time.Millisecond}
	set("10.84.1.0/24")
	conn, err := net.Dial("tcp", address(route))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if n, err := conn.Read(make([]byte, 1)); err == nil {
		t.Errorf("read %d bytes", n)
	} else if errors.Is(err, os.ErrDeadlineExceeded) {
		t.Error("the connection stays open")
	}
}

func TestGuard(t *testing.T) {
	g := guard{netip.MustParsePrefix("10.84.1.0/24"), netip.MustParsePrefix("fd00:1::/64")}
	for client, want := range map[string]bool{
		"10.84.1.7:4000": true, "[::ffff:10.84.1.7]:4000": true, "[fd00:1::7]:4000": true, "10.84.2.7:4000": false, "[fe80::1%eth0]:1": false, "": false,
	} {
		if got := g.admits(client); got != want {
			t.Errorf("%s: %v", client, got)
		}
	}
}
