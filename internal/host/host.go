// Package host reads the load of the machine it runs on.
package host

import "errors"

// ErrUnsupported means that this system cannot be measured.
var ErrUnsupported = errors.New("the node can only be measured on linux")

// Filesystem is the space that holds a path.
type Filesystem struct {
	Mount    string
	Used     int64
	Capacity int64
}

// Machine is the one this program runs on.
type Machine struct{}
