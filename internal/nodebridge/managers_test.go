package nodebridge

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"
)

const netplanFile = `# /run/systemd/network/10-netplan-enp1s0.network
[Match]
Name=enp1s0

[Link]
MTUBytes=9000
RequiredForOnline=yes

[Network]
DHCP=ipv4
LinkLocalAddressing=ipv6

[DHCP]
RouteMetric=100
`

func fileOf(t *testing.T, files []File, name string) string {
	t.Helper()
	for _, f := range files {
		if strings.HasSuffix(f.Path, name) {
			return f.Text
		}
	}
	t.Fatalf("no %s in %+v", name, files)
	return ""
}

// networkdNode is a node whose card has this file.
func networkdNode(b *box, text string) Node {
	return Node{Root: b.root, Run: func(_ context.Context, name string, args ...string) (string, error) {
		switch {
		case name == "networkctl" && slices.Contains(args, "cat"):
			return text, nil
		case name == "systemctl" && args[0] == "show":
			return "ExecStart={ path=/lib/w ; argv[]=/lib/w -i enp1s0:degraded -i enp1s0x ; ignore_errors=no ; }\nExecStart={ path=/lib/w ; argv[]=/lib/w --any --interface=enp1s0 ; x }\n", nil
		}
		return "", errors.New("unexpected " + name)
	}}
}

func TestNetworkd(t *testing.T) {
	b, _ := newBox(t)
	b.file("sys/class/net/enp1s0/ifindex", "2\n")
	b.file("run/systemd/netif/leases/2", "# x\nADDRESS=192.0.2.7\nCLIENTID=ffca53095a0002000000ab11\n")
	b.file("run/systemd/network/10-netplan-enp1s0.network", netplanFile)
	n := networkdNode(b, netplanFile)
	p := Plan{Action: Create, Card: "enp1s0", Bridge: "vfbr0", MAC: "52:54:00:00:00:01"}
	if err := (networkd{}).create(t.Context(), n, &p); err != nil {
		t.Fatal(err)
	}
	bridge := fileOf(t, p.Trial, "vfbr0.network")
	for _, want := range []string{"Name=vfbr0", "DHCP=ipv4", "RouteMetric=100", "MTUBytes=9000", "IAID=3394439514"} {
		if !strings.Contains(bridge, want) {
			t.Errorf("no %s in %s", want, bridge)
		}
	}
	if strings.Contains(bridge, "enp1s0") {
		t.Errorf("the bridge takes the place of the card: %s", bridge)
	}
	i := slices.IndexFunc(p.Trial, func(f File) bool { return strings.HasSuffix(f.Path, "vfbr0.network") })
	if p.Trial[i].Mode != 0o600 { // as the file that it comes from
		t.Errorf("mode = %o", p.Trial[i].Mode)
	}
	if port := fileOf(t, p.Trial, "vfbr0-port.network"); !strings.Contains(port, "Bridge=vfbr0") || !strings.Contains(port, "MTUBytes=9000") || strings.Contains(port, "DHCP") {
		t.Errorf("port = %s", port)
	}
	if dev := fileOf(t, p.Trial, "vfbr0.netdev"); !strings.Contains(dev, "MACAddress=52:54:00:00:00:01") {
		t.Errorf("netdev = %s", dev)
	}
	for _, f := range p.Trial {
		if !strings.HasPrefix(f.Path, "run/") {
			t.Errorf("the trial writes %s", f.Path)
		}
	}
	wait := fileOf(t, p.Kept, "wait-online.service.d/virtualfleet.conf")
	if !strings.Contains(wait, "ExecStart=\nExecStart=/lib/w -i vfbr0:degraded -i enp1s0x\nExecStart=/lib/w --any --interface=vfbr0\n") {
		t.Errorf("wait-online = %s", wait)
	}

	r := Record{Bridge: Bridge{Name: "vfbr0", Card: "enp1s0"}, Kept: p.Kept, Sources: p.Sources}
	if err := n.write(p.Kept); err != nil {
		t.Fatal(err)
	}
	back := Plan{Action: Remove, Card: "enp1s0", Bridge: "vfbr0"}
	if err := (networkd{}).remove(t.Context(), n, r, &back); err != nil {
		t.Fatal(err)
	}
	if card := fileOf(t, back.Trial, "0-off-enp1s0.network"); !strings.Contains(card, "DHCP=ipv4") {
		t.Errorf("card = %s", card)
	}
	// What the first trial left would make the bridge again.
	if !slices.ContainsFunc(back.Kept, func(f File) bool {
		return f.Path == "run/systemd/network/00-virtualfleet-vfbr0.netdev" && f.Text == ""
	}) {
		t.Errorf("kept = %+v", back.Kept)
	}
	b.file(p.Kept[0].Path, "someone's")
	if err := (networkd{}).remove(t.Context(), n, r, &back); err == nil || !strings.Contains(err.Error(), "changed since") {
		t.Errorf("error = %v", err)
	}
}

