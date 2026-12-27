package instance

import "time"

// Transfer counts bytes since an arbitrary start. Two of them give a rate.
type Transfer struct {
	In  uint64 `json:"in"`  // received, or written to a disk
	Out uint64 `json:"out"` // sent, or read from a disk
}

// Counters is what has been consumed since an arbitrary start.
type Counters struct {
	CPUSeconds float64   `json:"cpu_seconds"`
	Network    *Transfer `json:"network,omitempty"` // nil when it cannot be told apart
	Disk       *Transfer `json:"disk,omitempty"`
}

// Load is what a running instance uses.
type Load struct {
	Counters
	Time time.Time `json:"time"`
	// Memory leaves out the cache that can be given back.
	Memory int64 `json:"memory"`
	// Resident is what the node cannot use for anything else. It differs from
	// Memory for a VM: the node does not see what the guest has freed.
	Resident int64 `json:"resident"`
}

// Measured is an instance with its load, which is nil unless it runs.
type Measured struct {
	Observed
	Load *Load `json:"load,omitempty"`
}

// NodeLoad is what the whole machine uses.
type NodeLoad struct {
	Counters
	Time        time.Time `json:"time"`
	Cores       int       `json:"cores"`
	Memory      int64     `json:"memory"` // without the cache that can be given back
	MemoryTotal int64     `json:"memory_total"`
}

// Place is where an engine keeps its data.
type Place struct {
	Engine Engine `json:"engine"`
	Name   string `json:"name"`           // of the pool, or of the engine
	Path   string `json:"path,omitempty"` // empty unless it is a directory of the node
	// Used and Capacity only matter without a path.
	Used     int64 `json:"used,omitempty"`
	Capacity int64 `json:"capacity,omitempty"`
}

// Storage is a space that fills up as a whole.
type Storage struct {
	Name     string  `json:"name"`           // mount point, or name of the pool
	Uses     []Place `json:"uses,omitempty"` // what the engines keep there
	Used     int64   `json:"used"`
	Capacity int64   `json:"capacity"` // what can be used, without what the system keeps for itself
}
