// Package nodeguard says what the node is exposed to: the ports that programs listen on,
// what its firewalls do with them, and from where they can be reached (ADR-0068).
//
// The names of the programs of other accounts, and some of the rules, are only for root. A
// small service looks, for the time of a question, and the server asks it through a socket
// that no other account may open. It changes nothing.
package nodeguard

import (
	"net/netip"
)

// Socket is where the two programs meet.
const Socket = "/run/virtualfleet-security.sock"

// Order is what the server asks from the helper.
type Order struct {
	Op Op `json:"op"`
}

// Op is one of the only things that the helper does.
type Op string

// OpLook asks for the State.
const OpLook Op = "look"

// Answer is what the helper says.
type Answer struct {
	State State  `json:"state"`
	Error string `json:"error,omitempty"`
}

// Zone is how far away someone can be and still reach a port.
type Zone string

// The zones, from the nearest.
const (
	Node     Zone = "node"     // the node itself, and the instances on its own networks
	Local    Zone = "local"    // the local network, or a VPN
	Internet Zone = "internet" // everybody
)

// Rank orders the zones, from 0 for the node itself.
func (z Zone) Rank() int {
	switch z {
	case Internet:
		return 2
	case Local:
		return 1
	default:
		return 0
	}
}

// Verdict is what the firewalls do with what comes in.
type Verdict string

// The verdicts.
const (
	Open   Verdict = "open"
	Closed Verdict = "closed"
	Partly Verdict = "partly" // it depends on who comes, or on what cannot be told
)

func (v Verdict) protects() bool { return v == Closed || v == Partly }

// Active says whether it stops something.
func (f Firewall) Active() bool { return f.V4.protects() || f.V6.protects() }

// State is what the node is exposed to.
type State struct {
	Ports    []Port   `json:"ports"`
	Links    []Link   `json:"links"`
	Firewall Firewall `json:"firewall"`
	// Nameless says that the programs are not known: whoever looked is not root.
	Nameless bool `json:"nameless,omitempty"`
}

// Port is a port that something answers on.
type Port struct {
	Protocol  string   `json:"protocol"` // tcp or udp
	Port      uint16   `json:"port"`
	Addresses []string `json:"addresses"` // "0.0.0.0" and "::" are all those of the node
	// Link is the only interface where it answers, when there is one.
	Link      string `json:"link,omitempty"`
	Program   string `json:"program,omitempty"`   // empty when it is not known
	Unit      string `json:"unit,omitempty"`      // the service of systemd that runs it
	Container string `json:"container,omitempty"` // the ID of the one that runs it
	// To is where the node sends what comes in, such as a container.
	To string `json:"to,omitempty"`
	// In4 and In6 say how what comes from elsewhere gets in, for each version of IP: Docker
	// may send one to the container, and answer the other with a program of the node.
	In4 Way `json:"in4,omitempty"`
	In6 Way `json:"in6,omitempty"`

	Zone Zone `json:"zone"`
	// Partly says that not everybody of the zone may reach it, or that it is not sure.
	Partly bool `json:"partly,omitempty"`
	// Filtered says that a firewall closes it to others, who could reach it otherwise.
	Filtered bool `json:"filtered,omitempty"`
}

// Way says how a packet reaches who answers.
type Way string

// The ways. Without any, nobody from elsewhere gets there.
const (
	Here Way = "here" // a program of the node
	Sent Way = "sent" // sent on, to a container or to a VM
)

// LinkKind says what an interface of the node leads to.
type LinkKind string

// The kinds of interfaces.
const (
	Card  LinkKind = "card"  // out of the node
	VPN   LinkKind = "vpn"   // idem, through a tunnel
	Inner LinkKind = "inner" // the networks that only exist in the node
)

// Link is an interface of the node.
type Link struct {
	Name      string         `json:"name"`
	Kind      LinkKind       `json:"kind"`
	Addresses []netip.Prefix `json:"addresses"`

	index int
}

// The programs that hold the rules, as far as VirtualFleet knows them.
const (
	UFW       = "ufw"
	Firewalld = "firewalld"
	NFTables  = "nftables"
	IPTables  = "iptables"
)

// Firewall is what protects the node itself.
type Firewall struct {
	// Manager is the program that holds the rules, even when it is off. Empty when there is
	// none.
	Manager string `json:"manager,omitempty"`
	// V4 and V6 are what happens to what comes in from the Internet to a port that no rule
	// names. They are empty when the node has no address of that kind.
	V4 Verdict `json:"v4,omitempty"`
	V6 Verdict `json:"v6,omitempty"`
	// Problem says why the rules cannot be read.
	Problem string `json:"problem,omitempty"`
}
