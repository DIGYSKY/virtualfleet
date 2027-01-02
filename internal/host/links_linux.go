package host

import (
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/nodenet"
)

// Links says how the machine is connected. It leaves out what only exists inside
// it, such as the bridges of the engines.
func (Machine) Links() (instance.Links, error) {
	var out instance.Links
	interfaces, err := net.Interfaces()
	if err != nil {
		return out, err
	}
	table, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return out, err
	}
	ranges, gateways := routes(string(table))
	var six []netip.Prefix
	for _, i := range interfaces {
		list, err := i.Addrs()
		if err != nil {
			continue // it is gone
		}
		var addresses []string
		for _, a := range list {
			prefix, err := netip.ParsePrefix(a.String())
			if err != nil {
				continue
			}
			if !prefix.Addr().Is4() {
				if prefix.Addr().IsGlobalUnicast() {
					six = append(six, prefix.Masked())
				}
				continue
			}
			ranges = append(ranges, prefix.Masked())
			addresses = append(addresses, prefix.String())
		}
		if nodenet.Outside("/sys/class/net", i.Name) {
			link := instance.Link{Name: i.Name, Addresses: addresses}
			if gateway, ok := gateways[i.Name]; ok {
				link.Gateway = gateway.String()
			}
			link.Bridge = nodenet.Exists("/sys/class/net", i.Name, "bridge")
			link.Wireless = nodenet.Exists("/sys/class/net", i.Name, "wireless") || nodenet.Exists("/sys/class/net", i.Name, "phy80211")
			out.Links = append(out.Links, link)
		}
	}
	table, err = os.ReadFile("/proc/net/ipv6_route")
	if err != nil { // the kernel has no IPv6
		table = nil
	}
	more, learned := routes6(string(table))
	out.Forwards6 = setting("all", "forwarding") == "1"
	for _, card := range learned {
		if !out.Forwards6 && setting(card, "accept_ra") != "2" {
			out.Fragile6 = card
		}
	}
	for _, r := range append(distinct(ranges), distinct(append(six, more...))...) {
		out.Ranges = append(out.Ranges, r.String())
	}
	return out, nil
}

func setting(card, name string) string {
	data, _ := os.ReadFile(filepath.Join("/proc/sys/net/ipv6/conf", card, name)) //nolint:gosec // a card that the kernel named
	return strings.TrimSpace(string(data))
}
