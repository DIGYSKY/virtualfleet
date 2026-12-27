package libvirt

import (
	"strings"
	"testing"

	golibvirt "github.com/digitalocean/go-libvirt"
	"libvirt.org/go/libvirtxml"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func parseNetwork(t *testing.T, text string) libvirtxml.Network {
	t.Helper()
	var n libvirtxml.Network
	if err := n.Unmarshal(text); err != nil {
		t.Fatal(err)
	}
	return n
}

const natted = `<network><name>nat</name><forward mode="nat"/>
<ip family="ipv6" address="fd00:1::1" prefix="64"><dhcp><range start="fd00:1::1000" end="fd00:1::ffff"/></dhcp></ip>
<ip address="10.84.0.1" netmask="255.255.255.0"><dhcp><range start="10.84.0.2" end="10.84.0.191"/>
<host mac="52:54:00:00:00:01" ip="10.84.0.11"/><host mac="52:54:00:00:00:02" name="printer" ip="10.84.0.12"/></dhcp></ip></network>`

func TestReservationOnlyDoesWhatIsLeft(t *testing.T) {
	n := parseNetwork(t, natted)
	for name, c := range map[string]struct {
		mac, ip string
		wanted  bool
		command golibvirt.NetworkUpdateCommand
		refusal string
	}{
		"new":               {"52:54:00:00:00:03", "10.84.0.13", true, golibvirt.NetworkUpdateCommandAddLast, ""},
		"already there":     {"52:54:00:00:00:01", "10.84.0.11", true, golibvirt.NetworkUpdateCommandNone, ""},
		"another address":   {"52:54:00:00:00:01", "10.84.0.14", true, golibvirt.NetworkUpdateCommandModify, ""},
		"of someone else":   {"52:54:00:00:00:03", "10.84.0.12", true, golibvirt.NetworkUpdateCommandAddLast, "for printer"},
		"no name":           {"52:54:00:00:00:03", "10.84.0.11", true, golibvirt.NetworkUpdateCommandAddLast, "for 52:54:00:00:00:01"},
		"taken away":        {"52:54:00:00:00:01", "10.84.0.11", false, golibvirt.NetworkUpdateCommandDelete, ""},
		"gone":              {"52:54:00:00:00:03", "10.84.0.13", false, golibvirt.NetworkUpdateCommandNone, ""},
		"changed since":     {"52:54:00:00:00:01", "10.84.0.15", false, golibvirt.NetworkUpdateCommandNone, ""},
		"not in the range":  {"52:54:00:00:00:03", "10.85.0.13", true, 0, "use an address of 10.84.0.0/24"},
		"range gone":        {"52:54:00:00:00:03", "10.85.0.13", false, golibvirt.NetworkUpdateCommandNone, ""},
		"of the node":       {"52:54:00:00:00:03", "10.84.0.1", true, 0, "is not an address for a VM"},
		"of everyone":       {"52:54:00:00:00:03", "10.84.0.255", true, 0, "is not an address for a VM"},
		"of the network":    {"52:54:00:00:00:03", "10.84.0.0", true, 0, "is not an address for a VM"},
		"in another family": {"52:54:00:00:00:03", "fd00:1::9", true, 0, "use an IPv4 address"},
	} {
		command, at, err := reservation{network: "nat", mac: c.mac, ip: c.ip}.command(n, c.wanted)
		if c.refusal != "" {
			if err == nil || !strings.Contains(err.Error(), c.refusal) {
				t.Errorf("%s: %v, want %q", name, err, c.refusal)
			}
			continue
		}
		if err != nil || command != c.command || command != golibvirt.NetworkUpdateCommandNone && at != 1 {
			t.Errorf("%s: %v at %d, %v", name, command, at, err)
		}
	}
	if got := keptFor(n, "52:54:00:00:00:02"); got != "10.84.0.12" {
		t.Errorf("kept = %q", got)
	}
	if got := keptFor(n, "52:54:00:00:00:03") + keptFor(n, ""); got != "" {
		t.Errorf("kept = %q", got)
	}
}

func TestABridgeCannotReserve(t *testing.T) {
	n := parseNetwork(t, `<network><name>lan</name><forward mode="bridge"/><bridge name="br0"/></network>`)
	_, err := rangeOf(n, "192.168.1.20", "52:54:00:00:00:03")
	if err == nil || !strings.Contains(err.Error(), "keep 192.168.1.20 for the card 52:54:00:00:00:03") {
		t.Errorf("err = %v", err)
	}
}

func TestReservedAddressMustBeFree(t *testing.T) {
	leases := []golibvirt.NetworkDhcpLease{
		{Ipaddr: "10.84.0.20", Mac: golibvirt.OptString{"52:54:00:00:00:09"}, Hostname: golibvirt.OptString{"db"}},
		{Ipaddr: "10.84.0.21", Mac: golibvirt.OptString{"52:54:00:AA:00:09"}},
	}
	for ip, mac := range map[string]string{"10.84.0.20": "52:54:00:00:00:09", "10.84.0.21": "52:54:00:aa:00:09", "10.84.0.22": ""} {
		if err := checkLeases(leases, reservation{ip: ip, mac: mac}); err != nil {
			t.Errorf("%s: %v", ip, err)
		}
	}
	if err := checkLeases(leases, reservation{ip: "10.84.0.20", mac: "52:54:00:00:00:01"}); err == nil || !strings.Contains(err.Error(), "db has") {
		t.Errorf("err = %v", err)
	}
	if err := checkLeases(leases, reservation{ip: "10.84.0.21"}); err == nil {
		t.Error("a new VM takes the address of another")
	}
}

func TestTheMarkerKnowsTheReservation(t *testing.T) {
	read := func(spec instance.Spec) reservation {
		var domain libvirtxml.Domain
		if err := domain.Unmarshal(newXML(t, spec)); err != nil {
			t.Fatal(err)
		}
		return reservationOf(&domain)
	}
	want := reservation{network: "lab", mac: macOf(target(), 0), ip: "10.84.0.20"}
	if got := read(instance.Spec{Network: "lab", NICs: []string{"other"}, ReservedIP: "10.84.0.20"}); got != want {
		t.Errorf("reservation = %+v, want %+v", got, want)
	}
	if got := read(instance.Spec{Network: "lab"}); got != (reservation{}) {
		t.Errorf("reservation = %+v", got)
	}
}
