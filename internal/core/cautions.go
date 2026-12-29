package core

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
	"github.com/DIGYSKY/virtualfleet/internal/units"
)

// samePort says whether two published ports cannot both be open.
func samePort(a, b instance.Port) bool {
	return a.Host != 0 && a.Host == b.Host && a.Protocol == b.Protocol && overlap(a.HostIP, b.HostIP)
}

// checkContainerPorts makes sure that nothing else has the ports that a
// container wants: Docker only says it once the image is there. The container,
// whose id is empty before its creation, runs in the parent, or on the node.
// Those that a stopped container also wants are only worth a warning.
func (s *Service) checkContainerPorts(ctx context.Context, v view, id, parent string, had, ports []instance.Port) ([]string, error) {
	var warnings []string
	entrypoints, err := s.listeners(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range ports {
		if p.Host == 0 {
			continue
		}
		same := func(o instance.Port) bool { return samePort(p, o) }
		for _, i := range v.instances {
			if i.Kind != instance.Container || i.Parent != parent || id != "" && i.ID == id {
				continue
			}
			wants := i.record != nil && slices.ContainsFunc(i.record.Spec.Ports, same)
			switch {
			case slices.ContainsFunc(i.Ports, same), wants && i.wants(instance.Running):
				return nil, portTaken(p.Host, i.Name)
			case wants:
				warnings = append(warnings, fmt.Sprintf("%s also publishes the port %d: it will not start while this one runs", i.Name, p.Host))
			}
		}
		if parent != "" {
			continue // the rest is about the ports of the node
		}
		protocol := traffic.TCP
		if p.Protocol == "udp" {
			protocol = traffic.UDP
		}
		spec := store.EntrypointSpec{Protocol: protocol, Address: p.HostIP, Port: p.Host}
		if err := conflict(store.Entrypoint{Spec: spec}, entrypoints); err != nil {
			return nil, err
		}
		if i := slices.IndexFunc(entrypoints, func(e store.Entrypoint) bool {
			return e.Spec.Redirect && protocol == traffic.TCP && p.Host == s.router.webPort && overlap(p.HostIP, e.Spec.Address)
		}); i >= 0 && s.agent.PortUse(ctx, "tcp", entrypoints[i].Spec.Address, p.Host, false).Free { // else it does not have it
			name := entrypoints[i].Name
			err := instance.Errorf(instance.CodePortInUse, "port %d redirects to the entrypoint %q: use another port, or \"vfctl set %s redirect=off\"", p.Host, name, name)
			err.Details = map[string]string{"holder": name, "port": strconv.Itoa(int(p.Host))}
			return nil, err
		}
		if err := v.checkOtherVMs(id, spec); err != nil {
			return nil, err
		}
		if slices.ContainsFunc(had, func(o instance.Port) bool { return o.Host == p.Host && o.Protocol == p.Protocol }) {
			continue // it has it itself
		}
		// Without a name, it may be the address that is wrong: Docker tells it better.
		if use := s.agent.PortUse(ctx, protocol.Network(), p.HostIP, p.Host, true); !use.Free && !use.Denied && use.Holder != "" {
			return nil, portTaken(p.Host, use.Holder)
		}
	}
	return warnings, nil
}

func portTaken(port uint16, holder string) error {
	err := instance.Errorf(instance.CodePortInUse, "port %d is already used by %s", port, holder)
	err.Details = map[string]string{"holder": holder, "port": strconv.Itoa(int(port))}
	return err
}

// memoryWarning says when an instance may use more memory than there is. It is
// not refused: few use all that they may.
func (s *Service) memoryWarning(v view, name, parentID string, had, wants int64) []string {
	if wants <= had {
		return nil
	}
	s.monitor.mu.Lock()
	loads := s.monitor.latest
	s.monitor.mu.Unlock()
	where, total, used := "the node", int64(0), int64(0)
	if parentID == "" {
		if loads.Node == nil {
			return nil
		}
		total, used = loads.Node.MemoryTotal, loads.Node.Memory
	} else {
		p := slices.IndexFunc(v.instances, func(i Instance) bool { return i.ID == parentID })
		if p < 0 {
			return nil
		}
		where, total = v.instances[p].Name, v.instances[p].Memory
		for _, l := range loads.Instances {
			if l.Name == where && l.Kind == v.instances[p].Kind {
				used = l.Memory
			}
		}
	}
	switch free := max(total-used, 0); {
	case total <= 0:
		return nil
	case wants > total:
		return []string{fmt.Sprintf("%s may use %s of memory, but %s only has %s", name, units.FormatSize(wants), where, units.FormatSize(total))}
	case wants-had > free:
		return []string{fmt.Sprintf("%s may use %s of memory, but only %s is left on %s", name, units.FormatSize(wants), units.FormatSize(free), where)}
	}
	return nil
}
