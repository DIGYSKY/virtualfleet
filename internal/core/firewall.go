package core

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/firewall"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// protect gives the node the VMs to protect.
func (r *router) protect(ctx context.Context, v view) {
	var guards []firewall.Guard
	for _, i := range v.instances {
		if i.Kind == instance.VM && i.record != nil && i.Parent == "" && i.record.Spec.Guarded() {
			guards = append(guards, firewall.Guard{ID: i.ID, MACs: i.MACs, Open: i.record.Spec.Open, Unsure: i.actual == instance.Unknown})
		}
	}
	problem := ""
	if err := r.service.agent.Protect(ctx, guards); err != nil {
		if ctx.Err() != nil {
			return
		}
		problem = err.Error()
	}
	r.mu.Lock()
	before := r.unguarded
	r.unguarded = problem
	r.mu.Unlock()
	if problem != before && problem != "" {
		r.log.Error("the firewall does not protect the VMs", "error", problem)
	}
}

func (r *router) firewallProblem() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.unguarded
}

// around says how a VM can be reached: direct names its networks where nothing
// stands before it, and blind those that the firewall does not see.
func (s *Service) around(ctx context.Context, spec instance.Spec) (direct, blind []string) {
	networks, _ := s.agent.Networks(ctx)
	for _, n := range networks {
		if n.Engine != instance.Libvirt || !onNetwork(spec, n) || !n.Direct() {
			continue
		}
		direct = append(direct, n.Name)
		if n.Kind == instance.Bridge && !n.OnBridge {
			blind = append(blind, n.Name)
		}
	}
	return direct, blind
}

// fillFirewall turns the firewall on for a new VM that anyone may reach, unless
// someone chose.
func (s *Service) fillFirewall(ctx context.Context, parentID string, spec *instance.Spec) {
	if spec.Firewall != nil || parentID != "" {
		return
	}
	if direct, blind := s.around(ctx, *spec); len(direct) > 0 && len(blind) == 0 {
		spec.Firewall = new(true)
	}
}

// checkFirewall refuses a protection that would not work.
func (s *Service) checkFirewall(ctx context.Context, parentID string, spec instance.Spec) error {
	if !spec.Guarded() {
		return nil
	}
	if parentID != "" {
		return invalid("the firewall only protects the VMs of the node, not one inside another")
	}
	if _, blind := s.around(ctx, spec); len(blind) > 0 {
		return invalid("the firewall does not see what goes through the network %q, which is directly on a network card: use a bridge of the node, or turn the firewall off", blind[0])
	}
	if err := s.agent.CheckFirewall(ctx); err != nil {
		return instance.Errorf(instance.CodeOf(err), "%s. Without it, turn the firewall off", err)
	}
	return nil
}

// exposure warns about a VM that anyone may reach.
func (s *Service) exposure(ctx context.Context, name string, spec instance.Spec) []string {
	direct, _ := s.around(ctx, spec)
	if len(direct) == 0 || spec.Guarded() {
		return nil
	}
	return []string{fmt.Sprintf(
		"no firewall protects %s on the network %s: the local network reaches every port of it, and the Internet too in IPv6 unless the router refuses", name, strings.Join(direct, ", "),
	)}
}

func describeGuard(name string, spec instance.Spec) string {
	out := fmt.Sprintf("refuse what comes in to %s, except from the node", name)
	if len(spec.Open) > 0 {
		out += " and to the ports " + strings.Join(slices.Clone(spec.Open), ", ")
	}
	return out
}
