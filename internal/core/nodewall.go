package core

import (
	"context"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/nodeguard"
	"github.com/DIGYSKY/virtualfleet/internal/nodewall"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// WallRole says what answers on a port that a change closes.
type WallRole string

// The roles, the worst to close first.
const (
	WallSSH        WallRole = "ssh"
	WallInterface  WallRole = "interface" // of VirtualFleet
	WallEntrypoint WallRole = "entrypoint"
	WallInstance   WallRole = "instance"
	WallProgram    WallRole = "program"
)

// WallClosure is a port that a change of the firewall closes, to all or to some.
type WallClosure struct {
	Protocol string
	Port     uint16
	Families []nodewall.Family
	Role     WallRole
	Name     string // of the entrypoint, of the instance or of the program
	Partly   bool   // only to some
}

// WallPlan is what a change of the firewall does to who comes now.
type WallPlan struct {
	Closes []WallClosure
	// Session says that whoever asks could not come back from where they are.
	Session bool
	// Outgoing says that the node no longer reaches the Internet by itself.
	Outgoing bool
}

// WallVisitor is who asks: from where, and through which port of the node. They are empty
// for the socket.
type WallVisitor struct {
	Address netip.Addr
	Port    uint16
}

func (s *Service) askWall(ctx context.Context, o nodewall.Order) (nodewall.State, error) {
	out, err := s.agent.NodeWall(ctx, o)
	if err != nil {
		return nodewall.State{}, err
	}
	if out.State == nil {
		return nodewall.State{}, instance.Errorf(instance.CodeUnavailable, "the service of the firewall said nothing")
	}
	return *out.State, nil
}

// NodeWall reads the firewall of the node.
func (s *Service) NodeWall(ctx context.Context) (nodewall.State, error) {
	return s.askWall(ctx, nodewall.Order{Op: nodewall.OpRead})
}

// TranslateNodeWall says what another program would apply of the firewall, and what it
// cannot.
func (s *Service) TranslateNodeWall(ctx context.Context, driver string) (nodewall.Config, []string, error) {
	state, err := s.NodeWall(ctx)
	if err != nil {
		return nodewall.Config{}, nil, err
	}
	out, lost, err := state.Translate(driver)
	if err != nil {
		return out, nil, invalid("%s", err)
	}
	return out, lost, nil
}

// NodeWallLog reads what the firewall of the node wrote in its journal.
func (s *Service) NodeWallLog(ctx context.Context) ([]nodewall.Refusal, error) {
	out, err := s.agent.NodeWall(ctx, nodewall.Order{Op: nodewall.OpLog})
	return out.Log, err
}

// draftWall refuses what cannot be applied.
func (s *Service) draftWall(ctx context.Context, c nodewall.Config, revision string) (nodewall.Config, nodewall.State, error) {
	next, err := c.Tidy()
	if err != nil {
		return next, nodewall.State{}, invalid("%s", err)
	}
	state, err := s.NodeWall(ctx)
	if err != nil {
		return next, state, err
	}
	i := slices.IndexFunc(state.Drivers, func(d nodewall.Driver) bool { return d.Name == next.Driver })
	switch {
	case state.Blocker != "":
		return next, state, invalid("%s holds the firewall of this node, and VirtualFleet does not know how to change it", state.Blocker)
	case i < 0 || !state.Drivers[i].Installed:
		name := next.Driver
		if i >= 0 {
			name = state.Drivers[i].Package
		}
		return next, state, invalid("%s is not installed on this node: install the package %s", next.Driver, name)
	case state.Trial.Active():
		return next, state, instance.Errorf(instance.CodeBusy, "another change of the firewall waits for an answer")
	case state.Revision != revision:
		return next, state, errWallChanged
	}
	return next, state, nil
}

var errWallChanged = instance.Errorf(instance.CodeOutdated, "the rules of the firewall changed in the meantime: read them again")

// PlanNodeWall says what a change of the firewall would close.
func (s *Service) PlanNodeWall(ctx context.Context, c nodewall.Config, revision string, v WallVisitor) (WallPlan, error) {
	next, state, err := s.draftWall(ctx, c, revision)
	if err != nil {
		return WallPlan{}, err
	}
	seen, err := s.Security(ctx)
	if err != nil {
		return WallPlan{}, err
	}
	return wallPlan(state.Config, next, seen.Ports, v), nil
}

// level is how open a firewall leaves something.
func level(v nodewall.Verdict) int {
	switch {
	case v.Partly:
		return 1
	case v.Passes:
		return 2
	}
	return 0
}

func wallPlan(before, after nodewall.Config, ports []ExposedPort, v WallVisitor) WallPlan {
	var out WallPlan
	worse := func(p nodewall.Packet) (bool, bool) {
		was, is := level(before.Decide(p)), level(after.Decide(p))
		return is < was, is == 1
	}
	for _, p := range ports {
		if p.Zone == nodeguard.Node && !p.Filtered {
			continue
		}
		closure := WallClosure{Protocol: p.Protocol, Port: p.Port.Port}
		for _, f := range []struct {
			family nodewall.Family
			v6     bool
			way    nodeguard.Way
		}{{nodewall.IPv4, false, p.In4}, {nodewall.IPv6, true, p.In6}} {
			if f.way == "" {
				continue
			}
			if closes, partly := worse(nodewall.Packet{Direction: nodewall.In, V6: f.v6, Protocol: p.Protocol, Port: p.Port.Port, Published: f.way == nodeguard.Sent}); closes {
				closure.Families = append(closure.Families, f.family)
				closure.Partly = closure.Partly || partly
			}
		}
		if len(closure.Families) == 0 {
			continue
		}
		closure.Role, closure.Name = wallRole(p)
		out.Closes = append(out.Closes, closure)
	}
	order := []WallRole{WallSSH, WallInterface, WallEntrypoint, WallInstance, WallProgram}
	slices.SortStableFunc(out.Closes, func(a, b WallClosure) int { return slices.Index(order, a.Role) - slices.Index(order, b.Role) })
	if a := v.Address; a.IsValid() && !a.IsLoopback() {
		out.Session, _ = worse(nodewall.Packet{Direction: nodewall.In, From: a, V6: a.Is6(), Protocol: "tcp", Port: v.Port})
	}
	for _, v6 := range []bool{false, true} {
		for _, p := range []nodewall.Packet{{Protocol: "tcp", Port: 443}, {Protocol: "udp", Port: 53}} {
			p.Direction, p.V6 = nodewall.Out, v6
			closes, _ := worse(p)
			out.Outgoing = out.Outgoing || closes
		}
	}
	return out
}

func wallRole(p ExposedPort) (WallRole, string) {
	switch {
	case p.Protocol == "tcp" && (p.Program == "sshd" || strings.HasPrefix(p.Unit, "ssh.") || strings.HasPrefix(p.Unit, "sshd.")):
		return WallSSH, ""
	case p.Interface:
		return WallInterface, ""
	case len(p.Entrypoints) > 0:
		return WallEntrypoint, strings.Join(p.Entrypoints, ", ")
	case p.Instance != "":
		return WallInstance, p.Instance
	}
	return WallProgram, p.Program
}

// ChangeNodeWall starts to apply a change of the firewall. Someone must then confirm.
func (s *Service) ChangeNodeWall(ctx context.Context, c nodewall.Config, revision string) (nodewall.State, error) {
	next, _, err := s.draftWall(ctx, c, revision)
	if err != nil {
		return nodewall.State{}, err
	}
	// The helper would go on without us, and the change may cut the client.
	out, err := s.askWall(context.WithoutCancel(ctx), nodewall.Order{Op: nodewall.OpApply, Config: &next, Revision: revision})
	if err == nil {
		time.AfterFunc(nodewall.Patience+15*time.Second, s.lookout.hurry) // to note how it went
	}
	return out, err
}

// SettleNodeWall ends a change of the firewall. To keep it, whoever asks comes through a
// connection that opened at a given time: an older one proves nothing, since the firewall
// does not stop what it let in before.
func (s *Service) SettleNodeWall(ctx context.Context, trial string, keep bool, opened time.Time) (nodewall.State, error) {
	state, err := s.NodeWall(ctx)
	if err != nil {
		return state, err
	}
	t := state.Trial
	if !t.Active() || t.ID != trial {
		return state, instance.Errorf(instance.CodeNotFound, "no change of the firewall waits for an answer: it was undone, or kept already")
	}
	order := nodewall.Order{Op: nodewall.OpUndo, Trial: trial}
	if keep {
		if t.Phase != nodewall.Waiting {
			return state, instance.Errorf(instance.CodeBusy, "the change of the firewall is not ready yet")
		}
		if !opened.After(t.Applied) {
			return state, ErrOldConnection
		}
		order.Op = nodewall.OpKeep
	}
	out, err := s.askWall(context.WithoutCancel(ctx), order)
	if err == nil {
		s.lookout.hurry()
	}
	return out, err
}

// ErrOldConnection refuses a confirmation that proves nothing.
var ErrOldConnection = instance.Errorf(instance.CodeOldConnection, "this connection was open before the change: it does not show that someone can still come in. Confirm through a new one")

// hurry makes the next look come now.
func (l *lookout) hurry() {
	l.lock.Lock()
	l.at = time.Time{} // what was seen is no longer true
	l.lock.Unlock()
	select {
	case l.early <- struct{}{}:
	default:
	}
}

// followWall puts back the rules that another program removed, and notes the changes that
// the node undid by itself.
func (s *Service) followWall(ctx context.Context) {
	out, err := s.agent.NodeWall(ctx, nodewall.Order{Op: nodewall.OpMend})
	if err != nil {
		if ctx.Err() == nil {
			s.lookout.log.Error("cannot check the rules of the firewall of the node", "error", err)
		}
		return
	}
	if out.State == nil {
		return // VirtualFleet does not manage it
	}
	t := out.State.Trial
	if t == nil || t.Active() || t.Cause == nodewall.Canceled && t.Phase != nodewall.Broken || t.Started.Equal(s.lookout.undone) {
		return
	}
	last, err := s.store.Audit(ctx, store.AuditFilter{Actions: []string{undoFirewall}, ActorKind: access.VirtualFleet, Limit: 1})
	if err != nil {
		return // the next time
	}
	if len(last.Items) == 0 || last.Items[0].At.Before(t.Started.Truncate(time.Millisecond)) { // else it was before a restart
		e := store.AuditEntry{At: time.Now(), Actor: access.Actor{Kind: access.VirtualFleet}, Action: undoFirewall, Result: store.AuditDone, Message: t.Reason}
		if t.Phase == nodewall.Broken {
			e.Result = store.AuditFailed
		}
		if err := s.store.Record(ctx, e); err != nil {
			s.lookout.log.Error("cannot write in the audit log", "error", err)
			return
		}
	}
	s.lookout.undone = t.Started
}

const undoFirewall = "undoFirewall" // as in the API
