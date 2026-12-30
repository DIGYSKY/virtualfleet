//go:build !linux

package server

import "net"

// PeerID is only known on Linux, where the server runs.
func PeerID(*net.UnixConn) (uint32, bool) { return 0, false }

// PeerProcess is only known on Linux too.
func PeerProcess(*net.UnixConn) (int, bool) { return 0, false }
