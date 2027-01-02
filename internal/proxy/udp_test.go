package proxy

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

// answerer is a program that answers each datagram with its name.
func answerer(t *testing.T, name, address string) (traffic.Backend, *net.UDPConn) {
	t.Helper()
	pc, err := net.ListenPacket("udp", address)
	if err != nil {
		t.Fatal(err)
	}
	conn := pc.(*net.UDPConn)
	t.Cleanup(func() { _ = conn.Close() })
	go func() {
		buffer := make([]byte, maxDatagram)
		for {
			n, from, err := conn.ReadFromUDPAddrPort(buffer)
			if err != nil {
				return
			}
			if n > 0 { // a health check is empty
				_, _ = conn.WriteToUDPAddrPort([]byte(name+":"+string(buffer[:n])), from)
			}
		}
	}()
	return traffic.Backend{ID: name, Address: conn.LocalAddr().String(), Weight: 1}, conn
}

func packetRoute(t *testing.T, backends ...traffic.Backend) traffic.Route {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pc.Close() }()
	r := webRoute(uint16(pc.LocalAddr().(*net.UDPAddr).Port), backends...) //nolint:gosec // a port fits
	r.Protocol, r.Rules.Algorithm = traffic.UDP, traffic.RoundRobin
	r.Rules.Check = traffic.Check{Kind: traffic.CheckUDP, Every: 50 * time.Millisecond}
	return r
}

type player struct{ net.Conn }

func join(t *testing.T, r traffic.Route) player {
	t.Helper()
	conn, err := net.Dial("udp", address(r))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return player{conn}
}

// say returns the answer, or nothing.
func (p player) say(text string, patience time.Duration) string {
	if _, err := p.Write([]byte(text)); err != nil {
		return ""
	}
	_ = p.SetReadDeadline(time.Now().Add(patience))
	buffer := make([]byte, maxDatagram)
	n, _ := p.Read(buffer)
	return string(buffer[:n])
}

func TestUDP(t *testing.T) {
	t.Parallel() // it waits for the end of a session
	a, _ := answerer(t, "a", "127.0.0.1:0")
	b, _ := answerer(t, "b", "127.0.0.1:0")
	p := start(t)
	r := packetRoute(t, a, b)
	p.Set([]traffic.Route{r})
	ready(t, p, 2)

	one, two := join(t, r), join(t, r)
	first, second := one.say("hi", 5*time.Second), two.say("hi", 5*time.Second)
	if first == second || first != "a:hi" && first != "b:hi" {
		t.Fatalf("answers = %q, %q", first, second)
	}
	for range 5 { // the same visitor stays where it is
		if again := one.say("hi", 5*time.Second); again != first {
			t.Fatalf("moved from %q to %q", first, again)
		}
	}
	big := strings.Repeat("x", 8000)
	if got := one.say(big, 5*time.Second); got != first[:2]+big {
		t.Errorf("a big datagram came back with %d bytes", len(got))
	}
	// Both ways, a datagram is counted just after it has left.
	until(t, "every byte is counted", func() bool {
		now := reading(p, "r1").Counters
		return now.In >= 7*2+8000 && now.Out >= 7*4+8002
	})
	now := reading(p, "r1")
	if now.Active != 2 || now.Counters.In != 7*2+8000 || now.Counters.Out != 7*4+8002 {
		t.Errorf("%d sessions, %d bytes in, %d out", now.Active, now.Counters.In, now.Counters.Out)
	}

	r.Rules.Algorithm = traffic.Sticky
	p.Set([]traffic.Route{r})
	home := join(t, r).say("hi", 5*time.Second)
	for range 4 {
		if got := join(t, r).say("hi", 5*time.Second); got != home {
			t.Errorf("the same address went to %q, then %q", home, got)
		}
	}
	// A single question ends soon: the counters then have it.
	until := time.Now().Add(idleOnce + 3*sweepEvery)
	for reading(p, "r1").Active > 1 && time.Now().Before(until) {
		time.Sleep(50 * time.Millisecond)
	}
	if now := reading(p, "r1"); now.Active != 1 || now.Counters.Requests != 6 || now.Counters.Errors != 0 {
		t.Errorf("%d sessions, %d over, %d errors", now.Active, now.Counters.Requests, now.Counters.Errors)
	}
	if _, ok := now.Counters.Latency.Quantile(0.5); ok {
		t.Error("a session counts once it is over")
	}
}

