package docker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/containerd/errdefs"
	dockerspec "github.com/moby/docker-image-spec/specs-go/v1"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

type imageConfig = dockerspec.DockerOCIImageConfig

const (
	backupSuffix = "-vf-old"  // a container that another one is replacing
	copierSuffix = "-vf-copy" // never runs: it only holds the volumes to fill
	lookerSuffix = "-vf-look" // nor does this one, which tells what they have meanwhile

	settle     = 3 * time.Second // a program that cannot start fails within it
	settlePoll = 250 * time.Millisecond

	// A rollback and a cleanup go on when the operation has run out of time.
	undoTimeout = 2 * time.Minute
)

// isHelper recognizes the containers that never stand for the instance.
func isHelper(m instance.Managed, s container.Summary) bool {
	return slices.Contains(s.Names, "/"+m.Name()+copierSuffix) || slices.Contains(s.Names, "/"+m.Name()+lookerSuffix) || slices.Contains(s.Names, "/"+m.Name()+comingSuffix)
}

func isNotFound(err error) bool { return errdefs.IsNotFound(err) }

// versions finds the container of an instance, and the one that it is replacing
// after a crash. Either may be missing.
func (d *Driver) versions(ctx context.Context, m instance.Managed) (current, old string, err error) {
	if err := m.Check(); err != nil {
		return "", "", err
	}
	list, err := d.marked(ctx, m)
	if err != nil {
		return "", "", err
	}
	for _, s := range list {
		if slices.Contains(s.Names, "/"+m.Name()+backupSuffix) {
			old = s.ID
		}
	}
	list = slices.DeleteFunc(list, func(s container.Summary) bool { return s.ID == old })
	current, err = choose(m, list)
	return current, old, err
}

// Change implements driver.Driver. A container cannot change much once it is
// made: another one replaces it, with the same volumes. The old one stays aside
// until the new one runs, and comes back if it does not.
func (d *Driver) Change(ctx context.Context, m instance.Managed, c driver.Change) error {
	current, old, err := d.versions(ctx, m)
	if err != nil {
		return err
	}
	if current == "" && old == "" {
		if c.Force || c.Reattach {
			return d.Create(ctx, m, c.After)
		}
		return instance.Errorf(instance.CodeNotFound, "the container of %q no longer exists in docker", m.Name())
	}
	changes := instance.Compare(instance.Container, c.Before, c.After)
	if old == "" && !c.Force && !c.Reattach && !c.Renew && instance.Heaviest(changes) == instance.Live {
		if err := d.update(ctx, current, c.After, changes); err != nil || !instance.Touches(changes, "nics") {
			return err
		}
		return d.join(ctx, current, c.Before.NICs, c.After)
	}
	r := replacement{d: d, m: m, current: current, old: old, running: c.Restart, timeout: c.Timeout, drain: c.Drain, revision: revisionOf(c.After), rollout: c.Rollout}
	if c.Rollout != nil {
		if err := r.removeComing(ctx); err != nil {
			return err
		}
		r.apart = func(from container.InspectResponse) bool { return c.Restart && sideBySide(c.After, from) }
	}
	if err := r.tidy(ctx); err != nil {
		return err
	}
	err = r.run(ctx, func(from container.InspectResponse) (*blueprint, error) {
		policy := c.After.Pull
		if c.Renew && policy != "never" {
			policy = "always"
		}
		if err := d.pull(ctx, c.After.Image, policy); err != nil {
			return nil, err
		}
		if err := d.ensureVolumes(ctx, m, c.After.Mounts); err != nil {
			return nil, err
		}
		b, err := d.blueprintOf(ctx, from)
		if err != nil {
			return nil, err
		}
		node, err := d.surroundings(ctx, c.After)
		if err != nil {
			return nil, err
		}
		is := func(settings ...string) bool { return c.Force || instance.Touches(changes, settings...) }
		before := c.Before
		if c.Force { // what someone added goes away too
			actual, err := d.settings(ctx, from)
			if err != nil {
				return nil, translate(err)
			}
			before = actual.Over(instance.Container, before)
		}
		if err := b.apply(before, c.After, node, is); err != nil {
			return nil, err
		}
		b.mark(m)
		b.config.Labels[labelRevision] = r.revision
		if is("file_values") {
			err = d.giveSecrets(ctx, m, b, c.After)
		}
		return b, err
	})
	if len(c.Before.FileValues)+len(c.After.FileValues) > 0 {
		_ = d.sweepSecrets(ctx, m) // else, the next change or the deletion does it
	}
	return err
}

