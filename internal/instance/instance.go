// Package instance holds the vocabulary shared by every layer: what an instance
// is, what is wanted and what an engine reports. It is plain data, so that it
// can cross a network between the server and an agent (ADR-0002).
package instance

import (
	"net/netip"
	"slices"
	"strings"
	"time"
)

// Kind is the type of an instance.
type Kind string

// The kinds of instances.
const (
	VM        Kind = "vm"
	Container Kind = "ctr"
)

// Engine is a program that runs instances.
type Engine string

// The supported engines.
const (
	Docker  Engine = "docker"
	Libvirt Engine = "libvirt"
)

// EngineOf returns the engine that runs instances of a kind.
func EngineOf(k Kind) Engine {
	if k == VM {
		return Libvirt
	}
	return Docker
}

// State is what an instance is doing.
type State string

// The states of an instance.
const (
	Creating   State = "creating"
	Running    State = "running"
	Paused     State = "paused"
	Restarting State = "restarting"
	Stopping   State = "stopping"
	Stopped    State = "stopped"
	Failed     State = "failed"
	Absent     State = "absent"  // known to VirtualFleet, missing from its engine
	Unknown    State = "unknown" // the engine does not answer
)

// A name such as domotique/mqtt is the one of an instance inside another.
const separator = "/"

// JoinName gives the full name of an instance inside another.
func JoinName(parent, name string) string { return parent + separator + name }

// SplitName separates the name of the parent, empty on the node, from the one
// that the engine knows.
func SplitName(full string) (parent, name string) {
	if parent, name, inside := strings.Cut(full, separator); inside {
		return parent, name
	}
	return "", full
}

// Parent is an instance whose own engines VirtualFleet uses.
type Parent struct {
	Target Managed `json:"target"`
	Inside []Kind  `json:"inside"` // what it runs
}

// DefaultGroup is the group of an instance created without one.
const DefaultGroup = "default"

// Marker is what VirtualFleet writes on the resources it creates (ADR-0008).
type Marker struct {
	ID    string `json:"id"`
	Group string `json:"group"`
}

// Observed is an instance as its engine reports it.
type Observed struct {
	// Parent is the ID of the managed instance that it runs in, empty on the node.
	// Name then starts with the one of the parent.
	Parent    string    `json:"parent,omitempty"`
	Kind      Kind      `json:"kind"`
	EngineID  string    `json:"engine_id"`
	Name      string    `json:"name"`
	Marker    *Marker   `json:"marker,omitempty"` // nil when VirtualFleet did not create it
	State     State     `json:"state"`
	Project   string    `json:"project,omitempty"` // Docker Compose project
	Image     string    `json:"image,omitempty"`
	VCPU      float64   `json:"vcpu,omitempty"`      // 0 means no limit
	Memory    int64     `json:"memory,omitempty"`    // bytes, 0 means no limit
	Addresses []string  `json:"addresses,omitempty"` // that the node knows by itself, IPv4 first
	MACs      []string  `json:"macs,omitempty"`      // of the network cards of a VM
	Ports     []Port    `json:"ports,omitempty"`
	CreatedAt time.Time `json:"created_at,omitzero"`
	Health    Health    `json:"health,omitempty"`    // empty without a health check
	Restarts  int       `json:"restarts,omitempty"`  // by the restart policy, since the last start
	LastExit  *Exit     `json:"last_exit,omitempty"` // nil while a container runs, and for a VM
	Crashed   bool      `json:"crashed,omitempty"`   // a VM that did not end by itself
	Pending   bool      `json:"pending,omitempty"`   // some of its settings wait for the next start
	// NetworkOf is the engine ID of the container whose network it uses.
	NetworkOf string `json:"network_of,omitempty"`
	// NoNetwork says that it could not start, since that container did not run.
	NoNetwork bool `json:"no_network,omitempty"`
	// Power says what makes a container as strong as the root of its node, if anything does.
	Power Power `json:"power,omitempty"`
	// StartedAt is when a container last started, by the clock of its engine.
	StartedAt time.Time `json:"started_at,omitzero"`
	// Settings is nil when VirtualFleet does not manage it. It holds secrets: the values
	// of the variables.
	Settings *Actual `json:"settings,omitempty"`
}

// Health is what the health check of a container says.
type Health string

// The results of a health check.
const (
	Starting  Health = "starting"
	Healthy   Health = "healthy"
	Unhealthy Health = "unhealthy"
)

// Details is everything an engine knows about one instance.
type Details struct {
	Observed
	Restart  string       `json:"restart,omitempty"`
	Networks []Attachment `json:"networks,omitempty"`
	Mounts   []Mount      `json:"mounts,omitempty"`
	Usage    *Usage       `json:"usage,omitempty"` // nil unless running
	// User is the account of the image, when it is known. For a container, empty
	// means root.
	User string `json:"user,omitempty"`
	// Agent is the one that answers for the system of a VM that runs.
	Agent    GuestAgent    `json:"agent,omitempty"`
	Consoles []ConsoleMode `json:"consoles,omitempty"`
	// ReachesNode says that a terminal in this container opens the node.
	ReachesNode bool `json:"reaches_node,omitempty"`
}

// GuestAgent says whether the QEMU guest agent answers in a VM.
type GuestAgent string

// The states of a guest agent.
const (
	AgentReady  GuestAgent = "ready"
	AgentSilent GuestAgent = "silent" // the system does not run it
	AgentNone   GuestAgent = "none"   // the VM has no channel for it
)

