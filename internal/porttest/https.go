package porttest

import (
	"net"
	"testing"
	"time"
)

// turn is the address that a test holds while it uses the port 443. The system frees it
// even when the test is killed.
const turn = "127.0.0.1:19443"

// HTTPS waits for the port 443, then keeps the tests of the other packages away from it
// until the end of this one: go test runs several packages at once. Call it before the
// start of the server, which then stops first.
func HTTPS(t testing.TB) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Minute); ; time.Sleep(20 * time.Millisecond) {
		l, err := new(net.ListenConfig).Listen(t.Context(), "tcp", turn)
		if err == nil {
			t.Cleanup(func() { _ = l.Close() })
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("another test still uses the port 443: %v", err)
		}
	}
}
