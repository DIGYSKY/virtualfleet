package docker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/volume"
	"github.com/moby/moby/client"

	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	// Where the helper has the volumes: each in a directory of its own, whose name
	// is the one that starts every path of the archives.
	saveMount = "/virtualfleet"
	saveName  = "data"

	dockerSocket = "/var/run/docker.sock"
	// localImages starts the names of what VirtualFleet builds: no registry has it.
	localImages = "localhost/virtualfleet/"
)

var _ driver.Saver = (*Driver)(nil)

func saveDir(n int) string { return path.Join(saveMount, strconv.Itoa(n)) }

// saved is a volume of a container.
type saved struct{ name, path string }

// volumesIn lists the volumes of a container, each once.
func volumesIn(c container.InspectResponse) []saved {
	var out []saved
	for _, m := range withoutSecrets(c) {
		if m.Type == mount.TypeVolume && m.Name != "" && !slices.ContainsFunc(out, func(s saved) bool { return s.name == m.Name }) {
			out = append(out, saved{m.Name, path.Clean(m.Destination)})
		}
	}
	slices.SortFunc(out, func(a, b saved) int { return strings.Compare(a.path, b.path) })
	return out
}

// Save implements driver.Saver.
func (d *Driver) Save(ctx context.Context, m instance.Managed, s driver.Saving) (driver.Saved, error) {
	out := driver.Saved{Consistency: backup.Clean}
	id, err := d.mustFind(ctx, m)
	if err != nil {
		return out, err
	}
	inspected, err := d.api.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return out, translate(err)
	}
	c := inspected.Container
	if s.Again && c.State != nil && c.State.Paused { // by the attempt that was interrupted
		if err := d.unpause(ctx, id); err != nil {
			return out, err
		}
		c.State.Paused = false
	}
	if s.Put == nil {
		if stopped(c) && s.Running && s.Mode == instance.StopMode {
			err = d.Start(ctx, m)
		}
		return out, err
	}
	if out.Warnings, err = d.missed(ctx, c); err != nil {
		return out, err
	}
	if err := d.saveImage(ctx, c, s); err != nil {
		return out, err
	}
	volumes := volumesIn(c)
	mounts := make([]mount.Mount, len(volumes))
	for n, v := range volumes {
		mounts[n] = mount.Mount{Type: mount.TypeVolume, Source: v.name, Target: path.Join(saveDir(n), saveName), ReadOnly: true, VolumeOptions: &mount.VolumeOptions{NoCopy: true}}
	}
	// Before anything stops: it may fail, and it takes a moment.
	reader, remove, err := d.helper(ctx, m, copierSuffix, c.Image, mounts)
	if err != nil {
		return out, err
	}
	defer remove()

	var resume func(context.Context) error
	if out.Consistency, resume, err = d.quiet(ctx, m, c, s); err != nil {
		return out, err
	}
	for n, v := range volumes {
		if err = d.saveVolume(ctx, reader, n, v, s); err != nil {
			err = fmt.Errorf("copy the volume %s: %w", v.name, err)
			break
		}
	}
	// Whatever happened, and even if nobody waits any more.
	after, cancel := context.WithTimeout(context.WithoutCancel(ctx), undoTimeout)
	defer cancel()
	if failed := resume(after); failed != nil {
		err = errors.Join(err, fmt.Errorf("the container %q could not go on: %w", m.Name(), failed))
	}
	return out, err
}

func stopped(c container.InspectResponse) bool {
	return c.State == nil || !c.State.Running && !c.State.Paused && !c.State.Restarting
}

