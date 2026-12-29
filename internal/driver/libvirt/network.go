package libvirt

import (
	"context"
	"encoding/binary"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"sync"

	golibvirt "github.com/digitalocean/go-libvirt"
	"libvirt.org/go/libvirtxml"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// Networks implements driver.Driver.
func (d *Driver) Networks(ctx context.Context) ([]instance.Network, error) {
	out, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) ([]instance.Network, error) {
		list, _, err := l.ConnectListAllNetworks(1, 0)
		if err != nil {
			return nil, fmt.Errorf("list networks: %w", err)
		}
		out := make([]instance.Network, 0, len(list))
		for _, n := range list {
			text, err := l.NetworkGetXMLDesc(n, 0)
			if err != nil {
				continue // deleted since the listing
			}
			var parsed libvirtxml.Network
			if err := parsed.Unmarshal(text); err != nil {
				return nil, fmt.Errorf("parse network %s: %w", n.Name, err)
			}
			out = append(out, observeNetwork(parsed))
		}
		return out, nil
	})
	if err != nil {
		return nil, translate(err)
	}
	domains, err := call(ctx, d.conn, plugged)
	if err != nil {
		return nil, translate(err)
	}
	var wg sync.WaitGroup // a VM whose agent hangs must not delay the others
	members := make([][]instance.Member, len(domains))
	for n, domain := range domains {
		members[n] = make([]instance.Member, len(domain.cards))
		wg.Go(func() {
			var leases map[string][]string
			if domain.running {
				leases, _ = d.addresses(ctx, domain.uuid) // else, unknown
			}
			for c, card := range domain.cards {
				members[n][c] = instance.Member{Kind: instance.VM, Name: domain.name}
				if card.mac == "" || !domain.running {
					continue
				}
				if known := leases[card.mac]; len(known) > 0 {
					members[n][c].Address = strings.Join(known, ", ")
				} else {
					members[n][c].Address = complete(nil, d.told(ctx, domain.uuid, card.mac))
				}
			}
		})
	}
	wg.Wait()
	for n, domain := range domains {
		for c, card := range domain.cards {
			if i := slices.IndexFunc(out, func(n instance.Network) bool { return n.Name == card.network }); i >= 0 {
				out[i].Members = append(out[i].Members, members[n][c])
			}
		}
	}
	return out, nil
}

// connected is a VM with its cards that are on a network.
type connected struct {
	name, uuid string
	running    bool
	cards      []plug
}

type plug struct{ network, mac string }

// plugged lists what the VMs are connected to, now or at their next start.
func plugged(l *golibvirt.Libvirt) ([]connected, error) {
	refs, _, err := l.ConnectListAllDomains(1, 0)
	if err != nil {
		return nil, fmt.Errorf("list domains: %w", err)
	}
	var out []connected
	for _, ref := range refs {
		domain, err := describe(l, ref)
		if golibvirt.IsNotFound(err) {
			continue // deleted since the listing
		}
		if err != nil {
			return nil, err
		}
		next, err := persistent(l, ref)
		if err != nil {
			next = domain.XML
		}
		vm := connected{name: ref.Name, uuid: domain.UUID, running: domain.State == golibvirt.DomainRunning}
		for _, xml := range []*libvirtxml.Domain{domain.XML, next} {
			if xml.Devices == nil {
				continue
			}
			for _, i := range xml.Devices.Interfaces {
				card := plug{network: cardNetwork(i)}
				if i.MAC != nil {
					card.mac = i.MAC.Address
				}
				if card.network != "" && !slices.Contains(vm.cards, card) {
					vm.cards = append(vm.cards, card)
				}
			}
		}
		out = append(out, vm)
	}
	return out, nil
}

// cardNetwork names the network that a card is on, or "".
func cardNetwork(card libvirtxml.DomainInterface) string {
	if card.Source == nil || card.Source.Network == nil {
		return ""
	}
	return card.Source.Network.Network
}

