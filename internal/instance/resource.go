package instance

import (
	"net/netip"
	"slices"
	"time"
)

// NetworkKind says what the instances of a network can reach.
type NetworkKind string

// The kinds of networks VirtualFleet makes. Another one has no kind.
const (
	NAT      NetworkKind = "nat"      // the Internet, through the node
	Isolated NetworkKind = "isolated" // each other, and the node
	Bridge   NetworkKind = "bridge"   // the local network, as one more device
)

// NetworkSpec is what the user asked for.
type NetworkSpec struct {
	Kind NetworkKind `json:"kind"`
	// Range is the addresses of a network, such as 10.84.1.0/24. For the
	// containers of a bridge, those of the local network that they may take.
	Range string `json:"range,omitempty"`
	// Range6 is its IPv6 addresses. The node hides a private range behind its own
	// address, and routes a public one: its instances are then on the Internet.
	Range6 string `json:"range6,omitempty"`
	// Interface is the network card of the node that a bridge uses.
	Interface string `json:"interface,omitempty"`
	OnBridge  bool   `json:"on_bridge,omitempty"` // the interface is a bridge of the node
	// Subnet and Gateway are those of the local network, for the containers of a
	// bridge. The server finds them.
	Subnet  string `json:"subnet,omitempty"`
	Gateway string `json:"gateway,omitempty"`
}

// Network is a virtual network of an engine.
type Network struct {
	Engine  Engine      `json:"engine"`
	Name    string      `json:"name"`
	ID      string      `json:"id,omitempty"` // VirtualFleet's, when it carries its marker
	Driver  string      `json:"driver,omitempty"`
	Kind    NetworkKind `json:"kind,omitempty"`
	Subnets []string    `json:"subnets,omitempty"`
	// Interface is the network card of the node that a bridge uses.
	Interface string   `json:"interface,omitempty"`
	OnBridge  bool     `json:"on_bridge,omitempty"` // the interface is a bridge of the node
	Project   string   `json:"project,omitempty"`
	Default   bool     `json:"default,omitempty"` // for the instances that name none
	Members   []Member `json:"members,omitempty"`
}

// Member is an instance on a network, running or not.
type Member struct {
	Kind    Kind   `json:"kind"`
	Name    string `json:"name"`
	Address string `json:"address,omitempty"` // when it runs, and the engine knows it
}

// VolumeKind says what a volume holds.
type VolumeKind string

// The kinds of volumes.
const (
	VolumeData  VolumeKind = "volume" // of containers
	VolumeDisk  VolumeKind = "disk"   // of a VM
	VolumeISO   VolumeKind = "iso"
	VolumeImage VolumeKind = "image" // kept for new VMs
)

// Volume is a container volume or a VM disk.
type Volume struct {
	Engine   Engine     `json:"engine"`
	Name     string     `json:"name"`
	Pool     string     `json:"pool,omitempty"`
	Kind     VolumeKind `json:"kind"`
	Capacity int64      `json:"capacity,omitempty"` // the most it can hold, 0 without a limit
	Used     *int64     `json:"used,omitempty"`     // what it takes, nil when it is not known yet
	Project  string     `json:"project,omitempty"`
	Owner    string     `json:"owner,omitempty"`   // the ID of the instance it was made for
	UsedBy   []string   `json:"used_by,omitempty"` // instances, running or not
	Base     bool       `json:"base,omitempty"`    // others only hold their differences with it
}

// VolumesDir is the directory of a pool where the container volumes are, each in a
// directory of its own. It is not a disk, although libvirt lists it (ADR-0038).
const VolumesDir = "virtualfleet-volumes"

// VolumePlace is where a container volume keeps its files.
type VolumePlace struct {
	Name string `json:"name"`
	Pool string `json:"pool,omitempty"`
	Path string `json:"path,omitempty"` // empty where docker keeps its own
}

// Pool is where libvirt keeps volumes.
type Pool struct {
	Name      string `json:"name"`
	ID        string `json:"id,omitempty"`   // libvirt's, and VirtualFleet's when it made the pool
	Path      string `json:"path,omitempty"` // empty unless it is a directory of the node
	Active    bool   `json:"active"`
	Capacity  int64  `json:"capacity,omitempty"`
	Available int64  `json:"available,omitempty"`
	Volumes   int    `json:"volumes"`
	Default   bool   `json:"default,omitempty"` // for the disks that name none
}

// StoredImage is an image that the node keeps.
type StoredImage struct {
	Kind      Kind      `json:"kind"`
	ID        string    `json:"id"`              // the engine's
	Name      string    `json:"name,omitempty"`  // empty once another version took it
	Title     string    `json:"title,omitempty"` // VM only
	Version   string    `json:"version"`         // the start of its checksum
	Also      []string  `json:"also,omitempty"`  // other versions with the same content
	Verified  bool      `json:"verified,omitempty"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at,omitzero"`
	UsedBy    []string  `json:"used_by,omitempty"` // instances, running or not
	Old       bool      `json:"old,omitempty"`     // the node also has a newer version
}

// Link is a network card of the node, or a bridge that holds one.
type Link struct {
	Name      string   `json:"name"`
	Addresses []string `json:"addresses,omitempty"` // with their prefix, IPv4 only
	Gateway   string   `json:"gateway,omitempty"`
	Bridge    bool     `json:"bridge,omitempty"`
	Wireless  bool     `json:"wireless,omitempty"` // it only lets the node itself through
}

// Links is how the node is connected.
type Links struct {
	Links []Link `json:"links,omitempty"`
	// Ranges is every range that the node already reaches, whoever set it up.
	Ranges []string `json:"ranges,omitempty"`
	// Forwards6 says that the node already passes IPv6 on between its networks.
	Forwards6 bool `json:"forwards6,omitempty"`
	// Fragile6 is the card that would lose its way to the Internet in IPv6 if the
	// node began to.
	Fragile6 string `json:"fragile6,omitempty"`
}

// PublicRange says whether the Internet can reach the addresses of a range.
func PublicRange(text string) bool {
	p, err := netip.ParsePrefix(text)
	return err == nil && p.Addr().Is6() && p.Addr().IsGlobalUnicast() && !p.Addr().IsPrivate()
}

// Direct says whether the instances of a network may be reached without going
// through the node or its ports.
func (n Network) Direct() bool {
	return n.Kind == Bridge || slices.ContainsFunc(n.Subnets, PublicRange)
}
