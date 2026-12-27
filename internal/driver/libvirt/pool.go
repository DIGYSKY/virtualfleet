package libvirt

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	golibvirt "github.com/digitalocean/go-libvirt"
	"libvirt.org/go/libvirtxml"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// stored is a volume with what depends on it.
type stored struct {
	ref     golibvirt.StorageVol
	path    string
	format  string
	backing string
	created time.Time
	size    int64
	used    int64
	users   []string // the VMs that have it as a disk, or as the base of one
	child   string   // a volume that only holds its differences with this one
}

func (s stored) key() string { return s.ref.Pool + "/" + s.ref.Name }

// inspect reads every volume of the active pools, and who uses it.
func inspect(l *golibvirt.Libvirt) ([]stored, error) {
	pools, _, err := l.ConnectListAllStoragePools(1, golibvirt.ConnectListStoragePoolsActive)
	if err != nil {
		return nil, fmt.Errorf("list storage pools: %w", err)
	}
	var out []stored
	for _, pool := range pools {
		volumes, _, err := l.StoragePoolListAllVolumes(pool, 1, 0)
		if err != nil {
			return nil, fmt.Errorf("list volumes of pool %s: %w", pool.Name, err)
		}
		for _, v := range volumes {
			if v.Name == instance.VolumesDir {
				continue
			}
			parsed, err := describeVolume(l, v)
			if hasCode(err, golibvirt.ErrNoStorageVol) {
				continue // deleted since the listing
			}
			if err != nil {
				return nil, err
			}
			item := stored{ref: v}
			if _, capacity, allocation, err := l.StorageVolGetInfo(v); err == nil {
				item.size, item.used = int64(capacity), int64(allocation) //nolint:gosec // far below 2^63
			}
			if t := parsed.Target; t != nil {
				item.path = t.Path
				if t.Format != nil {
					item.format = t.Format.Type
				}
				if t.Timestamps != nil {
					item.created = time.Unix(int64(seconds(t.Timestamps.Mtime)), 0).UTC()
				}
			}
			if parsed.BackingStore != nil {
				item.backing = parsed.BackingStore.Path
			}
			out = append(out, item)
		}
	}
	users, err := diskUsers(l)
	if err != nil {
		return nil, err
	}
	link(out, users)
	return out, nil
}

// countVolumes leaves out what is there for the containers.
func countVolumes(l *golibvirt.Libvirt, pool golibvirt.StoragePool) (int, error) {
	list, _, err := l.StoragePoolListAllVolumes(pool, 1, 0)
	return len(slices.DeleteFunc(list, func(v golibvirt.StorageVol) bool { return v.Name == instance.VolumesDir })), err
}

