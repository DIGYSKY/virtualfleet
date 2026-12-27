//go:build !linux

package server

import "net"

// peerID is only known on Linux, where the server runs.
func peerID(*net.UnixConn) (uint32, bool) { return 0, false }