func observeNetwork(n libvirtxml.Network) instance.Network {
	out := instance.Network{
		Engine: instance.Libvirt, Name: n.Name, ID: n.UUID, Driver: "isolated", Kind: instance.Isolated, Default: n.Name == defaultNetwork,
	}
	if n.Forward != nil {
		out.Driver, out.Kind = n.Forward.Mode, ""
		switch n.Forward.Mode {
		case "", "nat": // what libvirt does when the mode is missing
			out.Kind = instance.NAT
		case "bridge":
			out.Kind = instance.Bridge
			if n.Bridge != nil {
				out.Interface, out.OnBridge = n.Bridge.Name, true
			} else if len(n.Forward.Interfaces) > 0 {
				out.Interface = n.Forward.Interfaces[0].Dev
			}
		}
	}
	for _, ip := range n.IPs {
		if subnet, ok := subnetOf(ip); ok {
			out.Subnets = append(out.Subnets, subnet)
		}
	}
	return out
}

// networkXML describes a new network. Its UUID is the ID that the state knows:
// it is the marker of VirtualFleet.
func networkXML(m instance.Managed, spec instance.NetworkSpec) (string, error) {
	n := libvirtxml.Network{Name: m.Name(), UUID: m.ID()}
	if spec.Kind == instance.Bridge {
		n.Forward = &libvirtxml.NetworkForward{Mode: "bridge"}
		if spec.OnBridge {
			n.Bridge = &libvirtxml.NetworkBridge{Name: spec.Interface}
		} else {
			n.Forward.Interfaces = []libvirtxml.NetworkForwardInterface{{Dev: spec.Interface}}
			// Else the card only lets in the IPv6 address that comes from its MAC, not a
			// fixed or a random one: nobody finds the VM (ADR-0034).
			n.TrustGuestRxFilters = yes
		}
		return n.Marshal()
	}
	if spec.Kind == instance.NAT {
		n.Forward = &libvirtxml.NetworkForward{Mode: "nat"}
		if spec.Range6 != "" && !instance.PublicRange(spec.Range6) { // else, libvirt routes it
			n.Forward.NAT = &libvirtxml.NetworkForwardNAT{IPv6: yes}
		}
	}
	prefix, err := netip.ParsePrefix(spec.Range)
	if err != nil || !prefix.Addr().Is4() || prefix.Bits() > 29 {
		return "", instance.Errorf(instance.CodeInvalid, "invalid range %q", spec.Range)
	}
	first, last := hosts(prefix)
	n.Domain = &libvirtxml.NetworkDomain{Name: m.Name(), LocalOnly: yes} // the VMs find each other by name
	n.IPs = []libvirtxml.NetworkIP{{
		Address: first.String(), Family: "ipv4", Prefix: uint(prefix.Bits()), //nolint:gosec // 8 to 29
		DHCP: &libvirtxml.NetworkDHCP{Ranges: []libvirtxml.NetworkDHCPRange{{Start: first.Next().String(), End: last.String()}}},
	}}
	if spec.Range6 == "" {
		return n.Marshal()
	}
	six, err := netip.ParsePrefix(spec.Range6)
	if err != nil || !six.Addr().Is6() || six.Bits() > 112 {
		return "", instance.Errorf(instance.CodeInvalid, "invalid range %q", spec.Range6)
	}
	n.IPs = append(n.IPs, libvirtxml.NetworkIP{
		Address: at6(six, 1).String(), Family: "ipv6", Prefix: uint(six.Bits()), //nolint:gosec // 64 to 112
		DHCP: &libvirtxml.NetworkDHCP{Ranges: []libvirtxml.NetworkDHCPRange{{Start: at6(six, 0x1000).String(), End: at6(six, 0xffff).String()}}},
	})
	return n.Marshal()
}

// at6 gives an address of a range. Those before ::1000 are for the node and for
// the fixed addresses.
func at6(p netip.Prefix, offset uint16) netip.Addr {
	out := p.Masked().Addr().As16()
	binary.BigEndian.PutUint16(out[14:], offset)
	return netip.AddrFrom16(out)
}

// hosts returns the first address of a range, which goes to the node, and the
// last that a VM gets by itself: the last quarter is for the fixed addresses.
func hosts(p netip.Prefix) (first, last netip.Addr) {
	base := p.Masked().Addr().As4()
	start, size := binary.BigEndian.Uint32(base[:]), uint32(1)<<(32-p.Bits())
	at := func(offset uint32) netip.Addr {
		var out [4]byte
		binary.BigEndian.PutUint32(out[:], start+offset)
		return netip.AddrFrom4(out)
	}
	return at(1), at(size/4*3 - 1)
}

