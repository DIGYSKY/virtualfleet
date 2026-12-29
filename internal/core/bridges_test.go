package core

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/nodebridge"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// lan makes a network that is directly on the card of the node.
func (n *node) lan() Network {
	n.t.Helper()
	return n.network(NetworkRequest{Name: "lan", Kind: instance.VM, Spec: instance.NetworkSpec{Kind: instance.Bridge, Interface: "enp3s0"}})
}

func (n *node) interfaceOf(name string) (string, bool) {
	n.t.Helper()
	list, err := n.Networks(n.t.Context())
	if err != nil {
		n.t.Fatal(err)
	}
	i := slices.IndexFunc(list.Items, func(x Network) bool { return x.Name == name })
	return list.Items[i].Interface, list.Items[i].OnBridge
}

func TestLifeOfABridge(t *testing.T) {
	n := newNode(t)
	ctx := t.Context()
	n.lan()
	n.wait(n.Create(ctx, CreateRequest{Name: "web", Kind: instance.VM, Spec: instance.Spec{Image: "debian-13", Network: "lan"}}))
	_, err := n.PlanBridge(ctx, "")
	refused(t, err, instance.CodeInUse, "stop web first")
	_, err = n.CreateBridge(ctx, "enp3s0", false)
	refused(t, err, instance.CodeInUse, "stop web first")
	n.act(instance.Stop, "web")

	plan, err := n.PlanBridge(ctx, "")
	if err != nil || !strings.Contains(strings.Join(plan.Actions, "\n"), "the VMs of lan") {
		t.Fatalf("plan = %+v %v", plan, err)
	}
	list, err := n.CreateBridge(ctx, "enp3s0", false)
	if err != nil || len(list.Items) != 0 || list.Trial == nil || list.Trial.Phase != nodebridge.Waiting {
		t.Fatalf("bridges = %+v %v", list, err)
	}
	n.router.sync(ctx)
	if card, _ := n.interfaceOf("lan"); card != "enp3s0" {
		t.Errorf("a trial moved the network to %s", card)
	}
	if list, err = n.SettleBridge(ctx, "vfbr0", true); err != nil || len(list.Items) != 1 || list.Trial != nil {
		t.Fatalf("bridges = %+v %v", list, err)
	}
	n.eventually("the network follows", func() bool {
		card, on := n.interfaceOf("lan")
		return card == "vfbr0" && on
	})
	if known, err := n.state.Networks(ctx); err != nil || known[0].Spec.Interface != "vfbr0" || !known[0].Spec.OnBridge {
		t.Errorf("state = %+v %v", known, err)
	}
	n.act(instance.Start, "web")

	_, err = n.PlanRemoveBridge(ctx, "vfbr0")
	refused(t, err, instance.CodeInUse, "used by the networks lan")
	n.act(instance.Stop, "web")
	n.act(instance.Delete, "web")
	if err := n.DeleteNetwork(ctx, "lan", instance.VM); err != nil {
		t.Fatal(err)
	}
	if _, err := n.RemoveBridge(ctx, "vfbr0"); err != nil {
		t.Fatal(err)
	}
	if list, err = n.SettleBridge(ctx, "vfbr0", false); err != nil || len(list.Items) != 1 || list.Trial.Phase != nodebridge.Undone {
		t.Errorf("bridges = %+v %v", list, err)
	}
	_, err = n.SettleBridge(ctx, "vfbr0", true)
	refused(t, err, instance.CodeNotFound, "no change of the network waits")
}

func TestANetworkThatCannotFollowIsTriedAgain(t *testing.T) {
	n := newNode(t)
	n.lan()
	n.vms.Fail("move network", instance.Errorf(instance.CodeInternal, "no"))
	n.host.Set(nodebridge.State{Bridges: []nodebridge.Bridge{{Name: "vfbr0", Card: "enp3s0"}}})
	n.router.sync(t.Context())
	if card, _ := n.interfaceOf("lan"); card != "enp3s0" {
		t.Fatalf("network on %s", card)
	}
	n.vms.Fail("move network", nil)
	n.router.sync(t.Context())
	if card, on := n.interfaceOf("lan"); card != "vfbr0" || !on {
		t.Errorf("network on %s", card)
	}
}

