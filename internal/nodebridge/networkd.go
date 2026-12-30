package nodebridge

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/roothelper"
)

// networkd is systemd-networkd, alone or behind netplan. It takes the first file, by
// name, that matches an interface: ours come before, and nobody else's changes.
type networkd struct{}

const (
	networkdRun  = "run/systemd/network"
	networkdEtc  = "etc/systemd/network"
	networkdName = "systemd-networkd"
	// ours is before the files of netplan, 10-netplan-*, and before most of the others.
	ours    = "00-virtualfleet-"
	oursOff = "00-virtualfleet-" + "0-off-" // before ours

	waitOnline     = "systemd-networkd-wait-online.service"
	waitOnlineFile = "etc/systemd/system/" + waitOnline + ".d/virtualfleet.conf"
	generated      = "# Written by VirtualFleet, which removes it with the bridge.\n"
)

func (networkd) name() string { return networkdName }

func (networkd) manages(ctx context.Context, n Node, link string) bool {
	text, err := n.Run(ctx, "networkctl", "--no-pager", "--no-legend", "list", link)
	if err != nil {
		return false
	}
	f := strings.Fields(text) // index, name, type, operational, setup
	return len(f) == 5 && (f[4] == "configured" || f[4] == "configuring")
}

// section is a part of a file of systemd.
type section struct {
	name string
	keys []string // whole lines
}

// readUnit reads what "networkctl cat" shows, and the files that it comes from.
func readUnit(text string) (out []section, files []string) {
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if name, ok := strings.CutPrefix(line, "# /"); ok && !strings.ContainsAny(name, " \t") {
			files = append(files, name)
		}
		switch {
		case line == "" || line[0] == '#' || line[0] == ';':
		case line[0] == '[':
			out = append(out, section{name: strings.Trim(line, "[]")})
		case len(out) > 0:
			out[len(out)-1].keys = append(out[len(out)-1].keys, line)
		}
	}
	return out, files
}

func writeUnit(sections []section) string {
	var b strings.Builder
	b.WriteString(generated)
	for _, s := range sections {
		if len(s.keys) > 0 {
			fmt.Fprintf(&b, "\n[%s]\n%s\n", s.name, strings.Join(s.keys, "\n"))
		}
	}
	return b.String()
}

func keyOf(line string) (key, value string) {
	key, value, _ = strings.Cut(line, "=")
	return strings.TrimSpace(key), strings.TrimSpace(value)
}

// settings reads the file of a card, and refuses what a bridge cannot take over.
func (networkd) settings(ctx context.Context, n Node, card string) ([]section, []string, error) {
	text, err := n.Run(ctx, "networkctl", "--no-pager", "cat", "@"+card+":network")
	if err != nil {
		return nil, nil, err
	}
	sections, files := readUnit(text)
	if len(files) == 0 {
		return nil, nil, fmt.Errorf("systemd-networkd does not tell which file sets %s", card)
	}
	if path.Base(files[0]) <= oursOff {
		return nil, nil, fmt.Errorf("the name of /%s comes before those of VirtualFleet: rename it, after \"%s\"", files[0], ours)
	}
	return sections, files, check(sections, card)
}

func check(sections []section, card string) error {
	for _, s := range sections {
		if slices.Contains([]string{"Bridge", "BridgeVLAN", "BridgeFDB", "BridgeMDB", "SR-IOV", "CAN", "DHCPServer"}, s.name) {
			return fmt.Errorf("%s has settings that a bridge cannot take over: [%s]", card, s.name)
		}
		for _, line := range s.keys {
			key, value := keyOf(line)
			held := s.name == "Network" && slices.Contains([]string{
				"Bridge", "Bond", "VRF", "VLAN", "MACVLAN", "MACVTAP", "IPVLAN", "IPVTAP", "VXLAN", "Tunnel", "MACsec", "BatmanAdvanced", "IEEE8021X", "ActiveSlave", "PrimarySlave",
			}, key)
			if held && value != "" {
				return fmt.Errorf("%s has settings that a bridge cannot take over: %s=%s", card, key, value)
			}
			if key == "KeepConfiguration" && value != "no" && value != "false" {
				return fmt.Errorf("%s must keep its settings at any price (KeepConfiguration=%s): its disk may be on the network", card, value)
			}
		}
	}
	return nil
}

