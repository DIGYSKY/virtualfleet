package compose

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/docker/go-units"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	filesInfix  = ".files-"
	volumeInfix = "_" // as Compose does
	dirsInfix   = ".dir-"
	repoFiles   = "repository"

	defaultWait = 2 * time.Minute
	// longWait is for a program whose end is awaited, such as the migration of a
	// database.
	longWait    = 20 * time.Minute
	defaultMode = 0o444

	noNetwork   = "none"
	hostNetwork = "host"
	noCheck     = "none"
	nvidia      = "nvidia"
	never       = "no"
	usual       = "unless-stopped"
)

// ownCapabilities are those that Docker gives to every container.
var ownCapabilities = []string{
	"AUDIT_WRITE", "CHOWN", "DAC_OVERRIDE", "FOWNER", "FSETID", "KILL", "MKNOD", "NET_BIND_SERVICE", "NET_RAW", "SETFCAP", "SETGID", "SETPCAP",
	"SETUID", "SYS_CHROOT",
}

var sockets = []string{"/var/run/docker.sock", "/run/docker.sock"}

// reader makes a plan of a file.
type reader struct {
	*loaded
	bundle Bundle
	o      Options
	plan   Plan
	built  map[string]string // the images that the services build, by the name that they give
	paths  map[string]string // the volumes that stand for a path, to tell two of them apart
}

// Read says what a file asks for. The plan of a draft has what could be read, even
// with an error.
func Read(ctx context.Context, b Bundle, o Options) (Plan, error) {
	l, err := load(ctx, b, o)
	r := &reader{loaded: l, bundle: b, o: o, built: map[string]string{}, paths: map[string]string{}}
	r.plan.Notes, r.plan.Variables = l.notes, l.variables
	if err != nil {
		return r.plan, err
	}
	if len(l.Services) == 0 {
		return r.plan, invalid("%s has no service to deploy", b.File)
	}
	if len(l.Services) > MaxServices {
		return r.plan, invalid("%s has too many services: %d at most", b.File, MaxServices)
	}
	r.plan.Network = cmp.Or(o.Network, o.App)
	order, err := r.order()
	if err != nil {
		return r.plan, err
	}
	if err := r.resources(); err != nil {
		return r.plan, err
	}
	names := map[string]string{}
	for _, name := range order {
		s := l.Services[name]
		if s.Build != nil {
			image := BuiltImages + o.App + "/" + slug(name) + ":" + strconv.Itoa(o.Number)
			if s.Image != "" {
				r.built[s.Image] = image
			}
		}
		if other, taken := names[slug(name)]; taken {
			return r.plan, invalid("the services %s and %s would have the same name", other, name)
		}
		names[slug(name)] = name
	}
	for _, name := range slices.Sorted(maps.Keys(l.DisabledServices)) {
		r.note(NoteSkipped, name, "")
	}
	for _, name := range order {
		one, err := r.service(l.Services[name])
		if err != nil {
			known := instance.CodeOf(err)
			if known == instance.CodeInternal {
				known = instance.CodeInvalid
			}
			return r.plan, instance.Errorf(known, "%s: %s: %s", b.File, name, err)
		}
		r.plan.Services = append(r.plan.Services, one)
	}
	r.links()
	return r.plan, nil
}

func (r *reader) note(code NoteCode, service, what string) {
	r.plan.Notes = append(r.plan.Notes, Note{Code: code, Service: service, What: what})
}

func (r *reader) need(right Right, service, what string) {
	r.plan.Needs = append(r.plan.Needs, Need{Right: right, Service: service, What: what})
}

// slug writes a name of Compose as VirtualFleet writes its own.
func slug(name string) string {
	return strings.Trim(strings.Map(func(c rune) rune {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			return c
		}
		return '-'
	}, strings.ToLower(name)), "-")
}

func (r *reader) instanceOf(service string) string { return r.o.App + "-" + slug(service) }

