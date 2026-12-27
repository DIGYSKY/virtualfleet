// Package porttest finds ports for the tests.
package porttest

import (
	"math/rand/v2"
	"net"
	"strconv"
	"testing"
)

// The systems give the ports above 32768 to who asks for any port. One of those
// could go to another server of the test before its use.
const first, count = 20000, 12000

// Free returns a TCP port of 127.0.0.1 on which nothing listens.
func Free(t testing.TB) uint16 {
	t.Helper()
	for range 100 {
		port := first + rand.IntN(count) //nolint:gosec // no secret
		l, err := new(net.ListenConfig).Listen(t.Context(), "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err != nil {
			continue
		}
		_ = l.Close()
		return uint16(port) //nolint:gosec // it fits
	}
	t.Fatal("no free port")
	return 0
}
