package docker

import (
	"context"
	"path"
	"slices"
	"strings"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// maxShared is how many containers may share the namespaces of one another in a row.
const maxShared = 5

// reachesNode says whether a terminal in a container opens the node. It reads the
// container itself: an adopted one keeps options that no spec can say. What it cannot
// read counts as an access.
func (d *Driver) reachesNode(ctx context.Context, c container.InspectResponse) bool {
	return d.reaches(ctx, c, maxShared)
}

func (d *Driver) reaches(ctx context.Context, c container.InspectResponse, left int) bool {
	h := c.HostConfig
	if h == nil || left == 0 {
		return true
	}
	switch {
	case h.Privileged, h.PidMode.IsHost(), h.IpcMode.IsHost(), h.UTSMode.IsHost(),
		len(h.Devices) > 0, len(h.DeviceRequests) > 0, len(h.DeviceCgroupRules) > 0,
		h.MaskedPaths != nil && len(h.MaskedPaths) == 0, h.ReadonlyPaths != nil && len(h.ReadonlyPaths) == 0, // systempaths=unconfined
		slices.ContainsFunc(h.CapAdd, func(name string) bool { return !instance.Usual(name) }),
		slices.ContainsFunc(h.SecurityOpt, func(o string) bool {
			return strings.HasSuffix(o, "unconfined") || strings.HasSuffix(o, "disable")
		}):
		return true
	}
	for _, m := range c.Mounts {
		if m.Type != mount.TypeVolume && m.Type != mount.TypeTmpfs || m.Type == mount.TypeVolume && d.leadsToNode(ctx, m.Name) {
			return true
		}
	}
	if d.hostNetwork(ctx, h.NetworkMode, left) {
		return true
	}
	// Who shares the processes of a container also has its files.
	for _, other := range []struct {
		shared bool
		id     string
	}{{h.PidMode.IsContainer(), h.PidMode.Container()}, {h.IpcMode.IsContainer(), h.IpcMode.Container()}} {
		if !other.shared {
			continue
		}
		found, err := d.api.ContainerInspect(ctx, other.id, client.ContainerInspectOptions{})
		if err != nil || d.reaches(ctx, found.Container, left-1) {
			return true
		}
	}
	return false
}

// hostNetwork follows the containers that lend their network.
func (d *Driver) hostNetwork(ctx context.Context, mode container.NetworkMode, left int) bool {
	for ; mode.IsContainer(); left-- {
		found, err := d.api.ContainerInspect(ctx, mode.ConnectedContainer(), client.ContainerInspectOptions{})
		if err != nil || found.Container.HostConfig == nil || left == 0 {
			return true
		}
		mode = found.Container.HostConfig.NetworkMode
	}
	return mode.IsHost()
}

// leadsToNode says whether a volume is a directory or a disk of the node under another
// name. Those that VirtualFleet puts in a pool have a directory of their own.
func (d *Driver) leadsToNode(ctx context.Context, name string) bool {
	found, err := d.api.VolumeInspect(ctx, name, client.VolumeInspectOptions{})
	if err != nil {
		return true
	}
	return marker(found.Volume.Labels) == nil && path.IsAbs(found.Volume.Options["device"])
}
