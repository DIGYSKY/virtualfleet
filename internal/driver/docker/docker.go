// Package docker drives containers through the Docker Engine API (ADR-0006).
package docker

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/containerd/errdefs"
	"github.com/distribution/reference"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/events"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"

	"github.com/DIGYSKY/virtualfleet/internal/host"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// Labels written on everything VirtualFleet creates.
const (
	labelManaged  = "virtualfleet.managed"
	labelID       = "virtualfleet.id"
	labelGroup    = "virtualfleet.group"
	labelRevision = "virtualfleet.revision" // the settings that a replacement was made for
	labelVolumes  = "virtualfleet.volumes"  // those that have no name, from a container that was replaced
	// labelSecrets gives to a container the volume of its secrets, and to this volume the
	// ID of its instance.
	labelSecrets = "virtualfleet.secrets"

	labelProject = "com.docker.compose.project"
)

// Programs are the daemon itself, where the packages put it.
var Programs = []string{"/usr/bin/dockerd", "/usr/sbin/dockerd", "/usr/local/bin/dockerd", "/snap/bin/docker"}

const (
	defaultSocket  = "/var/run/docker.sock"
	defaultNetwork = "bridge" // Docker's own NAT network (EF-70)
	defaultRestart = "unless-stopped"
	inspectWorkers = 16
	statsTimeout   = 3 * time.Second
)

// A variable, so that the tests of the SDKs can build a server without Docker.
var defaultHost = "unix://" + defaultSocket

// Driver pilots a Docker Engine.
type Driver struct {
	api *client.Client
	// streams carries what has no end, or no size: consoles, logs and files.
	streams *client.Client
	node    bool                                                        // it is the Docker of the node
	usual   bool                                                        // at its usual address
	cross   func(ctx context.Context, address string) (net.Conn, error) // nil on the node
	hub     hub

	rootLock sync.Mutex
	root     string // where Docker keeps its data, once known

	sizes      sizes
	registries registries

	envLock sync.Mutex
	envs    map[string][]string // the variables of each image, by its ID
}

// New prepares a driver. An empty address means the local socket. Nothing is
// opened before the first call.
func New(address string) (*Driver, error) {
	if address == "" {
		address = defaultHost
	}
	api, err := client.New(client.WithHost(address))
	if err != nil {
		return nil, fmt.Errorf("docker client: %w", err)
	}
	return &Driver{api: api, streams: api, node: true, usual: address == defaultHost, hub: newHub()}, nil
}

// Engine implements driver.Driver.
func (d *Driver) Engine() instance.Engine { return instance.Docker }

// Kind implements driver.Driver.
func (d *Driver) Kind() instance.Kind { return instance.Container }

// Close implements driver.Driver.
func (d *Driver) Close() error { return errors.Join(d.api.Close(), d.streams.Close()) }

// Installed implements driver.Driver.
func (d *Driver) Installed() bool {
	return !d.usual || host.HasAny(append([]string{defaultSocket}, Programs...)...)
}

// Status implements driver.Driver.
func (d *Driver) Status(ctx context.Context) instance.EngineStatus {
	status := instance.EngineStatus{Engine: instance.Docker, Installed: d.Installed()}
	version, err := d.api.ServerVersion(ctx, client.ServerVersionOptions{})
	if err != nil {
		status.Error = translate(err).Error()
		return status
	}
	status.Available, status.Version = true, version.Version
	return status
}

