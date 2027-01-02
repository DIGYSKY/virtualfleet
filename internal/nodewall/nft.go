package nodewall

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/roothelper"
)

// nftables holds a table of ours, and touches no other: what other programs refuse is
// refused, whatever we accept. With another driver, the table only has what concerns the
// ports that containers publish, which iptables sends on before the rules of the node.
type nftables struct{}

const (
	nftTable  = "inet virtualfleet_node"
	nftFile   = "rules.nft"
	nftConfig = "nftables.json"
	nftEmpty  = "table " + nftTable + "\ndelete table " + nftTable + "\n" // whether it exists or not

	logBlock = "VF BLOCK"
	logAllow = "VF ALLOW"
	rate     = "limit rate 3/minute burst 10 packets"
)

func (nftables) name() string { return "nftables" }
func (nftables) pack() string { return "nftables" }

func (nftables) can() Capabilities {
	return Capabilities{
		Protocols: []string{"tcp", "udp", "icmp", "ah", "esp", "gre", "igmp"},
		Logging:   []string{"off", "low", "medium"}, Redirects: true,
	}
}

func (d nftables) supports(r Rule) error {
	if r.Foreign != "" {
		return errors.New("this rule is one of UFW")
	}
	if r.App != "" {
		return errors.New("only UFW knows applications")
	}
	return supports(d.can(), d.name(), r)
}

func (nftables) installed(n Node) bool { return n.has("nft") }

func (nftables) files() []string { return nil } // those of StateDir, which the helper keeps

func (nftables) read(n Node) (Config, error) {
	c := Config{Driver: "nftables", Logging: "low", Defaults: Defaults{In: Deny, Out: Allow, Forward: Deny, Published: Allow}}
	return c, roothelper.Load(filepath.Join(n.State, nftConfig), &c)
}

func (d nftables) write(_ context.Context, n Node, c Config) error {
	if c.Driver == d.name() {
		if !d.installed(n) {
			return errors.New("nft is not installed on this node: install the package nftables")
		}
		if err := roothelper.SaveJSON(filepath.Join(n.State, nftConfig), c, 0o600); err != nil {
			return err
		}
	}
	script := render(c)
	path := filepath.Join(n.State, nftFile)
	if script == "" {
		return roothelper.Erase(path)
	}
	if !d.installed(n) {
		return errors.New("the rules of the ports that containers publish need nft: install the package nftables")
	}
	return roothelper.Save(path, []byte(script), 0o600, 0)
}

func (d nftables) load(ctx context.Context, n Node) error {
	if !d.installed(n) {
		return nil
	}
	var script string
	if data, err := (Node{Root: n.State}).text(nftFile); err != nil {
		return err
	} else if script = data; script == "" {
		script = nftEmpty
	}
	_, err := n.Run(ctx, script, "nft", "--file", "-")
	return err
}

// listed is the table as the node has it, without what moves by itself.
func (nftables) listed(ctx context.Context, n Node) string {
	text, err := n.Run(ctx, "", "nft", "--stateless", "--terse", "list", "table", "inet", "virtualfleet_node")
	if err != nil {
		return ""
	}
	return text
}

// script builds the table.
type script struct {
	sets, chain strings.Builder
	limits      int
	logging     string
}

func (s *script) line(words ...string) {
	s.chain.WriteString("\t\t")
	first := true
	for _, w := range words {
		if w == "" {
			continue
		}
		if !first {
			s.chain.WriteByte(' ')
		}
		s.chain.WriteString(w)
		first = false
	}
	s.chain.WriteByte('\n')
}

func logAs(prefix string) string { return rate + ` log prefix "[` + prefix + `] "` }

// refuse ends a rule that stops what it matches.
func (s *script) refuse(match string, a Action) {
	if a == Reject {
		s.line(match, "meta l4proto tcp reject with tcp reset")
		s.line(match, "reject")
		return
	}
	s.line(match, "drop")
}

// fallback is the end of a chain.
func (s *script) fallback(match string, a Action) {
	if a.Passes() {
		if s.logging == "medium" {
			s.line(match, logAs(logAllow))
		}
		s.line(match, "accept")
		return
	}
	if s.logging != "off" {
		s.line(match, logAs(logBlock))
	}
	s.refuse(match, a)
}