// revisionOf tells for which settings a container was made.
func revisionOf(spec instance.Spec) string {
	text, _ := json.Marshal(spec) // only plain values
	sum := sha256.Sum256(text)
	return hex.EncodeToString(sum[:8])
}

func (b *blueprint) mark(m instance.Managed) {
	if b.config.Labels == nil {
		b.config.Labels = map[string]string{}
	}
	maps.Copy(b.config.Labels, labels(m.Marker()))
}

// update changes the limits of a container without stopping it.
func (d *Driver) update(ctx context.Context, id string, spec instance.Spec, changes []instance.Changed) error {
	is := func(settings ...string) bool { return instance.Touches(changes, settings...) }
	var options client.ContainerUpdateOptions
	b := newBlueprint()
	b.applyLimits(spec, is)
	if is("memory", "swap") && spec.Swap == nil {
		// Docker keeps the old limit otherwise, and refuses a memory above it.
		b.host.MemorySwap = 2 * spec.Memory
	}
	if is("pids") && spec.Pids == 0 {
		b.host.PidsLimit = new(int64(-1))
	}
	if is("vcpu", "memory", "swap", "cpuset", "pids") {
		options.Resources = &b.host.Resources
	}
	if is("restart") {
		options.RestartPolicy = &container.RestartPolicy{Name: container.RestartPolicyMode(restartOf(spec))}
	}
	if options.Resources == nil && options.RestartPolicy == nil {
		return nil // Docker has nothing to know
	}
	_, err := d.api.ContainerUpdate(ctx, id, options)
	return translate(err)
}

// join puts a container on other networks without stopping it. Those where
// someone connected it by hand stay.
func (d *Driver) join(ctx context.Context, id string, before []string, after instance.Spec) error {
	inspected, err := d.api.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return translate(err)
	}
	var on map[string]*network.EndpointSettings
	if s := inspected.Container.NetworkSettings; s != nil {
		on = s.Networks
	}
	var added []string
	for _, name := range after.NICs {
		if on[name] != nil {
			continue
		}
		if _, err := d.api.NetworkConnect(ctx, name, client.NetworkConnectOptions{Container: id, EndpointConfig: secondary()}); err != nil {
			err = fmt.Errorf("cannot connect the container to the network %q: %w", name, translate(err))
			return errors.Join(err, d.disconnect(context.WithoutCancel(ctx), id, added)) // as it was
		}
		added = append(added, name)
	}
	return d.disconnect(ctx, id, slices.DeleteFunc(slices.Clone(before), func(name string) bool {
		return on[name] == nil || name == networkOf(after) || slices.Contains(after.NICs, name)
	}))
}

func (d *Driver) disconnect(ctx context.Context, id string, networks []string) error {
	for _, name := range networks {
		if _, err := d.api.NetworkDisconnect(ctx, name, client.NetworkDisconnectOptions{Container: id}); err != nil && !isNotFound(err) {
			return fmt.Errorf("cannot disconnect the container from the network %q: %w", name, translate(err))
		}
	}
	return nil
}

// replacement puts a container in place of another.
type replacement struct {
	d       *Driver
	m       instance.Managed
	current string // the container that has the name, if any
	old     string // the one that was put aside, if any
	running bool   // it runs, and may stop for a while
	timeout time.Duration
	drain   func(context.Context)
	// revision is on the containers made for the new settings.
	revision string
	rollout  *instance.Rollout // nil unless it is a new version of the program
	// apart says whether the two versions can run at the same time.
	apart func(from container.InspectResponse) bool
}

