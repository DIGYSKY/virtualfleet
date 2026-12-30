package core

import (
	"slices"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/host"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

// looks makes the scout look at everything again.
func (n *node) looks() {
	n.scout.mu.Lock()
	for id, s := range n.scout.known {
		s.at = time.Time{}
		n.scout.known[id] = s
	}
	n.scout.mu.Unlock()
	n.scout.wake()
}

func TestWhetherTheInternetReachesAnEntrypoint(t *testing.T) {
	n := newNode(t)
	n.host.moves(ourIPv4, "", nil)
	site, port := n.site(hello), freePort(t)
	n.create("web")
	req := entry("front", "web", port, site)
	req.Host, req.Address = new("shop.example.org"), nil
	n.open(req)
	reaches := func(want ReachState) *Reach {
		t.Helper()
		var got *Reach
		n.eventually("the entrypoint is "+string(want), func() bool {
			got = n.entrypoint("front").Reach
			return got != nil && got.State == want
		})
		return got
	}
	reaches(ReachNowhere)

	behind := host.Reach{Addresses: []string{ourIPv4}, Public: []string{ourIPv4}, Local: "192.168.1.20", Found: host.FoundRefused}
	n.host.sees(behind)
	n.looks()
	if r := reaches(ReachUnconfirmed); r.ForwardTo != "192.168.1.20" || !slices.Equal(r.Ports, []uint16{port}) || r.Found != host.FoundRefused {
		t.Errorf("behind a router: %+v", r)
	}

	behind.Found = host.FoundSelf
	n.host.sees(behind)
	n.looks()
	reaches(ReachConfirmed)

	n.host.sees(host.Reach{Addresses: []string{"192.0.2.9"}, Public: []string{"192.0.2.9"}, Local: "192.168.1.20", Found: host.FoundOther})
	n.looks()
	if r := reaches(ReachElsewhere); r.ForwardTo != "" {
		t.Errorf("a router cannot help: %+v", r)
	}

	n.host.sees(host.Reach{Addresses: []string{"192.168.1.20"}}) // on purpose
	n.looks()
	n.eventually("the Internet does not matter", func() bool { return n.entrypoint("front").Reach == nil })
}

func TestAVisitConfirms(t *testing.T) {
	n := newNode(t)
	e := store.Entrypoint{ID: "1", Name: "front", Spec: store.EntrypointSpec{Protocol: traffic.HTTPS, Host: "shop.example.org", Port: 443, Redirect: true}}
	seen := func(r host.Reach, elsewhere bool) {
		n.scout.mu.Lock()
		n.scout.known[e.ID] = sight{host: e.Spec.Host, port: 443, reach: r, elsewhere: elsewhere}
		n.scout.mu.Unlock()
	}
	ours := host.Reach{Addresses: []string{ourIPv4, ourIPv6}, Public: []string{ourIPv4}, Own: true}
	recent, old := time.Now().Add(-time.Hour), time.Now().Add(-2*visitLasts)
	for name, c := range map[string]struct {
		reach     host.Reach
		elsewhere bool
		visits    measured
		want      ReachState
	}{
		"no visit":                        {ours, false, measured{}, ReachUnconfirmed},
		"a visit":                         {ours, false, measured{visited4: recent}, ReachConfirmed},
		"an old one":                      {ours, false, measured{visited4: old}, ReachUnconfirmed},
		"IPv6 says nothing of IPv4":       {ours, false, measured{visited6: recent}, ReachUnconfirmed},
		"a visit by another domain":       {host.Reach{Addresses: []string{"192.0.2.9"}, Public: []string{"192.0.2.9"}}, true, measured{visited4: recent}, ReachElsewhere},
		"a visit when it is only in IPv6": {host.Reach{Addresses: []string{ourIPv6}, Public: []string{ourIPv6}, Own: true}, false, measured{visited6: recent}, ReachConfirmed},
	} {
		seen(c.reach, c.elsewhere)
		if got := n.scout.reach(e, c.visits); got == nil || got.State != c.want || got.ForwardTo != "" || len(got.Ports) != 2 {
			t.Errorf("%s: %+v", name, got)
		}
	}
	for name, s := range map[string]store.EntrypointSpec{
		"TCP":              {Protocol: traffic.TCP, Port: 443},
		"without a domain": {Protocol: traffic.HTTP, Port: 443},
		"for a group":      {Protocol: traffic.HTTP, Host: "shop.example.org", Port: 443, From: []string{"shop"}},
		"on the node only": {Protocol: traffic.HTTP, Host: "shop.example.org", Address: "127.0.0.1", Port: 443},
	} {
		if facing(s) {
			t.Errorf("%s: the Internet does not matter", name)
		}
	}
}

// A visitor is not told that a domain leads nowhere while VirtualFleet puts it
// online: the node looks before the records are there.
func TestNotNowhereWhileTheRecordsArePublished(t *testing.T) {
	n := newRegistrarNode(t)
	n.host.sees(host.Reach{}) // the resolver does not know the name yet
	site := n.site(hello)
	n.create("web")
	req := entry("front", "web", freePort(t), site)
	req.Host, req.Address, req.DNS = new("shop."+ourDomain), nil, new(true)
	n.open(req)
	e := n.entrypoint("front")
	n.eventually("its records are made", func() bool { return n.sub(e.Spec.Host).State == SubdomainOnline })
	n.eventually("the scout looks at it", func() bool {
		n.scout.mu.Lock()
		defer n.scout.mu.Unlock()
		_, ok := n.scout.known[e.ID]
		return ok
	})
	if r := n.entrypoint("front").Reach; r != nil {
		t.Errorf("just made: %+v", r)
	}
	if got := n.scout.pause(); got != nowhereEvery {
		t.Errorf("a name without an address is looked at again in %s", got)
	}

	// Long after, a name that still has no address is a real problem.
	n.registrar.mu.Lock()
	n.registrar.hosts[e.Spec.Host].made = time.Now().Add(-publishWait)
	n.registrar.mu.Unlock()
	if r := n.entrypoint("front").Reach; r == nil || r.State != ReachNowhere {
		t.Errorf("long after: %+v", r)
	}

	n.host.sees(host.Reach{Addresses: []string{ourIPv4}, Public: []string{ourIPv4}, Own: true})
	n.looks()
	n.eventually("the node sees the name", func() bool {
		r := n.entrypoint("front").Reach
		return r != nil && r.State == ReachUnconfirmed
	})
}

func TestANameWithoutAnAddressIsLookedAtSoon(t *testing.T) {
	n := newNode(t)
	e := store.Entrypoint{ID: "1", Spec: store.EntrypointSpec{Host: "shop.example.org", Port: 443}}
	for name, c := range map[string]struct {
		reach host.Reach
		age   time.Duration
		want  bool
	}{
		"nowhere":           {host.Reach{}, nowhereEvery, true},
		"nowhere, just now": {host.Reach{}, 0, false},
		"elsewhere":         {host.Reach{Addresses: []string{"192.0.2.9"}}, nowhereEvery, false},
	} {
		n.scout.mu.Lock()
		n.scout.known[e.ID] = sight{host: e.Spec.Host, port: 443, reach: c.reach, at: time.Now().Add(-c.age)}
		n.scout.mu.Unlock()
		if got := n.scout.due(e); got != c.want {
			t.Errorf("%s: due = %v", name, got)
		}
	}
}
