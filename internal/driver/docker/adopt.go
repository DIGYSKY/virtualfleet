package docker

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	composeLabels = "com.docker.compose."
	labelService  = composeLabels + "service"
	labelFiles    = composeLabels + "project.config_files"
	labelTask     = "com.docker.swarm.task.id"

	defaultSharedMemory = 64 << 20

	stopPatience   = 10 * time.Second // Docker's own, before it kills
	usualPause     = 10 * time.Second // to stop a container and to start another
	healthPatience = time.Minute
	maxPatience    = 10 * time.Minute
	shownLost      = 5
	shownCheck     = 300 // characters
)

// Examine implements driver.Driver.
func (d *Driver) Examine(ctx context.Context, engineID string) (instance.Adoptable, error) {
	inspected, err := d.api.ContainerInspect(ctx, engineID, client.ContainerInspectOptions{})
	if isNotFound(err) {
		return instance.Adoptable{}, instance.Errorf(instance.CodeNotFound, "container %s no longer exists", engineID)
	}
	if err != nil {
		return instance.Adoptable{}, translate(err)
	}
	from := inspected.Container
	b, err := d.adopted(ctx, from)
	if err != nil {
		return instance.Adoptable{}, err
	}
	out := instance.Adoptable{
		Kind: instance.Container, Spec: b.spec(), Origin: originOf(from), Obstacle: obstacle(from), Recreated: true,
		Pause: stopPause(from),
	}
	if from.Config != nil {
		labels := from.Config.Labels
		out.Project, out.Service = labels[labelProject], labels[labelService]
		if files := labels[labelFiles]; files != "" {
			out.Files = strings.Split(files, ",")
		}
		if m := marker(labels); m != nil { // VirtualFleet made it, then lost its state
			out.ID, out.Recreated, out.Pause = m.ID, false, 0
			owned, err := d.volumesOf(ctx, m.ID)
			if err != nil {
				return instance.Adoptable{}, err
			}
			out.Owned = owned
		}
	}
	if out.Spec.ShareNetwork != "" {
		holder, err := d.api.ContainerInspect(ctx, out.Spec.ShareNetwork, client.ContainerInspectOptions{})
		if err != nil && !isNotFound(err) {
			return out, translate(err)
		}
		if err == nil {
			out.Spec.ShareNetwork = strings.TrimPrefix(holder.Container.Name, "/")
		}
	}
	out.Networks = slices.Sorted(maps.Keys(b.networks))
	for _, m := range withoutSecrets(from) {
		if m.Type != mount.TypeVolume && m.Type != mount.TypeBind {
			continue
		}
		source := m.Name
		if source == "" {
			source = m.Source
		}
		out.Volumes = append(out.Volumes, instance.Mount{Source: source, Target: m.Destination, ReadOnly: !m.RW})
	}
	slices.SortFunc(out.Volumes, func(a, b instance.Mount) int { return strings.Compare(a.Target, b.Target) })
	if from.Config != nil && b.config.Image != from.Config.Image {
		out.Spec.Image, out.ImageMoved = from.Config.Image, true
	}
	if out.Recreated {
		out.Lost, out.LostCount = d.lost(ctx, from)
	}
	return out, nil
}

func originOf(c container.InspectResponse) instance.Origin {
	out := instance.Origin{EngineID: c.ID, Name: strings.TrimPrefix(c.Name, "/")}
	if s := c.State; s != nil {
		out.Running = s.Running || s.Restarting
		out.Healthy = s.Running && s.Health != nil && s.Health.Status == container.Healthy
	}
	if c.HostConfig != nil {
		out.Restart, out.Retries = string(c.HostConfig.RestartPolicy.Name), c.HostConfig.RestartPolicy.MaximumRetryCount
	}
	return out
}

func obstacle(c container.InspectResponse) instance.Obstacle {
	h := c.HostConfig
	switch {
	case c.Config != nil && c.Config.Labels[labelTask] != "":
		return instance.Swarm
	case h != nil && h.AutoRemove:
		return instance.AutoRemove
	case h != nil && (h.PidMode.IsContainer() || h.IpcMode.IsContainer()):
		return instance.SharesMore
	case c.State != nil && c.State.Paused:
		return instance.PausedNow
	default:
		return ""
	}
}