// diskUsers gives the VMs that have a disk, by path and by pool/volume.
func diskUsers(l *golibvirt.Libvirt) (map[string][]string, error) {
	domains, _, err := l.ConnectListAllDomains(1, 0)
	if err != nil {
		return nil, fmt.Errorf("list domains: %w", err)
	}
	out := map[string][]string{}
	for _, ref := range domains {
		current, err := describe(l, ref)
		if golibvirt.IsNotFound(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		next, err := persistent(l, ref) // a disk may wait for the next start
		if err != nil {
			next = current.XML
		}
		for _, xml := range []*libvirtxml.Domain{current.XML, next} {
			if xml.Devices == nil {
				continue
			}
			for _, disk := range xml.Devices.Disks {
				if at := diskSource(disk); at != "" && !slices.Contains(out[at], ref.Name) {
					out[at] = append(out[at], ref.Name)
				}
			}
		}
		kept, err := snapshotDisks(l, ref)
		if golibvirt.IsNotFound(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, at := range kept {
			if !slices.Contains(out[at], ref.Name) {
				out[at] = append(out[at], ref.Name)
			}
		}
	}
	return out, nil
}

// link fills in who uses each volume. The base of a disk is used by the VM of
// the disk, at any depth.
func link(list []stored, users map[string][]string) {
	at := map[string]int{}
	for i, v := range list {
		if v.path != "" {
			at[v.path] = i
		}
	}
	for i, v := range list {
		names := slices.Clone(users[v.key()])
		if v.path != "" {
			names = append(names, users[v.path]...)
		}
		for hops := 0; hops < len(list); hops++ { // a loop would be a broken image
			for _, name := range names {
				if !slices.Contains(list[i].users, name) {
					list[i].users = append(list[i].users, name)
				}
			}
			base, found := at[list[i].backing]
			if !found {
				break
			}
			list[base].child, i = list[i].key(), base
		}
	}
	for i := range list {
		slices.Sort(list[i].users)
	}
}

// inspectAll also names the pool of VirtualFleet, where the images are.
func inspectAll(ctx context.Context, conn *Conn) (list []stored, own string, err error) {
	list, err = call(ctx, conn, func(l *golibvirt.Libvirt) ([]stored, error) {
		if _, own, err = ownPool(l); err != nil {
			return nil, err
		}
		return inspect(l)
	})
	return list, own, err
}

// imageOf recognizes an image that VirtualFleet keeps for new VMs, in its own pool, and
// reads its name: debian-13-95353a3ba848.qcow2.
func imageOf(v golibvirt.StorageVol, own string) (key, version, format string, ok bool) {
	dot := strings.LastIndexByte(v.Name, '.') // ubuntu-26.04-0a1b…
	if dot < 0 {
		return "", "", "", false
	}
	base, format := v.Name[:dot], v.Name[dot+1:]
	at := strings.LastIndexByte(base, '-')
	if v.Pool != own || at < 1 || format != "qcow2" && format != "iso" ||
		!versionPattern.MatchString(base[at+1:]) || ownerOf(v.Name) != "" {
		return "", "", "", false
	}
	return base[:at], base[at+1:], format, true
}

// Volumes implements driver.Driver.
func (d *Driver) Volumes(ctx context.Context) ([]instance.Volume, error) {
	list, own, err := inspectAll(ctx, d.conn)
	if err != nil {
		return nil, translate(err)
	}
	out := make([]instance.Volume, 0, len(list))
	for _, v := range list {
		if strings.HasPrefix(v.ref.Name, partialPrefix) || strings.HasPrefix(v.ref.Name, scratchPrefix) {
			continue
		}
		item := instance.Volume{
			Engine: instance.Libvirt, Name: v.ref.Name, Pool: v.ref.Pool, Kind: instance.VolumeDisk,
			Capacity: v.size, Used: &v.used, Owner: ownerOf(v.ref.Name), UsedBy: v.users, Base: v.child != "",
		}
		_, _, _, image := imageOf(v.ref, own)
		switch {
		case image:
			item.Kind = instance.VolumeImage
		case v.format == "iso" || strings.HasSuffix(strings.ToLower(v.ref.Name), ".iso"):
			item.Kind = instance.VolumeISO
		}
		out = append(out, item)
	}
	return out, nil
}

// DeleteVolume implements driver.Driver.
func (d *Driver) DeleteVolume(ctx context.Context, m instance.Managed, pool, name string) error {
	if err := m.Check(); err != nil {
		return err
	}
	if ownerOf(name) != m.ID() {
		return instance.Errorf(instance.CodeReadOnly, "VirtualFleet did not make the volume %s", name)
	}
	return d.dropFree(ctx, pool, name, 0)
}

// dropFree deletes a volume that nothing uses. If its pool is busy, it waits for this long.
func (d *Driver) dropFree(ctx context.Context, pool, name string, wait time.Duration) error {
	_, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) (struct{}, error) {
		if ref, err := l.StoragePoolLookupByName(pool); err == nil {
			if err := reread(ctx, l, ref, wait); err != nil { // a disk may have been built on this one
				return struct{}{}, err
			}
		}
		list, err := inspect(l)
		if err != nil {
			return struct{}{}, err
		}
		i := slices.IndexFunc(list, func(v stored) bool { return v.ref.Pool == pool && v.ref.Name == name })
		if i < 0 {
			return struct{}{}, nil // already done
		}
		if v := list[i]; len(v.users) > 0 {
			return struct{}{}, instance.Errorf(instance.CodeInvalid, "%s is used by %s", name, strings.Join(v.users, ", "))
		} else if v.child != "" {
			return struct{}{}, instance.Errorf(instance.CodeInvalid, "%s is the base of %s", name, v.child)
		}
		return struct{}{}, deleteVolume(l, list[i].ref)
	})
	return translate(err)
}

