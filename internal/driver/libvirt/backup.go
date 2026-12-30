package libvirt

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	golibvirt "github.com/digitalocean/go-libvirt"
	"libvirt.org/go/libvirtxml"

	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	// scratchPrefix starts the names of the copies that only live during a backup.
	// They belong to no instance: nothing may take one for a disk.
	scratchPrefix = "virtualfleet_backup-"

	jobPoll     = time.Second
	undoTimeout = 2 * time.Minute // to put back what a backup or a restore changed
)

var _ driver.Saver = (*Driver)(nil)

func scratchName(id, target string) string { return scratchPrefix + id + "-" + target + ".qcow2" }

// savedDisk is a disk that goes in a backup.
type savedDisk struct {
	name     string // in the backup
	target   string // vda
	volume   golibvirt.StorageVol
	at       placed
	capacity uint64
	scratch  golibvirt.StorageVol
}

// after gives the time to put things back, even when nobody waits any more.
func after(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), undoTimeout)
}

// Save implements driver.Saver. The VM goes on: QEMU copies its disks as they were
// at one moment.
func (d *Driver) Save(ctx context.Context, m instance.Managed, s driver.Saving) (out driver.Saved, err error) {
	if s.Again {
		if err := d.endSave(ctx, m, s.ID, true); err != nil {
			return out, err
		}
	}
	if s.Put == nil {
		return out, nil
	}
	defer func() {
		ctx, cancel := after(ctx)
		defer cancel()
		if failed := d.endSave(ctx, m, s.ID, false); failed != nil {
			err = errors.Join(err, fmt.Errorf("clean up after the backup: %w", failed))
		}
	}()
	var disks []savedDisk
	err = d.write(ctx, m, func(l *golibvirt.Libvirt, ref golibvirt.Domain) error {
		domain, err := describe(l, ref)
		if err != nil {
			return err
		}
		if disks, out.Warnings, err = savedDisks(ctx, l, m, domain.XML); err != nil {
			return err
		}
		if err := prepareScratch(l, s.ID, disks, domain.State != golibvirt.DomainShutoff); err != nil {
			return err
		}
		if domain.State == golibvirt.DomainShutoff {
			out.Consistency = backup.Clean
			return nil
		}
		out.Consistency, err = beginBackup(l, ref, domain, disks)
		return err
	})
	if err != nil {
		return out, err
	}
	if out.Consistency != backup.Clean {
		if err := d.awaitBackup(ctx, m); err != nil {
			return out, err
		}
	}
	for _, disk := range disks {
		if err := d.saveDisk(ctx, disk, s); err != nil {
			return out, fmt.Errorf("copy the disk %s: %w", disk.target, err)
		}
	}
	return out, nil
}

// savedDisks lists what the VM writes to.
func savedDisks(ctx context.Context, l *golibvirt.Libvirt, m instance.Managed, domain *libvirtxml.Domain) (out []savedDisk, warnings []string, err error) {
	if domain.Devices == nil {
		return nil, nil, nil
	}
	main := mainDisk(domain)
	for i := range domain.Devices.Disks {
		disk := &domain.Devices.Disks[i]
		path := diskSource(*disk)
		if path == "" || disk.Target == nil || disk.ReadOnly != nil || disk.Device == "cdrom" || disk.Device == "floppy" {
			continue
		}
		volume, err := volumeOf(ctx, l, *disk)
		if hasCode(err, golibvirt.ErrNoStorageVol) || hasCode(err, golibvirt.ErrNoStoragePool) {
			if disk == main {
				return nil, nil, instance.Errorf(instance.CodeInvalid, "the disk %s is in no storage pool: VirtualFleet cannot copy it", path)
			}
			warnings = append(warnings, fmt.Sprintf("the disk %s is in no storage pool, and is not in the backup", path))
			continue
		}
		if err != nil {
			return nil, nil, fmt.Errorf("look up %s: %w", path, err)
		}
		one := savedDisk{target: disk.Target.Dev, volume: volume}
		if disk != main {
			if one.name = extraDisk(m.ID(), path); one.name == "" {
				one.name = disk.Target.Dev
			}
		}
		if one.at, err = place(l, volume); err != nil {
			return nil, nil, err
		}
		if _, one.capacity, _, err = l.StorageVolGetInfo(volume); err != nil {
			return nil, nil, fmt.Errorf("read volume: %w", err)
		}
		out = append(out, one)
	}
	if len(domain.Devices.TPMs) > 0 {
		warnings = append(warnings, "the secrets of the TPM are not in the backup: a disk that they lock, as BitLocker does, only opens with its recovery key on another VM")
	}
	return out, warnings, nil
}

