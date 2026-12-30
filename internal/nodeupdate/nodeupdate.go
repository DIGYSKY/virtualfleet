// Package nodeupdate installs a new version of VirtualFleet on the node, and goes back to
// the old one when the new one does not answer (ADR-0064).
//
// Two programs share it. The helper runs as root, for the time of an update, and only
// knows one order: a version. The server gives it through a socket that no other account
// may open, and reads what the helper writes.
//
// The helper of the old version leads the update to its end, even if the node starts
// again meanwhile. Servers of two versions read its state: it can only gain fields.
package nodeupdate

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/roothelper"
)

// Where the two programs meet.
const (
	Socket   = "/run/virtualfleet-update.sock"
	StateDir = "/var/lib/virtualfleet-update"

	stateFile = "state.json"
)

// Patience is how long the new version has to answer, once the old one stopped.
const Patience = 5 * time.Minute

// Phase is where an update is.
type Phase string

// The phases. The last four are ends.
const (
	Downloading Phase = "downloading" // nothing has changed yet
	Installing  Phase = "installing"  // until the new version answers
	Returning   Phase = "returning"   // to the old one
	Done        Phase = "done"
	Failed      Phase = "failed"   // before anything changed
	Returned    Phase = "returned" // the old version answers
	Broken      Phase = "broken"   // neither does
)

// Going says whether the update has not ended.
func (p Phase) Going() bool { return p == Downloading || p == Installing || p == Returning }

// Cause sorts the reasons why an update did not succeed.
type Cause string

// The causes.
const (
	NoDownload  Cause = "download"    // the packages could not be downloaded, or are not the published ones
	Unready     Cause = "prepare"     // apt would refuse, or the copies could not be made
	NoInstall   Cause = "install"     // the installation itself failed
	Silent      Cause = "silent"      // the new version did not answer in time
	Interrupted Cause = "interrupted" // the node, or the helper, stopped meanwhile
	Replaced    Cause = "replaced"    // someone else installed another version meanwhile
)

// Attempt is one update.
type Attempt struct {
	ID      string    `json:"id"` // names the copy of the database
	From    string    `json:"from"`
	To      string    `json:"to"`
	Phase   Phase     `json:"phase"`
	Started time.Time `json:"started"`
	Ended   time.Time `json:"ended,omitzero"`
	// Until is when an update that has not ended is worth nothing any more: its helper died.
	Until   time.Time `json:"until"`
	Cause   Cause     `json:"cause,omitempty"`
	Message string    `json:"message,omitempty"` // for the administrator
}

// Active says whether an update goes on.
func (a *Attempt) Active() bool { return a != nil && a.Phase.Going() && time.Now().Before(a.Until) }

// Lost says whether an update stopped without an end.
func (a *Attempt) Lost() bool { return a != nil && a.Phase.Going() && !a.Active() }

// These go into the names of files, and into commands.
var (
	idForm      = regexp.MustCompile(`^\d{8}T\d{6}Z$`)
	versionForm = regexp.MustCompile(`^\d{1,6}\.\d{1,6}\.\d{1,6}$`)
)

const idLayout = "20060102T150405Z"

func (a Attempt) sound() bool {
	return idForm.MatchString(a.ID) && versionForm.MatchString(a.From) && versionForm.MatchString(a.To)
}

// PackageVersion gives the version of the package of a version of the program: v1.3.0
// gives 1.3.0.
func PackageVersion(version string) string {
	return strings.Replace(strings.TrimPrefix(version, "v"), "-", "~", 1)
}

// State is what the server knows.
type State struct {
	Ready   bool     // the helper is there: this node can update itself
	Attempt *Attempt // the last one, if any
}

// Read returns the state of a node.
func Read(socket, dir string) (State, error) {
	var out State
	info, err := os.Stat(socket)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return out, err
	}
	out.Ready = err == nil && info.Mode().Type() == fs.ModeSocket
	if err := roothelper.Load(filepath.Join(dir, stateFile), &out.Attempt); err != nil {
		return out, err
	}
	if out.Attempt != nil && !out.Attempt.sound() {
		return out, errors.New("the state of the last update is not readable")
	}
	return out, nil
}

// Order is what the server asks from the helper.
type Order struct {
	Version string `json:"version"`
}

// Answer is what the helper says. Error is for the administrator.
type Answer struct {
	Error string `json:"error,omitempty"`
}
