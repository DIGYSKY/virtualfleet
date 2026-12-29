package core

import (
	"context"
	"net"
	"strconv"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

// The proxy leads the published ports of the VMs, as Docker does for containers.
// portRoute gives them identifiers that no entrypoint has.
const portRoute = "port/"

func portRoutes(i Instance, address string) []traffic.Route {
	if i.Kind != instance.VM || i.record == nil || i.Parent != "" {
		return nil
	}
	out := make([]traffic.Route, 0, len(i.record.Spec.Ports))
	for _, p := range i.record.Spec.Ports {
		route := traffic.Route{
			ID:   portRoute + i.ID + "/" + net.JoinHostPort(p.HostIP, strconv.Itoa(int(p.Host))),
			Name: i.Name + ":" + strconv.Itoa(int(p.Container)), Protocol: traffic.TCP, Address: p.HostIP, Port: p.Host,
		}
		if address != "" {
			route.Backends = []traffic.Backend{{ID: i.ID, Address: net.JoinHostPort(address, strconv.Itoa(int(p.Container))), Weight: 1}}
		}
		out = append(out, route)
	}
	return out
}

// checkVMPorts makes sure that nothing else has the ports that a VM wants.
func (s *Service) checkVMPorts(ctx context.Context, v view, id string, ports []instance.Port) error {
	entrypoints, err := s.listeners(ctx)
	if err != nil {
		return err
	}
	var had []instance.Port
	for _, i := range v.instances {
		if i.ID == id && i.record != nil {
			had = i.record.Spec.Ports
		}
	}
	for n, p := range ports {
		for _, other := range ports[:n] {
			if other.Host == p.Host && overlap(other.HostIP, p.HostIP) {
				return invalid("the port %d of the node is given twice", p.Host)
			}
		}
		spec := store.EntrypointSpec{Protocol: traffic.TCP, Address: p.HostIP, Port: p.Host}
		if err := conflict(store.Entrypoint{Spec: spec}, entrypoints); err != nil {
			return err
		}
		if err := v.checkOtherVMs(id, spec); err != nil {
			return err
		}
		mine := false
		for _, h := range had { // the proxy already listens there
			mine = mine || h.Host == p.Host && h.HostIP == p.HostIP
		}
		if mine {
			continue
		}
		if err := s.checkPort(ctx, spec, v); err != nil {
			return err
		}
	}
	return nil
}

// checkOtherVMs compares a port with those that VMs publish. The proxy has them,
// so that it would call them free.
func (v view) checkOtherVMs(id string, spec store.EntrypointSpec) error {
	if spec.Protocol.Network() != "tcp" {
		return nil // VMs publish nothing else
	}
	for _, i := range v.instances {
		if i.Kind != instance.VM || i.record == nil || i.ID == id || i.Parent != "" {
			continue
		}
		for _, p := range i.record.Spec.Ports {
			if p.Host == spec.Port && overlap(p.HostIP, spec.Address) {
				err := instance.Errorf(instance.CodePortInUse, "port %d is already used by %s", spec.Port, i.Name)
				err.Details = map[string]string{"holder": i.Name, "port": strconv.Itoa(int(spec.Port))}
				return err
			}
		}
	}
	return nil
}

// overlap says whether two addresses of the node may receive the same
// connection. An empty one, or 0.0.0.0, means them all.
func overlap(a, b string) bool {
	all := func(address string) bool { return address == "" || address == "0.0.0.0" || address == "::" }
	return a == b || all(a) || all(b)
}