func volumeOf(ctx context.Context, l *golibvirt.Libvirt, disk libvirtxml.DomainDisk) (golibvirt.StorageVol, error) {
	if disk.Source != nil && disk.Source.Volume != nil {
		pool, err := l.StoragePoolLookupByName(disk.Source.Volume.Pool)
		if err != nil {
			return golibvirt.StorageVol{}, err
		}
		return l.StorageVolLookupByName(pool, disk.Source.Volume.Volume)
	}
	return findVolume(ctx, l, diskSource(disk))
}

// filePool gives a pool that can hold a qcow2 file, next to a volume if possible.
func filePool(l *golibvirt.Libvirt, beside golibvirt.StorageVol) (golibvirt.StoragePool, error) {
	pool, err := l.StoragePoolLookupByVolume(beside)
	if err != nil {
		return pool, fmt.Errorf("find the pool of %s: %w", beside.Name, err)
	}
	if files, err := holdsFiles(l, pool); err != nil || files {
		return pool, err
	}
	return ensurePool(l)
}

// checkFree refuses to fill the pool where the VMs of the node write.
func checkFree(l *golibvirt.Libvirt, needs map[string]uint64) error {
	for name, needed := range needs {
		pool, err := poolOf(l, name)
		if err != nil {
			return err
		}
		_ = l.StoragePoolRefresh(pool, 0)
		_, _, _, free, err := l.StoragePoolGetInfo(pool)
		if err != nil {
			return fmt.Errorf("read storage pool: %w", err)
		}
		const spare = 1 << 30
		if free < needed+spare {
			return instance.Errorf(instance.CodeNoSpace, "the storage pool %q has %d MiB left, and this needs up to %d MiB", name, free>>20, (needed+spare)>>20)
		}
	}
	return nil
}

// usedBy is the room that a volume takes, with what it is based on.
func usedBy(l *golibvirt.Libvirt, volume golibvirt.StorageVol) (uint64, error) {
	var total uint64
	for hops := 0; hops < 20; hops++ {
		_, _, allocation, err := l.StorageVolGetInfo(volume)
		if err != nil {
			return 0, fmt.Errorf("read volume: %w", err)
		}
		total += allocation
		parsed, err := describeVolume(l, volume)
		if err != nil {
			return 0, err
		}
		if parsed.BackingStore == nil || parsed.BackingStore.Path == "" {
			break
		}
		if volume, err = l.StorageVolLookupByPath(parsed.BackingStore.Path); err != nil {
			return total, nil //nolint:nilerr // in no pool: this is only an estimate
		}
	}
	return total, nil
}

