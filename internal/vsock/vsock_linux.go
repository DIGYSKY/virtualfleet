package vsock

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// The program in the VM only answers the root of the node, which alone may use
// these ports.
const (
	firstPort = 512
	lastPort  = 1023
)

// connectTimeout is short: a VM that listens answers at once.
const connectTimeout = 2 * time.Second

// Dial connects to a port of the VM that has this number.
func Dial(ctx context.Context, cid, port uint32) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	fd, err := unix.Socket(unix.AF_VSOCK, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open a vsock: %w", err)
	}
	local, err := bind(fd)
	if err == nil {
		timeout := unix.NsecToTimeval(connectTimeout.Nanoseconds())
		err = unix.SetsockoptTimeval(fd, unix.AF_VSOCK, unix.SO_VM_SOCKETS_CONNECT_TIMEOUT, &timeout)
	}
	if err == nil {
		err = retry(func() error { return unix.Connect(fd, &unix.SockaddrVM{CID: cid, Port: port}) })
	}
	if err == nil {
		err = unix.SetNonblock(fd, true) // for the deadlines
	}
	if err != nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("connect to the VM: %w", err)
	}
	remote := address{cid, port}
	return &conn{File: os.NewFile(uintptr(fd), remote.String()), local: address{unix.VMADDR_CID_HOST, local}, remote: remote}, nil
}

// bind takes one of the ports of root.
func bind(fd int) (uint32, error) {
	const count = lastPort - firstPort + 1
	first := rand.IntN(count) //nolint:gosec // only to spread them
	for n := range count {
		port := uint32(firstPort + (first+n)%count) //nolint:gosec // small
		switch err := unix.Bind(fd, &unix.SockaddrVM{CID: unix.VMADDR_CID_ANY, Port: port}); {
		case err == nil:
			return port, nil
		case errors.Is(err, unix.EACCES), errors.Is(err, unix.EPERM):
			return 0, ErrForbidden
		case !errors.Is(err, unix.EADDRINUSE):
			return 0, err
		}
	}
	return 0, errors.New("too many connections to VMs")
}

func retry(do func() error) error {
	for {
		if err := do(); !errors.Is(err, unix.EINTR) {
			return err
		}
	}
}