func TestSettingsThatABridgeCannotTake(t *testing.T) {
	b, _ := newBox(t)
	for _, text := range []string{
		strings.Replace(netplanFile, "DHCP=ipv4", "VLAN=vlan10", 1), strings.Replace(netplanFile, "DHCP=ipv4", "Bond=bond0", 1),
		netplanFile + "[Network]\nKeepConfiguration=static\n", netplanFile + "[BridgeVLAN]\nVLAN=1\n",
		strings.Replace(netplanFile, "10-netplan", "00-aaa", 1), "",
	} {
		p := Plan{Action: Create, Card: "enp1s0", Bridge: "vfbr0"}
		if err := (networkd{}).create(t.Context(), networkdNode(b, text), &p); err == nil {
			t.Errorf("accepted: %s", text)
		}
	}
}

func TestInterfacesOfDebian(t *testing.T) {
	p := &Plan{Card: "eth0", Bridge: "vfbr0", MAC: "52:54:00:00:00:01"}
	first := true
	got, err := bridged("auto lo eth0\niface eth0 inet static\n    address 192.0.2.7/24\n    up ip route add 198.51.100.0/24 via 192.0.2.1\niface eth0 inet6 auto\nauto eth1\niface eth1 inet dhcp\n", p, "2", &first)
	if err != nil {
		t.Fatal(err)
	}
	want := `auto vfbr0
auto lo
iface vfbr0 inet static
    # The bridge of VirtualFleet.
    pre-up ip link show dev vfbr0 >/dev/null 2>&1 || ip link add name vfbr0 address 52:54:00:00:00:01 type bridge stp_state 0 forward_delay 0
    pre-up ip link set dev eth0 master vfbr0 up
    pre-up echo 2 > /proc/sys/net/ipv6/conf/vfbr0/accept_ra
    post-down ip link delete dev vfbr0 type bridge 2>/dev/null || true
    address 192.0.2.7/24
    up ip route add 198.51.100.0/24 via 192.0.2.1
iface vfbr0 inet6 auto
auto eth1
iface eth1 inet dhcp
`
	if got != want {
		t.Errorf("interfaces = %s", got)
	}
}

func TestIncludedFiles(t *testing.T) {
	b, h := newBox(t)
	b.file("etc/network/interfaces", "source /etc/network/interfaces.d/*\nauto lo\niface lo inet loopback\n")
	b.file("etc/network/interfaces.d/lan", "auto enp1s0\niface enp1s0 inet dhcp\n")
	b.order(h, Order{Op: OpCreate, Card: "enp1s0"})
	b.until(Waiting)
	if text := b.read(trialInterfaces); strings.Contains(text, "source") || !strings.Contains(text, "iface vfbr0 inet dhcp") || !strings.Contains(text, "loopback") {
		t.Errorf("interfaces of the trial = %s", text)
	}
	b.order(h, Order{Op: OpKeep, Bridge: "vfbr0"})
	if text := b.read("etc/network/interfaces.d/lan"); !strings.Contains(text, "iface vfbr0 inet dhcp") {
		t.Errorf("lan = %s", text)
	}
	b.file("etc/network/interfaces", "source /etc/network/interfaces\n")
	if a := b.helper().Handle(t.Context(), Order{Op: OpRemove, Bridge: "vfbr0"}); !strings.Contains(a.Error, "too many files") {
		t.Errorf("a loop = %+v", a)
	}
}