// prepareScratch makes the files that receive the copies. Those of a VM that is off
// are made at once.
func prepareScratch(l *golibvirt.Libvirt, id string, disks []savedDisk, running bool) error {
	pools, needs := make([]golibvirt.StoragePool, len(disks)), map[string]uint64{}
	for i, disk := range disks {
		var err error
		if pools[i], err = filePool(l, disk.volume); err != nil {
			return err
		}
		used, err := usedBy(l, disk.volume)
		if err != nil {
			return err
		}
		needs[pools[i].Name] += min(used, disk.capacity)
	}
	if err := checkFree(l, needs); err != nil {
		return err
	}
	for i := range disks {
		var err error
		disk := &disks[i]
		name := scratchName(id, disk.target)
		if running {
			disk.scratch, err = createVolume(l, pools[i], name, "qcow2", disk.capacity, "")
		} else {
			disk.scratch, err = copyVolume(l, pools[i], disk.volume, name, "qcow2", disk.capacity, "")
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// beginBackup starts the copy of a VM that runs. Its guest agent, if there is one,
// makes the guest write everything first, and hold its breath for that moment.
func beginBackup(l *golibvirt.Libvirt, ref golibvirt.Domain, domain Domain, disks []savedDisk) (backup.Consistency, error) {
	request := libvirtxml.DomainBackup{Push: &libvirtxml.DomainBackupPush{Disks: &libvirtxml.DomainBackupPushDisks{}}}
	for _, disk := range disks {
		at, err := place(l, disk.scratch)
		if err != nil {
			return "", err
		}
		request.Push.Disks.Disks = append(request.Push.Disks.Disks, libvirtxml.DomainBackupPushDisk{
			Name: disk.target, Backup: yes, Driver: &libvirtxml.DomainBackupDiskDriver{Type: "qcow2"}, Target: at.source(),
		})
	}
	text, err := request.Marshal()
	if err != nil {
		return "", err
	}
	quality := backup.Crash
	if domain.State == golibvirt.DomainRunning && agentOf(domain) == instance.AgentReady {
		if _, err := l.DomainFsfreeze(ref, nil, 0); err == nil {
			quality = backup.Frozen
		}
		// Even after an error: some of its file systems may be frozen.
		defer func() { _, _ = l.DomainFsthaw(ref, nil, 0) }()
	}
	if err := l.DomainBackupBegin(ref, text, nil, golibvirt.DomainBackupBeginReuseExternal); err != nil {
		return "", fmt.Errorf("begin the copy of the disks: %w", err)
	}
	return quality, nil
}

// awaitBackup waits for QEMU to copy everything.
func (d *Driver) awaitBackup(ctx context.Context, m instance.Managed) error {
	tick := time.NewTicker(jobPoll)
	defer tick.Stop()
	for {
		done := false
		err := d.write(ctx, m, func(l *golibvirt.Libvirt, ref golibvirt.Domain) error {
			kind, _, _, _, _, _, _, _, _, _, _, _, err := l.DomainGetJobInfo(ref) //nolint:dogsled // that is its form
			if err != nil {
				return fmt.Errorf("follow the copy: %w", err)
			}
			if golibvirt.DomainJobType(kind) != golibvirt.DomainJobNone {
				return nil
			}
			done = true
			kind, details, err := l.DomainGetJobStats(ref, golibvirt.DomainJobStatsCompleted)
			if err != nil {
				return fmt.Errorf("read the end of the copy: %w", err)
			}
			switch golibvirt.DomainJobType(kind) {
			case golibvirt.DomainJobCompleted:
				return nil
			case golibvirt.DomainJobNone: // the VM stopped
				return errors.New("the copy of the disks was interrupted: did the VM stop?")
			}
			reason := "the VM stopped, or someone ended it"
			for _, p := range details {
				if text, ok := p.Value.I.(string); ok && p.Field == golibvirt.DomainJobErrmsg {
					reason = text
				}
			}
			return fmt.Errorf("the copy of the disks failed: %s", reason)
		})
		if err != nil || done {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}

// endSave ends a copy that still runs, and deletes the scratch files of a backup.
// again says that it was interrupted: the guest may still hold its breath.
func (d *Driver) endSave(ctx context.Context, m instance.Managed, id string, again bool) error {
	_, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) (struct{}, error) {
		scratch, err := scratchOf(l, id)
		if err != nil || len(scratch) == 0 {
			return struct{}{}, err
		}
		ref, err := find(l, m)
		if err != nil {
			return struct{}{}, err
		}
		if ref != nil {
			if err := endJob(ctx, l, *ref, again); err != nil {
				return struct{}{}, err
			}
		}
		for _, v := range scratch {
			err = errors.Join(err, deleteVolume(l, v))
		}
		return struct{}{}, err
	})
	return translate(err)
}

func scratchOf(l *golibvirt.Libvirt, id string) ([]golibvirt.StorageVol, error) {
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
			if strings.HasPrefix(v.Name, scratchPrefix+id+"-") {
				out = append(out, v)
			}
		}
	}
	return out, nil
}

func endJob(ctx context.Context, l *golibvirt.Libvirt, ref golibvirt.Domain, again bool) error {
	current, _, err := l.DomainGetState(ref, 0)
	if err != nil || golibvirt.DomainState(current) == golibvirt.DomainShutoff {
		return err
	}
	if again {
		if domain, err := describe(l, ref); err == nil && agentOf(domain) == instance.AgentReady {
			_, _ = l.DomainFsthaw(ref, nil, 0) // it says so when nothing was frozen
		}
	}
	for aborted := false; ; {
		kind, details, err := l.DomainGetJobStats(ref, 0)
		if err != nil {
			return fmt.Errorf("read the copy: %w", err)
		}
		if golibvirt.DomainJobType(kind) == golibvirt.DomainJobNone || !isBackup(details) {
			return nil
		}
		if !aborted {
			if err := l.DomainAbortJob(ref); err != nil && !hasCode(err, golibvirt.ErrOperationInvalid) {
				return fmt.Errorf("end the copy: %w", err)
			}
			aborted = true
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(jobPoll):
		}
	}
}

func isBackup(details []golibvirt.TypedParam) bool {
	return slices.ContainsFunc(details, func(p golibvirt.TypedParam) bool {
		value, ok := p.Value.I.(int32)
		return ok && p.Field == "operation" && golibvirt.DomainJobOperation(value) == golibvirt.DomainJobOperationStrBackup
	})
}

func (d *Driver) saveDisk(ctx context.Context, disk savedDisk, s driver.Saving) error {
	size, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) (uint64, error) {
		if pool, err := l.StoragePoolLookupByVolume(disk.scratch); err == nil {
			_ = l.StoragePoolRefresh(pool, 0)
		}
		_, _, physical, err := l.StorageVolGetInfoFlags(disk.scratch, uint32(golibvirt.StorageVolGetPhysical))
		return physical, err
	})
	if err != nil {
		return translate(err)
	}
	part := backup.Part{Kind: backup.Disk, Name: disk.name, Capacity: int64(disk.capacity)} //nolint:gosec // far below 2^63
	return s.Put(part, func(to io.Writer) error {
		var got uint64
		err := transfer(ctx, d.conn, func(l *golibvirt.Libvirt, cut func()) error {
			out := &sink{to: to, cut: cut}
			err := l.StorageVolDownload(disk.scratch, out, 0, 0, 0)
			got = out.count
			if out.err != nil {
				return out.err
			}
			return err
		})
		if err == nil && got != size { // the library takes a lost stream for its end
			err = fmt.Errorf("libvirt gave %d bytes of %d", got, size)
		}
		return err
	})
}