// stopPause estimates how long a container is unreachable while another one
// takes its place.
func stopPause(c container.InspectResponse) time.Duration {
	if c.State == nil || !c.State.Running {
		return 0
	}
	out := usualPause
	if c.State.Health != nil && c.Config != nil && c.Config.Healthcheck != nil {
		out += firstCheck(*c.Config.Healthcheck)
	}
	return out
}

// firstCheck is when Docker first knows whether a container is healthy.
func firstCheck(h container.HealthConfig) time.Duration {
	interval := h.Interval
	if interval <= 0 {
		interval = 30 * time.Second // the default of Docker
	}
	if h.StartPeriod > 0 {
		often := h.StartInterval
		if often <= 0 {
			often = 5 * time.Second // the default of Docker
		}
		interval = min(interval, often)
	}
	return interval
}

// lost lists files that a container has outside of its volumes. What a program
// writes anew each time it starts does not count.
func (d *Driver) lost(ctx context.Context, c container.InspectResponse) ([]string, int) {
	diff, err := d.api.ContainerDiff(ctx, c.ID, client.ContainerDiffOptions{})
	if err != nil {
		return nil, 0 // an indication, and no more
	}
	mounted := make([]string, 0, len(c.Mounts))
	for _, m := range c.Mounts {
		mounted = append(mounted, path.Clean(m.Destination))
	}
	var paths []string
	for _, change := range diff.Changes {
		if change.Kind == container.ChangeDelete || within(change.Path, ephemeral) || within(change.Path, mounted) {
			continue
		}
		// The parents of a volume, and of a file that changed, change too.
		if slices.ContainsFunc(mounted, func(m string) bool { return within(m, []string{change.Path}) }) {
			continue
		}
		paths = append(paths, change.Path)
	}
	slices.Sort(paths)
	leaves := paths[:0:0]
	for i, p := range paths {
		if !slices.ContainsFunc(paths[i+1:], func(next string) bool { return strings.HasPrefix(next, p+"/") }) {
			leaves = append(leaves, p)
		}
	}
	return leaves[:min(len(leaves), shownLost)], len(leaves)
}

var ephemeral = []string{"/dev", "/proc", "/run", "/sys", "/tmp", "/var/run", "/var/tmp"}

func within(p string, directories []string) bool {
	return slices.ContainsFunc(directories, func(d string) bool { return p == d || strings.HasPrefix(p, d+"/") })
}

// adopted is the blueprint of a copy that VirtualFleet can manage. Unlike the one of a
// replacement, it owns no volume: they existed before VirtualFleet, and stay after it.
func (d *Driver) adopted(ctx context.Context, from container.InspectResponse) (*blueprint, error) {
	b, err := d.blueprintOf(ctx, from)
	if err != nil {
		return nil, err
	}
	maps.DeleteFunc(b.config.Labels, func(name, _ string) bool {
		return strings.HasPrefix(name, composeLabels) || strings.HasPrefix(name, "VirtualFleet.")
	})
	if len(b.host.VolumesFrom) > 0 { // the other container may go away
		b.host.VolumesFrom = nil
		for _, m := range from.Mounts {
			if m.Type == mount.TypeBind && !b.names(m.Destination) {
				b.host.Mounts = append(b.host.Mounts, mount.Mount{Type: mount.TypeBind, Source: m.Source, Target: m.Destination, ReadOnly: !m.RW})
			}
		}
	}
	// The name of the image may lead to another version by now.
	now, err := d.api.ImageInspect(ctx, b.config.Image)
	switch {
	case isNotFound(err) || err == nil && now.ID != from.Image:
		b.config.Image = from.Image
	case err != nil:
		return nil, translate(err)
	}
	return b, nil
}

