// Package core holds the business rules of VirtualFleet. The API is its only client.
package core

import (
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// Ownership says whether VirtualFleet may change an instance (ADR-0008).
type Ownership string

// The kinds of ownership. Only managed instances may be written to.
const (
	Managed  Ownership = "managed"
	External Ownership = "external"
	Orphan   Ownership = "orphan" // marked by VirtualFleet, unknown to its state
)

// Instance merges what is wanted with what the engine reports.
type Instance struct {
	instance.Observed
	ID        string // empty unless managed
	Group     string // empty unless managed
	Ownership Ownership
	Drift     string // how reality differs from what was asked, if it does

	Origin string          // name of the instance that a replica copies
	Holder string          // name of the container whose network it uses
	Within string          // name of the instance that it runs in, empty on the node
	Runs   []instance.Kind // what VirtualFleet can create inside it

	Description string
	Tags        []string
	Protected   bool

	record    *store.Instance // nil unless managed
	parentOff bool            // it runs in an instance that is stopped
	changing  bool            // an operation is or was just under way
	doing     instance.Action // the one under way, if any
	actual    instance.State  // what the engine says, whatever is under way
	observed  instance.Observed
}

// InstanceDetails is everything known about one instance.
type InstanceDetails struct {
	Instance
	Wanted  instance.State // empty unless managed
	Details instance.Details
	// PasswordLogin says that the account of a VM has a password. Without one,
	// its consoles let nobody in.
	PasswordLogin bool
	Scripts       []store.Run    // what it ran when it was new
	Inside        []EngineInside // the engines that it runs, for VirtualFleet to use
	Spec          *instance.Spec // nil unless managed. It may hold secrets.
	Operations    []Operation    // most recent first
	Events        []Event        // most recent first
}

// InstanceList may be incomplete: Warnings names the engines that failed.
type InstanceList struct {
	Items    []Instance
	Warnings []string
}

// Filter selects instances. Empty fields match everything.
type Filter struct {
	Kind      instance.Kind
	Group     string
	Ownership Ownership
}

// CreateRequest asks for a new instance.
type CreateRequest struct {
	Name  string
	Kind  instance.Kind
	Group string
	Spec  instance.Spec
	// Password is for the account of a VM. It is never stored: see Spec.PasswordHash.
	Password string
	// Scripts names the scripts that a new VM runs, in this order, and Values gives
	// their values: two scripts that ask for the same one share it.
	Scripts []string
	Values  map[string]string

	runs     []store.Run
	group    store.Group
	parentID string // of the instance that its name says to create it in
	rollout  *instance.Rollout
	warnings []string
}

// ActionRequest asks for a change to an existing instance.
type ActionRequest struct {
	Name        string
	Kind        instance.Kind // only needed to tell two external instances apart
	Action      instance.Action
	Timeout     *time.Duration // before a stop is forced
	KeepVolumes bool           // for a deletion
	// Forget deletes it from the state of VirtualFleet only. It is for an instance inside
	// another one, whose engine does not answer and may never do again.
	Forget bool

	after    []string // the operations to wait for
	rollout  *instance.Rollout
	dropData string // the app whose data disk goes away too
}

// Plan lists what a request would do.
type Plan struct {
	Actions []string
	// Changes are the settings that would change, and Interrupts the running
	// instances that would stop for a while.
	Changes    []instance.Changed
	Interrupts []string
	// Unlisted says that others may be touched: an engine inside does not answer.
	Unlisted bool
	// Volumes are those that VirtualFleet made for an instance to delete: they go away
	// with it, unless they are kept. The others always stay.
	Volumes []string
	// Warnings are what it is better to know first. Nothing is refused for them.
	Warnings []string
}

// Operation is a change in progress, or done.
type Operation = store.Operation

// EventKind says what an event is about.
type EventKind string

// The kinds of events.
const (
	InstanceEvent  EventKind = "instance"
	OperationEvent EventKind = "operation"
	AlertEvent     EventKind = "alert"
	SettingsEvent  EventKind = "settings"
	// EntrypointEvent is about the entrypoint it names.
	EntrypointEvent EventKind = "entrypoint"
	NetworkEvent    EventKind = "network"
	// StorageEvent is about the volumes, the pools and the images.
	StorageEvent EventKind = "storage"
	// AdoptionEvent says that an adoption made a step.
	AdoptionEvent EventKind = "adoption"
	// ProjectEvent is about a project, or about the app that it names.
	ProjectEvent EventKind = "project"
	// GroupEvent is about the group that it names.
	GroupEvent EventKind = "group"
	// DomainEvent is about the domains, their subdomains and what opens them.
	DomainEvent EventKind = "domain"
	// BackupEvent is about the backups, their destinations and their schedules.
	BackupEvent EventKind = "backup"
	// RoutineEvent is about the routine that it names.
	RoutineEvent EventKind = "routine"
	// ApprovalEvent says that what the AI agents ask for has changed.
	ApprovalEvent EventKind = "approval"
)

// Event is something that just happened.
type Event struct {
	Time     time.Time
	Kind     EventKind
	Action   string
	Instance string
	Type     instance.Kind

	Entrypoint string
	App        string
	Group      string
	Routine    string
}

// Node describes the machine.
type Node struct {
	Name    string
	Address string // private, in IPv4, empty when it has none
	Version string
	Engines []instance.EngineStatus
}