// transfer runs fn on a connection of its own: the library stops reading every
// answer while the other side of a transfer is slow. It only returns once fn has
// ended. cut ends the connection.
func transfer(ctx context.Context, c *Conn, fn func(l *golibvirt.Libvirt, cut func()) error) error {
	own := &Conn{dials: c.dials, patience: c.patience}
	client, err := own.connect(ctx)
	if err != nil {
		return translate(err)
	}
	cut := func() { _ = own.raw.Close() }
	defer cut()
	defer context.AfterFunc(ctx, cut)()
	err = fn(client, cut)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return translate(err)
}

// sink never gives an error to the library, which would wait for itself: it cuts the
// connection instead.
type sink struct {
	to    io.Writer
	cut   func()
	count uint64
	err   error
}

func (s *sink) Write(p []byte) (int, error) {
	if s.err == nil {
		n, err := s.to.Write(p)
		s.count += uint64(n) //nolint:gosec // never negative
		if err != nil {
			s.err = err
			s.cut()
		}
	}
	return len(p), nil
}

// generationOf gives the end of the names of the disks that an operation brings back.
func generationOf(operation string) string { return ".r" + shortID(operation) }

// shortID is the part of an ID that nothing else shares: it begins with the time.
func shortID(id string) string {
	id = strings.ReplaceAll(id, "-", "")
	return id[max(0, len(id)-8):]
}