// spec reads back what blueprint.apply writes. It leaves out what a spec cannot
// say, which stays in the blueprint.
func (b *blueprint) spec() instance.Spec {
	c, h := b.config, b.host
	out := instance.Spec{
		Image: c.Image, Command: c.Cmd, Entrypoint: c.Entrypoint, User: c.User, Directory: c.WorkingDir, Hostname: c.Hostname,
		Restart: string(h.RestartPolicy.Name), Init: h.Init != nil && *h.Init, ReadOnly: h.ReadonlyRootfs, Privileged: h.Privileged,
		CPUSet: h.CpusetCpus,
	}
	if out.Restart == "" {
		out.Restart = "no"
	}
	out.VCPU, out.Memory = limits(h)
	if h.Memory > 0 && h.MemorySwap >= h.Memory && h.MemorySwap != 2*h.Memory {
		out.Swap = new(h.MemorySwap - h.Memory)
	}
	if h.PidsLimit != nil && *h.PidsLimit > 0 {
		out.Pids = *h.PidsLimit
	}
	if h.ShmSize != defaultSharedMemory {
		out.SharedMemory = h.ShmSize
	}
	if c.StopTimeout != nil && *c.StopTimeout > 0 {
		out.StopTimeout = *c.StopTimeout
	}
	for _, line := range c.Env {
		if name, value, found := strings.Cut(line, "="); found && name != "" {
			if out.Env == nil {
				out.Env = map[string]string{}
			}
			out.Env[name] = value
		}
	}
	out.Health = healthOf(c.Healthcheck)
	out.LogSize, out.LogFiles = rotation(h.LogConfig)
	b.readRights(&out)
	out.Mounts = slices.DeleteFunc(b.readMounts(), func(m instance.Mount) bool { return m.Source == c.Labels[labelSecrets] && m.Source != "" })
	b.readNetwork(&out)
	return out
}

func healthOf(h *container.HealthConfig) *instance.HealthCheck {
	if h == nil || len(h.Test) == 0 {
		return nil
	}
	out := instance.HealthCheck{Interval: int(h.Interval / time.Second), Retries: h.Retries}
	switch h.Test[0] {
	case "NONE":
		return &instance.HealthCheck{Command: noHealthCheck}
	case "CMD-SHELL":
		out.Command = strings.Join(h.Test[1:], " ")
	case "CMD":
		words := make([]string, len(h.Test)-1)
		for i, word := range h.Test[1:] {
			words[i] = quote(word)
		}
		out.Command = strings.Join(words, " ")
	}
	if out.Command == "" {
		return nil
	}
	return &out
}

// quote writes a word as a shell reads it.
func quote(word string) string {
	safe := func(r rune) bool {
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./:=@%+,", r)
	}
	if word != "" && !strings.ContainsFunc(word, func(r rune) bool { return !safe(r) }) {
		return word
	}
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}

func rotation(c container.LogConfig) (size int64, files int) {
	text := strings.ToLower(strings.TrimSpace(c.Config["max-size"]))
	factor := int64(1)
	for suffix, value := range map[string]int64{"k": 1 << 10, "m": 1 << 20, "g": 1 << 30} {
		if number, found := strings.CutSuffix(text, suffix); found {
			text, factor = number, value
			break
		}
	}
	size, err := strconv.ParseInt(text, 10, 64)
	if err != nil || size <= 0 {
		return 0, 0
	}
	files, _ = strconv.Atoi(c.Config["max-file"])
	return size * factor, max(files, 1)
}

func (b *blueprint) readRights(out *instance.Spec) {
	h := b.host
	for _, c := range h.CapAdd {
		out.Capabilities = append(out.Capabilities, strings.TrimPrefix(strings.ToUpper(c), "CAP_"))
	}
	for _, device := range h.Devices {
		if device.PathOnHost == driDevices && device.PathInContainer == driDevices {
			out.GPU = "dri"
			continue
		}
		text := device.PathOnHost
		if device.PathInContainer != device.PathOnHost {
			text += ":" + device.PathInContainer
		}
		out.Devices = append(out.Devices, text)
	}
	if slices.ContainsFunc(h.DeviceRequests, func(r container.DeviceRequest) bool {
		return r.Driver == gpuNvidia || slices.ContainsFunc(r.Capabilities, func(c []string) bool { return slices.Contains(c, "gpu") })
	}) {
		out.GPU = gpuNvidia
	}
	for _, option := range h.SecurityOpt {
		if option == noNewPrivileges || option == noNewPrivileges+":true" || option == noNewPrivileges+"=true" {
			out.NoNewPrivileges = new(true)
		}
	}
}

