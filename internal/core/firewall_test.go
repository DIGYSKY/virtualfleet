package core

import (
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/driver/drivertest"
	"github.com/DIGYSKY/virtualfleet/internal/firewall"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func vmRequest(name, network string, change func(*instance.Spec)) CreateRequest {
	spec := instance.Spec{Image: "debian-13", Disk: 10 << 30, Network: network}
	if change != nil {
		change(&spec)
	}
	return CreateRequest{Name: name, Kind: instance.VM, Spec: spec}
}

func reachable(n *node) {
	network := func(name string, onBridge bool, kind instance.NetworkKind, subnets ...string) instance.Network {
		return instance.Network{Engine: instance.Libvirt, Name: name, Kind: kind, OnBridge: onBridge, Subnets: subnets}
	}
	usual := network("nat", false, instance.NAT, "192.168.122.0/24")
	usual.Default = true
	n.vms.SetNetworks(usual, network("lan", true, instance.Bridge), network("card", false, instance.Bridge),
		network("routed", false, instance.NAT, "10.84.7.0/24", "2001:db8:7::/64"), network("private", false, instance.NAT, "10.84.8.0/24", "fd00:1::/64"))
}

func TestFirewallOfANewVM(t *testing.T) {
	n := newNode(t)
	reachable(n)
	for network, want := range map[string]bool{"": false, "lan": true, "card": false, "routed": true, "private": false} {
		req, err := n.checkCreate(t.Context(), vmRequest("vm", network, nil))
		if err != nil || req.Spec.Guarded() != want {
			t.Errorf("on %q: guarded = %t, want %t: %v", network, req.Spec.Guarded(), want, err)
		}
		if exposed := strings.Contains(strings.Join(req.warnings, " "), "no firewall protects vm"); exposed != (network == "card") {
			t.Errorf("on %q: warnings = %q", network, req.warnings)
		}
	}
	req, err := n.checkCreate(t.Context(), vmRequest("vm", "lan", func(s *instance.Spec) { s.Firewall = new(false) }))
	if err != nil || req.Spec.Guarded() || len(req.warnings) == 0 {
		t.Errorf("the choice of the user is lost: %+v %v", req, err)
	}
	req, err = n.checkCreate(t.Context(), vmRequest("vm", "", func(s *instance.Spec) { s.Open = []string{"22/tcp", "22", "53/udp"} }))
	if err != nil || !req.Spec.Guarded() || !slices.Equal(req.Spec.Open, []string{"22", "53/udp"}) {
		t.Errorf("open = %+v %v", req.Spec.Open, err)
	}
	on := func(s *instance.Spec) { s.Firewall = new(true) }
	_, err = n.checkCreate(t.Context(), vmRequest("vm", "card", on))
	n.refuses(instance.CodeInvalid, "does not see", err)
	_, err = n.checkCreate(t.Context(), vmRequest("vm", "", func(s *instance.Spec) { s.Open, s.Firewall = []string{"22"}, new(false) }))
	n.refuses(instance.CodeInvalid, "turn it on", err)
	_, err = n.checkCreate(t.Context(), vmRequest("vm", "", func(s *instance.Spec) { s.Open = []string{"ssh"} }))
	n.refuses(instance.CodeInvalid, "8000-8010", err)

	n.nft.Fail(firewall.ErrMissing)
	_, err = n.checkCreate(t.Context(), vmRequest("vm", "lan", nil))
	n.refuses(instance.CodeInvalid, "nftables", err)
	if _, err = n.checkCreate(t.Context(), vmRequest("vm", "", nil)); err != nil {
		t.Errorf("a VM that nobody reaches needs nft: %v", err)
	}
}

func TestFirewallFollowsTheVM(t *testing.T) {
	n := newNode(t)
	reachable(n)
	req := vmRequest("vm", "lan", func(s *instance.Spec) { s.Open = []string{"22"} })
	plan, err := n.PlanCreate(t.Context(), req)
	if err != nil || !slices.Contains(plan.Actions, "refuse what comes in to vm, except from the node and to the ports 22") {
		t.Errorf("plan = %+v %v", plan, err)
	}
	if op := n.wait(n.Create(t.Context(), req)); op.Status != store.Succeeded {
		t.Fatalf("create: %+v", op)
	}
	mac := drivertest.MAC(n.get("vm").ID)
	if table := n.nft.Table(); !strings.Contains(table, mac) || !strings.Contains(table, "tcp dport 22 accept") {
		t.Errorf("the VM started without protection: %s", table)
	}
	change := func(edited func(*instance.Spec)) {
		t.Helper()
		op, err := n.Change(t.Context(), ChangeRequest{Name: "vm", Edit: edit(edited)})
		if err != nil {
			t.Fatal(err)
		}
		if op = n.wait(op, nil); op.Status != store.Succeeded {
			t.Fatalf("change: %+v", op)
		}
	}
	change(func(s *instance.Spec) { s.Open = []string{"443"} })
	if table := n.nft.Table(); !strings.Contains(table, "tcp dport 443 accept") || strings.Contains(table, "dport 22 ") {
		t.Errorf("table = %s", table)
	}
	n.nft.Flush()
	n.router.wake()
	n.eventually("the protection comes back", func() bool { return strings.Contains(n.nft.Table(), mac) })
	change(func(s *instance.Spec) { s.Firewall, s.Open = nil, nil })
	n.eventually("the firewall lets go", func() bool { return n.nft.Table() == "" })
}

func TestVMDoesNotStartWithoutItsFirewall(t *testing.T) {
	n := newNode(t)
	reachable(n)
	n.wait(n.Create(t.Context(), vmRequest("vm", "lan", nil)))
	n.act(instance.Stop, "vm")
	n.nft.Fail(firewall.ErrMissing)
	n.router.wake()
	n.eventually("the problem is known", func() bool { return n.router.firewallProblem() != "" })
	other, err := n.facts(t.Context(), view{})
	if err != nil || other.unguarded == "" {
		t.Errorf("no alert: %+v %v", other, err)
	}
	op := n.wait(n.Act(t.Context(), ActionRequest{Name: "vm", Action: instance.Start}))
	if got := n.vms.Get("vm"); got.State != instance.Stopped || op.Status != store.Failed || !strings.Contains(op.Error, "nftables") {
		t.Errorf("it runs: %+v %+v", got, op)
	}
}

func TestAddressesInBothFamilies(t *testing.T) {
	n := newNode(t)
	reachable(n)
	check := func(kind instance.Kind, change func(*instance.Spec)) (instance.Spec, error) {
		req := vmRequest("vm", "lan", change)
		if kind == instance.Container {
			req = CreateRequest{Name: "web", Kind: kind, Spec: instance.Spec{Image: "nginx", Network: "labo"}}
			change(&req.Spec)
		}
		out, err := n.checkCreate(t.Context(), req)
		return out.Spec, err
	}
	s, err := check(instance.VM, func(s *instance.Spec) {
		s.IP, s.Gateway, s.IP6, s.Gateway6 = "192.168.3.9/24", "192.168.3.1", "2001:db8::9/64", "fe80::1"
	})
	if err != nil || s.IP == "" || s.IP6 == "" {
		t.Errorf("spec = %+v %v", s, err)
	}
	// An IPv6 address used to take the place of the IPv4 one.
	if s, err = check(instance.VM, func(s *instance.Spec) { s.IP, s.Gateway = "2001:db8::9/64", "2001:db8::1" }); err != nil || s.IP != "" || s.IP6 != "2001:db8::9/64" || s.Gateway6 != "2001:db8::1" {
		t.Errorf("spec = %+v %v", s, err)
	}
	_, err = check(instance.VM, func(s *instance.Spec) { s.IP6 = "192.168.3.9/24" })
	n.refuses(instance.CodeInvalid, "IPv4", err)
	_, err = check(instance.VM, func(s *instance.Spec) { s.IP6 = "2001:db8::9" })
	n.refuses(instance.CodeInvalid, "mask", err)
	_, err = check(instance.VM, func(s *instance.Spec) { s.IP6, s.Gateway6 = "2001:db8::9/64", "2001:db9::1" })
	n.refuses(instance.CodeInvalid, "gateway", err)
	if s, err = check(instance.Container, func(s *instance.Spec) { s.IP, s.IP6 = "10.84.1.9", "fd00::9" }); err != nil || s.IP == "" || s.IP6 == "" {
		t.Errorf("spec = %+v %v", s, err)
	}
	_, err = check(instance.Container, func(s *instance.Spec) { s.IP6 = "fd00::9/64" })
	n.refuses(instance.CodeInvalid, "IPv6 address", err)
	_, err = check(instance.Container, func(s *instance.Spec) { s.Firewall = new(true) })
	n.refuses(instance.CodeInvalid, "only applies to a VM", err)
}

func TestIPv6Networks(t *testing.T) {
	n := newNode(t)
	list, err := n.Networks(t.Context())
	if err != nil || !strings.HasPrefix(list.FreeRange6, "fd") || !strings.HasSuffix(list.FreeRange6, "::/64") {
		t.Fatalf("free range = %q %v", list.FreeRange6, err)
	}
	plan := func(kind instance.NetworkKind, six string) error {
		_, err := n.PlanNetwork(t.Context(), NetworkRequest{Name: "six", Kind: instance.VM, Spec: instance.NetworkSpec{Kind: kind, Range6: six, Interface: map[bool]string{true: "br0"}[kind == instance.Bridge]}})
		return err
	}
	made := n.network(NetworkRequest{Name: "first", Kind: instance.VM, Spec: instance.NetworkSpec{Kind: instance.NAT, Range6: "auto"}})
	if !slices.Contains(made.Subnets, list.FreeRange6) || made.Direct() {
		t.Errorf("network = %+v", made)
	}
	n.refuses(instance.CodeRangeInUse, `"first"`, plan(instance.NAT, list.FreeRange6))
	for six, words := range map[string]string{
		"10.0.0.0/24": "invalid IPv6 range", "fd00::1/64": "starts at fd00::/64", "fd00::/8": "between", "fd00::/120": "between",
		"fe80::/64": "neither", "2001:db8:1::/64": "already reaches", "2001:db8:1::/80": "already reaches",
	} {
		if err := plan(instance.NAT, six); err == nil || !strings.Contains(err.Error(), words) {
			t.Errorf("%s: %v, want %q", six, err, words)
		}
	}
	n.refuses(instance.CodeInvalid, "private range", plan(instance.Isolated, "2001:db8:2::/64"))
	n.refuses(instance.CodeInvalid, "leave the range out", plan(instance.Bridge, "auto"))
	if err := plan(instance.NAT, "2001:db8:2::/64"); err != nil {
		t.Error(err)
	}
	// The node must not lose its own way to the Internet.
	n.host.fragile6 = "enp3s0"
	n.refuses(instance.CodeInvalid, "accept_ra", plan(instance.NAT, "auto"))
	if err := plan(instance.NAT, ""); err != nil {
		t.Error(err)
	}
}
