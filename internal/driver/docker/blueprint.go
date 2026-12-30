package docker

import (
	"context"
	"maps"
	"net/netip"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/docker/go-units"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	noNewPrivileges = "no-new-privileges"
	noHealthCheck   = "none" // not even the one of the image
	allCapabilities = "ALL"
	driDevices      = "/dev/dri"
	gpuNvidia       = "nvidia"
)

// blueprint is everything that Docker needs to create a container.
type blueprint struct {
	config   *container.Config
	host     *container.HostConfig
	networks map[string]*network.EndpointSettings
}

func newBlueprint() *blueprint {
	return &blueprint{config: &container.Config{}, host: &container.HostConfig{}, networks: map[string]*network.EndpointSettings{}}
}

// surroundings is what a spec needs to know about the node.
type surroundings struct {
	holder string // ID of the container that shares its network
	// rotates says that the logs of the node can have a size: they are files.
	rotates bool
}

func (d *Driver) surroundings(ctx context.Context, spec instance.Spec) (surroundings, error) {
	var out surroundings
	if spec.ShareNetwork != "" {
		holder, err := d.holder(ctx, spec.ShareNetwork)
		if err != nil {
			return out, err
		}
		out.holder = holder.ID
	}
	if spec.LogSize > 0 {
		info, err := d.api.Info(ctx, client.InfoOptions{})
		if err != nil {
			return out, translate(err)
		}
		out.rotates = info.Info.LoggingDriver == "json-file" || info.Info.LoggingDriver == "local"
	}
	return out, nil
}

// holder finds a container by its name, whoever manages it.
func (d *Driver) holder(ctx context.Context, name string) (container.Summary, error) {
	list, err := d.api.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return container.Summary{}, translate(err)
	}
	i := slices.IndexFunc(list.Items, func(s container.Summary) bool { return slices.Contains(s.Names, "/"+name) })
	if i < 0 {
		return container.Summary{}, instance.Errorf(instance.CodeInvalid, "docker has no container named %q to share the network of", name)
	}
	return list.Items[i], nil
}

// changed says whether one of the settings is new. For a creation, they all are.
type changed func(settings ...string) bool

func everything(...string) bool { return true }

// apply writes the settings that changed, and nothing else: the container may
// have others that VirtualFleet does not know. before is the spec it was made from.
func (b *blueprint) apply(before, after instance.Spec, node surroundings, is changed) error {
	b.applyProgram(before, after, is)
	b.applyLimits(after, is)
	b.applyRights(before, after, is)
	b.applyMounts(before, after, is)
	if is("log_size", "log_files") {
		b.host.LogConfig = container.LogConfig{}
		if after.LogSize > 0 && node.rotates {
			b.host.LogConfig.Config = map[string]string{
				"max-size": strconv.FormatInt(after.LogSize, 10), "max-file": strconv.Itoa(max(after.LogFiles, 1)),
			}
		}
	}
	if err := b.applyNetwork(before, after, node, is); err != nil {
		return err
	}
	return b.applyPorts(after, is)
}