// tidy removes what is left of an earlier replacement that went to its end.
func (r *replacement) tidy(ctx context.Context) error {
	if r.old == "" || r.current == "" {
		return nil
	}
	inspected, err := r.d.api.ContainerInspect(ctx, r.current, client.ContainerInspectOptions{})
	if err != nil {
		return translate(err)
	}
	if c := inspected.Container.Config; c != nil && c.Labels[labelRevision] == r.revision {
		return nil // the replacement in progress, after a crash
	}
	if err := r.removeOld(ctx); err != nil {
		return err
	}
	r.old = ""
	return nil
}

func (r *replacement) removeOld(ctx context.Context) error {
	_, err := r.d.api.ContainerRemove(ctx, r.old, client.ContainerRemoveOptions{Force: true})
	if isNotFound(err) {
		return nil
	}
	return translate(err)
}

func (r *replacement) run(ctx context.Context, plan func(from container.InspectResponse) (*blueprint, error)) error {
	if r.old == "" || r.current == "" {
		from := r.current
		if from == "" {
			from = r.old
		}
		done, err := r.swap(ctx, from, plan)
		if err != nil {
			return errors.Join(err, r.undo(ctx))
		}
		if done {
			return nil
		}
	} // else a crash happened after the creation: only the end is missing
	if r.running {
		if err := r.start(ctx); err != nil {
			return errors.Join(err, r.undo(ctx))
		}
	}
	r.forgetOld(ctx)
	return nil
}

// forgetOld ends a change that is done. If Docker keeps the old container, the
// next change or the deletion of the instance removes it.
func (r *replacement) forgetOld(ctx context.Context) {
	for range 3 {
		if r.removeOld(ctx) == nil {
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(settlePoll):
		}
	}
}

// swap puts a new container, stopped, in place of the other one. done tells that
// it already runs, and that nothing is left to do.
func (r *replacement) swap(ctx context.Context, id string, plan func(from container.InspectResponse) (*blueprint, error)) (done bool, err error) {
	inspected, err := r.d.api.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return false, translate(err)
	}
	from := inspected.Container
	if from.State != nil && (from.State.Running || from.State.Paused) && !r.running {
		return false, instance.Errorf(instance.CodeRestart, "the container %q runs: this change needs to restart it", r.m.Name())
	}
	b, err := plan(from) // everything that takes time, before it stops
	if err != nil {
		return false, err
	}
	if r.current != "" && r.apart != nil && r.apart(from) {
		return true, r.beside(ctx, b)
	}
	if r.current != "" {
		if r.running {
			if r.drain != nil {
				r.drain(ctx)
			}
			seconds := int(r.timeout.Round(time.Second).Seconds())
			if _, err := r.d.api.ContainerStop(ctx, r.current, client.ContainerStopOptions{Timeout: &seconds}); err != nil {
				return false, translate(err)
			}
		}
		_, err := r.d.api.ContainerRename(ctx, r.current, client.ContainerRenameOptions{NewName: r.m.Name() + backupSuffix})
		if err != nil {
			return false, errors.Join(translate(err), r.again(ctx, r.current))
		}
		r.old, r.current = r.current, ""
	}
	r.current, err = r.d.create(ctx, r.m.Name(), b)
	return false, err
}

// again starts a container that was stopped for nothing.
func (r *replacement) again(ctx context.Context, id string) error {
	if !r.running {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), undoTimeout)
	defer cancel()
	_, err := r.d.api.ContainerStart(ctx, id, client.ContainerStartOptions{})
	return translate(err)
}