func set(ports string) string {
	list, _ := ParsePorts(ports)
	words := make([]string, 0, len(list))
	for _, r := range list {
		words = append(words, strings.ReplaceAll(r.String(), ":", "-"))
	}
	if len(words) == 1 {
		return words[0]
	}
	return "{ " + strings.Join(words, ", ") + " }"
}

func layer(protocol string) string {
	switch protocol {
	case "":
		return ""
	case "icmp":
		return "meta l4proto { icmp, ipv6-icmp }"
	}
	return "meta l4proto " + protocol
}

func address(side, text string) string {
	p, _ := ParseNetwork(text)
	if !p.IsValid() {
		return ""
	}
	if p.Addr().Is4() {
		return "ip " + side + " " + text
	}
	return "ip6 " + side + " " + text
}

// match is what a rule looks at. published is for what goes to a container: the port and
// the address are those of the node, before docker changed them.
func (r Rule) match(published bool) string {
	var words []string
	add := func(text string) {
		if text != "" {
			words = append(words, text)
		}
	}
	switch r.Family {
	case IPv4:
		add("meta nfproto ipv4")
	case IPv6:
		add("meta nfproto ipv6")
	}
	if r.Enter != "" {
		add(`iifname "` + r.Enter + `"`)
	}
	if r.Leave != "" {
		add(`oifname "` + r.Leave + `"`)
	}
	add(address("saddr", r.From))
	if to := address("daddr", r.To); to != "" && published {
		add("ct original " + to)
	} else {
		add(to)
	}
	if r.Protocol == "" && (r.Ports != "" || r.SourcePorts != "") {
		add("meta l4proto { tcp, udp }")
	}
	add(layer(r.Protocol))
	if r.SourcePorts != "" {
		add("th sport " + set(r.SourcePorts))
	}
	if r.Ports != "" {
		if published {
			add("ct original proto-dst " + set(r.Ports))
		} else {
			add("th dport " + set(r.Ports))
		}
	}
	return strings.Join(words, " ")
}

func (s *script) rule(r Rule, published bool) {
	match := r.match(published)
	if r.Log != "" {
		prefix := logBlock
		if r.Action.Passes() {
			prefix = logAllow
		}
		s.line(match, logAs(prefix))
	}
	switch r.Action {
	case Allow:
		s.line(match, "accept")
	case Limit:
		s.limits++
		for _, f := range []struct {
			family      Family
			name, field string
		}{{IPv4, "ipv4_addr", "ip saddr"}, {IPv6, "ipv6_addr", "ip6 saddr"}} {
			if r.Family != Both && r.Family != f.family {
				continue
			}
			name := fmt.Sprintf("limit%d_%s", s.limits, f.family)
			fmt.Fprintf(&s.sets, "\tset %s {\n\t\ttype %s\n\t\tsize 65535\n\t\tflags dynamic,timeout\n\t\ttimeout 1m\n\t}\n", name, f.name)
			s.line(match, "update @"+name, "{", f.field, "limit rate over 12/minute burst 6 packets }", "reject")
		}
		s.line(match, "accept")
	default:
		s.refuse(match, r.Action)
	}
}

