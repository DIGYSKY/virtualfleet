// Package host reads the load of the machine it runs on.
package host

import (
	"errors"
	"io/fs"
	"os"
	"slices"
)

// ErrUnsupported means that this system cannot be measured.
var ErrUnsupported = errors.New("the node can only be measured on linux")

// Filesystem is the space that holds a path.
type Filesystem struct {
	Mount    string
	Used     int64
	Capacity int64
}

// HasAny says whether this machine has one of these files. One that cannot be looked at is
// there.
func HasAny(paths ...string) bool {
	return slices.ContainsFunc(paths, func(path string) bool {
		_, err := os.Stat(path)
		return !errors.Is(err, fs.ErrNotExist)
	})
}

// Machine is the one this program runs on.
type Machine struct{}
