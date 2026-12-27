package instance

// Snapshotted is a snapshot, as its engine has it.
type Snapshotted struct {
	ID string `json:"id"` // the one of VirtualFleet
	// Frozen says that the guest had written everything, and Off that it did not run.
	// Without either, the disks are as after a power cut.
	Frozen bool `json:"frozen,omitempty"`
	Off    bool `json:"off,omitempty"`
	// Parent is the ID of the one before it, and Current says that the instance goes on
	// from this one.
	Parent  string `json:"parent,omitempty"`
	Current bool   `json:"current,omitempty"`
}