// brought is a disk that comes from a backup.
type brought struct {
	part   backup.Part
	pool   golibvirt.StoragePool
	name   string
	format string
}

// CheckLoad implements driver.Saver.
func (d *Driver) CheckLoad(ctx context.Context, m instance.Managed, l driver.Loading) error {
	_, err := d.planLoad(ctx, m, l)
	return err
}

// loadPlan is what Load found.
type loadPlan struct {
	disks   []brought
	exists  bool // the VM is defined
	done    bool // it already has the disks of this operation
	running bool
}

func (d *Driver) planLoad(ctx context.Context, m instance.Managed, l driver.Loading) (loadPlan, error) {
	plan, err := call(ctx, d.conn, func(c *golibvirt.Libvirt) (loadPlan, error) {
		var out loadPlan
		ref, err := find(c, m)
		if err != nil {
			return out, err
		}
		var domain *libvirtxml.Domain
		if ref != nil {
			out.exists = true
			state, _, err := c.DomainGetState(*ref, 0)
			if err != nil {
				return out, err
			}
			out.running = golibvirt.DomainState(state) != golibvirt.DomainShutoff
			if domain, err = persistent(c, *ref); err != nil {
				return out, err
			}
		}
		needs := map[string]uint64{}
		for _, p := range l.Parts {
			if p.Kind != backup.Disk {
				continue
			}
			disk, err := bring(ctx, c, m, l, p, domain)
			if err != nil {
				return out, err
			}
			needs[disk.pool.Name] += uint64(p.Size) //nolint:gosec // never negative
			out.disks = append(out.disks, disk)
			out.done = out.done || usesGeneration(domain, disk.name)
		}
		if !slices.ContainsFunc(out.disks, func(b brought) bool { return b.part.Name == "" }) {
			return out, instance.Errorf(instance.CodeInvalid, "this backup does not have the disk of the system")
		}
		if out.done || l.Fresh && out.exists {
			out.done = true
			return out, nil
		}
		return out, checkFree(c, needs)
	})
	return plan, translate(err)
}

func usesGeneration(domain *libvirtxml.Domain, name string) bool {
	if domain == nil || domain.Devices == nil {
		return false
	}
	return slices.ContainsFunc(domain.Devices.Disks, func(d libvirtxml.DomainDisk) bool {
		at := diskSource(d)
		return at[strings.LastIndexByte(at, '/')+1:] == name
	})
}

// bring says where a disk of a backup goes: in the pool of the one that it replaces.
func bring(ctx context.Context, c *golibvirt.Libvirt, m instance.Managed, l driver.Loading, p backup.Part, domain *libvirtxml.Domain) (brought, error) {
	out := brought{part: p}
	wanted := l.After.Pool
	if i := slices.IndexFunc(l.After.Disks, func(e *instance.Disk) bool { return e.Name == p.Name }); p.Name != "" && i >= 0 {
		if l.After.Disks[i].Owner != "" {
			return out, instance.Errorf(instance.CodeInvalid, "the disk %q belongs to an app, which moves it from one VM to the next: restore the backup beside, under another name", p.Name)
		}
		wanted = l.After.Disks[i].Pool
	}
	pool, err := golibvirt.StoragePool{}, error(nil)
	if disk := diskNamed(m, domain, p.Name); disk != nil {
		volume, err := volumeOf(ctx, c, *disk)
		if err == nil {
			pool, err = c.StoragePoolLookupByVolume(volume)
		}
		if err != nil {
			return out, fmt.Errorf("look up %s: %w", diskSource(*disk), err)
		}
	} else if pool, err = poolOf(c, wanted); err != nil {
		return out, err
	}
	files, err := holdsFiles(c, pool)
	if err != nil {
		return out, err
	}
	out.pool, out.format = pool, "qcow2"
	if l.After.DiskFormat == "raw" || !files {
		out.format = "raw"
	}
	out.name = volumePrefix(m)
	if p.Name != "" {
		out.name += "-" + p.Name
	}
	if !l.Fresh {
		out.name += generationOf(l.ID)
	}
	out.name += "." + out.format
	return out, nil
}