// start makes sure that the program of the new container holds.
func (r *replacement) start(ctx context.Context) error {
	if r.rollout != nil {
		return r.d.launch(ctx, r.current, r.rollout)
	}
	if _, err := r.d.api.ContainerStart(ctx, r.current, client.ContainerStartOptions{}); err != nil {
		return translate(err)
	}
	for end := time.Now().Add(settle); time.Now().Before(end); {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(settlePoll):
		}
		now, err := r.d.api.ContainerInspect(ctx, r.current, client.ContainerInspectOptions{})
		if err != nil {
			return translate(err)
		}
		if s := now.Container.State; s != nil && (s.Restarting || !s.Running && s.ExitCode != 0) {
			return instance.Errorf(instance.CodeInvalid, "with these settings, the program of %q ends at once, with the code %d: the container is back as it was", r.m.Name(), s.ExitCode)
		}
	}
	return nil
}

// undo puts the old container back.
func (r *replacement) undo(ctx context.Context) error {
	if r.old == "" {
		return nil
	}
	if ctx.Err() != nil && !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil // the server stops: the next one will finish the work
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), undoTimeout)
	defer cancel()
	if r.current != "" {
		if _, err := r.d.api.ContainerRemove(ctx, r.current, client.ContainerRemoveOptions{Force: true}); err != nil && !isNotFound(err) {
			return fmt.Errorf("cannot remove the new container: %w", translate(err))
		}
	}
	if _, err := r.d.api.ContainerRename(ctx, r.old, client.ContainerRenameOptions{NewName: r.m.Name()}); err != nil {
		return fmt.Errorf("cannot give its name back to the old container: %w", translate(err))
	}
	return r.again(ctx, r.old)
}

// create makes a container from a blueprint, stopped.
func (d *Driver) create(ctx context.Context, name string, b *blueprint) (string, error) {
	options := client.ContainerCreateOptions{Name: name, Config: b.config, HostConfig: b.host}
	if len(b.networks) > 0 {
		options.NetworkingConfig = &network.NetworkingConfig{EndpointsConfig: b.networks}
	}
	created, err := d.api.ContainerCreate(ctx, options)
	if errdefs.IsConflict(err) {
		return "", instance.Errorf(instance.CodeNameTaken, "docker already has a container named %q", name)
	}
	return created.ID, translate(err)
}

// Clone implements driver.Driver. The volumes are copied, and the directories of
// the node stay shared.
func (d *Driver) Clone(ctx context.Context, m, source instance.Managed, c driver.Change) error {
	if found, err := d.find(ctx, m); err != nil || found != "" {
		return err // nil when it already exists: nothing left to do
	}
	id, err := d.mustFind(ctx, source)
	if err != nil {
		return err
	}
	inspected, err := d.api.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return translate(err)
	}
	from := inspected.Container
	if from.State != nil && (from.State.Running || from.State.Paused) {
		return instance.Errorf(instance.CodeInvalid, "the container %q runs: its volumes can only be copied once it is stopped", source.Name())
	}
	if err := d.pull(ctx, c.After.Image, c.After.Pull); err != nil {
		return err
	}
	b, err := d.blueprintOf(ctx, from)
	if err != nil {
		return err
	}
	delete(b.config.Labels, labelVolumes)
	delete(b.config.Labels, labelRevision)
	node, err := d.surroundings(ctx, c.After)
	if err != nil {
		return err
	}
	changes := instance.Compare(instance.Container, c.Before, c.After)
	if err := b.apply(c.Before, c.After, node, func(settings ...string) bool { return instance.Touches(changes, settings...) }); err != nil {
		return err
	}
	b.mark(m)
	for _, endpoint := range b.networks { // two containers cannot answer to the same
		endpoint.Aliases, endpoint.IPAMConfig, endpoint.Links = nil, nil, nil
	}
	if endpoint := b.networks[networkOf(c.After)]; endpoint != nil && c.After.ShareNetwork == "" {
		endpoint.Aliases = c.After.Aliases // unless it was asked for
	}
	copies, err := d.ownVolumes(ctx, m, from, b)
	if err != nil {
		return err
	}
	if err := d.copyVolumes(ctx, m, from, copies); err != nil {
		return err
	}
	if err := d.giveSecrets(ctx, m, b, c.After); err != nil {
		return err
	}
	if _, err = d.create(ctx, m.Name(), b); err != nil {
		_ = d.sweepSecrets(ctx, m)
	}
	return err
}

