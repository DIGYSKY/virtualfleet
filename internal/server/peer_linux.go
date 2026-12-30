package server

import (
	"net"
	"syscall"
)

// PeerID returns the system account behind a connection, when the system tells it.
func PeerID(conn *net.UnixConn) (uint32, bool) {
	found, ok := peer(conn)
	return found.Uid, ok
}

// PeerProcess returns the process behind a connection. For a client, it is the one that
// opened the socket.
func PeerProcess(conn *net.UnixConn) (int, bool) {
	found, ok := peer(conn)
	return int(found.Pid), ok
}

func peer(conn *net.UnixConn) (syscall.Ucred, bool) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return syscall.Ucred{}, false
	}
	var found *syscall.Ucred
	var failure error
	err = raw.Control(func(fd uintptr) {
		found, failure = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED) //nolint:gosec // a file descriptor fits
	})
	if err != nil || failure != nil {
		return syscall.Ucred{}, false
	}
	return *found, true
}
