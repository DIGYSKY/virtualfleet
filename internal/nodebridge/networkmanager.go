package nodebridge

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"uuid"
)

// networkManager is NetworkManager. The profile of the card stays as it is: ours take
// the card because they have a higher priority. During the trial, they only exist in
// memory.
type networkManager struct{}

const (
	usualPriority = 100
	maxPriority   = 999
)

func (networkManager) name() string { return "NetworkManager" }

func (networkManager) get(ctx context.Context, n Node, args ...string) (string, error) {
	text, err := n.Run(ctx, "nmcli", append([]string{"--escape", "no", "--colors", "no", "--get-values"}, args...)...)
	return strings.TrimSpace(text), err
}

func (m networkManager) manages(ctx context.Context, n Node, link string) bool {
	state, err := m.get(ctx, n, "GENERAL.STATE", "device", "show", link)
	return err == nil && strings.HasPrefix(state, "100") // connected
}

// taken is what the bridge takes from the profile of the card.
var taken = []string{
	"ipv4.method", "ipv4.addresses", "ipv4.gateway", "ipv4.dns", "ipv4.dns-search", "ipv4.dns-options", "ipv4.dns-priority",
	"ipv4.routes", "ipv4.route-metric", "ipv4.route-table", "ipv4.routing-rules", "ipv4.ignore-auto-routes", "ipv4.ignore-auto-dns",
	"ipv4.dhcp-client-id", "ipv4.dhcp-iaid", "ipv4.dhcp-hostname", "ipv4.never-default", "ipv4.may-fail",
	"ipv6.method", "ipv6.addresses", "ipv6.gateway", "ipv6.dns", "ipv6.dns-search", "ipv6.dns-options", "ipv6.dns-priority",
	"ipv6.routes", "ipv6.route-metric", "ipv6.route-table", "ipv6.routing-rules", "ipv6.ignore-auto-routes", "ipv6.ignore-auto-dns",
	"ipv6.dhcp-duid", "ipv6.dhcp-iaid", "ipv6.dhcp-hostname", "ipv6.never-default", "ipv6.may-fail",
	"ipv6.ip6-privacy", "ipv6.addr-gen-mode", "ipv6.token",
	"connection.zone", "connection.metered", "connection.mdns", "connection.llmnr",
}

func (m networkManager) create(ctx context.Context, n Node, p *Plan) error {
	profile, err := m.get(ctx, n, "GENERAL.CON-UUID", "device", "show", p.Card)
	if err != nil {
		return err
	}
	if _, err := uuid.Parse(profile); err != nil {
		return fmt.Errorf("NetworkManager has no profile for %s", p.Card)
	}
	ask := func(property string) string {
		value, _ := m.get(ctx, n, property, "connection", "show", profile) // an older version may not know it
		return value
	}
	if kind := ask("connection.type"); kind != "802-3-ethernet" {
		return fmt.Errorf("the profile of %s is not one of an Ethernet card: %s", p.Card, kind)
	}
	if ask("802-1x.eap") != "" {
		return fmt.Errorf("%s signs in to its network (802.1X), which a bridge cannot do", p.Card)
	}
	if ask("802-3-ethernet.wake-on-lan-password") != "" {
		return fmt.Errorf("%s has a password to wake the node up, which VirtualFleet does not copy: remove it from its profile first", p.Card)
	}
	for _, method := range []string{ask("ipv4.method"), ask("ipv6.method")} {
		if method == "shared" {
			return fmt.Errorf("%s shares its network with other computers", p.Card)
		}
	}
	priority := usualPriority
	var own int
	if _, err := fmt.Sscan(ask("connection.autoconnect-priority"), &own); err == nil && own >= priority {
		priority = min(own+1, maxPriority)
	}
	bridge, port := uuid.NewV4().String(), uuid.NewV4().String()
	first := []string{
		"nmcli", "connection", "add", "save", "no", "type", "bridge", "ifname", p.Bridge, "con-name", p.Bridge, "connection.uuid", bridge,
		"connection.autoconnect", "yes", "connection.autoconnect-priority", fmt.Sprint(priority),
		"bridge.stp", "no", "bridge.mac-address", p.MAC,
	}
	for _, property := range taken {
		if value := ask(property); value != "" {
			first = append(first, property, value)
		}
	}
	second := []string{
		"nmcli", "connection", "add", "save", "no", "type", "ethernet", "ifname", p.Card, "con-name", p.Bridge + "-port", "connection.uuid", port,
		"connection.autoconnect", "yes", "connection.autoconnect-priority", fmt.Sprint(priority), "master", p.Bridge, "slave-type", "bridge",
	}
	for _, property := range []string{"802-3-ethernet.mtu", "802-3-ethernet.wake-on-lan", "802-3-ethernet.speed", "802-3-ethernet.duplex", "802-3-ethernet.auto-negotiate"} {
		if value := ask(property); value != "" && value != "auto" {
			second = append(second, property, value)
		}
	}
	p.Profiles, p.Commands = []string{profile, bridge, port}, [][]string{first, second}
	return nil
}