// diskNamed finds a disk of a VM by its name in the backups.
func diskNamed(m instance.Managed, domain *libvirtxml.Domain, name string) *libvirtxml.DomainDisk {
	if domain == nil {
		return nil
	}
	main := mainDisk(domain)
	if name == "" || domain.Devices == nil {
		return main
	}
	for i := range domain.Devices.Disks {
		disk := &domain.Devices.Disks[i]
		if disk == main || disk.ReadOnly != nil {
			continue
		}
		extra := extraDisk(m.ID(), diskSource(*disk))
		if extra == name || extra == "" && disk.Target != nil && disk.Target.Dev == name {
			return disk
		}
	}
	return nil
}

// Load implements driver.Saver. The disks of the backup come beside those of the VM,
// which are only deleted once it runs with the others: until then, nothing is lost.
func (d *Driver) Load(ctx context.Context, m instance.Managed, l driver.Loading) error {
	plan, err := d.planLoad(ctx, m, l)
	if err != nil {
		return err
	}
	if !plan.done {
		if plan.running {
			return instance.Errorf(instance.CodeRestart, "the VM %q runs: its disks cannot be replaced", m.Name())
		}
		if err := d.switchDisks(ctx, m, l, plan); err != nil {
			return err
		}
	} else if l.Running {
		if err := d.Start(ctx, m); err != nil {
			return err
		}
	}
	if l.Fresh {
		return nil
	}
	return d.dropReplaced(ctx, m, plan)
}

// switchDisks fills the new disks, gives them to the VM and starts it. If anything
// fails, the VM is what it was.
func (d *Driver) switchDisks(ctx context.Context, m instance.Managed, l driver.Loading, plan loadPlan) (err error) {
	var previous *libvirtxml.Domain
	defer func() {
		if err == nil || l.Fresh { // the instance goes away with its disks
			return
		}
		ctx, cancel := after(ctx)
		defer cancel()
		if failed := d.undoLoad(ctx, m, plan, previous); failed != nil {
			err = errors.Join(err, driver.ErrDamaged, failed)
		}
	}()
	disks := layout{extra: map[string]placed{}}
	for _, disk := range plan.disks {
		at, err := d.fetch(ctx, disk, l)
		if err != nil {
			return fmt.Errorf("bring back the disk %s: %w", disk.name, err)
		}
		if disk.part.Name == "" {
			disks.main = at
		} else {
			disks.extra[disk.part.Name] = at
		}
	}
	if !plan.exists {
		if err := d.defineLoaded(ctx, m, l, disks); err != nil {
			return err
		}
	} else if previous, err = d.redefine(ctx, m, l, disks); err != nil {
		return err
	}
	if !l.Running {
		return nil
	}
	return d.Start(ctx, m)
}

