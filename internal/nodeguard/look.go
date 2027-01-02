package nodeguard

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/nodenet"
)

const commandPatience = 20 * time.Second

// Machine is the node, and what a test replaces.
type Machine struct {
	Root string
	// Run gives what a program prints. It is an exec.ErrNotFound without this program.
	Run func(ctx context.Context, name string, args ...string) (string, error)
	// Links lists the interfaces, and Bound what the kernel tells of some sockets.
	Links func() ([]Link, error)
	Bound func() map[string]bound
}

// NewMachine returns this one.
func NewMachine() Machine { return Machine{Root: "/", Run: run, Links: links, Bound: bounds} }

func run(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, commandPatience)
	defer cancel()
	path, err := find(name)
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // our own words
	cmd.Env = []string{"LC_ALL=C", "PATH=/usr/sbin:/usr/bin:/sbin:/bin"}
	cmd.WaitDelay = time.Second
	var out, failure bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &failure
	if err := cmd.Run(); err != nil {
		text, _, _ := strings.Cut(strings.TrimSpace(failure.String()), "\n")
		return "", fmt.Errorf("%s: %w: %s", name, err, text)
	}
	return out.String(), nil
}

// find looks for a program where the system has them: PATH may not name these places.
func find(name string) (string, error) {
	for _, dir := range []string{"/usr/sbin", "/usr/bin", "/sbin", "/bin"} {
		if path := filepath.Join(dir, name); nodenet.Exists(path) {
			return path, nil
		}
	}
	return "", fmt.Errorf("%s: %w", name, exec.ErrNotFound)
}

// Look says what the node is exposed to. It changes nothing.
func (m Machine) Look(ctx context.Context) (State, error) {
	all, err := m.Links()
	if err != nil {
		return State{}, err
	}
	out := State{Links: all}
	r, problem := m.rules(ctx)
	out.Firewall = m.firewall(r, all, problem)

	sockets := m.listeners()
	inodes := map[string]bool{}
	for _, s := range sockets {
		inodes[s.inode] = true
	}
	who := owners(m.Root, inodes)
	out.Nameless = len(who) == 0 && len(sockets) > 0
	j := judge{rules: r, links: all, unsure: problem != ""}
	for _, s := range sockets {
		out.Ports = add(out.Ports, j.port(s, who[s.inode]))
	}
	// Docker may publish a port without any program that listens on it.
	for _, t := range r {
		for _, n := range t.turned {
			if n.protocol != "tcp" && n.protocol != "udp" || n.on.IsValid() && n.on.IsLoopback() {
				continue
			}
			s := listener{protocol: n.protocol, port: n.port, address: n.on, only6: true}
			if !s.address.IsValid() {
				s.address = netip.IPv4Unspecified()
				if n.v6 {
					s.address = netip.IPv6Unspecified()
				}
			}
			if p := j.port(s, owner{}); p.To != "" {
				out.Ports = add(out.Ports, p)
			}
		}
	}
	slices.SortFunc(out.Ports, func(a, b Port) int {
		return cmp.Or(cmp.Compare(b.Zone.Rank(), a.Zone.Rank()), cmp.Compare(a.Port, b.Port), cmp.Compare(a.Protocol, b.Protocol),
			cmp.Compare(a.Program, b.Program), cmp.Compare(a.Link, b.Link), slices.Compare(a.Addresses, b.Addresses))
	})
	return out, nil
}

// add joins what the same program has on the same port, on several addresses.
func add(list []Port, p Port) []Port {
	for i := range list {
		o := &list[i]
		same := o.Program == p.Program && o.Unit == p.Unit && o.Container == p.Container
		// What is sent to a container may also have a program of Docker that listens.
		sent := p.To != "" && p.Program == "" && p.Container == "" && o.To != ""
		if o.Protocol != p.Protocol || o.Port != p.Port || o.Link != p.Link || !same && !sent {
			continue
		}
		for _, a := range p.Addresses {
			if !slices.Contains(o.Addresses, a) {
				o.Addresses = append(o.Addresses, a)
			}
		}
		slices.Sort(o.Addresses)
		o.To = cmp.Or(o.To, p.To)
		// What is sent on never reaches the program of Docker that listens.
		o.In4, o.In6 = max(o.In4, p.In4), max(o.In6, p.In6)
		switch {
		case p.Zone.Rank() > o.Zone.Rank():
			o.Zone, o.Partly = p.Zone, p.Partly
		case p.Zone == o.Zone:
			o.Partly = o.Partly && p.Partly
		}
		o.Filtered = o.Filtered && p.Filtered && o.Zone == Node
		return list
	}
	return append(list, p)
}

func (m Machine) listeners() []listener {
	known := m.Bound()
	var out []listener
	for _, protocol := range []string{"tcp", "udp"} {
		for _, suffix := range []string{"", "6"} {
			data, err := os.ReadFile(filepath.Join(m.Root, "proc/net", protocol+suffix)) //nolint:gosec // a table of the kernel
			if err != nil {
				continue // without IPv6
			}
			for _, s := range readListeners(string(data), protocol) {
				b := known[s.inode]
				s.link, s.only6 = b.link, b.only6
				out = append(out, s)
			}
		}
	}
	// A program that also has its own socket for IPv4 leaves that one alone.
	for i, s := range out {
		if s.address == netip.IPv6Unspecified() && !s.only6 {
			out[i].only6 = slices.ContainsFunc(out, func(o listener) bool {
				return o.protocol == s.protocol && o.port == s.port && o.address == netip.IPv4Unspecified()
			})
		}
	}
	return out
}

