package server

import (
	"net"
	"syscall"
)

// PeerID returns the system account behind a connection, when the system tells it.
func PeerID(conn *net.UnixConn) (uint32, bool) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return 0, false
	}
	var found *syscall.Ucred
	var failure error
	err = raw.Control(func(fd uintptr) {
		found, failure = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED) //nolint:gosec // a file descriptor fits
	})
	if err != nil || failure != nil {
		return 0, false
	}
	return found.Uid, true
}
