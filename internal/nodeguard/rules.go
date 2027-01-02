package nodeguard

import (
	"net/netip"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/nodenet"
)

// answer says for whom a condition holds, among those who could send a packet.
type answer int

const (
	no    answer = iota
	some         // a few addresses, such as those that fail2ban refuses
	most         // all but a few
	maybe        // what the condition looks at is not known here
	yes
)

// not is the answer to the opposite condition.
func (a answer) not() answer {
	switch a {
	case no:
		return yes
	case some:
		return most
	case most:
		return some
	case yes:
		return no
	default:
		return maybe
	}
}

// and is for conditions that must all hold.
func (a answer) and(b answer) answer { return min(a, b, yes) }

// or is for conditions of which one is enough.
func (a answer) or(b answer) answer {
	switch {
	case a == yes || b == yes:
		return yes
	case a == no:
		return b
	case b == no:
		return a
	case a == maybe || b == maybe:
		return maybe
	default:
		return max(a, b)
	}
}

func sure(b bool) answer {
	if b {
		return yes
	}
	return no
}

// packet is the first one of a connection that someone opens.
type packet struct {
	v6       bool
	protocol string // tcp or udp
	port     uint16
	to       netip.Addr
	// public is for one that comes from anywhere on the Internet. Else it comes from near.
	public bool
	near   netip.Prefix
	in     string // the interface that it comes by
	out    string // the one that it leaves by, for what the node passes on
	turned bool   // a rule changed where it goes
	asked  uint16 // the port that it came for, before the node sent it elsewhere
}

// comesFrom says whether a packet comes from a range.
func (p packet) comesFrom(r netip.Prefix) answer {
	if r.Addr().Is6() != p.v6 {
		return no
	}
	r = r.Masked()
	if r.Bits() == 0 {
		return yes
	}
	if !p.public {
		switch {
		case !r.Overlaps(p.near) && nodenet.IsPublic(r.Addr()):
			return no
		case !r.Overlaps(p.near): // another private network, that a router or a VPN may lead here
			return some
		case r.Bits() <= p.near.Bits():
			return yes
		default:
			return some
		}
	}
	if !nodenet.IsPublic(r.Addr()) {
		return no
	}
	if wide := 8; r.Bits() < wide { // a good part of the Internet
		return maybe
	}
	return some
}

func (p packet) goesTo(r netip.Prefix) answer { return sure(r.Contains(p.to)) }

// matches compares the name of an interface with the one of a rule, which may end with a
// sign that stands for anything.
func matches(pattern, name, sign string) answer {
	if start, all := strings.CutSuffix(pattern, sign); all {
		return sure(strings.HasPrefix(name, start))
	}
	return sure(pattern == name)
}

// action is how a rule ends.
type action int

const (
	pass   action = iota // the next rule is for the same packet
	accept               // the other chains still see it
	drop
	back // to the chain that jumped here
	jump
	leap // as jump, without coming back
)

// step is a rule: a condition, and what happens then.
type step struct {
	when func(p packet) answer
	then action
	to   string // the chain of a jump
	// turn is where the packet is sent instead. Its port is 0 when it does not change, and
	// its address is not valid for the node itself.
	turn *netip.AddrPort
}

// turned is a port that the node sends elsewhere.
type turned struct {
	protocol string
	port     uint16
	on       netip.Addr // the only address of the node that it is about, if any
	v6       bool
}

type hook string

const (
	prerouting hook = "prerouting"
	input      hook = "input"
	forward    hook = "forward"
)

// chain is a list of rules. One that the kernel goes through by itself has a hook.
type chain struct {
	name   string
	steps  []step
	hook   hook
	turns  bool // it may only change where packets go
	refuse bool // what no rule decided about
}

// table holds chains that only see each other.
type table struct {
	name   string
	v4, v6 bool
	chains map[string]*chain
	turned []turned
}

func (t *table) sees(p packet) bool { return p.v6 && t.v6 || !p.v6 && t.v4 }

