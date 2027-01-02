package nodewall

import "net/netip"

// Packet is the first one of a connection.
type Packet struct {
	Direction Direction
	From, To  netip.Addr // not valid when it may be anybody
	V6        bool
	Protocol  string
	Port      uint16
	Enter     string // the interface, when it is known
	// Published says that a container answers, behind a port of the node.
	Published bool
}

// Verdict is what a firewall does with a packet.
type Verdict struct {
	Passes bool
	// Partly says that it depends on who sends it.
	Partly bool
}

type match int

const (
	no match = iota
	some
	yes
)

func within(network string, a netip.Addr, everybody bool) match {
	p, _ := ParseNetwork(network)
	switch {
	case !p.IsValid():
		return yes
	case everybody:
		return some
	case p.Contains(a):
		return yes
	}
	return no
}

func (r Rule) matches(p Packet) match {
	if r.Disabled || r.Foreign != "" || r.Direction != p.Direction || r.Protocol != "" && r.Protocol != p.Protocol {
		return no
	}
	if r.Family == IPv4 && p.V6 || r.Family == IPv6 && !p.V6 {
		return no
	}
	ports, _ := ParsePorts(r.Ports)
	if !holds(ports, p.Port) {
		return no
	}
	out := min(within(r.From, p.From, !p.From.IsValid()), within(r.To, p.To, !p.To.IsValid()))
	if r.SourcePorts != "" {
		out = min(out, some)
	}
	for _, name := range []string{r.Enter, r.Leave} {
		if name != "" && name != p.Enter {
			if p.Enter != "" {
				return no
			}
			out = min(out, some)
		}
	}
	return out
}

// Decide says what the rules do with a packet, those of other programs apart.
func (c Config) Decide(p Packet) Verdict {
	if !c.Enabled {
		return Verdict{Passes: true}
	}
	fallback := c.Defaults.In
	switch {
	case p.Direction == Out:
		fallback = c.Defaults.Out
	case p.Direction == Forward:
		fallback = c.Defaults.Forward
	case p.Published && !c.names(p):
		fallback = c.Defaults.Published
	}
	passed, stopped := false, false
	for _, r := range c.Rules {
		m := r.matches(p)
		if m == no {
			continue
		}
		if r.Action.Passes() {
			passed = true
		} else {
			stopped = true
		}
		if m == yes {
			return Verdict{Passes: passed, Partly: passed && stopped}
		}
	}
	if fallback.Passes() {
		passed = true
	} else {
		stopped = true
	}
	return Verdict{Passes: passed, Partly: passed && stopped}
}

// names says whether a rule that lets in names the port: others are then refused there,
// as they are for a port of the node.
func (c Config) names(p Packet) bool {
	for _, r := range c.Rules {
		if r.guards() && (r.Family == Both || (r.Family == IPv6) == p.V6) && (r.Protocol == "" || r.Protocol == p.Protocol) {
			if ports, _ := ParsePorts(r.Ports); holds(ports, p.Port) {
				return true
			}
		}
	}
	return false
}

// guards says whether a rule lets some come to a port, which closes it to the others.
func (r Rule) guards() bool {
	return !r.Disabled && r.Foreign == "" && r.Direction == In && r.Ports != "" && r.Action.Passes()
}