// List implements driver.Driver.
func (d *Driver) List(ctx context.Context) ([]instance.Observed, error) {
	list, err := d.api.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return nil, translate(err)
	}
	list.Items = slices.DeleteFunc(list.Items, func(s container.Summary) bool { return s.Labels[labelWork] != "" })
	out := make([]instance.Observed, len(list.Items))
	gone := make([]bool, len(list.Items))
	errs := make([]error, len(list.Items))

	// The listing has no CPU nor memory limits: each container must be inspected.
	var wg sync.WaitGroup
	slots := make(chan struct{}, inspectWorkers)
	for i, summary := range list.Items {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			out[i] = observe(summary)
			full, err := d.api.ContainerInspect(ctx, summary.ID, client.ContainerInspectOptions{})
			switch {
			case errdefs.IsNotFound(err):
				gone[i] = true // deleted since the listing
			case err != nil:
				errs[i] = err
			default:
				complete(&out[i], full.Container)
				if out[i].Marker != nil {
					out[i].Settings, errs[i] = d.settings(ctx, full.Container)
				}
			}
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, translate(err)
	}
	aside := map[string]bool{} // while another container replaces them
	for i := range out {
		if o := out[i]; !gone[i] && o.Marker != nil && !strings.HasSuffix(o.Name, backupSuffix) && !strings.HasSuffix(o.Name, comingSuffix) {
			aside[o.Marker.ID] = true
		}
	}
	kept := out[:0]
	helpers := []string{backupSuffix, copierSuffix, lookerSuffix, comingSuffix}
	for i := range out {
		if o := out[i]; o.Marker != nil && aside[o.Marker.ID] && slices.ContainsFunc(helpers, func(s string) bool { return strings.HasSuffix(o.Name, s) }) {
			continue
		}
		if !gone[i] {
			kept = append(kept, out[i])
		}
	}
	return kept, nil
}

// addresses lists those of a container on a network, IPv4 first.
func addresses(e *network.EndpointSettings) []string {
	if e == nil {
		return nil
	}
	return instance.SortAddresses([]string{e.IPAddress.String(), e.GlobalIPv6Address.String()})
}

func observe(s container.Summary) instance.Observed {
	o := instance.Observed{
		Kind:      instance.Container,
		EngineID:  s.ID,
		Marker:    marker(s.Labels),
		State:     state(s.State),
		Project:   s.Labels[labelProject],
		Image:     s.Image,
		Ports:     ports(s.Ports),
		CreatedAt: time.Unix(s.Created, 0).UTC(),
	}
	if len(s.Names) > 0 {
		o.Name = strings.TrimPrefix(s.Names[0], "/")
	}
	if s.NetworkSettings != nil {
		for _, endpoint := range s.NetworkSettings.Networks {
			o.Addresses = append(o.Addresses, addresses(endpoint)...)
		}
		o.Addresses = instance.SortAddresses(o.Addresses)
	}
	return o
}

// complete adds what the listing does not have.
func complete(o *instance.Observed, full container.InspectResponse) {
	o.Restarts = full.RestartCount
	if full.HostConfig != nil {
		o.VCPU, o.Memory = limits(full.HostConfig)
		if full.HostConfig.NetworkMode.IsContainer() {
			o.NetworkOf = full.HostConfig.NetworkMode.ConnectedContainer()
		}
		o.Power = power(full)
	}
	if full.State == nil {
		return
	}
	if at, err := time.Parse(time.RFC3339Nano, full.State.StartedAt); err == nil && at.Year() > 1 {
		o.StartedAt = at
	}
	// Docker has no code for this, and its words changed: "cannot join network of a non
	// running container", then "cannot join network namespace of a non running container".
	o.NoNetwork = o.NetworkOf != "" && !full.State.Running && strings.Contains(full.State.Error, "of a non running container")
	// Between two runs, Docker says both running and restarting.
	ended := !full.State.Running || full.State.Restarting
	if at, err := time.Parse(time.RFC3339Nano, full.State.FinishedAt); err == nil && at.Year() > 1 && ended {
		o.LastExit = &instance.Exit{Code: full.State.ExitCode, OutOfMemory: full.State.OOMKilled, At: at}
	}
	if h := full.State.Health; h != nil && !ended {
		switch h.Status {
		case container.Starting:
			o.Health = instance.Starting
		case container.Healthy:
			o.Health = instance.Healthy
		case container.Unhealthy:
			o.Health = instance.Unhealthy
			// A pause alone makes Docker say so, until the next check: what the last one found counts.
			if h.FailingStreak == 0 {
				o.Health = instance.Starting
				if n := len(h.Log); n > 0 && h.Log[n-1].ExitCode == 0 {
					o.Health = instance.Healthy
				}
			}
		}
	}
}

// power says what lets a container control the node.
func power(c container.InspectResponse) instance.Power {
	switch {
	case c.HostConfig.Privileged:
		return instance.Privileged
	case slices.ContainsFunc(c.Mounts, func(m container.MountPoint) bool { return m.Type == mount.TypeBind && instance.OpensDocker(m.Source) }):
		return instance.HoldsDocker
	}
	return ""
}