// render writes the whole table, or nothing when there is nothing to do.
func render(c Config) string {
	if !c.Enabled {
		return ""
	}
	s := &script{logging: c.Logging}
	whole := c.Driver == (nftables{}).name()
	if !whole && s.logging != "off" {
		s.logging = "low"
	}
	rules := func(d Direction, published bool) {
		for _, r := range c.Rules {
			if r.Disabled || r.Foreign != "" || r.Direction != d {
				continue
			}
			if r.Log == LogAll { // the rest of the connection does not come here
				r.Log = LogNew
			}
			s.rule(r, published)
		}
	}
	chain := func(text string) { s.chain.WriteString("\tchain " + text + " {\n") }
	end := func() { s.chain.WriteString("\t}\n") }

	if whole {
		redirects(s, c.Redirects)
		chain("input")
		s.line("type filter hook input priority filter - 5; policy accept;")
		s.line("ct state established,related accept")
		s.line(`iifname "lo" accept`)
		s.line("ct state invalid drop")
		essentials(s)
		s.line("udp sport 67 udp dport 68 accept")
		// What the VMs ask to the node, which gives them their addresses and names.
		s.line(`iifname "virbr*" meta l4proto { tcp, udp } th dport 53 accept`)
		s.line(`iifname "virbr*" udp dport { 67, 547 } accept`)
		s.line("ct status dnat accept") // a redirection to a port of the node
		rules(In, false)
		s.fallback("", c.Defaults.In)
		end()
		chain("output")
		s.line("type filter hook output priority filter - 5; policy accept;")
		s.line("ct state established,related accept")
		s.line(`oifname "lo" accept`)
		essentials(s)
		s.line("udp sport 68 udp dport 67 accept")
		s.line(`oifname { "virbr*", "docker*", "br-*" } accept`)
		rules(Out, false)
		s.fallback("", c.Defaults.Out)
		end()
	}
	chain("forward")
	s.line("type filter hook forward priority filter - 5; policy accept;")
	s.line("ct state established,related accept")
	if whole {
		for _, r := range c.Redirects {
			if to, port, err := r.target(); err == nil && to.IsValid() && !r.Disabled {
				s.line("ct status dnat", address("daddr", to.String()), "meta l4proto", r.Protocol, fmt.Sprintf("th dport %d ct original proto-dst %d accept", port, r.Port))
			}
		}
	}
	s.line("ct status dnat jump published")
	if whole {
		rules(Forward, false)
		// Docker, libvirt and VirtualFleet decide for their own networks.
		s.line(`meta iifkind "bridge" accept`)
		s.line(`meta oifkind "bridge" accept`)
		s.fallback("", c.Defaults.Forward)
	}
	end()
	chain("published")
	rules(In, true)
	if !c.Defaults.In.Passes() {
		var named []Rule
		for _, r := range c.Rules {
			if n := (Rule{Family: r.Family, Protocol: r.Protocol, Ports: r.Ports}); r.guards() && !slices.Contains(named, n) {
				named = append(named, n)
				s.fallback(n.match(true), c.Defaults.In)
			}
		}
	}
	s.fallback("", cmp.Or(c.Defaults.Published, Allow))
	end()

	return nftEmpty + "table " + nftTable + " {\n" + s.sets.String() + s.chain.String() + "}\n"
}

// essentials are what a network needs to work at all.
func essentials(s *script) {
	s.line("icmpv6 type { nd-router-solicit, nd-router-advert, nd-neighbor-solicit, nd-neighbor-advert, packet-too-big, time-exceeded, parameter-problem, destination-unreachable, mld-listener-query, mld-listener-report, mld-listener-done, mld2-listener-report } accept")
	s.line("icmp type { destination-unreachable, time-exceeded, parameter-problem } accept")
	s.line("ip6 saddr fe80::/10 udp sport { 546, 547 } udp dport { 546, 547 } accept")
}

func redirects(s *script, list []Redirect) {
	if len(list) == 0 {
		return
	}
	s.chain.WriteString("\tchain turned {\n")
	s.line("type nat hook prerouting priority dstnat - 5; policy accept;")
	var away []string
	for _, r := range list {
		to, port, err := r.target()
		if r.Disabled || err != nil {
			continue
		}
		enter := ""
		if r.Enter != "" {
			enter = `iifname "` + r.Enter + `"`
		}
		match := []string{enter, address("saddr", r.From), "fib daddr type local", "meta l4proto", r.Protocol, fmt.Sprintf("th dport %d", r.Port)}
		if !to.IsValid() {
			s.line(append(match, fmt.Sprintf("redirect to :%d", port))...)
			continue
		}
		family, name := "ip", "ipv4"
		where := fmt.Sprintf("%s:%d", to, port)
		if to.Is6() {
			family, name, where = "ip6", "ipv6", fmt.Sprintf("[%s]:%d", to, port)
		}
		s.line(append([]string{"meta nfproto " + name}, append(match, "dnat", family, "to", where)...)...)
		away = append(away, fmt.Sprintf("ct status dnat %s meta l4proto %s th dport %d ct original proto-dst %d masquerade", address("daddr", to.String()), r.Protocol, port, r.Port))
	}
	s.chain.WriteString("\t}\n")
	if len(away) > 0 {
		// The other machine answers to the node, whatever its own route is.
		s.chain.WriteString("\tchain back {\n")
		s.line("type nat hook postrouting priority srcnat - 5; policy accept;")
		for _, line := range away {
			s.line(line)
		}
		s.chain.WriteString("\t}\n")
	}
}
