package docker

import (
	"context"
	"crypto/rand"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	secretsInfix = ".secrets-"
	// Whatever the account of the program, it can read them. On the node, only root goes
	// into the directory of the volumes.
	secretMode = 0o444
)

// giveSecrets puts the files of the secrets in a container that is about to be made. They
// are in a volume of its own: Docker can write there wherever it runs, a read-only
// container can have them, and the one that it replaces keeps its own until the end.
func (d *Driver) giveSecrets(ctx context.Context, m instance.Managed, b *blueprint, spec instance.Spec) error {
	if had := b.config.Labels[labelSecrets]; had != "" {
		b.host.Mounts = slices.DeleteFunc(b.host.Mounts, func(o mount.Mount) bool { return o.Type == mount.TypeVolume && o.Source == had })
		delete(b.config.Labels, labelSecrets)
	}
	if len(spec.FileValues) == 0 {
		return nil
	}
	volume := m.Name() + secretsInfix + strings.ToLower(rand.Text()[:10])
	var files []instance.File
	for n, target := range slices.Sorted(maps.Keys(spec.FileValues)) {
		name := strconv.Itoa(n)
		files = append(files, instance.File{Path: name, Text: spec.FileValues[target], Mode: secretMode})
		b.unmount(target)
		b.host.Mounts = append(b.host.Mounts, mount.Mount{
			Type: mount.TypeVolume, Source: volume, Target: target, ReadOnly: true, VolumeOptions: &mount.VolumeOptions{Subpath: name, NoCopy: true},
		})
	}
	b.config.Labels[labelSecrets] = volume
	if err := d.writeVolume(ctx, volume, spec.Image, map[string]string{labelSecrets: m.ID()}, files); err != nil {
		_ = d.sweepSecrets(ctx, m)
		return err
	}
	return nil
}

// sweepSecrets deletes the volumes of secrets that no container of an instance uses any
// more, even those that a crash left.
func (d *Driver) sweepSecrets(ctx context.Context, m instance.Managed) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), undoTimeout)
	defer cancel()
	list, err := d.api.VolumeList(ctx, client.VolumeListOptions{Filters: client.Filters{}.Add("label", labelSecrets+"="+m.ID())})
	if err != nil {
		return translate(err)
	}
	for _, v := range list.Items {
		if v.Labels[labelSecrets] != m.ID() { // do not rely on the filter alone
			continue
		}
		if err := d.deleteVolume(ctx, v.Name, labelSecrets, m.ID()); err != nil && !errdefs.IsConflict(err) {
			return err
		}
	}
	return nil
}

// withoutSecrets lists what is mounted in a container, but for the files of its secrets.
func withoutSecrets(c container.InspectResponse) []container.MountPoint {
	if c.Config == nil || c.Config.Labels[labelSecrets] == "" {
		return c.Mounts
	}
	return slices.DeleteFunc(slices.Clone(c.Mounts), func(m container.MountPoint) bool { return m.Name == c.Config.Labels[labelSecrets] })
}