// redefine gives its new disks to a VM, and the settings of the backup.
func (d *Driver) redefine(ctx context.Context, m instance.Managed, l driver.Loading, disks layout) (previous *libvirtxml.Domain, err error) {
	changes := instance.Compare(instance.VM, l.Before, l.After)
	is := func(settings ...string) bool { return instance.Touches(changes, settings...) }
	err = d.write(ctx, m, func(c *golibvirt.Libvirt, ref golibvirt.Domain) error {
		before, err := persistent(c, ref)
		if err != nil {
			return err
		}
		next, err := persistent(c, ref)
		if err != nil {
			return err
		}
		replace := func(disk *libvirtxml.DomainDisk, at placed) {
			disk.Source, disk.BackingStore = at.source(), nil
			if disk.Driver == nil {
				disk.Driver = &libvirtxml.DomainDiskDriver{Name: "qemu"}
			}
			disk.Driver.Type = at.format
		}
		attached := false
		found := map[string]*libvirtxml.DomainDisk{} // all of them before any is replaced
		for name := range disks.extra {
			found[name] = diskNamed(m, next, name)
		}
		main := mainDisk(next)
		if main == nil {
			return instance.Errorf(instance.CodeInvalid, "the VM %q has no disk to replace", m.Name())
		}
		replace(main, disks.main)
		for name, at := range disks.extra {
			if found[name] == nil {
				attached = true
				continue
			}
			replace(found[name], at)
		}
		// Disks that the settings name, and that neither the VM nor the backup has.
		missing := l.After
		missing.Disks = slices.DeleteFunc(slices.Clone(l.After.Disks), func(e *instance.Disk) bool {
			_, there := disks.extra[e.Name]
			return there || diskNamed(m, next, e.Name) != nil
		})
		made, err := createExtras(c, m, missing)
		if err != nil {
			return err
		}
		for name, at := range made {
			disks.extra[name], attached = at, true
		}
		configure(next, m, l.After, disks, d.virtualization(), func(settings ...string) bool {
			return is(settings...) || attached && slices.Contains(settings, "disks")
		})
		if err := redefine(c, before, next); err != nil {
			return err
		}
		previous = before
		return nil
	})
	return previous, err
}

// defineLoaded makes a VM around the disks of a backup.
func (d *Driver) defineLoaded(ctx context.Context, m instance.Managed, l driver.Loading, disks layout) error {
	_, err := call(ctx, d.conn, func(c *golibvirt.Libvirt) (struct{}, error) {
		rest := l.After
		rest.Disks = slices.DeleteFunc(slices.Clone(rest.Disks), func(e *instance.Disk) bool { _, there := disks.extra[e.Name]; return there })
		made, err := createExtras(c, m, rest)
		if err != nil {
			return struct{}{}, err
		}
		for name, at := range made {
			disks.extra[name] = at
		}
		if l.After.Source == "" || l.After.Source == instance.SourceImage {
			// The guest of a copy must take its own name and keys.
			if disks.seed, err = writeSeed(ctx, c, m, l.After, l.Fresh); err != nil {
				return struct{}{}, err
			}
		}
		return struct{}{}, define(c, loadedDomain(m, l, disks, d.virtualization()))
	})
	return translate(err)
}

// loadedDomain describes a VM that is made of a backup.
func loadedDomain(m instance.Managed, l driver.Loading, disks layout, virtualization string) *libvirtxml.Domain {
	domain := newDomain(m, l.After, disks, virtualization)
	if l.Alone {
		domain.Devices.Interfaces = nil
	}
	return domain
}