// needed lists the services that one needs before it.
func (r *reader) needed(s types.ServiceConfig) []string {
	out := slices.Collect(maps.Keys(s.DependsOn))
	for _, link := range s.Links {
		name, _, _ := strings.Cut(link, ":")
		out = append(out, name)
	}
	if name, found := strings.CutPrefix(s.NetworkMode, types.ServicePrefix); found {
		out = append(out, name)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// needs tells the order to an instance: it also counts later, when several start.
func (r *reader) needs(s types.ServiceConfig, out *Service) error {
	for _, name := range r.needed(s) {
		if _, there := r.Services[name]; there && !slices.Contains(out.Spec.After, r.instanceOf(name)) {
			out.Spec.After = append(out.Spec.After, r.instanceOf(name))
		}
	}
	return nil
}

func (r *reader) order() ([]string, error) {
	var out []string
	doing := map[string]bool{}
	var visit func(name string) error
	visit = func(name string) error {
		s, there := r.Services[name]
		if !there || slices.Contains(out, name) {
			return nil // the library refuses what is needed and missing
		}
		if doing[name] {
			return invalid("%s: the service %s needs itself, through others", r.bundle.File, name)
		}
		doing[name] = true
		for _, other := range r.needed(s) {
			if err := visit(other); err != nil {
				return err
			}
		}
		out = append(out, name)
		return nil
	}
	for _, name := range slices.Sorted(maps.Keys(r.Services)) {
		if err := visit(name); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// resources checks the networks and the volumes of the file.
func (r *reader) resources() error {
	var networks []string
	for _, name := range slices.Sorted(maps.Keys(r.Networks)) {
		n := r.Networks[name]
		switch {
		case bool(n.External):
			return invalid("%s: the network %s belongs to something else: the services of an app only share one of their own", r.bundle.File, name)
		case n.Driver != "" && n.Driver != "bridge":
			return invalid("%s: the network %s cannot use the driver %s", r.bundle.File, name, n.Driver)
		}
		networks = append(networks, name)
	}
	if len(networks) > 1 {
		r.note(NoteOneNetwork, "", strings.Join(networks, ", "))
	}
	for _, name := range slices.Sorted(maps.Keys(r.Volumes)) {
		v := r.Volumes[name]
		switch {
		case bool(v.External):
			return invalid("%s: the volume %s belongs to something else: an app only uses its own", r.bundle.File, name)
		case v.Driver != "" && v.Driver != "local":
			return invalid("%s: the volume %s cannot use the driver %s", r.bundle.File, name, v.Driver)
		case v.Name != "" && v.Name != r.o.App+volumeInfix+name:
			r.note(NoteVolumeName, "", v.Name)
		}
	}
	return nil
}

func seconds(d *types.Duration) int {
	if d == nil {
		return 0
	}
	return int((time.Duration(*d) + time.Second - 1) / time.Second)
}

func (r *reader) service(s types.ServiceConfig) (Service, error) {
	out := Service{Name: s.Name, Instance: r.instanceOf(s.Name), Rollout: instance.Rollout{Wait: int(defaultWait.Seconds())}}
	spec := &out.Spec
	spec.Command, spec.Entrypoint, spec.User, spec.Directory = s.Command, s.Entrypoint, s.User, s.WorkingDir
	spec.Hostname, spec.ReadOnly, spec.StopSignal, spec.StopTimeout = s.Hostname, s.ReadOnly, s.StopSignal, seconds(s.StopGracePeriod)
	spec.Init, spec.SharedMemory, spec.CPUSet, spec.DNS = s.Init != nil && *s.Init, int64(s.ShmSize), s.CPUSet, s.DNS
	spec.Sysctls = s.Sysctls
	for _, step := range []func(types.ServiceConfig, *Service) error{
		r.image, r.environment, r.needs, r.power, r.network, r.ports, r.volumes, r.files, r.rights, r.ends, r.health, r.logs,
	} {
		if err := step(s, &out); err != nil {
			return out, err
		}
	}
	return out, nil
}

func (r *reader) image(s types.ServiceConfig, out *Service) error {
	switch {
	case s.Command != nil && len(s.Command) == 0, s.Entrypoint != nil && len(s.Entrypoint) == 0:
		return invalid("an empty command or entrypoint does not work: write the program to run")
	case s.Build == nil:
		out.Spec.Image = s.Image
		if image, found := r.built[s.Image]; found {
			out.Spec.Image, out.Spec.Pull = image, "never"
			return nil
		}
		if strings.HasPrefix(s.Image, BuiltImages) {
			return invalid("the image %s belongs to another version: give the build of this one", s.Image)
		}
		switch s.PullPolicy {
		case "", types.PullPolicyMissing, types.PullPolicyIfNotPresent:
		case types.PullPolicyNever, types.PullPolicyBuild:
			return invalid("the image %s comes from nowhere: give its build, or let it be downloaded", s.Image)
		default: // always, daily, weekly...
			out.Fetch = true
		}
		return nil
	}
	b := s.Build
	if strings.Contains(b.Context, "://") || strings.HasPrefix(b.Context, "git@") || strings.HasPrefix(b.Context, "~") {
		return invalid("the build directory %s is not in the repository", b.Context)
	}
	directory, err := r.inRepository(b.Context)
	if err != nil {
		return err
	}
	build := &instance.Build{
		Image: BuiltImages + r.o.App + "/" + slug(s.Name) + ":" + strconv.Itoa(r.o.Number), Context: directory,
		Dockerfile: path.Join(directory, b.Dockerfile), Target: b.Target, Fresh: b.NoCache, Args: map[string]string{}, Secrets: map[string]string{},
	}
	for name, value := range b.Args {
		if value != nil {
			build.Args[name] = *value
		} else if given, found := r.lookup(name); found {
			build.Args[name] = given
		}
	}
	for _, secret := range b.Secrets {
		c, there := r.Secrets[secret.Source]
		if !there || c.Environment == "" {
			return invalid("the build secret %s must come from a variable, with environment", secret.Source)
		}
		id := secret.Target
		if id == "" || path.IsAbs(id) {
			id = secret.Source
		}
		build.Secrets[id], _ = r.lookup(c.Environment)
	}
	out.Build, out.Spec.Image, out.Spec.Pull = build, build.Image, "never"
	return nil
}

func (r *reader) environment(s types.ServiceConfig, out *Service) error {
	env := map[string]string{}
	own := path.Join(r.dir, envFile)
	for _, f := range s.EnvFiles {
		name, err := r.inRepository(f.Path)
		if err != nil {
			return err
		}
		if name == own {
			maps.Copy(env, r.values)
			delete(env, projectName)
			delete(env, profiles)
			continue
		}
		text, found := r.bundle.Env[name]
		if !found {
			if bool(f.Required) && !r.o.Draft {
				return invalid("the version has no %q", name)
			}
			continue
		}
		values, err := readEnv(text, r.values)
		if err != nil {
			return invalid("%s cannot be read: %s", name, hide(err.Error(), r.values))
		}
		maps.Copy(env, values)
	}
	for name, value := range s.Environment {
		if value != nil {
			env[name] = *value
		} else if given, found := r.lookup(name); found {
			env[name] = given
		}
	}
	if len(env) > 0 {
		out.Spec.Env = env
	}
	return nil
}

func (r *reader) power(s types.ServiceConfig, out *Service) error {
	spec := &out.Spec
	spec.VCPU, spec.Memory, spec.Pids = round(float64(s.CPUS)), int64(s.MemLimit), max(s.PidsLimit, 0)
	if s.Scale != nil && *s.Scale != 1 {
		return invalid("scale %d does not work: add replicas to the instance, once it is online", *s.Scale)
	}
	if d := s.Deploy; d != nil {
		if d.Mode != "" && d.Mode != "replicated" || d.Replicas != nil && *d.Replicas != 1 {
			return invalid("one container per service: add replicas to the instance, once it is online")
		}
		if limits := d.Resources.Limits; limits != nil {
			if limits.NanoCPUs > 0 {
				spec.VCPU = round(float64(limits.NanoCPUs))
			}
			if limits.MemoryBytes > 0 {
				spec.Memory = int64(limits.MemoryBytes)
			}
			if limits.Pids > 0 {
				spec.Pids = limits.Pids
			}
		}
	}
	if s.MemSwapLimit > 0 && spec.Memory > 0 {
		spec.Swap = new(max(int64(s.MemSwapLimit)-spec.Memory, 0))
	}
	for _, name := range slices.Sorted(maps.Keys(s.Ulimits)) {
		u := s.Ulimits[name]
		if u.Single != 0 {
			spec.Ulimits = append(spec.Ulimits, fmt.Sprintf("%s=%d", name, u.Single))
		} else {
			spec.Ulimits = append(spec.Ulimits, fmt.Sprintf("%s=%d:%d", name, u.Soft, u.Hard))
		}
	}
	return nil
}

// round removes the noise of the numbers that the library keeps in 32 bits.
func round(v float64) float64 {
	out, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'f', 3, 64), 64)
	return out
}

func (r *reader) network(s types.ServiceConfig, out *Service) error {
	spec := &out.Spec
	for _, name := range slices.Sorted(maps.Keys(s.ExtraHosts)) {
		for _, address := range s.ExtraHosts[name] {
			spec.Hosts = append(spec.Hosts, name+":"+address)
		}
	}
	other, shared := strings.CutPrefix(s.NetworkMode, types.ServicePrefix)
	switch {
	case shared:
		if _, there := r.Services[other]; !there {
			return invalid("it uses the network of %s, which is not deployed", other)
		}
		spec.ShareNetwork = r.instanceOf(other)
		return nil
	case s.NetworkMode == noNetwork:
		spec.Network = noNetwork
		return nil
	case s.NetworkMode == hostNetwork:
		spec.Network = hostNetwork
		r.need(HostNetwork, s.Name, "network_mode: host")
		return nil
	case s.NetworkMode != "" && s.NetworkMode != "bridge" && s.NetworkMode != "default":
		return invalid("network_mode: %s does not work: the services of an app only share a network of their own", s.NetworkMode)
	}
	spec.Network = r.plan.Network
	names := []string{s.Name}
	if s.ContainerName != "" {
		names = append(names, s.ContainerName)
	}
	for _, name := range slices.Sorted(maps.Keys(s.Networks)) {
		if n := s.Networks[name]; n != nil {
			names = append(names, n.Aliases...)
		}
	}
	for _, name := range names {
		if !slices.Contains(spec.Aliases, name) {
			spec.Aliases = append(spec.Aliases, name)
		}
	}
	return nil
}

// links gives the services the names that others know them by.
func (r *reader) links() {
	for _, s := range r.Services {
		for _, link := range s.Links {
			target, alias, found := strings.Cut(link, ":")
			if !found {
				continue
			}
			for i := range r.plan.Services {
				if o := &r.plan.Services[i]; o.Name == target && o.Spec.Network == r.plan.Network && !slices.Contains(o.Spec.Aliases, alias) {
					o.Spec.Aliases = append(o.Spec.Aliases, alias)
				}
			}
		}
	}
	for i := range r.plan.Services { // the services come in any order
		if list := r.plan.Services[i].Spec.Aliases; len(list) > 1 {
			slices.Sort(list[1:])
		}
	}
}

func (r *reader) ports(s types.ServiceConfig, out *Service) error {
	add := func(port uint16) {
		if !slices.Contains(out.Ports, port) {
			out.Ports = append(out.Ports, port)
		}
	}
	for _, p := range s.Ports {
		if p.Target == 0 || p.Target > 65535 {
			return invalid("the port %d does not exist", p.Target)
		}
		if p.Protocol == "" || p.Protocol == "tcp" {
			add(uint16(p.Target))
		}
		if p.Published == "" {
			continue
		}
		host, err := strconv.ParseUint(p.Published, 10, 16)
		if err != nil {
			return invalid("the port of the node %q does not work: give one number", p.Published)
		}
		what := p.Published + "/" + p.Protocol
		r.need(NodePorts, s.Name, what)
		if !slices.Contains(r.o.Grants, NodePorts) {
			r.note(NoteUnpublish, s.Name, what)
			continue
		}
		if out.Spec.ShareNetwork != "" || out.Spec.Network != r.plan.Network {
			return invalid("the port %s cannot be published: the service has no network of its own", p.Published)
		}
		out.Spec.Ports = append(out.Spec.Ports, instance.Port{HostIP: p.HostIP, Host: uint16(host), Container: uint16(p.Target), Protocol: p.Protocol})
	}
	for _, text := range s.Expose {
		number, protocol, _ := strings.Cut(text, "/")
		if port, err := strconv.ParseUint(number, 10, 16); err == nil && port > 0 && (protocol == "" || protocol == "tcp") {
			add(uint16(port))
		}
	}
	return nil
}

func (r *reader) volumes(s types.ServiceConfig, out *Service) error {
	for _, v := range s.Volumes {
		m := instance.Mount{Target: v.Target, ReadOnly: v.ReadOnly}
		switch v.Type {
		case types.VolumeTypeTmpfs:
			line := v.Target
			var options []string
			if v.Tmpfs != nil && v.Tmpfs.Size > 0 {
				options = append(options, "size="+strconv.FormatInt(int64(v.Tmpfs.Size), 10))
			}
			if v.Tmpfs != nil && v.Tmpfs.Mode > 0 {
				options = append(options, "mode="+strconv.FormatUint(uint64(v.Tmpfs.Mode), 8))
			}
			if len(options) > 0 {
				line += ":" + strings.Join(options, ",")
			}
			out.Spec.Tmpfs = append(out.Spec.Tmpfs, line)
			continue
		case types.VolumeTypeVolume:
			if v.Source == "" { // it would only hide what the image has there, and get old
				r.note(NoteIgnored, s.Name, "volumes: "+v.Target)
				continue
			}
			m.Source = r.o.App + volumeInfix + v.Source // no other app can have a name that begins so
			if v.Volume != nil {
				m.Subpath = v.Volume.Subpath
			}
		case types.VolumeTypeBind:
			skip, err := r.bind(s, v, &m)
			if err != nil {
				return err
			}
			if skip {
				continue
			}
			out.Files = out.Files || m.Source == r.plan.Volume && r.plan.Volume != ""
		default:
			return invalid("a volume of the type %s does not work", v.Type)
		}
		out.Spec.Mounts = append(out.Spec.Mounts, m)
	}
	out.Spec.Tmpfs = append(out.Spec.Tmpfs, s.Tmpfs...)
	return nil
}

func (r *reader) bind(s types.ServiceConfig, v types.ServiceVolumeConfig, m *instance.Mount) (skip bool, err error) {
	if strings.HasPrefix(v.Source, "~") {
		return false, invalid("%s is in the home of someone: give a path of the repository, or a volume", v.Source)
	}
	if path.IsAbs(v.Source) {
		m.Source = path.Clean(v.Source)
		if slices.Contains(sockets, m.Source) {
			r.need(DockerSocket, s.Name, m.Source)
		} else {
			r.need(HostPaths, s.Name, m.Source)
		}
		return false, nil
	}
	name, err := r.inRepository(v.Source)
	if err != nil {
		return false, err
	}
	if s.Build != nil {
		context, err := r.inRepository(s.Build.Context)
		if err == nil && (name == context || name == "." || strings.HasPrefix(context, name+"/")) {
			// It is there to work on the code: the image already has the one of the version.
			r.note(NoteIgnored, s.Name, "volumes: "+v.Source+":"+v.Target)
			return true, nil
		}
	}
	kind, known := r.bundle.Paths[name]
	switch {
	case !known && !r.o.Draft:
		return false, invalid("%q was not kept with this version: deploy a new one", name)
	case kind == File || kind == Directory:
		if !v.ReadOnly {
			r.note(NoteReadOnly, s.Name, name)
		}
		m.ReadOnly = true
		m.Source, m.Subpath = r.content(Content{Path: path.Join(repoFiles, name), From: name})
	default:
		m.Source = r.o.App + dirsInfix + strings.Trim(strings.Map(func(c rune) rune {
			if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '-' || c == '_' {
				return c
			}
			return '.'
		}, name), ".")
		if other, taken := r.paths[m.Source]; taken && other != name {
			return false, invalid("the paths %s and %s would share a volume: use named volumes", other, name)
		}
		if r.paths[m.Source] == "" {
			r.note(NoteVolume, s.Name, name)
		}
		r.paths[m.Source] = name
	}
	return false, nil
}

// content adds a file to the volume of the version, and says where it is.
func (r *reader) content(c Content) (volume, subpath string) {
	r.plan.Volume = r.o.App + filesInfix + strconv.Itoa(r.o.Number)
	if !slices.ContainsFunc(r.plan.Contents, func(o Content) bool { return o.Path == c.Path }) {
		r.plan.Contents = append(r.plan.Contents, c)
	}
	return r.plan.Volume, c.Path
}

// files gives a service its configurations and its secrets.
func (r *reader) files(s types.ServiceConfig, out *Service) error {
	add := func(what, base string, from map[string]types.FileObjectConfig, ref types.FileReferenceConfig) error {
		c, there := from[ref.Source]
		if !there {
			return invalid("the file does not describe the %s %s", what, ref.Source)
		}
		if bool(c.External) {
			return invalid("the %s %s belongs to something else: give a file or a variable", what, ref.Source)
		}
		target := ref.Target
		if target == "" {
			target = ref.Source
		}
		if !path.IsAbs(target) {
			target = path.Join(base, target)
		}
		made := Content{Path: path.Join(what+"s", slug(s.Name), slug(ref.Source)), Mode: defaultMode, Text: c.Content}
		if ref.Mode != nil {
			made.Mode = int64(*ref.Mode)
		}
		for text, to := range map[string]*int{ref.UID: &made.UID, ref.GID: &made.GID} {
			if text == "" {
				continue
			}
			id, err := strconv.Atoi(text)
			if err != nil || id < 0 {
				return invalid("the %s %s belongs to %q: give a number", what, ref.Source, text)
			}
			*to = id
		}
		switch {
		case c.Environment != "":
			made.Text, _ = r.lookup(c.Environment)
		case c.File != "":
			name, err := r.inRepository(c.File)
			if err != nil {
				return err
			}
			if r.bundle.Paths[name] != File && !r.o.Draft {
				return invalid("the repository has no file %q, for the %s %s", name, what, ref.Source)
			}
			made.From, made.Text = name, ""
		}
		m := instance.Mount{Target: target, ReadOnly: true}
		m.Source, m.Subpath = r.content(made)
		out.Files, out.Spec.Mounts = true, append(out.Spec.Mounts, m)
		return nil
	}
	for _, ref := range s.Configs {
		if err := add("config", "/", objects(r.Configs), types.FileReferenceConfig(ref)); err != nil {
			return err
		}
	}
	for _, ref := range s.Secrets {
		if err := add("secret", "/run/secrets", objects(r.Secrets), types.FileReferenceConfig(ref)); err != nil {
			return err
		}
	}
	return nil
}

func (r *reader) rights(s types.ServiceConfig, out *Service) error {
	spec := &out.Spec
	if s.Privileged {
		spec.Privileged = true
		r.need(Privileged, s.Name, "privileged")
	}
	plain := func(name string) string { return strings.TrimPrefix(strings.ToUpper(name), "CAP_") }
	for _, name := range s.CapAdd {
		spec.Capabilities = append(spec.Capabilities, plain(name))
		if !slices.Contains(ownCapabilities, plain(name)) {
			r.need(Capabilities, s.Name, plain(name))
		}
	}
	for _, name := range s.CapDrop {
		spec.DropCapabilities = append(spec.DropCapabilities, plain(name))
	}
	for _, d := range s.Devices {
		device := d.Source
		if d.Target != "" && d.Target != d.Source {
			device += ":" + d.Target
		}
		spec.Devices = append(spec.Devices, device)
		if d.Permissions != "" && d.Permissions != "rwm" {
			r.note(NoteIgnored, s.Name, "devices: "+d.Source+":"+d.Permissions)
		}
		r.need(Devices, s.Name, d.Source)
	}
	cards := slices.Clone(s.Gpus)
	if s.Deploy != nil && s.Deploy.Resources.Reservations != nil {
		cards = append(cards, s.Deploy.Resources.Reservations.Devices...)
	}
	for _, c := range cards {
		if c.Driver != nvidia && (c.Driver != "" || len(c.Capabilities) > 0 && !slices.Contains(c.Capabilities, "gpu")) {
			return invalid("the devices of the driver %q do not work", c.Driver)
		}
		if spec.GPU == "" {
			r.need(Devices, s.Name, "gpu")
		}
		spec.GPU = nvidia
	}
	for _, option := range s.SecurityOpt {
		switch strings.Replace(option, "=", ":", 1) {
		case "no-new-privileges", "no-new-privileges:true":
			spec.NoNewPrivileges = new(true)
		case "no-new-privileges:false":
			spec.NoNewPrivileges = new(false)
		default:
			return invalid("security_opt: %s does not work", option)
		}
	}
	return nil
}

// ends says when the service may stop by itself, and when others wait for it.
func (r *reader) ends(s types.ServiceConfig, out *Service) error {
	policy, _, _ := strings.Cut(s.Restart, ":") // on-failure:3
	if policy == "" && s.Deploy != nil && s.Deploy.RestartPolicy != nil {
		policy = map[string]string{"none": never, "on-failure": "on-failure", "any": usual}[s.Deploy.RestartPolicy.Condition]
	}
	for _, other := range r.Services {
		if d, needs := other.DependsOn[s.Name]; needs && d.Condition == types.ServiceConditionCompletedSuccessfully {
			out.Rollout.MustEnd, out.Rollout.Wait = true, int(longWait.Seconds())
		}
	}
	switch {
	case out.Rollout.MustEnd && (policy == "always" || policy == usual):
		return invalid("other services wait for its end, but restart: %s starts it again", policy)
	case out.Rollout.MustEnd && policy == "":
		policy = never
	case policy == "":
		policy = usual // the node may start again, and nobody types the command
	}
	out.Rollout.MayEnd = policy == never || policy == "on-failure"
	out.Spec.Restart = policy
	return nil
}

func (r *reader) health(s types.ServiceConfig, out *Service) error {
	h := s.HealthCheck
	if h == nil {
		return nil
	}
	check := &instance.HealthCheck{Interval: seconds(h.Interval), Timeout: seconds(h.Timeout), StartPeriod: seconds(h.StartPeriod)}
	if h.Retries != nil {
		check.Retries = int(min(*h.Retries, 1000))
	}
	switch {
	case h.Disable || len(h.Test) > 0 && h.Test[0] == "NONE":
		check = &instance.HealthCheck{Command: noCheck}
	case len(h.Test) == 0:
		r.note(NoteIgnored, s.Name, "healthcheck")
		return nil
	case h.Test[0] == "CMD-SHELL" && len(h.Test) > 1:
		check.Command = h.Test[1]
	case h.Test[0] == "CMD" && len(h.Test) > 1:
		check.Exec = h.Test[1:]
	default:
		return invalid("the test of the health check must begin with CMD or CMD-SHELL")
	}
	// What waits for this service must leave it the time to be healthy.
	tries := max(check.Retries, 3) * (max(check.Interval, 1) + check.Timeout)
	out.Rollout.Wait = max(out.Rollout.Wait, min(check.StartPeriod+tries, int(longWait.Seconds())))
	out.Spec.Health = check
	return nil
}

func (r *reader) logs(s types.ServiceConfig, out *Service) error {
	l := s.Logging
	if l == nil {
		return nil
	}
	if l.Driver != "" && l.Driver != "json-file" && l.Driver != "local" {
		r.note(NoteIgnored, s.Name, "logging")
		return nil
	}
	if text := l.Options["max-size"]; text != "" {
		size, err := units.RAMInBytes(text)
		if err != nil || size <= 0 {
			return invalid("max-size: %s is not a size", text)
		}
		out.Spec.LogSize, out.Spec.LogFiles = size, 1
	}
	if text := l.Options["max-file"]; text != "" && out.Spec.LogSize > 0 {
		number, err := strconv.Atoi(text)
		if err != nil || number < 1 {
			return invalid("max-file: %s is not a number", text)
		}
		out.Spec.LogFiles = number
	}
	return nil
}
