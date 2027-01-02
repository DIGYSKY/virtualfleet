package core

import (
	"context"
	"math"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/host"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/metrics"
	"github.com/DIGYSKY/virtualfleet/internal/nodebridge/nodebridgetest"
	"github.com/DIGYSKY/virtualfleet/internal/nodeguard"
	"github.com/DIGYSKY/virtualfleet/internal/nodeguard/nodeguardtest"
	"github.com/DIGYSKY/virtualfleet/internal/nodeupdate"
	"github.com/DIGYSKY/virtualfleet/internal/nodeupdate/nodeupdatetest"
	"github.com/DIGYSKY/virtualfleet/internal/nodewall"
	"github.com/DIGYSKY/virtualfleet/internal/nodewall/nodewalltest"
)

const gib = 1 << 30

// fakeMachine is a node with two disks.
type fakeMachine struct {
	mu   sync.Mutex
	load instance.NodeLoad
	ipv4 string // on the Internet
	ipv6 string
	lost error      // it cannot tell
	seen host.Reach // of any domain

	fragile6 string
	boot     string
	discard  bool // the disk of Docker is mounted with "discard"

	nodebridgetest.Fake
	updates nodeupdatetest.Fake
	guard   nodeguardtest.Fake
	wall    nodewalltest.Fake
}

func (m *fakeMachine) PublicAddress(_ context.Context, v6 bool) (netip.Addr, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	text := m.ipv4
	if v6 {
		text = m.ipv6
	}
	switch {
	case m.lost != nil:
		return netip.Addr{}, m.lost
	case text == "":
		return netip.Addr{}, host.ErrNoRoute
	}
	return netip.MustParseAddr(text), nil
}

func (m *fakeMachine) LocalAddress(context.Context) (netip.Addr, bool) {
	return netip.MustParseAddr("192.168.1.20"), true
}

func (m *fakeMachine) Reach(context.Context, string, uint16, []byte) (host.Reach, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.seen, nil
}

func (m *fakeMachine) sees(r host.Reach) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seen = r
}

func (m *fakeMachine) moves(ipv4, ipv6 string, lost error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ipv4, m.ipv6, m.lost = ipv4, ipv6, lost
}

func (m *fakeMachine) Boot() string { return m.boot }

func (m *fakeMachine) Update() (nodeupdate.State, error) { return m.updates.Update() }

func (m *fakeMachine) Wall(_ context.Context, o nodewall.Order) (nodewall.Answer, error) {
	return m.wall.Wall(o)
}

func (m *fakeMachine) Exposure(ctx context.Context) (nodeguard.State, error) {
	return m.guard.Exposure(ctx)
}

func (m *fakeMachine) InstallUpdate(ctx context.Context, version string) error {
	return m.updates.InstallUpdate(ctx, version)
}

func (m *fakeMachine) Load() (instance.NodeLoad, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.load
	if out.Cores == 0 {
		out = instance.NodeLoad{Cores: 4, Memory: 4 * gib, MemoryTotal: 16 * gib}
	}
	out.Time = time.Now()
	return out, nil
}

func (m *fakeMachine) Discards(string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.discard
}

func (m *fakeMachine) Holding(path string) (host.Filesystem, error) {
	if strings.HasPrefix(path, "/data") {
		return host.Filesystem{Mount: "/data", Used: 90 * gib, Capacity: 100 * gib}, nil
	}
	return host.Filesystem{Mount: "/", Used: 10 * gib, Capacity: 100 * gib}, nil
}

func (m *fakeMachine) Listener(string, uint16) (string, bool) { return "", false }

func (m *fakeMachine) Links() (instance.Links, error) {
	return instance.Links{
		Links: []instance.Link{
			{Name: "enp3s0", Addresses: []string{"192.168.1.20/24"}, Gateway: "192.168.1.1"},
			{Name: "wlp2s0", Addresses: []string{"192.168.2.20/24"}, Wireless: true},
			{Name: "br0", Bridge: true, Addresses: []string{"192.168.3.20/24"}, Gateway: "192.168.3.1"},
		},
		Ranges:   []string{"10.84.0.0/24", "100.64.0.0/10", "192.168.1.0/24", "192.168.2.0/24", "192.168.3.0/24", "2001:db8:1::/64"},
		Fragile6: m.fragile6,
	}, nil
}

func (n *node) loads() Loads {
	n.t.Helper()
	l, err := n.Loads(n.t.Context())
	if err != nil {
		n.t.Fatal(err)
	}
	return l
}

func TestStorageThatFillsUpTogetherIsOne(t *testing.T) {
	n := newNode(t)
	n.shutdown()
	n.ctrs.SetPlaces(instance.Place{Engine: instance.Docker, Name: "docker", Path: "/data/docker"})
	n.vms.SetPlaces(instance.Place{Engine: instance.Libvirt, Name: "virtualfleet", Path: "/data/vm"},
		instance.Place{Engine: instance.Libvirt, Name: "lvm", Used: 1, Capacity: 2})
	n.boot()
	storage := n.loads().Storage
	if len(storage) != 3 || storage[0].Name != "/" || len(storage[0].Uses) != 0 ||
		storage[1].Name != "/data" || len(storage[1].Uses) != 2 || storage[1].Used != 90*gib ||
		storage[2].Name != "lvm" || storage[2].Capacity != 2 {
		t.Errorf("storage = %+v", storage)
	}
}