func (b *blueprint) readMounts() []instance.Mount {
	var out []instance.Mount
	for _, bind := range b.host.Binds {
		parts := strings.Split(bind, ":")
		if len(parts) < 2 {
			continue
		}
		readOnly := len(parts) > 2 && slices.Contains(strings.Split(parts[2], ","), "ro")
		out = append(out, instance.Mount{Source: parts[0], Target: parts[1], ReadOnly: readOnly})
	}
	for _, m := range b.host.Mounts {
		if (m.Type == mount.TypeBind || m.Type == mount.TypeVolume) && m.Source != "" {
			made := instance.Mount{Source: m.Source, Target: m.Target, ReadOnly: m.ReadOnly}
			if m.VolumeOptions != nil {
				made.Subpath = m.VolumeOptions.Subpath
			}
			out = append(out, made)
		}
	}
	slices.SortStableFunc(out, func(a, b instance.Mount) int { return strings.Compare(a.Target, b.Target) })
	return out
}

func (b *blueprint) readNetwork(out *instance.Spec) {
	mode := b.host.NetworkMode
	if mode.IsContainer() {
		out.ShareNetwork, out.Hostname = mode.ConnectedContainer(), ""
		return
	}
	for _, server := range b.host.DNS {
		out.DNS = append(out.DNS, server.String())
	}
	if !mode.IsDefault() && !mode.IsBridge() {
		out.Network = string(mode)
	}
	if mode.IsHost() || mode.IsNone() {
		return
	}
	if e := b.networks[networkOf(*out)]; e != nil && e.IPAMConfig != nil && out.Network != "" {
		for field, ip := range map[*string]netip.Addr{&out.IP: e.IPAMConfig.IPv4Address, &out.IP6: e.IPAMConfig.IPv6Address} {
			if ip.IsValid() {
				*field = ip.String()
			}
		}
	}
	for port, bindings := range b.host.PortBindings {
		for _, binding := range bindings {
			p := instance.Port{Container: port.Num(), Protocol: string(port.Proto())}
			if binding.HostPort != "" {
				host, err := strconv.ParseUint(binding.HostPort, 10, 16)
				if err != nil {
					continue // a range: Docker chooses in it
				}
				p.Host = uint16(host)
			}
			if binding.HostIP.IsValid() && !binding.HostIP.IsUnspecified() {
				p.HostIP = binding.HostIP.String()
			}
			if !slices.Contains(out.Ports, p) {
				out.Ports = append(out.Ports, p)
			}
		}
	}
	slices.SortFunc(out.Ports, func(a, b instance.Port) int {
		return strings.Compare(fmt.Sprintf("%05d%s%05d%s", a.Container, a.Protocol, a.Host, a.HostIP), fmt.Sprintf("%05d%s%05d%s", b.Container, b.Protocol, b.Host, b.HostIP))
	})
}

// Adopt implements driver.Driver. Docker cannot mark a container that exists:
// the same one takes its place, with the marker. The old one stays aside,
// stopped, until Settle or Release.
func (d *Driver) Adopt(ctx context.Context, m instance.Managed, a driver.Adoption) error {
	current, err := d.find(ctx, m)
	if err != nil {
		return err
	}
	if current == a.Origin.EngineID { // it already has the marker
		return d.rename(ctx, current, m.Name())
	}
	old, err := d.origin(ctx, a.Origin)
	if err != nil {
		return err
	}
	if old == nil {
		if current == "" {
			return instance.Errorf(instance.CodeNotFound, "the container %q no longer exists", a.Origin.Name)
		}
		return d.prove(ctx, current, a.Origin) // it was settled
	}
	if current == "" {
		if current, err = d.copyOf(ctx, m, *old, a); err != nil {
			return errors.Join(err, d.rename(context.WithoutCancel(ctx), old.ID, a.Origin.Name))
		}
	}
	if err := d.retire(ctx, *old, a); err != nil {
		return err
	}
	if !a.Origin.Running {
		return nil
	}
	return d.prove(ctx, current, a.Origin)
}