// The visitors of an instance that stops go to another one.
func TestUDPFailover(t *testing.T) {
	a, first := answerer(t, "a", "127.0.0.1:0")
	b, second := answerer(t, "b", "127.0.0.1:0")
	p := start(t)
	r := packetRoute(t, a, b)
	p.Set([]traffic.Route{r})
	ready(t, p, 2)
	one := join(t, r)
	home := one.say("hi", 5*time.Second)
	if home == "a:hi" {
		_ = first.Close()
	} else {
		_ = second.Close()
	}
	until(t, "the other instance answers", func() bool {
		got := one.say("hi", 100*time.Millisecond)
		return got != "" && got != home
	})
	ready(t, p, 1)
	_, _ = first.Close(), second.Close()
	ready(t, p, 0)
	if got := join(t, r).say("hi", 200*time.Millisecond); got != "" {
		t.Errorf("nobody is there, and yet %q", got)
	}
	until(t, "the refusal is counted", func() bool { return reading(p, "r1").Counters.Errors > 0 })
	if reading(p, "r1").Counters.Rejected != 0 {
		t.Error("nobody is there: this is no lack of room")
	}

	// It comes back on the same port.
	_, _ = answerer(t, "again", a.Address)
	ready(t, p, 1)
	until(t, "an answer again", func() bool { return join(t, r).say("hi", 100*time.Millisecond) == "again:hi" })
}

func TestUDPLimits(t *testing.T) {
	a, _ := answerer(t, "a", "127.0.0.1:0")
	p := start(t)
	r := packetRoute(t, a)
	r.Rules.MaxActive, r.Rules.Over = 1, traffic.Reject
	p.Set([]traffic.Route{r})
	ready(t, p, 1)
	if got := join(t, r).say("hi", 5*time.Second); got != "a:hi" {
		t.Fatalf("got %q", got)
	}
	for range 3 { // the same visitor, who tries again
		if got := join(t, r).say("hi", 50*time.Millisecond); got != "" {
			t.Errorf("one session too many: %q", got)
		}
	}
	until(t, "the refusals", func() bool { return reading(p, "r1").Counters.Rejected == 3 })
}

// An instance to stop gets no new visitor, and waits for the quiet ones a little only.
func TestUDPDrain(t *testing.T) {
	t.Parallel()
	a, _ := answerer(t, "a", "127.0.0.1:0")
	p := start(t)
	r := packetRoute(t, a)
	p.Set([]traffic.Route{r})
	ready(t, p, 1)
	one := join(t, r)
	one.say("hi", 5*time.Second)
	one.say("hi", 5*time.Second)
	began := time.Now()
	p.Drain(context.Background(), "a", time.Minute)
	if took := time.Since(began); took < idleDraining/2 || took > idleDraining+3*sweepEvery {
		t.Errorf("drained in %s", took)
	}
}

func TestUDPGuard(t *testing.T) {
	a, _ := answerer(t, "a", "127.0.0.1:0")
	p := start(t)
	r := packetRoute(t, a)
	r.Restricted, r.From = true, []netip.Prefix{netip.MustParsePrefix("10.84.1.0/24")}
	p.Set([]traffic.Route{r})
	ready(t, p, 1)
	if got := join(t, r).say("hi", 100*time.Millisecond); got != "" {
		t.Errorf("another client got %q", got)
	}
	r.From = append(r.From, netip.MustParsePrefix("127.0.0.0/8"))
	p.Set([]traffic.Route{r})
	if got := join(t, r).say("hi", 5*time.Second); got != "a:hi" {
		t.Errorf("got %q", got)
	}
}

// A list that changes also ends what it no longer allows.
func TestUDPAddressTakenAway(t *testing.T) {
	t.Parallel()
	a, _ := answerer(t, "a", "127.0.0.1:0")
	p := start(t)
	r := packetRoute(t, a)
	r.Restricted, r.From = true, []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}
	p.Set([]traffic.Route{r})
	ready(t, p, 1)
	visitor := join(t, r)
	if got := visitor.say("hi", 5*time.Second); got != "a:hi" {
		t.Fatalf("an allowed address got %q", got)
	}
	r.From = []netip.Prefix{netip.MustParsePrefix("203.0.113.7/32")}
	p.Set([]traffic.Route{r})
	until(t, "the session ends", func() bool { return reading(p, r.ID).Active == 0 })
	if got := visitor.say("still there", 100*time.Millisecond); got != "" {
		t.Errorf("an address taken away got %q", got)
	}
}

