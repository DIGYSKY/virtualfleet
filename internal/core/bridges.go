package core

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/nodebridge"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// NodeBridge is a bridge that VirtualFleet made on the node.
type NodeBridge struct {
	nodebridge.Bridge
	Networks []string // that use it
}

// BridgeList is the bridges of the node, and what goes on.
type BridgeList struct {
	Items []NodeBridge
	Trial *nodebridge.Trial
}

// Bridges lists the bridges that VirtualFleet made on the node.
func (s *Service) Bridges(ctx context.Context) (BridgeList, error) {
	state, err := s.agent.NodeBridges(ctx)
	if err != nil {
		return BridgeList{}, err
	}
	out := BridgeList{Trial: state.Trial}
	if len(state.Bridges) == 0 {
		return out, nil
	}
	networks, _ := s.agent.Networks(ctx)
	for _, b := range state.Bridges {
		item := NodeBridge{Bridge: b}
		for _, n := range networks {
			if n.Kind == instance.Bridge && n.Interface == b.Name {
				item.Networks = append(item.Networks, n.Name)
			}
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// draftBridge refuses what would break an instance. moved names the networks that go to
// the bridge with their VMs.
func (s *Service) draftBridge(ctx context.Context, card string) (name string, moved []string, err error) {
	links, err := s.agent.Links(ctx)
	if err != nil {
		return "", nil, err
	}
	able := slices.DeleteFunc(slices.Clone(links.Links), func(l instance.Link) bool { return l.Wireless || l.Bridge })
	if card == "" && len(able) == 1 {
		card = able[0].Name
	}
	switch {
	case card == "" && len(able) == 0:
		return "", nil, invalid("the node has no network card for a bridge: they are already in one, or are Wi-Fi cards")
	case card == "":
		return "", nil, invalid("name the network card of the node that leads to the local network")
	case slices.ContainsFunc(links.Links, func(l instance.Link) bool { return l.Name == card && l.Wireless }):
		return "", nil, invalid("%s is a Wi-Fi card: it only lets the node itself through", card)
	case slices.ContainsFunc(links.Links, func(l instance.Link) bool { return l.Name == card && l.Bridge }):
		return "", nil, invalid("%s is already a bridge", card)
	case !slices.ContainsFunc(able, func(l instance.Link) bool { return l.Name == card }):
		return "", nil, invalid("the node has no network card named %q", card)
	}
	list, err := s.Networks(ctx)
	if err != nil {
		return "", nil, err
	}
	for _, n := range list.Items {
		if n.Kind != instance.Bridge || n.Interface != card {
			continue
		}
		switch {
		case n.Engine == instance.Docker:
			return "", nil, inUse([]string{n.Name}, "the network %q of docker is directly on %s, and docker cannot move it: delete it, then create it again on the bridge", n.Name, card)
		case n.Ownership != Managed:
			return "", nil, inUse([]string{n.Name}, "the network %q is directly on %s, and VirtualFleet did not make it: its VMs would no longer start", n.Name, card)
		}
		moved = append(moved, n.Name)
	}
	running, err := s.runningOn(ctx, list.Items, moved)
	if err != nil {
		return "", nil, err
	}
	if len(running) > 0 {
		return "", nil, inUse(running, "stop %s first: a card cannot be in a bridge while a VM is directly on it", strings.Join(running, ", "))
	}
	return card, moved, nil
}

// runningOn names the VMs of these networks that run, or that may.
func (s *Service) runningOn(ctx context.Context, networks []Network, names []string) ([]string, error) {
	if len(names) == 0 {
		return nil, nil
	}
	v, err := s.look(ctx)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, n := range networks {
		if n.Engine != instance.Libvirt || !slices.Contains(names, n.Name) {
			continue
		}
		for _, m := range n.Members {
			stopped := slices.ContainsFunc(v.instances, func(i Instance) bool {
				return i.Kind == instance.VM && i.Parent == "" && i.Name == m.Name && i.actual == instance.Stopped
			})
			if !stopped && !slices.Contains(out, m.Name) {
				out = append(out, m.Name)
			}
		}
	}
	return out, nil
}

func untilKept() string {
	return fmt.Sprintf("undo everything after %d minutes, unless you confirm that the node still answers. Until then, starting the node again undoes it too", int(nodebridge.Patience.Minutes()))
}

// PlanBridge says what CreateBridge would do. The helper looks at the card too.
func (s *Service) PlanBridge(ctx context.Context, card string) (Plan, error) {
	card, moved, err := s.draftBridge(ctx, card)
	if err != nil {
		return Plan{}, err
	}
	answer, err := s.agent.ChangeBridge(ctx, nodebridge.Order{Op: nodebridge.OpCheck, Card: card})
	if err != nil {
		return Plan{}, err
	}
	out := Plan{Actions: []string{
		fmt.Sprintf("put %s in a new bridge, %s, which takes its addresses, with %s", card, answer.Bridge, answer.Manager),
		"cut the network of the node for a few seconds",
		untilKept(),
	}}
	if text := s.blindRules(ctx, card, answer.Bridge); text != "" {
		out.Warnings = append(out.Warnings, text)
	}
	if len(moved) > 0 {
		out.Actions = append(out.Actions, "once confirmed, move to the bridge the VMs of "+strings.Join(moved, ", ")+", which keep their MAC addresses")
	}
	return out, nil
}

// blindRules warns about the rules of a firewall that name an interface: once another one
// has the address of the node, they no longer see what comes in, and a service that they
// hid may open.
func (s *Service) blindRules(ctx context.Context, from, to string) string {
	rules, more, err := s.agent.Naming(ctx, from)
	switch {
	case err != nil:
		return fmt.Sprintf("VirtualFleet cannot read the firewall of the node (%s). Its rules that name %s will no longer see what comes in, which will come through %s: a service that they hide may open. Check them first", err, from, to)
	case len(rules) == 0:
		return ""
	}
	text := strings.Join(rules, "; ")
	if more > 0 {
		text += fmt.Sprintf("; and %d more", more)
	}
	return fmt.Sprintf("the firewall of the node has rules that name %s. They will no longer see what comes in, which will come through %s: a service that they hide may open. Write the same rules for %s first. %s", from, to, to, text)
}

// CreateBridge starts to put a card of the node in a bridge. Someone must then confirm.
// accepted says that whoever asks knows about the rules of the firewall.
func (s *Service) CreateBridge(ctx context.Context, card string, accepted bool) (BridgeList, error) {
	s.resourceLock.Lock() // no network may appear on the card meanwhile
	defer s.resourceLock.Unlock()
	card, _, err := s.draftBridge(ctx, card)
	if err != nil {
		return BridgeList{}, err
	}
	if text := s.blindRules(ctx, card, "the bridge"); text != "" && !accepted {
		return BridgeList{}, invalid("%s. To go on as it is, accept it: \"firewall=ignore\" with vfctl, accept_firewall in the API", text)
	}
	return s.orderBridge(ctx, nodebridge.Order{Op: nodebridge.OpCreate, Card: card})
}

func (s *Service) orderBridge(ctx context.Context, o nodebridge.Order) (BridgeList, error) {
	// The helper would go on without us, and the change may cut the client.
	ctx = context.WithoutCancel(ctx)
	if _, err := s.agent.ChangeBridge(ctx, o); err != nil {
		return BridgeList{}, err
	}
	s.publish(NetworkEvent, "changed")
	return s.Bridges(ctx)
}

func (s *Service) draftRemoval(ctx context.Context, name string) (NodeBridge, error) {
	list, err := s.Bridges(ctx)
	if err != nil {
		return NodeBridge{}, err
	}
	i := slices.IndexFunc(list.Items, func(b NodeBridge) bool { return b.Name == name })
	if i < 0 {
		return NodeBridge{}, instance.Errorf(instance.CodeNotFound, "VirtualFleet did not make a bridge named %q", name)
	}
	b := list.Items[i]
	if len(b.Networks) > 0 {
		return b, inUse(b.Networks, "the bridge %q is used by the networks %s: delete them first", name, strings.Join(b.Networks, ", "))
	}
	return b, nil
}

// PlanRemoveBridge says what RemoveBridge would do.
func (s *Service) PlanRemoveBridge(ctx context.Context, name string) (Plan, error) {
	b, err := s.draftRemoval(ctx, name)
	if err != nil {
		return Plan{}, err
	}
	out := Plan{Actions: []string{
		fmt.Sprintf("delete the bridge %s and give its addresses back to %s", b.Name, b.Card),
		"cut the network of the node for a few seconds",
		untilKept(),
	}}
	if text := s.blindRules(ctx, b.Name, b.Card); text != "" {
		out.Warnings = append(out.Warnings, text)
	}
	return out, nil
}

// RemoveBridge starts to give its addresses back to a card. Someone must then confirm.
func (s *Service) RemoveBridge(ctx context.Context, name string) (BridgeList, error) {
	s.resourceLock.Lock()
	defer s.resourceLock.Unlock()
	if _, err := s.draftRemoval(ctx, name); err != nil {
		return BridgeList{}, err
	}
	return s.orderBridge(ctx, nodebridge.Order{Op: nodebridge.OpRemove, Bridge: name})
}

// SettleBridge ends a change of the network: whoever asks proves that the node answers.
func (s *Service) SettleBridge(ctx context.Context, name string, keep bool) (BridgeList, error) {
	order := nodebridge.Order{Op: nodebridge.OpUndo, Bridge: name}
	if keep {
		order.Op = nodebridge.OpKeep
	}
	state, err := s.agent.NodeBridges(ctx)
	if err != nil {
		return BridgeList{}, err
	}
	if !state.Trial.Active() || state.Trial.Bridge != name {
		return BridgeList{}, instance.Errorf(instance.CodeNotFound, "no change of the network waits for an answer: it was undone, or kept already")
	}
	out, err := s.orderBridge(ctx, order)
	if err == nil && keep {
		s.router.wake() // the networks follow
	}
	return out, err
}

// followBridges moves to a bridge the networks that were on its card. It happens again
// until it works: a card in a bridge no longer takes VMs.
func (s *Service) followBridges(ctx context.Context, v view) {
	state, err := s.agent.NodeBridges(ctx)
	if err != nil {
		return
	}
	names := make([]string, len(state.Bridges))
	for i, b := range state.Bridges {
		names[i] = b.Name
	}
	s.recordUndone(ctx, state.Trial)
	if err := s.agent.Pass(ctx, names); err != nil && ctx.Err() == nil {
		s.monitor.log.Error("cannot open the bridges", "error", err)
	}
	if len(names) == 0 || state.Trial.Active() || v.failures[instance.Libvirt] != "" {
		return
	}
	s.resourceLock.Lock()
	defer s.resourceLock.Unlock()
	known, err := s.store.Networks(ctx)
	if err != nil {
		return
	}
	for _, n := range known {
		i := slices.IndexFunc(state.Bridges, func(b nodebridge.Bridge) bool { return b.Card == n.Spec.Interface })
		if i < 0 || n.Kind != instance.VM || n.Spec.Kind != instance.Bridge || n.Spec.OnBridge {
			continue
		}
		if err := s.moveNetwork(ctx, n, state.Bridges[i].Name); err != nil && ctx.Err() == nil {
			s.monitor.log.Error("cannot move a network to the bridge", "network", n.Name, "bridge", state.Bridges[i].Name, "error", err)
		}
	}
}

// recordUndone writes in the audit log a change of the network that the node undid by
// itself. The one that someone cancels is there already.
func (s *Service) recordUndone(ctx context.Context, t *nodebridge.Trial) {
	if t == nil || t.Active() || t.Cause == nodebridge.Canceled && t.Phase != nodebridge.Broken || t.Started.Equal(s.undoneAt) {
		return
	}
	last, err := s.store.Audit(ctx, store.AuditFilter{Actions: []string{undoBridge}, ActorKind: access.VirtualFleet, Limit: 1})
	if err != nil {
		return // the next time
	}
	if len(last.Items) == 0 || last.Items[0].At.Before(t.Started.Truncate(time.Millisecond)) { // else it was before a restart
		e := store.AuditEntry{At: time.Now(), Actor: access.Actor{Kind: access.VirtualFleet}, Action: undoBridge, Target: t.Bridge, Result: store.AuditDone, Message: t.Reason}
		if t.Phase == nodebridge.Broken {
			e.Result = store.AuditFailed
		}
		if err := s.store.Record(ctx, e); err != nil {
			s.monitor.log.Error("cannot write in the audit log", "error", err)
			return
		}
	}
	s.undoneAt = t.Started
}

const undoBridge = "undoBridge" // as in the API

func (s *Service) moveNetwork(ctx context.Context, n store.Network, bridge string) error {
	target, err := s.store.ManagedNetwork(ctx, n.ID)
	if err != nil {
		return err
	}
	n.Spec.Interface, n.Spec.OnBridge = bridge, true
	if err := s.agent.MoveNetwork(ctx, target, n.Spec); err != nil {
		return err
	}
	if err := s.store.PutNetwork(ctx, n); err != nil {
		return err
	}
	s.publish(NetworkEvent, "changed")
	return nil
}
