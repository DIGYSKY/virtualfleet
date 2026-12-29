//go:build integration

package integration

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/cli"
)

// TestMain takes away the network that the servers of the tests share, unless it was
// there before them. A test cannot do it: another one may be about to use it.
//
// Called vfctl, it is vfctl: the container of a routine gets the program that runs the
// server, which is this one here.
func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) == "vfctl" {
		os.Exit(cli.Execute(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
	}
	syscall.Umask(0o027) // as in its service: what VirtualFleet writes must suit the containers all the same
	const common = "virtualfleet"
	there := exec.Command("docker", "network", "inspect", common).Run() == nil
	code := m.Run()
	if !there {
		_ = exec.Command("docker", "network", "rm", common).Run()
	}
	os.Exit(code)
}