// origin inspects the container that is adopted, or returns nil when it is gone.
// It refuses one that VirtualFleet manages.
func (d *Driver) origin(ctx context.Context, o instance.Origin) (*container.InspectResponse, error) {
	inspected, err := d.api.ContainerInspect(ctx, o.EngineID, client.ContainerInspectOptions{})
	if isNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, translate(err)
	}
	if c := inspected.Container.Config; c != nil && marker(c.Labels) != nil {
		return nil, instance.Errorf(instance.CodeReadOnly, "the container %q carries the marker of another instance: it will not be touched", o.Name)
	}
	return &inspected.Container, nil
}

func (d *Driver) rename(ctx context.Context, id, name string) error {
	inspected, err := d.api.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil || inspected.Container.Name == "/"+name {
		return translate(err)
	}
	_, err = d.api.ContainerRename(ctx, id, client.ContainerRenameOptions{NewName: name})
	return translate(err)
}

// copyOf makes the container that will replace old, while old still runs.
func (d *Driver) copyOf(ctx context.Context, m instance.Managed, old container.InspectResponse, a driver.Adoption) (string, error) {
	b, err := d.adopted(ctx, old)
	if err != nil {
		return "", err
	}
	// After an attempt, the old one no longer has it.
	b.host.RestartPolicy = container.RestartPolicy{Name: container.RestartPolicyMode(a.Origin.Restart), MaximumRetryCount: a.Origin.Retries}
	if a.Spec.ShareNetwork != "" {
		holder, err := d.holder(ctx, a.Spec.ShareNetwork)
		if err != nil {
			return "", err
		}
		b.host.NetworkMode = container.NetworkMode("container:" + holder.ID)
		b.config.Hostname, b.config.Domainname = "", ""
		b.config.ExposedPorts, b.host.PortBindings = nil, nil // the image may have some
	}
	if a.Origin.Name != m.Name() { // the others may still call it by the name it had
		for name, endpoint := range b.networks {
			if name != defaultNetwork && !slices.Contains(endpoint.Aliases, a.Origin.Name) {
				endpoint.Aliases = append(endpoint.Aliases, a.Origin.Name)
			}
		}
	}
	b.mark(m)
	if err := d.rename(ctx, old.ID, m.Name()+backupSuffix); err != nil {
		return "", err
	}
	return d.create(ctx, m.Name(), b)
}

// retire stops the container that was adopted, and keeps it from coming back
// when Docker starts again.
func (d *Driver) retire(ctx context.Context, old container.InspectResponse, a driver.Adoption) error {
	if old.HostConfig != nil && !old.HostConfig.RestartPolicy.IsNone() {
		_, err := d.api.ContainerUpdate(ctx, old.ID, client.ContainerUpdateOptions{RestartPolicy: &container.RestartPolicy{Name: container.RestartPolicyDisabled}})
		if err != nil {
			return translate(err)
		}
	}
	if old.State == nil || !old.State.Running && !old.State.Restarting {
		return nil
	}
	timeout := stopPatience
	if a.Spec.StopTimeout > 0 {
		timeout = time.Duration(a.Spec.StopTimeout) * time.Second
	}
	_, err := d.api.ContainerStop(ctx, old.ID, client.ContainerStopOptions{Timeout: new(int(timeout / time.Second))})
	return translate(err)
}

// prove starts a container, unless it runs, and makes sure that it works as well
// as the one that it replaces.
func (d *Driver) prove(ctx context.Context, id string, origin instance.Origin) error {
	if !origin.Running {
		return nil
	}
	before, err := d.api.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return translate(err)
	}
	if s := before.Container.State; s != nil && s.Restarting { // after an attempt: it deserves another one
		if _, err := d.api.ContainerStop(ctx, id, client.ContainerStopOptions{}); err != nil {
			return translate(err)
		}
	}
	if _, err := d.api.ContainerStart(ctx, id, client.ContainerStartOptions{}); err != nil {
		return translate(err)
	}
	began := time.Now()
	for {
		now, err := d.api.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
		if err != nil {
			return translate(err)
		}
		c := now.Container
		name := strings.TrimPrefix(c.Name, "/")
		if s := c.State; s != nil {
			if s.Restarting || !s.Running { // the one that it replaces was running
				// It could start again and again, on the volumes of the old one.
				_, _ = d.api.ContainerStop(ctx, id, client.ContainerStopOptions{})
				return instance.Errorf(instance.CodeInvalid, "the program of %q ends at once, with the code %d", name, s.ExitCode)
			}
			ready := !origin.Healthy || s.Health == nil || s.Health.Status == container.Healthy
			if ready && time.Since(began) >= settle {
				return nil
			}
		}
		// An unhealthy one still runs, and may recover: a VPN tries another server.
		if limit := patience(c); time.Since(began) > limit {
			return instance.Errorf(instance.CodeInvalid, "%q did not pass its health check within %d seconds%s", name, int(limit.Seconds()), lastCheck(c.State))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(settlePoll):
		}
	}
}