// NoAgent says what to do when the guest agent of a VM does not answer.
func NoAgent(name string, agent GuestAgent) error {
	if agent == AgentNone {
		return Errorf(CodeNoAgent, "the VM %q has no channel to its guest agent: turn agent on, restart it, then install qemu-guest-agent in it", name)
	}
	return Errorf(CodeNoAgent, "the guest agent of the VM %q does not answer: install and start qemu-guest-agent in it, from its console, or wait for the end of its start", name)
}

// Exit says how the program of a container ended.
type Exit struct {
	Code        int       `json:"code"`
	OutOfMemory bool      `json:"out_of_memory,omitempty"`
	At          time.Time `json:"at"`
}

// LogSource is where a program wrote a line.
type LogSource string

// The sources of a line.
const (
	Stdout LogSource = "stdout"
	Stderr LogSource = "stderr"
)

// LogLine is one line written by the program of a container, or shown by the
// serial console of a VM.
type LogLine struct {
	Time   time.Time `json:"time,omitzero"` // unknown for a VM
	Source LogSource `json:"source"`
	Text   string    `json:"text"`
	// Position tells where a line without a time ends, to go on from there. It is
	// 0 for a line that is too old for that.
	Position int64 `json:"position,omitempty"`
}

// AllLines asks for everything the engine has kept.
const AllLines = -1

// LogOptions chooses which lines to read.
type LogOptions struct {
	Tail     int       `json:"tail"`               // how many of the latest lines, or AllLines
	After    time.Time `json:"after,omitzero"`     // every line after this one instead
	Position int64     `json:"position,omitempty"` // the same, for the lines without a time
	Follow   bool      `json:"follow"`             // then wait for new ones, until the program ends
}

// Attachment is the link between an instance and a network.
type Attachment struct {
	Network string `json:"network"`
	Address string `json:"address,omitempty"` // several are separated by ", "
	MAC     string `json:"mac,omitempty"`
	// Reserved is the address that the network keeps for this card, which the VM may
	// only take when it starts again. Fixed is the one that its system was given.
	Reserved string `json:"reserved,omitempty"`
	Fixed    string `json:"fixed,omitempty"`
}

// SortAddresses puts the IPv4 addresses first: every node has one, and what leads
// to an instance uses the first. It leaves out what is not an address of a network,
// and zones: they hold any text, that a VM may choose.
func SortAddresses(list []string) []string {
	var found []netip.Addr
	for _, text := range list {
		if ip, err := netip.ParseAddr(text); err == nil && ip.Zone() == "" && ip.IsGlobalUnicast() && !slices.Contains(found, ip) {
			found = append(found, ip)
		}
	}
	slices.SortFunc(found, netip.Addr.Compare) // by family, then by value
	var out []string
	for _, ip := range found {
		out = append(out, ip.String())
	}
	return out
}

// Usage is what an instance consumes right now.
type Usage struct {
	CPUSeconds float64 `json:"cpu_seconds,omitempty"`
	Memory     int64   `json:"memory,omitempty"`
	Disk       int64   `json:"disk,omitempty"`
}

// Port publishes a container port on the host.
type Port struct {
	HostIP    string `json:"host_ip,omitempty"` // every address when empty
	Host      uint16 `json:"host,omitempty"`    // chosen by the engine when 0
	Container uint16 `json:"container"`
	Protocol  string `json:"protocol"` // tcp or udp
}

// Mount gives an instance access to a volume or to a host directory.
type Mount struct {
	Source   string `json:"source,omitempty"` // volume name, or absolute host path
	Target   string `json:"target"`
	ReadOnly bool   `json:"read_only,omitempty"`
	Subpath  string `json:"subpath,omitempty"` // of the volume, all of it when empty
}

// Image is a suggestion for the image of a new instance.
type Image struct {
	Name        string `json:"name"`            // what Spec.Image takes
	Title       string `json:"title,omitempty"` // VM only
	Description string `json:"description,omitempty"`
	Official    bool   `json:"official,omitempty"` // containers only
	User        string `json:"user,omitempty"`     // VM only: the account it creates by itself
}

// EngineStatus says whether an engine can be used.
type EngineStatus struct {
	Engine    Engine `json:"engine"`
	Available bool   `json:"available"`
	Installed bool   `json:"installed"` // or it answers from elsewhere
	Version   string `json:"version,omitempty"`
	Error     string `json:"error,omitempty"`
}

// Action is a change to an instance.
type Action string

// The actions on an instance.
const (
	Create  Action = "create"
	Start   Action = "start"
	Stop    Action = "stop"
	Restart Action = "restart"
	Delete  Action = "delete"
	Change  Action = "change"  // of its settings
	Clone   Action = "clone"   // the creation of a copy
	Restore Action = "restore" // of what a drift changed

	Backup  Action = "backup"
	Recover Action = "recover" // the data of a backup, in place

	Snapshot     Action = "snapshot"
	Revert       Action = "revert" // to a snapshot
	DropSnapshot Action = "drop-snapshot"
)

// BackupMode says what happens to a container while its volumes are copied.
type BackupMode string

// The modes of a backup. A VM always runs meanwhile.
const (
	PauseMode BackupMode = "pause"
	StopMode  BackupMode = "stop"
	LiveMode  BackupMode = "live"
)

// InsideChanged is the action of an event about an instance whose own engines
// have started to answer, or have stopped.
const InsideChanged = "inside"

// Event says that something happened to an instance in its engine.
type Event struct {
	Time   time.Time `json:"time"`
	Kind   Kind      `json:"kind"`
	Name   string    `json:"name"`
	Action string    `json:"action"`
}
