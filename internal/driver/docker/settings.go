package docker

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/moby/moby/api/types/container"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// settings reads what someone may have changed in a container without VirtualFleet:
// with "docker update", "docker network", or a tool that makes it again.
func (d *Driver) settings(ctx context.Context, c container.InspectResponse) (*instance.Actual, error) {
	if c.Config == nil || c.HostConfig == nil {
		return nil, nil //nolint:nilnil // Docker says nothing of them
	}
	b := newBlueprint()
	b.config, b.host = c.Config, c.HostConfig
	out := &instance.Actual{
		Read: []string{"image", "ports", "mounts", "restart", "cpuset", "pids"},
		Spec: b.spec(), OwnVolumes: keptVolumes(c.Config.Labels),
	}
	if name, known := attached(c); known {
		out.Read, out.Spec.Network = append(out.Read, "network", "nics"), name
		for _, other := range slices.Sorted(maps.Keys(c.NetworkSettings.Networks)) {
			if other != name {
				out.Spec.NICs = append(out.Spec.NICs, other)
			}
		}
	}
	inherited, known, err := d.envOf(ctx, c.Image)
	if err != nil {
		return nil, err
	}
	if known {
		out.Read = append(out.Read, "env")
		for _, line := range c.Config.Env {
			if name, _, _ := strings.Cut(line, "="); slices.Contains(inherited, line) {
				out.FromImage = append(out.FromImage, name)
			}
		}
	}
	return out, nil
}

// attached names the main network of a container. It is another one than when
// it was made if someone disconnected it.
func attached(c container.InspectResponse) (name string, known bool) {
	if c.HostConfig == nil || c.NetworkSettings == nil {
		return "", false
	}
	mode := c.HostConfig.NetworkMode
	switch {
	case mode.IsContainer():
		return "", false
	case mode.IsHost(), mode.IsNone():
		return string(mode), true
	case mode.IsDefault():
		mode = defaultNetwork
	}
	there := c.NetworkSettings.Networks
	if _, found := there[string(mode)]; found {
		return string(mode), true
	}
	for _, name := range slices.Sorted(maps.Keys(there)) { // it may be named by its ID
		if e := there[name]; e != nil && len(mode) >= shortID && strings.HasPrefix(e.NetworkID, string(mode)) {
			return string(mode), true
		}
	}
	for _, name := range slices.Sorted(maps.Keys(there)) {
		return name, true
	}
	return "none", true
}

// envOf reads the variables that an image brings, once for each image: it never
// changes.
func (d *Driver) envOf(ctx context.Context, image string) (env []string, known bool, err error) {
	d.envLock.Lock()
	env, known = d.envs[image]
	d.envLock.Unlock()
	if known {
		return env, true, nil
	}
	inspected, err := d.api.ImageInspect(ctx, image)
	if isNotFound(err) {
		return nil, false, nil // nobody can tell its variables from the others
	}
	if err != nil {
		return nil, false, err
	}
	if inspected.Config != nil {
		env = inspected.Config.Env
	}
	d.envLock.Lock()
	defer d.envLock.Unlock()
	if d.envs == nil || len(d.envs) >= maxEnvs {
		d.envs = map[string][]string{}
	}
	d.envs[image] = env
	return env, true, nil
}

const maxEnvs = 1000 // images come and go