// lastCheck quotes what the last health check of a container said, if it said anything.
func lastCheck(s *container.State) string {
	if s == nil || s.Health == nil || len(s.Health.Log) == 0 {
		return ""
	}
	last := s.Health.Log[len(s.Health.Log)-1]
	if last == nil {
		return ""
	}
	text := []rune(strings.Join(strings.Fields(last.Output), " "))
	if len(text) == 0 {
		return fmt.Sprintf(": it ends with the code %d", last.ExitCode)
	}
	if len(text) > shownCheck {
		text = append(text[:shownCheck], '…')
	}
	return ": " + string(text)
}

// patience is how long a container may take to pass its health check.
func patience(c container.InspectResponse) time.Duration {
	if c.Config == nil || c.Config.Healthcheck == nil {
		return healthPatience
	}
	h := *c.Config.Healthcheck
	return min(max(healthPatience, h.StartPeriod+2*firstCheck(h)), maxPatience)
}

// Settle implements driver.Driver. Volumes without a name stay too: the copy
// uses them.
func (d *Driver) Settle(ctx context.Context, m instance.Managed, a driver.Adoption) error {
	current, err := d.mustFind(ctx, m)
	if err != nil || current == a.Origin.EngineID {
		return err
	}
	old, err := d.origin(ctx, a.Origin)
	if err != nil || old == nil {
		return err
	}
	if old.State != nil && (old.State.Running || old.State.Restarting) {
		return instance.Errorf(instance.CodeInvalid, "someone started the old container %q again: it was not removed", strings.TrimPrefix(old.Name, "/"))
	}
	_, err = d.api.ContainerRemove(ctx, old.ID, client.ContainerRemoveOptions{})
	if isNotFound(err) {
		return nil
	}
	return translate(err)
}

// Release implements driver.Driver.
func (d *Driver) Release(ctx context.Context, m instance.Managed, a driver.Adoption) error {
	current, err := d.find(ctx, m)
	if err != nil {
		return err
	}
	if current == a.Origin.EngineID { // only its name may have changed
		return d.rename(ctx, current, a.Origin.Name)
	}
	old, err := d.origin(ctx, a.Origin)
	if err != nil {
		return err
	}
	if old == nil && current == "" {
		return nil // someone removed it: there is nothing left to put back
	}
	if old == nil {
		return instance.ErrStays
	}
	if current != "" {
		if _, err := d.api.ContainerStop(ctx, current, client.ContainerStopOptions{Timeout: new(int(a.Timeout / time.Second))}); err != nil && !isNotFound(err) {
			return translate(err)
		}
		if _, err := d.api.ContainerRemove(ctx, current, client.ContainerRemoveOptions{Force: true}); err != nil && !isNotFound(err) {
			return translate(err)
		}
	}
	if err := d.rename(ctx, old.ID, a.Origin.Name); err != nil {
		return err
	}
	policy := container.RestartPolicy{Name: container.RestartPolicyMode(a.Origin.Restart), MaximumRetryCount: a.Origin.Retries}
	if _, err := d.api.ContainerUpdate(ctx, old.ID, client.ContainerUpdateOptions{RestartPolicy: &policy}); err != nil {
		return translate(err)
	}
	if !a.Origin.Running {
		return nil
	}
	if old.State != nil && old.State.Running && old.HostConfig != nil && old.HostConfig.NetworkMode.IsContainer() {
		// The container that has its network stopped meanwhile, and has a new one.
		_, err = d.api.ContainerRestart(ctx, old.ID, client.ContainerRestartOptions{Timeout: new(int(a.Timeout / time.Second))})
		return translate(err)
	}
	_, err = d.api.ContainerStart(ctx, old.ID, client.ContainerStartOptions{})
	return translate(err)
}