// AddNetwork implements driver.Driver.
func (d *Driver) AddNetwork(ctx context.Context, m instance.Managed, spec instance.NetworkSpec) error {
	if err := m.Check(); err != nil {
		return err
	}
	text, err := networkXML(m, spec)
	if err != nil {
		return err
	}
	_, err = call(ctx, d.conn, func(l *golibvirt.Libvirt) (struct{}, error) {
		if _, err := l.NetworkLookupByName(m.Name()); err == nil {
			return struct{}{}, instance.Errorf(instance.CodeInvalid, "libvirt already has a network named %q", m.Name())
		} else if !hasCode(err, golibvirt.ErrNoNetwork) {
			return struct{}{}, fmt.Errorf("look up network: %w", err)
		}
		n, err := l.NetworkDefineXML(text)
		if err != nil {
			return struct{}{}, fmt.Errorf("define network: %w", err)
		}
		err = l.NetworkCreate(n)
		if err == nil {
			err = l.NetworkSetAutostart(n, 1)
		}
		if err != nil {
			_ = l.NetworkDestroy(n)
			_ = l.NetworkUndefine(n)
			return struct{}{}, instance.Errorf(instance.CodeInvalid, "libvirt cannot start this network: %s", err)
		}
		return struct{}{}, nil
	})
	return translate(err)
}

// MoveNetwork implements driver.Driver. The cards of the VMs keep the name of their
// network, and their MAC address: nothing changes in them.
func (d *Driver) MoveNetwork(ctx context.Context, m instance.Managed, spec instance.NetworkSpec) error {
	if err := m.Check(); err != nil {
		return err
	}
	uuid, err := parseUUID(m.ID())
	if err != nil {
		return err
	}
	text, err := networkXML(m, spec)
	if err != nil {
		return err
	}
	_, err = call(ctx, d.conn, func(l *golibvirt.Libvirt) (struct{}, error) {
		if _, err := l.NetworkLookupByUUID(uuid); err != nil {
			return struct{}{}, fmt.Errorf("look up network: %w", err)
		}
		n, err := l.NetworkDefineXML(text) // the one with the same name and UUID
		if err != nil {
			return struct{}{}, fmt.Errorf("define network: %w", err)
		}
		if active, err := l.NetworkIsActive(n); err != nil {
			return struct{}{}, fmt.Errorf("read network: %w", err)
		} else if active != 0 { // it only reads its new settings when it starts
			if err := l.NetworkDestroy(n); err != nil {
				return struct{}{}, fmt.Errorf("stop network: %w", err)
			}
		}
		if err := l.NetworkCreate(n); err != nil {
			return struct{}{}, fmt.Errorf("start network: %w", err)
		}
		return struct{}{}, nil
	})
	return translate(err)
}

// DeleteNetwork implements driver.Driver.
func (d *Driver) DeleteNetwork(ctx context.Context, m instance.Managed) error {
	if err := m.Check(); err != nil {
		return err
	}
	uuid, err := parseUUID(m.ID())
	if err != nil {
		return err
	}
	_, err = call(ctx, d.conn, func(l *golibvirt.Libvirt) (struct{}, error) {
		n, err := l.NetworkLookupByUUID(uuid)
		if hasCode(err, golibvirt.ErrNoNetwork) {
			return struct{}{}, nil // already done
		}
		if err != nil {
			return struct{}{}, fmt.Errorf("look up network: %w", err)
		}
		domains, err := plugged(l)
		if err != nil {
			return struct{}{}, err
		}
		for _, vm := range domains {
			if slices.ContainsFunc(vm.cards, func(c plug) bool { return c.network == n.Name }) {
				return struct{}{}, instance.Errorf(instance.CodeInvalid, "the VM %q is on the network %q", vm.name, n.Name)
			}
		}
		if active, err := l.NetworkIsActive(n); err != nil {
			return struct{}{}, fmt.Errorf("read network: %w", err)
		} else if active != 0 {
			if err := l.NetworkDestroy(n); err != nil {
				return struct{}{}, fmt.Errorf("stop network: %w", err)
			}
		}
		if err := l.NetworkUndefine(n); err != nil && !hasCode(err, golibvirt.ErrNoNetwork) {
			return struct{}{}, fmt.Errorf("delete network: %w", err)
		}
		return struct{}{}, nil
	})
	return translate(err)
}