func (b *blueprint) applyProgram(before, after instance.Spec, is changed) {
	c := b.config
	if is("image") {
		c.Image = after.Image
	}
	if is("command") {
		c.Cmd = after.Command
	}
	if is("entrypoint") {
		c.Entrypoint = after.Entrypoint
	}
	if is("user") {
		c.User = after.User
	}
	if is("directory") {
		c.WorkingDir = after.Directory
	}
	if is("hostname") {
		c.Hostname, c.Domainname = after.Hostname, ""
	}
	if is("env") {
		c.Env = slices.DeleteFunc(c.Env, func(line string) bool {
			name, _, _ := strings.Cut(line, "=")
			_, was := before.Env[name]
			_, will := after.Env[name]
			return was || will
		})
		for _, name := range slices.Sorted(maps.Keys(after.Env)) {
			c.Env = append(c.Env, name+"="+after.Env[name])
		}
	}
	if is("health_check") {
		c.Healthcheck = nil
		if h := after.Health; h != nil {
			c.Healthcheck = &container.HealthConfig{
				Test: []string{"CMD-SHELL", h.Command}, Interval: time.Duration(h.Interval) * time.Second, Retries: h.Retries,
				Timeout: time.Duration(h.Timeout) * time.Second, StartPeriod: time.Duration(h.StartPeriod) * time.Second,
			}
			if len(h.Exec) > 0 {
				c.Healthcheck.Test = append([]string{"CMD"}, h.Exec...)
			}
			if h.Command == noHealthCheck {
				c.Healthcheck = &container.HealthConfig{Test: []string{"NONE"}}
			}
		}
	}
	if is("restart") {
		b.host.RestartPolicy = container.RestartPolicy{Name: container.RestartPolicyMode(restartOf(after))}
	}
	if is("init") {
		b.host.Init = nil
		if after.Init {
			b.host.Init = new(true)
		}
	}
	if is("read_only") {
		b.host.ReadonlyRootfs = after.ReadOnly
	}
	if is("shared_memory") {
		b.host.ShmSize = after.SharedMemory
	}
	if is("stop_signal") {
		c.StopSignal = after.StopSignal
	}
	if is("tmpfs") {
		b.host.Tmpfs = maps.Clone(b.host.Tmpfs)
		for _, line := range before.Tmpfs {
			target, _, _ := strings.Cut(line, ":")
			delete(b.host.Tmpfs, target)
		}
		for _, line := range after.Tmpfs {
			if b.host.Tmpfs == nil {
				b.host.Tmpfs = map[string]string{}
			}
			target, options, _ := strings.Cut(line, ":")
			b.host.Tmpfs[target] = options
		}
	}
	if is("sysctls") {
		b.host.Sysctls = maps.Clone(b.host.Sysctls)
		for name := range before.Sysctls {
			delete(b.host.Sysctls, name)
		}
		if b.host.Sysctls == nil {
			b.host.Sysctls = map[string]string{}
		}
		maps.Copy(b.host.Sysctls, after.Sysctls)
	}
}

func restartOf(spec instance.Spec) string {
	if spec.Restart == "" {
		return defaultRestart
	}
	return spec.Restart
}

func (b *blueprint) applyLimits(after instance.Spec, is changed) {
	r := &b.host.Resources
	if is("vcpu") {
		r.NanoCPUs, r.CPUQuota, r.CPUPeriod = int64(after.VCPU*1e9), 0, 0
	}
	if is("memory", "swap") {
		r.Memory, r.MemorySwap = after.Memory, 0
		if after.Swap != nil {
			r.MemorySwap = after.Memory + *after.Swap
		}
	}
	if is("cpuset") {
		r.CpusetCpus = after.CPUSet
	}
	if is("ulimits") {
		r.Ulimits = nil
		for _, line := range after.Ulimits {
			if u, err := units.ParseUlimit(line); err == nil { // checked long before
				r.Ulimits = append(r.Ulimits, u)
			}
		}
	}
	if is("pids") {
		r.PidsLimit = nil
		if after.Pids > 0 {
			r.PidsLimit = new(after.Pids)
		}
	}
}

func (b *blueprint) applyRights(before, after instance.Spec, is changed) {
	h := b.host
	if is("capabilities") {
		h.CapAdd = replace(h.CapAdd, capabilities(before.Capabilities), capabilities(after.Capabilities))
		h.CapAdd = slices.DeleteFunc(h.CapAdd, func(c string) bool { return slices.Contains(before.Capabilities, c) })
	}
	if is("drop_capabilities") {
		h.CapDrop = replace(h.CapDrop, capabilities(before.DropCapabilities), capabilities(after.DropCapabilities))
		h.CapDrop = slices.DeleteFunc(h.CapDrop, func(c string) bool { return c != allCapabilities && slices.Contains(before.DropCapabilities, c) })
	}
	if is("devices") {
		for _, device := range before.Devices {
			h.Devices = slices.DeleteFunc(h.Devices, func(m container.DeviceMapping) bool { return m == mapping(device) })
		}
		for _, device := range after.Devices {
			h.Devices = append(h.Devices, mapping(device))
		}
	}
	if is("gpu") {
		h.Devices = slices.DeleteFunc(h.Devices, func(m container.DeviceMapping) bool { return m.PathOnHost == driDevices })
		h.DeviceRequests = slices.DeleteFunc(h.DeviceRequests, func(r container.DeviceRequest) bool { return r.Driver == gpuNvidia })
		switch after.GPU {
		case "dri":
			h.Devices = append(h.Devices, mapping(driDevices))
		case gpuNvidia:
			h.DeviceRequests = append(h.DeviceRequests, container.DeviceRequest{Driver: gpuNvidia, Count: -1, Capabilities: [][]string{{"gpu"}}})
		}
	}
	if is("privileged") {
		h.Privileged = after.Privileged
		h.MaskedPaths, h.ReadonlyPaths = nil, nil // Docker chooses them from it
	}
	if is("no_new_privileges") {
		h.SecurityOpt = slices.DeleteFunc(h.SecurityOpt, func(o string) bool { return strings.HasPrefix(o, noNewPrivileges) })
		if after.NoNewPrivileges != nil && *after.NoNewPrivileges {
			h.SecurityOpt = append(h.SecurityOpt, noNewPrivileges+":true")
		}
	}
}