// An address of a network of the node must come by its card. One of the Internet
// comes by any: a list of addresses would else let none of them in.
func TestArrivedFrom(t *testing.T) {
	if arrivedFrom(0, netip.MustParseAddr("203.0.113.7")) {
		t.Error("nobody knows which card it came by")
	}
	cards, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	looked := 0
	for _, card := range cards {
		if card.Flags&net.FlagLoopback != 0 {
			if !arrivedFrom(card.Index, netip.MustParseAddr("127.0.0.1")) {
				t.Error("the node cannot talk to itself")
			}
			continue
		}
		looked++
		if !arrivedFrom(card.Index, netip.MustParseAddr("203.0.113.7")) {
			t.Errorf("%s: an address of the Internet is refused", card.Name)
		}
		if arrivedFrom(card.Index, netip.MustParseAddr("127.0.0.1")) {
			t.Errorf("%s: the address of the node itself came from outside", card.Name)
		}
	}
	if looked == 0 {
		t.Skip("only a loopback here")
	}
}

// talks says whether an address of this machine works in UDP at all: the one of a
// VPN may not.
func talks(t *testing.T, host string) bool {
	t.Helper()
	pc, err := net.ListenPacket("udp", net.JoinHostPort(host, "0"))
	if err != nil {
		return false
	}
	defer func() { _ = pc.Close() }()
	conn, err := net.Dial("udp", pc.LocalAddr().String())
	if err != nil {
		return false
	}
	defer func() { _ = conn.Close() }()
	_, _ = conn.Write([]byte("hi"))
	_ = pc.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	_, _, err = pc.ReadFrom(make([]byte, 8))
	return err == nil
}

// Every address of the node answers as itself, in IPv4 and in IPv6.
func TestUDPOnEveryAddress(t *testing.T) {
	a, _ := answerer(t, "a", "127.0.0.1:0")
	p := start(t)
	r := packetRoute(t, a)
	r.Address = ""
	p.Set([]traffic.Route{r})
	ready(t, p, 1)
	hosts := []string{"127.0.0.1", "::1"}
	if list, err := net.InterfaceAddrs(); err == nil {
		for _, one := range list {
			if n, ok := one.(*net.IPNet); ok && !n.IP.IsLoopback() && !n.IP.IsLinkLocalUnicast() && talks(t, n.IP.String()) {
				hosts = append(hosts, n.IP.String())
			}
		}
	}
	for _, host := range hosts {
		conn, err := net.Dial("udp", net.JoinHostPort(host, fmt.Sprint(r.Port)))
		if err != nil {
			continue // no IPv6 here
		}
		// Its socket only takes what comes from this address.
		if got := (player{conn}).say("hi", 2*time.Second); got != "a:hi" {
			t.Errorf("%s: got %q", host, got)
		}
		_ = conn.Close()
	}
}

func TestUDPRoom(t *testing.T) {
	r := room{places: map[netip.Prefix]int{}}
	place := placeOf("192.0.2.1:1")
	for range maxSessionsForPlace {
		if !r.enter(place) {
			t.Fatal("there is room")
		}
	}
	if r.enter(place) || !r.enter(placeOf("192.0.2.2:1")) {
		t.Fatal("one visitor must leave room to the others")
	}
	for range maxSessionsForPlace {
		r.leave(place)
	}
	if r.total != 1 || len(r.places) != 1 {
		t.Fatalf("%d sessions from %d places are left", r.total, len(r.places))
	}
}

func TestAskPort(t *testing.T) {
	quiet, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p, check := start(t), traffic.Check{Kind: traffic.CheckUDP}
	at := quiet.LocalAddr().String()
	if err := p.Probe(t.Context(), check, traffic.Backend{}.In, at, ""); err != nil {
		t.Errorf("silence is no failure: %v", err)
	}
	buffer := make([]byte, 8)
	_ = quiet.SetReadDeadline(time.Now().Add(time.Second))
	if n, _, err := quiet.ReadFrom(buffer); errors.Is(err, os.ErrDeadlineExceeded) || n != 0 {
		t.Errorf("%d bytes, %v: the program should get an empty datagram", n, err)
	}
	_ = quiet.Close()
	if err := p.Probe(t.Context(), check, traffic.Backend{}.In, at, ""); !refusal(err) {
		t.Errorf("a closed port gives %v", err)
	}
}
