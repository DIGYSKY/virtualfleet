//go:build integration

package integration

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
)

// TestMain takes away the network that the servers of the tests share, unless it was
// there before them. A test cannot do it: another one may be about to use it.
func TestMain(m *testing.M) {
	syscall.Umask(0o027) // as in its service: what VirtualFleet writes must suit the containers all the same
	const common = "virtualfleet"
	there := exec.Command("docker", "network", "inspect", common).Run() == nil
	code := m.Run()
	if !there {
		_ = exec.Command("docker", "network", "rm", common).Run()
	}
	os.Exit(code)
}