func (t *table) chain(name string) *chain {
	c, ok := t.chains[name]
	if !ok {
		c = &chain{name: name}
		t.chains[name] = c
	}
	return c
}

// rules is every table of the node.
type rules []*table

// walk follows packets through a chain. All that could happen is noted.
type walk struct {
	*table
	passes, drops bool
	turn          *netip.AddrPort
	left          int // steps, since chains that jump to each other may be many
}

const (
	maxDepth = 32
	maxSteps = 200_000
)

// through returns false when nothing comes out of the end of the chain.
func (w *walk) through(c *chain, p packet, depth int) bool {
	if depth > maxDepth {
		w.passes, w.drops = true, true
		return false
	}
	for _, s := range c.steps {
		if w.left--; w.left < 0 {
			w.passes, w.drops = true, true
			return false
		}
		m := s.when(p)
		if m == no {
			continue
		}
		switch s.then {
		case pass:
		case accept:
			if s.turn != nil && w.turn == nil {
				w.turn = s.turn
			}
			w.passes = true
		case drop:
			// That a few addresses are refused does not close a port.
			w.drops = w.drops || m != some
		case back:
			if m == yes {
				return true
			}
		case jump, leap:
			target, ok := w.chains[s.to]
			if !ok {
				continue
			}
			before := w.drops
			goes := w.through(target, p, depth+1)
			if m == some {
				w.drops = before
			}
			if m == yes && !goes {
				return false
			}
			if m == yes && s.then == leap {
				return true
			}
			continue
		}
		if m == yes && s.then != pass {
			return false
		}
	}
	return true
}

func (w *walk) base(c *chain, p packet) {
	w.left = maxSteps
	if !w.through(c, p, 0) {
		return
	}
	if c.refuse {
		w.drops = true
	} else {
		w.passes = true
	}
}

// at gives what the chains of a hook do together: a packet must pass them all.
func (r rules) at(h hook, p packet) Verdict {
	out := Open
	for _, t := range r {
		if !t.sees(p) {
			continue
		}
		for _, c := range t.chains {
			if c.hook != h || c.turns {
				continue
			}
			w := walk{table: t}
			w.base(c, p)
			switch {
			case w.drops && !w.passes:
				return Closed
			case w.drops:
				out = Partly
			}
		}
	}
	return out
}

// turns says where the node sends a packet instead of keeping it, if it does.
func (r rules) turns(p packet) *netip.AddrPort {
	for _, t := range r {
		if !t.sees(p) {
			continue
		}
		for _, c := range t.chains {
			if c.hook != prerouting || !c.turns {
				continue
			}
			w := walk{table: t}
			if w.base(c, p); w.turn != nil {
				return w.turn
			}
		}
	}
	return nil
}

// judge follows a packet to the program that it is for. leads gives the interface of the
// node that an address is behind. to is where it goes when it is not the node itself.
func (r rules) judge(p packet, leads func(netip.Addr) string) (v Verdict, to netip.AddrPort) {
	v = r.at(prerouting, p)
	if v == Closed {
		return v, to
	}
	last := input
	if turn := r.turns(p); turn != nil {
		p.turned, p.asked = true, p.port
		if turn.Port() != 0 {
			p.port = turn.Port()
		}
		if turn.Addr().IsValid() {
			p.to, p.out, last = turn.Addr(), leads(turn.Addr()), forward
			to = netip.AddrPortFrom(p.to, p.port)
		}
	}
	return v.with(r.at(last, p)), to
}

// with joins two verdicts that both count.
func (v Verdict) with(o Verdict) Verdict {
	switch {
	case v == Closed || o == Closed:
		return Closed
	case v == Partly || o == Partly:
		return Partly
	default:
		return Open
	}
}

// has says whether a chain has this name.
func (r rules) has(name string) bool {
	for _, t := range r {
		if _, ok := t.chains[name]; ok {
			return true
		}
	}
	return false
}