// rules reads all those of the node. problem says what could not be read.
func (m Machine) rules(ctx context.Context) (out rules, problem string) {
	var failures []error
	note := func(err error) bool {
		if err != nil && !errors.Is(err, exec.ErrNotFound) {
			failures = append(failures, err)
		}
		return err == nil
	}
	found := false
	var known []string // tables that nft also shows
	for _, c := range []struct {
		name, family string
		v6           bool
	}{{"iptables-save", "ip", false}, {"ip6tables-save", "ip6", true}} {
		text, err := m.Run(ctx, c.name)
		if !note(err) {
			continue
		}
		found = true
		for _, t := range readTables(text, c.v6) {
			out, known = append(out, t), append(known, c.family+" "+t.name)
		}
		// The rules of the old iptables are apart.
		if names, err := os.ReadFile(filepath.Join(m.Root, "proc/net", c.family+"_tables_names")); err == nil && len(bytes.TrimSpace(names)) > 0 {
			old, _ := strings.CutSuffix(c.name, "-save")
			if text, err = m.Run(ctx, old+"-legacy-save"); note(err) {
				out = append(out, readTables(text, c.v6)...)
			}
		}
	}
	text, err := m.Run(ctx, "nft", "--json", "list", "ruleset")
	if note(err) {
		found = true
		more, err := readNFT(text, known)
		if note(err) {
			out = append(out, more...)
		}
	}
	if !found && len(failures) == 0 {
		return nil, "neither nft nor iptables is there to tell the rules"
	}
	if err := errors.Join(failures...); err != nil {
		problem = strings.ReplaceAll(err.Error(), "\n", "; ")
	}
	return out, problem
}

// anyPort is one that no rule names: nothing uses it.
const anyPort = 61_003

func (m Machine) firewall(r rules, all []Link, problem string) Firewall {
	out := Firewall{Problem: problem}
	for _, l := range all {
		if l.Kind != Card {
			continue
		}
		for _, a := range l.Addresses {
			p := packet{v6: a.Addr().Is6(), protocol: "tcp", port: anyPort, to: a.Addr(), public: true, in: l.Name}
			v := r.at(prerouting, p).with(r.at(input, p))
			at := &out.V4
			if p.v6 {
				at = &out.V6
			}
			if *at == "" || *at == Open {
				*at = v
			}
		}
	}
	settings, _ := os.ReadFile(filepath.Join(m.Root, "etc/ufw/ufw.conf")) //nolint:gosec // a setting of the node
	switch {
	case r.has("ufw-user-input") || strings.Contains(string(settings), "ENABLED=yes"):
		out.Manager = UFW
	case slices.ContainsFunc(r, func(t *table) bool { return t.name == "inet firewalld" }):
		out.Manager = Firewalld
	case out.V4.protects() || out.V6.protects():
		out.Manager = IPTables
		if slices.ContainsFunc(r, func(t *table) bool { // nft names the family too
			return strings.Contains(t.name, " ") && slices.ContainsFunc(t.base(input), func(c *chain) bool { return c.refuse || len(c.steps) > 0 })
		}) {
			out.Manager = NFTables
		}
	case len(settings) > 0:
		out.Manager = UFW
	}
	return out
}

func (t *table) base(h hook) []*chain {
	var out []*chain
	for _, c := range t.chains {
		if c.hook == h && !c.turns {
			out = append(out, c)
		}
	}
	return out
}

// judge says from where a port can be reached.
type judge struct {
	rules  rules
	links  []Link
	unsure bool
}

// leads gives the interface that an address is behind.
func (j judge) leads(a netip.Addr) string {
	best, bits := "", -1
	for _, l := range j.links {
		for _, r := range l.Addresses {
			if r.Contains(a) && r.Bits() > bits {
				best, bits = l.Name, r.Bits()
			}
		}
	}
	return best
}

func (j judge) port(s listener, o owner) Port {
	out := Port{
		Protocol: s.protocol, Port: s.port, Addresses: []string{s.address.String()},
		Program: o.program, Unit: o.unit, Container: o.container, Zone: Node,
	}
	shut := false // something closes what would be reached without it
	for _, l := range j.links {
		if s.link != 0 && s.link == l.index {
			out.Link = l.Name
		}
		if l.Kind == Inner || s.link != 0 && s.link != l.index {
			continue
		}
		for _, r := range l.Addresses {
			a := r.Addr()
			switch {
			case s.address == netip.IPv4Unspecified() && a.Is6(), s.address == netip.IPv6Unspecified() && s.only6 && a.Is4():
				continue
			case !s.address.IsUnspecified() && s.address != a:
				continue
			}
			p := packet{v6: a.Is6(), protocol: s.protocol, port: s.port, to: a, near: r.Masked(), in: l.Name}
			zones := []Zone{Local}
			if l.Kind == Card && nodenet.IsPublic(a) {
				zones = append(zones, Internet)
			}
			for _, zone := range zones {
				p.public = zone == Internet
				v, to := j.rules.judge(p, j.leads)
				way := Here
				if to.IsValid() {
					out.To, way = to.String(), Sent
				}
				if a.Is6() {
					out.In6 = max(out.In6, way)
				} else {
					out.In4 = max(out.In4, way)
				}
				if v == Closed {
					shut = true
					continue
				}
				partly := v == Partly || j.unsure
				if zone.Rank() > out.Zone.Rank() {
					out.Zone, out.Partly = zone, partly
				} else if zone == out.Zone {
					out.Partly = out.Partly && partly
				}
			}
		}
	}
	out.Filtered = shut && out.Zone == Node
	return out
}