func marker(labels map[string]string) *instance.Marker {
	if labels[labelManaged] != "true" || labels[labelID] == "" {
		return nil
	}
	return &instance.Marker{ID: labels[labelID], Group: labels[labelGroup]}
}

func labels(m instance.Marker) map[string]string {
	return map[string]string{labelManaged: "true", labelID: m.ID, labelGroup: m.Group}
}

func state(s container.ContainerState) instance.State {
	switch s {
	case container.StateRunning:
		return instance.Running
	case container.StatePaused:
		return instance.Paused
	case container.StateRestarting:
		return instance.Restarting
	case container.StateRemoving:
		return instance.Stopping
	case container.StateCreated, container.StateExited:
		return instance.Stopped
	case container.StateDead:
		return instance.Failed
	default:
		return instance.Unknown
	}
}

func limits(h *container.HostConfig) (vcpu float64, memory int64) {
	vcpu = float64(h.NanoCPUs) / 1e9
	if vcpu == 0 && h.CPUQuota > 0 && h.CPUPeriod > 0 {
		vcpu = float64(h.CPUQuota) / float64(h.CPUPeriod)
	}
	return vcpu, h.Memory
}

// ports merges the IPv4 and IPv6 lines that Docker reports for one port.
func ports(in []container.PortSummary) []instance.Port {
	var out []instance.Port
	for _, p := range in {
		port := instance.Port{Host: p.PublicPort, Container: p.PrivatePort, Protocol: p.Type}
		if p.IP.IsValid() && !p.IP.IsUnspecified() {
			port.HostIP = p.IP.String()
		}
		if !slices.Contains(out, port) {
			out = append(out, port)
		}
	}
	slices.SortFunc(out, func(a, b instance.Port) int {
		return strings.Compare(fmt.Sprintf("%05d%05d%s", a.Container, a.Host, a.Protocol),
			fmt.Sprintf("%05d%05d%s", b.Container, b.Host, b.Protocol))
	})
	return out
}

// Describe implements driver.Driver.
func (d *Driver) Describe(ctx context.Context, engineID string) (instance.Details, error) {
	list, err := d.api.ContainerList(ctx, client.ContainerListOptions{
		All: true, Filters: client.Filters{}.Add("id", engineID),
	})
	if err != nil {
		return instance.Details{}, translate(err)
	}
	i := slices.IndexFunc(list.Items, func(s container.Summary) bool { return s.ID == engineID })
	if i < 0 {
		return instance.Details{}, instance.Errorf(instance.CodeNotFound, "container %s no longer exists", engineID)
	}
	result, err := d.api.ContainerInspect(ctx, engineID, client.ContainerInspectOptions{})
	if err != nil {
		return instance.Details{}, translate(err)
	}
	full := result.Container
	out := instance.Details{Observed: observe(list.Items[i]), Consoles: []instance.ConsoleMode{instance.Shell}}
	complete(&out.Observed, full)
	out.ReachesNode = d.reachesNode(ctx, full)
	if full.Config != nil {
		out.User = full.Config.User
	}
	if full.HostConfig != nil {
		out.Restart = string(full.HostConfig.RestartPolicy.Name)
	}
	if full.NetworkSettings != nil {
		for name, endpoint := range full.NetworkSettings.Networks {
			a := instance.Attachment{Network: name}
			if endpoint != nil {
				a.Address = strings.Join(addresses(endpoint), ", ")
				a.MAC = endpoint.MacAddress.String()
			}
			out.Networks = append(out.Networks, a)
		}
		slices.SortFunc(out.Networks, func(a, b instance.Attachment) int { return strings.Compare(a.Network, b.Network) })
	}
	for _, m := range withoutSecrets(full) {
		source := m.Name
		if source == "" {
			source = m.Source
		}
		out.Mounts = append(out.Mounts, instance.Mount{Source: source, Target: m.Destination, ReadOnly: !m.RW})
	}
	if out.State == instance.Running {
		out.Usage = d.usage(ctx, engineID)
	}
	return out, nil
}

// usage returns nil on failure: it must not hide the rest of the description.
func (d *Driver) usage(ctx context.Context, id string) *instance.Usage {
	load, err := d.load(ctx, id)
	if err != nil {
		return nil
	}
	return &instance.Usage{CPUSeconds: load.CPUSeconds, Memory: load.Memory}
}

