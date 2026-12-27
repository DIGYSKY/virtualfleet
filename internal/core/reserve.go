package core

import (
	"cmp"
	"context"
	"net/netip"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// currentAddress asks to reserve the address that a VM has.
const currentAddress = "current"

// checkReserved checks an address that the network of a VM must keep for it.
func checkReserved(s *instance.Spec) error {
	if s.ReservedIP == "" {
		return nil
	}
	if s.ReservedIP == currentAddress {
		return invalid("a new VM has no address yet: give the one to reserve, or reserve it once the VM runs")
	}
	ip, err := netip.ParseAddr(s.ReservedIP)
	if err != nil || !ip.Is4() {
		return invalid("invalid address %q: reserve an IPv4 address without its mask, such as 192.168.122.20", s.ReservedIP)
	}
	if s.IP != "" {
		return invalid("this VM has a fixed address, which its network does not give: there is nothing to reserve")
	}
	return nil
}

// settleReserved gives the address to reserve, when it is the one that the VM has. A
// reservation does not follow the VM to another network.
func (s *Service) settleReserved(ctx context.Context, target Instance, before instance.Spec, after *instance.Spec) error {
	if target.Kind != instance.VM || after.ReservedIP == "" {
		return nil
	}
	if after.ReservedIP == before.ReservedIP && vmNetwork(before) != vmNetwork(*after) {
		after.ReservedIP = ""
		return nil
	}
	if after.ReservedIP != currentAddress {
		return nil
	}
	if after.IP != "" {
		return checkReserved(&instance.Spec{IP: after.IP, ReservedIP: "192.0.2.1"})
	}
	if target.actual != instance.Running {
		return invalid("the VM %q does not run, so that it has no address: start it, or give the address to reserve", target.Name)
	}
	in, err := s.within(ctx, target.Parent)
	if err != nil {
		return err
	}
	details, err := s.agent.Describe(ctx, in, target.Kind, target.EngineID)
	if err != nil {
		return err
	}
	if len(details.Networks) > 0 {
		for text := range strings.SplitSeq(details.Networks[0].Address, ", ") {
			if ip, err := netip.ParseAddr(text); err == nil && ip.Is4() {
				after.ReservedIP = ip.String()
				return nil
			}
		}
	}
	return invalid("the address of the VM %q is not known yet: wait for the end of its start, or give the address to reserve", target.Name)
}

func vmNetwork(s instance.Spec) string { return cmp.Or(s.Network, "default") }

// checkAddress refuses an address that VirtualFleet gave to another VM of the network, which
// may be off.
func (v view) checkAddress(id, parent string, spec instance.Spec) error {
	if spec.ReservedIP == "" {
		return nil
	}
	for _, i := range v.instances {
		if i.record == nil || i.ID == id || i.Kind != instance.VM || i.Parent != parent || vmNetwork(i.record.Spec) != vmNetwork(spec) {
			continue
		}
		fixed, _, _ := strings.Cut(i.record.Spec.IP, "/")
		if spec.ReservedIP == fixed || spec.ReservedIP == i.record.Spec.ReservedIP {
			return invalid("%s is the address of %q: choose another one", spec.ReservedIP, i.Name)
		}
	}
	return nil
}

// keepReserved leaves its address to a VM that goes back in time: it is about the VM,
// not about what it holds.
func keepReserved(now instance.Spec, then *instance.Spec) {
	then.ReservedIP = ""
	if vmNetwork(now) == vmNetwork(*then) && then.IP == "" {
		then.ReservedIP = now.ReservedIP
	}
}
