package doctor

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/driver/docker"
	"github.com/DIGYSKY/virtualfleet/internal/driver/libvirt"
	"github.com/DIGYSKY/virtualfleet/internal/firewall"
	"github.com/DIGYSKY/virtualfleet/internal/host"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const patience = 10 * time.Second

// This returns the node where this program runs. close ends its connections.
func This() (n Node, closing func(), err error) {
	containers, err := docker.New("")
	if err != nil {
		return n, nil, err
	}
	machines := libvirt.New("")
	return Node{
		Files: os.DirFS("/"), Architecture: runtime.GOARCH, Root: os.Geteuid() == 0, Run: run,
		Docker: limited(containers.Status), Libvirt: limited(machines.Status), CheckBuild: containers.CheckBuild,
		CheckFirewall: firewall.New().Check, Listener: host.Machine{}.Listener, GroupsOf: groupsOf, FreeSpace: freeSpace,
	}, func() { _ = containers.Close(); _ = machines.Close() }, nil
}

func limited(ask func(context.Context) instance.EngineStatus) func(context.Context) instance.EngineStatus {
	return func(ctx context.Context) instance.EngineStatus {
		ctx, cancel := context.WithTimeout(ctx, patience)
		defer cancel()
		return ask(ctx)
	}
}

func run(ctx context.Context, name string, args ...string) (string, error) {
	if _, chosen := ctx.Deadline(); !chosen { // some commands take longer, and their callers know
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, patience)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // our own arguments
	cmd.Env = append(os.Environ(), "LC_ALL=C", "PATH=/usr/sbin:/usr/bin:/sbin:/bin")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}

func groupsOf(account string) ([]string, error) {
	u, err := user.Lookup(account)
	if err != nil {
		return nil, err
	}
	ids, err := u.GroupIds()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, id := range ids {
		if g, err := user.LookupGroupId(id); err == nil {
			out = append(out, g.Name)
		}
	}
	return out, nil
}

func freeSpace(path string) (int64, error) {
	var stat syscall.Statfs_t
	err := syscall.Statfs(path, &stat)
	for os.IsNotExist(err) && path != filepath.Dir(path) { // not made yet
		path = filepath.Dir(path)
		err = syscall.Statfs(path, &stat)
	}
	return int64(stat.Bavail) * int64(stat.Bsize), err //nolint:gosec,unconvert // the types change with the architecture
}