// Validate implements driver.Driver.
func (d *Driver) Validate(ctx context.Context, spec instance.Spec, _ *instance.Spec) error {
	if _, err := reference.ParseNormalizedNamed(spec.Image); err != nil {
		return instance.Errorf(instance.CodeInvalid, "invalid image %q: %s", spec.Image, err)
	}
	for _, p := range spec.Ports {
		if p.HostIP != "" {
			if _, err := netip.ParseAddr(p.HostIP); err != nil {
				return instance.Errorf(instance.CodeInvalid, "invalid host address %q", p.HostIP)
			}
		}
	}
	if spec.ShareNetwork != "" {
		_, err := d.holder(ctx, spec.ShareNetwork)
		return err
	}
	networks, err := d.Networks(ctx)
	if err != nil {
		return err
	}
	name := networkOf(spec)
	i := slices.IndexFunc(networks, func(n instance.Network) bool { return n.Name == name })
	if i < 0 {
		return instance.Errorf(instance.CodeInvalid, "docker has no network named %q", name)
	}
	for _, other := range spec.NICs {
		if !slices.ContainsFunc(networks, func(n instance.Network) bool { return n.Name == other }) {
			return instance.Errorf(instance.CodeInvalid, "docker has no network named %q", other)
		}
	}
	if len(spec.Ports) > 0 && networks[i].Kind == instance.Isolated { // docker would say nothing
		return instance.Errorf(instance.CodeInvalid, "the network %q is isolated: docker publishes no port there. Use an entrypoint instead", name)
	}
	if len(spec.Ports) > 0 && networks[i].Kind == instance.Bridge {
		return instance.Errorf(instance.CodeInvalid, "the network %q is a bridge: docker publishes no port there. The local network reaches the container at its own address", name)
	}
	return nil
}

func networkOf(spec instance.Spec) string {
	if spec.Network == "" {
		return defaultNetwork
	}
	return spec.Network
}

// Create implements driver.Driver.
func (d *Driver) Create(ctx context.Context, m instance.Managed, spec instance.Spec) error {
	if found, err := d.find(ctx, m); err != nil || found != "" {
		return err // nil when it already exists: nothing left to do
	}
	if err := d.pull(ctx, spec.Image, spec.Pull); err != nil {
		return err
	}
	if err := d.ensureVolumes(ctx, m, spec.Mounts); err != nil {
		return err
	}
	node, err := d.surroundings(ctx, spec)
	if err != nil {
		return err
	}
	b := newBlueprint()
	if err := b.apply(instance.Spec{}, spec, node, everything); err != nil {
		return err
	}
	b.mark(m)
	if err := d.giveSecrets(ctx, m, b, spec); err != nil {
		return err
	}
	if _, err = d.create(ctx, m.Name(), b); err != nil {
		_ = d.sweepSecrets(ctx, m)
	}
	return err
}

func isHostPath(source string) bool { return path.IsAbs(source) }

// pull downloads an image if it is missing, or as the policy says.
func (d *Driver) pull(ctx context.Context, image, policy string) error {
	if policy != "always" {
		_, err := d.api.ImageInspect(ctx, image)
		if err == nil || !errdefs.IsNotFound(err) {
			return translate(err)
		}
		if policy == "never" {
			return instance.Errorf(instance.CodeInvalid, "this node does not have the image %q, and is told never to download it", image)
		}
	}
	host, auth, err := d.login(image)
	if err != nil {
		return err
	}
	pull, err := d.api.ImagePull(ctx, image, client.ImagePullOptions{RegistryAuth: auth})
	if err == nil {
		err = pull.Wait(ctx)
	}
	if refused(err) {
		return refusal(image, host, auth, err)
	}
	if err != nil {
		return fmt.Errorf("pull image %q: %w", image, translate(err))
	}
	return nil
}

