package libvirt

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	golibvirt "github.com/digitalocean/go-libvirt"
	"libvirt.org/go/libvirtxml"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// reservation is the address that the DHCP of a network keeps for the main card of
// a VM. The VM itself knows nothing of it.
type reservation struct{ network, mac, ip string }

// reservationOf reads what VirtualFleet reserved for a VM. Its marker holds the address,
// so that what someone else reserved is never taken for ours.
func reservationOf(domain *libvirtxml.Domain) reservation {
	md := readMarker(domain)
	if md == nil || md.Reserved == "" || domain.Devices == nil || len(domain.Devices.Interfaces) == 0 {
		return reservation{}
	}
	card := domain.Devices.Interfaces[0]
	if card.MAC == nil || cardNetwork(card) == "" {
		return reservation{}
	}
	return reservation{network: cardNetwork(card), mac: card.MAC.Address, ip: md.Reserved}
}

// redefine records a new definition of a VM, and moves the address that its network
// keeps for it.
func redefine(l *golibvirt.Libvirt, before, after *libvirtxml.Domain) error {
	was, is := reservationOf(before), reservationOf(after)
	if err := reserve(l, was, is); err != nil {
		return err
	}
	if err := define(l, after); err != nil {
		return errors.Join(err, reserve(l, is, was))
	}
	return nil
}

// reserve gives an address back to its network, and asks for another. Either may be
// empty, and repeating it changes nothing.
func reserve(l *golibvirt.Libvirt, was, is reservation) error {
	if was.ip != "" && was != is {
		if err := was.update(l, false); err != nil {
			return err
		}
	}
	if is.ip == "" {
		return nil
	}
	err := is.update(l, true)
	if err != nil && was.ip != "" && was != is {
		err = errors.Join(err, was.update(l, true))
	}
	return err
}

// update writes the reservation in a network, or takes it away: where it runs, then
// where it starts from.
func (r reservation) update(l *golibvirt.Libvirt, wanted bool) error {
	network, err := l.NetworkLookupByName(r.network)
	if hasCode(err, golibvirt.ErrNoNetwork) && !wanted {
		return nil
	}
	if err != nil {
		return fmt.Errorf("look up the network %s: %w", r.network, err)
	}
	active, err := l.NetworkIsActive(network)
	if err != nil {
		return err
	}
	persistent, err := l.NetworkIsPersistent(network)
	if err != nil {
		return err
	}
	for _, version := range []struct {
		there int32
		read  golibvirt.NetworkXMLFlags
		write golibvirt.NetworkUpdateFlags
	}{
		{active, 0, golibvirt.NetworkUpdateAffectLive},
		{persistent, golibvirt.NetworkXMLInactive, golibvirt.NetworkUpdateAffectConfig},
	} {
		if version.there == 0 {
			continue
		}
		text, err := l.NetworkGetXMLDesc(network, uint32(version.read)) //nolint:gosec // a small flag
		if err != nil {
			return fmt.Errorf("read the network %s: %w", r.network, err)
		}
		var parsed libvirtxml.Network
		if err := parsed.Unmarshal(text); err != nil {
			return fmt.Errorf("parse network %s: %w", r.network, err)
		}
		command, at, err := r.command(parsed, wanted)
		if err != nil {
			return err
		}
		if command == golibvirt.NetworkUpdateCommandNone {
			continue
		}
		host, err := (&libvirtxml.NetworkDHCPHost{MAC: r.mac, IP: r.ip}).Marshal()
		if err != nil {
			return err
		}
		if err := l.NetworkUpdateCompat(network, command, golibvirt.NetworkSectionIPDhcpHost, at, host, version.write); err != nil {
			return fmt.Errorf("reserve %s in the network %s: %w", r.ip, r.network, err)
		}
	}
	return nil
}

// command says what is left to do in a network, and in which of its ranges.
func (r reservation) command(n libvirtxml.Network, wanted bool) (golibvirt.NetworkUpdateCommand, int32, error) {
	at, err := rangeOf(n, r.ip, r.mac)
	if err != nil {
		if !wanted { // the network has other ranges now: nothing is left there
			return golibvirt.NetworkUpdateCommandNone, 0, nil
		}
		return 0, 0, err
	}
	same := func(h libvirtxml.NetworkDHCPHost) bool { return strings.EqualFold(h.MAC, r.mac) }
	hosts := n.IPs[at].DHCP.Hosts
	index := int32(at) //nolint:gosec // a few ranges
	switch i := slices.IndexFunc(hosts, same); {
	case i >= 0 && hosts[i].IP == r.ip && !wanted:
		return golibvirt.NetworkUpdateCommandDelete, index, nil
	case i >= 0 && hosts[i].IP == r.ip, !wanted: // already so, or someone else's
		return golibvirt.NetworkUpdateCommandNone, 0, nil
	case i >= 0:
		return golibvirt.NetworkUpdateCommandModify, index, checkUnreserved(n, r)
	default:
		return golibvirt.NetworkUpdateCommandAddLast, index, checkUnreserved(n, r)
	}
}

