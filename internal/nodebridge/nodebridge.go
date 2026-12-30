// Package nodebridge puts a network card of the node in a Linux bridge, so that the
// node and the VMs of the local network reach each other (ADR-0059).
//
// Two programs share it. The helper runs as root, for the time of a change, and only
// knows five orders. The server gives them through a socket that no other account may
// open, and reads what the helper writes.
//
// A change is first a trial: nothing is written in /etc, and it is undone unless
// someone confirms in time that the node still answers. A node that starts again
// forgets the trial.
package nodebridge

import (
	"path/filepath"
	"regexp"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/roothelper"
)

// Where the two programs meet.
const (
	Socket   = "/run/virtualfleet-network.sock"
	RunDir   = "/run/virtualfleet-network"     // forgotten when the node starts
	StateDir = "/var/lib/virtualfleet-network" // what was kept

	trialFile   = "trial.json"
	bridgesFile = "bridges.json"
)

// Patience is how long the helper waits for someone to confirm.
const Patience = 2 * time.Minute

// Action is what a trial does.
type Action string

// The actions.
const (
	Create Action = "create"
	Remove Action = "remove"
)

// Phase is where a trial is.
type Phase string

// The phases. The last two are ends: a trial that is kept leaves no trace.
const (
	Applying Phase = "applying" // the network may not answer
	Waiting  Phase = "waiting"  // for someone to confirm
	Undoing  Phase = "undoing"
	Undone   Phase = "undone"
	Broken   Phase = "broken" // it could not be undone cleanly
)

// Trial is a change that nobody confirmed yet.
type Trial struct {
	Action  Action    `json:"action"`
	Bridge  string    `json:"bridge"`
	Card    string    `json:"card"`
	Phase   Phase     `json:"phase"`
	Started time.Time `json:"started"`
	// Deadline is when it is undone, once it waits.
	Deadline time.Time `json:"deadline,omitzero"`
	// Cause and Reason say why it was undone.
	Cause  Cause  `json:"cause,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// Cause sorts the reasons.
type Cause string

// The causes.
const (
	Expired  Cause = "expired"  // nobody confirmed in time
	Canceled Cause = "canceled" // someone asked for it
	Failed   Cause = "failed"   // the network did not answer, or the change could not be made
)

// memory is how long a change that was undone is still told.
const memory = time.Hour

// Active says whether the network of the node is not settled.
func (t *Trial) Active() bool {
	return t != nil && (t.Phase == Applying || t.Phase == Waiting || t.Phase == Undoing)
}

// Bridge is a bridge that was kept.
type Bridge struct {
	Name    string    `json:"name"`
	Card    string    `json:"card"`
	Manager string    `json:"manager"` // what sets the network of the node
	Files   []string  `json:"files,omitempty"`
	Since   time.Time `json:"since"`
}

// State is what the helper tells.
type State struct {
	Trial   *Trial   `json:"trial,omitempty"`
	Bridges []Bridge `json:"bridges,omitempty"`
}

// Read returns the state of this node.
func Read(run, state string) (State, error) {
	var out State
	if err := roothelper.Load(filepath.Join(run, trialFile), &out.Trial); err != nil {
		return out, err
	}
	// Everything is as it was: nobody needs to read about it for days.
	if t := out.Trial; t != nil && t.Phase == Undone && time.Since(t.Started) > memory {
		out.Trial = nil
	}
	return out, roothelper.Load(filepath.Join(state, bridgesFile), &out.Bridges)
}

// The kernel takes more, but these names go into files and commands.
var (
	cardName   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,14}$`)
	bridgeName = regexp.MustCompile(`^vfbr[0-9]{1,2}$`)
)

// Order is what the server asks from the helper.
type Order struct {
	Op     Op     `json:"op"`
	Card   string `json:"card,omitempty"`   // for OpCreate
	Bridge string `json:"bridge,omitempty"` // for the others
}

// Op is one of the only things that the helper does.
type Op string

// The orders.
const (
	OpCheck  Op = "check"  // says why OpCreate would be refused
	OpCreate Op = "create" // starts a trial
	OpRemove Op = "remove" // idem
	OpKeep   Op = "keep"
	OpUndo   Op = "undo"
)

func (o Order) valid() bool {
	switch o.Op {
	case OpCheck, OpCreate:
		return cardName.MatchString(o.Card) && o.Bridge == ""
	case OpRemove, OpKeep, OpUndo:
		return bridgeName.MatchString(o.Bridge) && o.Card == ""
	default:
		return false
	}
}

// Answer is what the helper says. Error is for the administrator.
type Answer struct {
	Bridge  string `json:"bridge,omitempty"`
	Manager string `json:"manager,omitempty"`
	Error   string `json:"error,omitempty"`
}
