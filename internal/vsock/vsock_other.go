//go:build !linux

package vsock

import (
	"context"
	"errors"
	"net"
)

// Dial only works on Linux.
func Dial(context.Context, uint32, uint32) (net.Conn, error) {
	return nil, errors.New("only Linux can reach a VM this way")
}
