package proxy

import (
	"net/netip"
	"testing"
	"time"
)

func TestLobbyRemembersTheInternet(t *testing.T) {
	now := time.Date(2026, 12, 24, 14, 0, 0, 0, time.UTC)
	l := &lobby{networks: []netip.Prefix{netip.MustParsePrefix("2a01:db8:1::2/64")}, looked: now}
	for _, from := range []string{"192.168.1.10", "127.0.0.1", "100.101.102.103", "fd00::1", "2a01:db8:1::99"} {
		l.note(netip.MustParseAddr(from), now)
	}
	if v4, v6 := l.visits(); !v4.IsZero() || !v6.IsZero() {
		t.Errorf("neighbors are not the Internet: %v %v", v4, v6)
	}
	l.note(netip.MustParseAddr("198.51.100.4"), now)
	l.note(netip.MustParseAddr("198.51.100.5"), now.Add(time.Second)) // too soon to be worth a change
	if v4, v6 := l.visits(); !v4.Equal(now) || !v6.IsZero() {
		t.Errorf("visits = %v %v", v4, v6)
	}
	l.networks, l.looked = nil, now
	l.note(netip.MustParseAddr("2a01:db8:2::1"), now.Add(30*time.Second))
	if _, v6 := l.visits(); !v6.Equal(now.Add(30 * time.Second)) {
		t.Errorf("visit in IPv6 = %v", v6)
	}
}
