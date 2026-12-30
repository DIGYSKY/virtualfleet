package instance

import "time"

// Build is an image to make from a directory of code.
type Build struct {
	Image      string // the name of the result
	Owner      string // whom the leftovers of the build belong to
	Directory  string // the code, on the node
	Context    string // what the Dockerfile sees of it, all of it when empty
	Dockerfile string // from the root of the code, Dockerfile in the context when empty
	Target     string // the stage to stop at, the last one when empty
	Args       map[string]string
	Secrets    map[string]string // for RUN --mount=type=secret,id=..., never in the image
	Fresh      bool              // uses nothing of the earlier builds
	Memory     int64             // at most, for all its steps together: no limit when 0
	VCPU       float64
}

// BuildCache is what the builds left on an engine, for the next ones to go faster.
type BuildCache struct {
	Used []CacheStep `json:"used"` // by one build
	All  []string    `json:"all"`  // the identifiers of all that the engine has, whoever made it
}

// CacheStep is the result of one step of a build, which other builds may use too.
type CacheStep struct {
	ID     string    `json:"id"`
	UsedAt time.Time `json:"used_at"` // the last time, by the clock of the engine
	New    bool      `json:"new"`     // this build made it
}

// CacheUse is the room that the cache of the builds takes on an engine, in bytes.
type CacheUse struct {
	Size int64 `json:"size"` // whoever built
	Own  int64 `json:"own"`  // what the steps that were asked about would free
	// Discard says that the disk of the cache is mounted with "discard": deleting a lot
	// at once may then slow it for hours. Only known on the node.
	Discard bool `json:"discard,omitempty"`
}

// File is something to write in a volume.
type File struct {
	Path string // from the root of the volume
	From string // a file or a directory of the node, or a text when empty
	Text string
	UID  int
	GID  int
	Mode int64 // the one of From when 0
}

// Rollout says how to put a new version online.
type Rollout struct {
	// Port must answer before the version counts as online, unless the container
	// has a health check of its own. 0 for a program that listens to nothing.
	Port uint16 `json:"port,omitempty"`
	// Wait is how long it may take, in seconds.
	Wait int `json:"wait,omitempty"`
	// MayEnd says that the program may end its work, without an error. MustEnd waits
	// for that: what comes next needs it.
	MayEnd  bool `json:"may_end,omitempty"`
	MustEnd bool `json:"must_end,omitempty"`
}