// ensureVolumes creates the missing volumes itself, rather than letting Docker
// do it, so that they carry the marker of the instance that owns them.
func (d *Driver) ensureVolumes(ctx context.Context, m instance.Managed, mounts []instance.Mount) error {
	for _, v := range mounts {
		if v.Source == "" || isHostPath(v.Source) {
			continue
		}
		_, err := d.api.VolumeInspect(ctx, v.Source, client.VolumeInspectOptions{})
		if errdefs.IsNotFound(err) {
			_, err = d.api.VolumeCreate(ctx, client.VolumeCreateOptions{Name: v.Source, Labels: labels(m.Marker())})
		}
		if err != nil {
			return fmt.Errorf("volume %q: %w", v.Source, translate(err))
		}
	}
	return nil
}

// find returns the container that carries the marker of m, or "" if there is
// none. It is the second guard of ADR-0008: writes only use its result, so a
// container without the marker cannot be reached, whatever its name.
func (d *Driver) find(ctx context.Context, m instance.Managed) (string, error) {
	if err := m.Check(); err != nil {
		return "", err
	}
	list, err := d.marked(ctx, m)
	if err != nil {
		return "", err
	}
	return choose(m, list)
}

// marked lists the containers that carry the marker of m.
func (d *Driver) marked(ctx context.Context, m instance.Managed) ([]container.Summary, error) {
	list, err := d.api.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: ownedBy(m.ID())})
	if err != nil {
		return nil, translate(err)
	}
	return slices.DeleteFunc(list.Items, func(s container.Summary) bool {
		got := marker(s.Labels) // do not rely on the filter alone
		return got == nil || got.ID != m.ID()
	}), nil
}

// choose returns the container of an instance among those with its marker.
// Labels can be copied, for instance by "docker commit": the name decides.
func choose(m instance.Managed, matches []container.Summary) (string, error) {
	matches = slices.DeleteFunc(matches, func(s container.Summary) bool { return isHelper(m, s) })
	if len(matches) > 1 {
		matches = slices.DeleteFunc(matches, func(s container.Summary) bool {
			return !slices.Contains(s.Names, "/"+m.Name())
		})
		if len(matches) != 1 {
			return "", instance.Errorf(instance.CodeReadOnly, "several containers carry the marker of %q: none will be touched", m.Name())
		}
	}
	if len(matches) == 0 {
		return "", nil
	}
	return matches[0].ID, nil
}

func ownedBy(id string) client.Filters {
	return client.Filters{}.Add("label", labelManaged+"=true", labelID+"="+id)
}

func (d *Driver) mustFind(ctx context.Context, m instance.Managed) (string, error) {
	id, err := d.find(ctx, m)
	if err == nil && id == "" {
		err = instance.Errorf(instance.CodeNotFound, "the container of %q no longer exists in docker", m.Name())
	}
	return id, err
}

// Start implements driver.Driver.
func (d *Driver) Start(ctx context.Context, m instance.Managed) error {
	id, err := d.mustFind(ctx, m)
	if err != nil {
		return err
	}
	_, err = d.api.ContainerStart(ctx, id, client.ContainerStartOptions{})
	return translate(err)
}

// Stop implements driver.Driver.
func (d *Driver) Stop(ctx context.Context, m instance.Managed, timeout time.Duration) error {
	id, err := d.mustFind(ctx, m)
	if err != nil {
		return err
	}
	seconds := int(timeout.Round(time.Second).Seconds())
	_, err = d.api.ContainerStop(ctx, id, client.ContainerStopOptions{Timeout: &seconds})
	return translate(err)
}

// Delete implements driver.Driver.
func (d *Driver) Delete(ctx context.Context, m instance.Managed, keepVolumes bool) error {
	current, old, err := d.versions(ctx, m)
	if err != nil {
		return err
	}
	list, err := d.marked(ctx, m)
	if err != nil {
		return err
	}
	kept, remove := []string{}, []string{current, old}
	for _, s := range list {
		if isHelper(m, s) { // left by a crash
			remove = append(remove, s.ID)
		}
		if s.ID == current || s.ID == old {
			kept = append(kept, keptVolumes(s.Labels)...) // they have no marker
		}
	}
	for _, id := range remove {
		if id == "" {
			continue
		}
		_, err := d.api.ContainerRemove(ctx, id, client.ContainerRemoveOptions{Force: true, RemoveVolumes: !keepVolumes})
		if err != nil && !errdefs.IsNotFound(err) {
			return translate(err)
		}
	}
	if err := d.sweepSecrets(ctx, m); err != nil { // they are never kept
		return err
	}
	if keepVolumes {
		return nil
	}
	volumes, err := d.volumesOf(ctx, m.ID())
	if err != nil {
		return err
	}
	for _, name := range append(volumes, kept...) {
		_, err := d.api.VolumeRemove(ctx, name, client.VolumeRemoveOptions{})
		// A volume that another container still uses stays.
		if err != nil && !errdefs.IsNotFound(err) && !errdefs.IsConflict(err) {
			return fmt.Errorf("volume %q: %w", name, translate(err))
		}
	}
	return nil
}