func TestBridgesThatAreRefused(t *testing.T) {
	n := newNode(t)
	ctx := t.Context()
	for card, words := range map[string]string{"wlp2s0": "Wi-Fi", "br0": "already a bridge", "nope": "no network card"} {
		_, err := n.CreateBridge(ctx, card, false)
		refused(t, err, instance.CodeInvalid, words)
	}
	_, err := n.RemoveBridge(ctx, "br0") // someone else's
	refused(t, err, instance.CodeNotFound, "did not make")
	_, err = n.SettleBridge(ctx, "vfbr0", true)
	refused(t, err, instance.CodeNotFound, "no change")
	if orders := n.host.Orders(); len(orders) != 0 {
		t.Errorf("the helper was asked %+v", orders)
	}

	n.ctrs.SetNetworks(instance.Network{Engine: instance.Docker, Name: "direct", ID: "x", Kind: instance.Bridge, Interface: "enp3s0"})
	_, err = n.PlanBridge(ctx, "enp3s0")
	refused(t, err, instance.CodeInUse, "docker cannot move it")
	n.ctrs.SetNetworks()
	n.vms.SetNetworks(instance.Network{Engine: instance.Libvirt, Name: "theirs", ID: "y", Kind: instance.Bridge, Interface: "enp3s0"})
	_, err = n.PlanBridge(ctx, "enp3s0")
	refused(t, err, instance.CodeInUse, "did not make it")
	n.vms.SetNetworks()
	n.host.Fail(instance.Errorf(instance.CodeInvalid, "NetworkManager says no"))
	_, err = n.PlanBridge(ctx, "enp3s0")
	refused(t, err, instance.CodeInvalid, "says no")
}

func TestRulesThatNameTheCard(t *testing.T) {
	n := newNode(t)
	ctx := t.Context()
	n.nft.Others("table inet filter {\n\tiifname \"enp3s0\" tcp dport 5432 drop\n}\n")
	plan, err := n.PlanBridge(ctx, "enp3s0")
	if err != nil || len(plan.Warnings) != 1 || !strings.Contains(plan.Warnings[0], "dport 5432") {
		t.Errorf("plan = %+v %v", plan, err)
	}
	_, err = n.CreateBridge(ctx, "enp3s0", false)
	refused(t, err, instance.CodeInvalid, "firewall=ignore")
	if _, err := n.CreateBridge(ctx, "enp3s0", true); err != nil {
		t.Error(err)
	}
}

func TestWhatTheNodeUndoesByItselfIsInTheAuditLog(t *testing.T) {
	n := newNode(t)
	ctx := t.Context()
	undone := func(cause nodebridge.Cause, phase nodebridge.Phase, started time.Time) {
		n.host.Set(nodebridge.State{Trial: &nodebridge.Trial{Bridge: "vfbr0", Card: "enp3s0", Phase: phase, Cause: cause, Reason: "why", Started: started}})
		n.router.sync(ctx)
		n.router.sync(ctx)
	}
	count := func(want int) {
		t.Helper()
		page, err := n.state.Audit(ctx, store.AuditFilter{Actions: []string{"undoBridge"}, Limit: 10})
		if err != nil || len(page.Items) != want {
			t.Fatalf("audit = %+v %v, want %d", page.Items, err, want)
		}
	}
	at := time.Now().Add(-time.Minute)
	undone(nodebridge.Canceled, nodebridge.Undone, at) // whoever did it is there already
	count(0)
	undone(nodebridge.Expired, nodebridge.Undone, at)
	count(1)
	n.router.syncing.Lock()
	n.undoneAt = time.Time{} // a restart
	n.router.syncing.Unlock()
	n.router.sync(ctx)
	count(1)
	undone(nodebridge.Failed, nodebridge.Broken, time.Now().Add(time.Second)) // after the entry of the other one
	count(2)
}
