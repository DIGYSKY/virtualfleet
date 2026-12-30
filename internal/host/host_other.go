//go:build !linux

package host

import "github.com/DIGYSKY/virtualfleet/internal/instance"

// Load reads what the machine uses.
func (Machine) Load() (instance.NodeLoad, error) { return instance.NodeLoad{}, ErrUnsupported }

// Holding returns the filesystem of a path.
func (Machine) Holding(string) (Filesystem, error) { return Filesystem{}, ErrUnsupported }

// Discards is not known here.
func (Machine) Discards(string) bool { return false }

// Listener finds the program that listens on a port.
func (Machine) Listener(string, uint16) (name string, found bool) { return "", false }

// Links knows of none: Docker then says itself what it cannot do.
func (Machine) Links() (instance.Links, error) { return instance.Links{}, nil }

// LimitBuilds needs the control groups of Linux.
func LimitBuilds(int64, float64) (string, error) { return "", ErrUnsupported }

// Boot is not known here.
func (Machine) Boot() string { return "" }