// Owned implements driver.Driver.
func (d *Driver) Owned(ctx context.Context, m instance.Managed) ([]string, error) {
	if err := m.Check(); err != nil {
		return nil, err
	}
	volumes, err := d.volumesOf(ctx, m.ID())
	if err != nil {
		return nil, err
	}
	id, err := d.find(ctx, m)
	if err != nil || id == "" {
		return volumes, err
	}
	inspected, err := d.api.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return nil, translate(err)
	}
	c := inspected.Container
	if c.Config != nil {
		volumes = append(volumes, keptVolumes(c.Config.Labels)...)
	}
	// Docker deletes those without a name with their container.
	b := newBlueprint()
	if c.HostConfig != nil {
		b.host = c.HostConfig
	}
	for _, v := range c.Mounts {
		if v.Type == mount.TypeVolume && v.Name != "" && !b.names(v.Destination) {
			volumes = append(volumes, v.Name)
		}
	}
	slices.Sort(volumes)
	return slices.Compact(volumes), nil
}

// volumesOf names the volumes that VirtualFleet made for an instance.
func (d *Driver) volumesOf(ctx context.Context, id string) ([]string, error) {
	list, err := d.api.VolumeList(ctx, client.VolumeListOptions{Filters: ownedBy(id)})
	if err != nil {
		return nil, translate(err)
	}
	var names []string
	for _, v := range list.Items {
		if got := marker(v.Labels); got != nil && got.ID == id {
			names = append(names, v.Name)
		}
	}
	slices.Sort(names)
	return names, nil
}

// watched lists the events that change what VirtualFleet shows. The others, such as
// the commands of the health checks, come every few seconds for each container.
var watched = []events.Action{
	events.ActionCreate, events.ActionStart, events.ActionDie, events.ActionOOM, events.ActionPause,
	events.ActionUnPause, events.ActionRename, events.ActionUpdate, events.ActionDestroy, events.ActionHealthStatus,
}

// Watch implements driver.Driver.
func (d *Driver) Watch(ctx context.Context, ready func(), handle func(instance.Event)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel() // ends the stream
	// The client says that the stream is open before it gives the error that
	// closes it: ready could run without any Docker.
	if _, err := d.api.Ping(ctx, client.PingOptions{}); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return translate(err)
	}
	filters := client.Filters{}.Add("type", string(events.ContainerEventType))
	for _, action := range watched {
		filters = filters.Add("event", string(action))
	}
	stream := d.api.Events(ctx, client.EventsListOptions{Filters: filters})
	select {
	case err := <-stream.Err:
		if ctx.Err() != nil {
			return nil
		}
		return fmt.Errorf("docker events: %w", translate(err))
	default:
		ready()
	}
	for {
		select {
		case msg := <-stream.Messages:
			if msg.Actor.Attributes[labelWork] != "" {
				continue
			}
			handle(instance.Event{
				Time: time.Unix(0, msg.TimeNano).UTC(), Kind: instance.Container,
				Name: msg.Actor.Attributes["name"], Action: string(msg.Action),
			})
		case err := <-stream.Err:
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("docker events: %w", translate(err))
		}
	}
}

// translate gives the errors of the client the codes of VirtualFleet.
func translate(err error) error {
	var known *instance.Error
	switch {
	case err == nil:
		return nil
	case errors.As(err, &known): // from an instance that cannot be reached
		return known
	case client.IsErrConnectionFailed(err):
		return instance.Errorf(instance.CodeUnavailable, "docker does not answer: %s", err)
	case errdefs.IsInvalidArgument(err):
		return instance.Errorf(instance.CodeInvalid, "docker: %s", err)
	default:
		return fmt.Errorf("docker: %w", err)
	}
}
