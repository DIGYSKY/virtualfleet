package instance

import (
	"errors"
	"time"
)

// The actions of an adoption (ADR-0022).
const (
	Adopt   Action = "adopt"   // takes over an instance that VirtualFleet did not create
	Settle  Action = "settle"  // removes what an adoption replaced
	Release Action = "release" // puts back what an adoption replaced
)

// OfAdoption says whether an action is a step of an adoption.
func OfAdoption(a Action) bool { return a == Adopt || a == Settle || a == Release }

// ErrStays says that what an adopted instance was is gone, so that it cannot be
// put back: the instance stays with VirtualFleet.
var ErrStays = errors.New("the original no longer exists")

// Obstacle is a reason why an instance cannot be adopted.
type Obstacle string

// The obstacles that an engine sees.
const (
	Swarm      Obstacle = "swarm"       // Docker Swarm would make another one
	AutoRemove Obstacle = "auto_remove" // it disappears when it stops
	SharesMore Obstacle = "shares_more" // it uses the processes or the memory of another container
	PausedNow  Obstacle = "paused"
	Transient  Obstacle = "transient" // libvirt forgets it when it stops
)

// Adoptable is what an engine knows of an instance that VirtualFleet could take over.
type Adoptable struct {
	Kind Kind `json:"kind"`
	// Spec is what VirtualFleet would have been asked for to get this instance. The
	// settings that it cannot express stay on the instance, untouched.
	Spec      Spec     `json:"spec"`
	Origin    Origin   `json:"origin"`
	Obstacle  Obstacle `json:"obstacle,omitempty"`
	Recreated bool     `json:"recreated"` // its engine cannot mark it: a copy takes its place
	// ID is the one that the instance keeps, or empty for a new one.
	ID string `json:"id,omitempty"`

	Project  string   `json:"project,omitempty"` // of Docker Compose
	Service  string   `json:"service,omitempty"`
	Files    []string `json:"files,omitempty"` // of the project
	Networks []string `json:"networks,omitempty"`
	Volumes  []Mount  `json:"volumes,omitempty"`
	// Owned are the volumes that VirtualFleet made for it, before it lost its state. They
	// go away with the instance.
	Owned []string `json:"owned,omitempty"`
	// ImageMoved says that the name of the image now leads to another version.
	ImageMoved bool `json:"image_moved,omitempty"`
	// Lost are files that the program wrote outside of its volumes, and LostCount
	// how many there are. The copy does not have them.
	Lost      []string `json:"lost,omitempty"`
	LostCount int      `json:"lost_count,omitempty"`
	// Pause is how long it should be unreachable while the copy takes its place.
	Pause time.Duration `json:"pause,omitempty"`
}

// Origin is what an adopted instance was. It holds what it takes to go back.
type Origin struct {
	EngineID string `json:"engine_id"`
	Name     string `json:"name"`
	Running  bool   `json:"running,omitempty"`
	Healthy  bool   `json:"healthy,omitempty"` // its health check passed
	Restart  string `json:"restart,omitempty"` // the policy of a container
	Retries  int    `json:"retries,omitempty"` // of that policy
	// Recreated says that a copy takes its place. For information.
	Recreated bool `json:"recreated,omitempty"`
}
