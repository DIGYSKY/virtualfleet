package libvirt

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"

	golibvirt "github.com/digitalocean/go-libvirt"
	"libvirt.org/go/libvirtxml"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	// The pool of VirtualFleet when the name of the machine cannot serve.
	fallbackPool = "virtualfleet"
	// Where it is, which tells it from the others whatever its name. Inside libvirt's own directory: QEMU's account can go through it, and the
	// security profiles of the distributions expect disks there.
	poolPath = "/var/lib/libvirt/images/virtualfleet"

	partialPrefix = "partial-"
	checksumChars = 12 // enough to tell the versions of one image apart
)

// poolLabel is what a pool can be named, among the names of machines.
var poolLabel = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*[a-z0-9]$`)

// newPoolName names the pool of VirtualFleet after its machine, which tells people more
// than the name of the program. Another pool may have that name already.
func newPoolName(host string, taken []string) string {
	name, _, _ := strings.Cut(strings.ToLower(host), ".")
	if !poolLabel.MatchString(name) || name == "localhost" || slices.Contains(taken, name) {
		return fallbackPool
	}
	return name
}

// ownPool finds the pool of VirtualFleet by its directory: it keeps the name that it was
// made with, even when the machine gets another one. Without a pool yet, it gives the
// name that it will have.
func ownPool(l *golibvirt.Libvirt) (pool *golibvirt.StoragePool, name string, err error) {
	pools, _, err := l.ConnectListAllStoragePools(1, 0)
	if err != nil {
		return nil, "", fmt.Errorf("list storage pools: %w", err)
	}
	var taken []string
	for _, ref := range pools {
		text, err := l.StoragePoolGetXMLDesc(ref, 0)
		if hasCode(err, golibvirt.ErrNoStoragePool) {
			continue // deleted since the listing
		}
		if err != nil {
			return nil, "", fmt.Errorf("read storage pool %s: %w", ref.Name, err)
		}
		var parsed libvirtxml.StoragePool
		if err := parsed.Unmarshal(text); err != nil {
			return nil, "", fmt.Errorf("parse storage pool %s: %w", ref.Name, err)
		}
		if isOwn(parsed) {
			return &ref, ref.Name, nil
		}
		taken = append(taken, ref.Name)
	}
	host, err := l.ConnectGetHostname()
	if err != nil {
		return nil, "", fmt.Errorf("read the name of the machine: %w", err)
	}
	return nil, newPoolName(host, taken), nil
}

func isOwn(p libvirtxml.StoragePool) bool {
	return p.Type == "dir" && p.Target != nil && p.Target.Path == poolPath
}

// ensurePool returns the pool where VirtualFleet keeps its disks, creating it on
// first use (EF-60).
func ensurePool(l *golibvirt.Libvirt) (golibvirt.StoragePool, error) {
	found, name, err := ownPool(l)
	if err != nil {
		return golibvirt.StoragePool{}, err
	}
	var pool golibvirt.StoragePool
	if found != nil {
		pool = *found
	} else {
		description := libvirtxml.StoragePool{
			Type: "dir", Name: name, Target: &libvirtxml.StoragePoolTarget{Path: poolPath},
		}
		text, err := description.Marshal()
		if err != nil {
			return pool, err
		}
		if pool, err = l.StoragePoolDefineXML(text, 0); err != nil {
			if found, _, _ = ownPool(l); found == nil { // else, another new VM was faster
				return pool, fmt.Errorf("define storage pool: %w", err)
			}
			pool = *found
		}
		if err := l.StoragePoolSetAutostart(pool, 1); err != nil {
			return pool, fmt.Errorf("autostart storage pool: %w", err)
		}
	}
	active, err := l.StoragePoolIsActive(pool)
	if err != nil {
		return pool, fmt.Errorf("read storage pool: %w", err)
	}
	if active == 0 {
		if err := l.StoragePoolBuild(pool, golibvirt.StoragePoolBuildNew); err != nil {
			return pool, fmt.Errorf("build storage pool: %w", err)
		}
		if err := l.StoragePoolCreate(pool, 0); err != nil {
			if active, other := l.StoragePoolIsActive(pool); other != nil || active == 0 {
				return pool, fmt.Errorf("start storage pool: %w", err)
			}
		}
	}
	return pool, nil
}

// poolOf finds the pool where a disk goes, VirtualFleet's own by default.
func poolOf(l *golibvirt.Libvirt, name string) (golibvirt.StoragePool, error) {
	_, own, err := ownPool(l)
	if err != nil {
		return golibvirt.StoragePool{}, err
	}
	if name == "" || name == own {
		return ensurePool(l)
	}
	pool, err := l.StoragePoolLookupByName(name)
	if hasCode(err, golibvirt.ErrNoStoragePool) {
		return pool, instance.Errorf(instance.CodeInvalid, "libvirt has no storage pool named %q", name)
	}
	if err != nil {
		return pool, fmt.Errorf("look up storage pool: %w", err)
	}
	active, err := l.StoragePoolIsActive(pool)
	if err != nil {
		return pool, fmt.Errorf("read storage pool: %w", err)
	}
	if active == 0 { // not ours: starting it is not our decision
		return pool, instance.Errorf(instance.CodeInvalid, "the storage pool %q is not active: start it with \"virsh pool-start %s\"", name, name)
	}
	return pool, nil
}

// holdsFiles says whether the volumes of a pool are files, and can be qcow2.
func holdsFiles(l *golibvirt.Libvirt, pool golibvirt.StoragePool) (bool, error) {
	text, err := l.StoragePoolGetXMLDesc(pool, 0)
	if err != nil {
		return false, fmt.Errorf("read storage pool: %w", err)
	}
	var parsed libvirtxml.StoragePool
	if err := parsed.Unmarshal(text); err != nil {
		return false, fmt.Errorf("parse storage pool: %w", err)
	}
	return slices.Contains([]string{"dir", "fs", "netfs", "gluster", "vstorage"}, parsed.Type), nil
}

// Volumes of libvirt carry no metadata. Their marker is their name, which holds
// the identifier of the instance: nothing else may be deleted (ADR-0008).
func diskName(m instance.Managed, format string) string { return volumePrefix(m) + "." + format }
func seedName(m instance.Managed) string                { return volumePrefix(m) + "-seed.iso" }
func volumePrefix(m instance.Managed) string            { return m.Name() + "-" + m.ID() }

func extraName(m instance.Managed, disk, format string) string {
	return volumePrefix(m) + "-" + disk + "." + format
}

// appPrefix starts the name of a disk that belongs to an app: it goes from one of
// its VMs to the next. No instance may have such a name.
const appPrefix = "virtualfleet_app-"

// extraDisk returns the name of the extra disk of an instance that a path holds, or "".
func extraDisk(id, path string) string {
	name := path[strings.LastIndexByte(path, '/')+1:]
	if strings.HasPrefix(name, appPrefix) {
		id = ownerOf(name)
	}
	_, rest, found := strings.Cut(name, id+"-")
	if id == "" || !found || rest == "seed.iso" {
		return ""
	}
	return diskEnding.ReplaceAllString(rest, "")
}

// generations end the name of a disk that came back from a backup, since the one that
// it replaces is still there for a while, then of one that a snapshot began, then of
// one that libvirt made to go back to a snapshot. Its format comes last, unless libvirt
// put the time there.
const generations = `(?:\.r[0-9a-f]{8})?(?:\.s[0-9a-f]{8})?\.(?:qcow2|raw|iso|[0-9]{10,})`

// isOwned recognizes the volumes that VirtualFleet made for an instance.
// The name of the instance may have changed since.
func isOwned(id, volume string) bool {
	_, rest, found := strings.Cut(volume, "-"+id)
	return found && rest != "" && (rest[0] == '.' || rest[0] == '-')
}

var ownedName = regexp.MustCompile(`^.+-([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})(?:-[a-z0-9-]+)?` + generations + `$`)

// ownerOf returns the ID of the instance that a volume was made for, if any.
// Other programs may name theirs alike: only the state knows its own IDs.
func ownerOf(volume string) string {
	if found := ownedName.FindStringSubmatch(volume); found != nil {
		return found[1]
	}
	return ""
}

func isSeed(m instance.Managed, volume string) bool {
	return strings.HasSuffix(volume, "-"+m.ID()+"-seed.iso")
}

// ownedVolumes looks for the volumes of an instance in every pool.
func ownedVolumes(l *golibvirt.Libvirt, id string) ([]golibvirt.StorageVol, error) {
	pools, _, err := l.ConnectListAllStoragePools(1, golibvirt.ConnectListStoragePoolsActive)
	if err != nil {
		return nil, fmt.Errorf("list storage pools: %w", err)
	}
	var out []golibvirt.StorageVol
	for _, pool := range pools {
		volumes, _, err := l.StoragePoolListAllVolumes(pool, 1, 0)
		if err != nil {
			return nil, fmt.Errorf("list volumes of pool %s: %w", pool.Name, err)
		}
		for _, v := range volumes {
			if isOwned(id, v.Name) {
				out = append(out, v)
			}
		}
	}
	return out, nil
}

// lookupVolume returns nil when the pool has no such volume.
func lookupVolume(l *golibvirt.Libvirt, pool golibvirt.StoragePool, name string) (*golibvirt.StorageVol, error) {
	volume, err := l.StorageVolLookupByName(pool, name)
	if hasCode(err, golibvirt.ErrNoStorageVol) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("look up volume %s: %w", name, err)
	}
	return &volume, nil
}

func deleteVolume(l *golibvirt.Libvirt, v golibvirt.StorageVol) error {
	if err := l.StorageVolDelete(v, 0); err != nil && !hasCode(err, golibvirt.ErrNoStorageVol) {
		return fmt.Errorf("delete volume %s: %w", v.Name, err)
	}
	return nil
}

// place says where QEMU finds a volume, and in which format it is.
func place(l *golibvirt.Libvirt, volume golibvirt.StorageVol) (placed, error) {
	path, err := l.StorageVolGetPath(volume)
	if err != nil {
		return placed{}, fmt.Errorf("read volume: %w", err)
	}
	kind, _, _, err := l.StorageVolGetInfo(volume)
	if err != nil {
		return placed{}, fmt.Errorf("read volume: %w", err)
	}
	parsed, err := describeVolume(l, volume)
	if err != nil {
		return placed{}, err
	}
	out := placed{path: path, format: "raw", block: golibvirt.StorageVolType(kind) == golibvirt.StorageVolBlock}
	if t := parsed.Target; t != nil && t.Format != nil && t.Format.Type != "" && t.Format.Type != "iso" && !out.block {
		out.format = t.Format.Type
	}
	return out, nil
}

func describeVolume(l *golibvirt.Libvirt, volume golibvirt.StorageVol) (libvirtxml.StorageVolume, error) {
	var parsed libvirtxml.StorageVolume
	text, err := l.StorageVolGetXMLDesc(volume, 0)
	if err != nil {
		return parsed, fmt.Errorf("read volume %s: %w", volume.Name, err)
	}
	if err := parsed.Unmarshal(text); err != nil {
		return parsed, fmt.Errorf("parse volume %s: %w", volume.Name, err)
	}
	return parsed, nil
}

func volumeXML(name, format string, capacity uint64, backing string) (string, error) {
	volume := libvirtxml.StorageVolume{
		Name:     name,
		Capacity: &libvirtxml.StorageVolumeSize{Unit: "bytes", Value: capacity},
		Target:   &libvirtxml.StorageVolumeTarget{Format: &libvirtxml.StorageVolumeTargetFormat{Type: format}},
	}
	if format == "qcow2" {
		volume.Allocation = &libvirtxml.StorageVolumeSize{Unit: "bytes"} // thin
		volume.Target.Compat = "1.1"
	}
	if backing != "" {
		volume.BackingStore = &libvirtxml.StorageVolumeBackingStore{
			Path: backing, Format: &libvirtxml.StorageVolumeTargetFormat{Type: "qcow2"},
		}
	}
	return volume.Marshal()
}

// poolShelf keeps the images in the storage pool of VirtualFleet.
type poolShelf struct {
	conn    *Conn
	writing nameLocks // the volumes that an import is filling
}

func (p *poolShelf) find(ctx context.Context, name string) (*golibvirt.StorageVol, error) {
	return call(ctx, p.conn, func(l *golibvirt.Libvirt) (*golibvirt.StorageVol, error) {
		pool, err := ensurePool(l)
		if err != nil {
			return nil, err
		}
		return lookupVolume(l, pool, name)
	})
}

func (p *poolShelf) newest(ctx context.Context, name, format string) (*golibvirt.StorageVol, error) {
	return call(ctx, p.conn, func(l *golibvirt.Libvirt) (*golibvirt.StorageVol, error) {
		pool, err := ensurePool(l)
		if err != nil {
			return nil, err
		}
		volumes, _, err := l.StoragePoolListAllVolumes(pool, 1, 0)
		if err != nil {
			return nil, fmt.Errorf("list volumes: %w", err)
		}
		var newest *golibvirt.StorageVol
		date := ""
		for _, v := range volumes {
			if !strings.HasPrefix(v.Name, name+"-") || !strings.HasSuffix(v.Name, "."+format) ||
				len(v.Name) != len(name+"-."+format)+checksumChars {
				continue
			}
			text, err := l.StorageVolGetXMLDesc(v, 0)
			if err != nil {
				continue // deleted since the listing
			}
			var parsed libvirtxml.StorageVolume
			if parsed.Unmarshal(text) != nil || parsed.Target == nil || parsed.Target.Timestamps == nil {
				continue
			}
			if newest == nil || seconds(parsed.Target.Timestamps.Mtime) > seconds(date) {
				newest, date = &v, parsed.Target.Timestamps.Mtime
			}
		}
		return newest, nil
	})
}

// add goes through a temporary volume: a name without the prefix always holds a
// complete image, even after a crash.
func (p *poolShelf) add(ctx context.Context, file, name, format string) (golibvirt.StorageVol, error) {
	return call(ctx, p.conn, func(l *golibvirt.Libvirt) (golibvirt.StorageVol, error) {
		return p.importImage(ctx, l, file, name, format)
	})
}

func (p *poolShelf) importImage(ctx context.Context, l *golibvirt.Libvirt, file, name, format string) (golibvirt.StorageVol, error) {
	var none golibvirt.StorageVol
	pool, err := ensurePool(l)
	if err != nil {
		return none, err
	}
	if err := p.dropPartials(l, pool); err != nil {
		return none, err
	}
	in, err := os.Open(file) //nolint:gosec // we have just written it
	if err != nil {
		return none, err
	}
	defer func() { _ = in.Close() }()
	info, err := in.Stat()
	if err != nil {
		return none, err
	}
	capacity := uint64(info.Size()) //nolint:gosec // never negative
	if format == "qcow2" {
		if capacity, err = virtualSize(in); err != nil {
			return none, err
		}
	}
	if _, err := in.Seek(0, io.SeekStart); err != nil {
		return none, err
	}

	temporary := partialPrefix + rand.Text() + "." + format
	unlock, _ := p.writing.try(temporary) // nobody else has this name
	defer unlock()
	partial, err := createVolume(l, pool, temporary, volumeFormat(format), capacity, "")
	if err != nil {
		return none, err
	}
	defer func() { _ = l.StorageVolDelete(partial, 0) }()
	if err := upload(ctx, l, partial, in, info.Size()); err != nil {
		return none, err
	}
	text, err := volumeXML(name, volumeFormat(format), capacity, "")
	if err != nil {
		return none, err
	}
	volume, err := l.StorageVolCreateXMLFrom(pool, text, partial, 0)
	if err != nil {
		return none, fmt.Errorf("import image: %w", err)
	}
	return volume, nil
}

// volumeFormat gives the format of a volume from the end of its name.
func volumeFormat(extension string) string {
	if extension == "iso" {
		return "raw"
	}
	return extension
}

// dropPartials removes what a crash left behind, but not what is being imported.
func (p *poolShelf) dropPartials(l *golibvirt.Libvirt, pool golibvirt.StoragePool) error {
	volumes, _, err := l.StoragePoolListAllVolumes(pool, 1, 0)
	if err != nil {
		return fmt.Errorf("list volumes: %w", err)
	}
	for _, v := range volumes {
		if !strings.HasPrefix(v.Name, partialPrefix) {
			continue
		}
		unlock, free := p.writing.try(v.Name)
		if !free {
			continue
		}
		err := deleteVolume(l, v)
		unlock()
		if err != nil {
			return err
		}
	}
	return nil
}

func createVolume(l *golibvirt.Libvirt, pool golibvirt.StoragePool, name, format string, capacity uint64, backing string) (golibvirt.StorageVol, error) {
	text, err := volumeXML(name, format, capacity, backing)
	if err != nil {
		return golibvirt.StorageVol{}, err
	}
	volume, err := l.StorageVolCreateXML(pool, text, 0)
	if err != nil {
		return volume, fmt.Errorf("create volume %s: %w", name, err)
	}
	return volume, nil
}

func upload(ctx context.Context, l *golibvirt.Libvirt, volume golibvirt.StorageVol, r io.Reader, size int64) error {
	if err := l.StorageVolUpload(volume, reader{ctx, r}, 0, uint64(size), 0); err != nil { //nolint:gosec // never negative
		return fmt.Errorf("write volume %s: %w", volume.Name, err)
	}
	return nil
}

// reader stops an upload when nobody waits for it anymore.
type reader struct {
	ctx context.Context //nolint:containedctx // an io.Reader has no other way
	r   io.Reader
}

func (r reader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

// createDisks makes the disks and the first-boot configuration of a VM. base is
// what the disk starts from, if it is an image.
func createDisks(ctx context.Context, l *golibvirt.Libvirt, m instance.Managed, spec instance.Spec, base, iso *golibvirt.StorageVol) (layout, error) {
	var out layout
	var err error
	if spec.Source == instance.SourceDisk {
		volume, err := volumeAt(l, spec.Image)
		if err != nil {
			return out, err
		}
		if out.main, err = place(l, volume); err != nil {
			return out, err
		}
	} else if out.main, err = createMain(l, m, spec, base); err != nil {
		return out, err
	}
	if out.extra, err = createExtras(l, m, spec); err != nil {
		return out, err
	}
	if iso != nil {
		at, err := place(l, *iso)
		if err != nil {
			return out, err
		}
		at.format, out.iso = "raw", &at
	}
	if base != nil {
		out.seed, err = writeSeed(ctx, l, m, spec, false)
	}
	return out, err
}

// createMain makes the disk of a system. One that a crash left behind has never
// been used: it is made again.
func createMain(l *golibvirt.Libvirt, m instance.Managed, spec instance.Spec, base *golibvirt.StorageVol) (placed, error) {
	pool, err := poolOf(l, spec.Pool)
	if err != nil {
		return placed{}, err
	}
	files, err := holdsFiles(l, pool)
	if err != nil {
		return placed{}, err
	}
	format := "qcow2"
	if spec.DiskFormat == "raw" || !files {
		format = "raw"
	}
	size := uint64(spec.Disk) //nolint:gosec // checked by the core
	if base != nil {
		_, baseSize, _, err := l.StorageVolGetInfo(*base)
		if err != nil {
			return placed{}, fmt.Errorf("read image: %w", err)
		}
		if size < baseSize {
			return placed{}, instance.Errorf(instance.CodeInvalid, "image %s needs a disk of at least %d MiB", spec.Image, baseSize>>20)
		}
	}
	name := diskName(m, format)
	if old, err := lookupVolume(l, pool, name); err != nil {
		return placed{}, err
	} else if old != nil {
		if err := deleteVolume(l, *old); err != nil {
			return placed{}, err
		}
	}
	if base != nil && format == "raw" {
		volume, err := copyVolume(l, pool, *base, name, format, size, "")
		if err != nil {
			return placed{}, err
		}
		return place(l, volume)
	}
	backing := ""
	if base != nil {
		if backing, err = l.StorageVolGetPath(*base); err != nil {
			return placed{}, fmt.Errorf("read image: %w", err)
		}
	}
	volume, err := createVolume(l, pool, name, format, size, backing)
	if err != nil {
		return placed{}, err
	}
	return place(l, volume)
}

// copyVolume makes a full copy, and then gives it its size.
func copyVolume(l *golibvirt.Libvirt, pool golibvirt.StoragePool, from golibvirt.StorageVol, name, format string, size uint64, backing string) (golibvirt.StorageVol, error) {
	text, err := volumeXML(name, format, size, backing)
	if err != nil {
		return golibvirt.StorageVol{}, err
	}
	volume, err := l.StorageVolCreateXMLFrom(pool, text, from, 0)
	if err != nil {
		return volume, fmt.Errorf("copy volume %s: %w", from.Name, err)
	}
	return volume, grow(l, volume, size)
}

// grow makes a volume larger. It never shrinks one.
func grow(l *golibvirt.Libvirt, volume golibvirt.StorageVol, size uint64) error {
	_, capacity, _, err := l.StorageVolGetInfo(volume)
	if err != nil {
		return fmt.Errorf("read volume: %w", err)
	}
	if capacity >= size {
		return nil
	}
	if err := l.StorageVolResize(volume, size, 0); err != nil {
		return fmt.Errorf("resize volume %s: %w", volume.Name, err)
	}
	return nil
}

// createExtras makes the other disks that do not exist yet. One that was
// detached before comes back with what it holds.
func createExtras(l *golibvirt.Libvirt, m instance.Managed, spec instance.Spec) (map[string]placed, error) {
	out := map[string]placed{}
	if len(spec.Disks) == 0 {
		return out, nil
	}
	owned, err := ownedVolumes(l, m.ID())
	if err != nil {
		return nil, err
	}
	kept, err := keptBySnapshots(l, m)
	if err != nil {
		return nil, err
	}
	for _, disk := range spec.Disks {
		pool, err := poolOf(l, disk.Pool)
		if err != nil {
			return nil, err
		}
		files, err := holdsFiles(l, pool)
		if err != nil {
			return nil, err
		}
		format := "qcow2"
		if spec.DiskFormat == "raw" || !files {
			format = "raw"
		}
		name := extraName(m, disk.Name, format)
		var volume *golibvirt.StorageVol
		if disk.Owner != "" {
			name = appPrefix + disk.Owner + "-" + disk.Name + "." + format
			if volume, err = lookupVolume(l, pool, name); err != nil {
				return nil, err
			}
			if volume != nil {
				if err := grow(l, *volume, uint64(disk.Size)); err != nil { //nolint:gosec // checked by the core
					return nil, err
				}
			}
		}
		for _, v := range owned { // perhaps made when the VM had another name
			if v.Pool == pool.Name && extraDisk(m.ID(), v.Name) == disk.Name {
				if slices.Contains(kept, v.Key) {
					return nil, instance.Errorf(instance.CodeInvalid,
						"a snapshot of %q keeps an earlier disk named %s: give this one another name, or delete the snapshot first", m.Name(), disk.Name)
				}
				volume = &v
			}
		}
		if volume == nil {
			created, err := createVolume(l, pool, name, format, uint64(disk.Size), "") //nolint:gosec // checked by the core
			if err != nil {
				return nil, err
			}
			volume = &created
		}
		if out[disk.Name], err = place(l, *volume); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// writeSeed makes the volume that cloud-init reads, and returns its path.
func writeSeed(ctx context.Context, l *golibvirt.Libvirt, m instance.Managed, spec instance.Spec, copied bool) (string, error) {
	pool, err := ensurePool(l)
	if err != nil {
		return "", err
	}
	content, err := seedISO(m, spec, copied, func(network string) bool {
		n, err := readNetwork(l, network)
		return err == nil && slices.ContainsFunc(n.IPs, func(ip libvirtxml.NetworkIP) bool { return ip.Family == "ipv6" && ip.DHCP != nil })
	})
	if err != nil {
		return "", err
	}
	old, err := lookupVolume(l, pool, seedName(m))
	if err != nil {
		return "", err
	}
	if old != nil { // perhaps half written
		if err := deleteVolume(l, *old); err != nil {
			return "", err
		}
	}
	volume, err := createVolume(l, pool, seedName(m), "raw", uint64(len(content)), "")
	if err != nil {
		return "", err
	}
	if err := upload(ctx, l, volume, bytes.NewReader(content), int64(len(content))); err != nil {
		return "", err
	}
	path, err := l.StorageVolGetPath(volume)
	if err != nil {
		return "", fmt.Errorf("read volume: %w", err)
	}
	return path, nil
}

// volumeAt finds a volume named as POOL/NAME.
func volumeAt(l *golibvirt.Libvirt, name string) (golibvirt.StorageVol, error) {
	poolName, volumeName, found := strings.Cut(name, "/")
	if !found || volumeName == "" {
		return golibvirt.StorageVol{}, instance.Errorf(instance.CodeInvalid, "invalid volume %q: expected POOL/NAME", name)
	}
	pool, err := poolOf(l, poolName)
	if err != nil {
		return golibvirt.StorageVol{}, err
	}
	volume, err := lookupVolume(l, pool, volumeName)
	if err == nil && volume == nil {
		err = instance.Errorf(instance.CodeInvalid, "the storage pool %q has no volume named %q", poolName, volumeName)
	}
	return deref(volume), err
}

// Owned implements driver.Driver. The seed is not listed: it holds nothing that
// was not in the request.
func (d *Driver) Owned(ctx context.Context, m instance.Managed) ([]string, error) {
	if err := m.Check(); err != nil {
		return nil, err
	}
	volumes, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) ([]golibvirt.StorageVol, error) { return ownedVolumes(l, m.ID()) })
	var names []string
	for _, v := range volumes {
		if !isSeed(m, v.Name) {
			names = append(names, v.Name)
		}
	}
	return slices.Clip(names), translate(err)
}