// isolate takes the network of a container away.
func (b *blueprint) isolate() {
	b.host.NetworkMode = "none"
	clear(b.networks)
	b.config.ExposedPorts, b.host.PortBindings, b.host.PublishAllPorts = nil, nil, false
}

func capabilities(list []string) []string {
	out := make([]string, len(list))
	for i, item := range list {
		if out[i] = item; item != allCapabilities {
			out[i] = "CAP_" + item
		}
	}
	return out
}

// replace removes some items of a list and adds others.
func replace(list, remove, add []string) []string {
	list = slices.DeleteFunc(slices.Clone(list), func(s string) bool { return slices.Contains(remove, s) || slices.Contains(add, s) })
	return append(list, add...)
}

func mapping(device string) container.DeviceMapping {
	from, to, found := strings.Cut(device, ":")
	if !found {
		to = from
	}
	return container.DeviceMapping{PathOnHost: from, PathInContainer: to, CgroupPermissions: "rwm"}
}

func (b *blueprint) applyMounts(before, after instance.Spec, is changed) {
	if !is("mounts") {
		return
	}
	for _, m := range slices.Concat(before.Mounts, after.Mounts) {
		b.unmount(m.Target)
	}
	for _, m := range after.Mounts {
		kind := mount.TypeVolume
		if isHostPath(m.Source) {
			kind = mount.TypeBind
		}
		made := mount.Mount{Type: kind, Source: m.Source, Target: m.Target, ReadOnly: m.ReadOnly}
		if m.Subpath != "" {
			made.VolumeOptions = &mount.VolumeOptions{Subpath: m.Subpath, NoCopy: true}
		}
		b.host.Mounts = append(b.host.Mounts, made)
	}
}

func (b *blueprint) unmount(target string) {
	target = path.Clean(target)
	b.host.Mounts = slices.DeleteFunc(b.host.Mounts, func(m mount.Mount) bool { return path.Clean(m.Target) == target })
	b.host.Binds = slices.DeleteFunc(b.host.Binds, func(bind string) bool {
		parts := strings.Split(bind, ":")
		return len(parts) > 1 && path.Clean(parts[1]) == target
	})
}

// secondary is the place of a container on a network that is not its main one.
// The main one stays its way to the Internet, whatever their names.
func secondary() *network.EndpointSettings { return &network.EndpointSettings{GwPriority: -1} }