// quiet keeps a container from writing. resume lets it go on.
func (d *Driver) quiet(ctx context.Context, m instance.Managed, c container.InspectResponse, s driver.Saving) (backup.Consistency, func(context.Context) error, error) {
	nothing := func(context.Context) error { return nil }
	switch {
	case stopped(c):
		if s.Again && s.Running && s.Mode == instance.StopMode { // by the attempt that was interrupted
			return backup.Clean, func(ctx context.Context) error { return d.Start(ctx, m) }, nil
		}
		return backup.Clean, nothing, nil
	case c.State.Paused: // someone chose it
		return backup.Crash, nothing, nil
	case s.Mode == instance.StopMode:
		if err := d.Stop(ctx, m, s.Timeout); err != nil {
			return "", nothing, errors.Join(err, d.Start(context.WithoutCancel(ctx), m))
		}
		return backup.Clean, func(ctx context.Context) error { return d.Start(ctx, m) }, nil
	case s.Mode == instance.LiveMode || c.State.Restarting:
		return backup.Live, nothing, nil
	}
	if _, err := d.api.ContainerPause(ctx, c.ID, client.ContainerPauseOptions{}); err != nil {
		return "", nothing, errors.Join(translate(err), d.unpause(context.WithoutCancel(ctx), c.ID))
	}
	return backup.Crash, func(ctx context.Context) error { return d.unpause(ctx, c.ID) }, nil
}

// unpause lets a container go on, if it is paused.
func (d *Driver) unpause(ctx context.Context, id string) error {
	now, err := d.api.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if isNotFound(err) || err == nil && (now.Container.State == nil || !now.Container.State.Paused) {
		return nil
	}
	if err == nil {
		_, err = d.api.ContainerUnpause(ctx, id, client.ContainerUnpauseOptions{})
	}
	return translate(err)
}

// missed says what the backup of a container does not have.
func (d *Driver) missed(ctx context.Context, c container.InspectResponse) ([]string, error) {
	var out []string
	for _, m := range c.Mounts {
		if m.Type == mount.TypeBind && m.Source != dockerSocket && m.Source != "/run/docker.sock" {
			out = append(out, fmt.Sprintf("the directory %s of the node is not in the backup", m.Source))
		}
	}
	for _, v := range volumesIn(c) {
		users, err := d.users(ctx, v.name, c.ID)
		if err != nil {
			return nil, err
		}
		for _, u := range users {
			if u.State == container.StateRunning {
				out = append(out, fmt.Sprintf("the container %s also uses the volume %s, and went on during the copy", nameOf(u), v.name))
			}
		}
	}
	return out, nil
}

func nameOf(s container.Summary) string {
	if len(s.Names) == 0 {
		return s.ID
	}
	return strings.TrimPrefix(s.Names[0], "/")
}

// users lists the containers that use a volume, but for one.
func (d *Driver) users(ctx context.Context, volume, but string) ([]container.Summary, error) {
	list, err := d.api.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: client.Filters{}.Add("volume", volume)})
	if err != nil {
		return nil, translate(err)
	}
	return slices.DeleteFunc(list.Items, func(s container.Summary) bool {
		return s.ID == but || !slices.ContainsFunc(s.Mounts, func(m container.MountPoint) bool { return m.Name == volume })
	}), nil
}

// saveImage keeps an image that no registry has.
func (d *Driver) saveImage(ctx context.Context, c container.InspectResponse, s driver.Saving) error {
	if c.Config == nil {
		return nil
	}
	name := c.Config.Image
	image, err := d.api.ImageInspect(ctx, name)
	if isNotFound(err) {
		return nil // its name was given to another one: the registry has it, or nobody
	}
	if err != nil {
		return translate(err)
	}
	if len(image.RepoDigests) > 0 && !strings.HasPrefix(name, localImages) {
		return nil
	}
	err = s.Put(backup.Part{Kind: backup.Image, Name: name}, func(to io.Writer) error {
		from, err := d.streams.ImageSave(ctx, []string{name})
		if err != nil {
			return translate(err)
		}
		defer func() { _ = from.Close() }()
		_, err = io.Copy(to, from)
		return err
	})
	if err != nil {
		return fmt.Errorf("copy the image %s: %w", name, err)
	}
	return nil
}

