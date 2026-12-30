package docker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

var _ driver.Placer = (*Driver)(nil)

func (d *Driver) volumeAt(ctx context.Context, m instance.Managed, at string) (container.InspectResponse, saved, error) {
	id, err := d.mustFind(ctx, m)
	if err != nil {
		return container.InspectResponse{}, saved{}, err
	}
	inspected, err := d.api.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return container.InspectResponse{}, saved{}, translate(err)
	}
	volumes := volumesIn(inspected.Container)
	i := slices.IndexFunc(volumes, func(v saved) bool { return v.path == path.Clean(at) })
	if i < 0 {
		return inspected.Container, saved{}, instance.Errorf(instance.CodeInvalid, "the container %q no longer has a volume at %s: download the file instead", m.Name(), at)
	}
	return inspected.Container, volumes[i], nil
}

// CheckPlace implements driver.Placer.
func (d *Driver) CheckPlace(ctx context.Context, m instance.Managed, volume string) error {
	_, _, err := d.volumeAt(ctx, m, volume)
	return err
}

// Place implements driver.Placer. Docker refuses to put a file in the place of a directory,
// or the other way round.
func (d *Driver) Place(ctx context.Context, m instance.Managed, volume string, fill func(func(string) (bool, error), io.Writer) error) error {
	c, v, err := d.volumeAt(ctx, m, volume)
	if err != nil {
		return err
	}
	root := path.Join(saveDir(0), saveName)
	mounts := []mount.Mount{{Type: mount.TypeVolume, Source: v.name, Target: root, VolumeOptions: &mount.VolumeOptions{NoCopy: true}}}
	writer, remove, err := d.helper(ctx, m, copierSuffix, c.Image, mounts)
	if err != nil {
		return err
	}
	defer remove()
	// Docker answers nothing about a container while it writes in it: another one looks.
	looker, forget, err := d.helper(ctx, m, lookerSuffix, c.Image, mounts)
	if err != nil {
		return err
	}
	defer forget()
	missing := map[string]bool{}
	there := func(dir string) (bool, error) {
		if missing[path.Dir(dir)] {
			missing[dir] = true
			return false, nil
		}
		found, err := d.api.ContainerStatPath(ctx, looker, client.ContainerStatPathOptions{Path: path.Join(root, dir)})
		if isNotFound(err) {
			missing[dir] = true
			return false, nil
		}
		return found.Stat.Mode.IsDir(), translate(err)
	}
	reader, archive := io.Pipe()
	filled := make(chan error, 1)
	go func() {
		err := fill(there, archive)
		_ = archive.CloseWithError(err)
		filled <- err
	}()
	// Kept open: the client closes what it sends once it has read it, and what follows would then
	// take a success for a failure.
	content := io.NopCloser(reader)
	_, err = d.api.CopyToContainer(ctx, writer, client.CopyToContainerOptions{DestinationPath: root, Content: content})
	if err == nil {
		_, err = io.Copy(io.Discard, reader) // Docker may stop at the end of the archive
	}
	_ = reader.CloseWithError(errStoppedReading)
	if failed := <-filled; failed != nil && !errors.Is(failed, errStoppedReading) {
		return failed // the reason of the other one
	}
	if err != nil {
		return fmt.Errorf("write in the volume %s: %w", v.name, translate(err))
	}
	return nil
}

var errStoppedReading = errors.New("docker stopped reading")