func TestRates(t *testing.T) {
	n := newNode(t)
	op := n.create("web")
	n.quiet()
	start := time.Now()
	n.monitor.previous = map[string]reading{}
	at := func(seconds int, cpu float64, in uint64) agent.Reading {
		when := start.Add(time.Duration(seconds) * time.Second)
		counters := instance.Counters{CPUSeconds: cpu, Network: &instance.Transfer{In: in}}
		return agent.Reading{
			Node: &instance.NodeLoad{Counters: counters, Time: when, Cores: 2, Memory: 1, MemoryTotal: 4},
			Instances: []instance.Measured{
				{
					Observed: instance.Observed{
						Kind: instance.Container, Name: "renamed", EngineID: "e1", VCPU: 1, Memory: 8,
						Marker: &instance.Marker{ID: op.InstanceID},
					},
					Load: &instance.Load{Counters: counters, Time: when, Memory: 3, Resident: 4},
				},
				{Observed: instance.Observed{Kind: instance.Container, Name: "off", EngineID: "e2"}},
			},
		}
	}
	look := func(r agent.Reading) Loads {
		n.monitor.measure(t.Context(), r)
		return n.loads()
	}
	if l := look(at(0, 100, 1000)); l.Node.CPU != nil || l.Instances[0].Network != nil || l.Instances[0].Memory != 3 {
		t.Errorf("first measure: %+v", l)
	}
	l := look(at(10, 105, 21000))
	if len(l.Instances) != 1 {
		t.Fatalf("instances = %+v", l.Instances)
	}
	i := l.Instances[0]
	if i.Name != "web" || *i.CPU != 0.5 || i.Network.In != 2000 || i.Disk != nil || i.CPULimit != 1 || i.MemoryLimit != 8 || i.Resident != 4 {
		t.Errorf("instance = %+v", i)
	}
	if l := look(at(20, 205, 0)); *l.Node.CPU != 2 || l.Node.Network != nil { // more than the cores; the card started again
		t.Errorf("node = %+v", l.Node)
	}
	if l := look(at(30, 1, 0)); l.Instances[0].CPU != nil {
		t.Errorf("after a restart: %+v", l.Instances[0])
	}

	h, err := n.InstanceHistory(t.Context(), "web", "", HistoryRequest{Period: "1h"})
	if err != nil {
		t.Fatal(err)
	}
	found := map[metrics.Metric]float64{}
	for _, s := range h.Series {
		for _, v := range s.Peak {
			if !math.IsNaN(v) {
				found[s.Metric] = v
			}
		}
	}
	if found[metrics.CPU] != 2 || found[metrics.Memory] != 3 || found[metrics.NetworkIn] != 2000 {
		t.Errorf("history = %v", found)
	}
}

func TestHistoryRequests(t *testing.T) {
	n := newNode(t)
	for _, period := range []Period{"1h", "24h", "30d", "1y", "all"} {
		if _, err := n.NodeHistory(t.Context(), HistoryRequest{Period: period}); err != nil {
			t.Errorf("%s: %v", period, err)
		}
	}
	if _, err := n.NodeHistory(t.Context(), HistoryRequest{Period: "2h"}); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("unknown period: %v", err)
	}
	if _, err := n.StorageHistory(t.Context(), "/", HistoryRequest{Period: "1h"}); err != nil {
		t.Error(err)
	}
	if _, err := n.StorageHistory(t.Context(), "/none", HistoryRequest{Period: "1h"}); instance.CodeOf(err) != instance.CodeNotFound {
		t.Errorf("unknown storage: %v", err)
	}
	if _, err := n.InstanceHistory(t.Context(), "none", "", HistoryRequest{Period: "1h"}); instance.CodeOf(err) != instance.CodeNotFound {
		t.Errorf("unknown instance: %v", err)
	}
}

func TestForecast(t *testing.T) {
	now := time.Now()
	const day = 24 * time.Hour
	history := func(days int, perDay float64) metrics.History {
		mean := make([]float64, days*12+1)
		for i := range mean {
			mean[i] = 1000 + perDay*float64(i)/12
		}
		if days > 1 {
			mean[5] = math.NaN()
		}
		return metrics.History{Step: 2 * time.Hour, Series: []metrics.Series{{Mean: mean}}}
	}
	for name, c := range map[string]struct {
		history metrics.History
		want    time.Duration // 0 when nothing should be foreseen
	}{
		"fills up":           {history(10, 100), 20 * day},
		"empties":            {history(10, -10), 0},
		"stable":             {history(10, 0), 0},
		"in years":           {history(10, 1), 0},
		"too early to tell":  {history(2, 100), 0},
		"without any point":  {metrics.History{Step: time.Hour, Series: []metrics.Series{{}}}, 0},
		"with a single hour": {metrics.History{Step: time.Hour, Series: []metrics.Series{{Mean: []float64{1}}}}, 0},
	} {
		got := fullAt(c.history, 2000, 4000, now)
		if c.want == 0 && !got.IsZero() || c.want > 0 && got.Sub(now.Add(c.want)).Abs() > time.Minute {
			t.Errorf("%s: full at %v", name, got)
		}
	}
}