func (d *Driver) saveVolume(ctx context.Context, reader string, n int, v saved, s driver.Saving) error {
	return s.Put(backup.Part{Kind: backup.Volume, Name: v.name, Path: v.path}, func(to io.Writer) error {
		archive, err := d.streams.CopyFromContainer(ctx, reader, client.CopyFromContainerOptions{SourcePath: path.Join(saveDir(n), saveName)})
		if err != nil {
			return translate(err)
		}
		defer func() { _ = archive.Content.Close() }()
		_, err = io.Copy(to, archive.Content)
		return err
	})
}

// helper makes a container that never runs: Docker gives no other way to reach the
// files of a volume.
func (d *Driver) helper(ctx context.Context, m instance.Managed, suffix, image string, mounts []mount.Mount) (id string, remove func(), err error) {
	list, err := d.marked(ctx, m)
	if err != nil {
		return "", nil, err
	}
	name := m.Name() + suffix
	for _, s := range list { // left by a crash
		if slices.Contains(s.Names, "/"+name) {
			if err := d.discard(ctx, s.ID); err != nil {
				return "", nil, err
			}
		}
	}
	b := newBlueprint()
	b.config.Image, b.config.Cmd = image, []string{"true"}
	b.host.NetworkMode, b.host.Mounts = "none", mounts
	b.mark(m)
	if id, err = d.create(ctx, name, b); err != nil {
		return "", nil, err
	}
	return id, func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), undoTimeout)
		defer cancel()
		_ = d.discard(ctx, id)
	}, nil
}

// dismiss removes a container, and none of its volumes.
func (d *Driver) dismiss(ctx context.Context, id string) error {
	_, err := d.api.ContainerRemove(ctx, id, client.ContainerRemoveOptions{Force: true})
	if isNotFound(err) {
		return nil
	}
	return translate(err)
}

// refill is a volume whose content comes from a backup.
type refill struct {
	part   backup.Part
	name   string
	target string // where a volume that the settings do not name goes, or ""
	exists *volume.Volume
}

// refills says into which volume each part goes. from is the container that is
// there, if any.
func (d *Driver) refills(ctx context.Context, m instance.Managed, l driver.Loading, from *container.InspectResponse) ([]refill, error) {
	var out []refill
	for _, p := range l.Parts {
		if p.Kind != backup.Volume {
			continue
		}
		r := refill{part: p, name: p.Name}
		if renamed := l.Names[p.Name]; renamed != "" {
			r.name = renamed
		}
		if !slices.ContainsFunc(l.After.Mounts, func(v instance.Mount) bool { return v.Source == r.name }) {
			// The image wants it, and nobody named it.
			r.name, r.target = cloneName(m.Name(), p.Name, p.Path), p.Path
			if from != nil {
				i := slices.IndexFunc(from.Mounts, func(v container.MountPoint) bool {
					return v.Type == mount.TypeVolume && v.Name != "" && path.Clean(v.Destination) == p.Path
				})
				if i >= 0 {
					r.name = from.Mounts[i].Name
				}
			}
		}
		found, err := d.api.VolumeInspect(ctx, r.name, client.VolumeInspectOptions{})
		if err != nil && !isNotFound(err) {
			return nil, translate(err)
		}
		if err == nil {
			r.exists = &found.Volume
		}
		out = append(out, r)
	}
	return out, nil
}

// checkRefills refuses to empty what is not the one of the instance (ADR-0008).
func (d *Driver) checkRefills(ctx context.Context, m instance.Managed, l driver.Loading, refills []refill, current string) error {
	owned, err := d.Owned(ctx, m)
	if err != nil {
		return err
	}
	for _, r := range refills {
		if r.exists == nil {
			continue
		}
		if !slices.Contains(owned, r.name) {
			if l.Fresh {
				return instance.Errorf(instance.CodeNameTaken, "docker already has a volume named %q: choose another name", r.name)
			}
			return instance.Errorf(instance.CodeReadOnly, "the volume %q was not made for this instance, and VirtualFleet will not empty it: restore the backup beside, under another name", r.name)
		}
		if len(r.exists.Options) > 0 {
			return instance.Errorf(instance.CodeInvalid, "the volume %q keeps its files in a place of its own, that VirtualFleet cannot empty: restore the backup beside, under another name", r.name)
		}
		users, err := d.users(ctx, r.name, current)
		if err != nil {
			return err
		}
		users = slices.DeleteFunc(users, func(s container.Summary) bool {
			own := marker(s.Labels)
			return own != nil && own.ID == m.ID()
		})
		if len(users) > 0 {
			return instance.Errorf(instance.CodeInUse, "the container %q also uses the volume %q, which must be emptied: restore the backup beside, under another name", nameOf(users[0]), r.name)
		}
	}
	return nil
}