// checkUnreserved refuses an address that the network keeps for another machine.
func checkUnreserved(n libvirtxml.Network, r reservation) error {
	for _, ip := range n.IPs {
		if ip.DHCP == nil {
			continue
		}
		for _, h := range ip.DHCP.Hosts {
			if h.IP == r.ip && (r.mac == "" || !strings.EqualFold(h.MAC, r.mac)) {
				who := h.Name
				if who == "" {
					who = h.MAC
				}
				return instance.Errorf(instance.CodeInvalid, "the network %q already keeps %s for %s", n.Name, r.ip, who)
			}
		}
	}
	return nil
}

// rangeOf finds the range of a network that has an address, and whose DHCP can keep
// it for a card.
func rangeOf(n libvirtxml.Network, address, mac string) (int, error) {
	ip, err := netip.ParseAddr(address)
	if err != nil || !ip.Is4() {
		return 0, instance.Errorf(instance.CodeInvalid, "invalid address %q: use an IPv4 address, such as 192.168.122.20", address)
	}
	var known []string
	served := false
	for i, r := range n.IPs {
		subnet, ok := subnetOf(r)
		prefix, err := netip.ParsePrefix(subnet)
		if !ok || err != nil || !prefix.Addr().Is4() {
			continue
		}
		if r.DHCP == nil || len(r.DHCP.Ranges)+len(r.DHCP.Hosts) == 0 {
			continue
		}
		served = true
		known = append(known, subnet)
		if !prefix.Contains(ip) {
			continue
		}
		if ip == prefix.Masked().Addr() || !prefix.Contains(ip.Next()) || r.Address == address {
			return 0, instance.Errorf(instance.CodeInvalid, "%s is not an address for a VM in the network %q", address, n.Name)
		}
		return i, nil
	}
	if !served {
		whom := "its card"
		if mac != "" {
			whom = "the card " + mac
		}
		return 0, instance.Errorf(instance.CodeInvalid,
			"the network %q does not give the addresses itself: keep %s for %s in what gives them, such as the router of the local network", n.Name, address, whom)
	}
	return 0, instance.Errorf(instance.CodeInvalid, "%s is not in the network %q: use an address of %s", address, n.Name, strings.Join(known, ", "))
}

// validateReservation refuses an address that the network of a VM cannot keep for it.
func validateReservation(l *golibvirt.Libvirt, r reservation) error {
	n, err := readNetwork(l, r.network)
	if err != nil {
		return err
	}
	if _, err := rangeOf(n, r.ip, r.mac); err != nil {
		return err
	}
	if err := checkUnreserved(n, r); err != nil {
		return err
	}
	network, err := l.NetworkLookupByName(r.network)
	if err != nil {
		return err
	}
	leases, _, err := l.NetworkGetDhcpLeases(network, nil, 1, 0)
	if err != nil {
		return fmt.Errorf("read the leases of the network %s: %w", r.network, err)
	}
	return checkLeases(leases, r)
}

// checkLeases refuses an address that another machine has at the moment.
func checkLeases(leases []golibvirt.NetworkDhcpLease, r reservation) error {
	for _, lease := range leases {
		if lease.Ipaddr != r.ip || len(lease.Mac) > 0 && strings.EqualFold(lease.Mac[0], r.mac) {
			continue
		}
		who := "another machine"
		if len(lease.Hostname) > 0 && lease.Hostname[0] != "" {
			who = lease.Hostname[0]
		}
		return instance.Errorf(instance.CodeInvalid, "%s has the address %s at the moment: choose another one", who, r.ip)
	}
	return nil
}

// reserved tells what the networks keep for the cards of a VM, whoever asked for it.
// What cannot be read is left out: it must not hide the description.
func (d *Driver) reserved(ctx context.Context, cards []instance.Attachment) {
	_, _ = call(ctx, d.conn, func(l *golibvirt.Libvirt) (struct{}, error) {
		for i := range cards {
			n, err := readNetwork(l, cards[i].Network)
			if err != nil {
				continue
			}
			cards[i].Reserved = keptFor(n, cards[i].MAC)
		}
		return struct{}{}, nil
	})
}

func keptFor(n libvirtxml.Network, mac string) string {
	for _, ip := range n.IPs {
		if ip.DHCP == nil {
			continue
		}
		for _, h := range ip.DHCP.Hosts {
			if mac != "" && strings.EqualFold(h.MAC, mac) {
				return h.IP
			}
		}
	}
	return ""
}