func (b *blueprint) applyNetwork(before, after instance.Spec, node surroundings, is changed) error {
	if is("dns") {
		b.host.DNS = nil
		for _, server := range after.DNS {
			ip, err := netip.ParseAddr(server)
			if err != nil {
				return instance.Errorf(instance.CodeInvalid, "invalid DNS server %q", server)
			}
			b.host.DNS = append(b.host.DNS, ip)
		}
	}
	if is("hosts") {
		b.host.ExtraHosts = replace(b.host.ExtraHosts, before.Hosts, after.Hosts)
	}
	if after.ShareNetwork != "" {
		b.host.NetworkMode = container.NetworkMode("container:" + node.holder)
		clear(b.networks) // it has none of its own
		b.config.Hostname, b.config.Domainname = "", ""
		b.config.ExposedPorts, b.host.PortBindings = nil, nil // the image may have some
		return nil
	}
	if is("network", "share_network") {
		endpoint := b.networks[networkOf(before)]
		delete(b.networks, networkOf(before))
		if endpoint == nil {
			endpoint = &network.EndpointSettings{}
		}
		endpoint.IPAMConfig, endpoint.MacAddress = nil, nil // those of the other network
		if networkOf(after) == defaultNetwork {
			endpoint = &network.EndpointSettings{} // it has no aliases
		}
		b.host.NetworkMode = container.NetworkMode(networkOf(after))
		if b.networks[networkOf(after)] == nil {
			b.networks[networkOf(after)] = endpoint
		}
	}
	if is("nics", "network", "share_network") {
		for _, name := range before.NICs {
			if name != networkOf(after) {
				delete(b.networks, name)
			}
		}
		if len(after.NICs) > 0 && b.networks[networkOf(after)] == nil { // else, Docker would leave it out
			b.networks[networkOf(after)] = &network.EndpointSettings{}
		}
		for _, name := range after.NICs {
			if b.networks[name] == nil {
				b.networks[name] = secondary()
			}
		}
		if main := b.networks[networkOf(after)]; main != nil && main.GwPriority < 0 { // it was one of the others
			main.GwPriority = 0
		}
	}
	if is("aliases", "network", "share_network") && len(before.Aliases)+len(after.Aliases) > 0 {
		if endpoint := b.networks[networkOf(after)]; endpoint != nil {
			endpoint.Aliases = replace(endpoint.Aliases, before.Aliases, after.Aliases)
		} else {
			b.networks[networkOf(after)] = &network.EndpointSettings{Aliases: after.Aliases}
		}
	}
	if is("ip", "ip6", "network") {
		endpoint := b.networks[networkOf(after)]
		if endpoint == nil {
			endpoint = &network.EndpointSettings{}
			b.networks[networkOf(after)] = endpoint
		}
		endpoint.IPAMConfig = nil
		for _, text := range []string{after.IP, after.IP6} {
			if text == "" {
				continue
			}
			ip, err := netip.ParseAddr(text)
			if err != nil {
				return instance.Errorf(instance.CodeInvalid, "invalid address %q", text)
			}
			if endpoint.IPAMConfig == nil {
				endpoint.IPAMConfig = &network.EndpointIPAMConfig{}
			}
			if ip.Is6() {
				endpoint.IPAMConfig.IPv6Address = ip
			} else {
				endpoint.IPAMConfig.IPv4Address = ip
			}
		}
	}
	return nil
}

func (b *blueprint) applyPorts(after instance.Spec, is changed) error {
	if !is("ports", "share_network") {
		return nil
	}
	b.config.ExposedPorts, b.host.PortBindings = network.PortSet{}, network.PortMap{}
	for _, p := range after.Ports {
		port, ok := network.PortFrom(p.Container, network.IPProtocol(p.Protocol))
		if !ok {
			return instance.Errorf(instance.CodeInvalid, "invalid port %d/%s", p.Container, p.Protocol)
		}
		binding := network.PortBinding{}
		if p.Host != 0 {
			binding.HostPort = strconv.Itoa(int(p.Host))
		}
		if p.HostIP != "" {
			ip, err := netip.ParseAddr(p.HostIP)
			if err != nil {
				return instance.Errorf(instance.CodeInvalid, "invalid host address %q", p.HostIP)
			}
			binding.HostIP = ip
		}
		b.config.ExposedPorts[port] = struct{}{}
		b.host.PortBindings[port] = append(b.host.PortBindings[port], binding)
	}
	return nil
}