// Pools implements driver.Pooler.
func (d *Driver) Pools(ctx context.Context) ([]instance.Pool, error) {
	out, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) ([]instance.Pool, error) {
		pools, _, err := l.ConnectListAllStoragePools(1, 0)
		if err != nil {
			return nil, fmt.Errorf("list storage pools: %w", err)
		}
		out := make([]instance.Pool, 0, len(pools))
		for _, ref := range pools {
			text, err := l.StoragePoolGetXMLDesc(ref, 0)
			if err != nil {
				continue // deleted since the listing
			}
			var parsed libvirtxml.StoragePool
			if err := parsed.Unmarshal(text); err != nil {
				return nil, fmt.Errorf("parse storage pool %s: %w", ref.Name, err)
			}
			pool := instance.Pool{Name: ref.Name, ID: parsed.UUID, Default: isOwn(parsed)}
			if parsed.Target != nil && slices.Contains([]string{"dir", "fs", "netfs"}, parsed.Type) {
				pool.Path = parsed.Target.Path
			}
			state, capacity, _, available, err := l.StoragePoolGetInfo(ref)
			if err != nil {
				continue
			}
			pool.Active = golibvirt.StoragePoolState(state) == golibvirt.StoragePoolRunning
			if pool.Active {
				pool.Capacity, pool.Available = int64(capacity), int64(available) //nolint:gosec // far below 2^63
				if count, err := countVolumes(l, ref); err == nil {
					pool.Volumes = count
				}
			}
			out = append(out, pool)
		}
		return out, nil
	})
	return out, translate(err)
}

// AddPool implements driver.Pooler.
func (d *Driver) AddPool(ctx context.Context, m instance.Managed, path string) error {
	if err := m.Check(); err != nil {
		return err
	}
	description := libvirtxml.StoragePool{Type: "dir", Name: m.Name(), UUID: m.ID(), Target: &libvirtxml.StoragePoolTarget{Path: path}}
	text, err := description.Marshal()
	if err != nil {
		return err
	}
	_, err = call(ctx, d.conn, func(l *golibvirt.Libvirt) (struct{}, error) {
		if _, err := l.StoragePoolLookupByName(m.Name()); err == nil {
			return struct{}{}, instance.Errorf(instance.CodeInvalid, "libvirt already has a storage pool named %q", m.Name())
		} else if !hasCode(err, golibvirt.ErrNoStoragePool) {
			return struct{}{}, fmt.Errorf("look up storage pool: %w", err)
		}
		pool, err := l.StoragePoolDefineXML(text, 0)
		if err != nil {
			return struct{}{}, instance.Errorf(instance.CodeInvalid, "libvirt refuses this pool: %s", err)
		}
		if err = l.StoragePoolBuild(pool, golibvirt.StoragePoolBuildNew); err == nil {
			err = l.StoragePoolCreate(pool, 0)
		}
		if err == nil {
			err = l.StoragePoolSetAutostart(pool, 1)
		}
		if err != nil {
			_ = l.StoragePoolDestroy(pool)
			_ = l.StoragePoolUndefine(pool)
			return struct{}{}, instance.Errorf(instance.CodeInvalid, "libvirt cannot use %s: %s", path, err)
		}
		return struct{}{}, nil
	})
	return translate(err)
}