// CheckLoad implements driver.Saver.
func (d *Driver) CheckLoad(ctx context.Context, m instance.Managed, l driver.Loading) error {
	_, _, err := d.prepareLoad(ctx, m, l)
	return err
}

func (d *Driver) prepareLoad(ctx context.Context, m instance.Managed, l driver.Loading) (*container.InspectResponse, []refill, error) {
	current, old, err := d.versions(ctx, m)
	if err != nil {
		return nil, nil, err
	}
	if current == "" {
		current = old
	}
	var from *container.InspectResponse
	if current != "" {
		inspected, err := d.api.ContainerInspect(ctx, current, client.ContainerInspectOptions{})
		if err != nil {
			return nil, nil, translate(err)
		}
		from = &inspected.Container
	}
	refills, err := d.refills(ctx, m, l, from)
	if err != nil {
		return nil, nil, err
	}
	return from, refills, d.checkRefills(ctx, m, l, refills, current)
}

// Load implements driver.Saver. Compose and the other containers know the volumes by
// their name: they are deleted, made again and filled.
func (d *Driver) Load(ctx context.Context, m instance.Managed, l driver.Loading) error {
	from, refills, err := d.prepareLoad(ctx, m, l)
	if err != nil {
		return err
	}
	if from != nil && l.Fresh {
		return d.resumeLoad(ctx, m, l) // made last: nothing else is missing
	}
	if from != nil && !stopped(*from) {
		return instance.Errorf(instance.CodeRestart, "the container %q runs: its data cannot be replaced", m.Name())
	}
	// Everything that may fail for a reason of its own comes first.
	if err := d.loadImage(ctx, l); err != nil {
		return err
	}
	b, err := d.loadBlueprint(ctx, m, l, from, refills)
	if err != nil {
		return err
	}
	if from != nil {
		if err := d.removeAll(ctx, m); err != nil {
			return errors.Join(driver.ErrDamaged, err)
		}
	}
	fail := func(err error) error {
		if l.Fresh {
			return err // the instance goes away
		}
		return errors.Join(driver.ErrDamaged, err)
	}
	mounts := make([]mount.Mount, len(refills))
	for n, r := range refills {
		if err := d.renew(ctx, m, r); err != nil {
			return fail(err)
		}
		mounts[n] = mount.Mount{Type: mount.TypeVolume, Source: r.name, Target: path.Join(saveDir(n), saveName), VolumeOptions: &mount.VolumeOptions{NoCopy: true}}
	}
	if err := d.fill(ctx, m, l, refills, mounts); err != nil {
		return fail(err)
	}
	if err := d.ensureVolumes(ctx, m, l.After.Mounts); err != nil {
		return fail(err)
	}
	if err := d.giveSecrets(ctx, m, b, l.After); err != nil {
		return fail(err)
	}
	if _, err := d.create(ctx, m.Name(), b); err != nil {
		return fail(err)
	}
	_ = d.sweepSecrets(ctx, m) // those of the container that was there
	return d.resumeLoad(ctx, m, l)
}

func (d *Driver) resumeLoad(ctx context.Context, m instance.Managed, l driver.Loading) error {
	if !l.Running {
		return nil
	}
	return d.Start(ctx, m)
}

