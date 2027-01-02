package server

import (
	"context"
	"net"
	"os/user"
	"strconv"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
)

type peerKey struct{}

// withPeer remembers the system account behind a connection to the socket.
func withPeer(ctx context.Context, conn net.Conn) context.Context {
	socket, ok := conn.(*net.UnixConn)
	if !ok {
		return ctx
	}
	if pid, ok := PeerProcess(socket); ok {
		ctx = access.WithOpening(ctx, func() time.Time { return sessionStart("/proc", pid) })
	}
	uid, ok := PeerID(socket)
	if !ok {
		return ctx
	}
	name := "uid " + strconv.FormatUint(uint64(uid), 10)
	if found, err := user.LookupId(strconv.FormatUint(uint64(uid), 10)); err == nil {
		name = found.Username
	}
	return context.WithValue(ctx, peerKey{}, name)
}

// PeerUser names the system account that made a request through the socket. It is
// empty when the system does not tell.
func PeerUser(ctx context.Context) string {
	name, _ := ctx.Value(peerKey{}).(string)
	return name
}
