// Package vsock reaches a program in a VM of this node without any network.
package vsock

import (
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"
)

// ErrForbidden says that this program lacks CAP_NET_BIND_SERVICE.
var ErrForbidden = errors.New("VirtualFleet needs root, or CAP_NET_BIND_SERVICE, to reach what runs in a VM")

type address struct{ cid, port uint32 }

func (address) Network() string  { return "vsock" }
func (a address) String() string { return fmt.Sprintf("vm(%d):%d", a.cid, a.port) }

// conn is a net.Conn over a file: package net does not know this kind of socket.
type conn struct {
	*os.File
	local, remote address
}

var _ net.Conn = (*conn)(nil)

func (c *conn) LocalAddr() net.Addr  { return c.local }
func (c *conn) RemoteAddr() net.Addr { return c.remote }

// CloseWrite says that nothing more will be sent. The other side may go on.
func (c *conn) CloseWrite() error {
	raw, err := c.SyscallConn()
	if err != nil {
		return err
	}
	var failure error
	if err := raw.Control(func(fd uintptr) { failure = syscall.Shutdown(int(fd), syscall.SHUT_WR) }); err != nil {
		return err
	}
	return failure
}