// fetch writes a disk of a backup in its pool.
func (d *Driver) fetch(ctx context.Context, disk brought, l driver.Loading) (placed, error) {
	final := disk.name
	name := final
	if disk.format == "raw" { // the backup has a qcow2 image
		name = scratchName(l.ID, strings.TrimSuffix(final, ".raw"))
	}
	volume, err := call(ctx, d.conn, func(c *golibvirt.Libvirt) (golibvirt.StorageVol, error) {
		var none golibvirt.StorageVol
		pool := disk.pool
		if disk.format == "raw" {
			if files, err := holdsFiles(c, pool); err != nil {
				return none, err
			} else if !files {
				if pool, err = ensurePool(c); err != nil {
					return none, err
				}
			}
		}
		for _, old := range []struct {
			pool golibvirt.StoragePool
			name string
		}{{pool, name}, {disk.pool, final}} { // half written by an attempt that was interrupted
			if left, err := lookupVolume(c, old.pool, old.name); err != nil {
				return none, err
			} else if left != nil {
				if err := deleteVolume(c, *left); err != nil {
					return none, err
				}
			}
		}
		return createVolume(c, pool, name, "qcow2", uint64(disk.part.Capacity), "") //nolint:gosec // never negative
	})
	if err != nil {
		return placed{}, translate(err)
	}
	if disk.format == "raw" {
		defer func() {
			ctx, cancel := after(ctx)
			defer cancel()
			_, _ = call(ctx, d.conn, func(c *golibvirt.Libvirt) (struct{}, error) { return struct{}{}, deleteVolume(c, volume) })
		}()
	}
	in, err := l.Open(disk.part)
	if err != nil {
		return placed{}, err
	}
	defer func() { _ = in.Close() }()
	err = transfer(ctx, d.conn, func(c *golibvirt.Libvirt, _ func()) error {
		return upload(ctx, c, volume, in, disk.part.Size)
	})
	if err == nil { // only the end of the file says that all of it was right
		_, err = io.Copy(io.Discard, in)
	}
	if err != nil {
		return placed{}, err
	}
	at, err := call(ctx, d.conn, func(c *golibvirt.Libvirt) (placed, error) {
		if pool, err := c.StoragePoolLookupByVolume(volume); err == nil {
			_ = c.StoragePoolRefresh(pool, 0) // it now has another size
		}
		size := uint64(disk.part.Capacity) //nolint:gosec // never negative
		if disk.part.Name == "" {
			size = max(size, uint64(l.After.Disk)) //nolint:gosec // checked by the core
		}
		if disk.format == "raw" {
			made, err := copyVolume(c, disk.pool, volume, final, "raw", size, "")
			if err != nil {
				return placed{}, err
			}
			return place(c, made)
		}
		if err := grow(c, volume, size); err != nil {
			return placed{}, err
		}
		return place(c, volume)
	})
	return at, translate(err)
}

// undoLoad gives its disks back to a VM, and deletes the others.
func (d *Driver) undoLoad(ctx context.Context, m instance.Managed, plan loadPlan, previous *libvirtxml.Domain) error {
	_, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) (struct{}, error) {
		ref, err := find(l, m)
		if err != nil {
			return struct{}{}, err
		}
		if ref != nil && previous != nil {
			if err := destroy(l, *ref); err != nil {
				return struct{}{}, err
			}
			current, err := persistent(l, *ref)
			if err != nil {
				return struct{}{}, err
			}
			if err := redefine(l, current, previous); err != nil {
				return struct{}{}, err
			}
		}
		if ref != nil && previous == nil && !plan.exists {
			return struct{}{}, nil // it was made and could not start: it keeps what it has
		}
		for _, disk := range plan.disks {
			volume, err := lookupVolume(l, disk.pool, disk.name)
			if err != nil {
				return struct{}{}, err
			}
			if volume != nil {
				if err := deleteVolume(l, *volume); err != nil {
					return struct{}{}, err
				}
			}
		}
		return struct{}{}, nil
	})
	return translate(err)
}

// dropReplaced deletes the disks of an instance that have a newer version, which the
// VM uses. Nothing else is its own.
func (d *Driver) dropReplaced(ctx context.Context, m instance.Managed, plan loadPlan) error {
	old, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) ([]golibvirt.StorageVol, error) {
		volumes, err := ownedVolumes(l, m.ID())
		if err != nil {
			return nil, err
		}
		return slices.DeleteFunc(volumes, func(v golibvirt.StorageVol) bool { return !replacedBy(m, v.Name, plan.disks) }), nil
	})
	if err != nil {
		return translate(err)
	}
	for _, v := range old {
		// One that something still uses stays: it is in the list of the volumes.
		if err := d.dropFree(ctx, v.Pool, v.Name, rereadWait); err != nil && instance.CodeOf(err) != instance.CodeInvalid {
			return err
		}
	}
	return nil
}

func replacedBy(m instance.Managed, volume string, disks []brought) bool {
	if isSeed(m, volume) {
		return false
	}
	return slices.ContainsFunc(disks, func(b brought) bool { return b.name != volume && b.part.Name == extraDisk(m.ID(), volume) })
}