// ownVolumes gives a clone its own volumes, and returns what must be copied into
// them: the target of each one in the source, and the name of the new volume.
func (d *Driver) ownVolumes(ctx context.Context, m instance.Managed, from container.InspectResponse, b *blueprint) (map[string]string, error) {
	copies := map[string]string{}
	for _, v := range withoutSecrets(from) {
		if v.Type != mount.TypeVolume {
			continue
		}
		i := slices.IndexFunc(b.host.Mounts, func(n mount.Mount) bool { return path.Clean(n.Target) == path.Clean(v.Destination) })
		name := ""
		if i >= 0 && b.host.Mounts[i].Type == mount.TypeVolume && b.host.Mounts[i].Source != v.Name {
			name = b.host.Mounts[i].Source // the spec already names another one
		}
		if name == "" {
			name = cloneName(m.Name(), v.Name, v.Destination)
			b.unmount(v.Destination)
			b.host.Mounts = append(b.host.Mounts, mount.Mount{Type: mount.TypeVolume, Source: name, Target: v.Destination, ReadOnly: !v.RW})
		}
		copies[v.Destination] = name
	}
	var mounts []instance.Mount
	for _, name := range copies {
		existing, err := d.api.VolumeInspect(ctx, name, client.VolumeInspectOptions{})
		if err != nil && !isNotFound(err) {
			return nil, translate(err)
		}
		if own := marker(existing.Volume.Labels); err == nil && (own == nil || own.ID != m.ID()) {
			return nil, instance.Errorf(instance.CodeNameTaken, "docker already has a volume named %q: nothing was copied into it", name)
		}
		mounts = append(mounts, instance.Mount{Source: name})
	}
	return copies, d.ensureVolumes(ctx, m, mounts)
}

func cloneName(instance, volume, target string) string {
	if len(volume) == 64 { // Docker chose it
		volume = strings.Trim(strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
				return r
			}
			return '-'
		}, strings.ToLower(target)), "-")
	}
	return instance + "-" + volume
}

// copyVolumes fills the volumes of a clone through a container that never runs:
// Docker gives no other way to write into a volume.
func (d *Driver) copyVolumes(ctx context.Context, m instance.Managed, from container.InspectResponse, copies map[string]string) error {
	if len(copies) == 0 {
		return nil
	}
	name := m.Name() + copierSuffix
	list, err := d.marked(ctx, m)
	if err != nil {
		return err
	}
	for _, s := range list { // left by a crash
		if isHelper(m, s) {
			if err := d.discard(ctx, s.ID); err != nil {
				return err
			}
		}
	}
	b := newBlueprint()
	b.config.Image, b.config.Cmd = from.Image, []string{"true"}
	b.host.NetworkMode = "none"
	b.mark(m)
	for target, volume := range copies {
		b.host.Mounts = append(b.host.Mounts, mount.Mount{
			Type: mount.TypeVolume, Source: volume, Target: target, VolumeOptions: &mount.VolumeOptions{NoCopy: true},
		})
	}
	copier, err := d.create(ctx, name, b)
	if err != nil {
		return err
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), undoTimeout)
		defer cancel()
		_ = d.discard(ctx, copier)
	}()
	for target := range copies {
		if err := d.copyDirectory(ctx, from.ID, copier, target); err != nil {
			return fmt.Errorf("copy the volume of %s: %w", target, translate(err))
		}
	}
	return nil
}

func (d *Driver) copyDirectory(ctx context.Context, from, to, directory string) error {
	archive, err := d.streams.CopyFromContainer(ctx, from, client.CopyFromContainerOptions{SourcePath: directory})
	if err != nil {
		return err
	}
	defer func() { _ = archive.Content.Close() }()
	_, err = d.api.CopyToContainer(ctx, to, client.CopyToContainerOptions{
		DestinationPath: path.Dir(path.Clean(directory)), Content: archive.Content,
	})
	return err
}