// DeletePool implements driver.Pooler. The directory stays.
func (d *Driver) DeletePool(ctx context.Context, m instance.Managed) error {
	if err := m.Check(); err != nil {
		return err
	}
	uuid, err := parseUUID(m.ID())
	if err != nil {
		return err
	}
	_, err = call(ctx, d.conn, func(l *golibvirt.Libvirt) (struct{}, error) {
		pool, err := l.StoragePoolLookupByUUID(uuid)
		if hasCode(err, golibvirt.ErrNoStoragePool) {
			return struct{}{}, nil // already done
		}
		if err != nil {
			return struct{}{}, fmt.Errorf("look up storage pool: %w", err)
		}
		active, err := l.StoragePoolIsActive(pool)
		if err != nil {
			return struct{}{}, fmt.Errorf("read storage pool: %w", err)
		}
		if active == 0 {
			return struct{}{}, instance.Errorf(instance.CodeInvalid, "the pool %q is stopped, and may still have volumes", pool.Name)
		}
		if err := reread(ctx, l, pool, 0); err != nil {
			return struct{}{}, err
		}
		if count, err := countVolumes(l, pool); err != nil {
			return struct{}{}, fmt.Errorf("read storage pool: %w", err)
		} else if count > 0 {
			return struct{}{}, instance.Errorf(instance.CodeInvalid, "the pool %q still has volumes: %d", pool.Name, count)
		}
		if err := l.StoragePoolDestroy(pool); err != nil {
			return struct{}{}, fmt.Errorf("stop storage pool: %w", err)
		}
		if err := l.StoragePoolUndefine(pool); err != nil && !hasCode(err, golibvirt.ErrNoStoragePool) {
			return struct{}{}, fmt.Errorf("delete storage pool: %w", err)
		}
		return struct{}{}, nil
	})
	return translate(err)
}

// StoredImages implements driver.Driver.
func (d *Driver) StoredImages(ctx context.Context) ([]instance.StoredImage, error) {
	list, own, err := inspectAll(ctx, d.conn)
	if err != nil {
		return nil, translate(err)
	}
	newest := map[string]time.Time{}
	for _, v := range list {
		if key, _, format, ok := imageOf(v.ref, own); ok && v.created.After(newest[key+"."+format]) {
			newest[key+"."+format] = v.created
		}
	}
	var out []instance.StoredImage
	for _, v := range list {
		key, version, format, ok := imageOf(v.ref, own)
		if !ok {
			continue
		}
		item := instance.StoredImage{
			Kind: instance.VM, ID: v.ref.Name, Version: version, Size: v.used, CreatedAt: v.created, UsedBy: v.users,
			Old: v.created.Before(newest[key+"."+format]),
		}
		if i := slices.IndexFunc(images, func(i image) bool { return i.name == key }); i >= 0 && format == "qcow2" {
			item.Name, item.Title, item.Verified = key, images[i].title, true // each has a list of checksums
		}
		out = append(out, item)
	}
	return out, nil
}

// FetchImage implements driver.Driver.
func (d *Driver) FetchImage(ctx context.Context, name string) error {
	format := "qcow2"
	if address, _, _ := strings.Cut(name, "#"); strings.HasSuffix(strings.ToLower(address), ".iso") {
		format = "iso"
	}
	_, err := d.images.get(ctx, name, format)
	return translate(err)
}

// LatestImage implements driver.Driver.
func (d *Driver) LatestImage(ctx context.Context, name string) (string, error) {
	src, _, err := lookupImage(name)
	if err != nil {
		return "", err
	}
	version, _, err := src.version(ctx, d.images.http)
	if err != nil {
		return "", err
	}
	return version[:checksumChars], nil
}

// DeleteImage implements driver.Driver. Only an image that VirtualFleet keeps for new
// VMs can go.
func (d *Driver) DeleteImage(ctx context.Context, id string) error {
	own, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) (string, error) {
		_, own, err := ownPool(l)
		return own, err
	})
	if err != nil {
		return translate(err)
	}
	key, _, _, ok := imageOf(golibvirt.StorageVol{Pool: own, Name: id}, own)
	if !ok {
		return instance.Errorf(instance.CodeReadOnly, "%s is not an image that VirtualFleet keeps", id)
	}
	unlock, free := d.images.busy.try(key)
	if !free { // a new VM may be about to use it
		return instance.Errorf(instance.CodeBusy, "another version of this image is being downloaded: delete %s once it is there", id)
	}
	defer unlock()
	return d.dropFree(ctx, own, id, 0)
}
