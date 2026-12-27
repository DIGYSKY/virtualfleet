package docker

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	// comingSuffix is on a new version that runs beside the one it will replace.
	comingSuffix = "-vf-new"
	// handover leaves the entrypoints the time to see the new version, before the
	// old one stops.
	handover = 3 * time.Second

	lastWords     = 15   // lines, of a version that does not hold
	lastWordsSize = 2000 // bytes
	dialTimeout   = 2 * time.Second
)

// removeComing removes a new version that a crash left there: it never served.
func (r *replacement) removeComing(ctx context.Context) error {
	list, err := r.d.marked(ctx, r.m)
	if err != nil {
		return err
	}
	for _, s := range list {
		if slices.Contains(s.Names, "/"+r.m.Name()+comingSuffix) {
			if err := r.d.discard(ctx, s.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func (d *Driver) discard(ctx context.Context, id string) error {
	_, err := d.api.ContainerRemove(ctx, id, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
	if isNotFound(err) {
		return nil
	}
	return translate(err)
}

// sideBySide says whether two versions can run at the same time. They cannot
// share what they write, nor an address or a port.
func sideBySide(spec instance.Spec, from container.InspectResponse) bool {
	if from.State == nil || !from.State.Running || from.HostConfig == nil {
		return false
	}
	writes := slices.ContainsFunc(spec.Mounts, func(m instance.Mount) bool { return !m.ReadOnly }) ||
		slices.ContainsFunc(from.Mounts, func(m container.MountPoint) bool { return m.RW && m.Type != mount.TypeTmpfs })
	mode := from.HostConfig.NetworkMode
	return !writes && len(spec.Ports) == 0 && spec.IP == "" && spec.IP6 == "" && spec.MAC == "" && spec.ShareNetwork == "" && len(spec.Devices) == 0 &&
		!mode.IsHost() && !mode.IsContainer()
}

// beside starts the new version while the old one still serves, then swaps them.
func (r *replacement) beside(ctx context.Context, b *blueprint) error {
	next, err := r.d.create(ctx, r.m.Name()+comingSuffix, b)
	if err != nil {
		return err
	}
	giveUp := func(err error) error {
		if ctx.Err() != nil && !errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return err // the server stops: the next one will start again
		}
		after, cancel := context.WithTimeout(context.WithoutCancel(ctx), undoTimeout)
		defer cancel()
		return errors.Join(err, r.d.discard(after, next))
	}
	if err := r.d.launch(ctx, next, r.rollout); err != nil {
		return giveUp(err)
	}
	rename := func(ctx context.Context, id, name string) error {
		_, err := r.d.api.ContainerRename(ctx, id, client.ContainerRenameOptions{NewName: name})
		return translate(err)
	}
	if err := rename(ctx, r.current, r.m.Name()+backupSuffix); err != nil {
		return giveUp(err)
	}
	if err := rename(ctx, next, r.m.Name()); err != nil {
		after, cancel := context.WithTimeout(context.WithoutCancel(ctx), undoTimeout)
		defer cancel()
		return giveUp(errors.Join(err, rename(after, r.current, r.m.Name())))
	}
	r.old, r.current = r.current, next
	// From here on, the new version is the one: what fails only concerns the old.
	select {
	case <-ctx.Done():
	case <-time.After(handover):
	}
	seconds := int(r.timeout.Round(time.Second).Seconds())
	_, _ = r.d.api.ContainerStop(ctx, r.old, client.ContainerStopOptions{Timeout: &seconds})
	r.forgetOld(ctx)
	return nil
}

// launch starts a new version, and waits until it holds.
func (d *Driver) launch(ctx context.Context, id string, rollout *instance.Rollout) error {
	if _, err := d.api.ContainerStart(ctx, id, client.ContainerStartOptions{}); err != nil {
		return translate(err)
	}
	return d.hold(ctx, id, rollout)
}

// Await implements driver.Roller.
func (d *Driver) Await(ctx context.Context, m instance.Managed, rollout instance.Rollout) error {
	id, err := d.mustFind(ctx, m)
	if err != nil {
		return err
	}
	return d.hold(ctx, id, &rollout)
}

func (d *Driver) hold(ctx context.Context, id string, rollout *instance.Rollout) error {
	began := time.Now()
	limit := began.Add(max(settle, time.Duration(rollout.Wait)*time.Second))
	problem := ""
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(settlePoll):
		}
		inspected, err := d.api.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
		if err != nil {
			return translate(err)
		}
		now := inspected.Container
		if s := now.State; s != nil && (s.Restarting || !s.Running) {
			if (rollout.MayEnd || rollout.MustEnd) && !s.Restarting && s.ExitCode == 0 {
				return nil
			}
			return d.failed(ctx, id, fmt.Sprintf("the program ends at once, with the code %d", s.ExitCode))
		}
		if rollout.MustEnd {
			if time.Now().After(limit) {
				return d.failed(ctx, id, fmt.Sprintf("the program has not ended its work after %s", limit.Sub(began).Round(time.Second)))
			}
			continue
		}
		ready := false
		if ready, problem = d.ready(ctx, now, rollout.Port); ready && time.Since(began) >= settle {
			return nil
		}
		if problem != "" && now.State != nil && now.State.Health != nil && now.State.Health.Status == container.Unhealthy {
			return d.failed(ctx, id, problem)
		}
		if time.Now().After(limit) {
			return d.failed(ctx, id, fmt.Sprintf("%s after %s", problem, limit.Sub(began).Round(time.Second)))
		}
	}
}

// ready says whether a version can serve, or why it cannot yet.
func (d *Driver) ready(ctx context.Context, c container.InspectResponse, port uint16) (bool, string) {
	if c.State != nil && c.State.Health != nil && c.State.Health.Status != container.NoHealthcheck && c.State.Health.Status != "" {
		if c.State.Health.Status == container.Healthy {
			return true, ""
		}
		return false, "the health check of the program does not pass"
	}
	address := d.reach(ctx, c)
	if port == 0 || address == "" {
		return true, ""
	}
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	conn, err := d.connect(ctx, net.JoinHostPort(address, strconv.Itoa(int(port))))
	if instance.CodeOf(err) == instance.CodeUnavailable { // the VM has no door to it: nobody can tell
		return true, ""
	}
	if err != nil {
		return false, fmt.Sprintf("nothing answers on the port %d of the program", port)
	}
	_ = conn.Close()
	return true, ""
}

func (d *Driver) connect(ctx context.Context, address string) (net.Conn, error) {
	if d.cross != nil {
		return d.cross(ctx, address)
	}
	var dialer net.Dialer
	return dialer.DialContext(ctx, "tcp", address)
}

// Through says how the node reaches the containers of a Docker that is not its own.
// It comes before any other call.
func (d *Driver) Through(cross func(ctx context.Context, address string) (net.Conn, error)) {
	d.cross = cross
}

// reach returns the address at which the node reaches a container, or "" when it
// cannot tell: the node does not reach the containers of a macvlan network.
func (d *Driver) reach(ctx context.Context, c container.InspectResponse) string {
	if !d.node && d.cross == nil || c.HostConfig == nil || c.NetworkSettings == nil {
		return ""
	}
	if c.HostConfig.NetworkMode.IsHost() {
		return "127.0.0.1"
	}
	for name, e := range c.NetworkSettings.Networks {
		list := addresses(e)
		if len(list) == 0 {
			continue
		}
		n, err := d.api.NetworkInspect(ctx, name, client.NetworkInspectOptions{})
		if err == nil && n.Network.Driver == "bridge" {
			return list[0]
		}
	}
	return ""
}

// failed adds what a version wrote last: its container goes away. The first line
// stands on its own.
func (d *Driver) failed(ctx context.Context, id, problem string) error {
	var words []string
	lines, err := d.Logs(ctx, id, instance.LogOptions{Tail: lastWords})
	if err == nil {
		for line, err := range lines {
			if err != nil {
				break
			}
			words = append(words, line.Text)
		}
	}
	text := strings.Join(words, "\n")
	if len(text) > lastWordsSize {
		text = strings.ToValidUTF8(text[len(text)-lastWordsSize:], "")
	}
	if text != "" {
		problem += "\n" + text
	}
	return instance.Errorf(instance.CodeInvalid, "%s", problem)
}