// without drops keys of [Link], and returns their lines.
func without(sections []section, keys ...string) (rest []section, dropped []string) {
	for _, s := range sections {
		if s.name == "Link" {
			kept := section{name: s.name}
			for _, line := range s.keys {
				if key, _ := keyOf(line); slices.Contains(keys, key) {
					dropped = append(dropped, line)
				} else {
					kept.keys = append(kept.keys, line)
				}
			}
			s = kept
		}
		rest = append(rest, s)
	}
	return rest, dropped
}

func (d networkd) create(ctx context.Context, n Node, p *Plan) error {
	sections, sources, err := d.settings(ctx, n, p.Card)
	if err != nil {
		return err
	}
	p.Sources = sources
	sections = slices.DeleteFunc(sections, func(s section) bool { return s.name == "Match" })
	sections, _ = without(sections, "MACAddress", "Unmanaged", "ActivationPolicy")
	_, mtu := without(sections, "MTUBytes")
	if id := d.identity(ctx, n, p.Card); id != "" && !fixedIdentity(sections) {
		// Else the DHCP server sees another machine, and gives another address.
		sections = append(sections, section{"DHCPv4", []string{"IAID=" + id}}, section{"DHCPv6", []string{"IAID=" + id}})
	}
	mode, group := n.readers(sources)
	files := []File{
		{Path: ours + p.Bridge + ".netdev", Text: writeUnit([]section{
			{"NetDev", []string{"Name=" + p.Bridge, "Kind=bridge", "MACAddress=" + p.MAC}},
			{"Bridge", []string{"STP=no", "ForwardDelaySec=0"}},
		})},
		{Path: ours + p.Bridge + ".network", Text: writeUnit(append([]section{{"Match", []string{"Name=" + p.Bridge}}}, sections...)), Mode: mode, Group: group},
		{Path: ours + p.Bridge + "-port.network", Text: writeUnit([]section{
			{"Match", []string{"Name=" + p.Card}},
			{"Link", append(mtu, "RequiredForOnline=no")},
			{"Network", []string{"Bridge=" + p.Bridge, "LinkLocalAddressing=no"}},
		})},
		// So that a file which names the card after its MAC address leaves the bridge alone.
		{Path: ours + p.Bridge + ".link", Text: writeUnit([]section{
			{"Match", []string{"OriginalName=" + p.Bridge}},
			{"Link", []string{"NamePolicy=keep", "MACAddressPolicy=none"}},
		})},
	}
	p.Trial, p.Kept = moved(files, networkdRun), moved(files, networkdEtc)
	if wait := d.wait(ctx, n, p.Card, p.Bridge); wait != "" {
		p.Kept = append(p.Kept, File{Path: waitOnlineFile, Text: wait})
	}
	return nil
}

// readers says who may read what comes from these files: nobody more than before.
func (n Node) readers(files []string) (fs.FileMode, int) {
	mode, group := publicMode, 0
	for _, f := range files {
		info, err := os.Stat(n.path(f))
		if err != nil {
			continue
		}
		if m := info.Mode().Perm() & publicMode; m != publicMode {
			mode, group = mode&m, roothelper.GroupOf(n.path(f))
		}
	}
	return mode, group
}

func fixedIdentity(sections []section) bool {
	return slices.ContainsFunc(sections, func(s section) bool {
		return slices.ContainsFunc(s.keys, func(line string) bool {
			key, value := keyOf(line)
			return key == "IAID" || key == "ClientIdentifier" && strings.HasPrefix(value, "mac")
		})
	})
}

// identity returns the IAID that the DHCP server knows the card by. It comes from the
// name of the interface, which changes.
func (networkd) identity(_ context.Context, n Node, card string) string {
	index := n.read("sys/class/net", card, "ifindex")
	for line := range strings.Lines(n.read("run/systemd/netif/leases", index)) {
		// ff, then four bytes, then the one of the machine.
		if id, ok := strings.CutPrefix(strings.TrimSpace(line), "CLIENTID=ff"); ok && len(id) > 8 {
			if v, err := strconv.ParseUint(id[:8], 16, 32); err == nil {
				return strconv.FormatUint(v, 10)
			}
		}
	}
	return ""
}

// wait makes the start of the node wait for the bridge instead of the card, when
// something, such as netplan, names the card there. Else the start takes two minutes.
func (networkd) wait(ctx context.Context, n Node, card, bridge string) string {
	text, err := n.Run(ctx, "systemctl", "show", waitOnline, "--property=ExecStart")
	if err != nil {
		return ""
	}
	var lines []string
	named := false
	for line := range strings.Lines(text) {
		_, rest, ok := strings.Cut(line, "argv[]=")
		if !ok {
			continue
		}
		command, _, _ := strings.Cut(rest, " ;")
		words := strings.Fields(command)
		for i, w := range words {
			w = strings.TrimPrefix(w, "--interface=")
			if name, _, _ := strings.Cut(w, ":"); name == card {
				named, words[i] = true, strings.Replace(words[i], card, bridge, 1)
			}
		}
		lines = append(lines, "ExecStart="+strings.Join(words, " "))
	}
	if !named {
		return ""
	}
	return writeUnit([]section{{"Service", append([]string{"ExecStart="}, lines...)}})
}

