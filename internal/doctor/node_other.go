//go:build !linux

package doctor

import "errors"

// This returns the node where this program runs.
func This() (Node, func(), error) {
	return Node{}, nil, errors.New("a node of VirtualFleet runs Linux")
}