// blueprintOf reads how a container was made, so that another can replace it.
// What comes from its image is left out: the next image has its own.
func (d *Driver) blueprintOf(ctx context.Context, from container.InspectResponse) (*blueprint, error) {
	b := newBlueprint()
	if from.Config != nil {
		b.config = new(*from.Config)
	}
	if from.HostConfig != nil {
		b.host = new(*from.HostConfig)
	}
	b.config.Env, b.config.Labels = slices.Clone(b.config.Env), maps.Clone(b.config.Labels)
	b.host.ContainerIDFile = ""
	if len(from.ID) >= shortID && b.config.Hostname == from.ID[:shortID] {
		b.config.Hostname = "" // Docker chose it
	}
	image, err := d.api.ImageInspect(ctx, from.Image)
	switch {
	case isNotFound(err): // its defaults are now settings like the others
	case err != nil:
		return nil, translate(err)
	case image.Config != nil:
		forget(b.config, *image.Config)
	}
	// A volume without a name belongs to the container that will be deleted.
	for _, m := range from.Mounts {
		if m.Type != mount.TypeVolume || m.Name == "" || b.names(m.Destination) {
			continue
		}
		b.unmount(m.Destination)
		b.host.Mounts = append(b.host.Mounts, mount.Mount{Type: mount.TypeVolume, Source: m.Name, Target: m.Destination, ReadOnly: !m.RW})
		b.keep(m.Name)
	}
	b.config.Volumes = nil
	if from.NetworkSettings != nil && !b.host.NetworkMode.IsContainer() && !b.host.NetworkMode.IsHost() && !b.host.NetworkMode.IsNone() {
		for name, e := range from.NetworkSettings.Networks {
			if e == nil {
				continue
			}
			b.networks[name] = &network.EndpointSettings{
				IPAMConfig: e.IPAMConfig, Links: e.Links, DriverOpts: e.DriverOpts, GwPriority: e.GwPriority,
				Aliases: slices.DeleteFunc(slices.Clone(e.Aliases), func(a string) bool { return strings.HasPrefix(from.ID, a) }),
			}
		}
		if name, known := attached(from); known && name != defaultNetwork {
			b.host.NetworkMode = container.NetworkMode(name) // Docker would connect it again to the one it left
		}
	}
	return b, nil
}

const shortID = 12

// names says whether a mount has a source that someone chose.
func (b *blueprint) names(target string) bool {
	target = path.Clean(target)
	return slices.ContainsFunc(b.host.Mounts, func(m mount.Mount) bool { return path.Clean(m.Target) == target && m.Source != "" }) ||
		slices.ContainsFunc(b.host.Binds, func(bind string) bool {
			parts := strings.Split(bind, ":")
			return len(parts) > 1 && path.Clean(parts[1]) == target
		})
}

// keep remembers a volume that has no marker, and goes away with the instance.
func (b *blueprint) keep(volume string) {
	if b.config.Labels == nil {
		b.config.Labels = map[string]string{}
	}
	list := keptVolumes(b.config.Labels)
	if !slices.Contains(list, volume) {
		b.config.Labels[labelVolumes] = strings.Join(append(list, volume), ",")
	}
}

func keptVolumes(labels map[string]string) []string {
	if labels[labelVolumes] == "" {
		return nil
	}
	return strings.Split(labels[labelVolumes], ",")
}

// forget removes from the configuration of a container what it owes to its image.
func forget(c *container.Config, image imageConfig) {
	c.Env = slices.DeleteFunc(c.Env, func(line string) bool { return slices.Contains(image.Env, line) })
	maps.DeleteFunc(c.Labels, func(name, value string) bool {
		inherited, found := image.Labels[name]
		return found && inherited == value
	})
	if slices.Equal(c.Entrypoint, image.Entrypoint) {
		c.Entrypoint = nil
		if slices.Equal(c.Cmd, image.Cmd) {
			c.Cmd = nil
		}
	}
	if c.User == image.User {
		c.User = ""
	}
	if c.WorkingDir == image.WorkingDir {
		c.WorkingDir = ""
	}
	if c.StopSignal == image.StopSignal {
		c.StopSignal = ""
	}
	if slices.Equal(c.Shell, image.Shell) {
		c.Shell = nil
	}
	if c.Healthcheck != nil && image.Healthcheck != nil && slices.Equal(c.Healthcheck.Test, image.Healthcheck.Test) &&
		c.Healthcheck.Interval == image.Healthcheck.Interval && c.Healthcheck.Retries == image.Healthcheck.Retries {
		c.Healthcheck = nil
	}
	c.OnBuild = nil
}