func (d networkd) remove(_ context.Context, n Node, r Record, p *Plan) error {
	for _, f := range r.Kept {
		if n.exists(f.Path) && n.read(f.Path) != strings.TrimSpace(f.Text) {
			return changed(f.Path)
		}
	}
	// What set the card before still does, once ours no longer matches it.
	source := ""
	for _, s := range r.Sources {
		if !n.exists(s) {
			continue
		}
		source += "# /" + s + "\n" + n.read(s) + "\n"
	}
	sections, _ := readUnit(source)
	if len(r.Sources) == 0 || !n.exists(r.Sources[0]) || len(sections) == 0 {
		return fmt.Errorf("the settings that %s had before the bridge are gone: set the network of the node by hand", r.Card)
	}
	if err := check(sections, r.Card); err != nil {
		return err
	}
	sections = slices.DeleteFunc(sections, func(s section) bool { return s.name == "Match" })
	mode, group := n.readers(r.Sources)
	p.Trial = []File{
		{Path: path.Join(networkdRun, oursOff+p.Card+".network"), Text: writeUnit(append([]section{{"Match", []string{"Name=" + p.Card}}}, sections...)), Mode: mode, Group: group},
		{Path: path.Join(networkdRun, oursOff+p.Bridge+".network"), Text: writeUnit([]section{
			{"Match", []string{"Name=" + p.Bridge}},
			{"Link", []string{"Unmanaged=yes"}},
		})},
	}
	for _, f := range r.Kept {
		p.Kept = append(p.Kept, File{Path: f.Path, Before: f.Text, Mode: f.Mode, Group: f.Group})
		if path.Dir(f.Path) == networkdEtc { // the trial left the same one, until the node starts again
			p.Kept = append(p.Kept, File{Path: path.Join(networkdRun, path.Base(f.Path))})
		}
	}
	return nil
}

func changed(file string) error {
	return fmt.Errorf("/%s changed since VirtualFleet wrote it: set the network of the node by hand", file)
}

func (d networkd) apply(ctx context.Context, n Node, p Plan) error {
	if err := n.write(p.Trial); err != nil {
		return err
	}
	if p.Action == Remove {
		if _, err := n.Run(ctx, "networkctl", "reload"); err != nil {
			return err
		}
		return errors.Join(n.deleteBridge(ctx, p.Bridge), d.again(ctx, n, p.Card))
	}
	if _, err := n.Run(ctx, "networkctl", "reload"); err != nil {
		return err
	}
	return d.again(ctx, n, p.Card)
}

func (networkd) again(ctx context.Context, n Node, card string) error {
	_, err := n.Run(ctx, "networkctl", "reconfigure", card)
	return err
}

func (d networkd) undo(ctx context.Context, n Node, p Plan) error {
	err := n.write(gone(p.Trial))
	if p.Action == Remove {
		// A reload does not always make a bridge again when its file did not change, and
		// may miss one that someone else just made. A start does the right thing.
		// It leaves alone the addresses that it finds on a port, though.
		_, _ = n.Run(ctx, "ip", "address", "flush", "dev", p.Card, "scope", "global")
		_, failure := n.Run(ctx, "systemctl", "restart", networkdName+".service")
		return errors.Join(err, failure)
	}
	_, failure := n.Run(ctx, "networkctl", "reload")
	return errors.Join(err, failure, n.deleteBridge(ctx, p.Bridge), d.again(ctx, n, p.Card))
}

func (networkd) keep(ctx context.Context, n Node, p Plan) error {
	if err := n.write(p.Kept); err != nil {
		return err
	}
	if p.Action == Remove {
		if err := n.write(gone(p.Trial)); err != nil {
			return err
		}
		if _, err := n.Run(ctx, "networkctl", "reload"); err != nil {
			return err
		}
	}
	if slices.ContainsFunc(p.Kept, func(f File) bool { return f.Path == waitOnlineFile }) {
		_, err := n.Run(ctx, "systemctl", "daemon-reload")
		return err
	}
	return nil
}
