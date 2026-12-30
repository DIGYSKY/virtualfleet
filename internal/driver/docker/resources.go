package docker

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/containerd/errdefs"
	"github.com/distribution/reference"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/image"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	sizesAge      = time.Minute
	sizesPatience = 2 * time.Second
	sizesTimeout  = 5 * time.Minute
	digestChars   = 12
)

// containers lists every container, running or not, with the name that VirtualFleet
// shows: one that another is replacing has the same.
func (d *Driver) containers(ctx context.Context) (map[string]container.Summary, error) {
	list, err := d.api.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return nil, translate(err)
	}
	out := make(map[string]container.Summary, len(list.Items))
	for _, c := range list.Items {
		if len(c.Names) > 0 {
			out[strings.TrimPrefix(c.Names[0], "/")] = c
		}
	}
	return out, nil
}

// shown is the name of the instance that a container belongs to.
func shown(name string) string {
	return strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(name, backupSuffix), copierSuffix), lookerSuffix)
}

func users(all map[string]container.Summary, uses func(container.Summary) bool) []string {
	var out []string
	for name, c := range all {
		if uses(c) {
			out = append(out, shown(name))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Networks implements driver.Driver.
func (d *Driver) Networks(ctx context.Context) ([]instance.Network, error) {
	list, err := d.api.NetworkList(ctx, client.NetworkListOptions{})
	if err != nil {
		return nil, translate(err)
	}
	all, err := d.containers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]instance.Network, 0, len(list.Items))
	for _, n := range list.Items {
		item := observeNetwork(n.Network)
		for name, c := range all {
			if c.NetworkSettings == nil {
				continue
			}
			// One that never started only has the name of its network.
			if endpoint := c.NetworkSettings.Networks[n.Name]; endpoint != nil && (endpoint.NetworkID == "" || endpoint.NetworkID == n.ID) {
				item.Members = append(item.Members, instance.Member{
					Kind: instance.Container, Name: shown(name), Address: strings.Join(addresses(endpoint), ", "),
				})
			}
		}
		slices.SortFunc(item.Members, func(a, b instance.Member) int { return strings.Compare(a.Name, b.Name) })
		out = append(out, item)
	}
	return out, nil
}

func observeNetwork(n network.Network) instance.Network {
	out := instance.Network{
		Engine: instance.Docker, Name: n.Name, Driver: n.Driver, Project: n.Labels[labelProject], Default: n.Name == defaultNetwork,
	}
	if m := marker(n.Labels); m != nil {
		out.ID = m.ID
	}
	switch n.Driver {
	case "bridge":
		out.Kind = instance.NAT
		if n.Internal {
			out.Kind = instance.Isolated
		}
	case "macvlan", "ipvlan":
		out.Kind, out.Interface = instance.Bridge, n.Options["parent"]
	}
	for _, c := range n.IPAM.Config {
		if c.Subnet.IsValid() {
			out.Subnets = append(out.Subnets, c.Subnet.String())
		}
	}
	return out
}

// MoveNetwork implements driver.Driver. Docker cannot change a network.
func (d *Driver) MoveNetwork(context.Context, instance.Managed, instance.NetworkSpec) error {
	return instance.Errorf(instance.CodeInvalid, "docker cannot move a network: delete it, then create it again")
}

// AddNetwork implements driver.Driver. The containers of a network find each
// other by name.
func (d *Driver) AddNetwork(ctx context.Context, m instance.Managed, spec instance.NetworkSpec) error {
	if err := m.Check(); err != nil {
		return err
	}
	list, err := d.api.NetworkList(ctx, client.NetworkListOptions{})
	if err != nil {
		return translate(err)
	}
	if slices.ContainsFunc(list.Items, func(n network.Summary) bool { return n.Labels[labelID] == m.ID() }) {
		return nil // already done
	}
	// Docker accepts several networks with the same name.
	if slices.ContainsFunc(list.Items, func(n network.Summary) bool { return n.Name == m.Name() }) {
		return instance.Errorf(instance.CodeInvalid, "docker already has a network named %q", m.Name())
	}
	options, err := networkOptions(m, spec)
	if err != nil {
		return err
	}
	_, err = d.api.NetworkCreate(ctx, m.Name(), options)
	if errdefs.IsInvalidArgument(err) || errdefs.IsPermissionDenied(err) || errdefs.IsConflict(err) {
		return instance.Errorf(instance.CodeInvalid, "docker refuses this network: %s", err)
	}
	return translate(err)
}

func networkOptions(m instance.Managed, spec instance.NetworkSpec) (client.NetworkCreateOptions, error) {
	out := client.NetworkCreateOptions{Driver: "bridge", Internal: spec.Kind == instance.Isolated, Labels: labels(m.Marker())}
	if spec.Range == "" && spec.Kind != instance.Bridge { // Docker finds one that is free
		return out, nil
	}
	addresses, err := netip.ParsePrefix(spec.Range)
	if err != nil {
		return out, instance.Errorf(instance.CodeInvalid, "invalid range %q", spec.Range)
	}
	config := network.IPAMConfig{Subnet: addresses}
	if spec.Kind == instance.Bridge {
		subnet, err := netip.ParsePrefix(spec.Subnet)
		if err != nil {
			return out, instance.Errorf(instance.CodeInvalid, "invalid range %q", spec.Subnet)
		}
		config = network.IPAMConfig{Subnet: subnet, IPRange: addresses}
		if config.Gateway, err = netip.ParseAddr(spec.Gateway); err != nil {
			return out, instance.Errorf(instance.CodeInvalid, "invalid gateway %q", spec.Gateway)
		}
		out.Driver, out.Options = "macvlan", map[string]string{"parent": spec.Interface}
	}
	out.IPAM = &network.IPAM{Config: []network.IPAMConfig{config}}
	if spec.Range6 == "" {
		return out, nil
	}
	six, err := netip.ParsePrefix(spec.Range6)
	if err != nil {
		return out, instance.Errorf(instance.CodeInvalid, "invalid range %q", spec.Range6)
	}
	out.EnableIPv6 = new(true)
	out.IPAM.Config = append(out.IPAM.Config, network.IPAMConfig{Subnet: six})
	if instance.PublicRange(spec.Range6) { // docker then only lets in what goes to a published port
		out.Options = map[string]string{"com.docker.network.bridge.gateway_mode_ipv6": "routed"}
	}
	return out, nil
}

// DeleteNetwork implements driver.Driver.
func (d *Driver) DeleteNetwork(ctx context.Context, m instance.Managed) error {
	if err := m.Check(); err != nil {
		return err
	}
	list, err := d.api.NetworkList(ctx, client.NetworkListOptions{Filters: ownedBy(m.ID())})
	if err != nil {
		return translate(err)
	}
	for _, n := range list.Items {
		if found := marker(n.Labels); found == nil || found.ID != m.ID() { // do not rely on the filter alone
			continue
		}
		all, err := d.containers(ctx)
		if err != nil {
			return err
		}
		// Docker only looks at those that run.
		if names := users(all, func(c container.Summary) bool {
			return c.NetworkSettings != nil && c.NetworkSettings.Networks[n.Name] != nil
		}); len(names) > 0 {
			return instance.Errorf(instance.CodeInvalid, "the network %q is used by %s", n.Name, strings.Join(names, ", "))
		}
		if _, err := d.api.NetworkRemove(ctx, n.ID, client.NetworkRemoveOptions{}); err != nil && !errdefs.IsNotFound(err) {
			return translate(err)
		}
	}
	return nil
}

// sizes keeps what the volumes take. Docker reads every file to know, which may
// take minutes.
type sizes struct {
	mu      sync.Mutex
	known   map[string]int64
	at      time.Time
	reading chan struct{} // closed when the one in progress ends
}

// volumeSizes returns the latest sizes, and reads them again when they are old.
// It does not wait for long.
func (d *Driver) volumeSizes(ctx context.Context) map[string]int64 {
	s := &d.sizes
	s.mu.Lock()
	if s.reading == nil && time.Since(s.at) > sizesAge {
		done := make(chan struct{})
		s.reading = done
		go func() { //nolint:gosec // it outlives the request on purpose
			ctx, cancel := context.WithTimeout(context.Background(), sizesTimeout)
			defer cancel()
			usage, err := d.api.DiskUsage(ctx, client.DiskUsageOptions{Volumes: true, Verbose: true})
			s.mu.Lock()
			defer s.mu.Unlock()
			if err == nil {
				s.known = map[string]int64{}
				for _, v := range usage.Volumes.Items {
					if v.UsageData != nil && v.UsageData.Size >= 0 {
						s.known[v.Name] = v.UsageData.Size
					}
				}
			}
			s.at, s.reading = time.Now(), nil
			close(done)
		}()
	}
	reading := s.reading
	s.mu.Unlock()
	if reading != nil {
		select {
		case <-reading:
		case <-time.After(sizesPatience):
		case <-ctx.Done():
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.known // never changed once it is there
}

// Volumes implements driver.Driver.
func (d *Driver) Volumes(ctx context.Context) ([]instance.Volume, error) {
	list, err := d.api.VolumeList(ctx, client.VolumeListOptions{})
	if err != nil {
		return nil, translate(err)
	}
	all, err := d.containers(ctx)
	if err != nil {
		return nil, err
	}
	sizes := d.volumeSizes(ctx)
	out := make([]instance.Volume, 0, len(list.Items))
	for _, v := range list.Items {
		if v.Labels[labelSecrets] != "" { // it comes and goes with its container
			continue
		}
		item := instance.Volume{
			Engine: instance.Docker, Name: v.Name, Kind: instance.VolumeData, Project: v.Labels[labelProject],
			UsedBy: users(all, func(c container.Summary) bool {
				return slices.ContainsFunc(c.Mounts, func(m container.MountPoint) bool { return m.Type == mount.TypeVolume && m.Name == v.Name })
			}),
		}
		if m := marker(v.Labels); m != nil {
			item.Owner = m.ID
		}
		if size, known := sizes[v.Name]; known {
			item.Used = &size
		}
		out = append(out, item)
	}
	return out, nil
}

// AddVolume implements driver.Keeper. The directory of the pool must be there: a disk
// that is not mounted would otherwise give an empty volume.
func (d *Driver) AddVolume(ctx context.Context, m instance.Managed, place instance.VolumePlace) error {
	if err := m.Check(); err != nil {
		return err
	}
	found, err := d.api.VolumeInspect(ctx, place.Name, client.VolumeInspectOptions{})
	if err == nil {
		if mark := marker(found.Volume.Labels); mark == nil || mark.ID != m.ID() {
			return instance.Errorf(instance.CodeNameTaken, "docker already has a volume named %q", place.Name)
		}
		return nil
	}
	if !errdefs.IsNotFound(err) {
		return translate(err)
	}
	made := client.VolumeCreateOptions{Name: place.Name, Labels: labels(m.Marker())}
	if place.Path != "" {
		if err := makePlace(place.Path); err != nil {
			return err
		}
		made.Driver = "local"
		made.DriverOpts = map[string]string{"type": "none", "o": "bind", "device": place.Path}
	}
	_, err = d.api.VolumeCreate(ctx, made)
	return translate(err)
}

// makePlace makes the directory of a volume, in the one of the volumes of its pool.
// Only root goes through that one, as for those that docker keeps.
func makePlace(dir string) error {
	parent := filepath.Dir(dir)
	for _, one := range []struct {
		path string
		mode os.FileMode
	}{{parent, 0o700}, {dir, 0o755}} {
		if err := os.Mkdir(one.path, one.mode); err != nil && !errors.Is(err, fs.ErrExist) {
			return instance.Errorf(instance.CodeInvalid, "cannot make the directory %s: %s", one.path, errors.Unwrap(err))
		}
		if info, err := os.Lstat(one.path); err != nil || !info.IsDir() {
			return instance.Errorf(instance.CodeInvalid, "%s is not a directory", one.path)
		}
	}
	return nil
}

// DeleteVolume implements driver.Driver. The files of a pool stay.
func (d *Driver) DeleteVolume(ctx context.Context, m instance.Managed, _, name string) error {
	if err := m.Check(); err != nil {
		return err
	}
	v, err := d.api.VolumeInspect(ctx, name, client.VolumeInspectOptions{})
	if errdefs.IsNotFound(err) {
		return nil // already done
	}
	if err != nil {
		return translate(err)
	}
	if found := marker(v.Volume.Labels); found == nil || found.ID != m.ID() {
		return instance.Errorf(instance.CodeReadOnly, "VirtualFleet did not make the volume %s", name)
	}
	_, err = d.api.VolumeRemove(ctx, name, client.VolumeRemoveOptions{})
	if errdefs.IsConflict(err) {
		return instance.Errorf(instance.CodeInvalid, "a container uses the volume %s", name)
	}
	if errdefs.IsNotFound(err) {
		return nil
	}
	return translate(err)
}

// StoredImages implements driver.Driver. An image has an entry for each of its
// names.
func (d *Driver) StoredImages(ctx context.Context) ([]instance.StoredImage, error) {
	list, err := d.api.ImageList(ctx, client.ImageListOptions{})
	if err != nil {
		return nil, translate(err)
	}
	all, err := d.containers(ctx)
	if err != nil {
		return nil, err
	}
	return storedImages(list.Items, all), nil
}

func storedImages(images []image.Summary, all map[string]container.Summary) []instance.StoredImage {
	named := map[string]bool{} // the repositories that have an image under one of their tags
	for _, i := range images {
		for _, tag := range tagsOf(i) {
			named[repositoryOf(tag)] = true
		}
	}
	var out []instance.StoredImage
	for _, i := range images {
		item := instance.StoredImage{
			Kind: instance.Container, ID: i.ID, Version: shortDigest(i.ID), Size: i.Size,
			UsedBy: users(all, func(c container.Summary) bool { return c.ImageID == i.ID }),
		}
		if i.Created > 0 { // some images say 1970, to be the same at each build
			item.CreatedAt = time.Unix(i.Created, 0).UTC()
		}
		if len(i.RepoDigests) > 0 {
			name, digest, _ := strings.Cut(i.RepoDigests[0], "@")
			item.Version, item.Title = shortDigest(digest), name // what it was called before another took its name
		}
		tags := tagsOf(i)
		for _, tag := range tags {
			one := item
			one.ID, one.Name, one.Title = tag, tag, ""
			if versions := versionsOf(tag, i.RepoDigests); len(versions) > 0 {
				one.Version, one.Also = versions[0], versions[1:]
			}
			out = append(out, one)
		}
		if len(tags) == 0 {
			// Another image took its name. One that was asked for by its digest never had
			// any, and may be the only one of its repository.
			item.Old = item.Title == "" || named[item.Title]
			out = append(out, item)
		}
	}
	return out
}

func tagsOf(i image.Summary) []string {
	return slices.DeleteFunc(slices.Clone(i.RepoTags), func(tag string) bool { return tag == "" || tag == "<none>:<none>" })
}

func repositoryOf(tag string) string { return tag[:strings.LastIndexByte(tag, ':')] }

// versionsOf returns the published versions that have the content of an image,
// under one of its names. There are several when only another platform changed.
func versionsOf(tag string, digests []string) []string {
	repository := repositoryOf(tag)
	var out []string
	for _, d := range digests {
		if name, digest, _ := strings.Cut(d, "@"); name == repository {
			out = append(out, shortDigest(digest))
		}
	}
	return out
}

// shortDigest keeps the start of sha256:0a1b…
func shortDigest(digest string) string {
	_, sum, found := strings.Cut(digest, ":")
	if !found {
		sum = digest
	}
	return sum[:min(len(sum), digestChars)]
}

// FetchImage implements driver.Driver.
func (d *Driver) FetchImage(ctx context.Context, name string) error {
	return d.pull(ctx, name, "always")
}

// LatestImage implements driver.Driver.
func (d *Driver) LatestImage(ctx context.Context, name string) (string, error) {
	ref, err := reference.ParseNormalizedNamed(name)
	if err != nil {
		return "", instance.Errorf(instance.CodeInvalid, "invalid image %q: %s", name, err)
	}
	host, auth, err := d.login(name)
	if err != nil {
		return "", err
	}
	found, err := d.api.DistributionInspect(ctx, reference.TagNameOnly(ref).String(), client.DistributionInspectOptions{EncodedRegistryAuth: auth})
	if refused(err) {
		return "", refusal(name, host, auth, err)
	}
	if err != nil {
		return "", translate(err)
	}
	return shortDigest(string(found.Descriptor.Digest)), nil
}

// DeleteImage implements driver.Driver.
func (d *Driver) DeleteImage(ctx context.Context, id string) error {
	found, err := d.api.ImageInspect(ctx, id)
	if errdefs.IsNotFound(err) {
		return nil // already done
	}
	if err != nil {
		return translate(err)
	}
	all, err := d.containers(ctx)
	if err != nil {
		return err
	}
	another := len(found.RepoTags) > 1 && slices.Contains(found.RepoTags, id) // only this name goes away
	if names := users(all, func(c container.Summary) bool { return c.ImageID == found.ID }); len(names) > 0 && !another {
		return instance.Errorf(instance.CodeInvalid, "the image %s is used by %s", id, strings.Join(names, ", "))
	}
	_, err = d.api.ImageRemove(ctx, id, client.ImageRemoveOptions{PruneChildren: true})
	if errdefs.IsConflict(err) {
		return instance.Errorf(instance.CodeInvalid, "docker still needs the image %s: %s", id, err)
	}
	if errdefs.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("delete image %s: %w", id, translate(err))
	}
	return nil
}