func (m networkManager) remove(ctx context.Context, n Node, r Record, p *Plan) error {
	if len(r.Profiles) != 3 {
		return errors.New("the profiles of the bridge are not known")
	}
	for _, profile := range r.Profiles {
		if _, err := m.get(ctx, n, "connection.uuid", "connection", "show", profile); err != nil {
			return fmt.Errorf("NetworkManager lost a profile that the bridge needs: set the network of the node by hand")
		}
	}
	p.Profiles = r.Profiles
	return nil
}

func up(profile string) []string {
	return []string{"nmcli", "--wait", "45", "connection", "up", "uuid", profile}
}

func (networkManager) apply(ctx context.Context, n Node, p Plan) error {
	if p.Action == Remove {
		return n.all(ctx, []string{"nmcli", "--wait", "20", "connection", "down", "uuid", p.Profiles[1]}, up(p.Profiles[0]))
	}
	return n.all(ctx, append(slices.Clone(p.Commands), up(p.Profiles[2]), up(p.Profiles[1]))...)
}

func (m networkManager) undo(ctx context.Context, n Node, p Plan) error {
	if p.Action == Remove {
		return n.all(ctx, up(p.Profiles[2]), up(p.Profiles[1]))
	}
	return errors.Join(m.forget(ctx, n, p), n.deleteBridge(ctx, p.Bridge), n.all(ctx, up(p.Profiles[0])))
}

// forget deletes our profiles, which may be gone.
func (m networkManager) forget(ctx context.Context, n Node, p Plan) error {
	var out error
	for _, profile := range p.Profiles[1:] {
		if _, err := m.get(ctx, n, "connection.uuid", "connection", "show", profile); err != nil {
			continue
		}
		_, err := n.Run(ctx, "nmcli", "connection", "delete", "uuid", profile)
		out = errors.Join(out, err)
	}
	return out
}

func (m networkManager) keep(ctx context.Context, n Node, p Plan) error {
	if p.Action == Remove {
		return errors.Join(m.forget(ctx, n, p), n.deleteBridge(ctx, p.Bridge))
	}
	if err := m.save(ctx, n, p.Profiles[0]); err != nil {
		return err
	}
	for _, profile := range p.Profiles[1:] { // a change writes it on the disk
		if _, err := n.Run(ctx, "nmcli", "connection", "modify", "uuid", profile, "connection.autoconnect", "yes"); err != nil {
			return err
		}
	}
	return nil
}

// save writes on the disk a profile that NetworkManager made by itself for a card without
// one. It does not make it again while the card has another, and the way back needs it.
func (m networkManager) save(ctx context.Context, n Node, profile string) error {
	list, err := n.Run(ctx, "nmcli", "-g", "UUID,FILENAME", "connection", "show")
	if err != nil {
		return err
	}
	for line := range strings.Lines(list) {
		id, file, _ := strings.Cut(strings.TrimSpace(line), ":")
		// Those of netplan are there too, and come back at every start.
		if id != profile || !strings.HasPrefix(file, "/run/") || strings.HasPrefix(path.Base(file), "netplan-") {
			continue
		}
		value, err := m.get(ctx, n, "connection.autoconnect", "connection", "show", profile)
		if err != nil {
			return err
		}
		_, err = n.Run(ctx, "nmcli", "connection", "modify", "uuid", profile, "connection.autoconnect", value)
		return err
	}
	return nil
}