// loadImage makes sure that the node has the image, from the backup if no registry
// has it.
func (d *Driver) loadImage(ctx context.Context, l driver.Loading) error {
	_, err := d.api.ImageInspect(ctx, l.After.Image)
	if err == nil || !isNotFound(err) {
		return translate(err)
	}
	i := slices.IndexFunc(l.Parts, func(p backup.Part) bool { return p.Kind == backup.Image })
	if i < 0 {
		return d.pull(ctx, l.After.Image, "")
	}
	in, err := l.Open(l.Parts[i])
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	answer, err := d.streams.ImageLoad(ctx, in)
	if err != nil {
		return fmt.Errorf("put back the image: %w", translate(err))
	}
	defer func() { _ = answer.Close() }()
	if _, err := io.Copy(io.Discard, answer); err != nil {
		return fmt.Errorf("put back the image: %w", err)
	}
	if _, err := d.api.ImageInspect(ctx, l.After.Image); err != nil {
		return fmt.Errorf("put back the image: %w", translate(err))
	}
	return nil
}

// loadBlueprint says how to make the container again. What someone changed in the
// one that is there stays, but for the settings of the backup.
func (d *Driver) loadBlueprint(ctx context.Context, m instance.Managed, l driver.Loading, from *container.InspectResponse, refills []refill) (*blueprint, error) {
	node, err := d.surroundings(ctx, l.After)
	if err != nil {
		return nil, err
	}
	b, before, is := newBlueprint(), instance.Spec{}, changed(everything)
	if from != nil {
		if b, err = d.blueprintOf(ctx, *from); err != nil {
			return nil, err
		}
		changes := instance.Compare(instance.Container, l.Before, l.After)
		before, is = l.Before, func(settings ...string) bool { return instance.Touches(changes, settings...) }
	}
	if err := b.apply(before, l.After, node, is); err != nil {
		return nil, err
	}
	if l.Alone {
		b.isolate()
	}
	b.mark(m)
	delete(b.config.Labels, labelRevision)
	for _, r := range refills {
		if r.target == "" {
			continue
		}
		if !b.names(r.target) {
			b.host.Mounts = append(b.host.Mounts, mount.Mount{Type: mount.TypeVolume, Source: r.name, Target: r.target})
		}
		b.keep(r.name)
	}
	return b, nil
}

// removeAll removes the containers of an instance, and keeps their volumes.
func (d *Driver) removeAll(ctx context.Context, m instance.Managed) error {
	list, err := d.marked(ctx, m)
	if err != nil {
		return err
	}
	for _, s := range list {
		if err := d.dismiss(ctx, s.ID); err != nil {
			return err
		}
	}
	return nil
}

// renew makes a volume again, empty.
func (d *Driver) renew(ctx context.Context, m instance.Managed, r refill) error {
	again := client.VolumeCreateOptions{Name: r.name, Labels: labels(m.Marker())}
	if r.exists != nil {
		again.Driver = r.exists.Driver
		if len(r.exists.Labels) > 0 {
			again.Labels = r.exists.Labels
		}
		if _, err := d.api.VolumeRemove(ctx, r.name, client.VolumeRemoveOptions{}); err != nil && !isNotFound(err) {
			return fmt.Errorf("empty the volume %s: %w", r.name, translate(err))
		}
	}
	if _, err := d.api.VolumeCreate(ctx, again); err != nil {
		return fmt.Errorf("make the volume %s again: %w", r.name, translate(err))
	}
	return nil
}

func (d *Driver) fill(ctx context.Context, m instance.Managed, l driver.Loading, refills []refill, mounts []mount.Mount) error {
	if len(refills) == 0 {
		return nil
	}
	writer, remove, err := d.helper(ctx, m, copierSuffix, l.After.Image, mounts)
	if err != nil {
		return err
	}
	defer remove()
	for n, r := range refills {
		in, err := l.Open(r.part)
		if err != nil {
			return err
		}
		// Docker may stop reading at the end of the archive, before the one of the file.
		_, err = d.api.CopyToContainer(ctx, writer, client.CopyToContainerOptions{DestinationPath: saveDir(n), Content: io.NopCloser(in)})
		if err == nil {
			_, err = io.Copy(io.Discard, in)
		}
		_ = in.Close()
		if err != nil {
			return fmt.Errorf("fill the volume %s: %w", r.name, translate(err))
		}
	}
	return nil
}