func TestNetworkManager(t *testing.T) {
	const profile = "0b0f2f6e-0a52-4b8e-93a5-0f7d0d9f5a01"
	values := map[string]string{
		"GENERAL.CON-UUID": profile, "connection.type": "802-3-ethernet", "connection.autoconnect-priority": "200",
		"ipv4.method": "manual", "ipv4.addresses": "192.0.2.7/24", "ipv4.gateway": "192.0.2.1", "802-3-ethernet.mtu": "9000",
	}
	n := Node{Root: t.TempDir(), Run: func(_ context.Context, _ string, args ...string) (string, error) {
		return values[args[slices.Index(args, "--get-values")+1]] + "\n", nil
	}}
	p := Plan{Action: Create, Card: "enp1s0", Bridge: "vfbr0", MAC: "52:54:00:00:00:01"}
	if err := (networkManager{}).create(t.Context(), n, &p); err != nil {
		t.Fatal(err)
	}
	bridge, port := strings.Join(p.Commands[0], " "), strings.Join(p.Commands[1], " ")
	for _, want := range []string{"add save no type bridge", "ipv4.addresses 192.0.2.7/24", "autoconnect-priority 201", "bridge.mac-address 52:54:00:00:00:01"} {
		if !strings.Contains(bridge, want) {
			t.Errorf("no %q in %s", want, bridge)
		}
	}
	if !strings.Contains(port, "802-3-ethernet.mtu 9000") || strings.Contains(port, "ipv4") || p.Profiles[0] != profile {
		t.Errorf("port = %s", port)
	}
	for key, value := range map[string]string{"802-1x.eap": "peap", "ipv4.method": "shared", "connection.type": "bond", "802-3-ethernet.wake-on-lan-password": "SECRET", "GENERAL.CON-UUID": ""} {
		before := values[key]
		values[key] = value
		if err := (networkManager{}).create(t.Context(), n, &p); err == nil {
			t.Errorf("accepted with %s=%s", key, value)
		}
		values[key] = before
	}
}

func TestWhatIsMissing(t *testing.T) {
	full := Standing{Addresses: []Address{{Prefix: netip.MustParsePrefix("192.0.2.7/24")}}, Gateway: netip.MustParseAddr("192.0.2.1"), Answers: true, Routes6: true}
	for words, change := range map[string]func(s *Standing){
		"":                  func(*Standing) {},
		"became 192.0.2.8":  func(s *Standing) { s.Addresses = []Address{{Prefix: netip.MustParsePrefix("192.0.2.8/24")}} },
		"did not get":       func(s *Standing) { s.Addresses = nil },
		"way to the":        func(s *Standing) { s.Gateway = netip.Addr{} },
		"no longer answers": func(s *Standing) { s.Answers = false },
		"Internet in IPv6":  func(s *Standing) { s.Routes6 = false },
	} {
		now := full
		change(&now)
		if got := now.lacks(full); !strings.Contains(got, words) || words == "" && got != "" {
			t.Errorf("lacks = %q, want %q", got, words)
		}
	}
}

func TestProfilesThatNetworkManagerMadeByItself(t *testing.T) {
	const own = "499f39ed-e80a-30a5-adaf-3387ce8dd465"
	for file, saved := range map[string]bool{
		"/run/NetworkManager/system-connections/Wired connection 1.nmconnection": true,
		"/run/NetworkManager/system-connections/netplan-enp1s0.nmconnection":     false,
		"/etc/NetworkManager/system-connections/lan.nmconnection":                false,
	} {
		var changed []string
		n := Node{Root: t.TempDir(), Run: func(_ context.Context, _ string, args ...string) (string, error) {
			switch line := strings.Join(args, " "); {
			case strings.Contains(line, "FILENAME"):
				return "fec991aa-7701-49ee-9c7f-4f3e30a27476:/run/x\n" + own + ":" + file + "\n", nil
			case strings.Contains(line, "modify"):
				changed = append(changed, line)
				return "", nil
			default:
				return "no\n", nil
			}
		}}
		if err := (networkManager{}).keep(t.Context(), n, Plan{Action: Create, Profiles: []string{own, "b", "p"}}); err != nil {
			t.Fatal(err)
		}
		first := "connection modify uuid " + own + " connection.autoconnect no"
		if got := changed[0] == first; got != saved || len(changed) != 2+map[bool]int{true: 1}[saved] {
			t.Errorf("%s: %q", file, changed)
		}
	}
}
