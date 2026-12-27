package libvirt

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	golibvirt "github.com/digitalocean/go-libvirt"
	"libvirt.org/go/libvirtxml"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	// snapshotPrefix starts the names of the snapshots that VirtualFleet made.
	snapshotPrefix = "virtualfleet-"
	// snapshotVersion is the first libvirt that goes back to a snapshot kept in files of
	// its own, and deletes it.
	snapshotVersion = 10_000_000
	// mergeVersion is the first one that lets AppArmor open the files behind a disk for
	// writing. Before, it denied it for those that were there when the VM started.
	mergeVersion = 12_001_000
)

var _ driver.Snapshotter = (*Driver)(nil)

func snapshotName(id string) string { return snapshotPrefix + id }

// diskEnding is what the file name of a disk ends with.
var diskEnding = regexp.MustCompile(`(?:` + generations + `|\.img)$`)

// layerPath is where a VM writes once a snapshot has kept one of its disks.
func layerPath(disk, id string) string {
	name := path.Base(disk)
	return path.Join(path.Dir(disk), diskEnding.ReplaceAllString(name, "")+".s"+shortID(id)+".qcow2")
}

func findSnapshot(l *golibvirt.Libvirt, ref golibvirt.Domain, id string) (*golibvirt.DomainSnapshot, error) {
	found, err := l.DomainSnapshotLookupByName(ref, snapshotName(id), 0)
	if hasCode(err, golibvirt.ErrNoDomainSnapshot) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("look up a snapshot: %w", err)
	}
	return &found, nil
}

// kept is a disk that a snapshot keeps.
type kept struct{ target, path string }

// keptDisks lists the disks of a VM, and those that a snapshot leaves out.
func keptDisks(ctx context.Context, l *golibvirt.Libvirt, m instance.Managed, domain *libvirtxml.Domain) (disks []kept, others []string, err error) {
	if domain.Devices == nil {
		return nil, nil, instance.Errorf(instance.CodeInvalid, "the VM %q has no disk", m.Name())
	}
	for _, disk := range domain.Devices.Disks {
		if disk.Target == nil {
			continue
		}
		if isReadOnly(disk) || diskSource(disk) == "" {
			others = append(others, disk.Target.Dev)
			continue
		}
		if disk.Source.File == nil && disk.Source.Volume == nil {
			return nil, nil, instance.Errorf(instance.CodeInvalid, "the disk %s of %q is not a file: a snapshot cannot keep it", disk.Target.Dev, m.Name())
		}
		volume, err := volumeOf(ctx, l, disk)
		if err != nil {
			return nil, nil, err
		}
		at, err := place(l, volume)
		if err != nil {
			return nil, nil, err
		}
		if at.block {
			return nil, nil, instance.Errorf(instance.CodeInvalid, "the disk %s of %q is not a file: a snapshot cannot keep it", disk.Target.Dev, m.Name())
		}
		disks = append(disks, kept{disk.Target.Dev, at.path})
	}
	if len(disks) == 0 {
		return nil, nil, instance.Errorf(instance.CodeInvalid, "the VM %q has no disk", m.Name())
	}
	return disks, others, nil
}

// checkSnapshot returns the disks to keep.
func checkSnapshot(ctx context.Context, l *golibvirt.Libvirt, m instance.Managed, ref golibvirt.Domain) (disks []kept, others []string, err error) {
	version, err := l.ConnectGetLibVersion()
	if err != nil {
		return nil, nil, fmt.Errorf("read the version of libvirt: %w", err)
	}
	if version < snapshotVersion {
		return nil, nil, instance.Errorf(instance.CodeInvalid, "snapshots need libvirt 10 or later, and this node has %d.%d", version/1_000_000, version/1000%1000)
	}
	current, err := describe(l, ref)
	if err != nil {
		return nil, nil, err
	}
	domain, err := persistent(l, ref)
	if err != nil {
		return nil, nil, err
	}
	if disks, others, err = keptDisks(ctx, l, m, domain); err != nil || active(current) == nil {
		return disks, others, err
	}
	now, _, err := keptDisks(ctx, l, m, current.XML)
	if err != nil {
		return nil, nil, err
	}
	if !slices.Equal(now, disks) {
		return nil, nil, instance.Errorf(instance.CodeInvalid, "a change of the disks of %q waits for its next start: restart it first", m.Name())
	}
	return disks, others, nil
}

// CheckSnapshot implements driver.Snapshotter.
func (d *Driver) CheckSnapshot(ctx context.Context, m instance.Managed) error {
	return d.write(ctx, m, func(l *golibvirt.Libvirt, ref golibvirt.Domain) error {
		_, _, err := checkSnapshot(ctx, l, m, ref)
		return err
	})
}

// Snapshot implements driver.Snapshotter.
func (d *Driver) Snapshot(ctx context.Context, m instance.Managed, id string) error {
	return d.write(ctx, m, func(l *golibvirt.Libvirt, ref golibvirt.Domain) error {
		if done, err := findSnapshot(l, ref, id); err != nil || done != nil {
			return err
		}
		disks, others, err := checkSnapshot(ctx, l, m, ref)
		if err != nil {
			return err
		}
		current, err := describe(l, ref)
		if err != nil {
			return err
		}
		is := instance.Snapshotted{ID: id, Off: current.State == golibvirt.DomainShutoff}
		if current.State == golibvirt.DomainRunning && agentOf(current) == instance.AgentReady {
			if _, err := l.DomainFsfreeze(ref, nil, 0); err == nil {
				is.Frozen = true
			}
			// Even after an error: some of its file systems may be frozen.
			defer func() { _, _ = l.DomainFsthaw(ref, nil, 0) }()
		}
		text, err := describeSnapshot(is, disks, others)
		if err != nil {
			return err
		}
		const flags = golibvirt.DomainSnapshotCreateDiskOnly | golibvirt.DomainSnapshotCreateAtomic
		if _, err := l.DomainSnapshotCreateXML(ref, text, uint32(flags)); err != nil {
			return fmt.Errorf("make the snapshot: %w", err)
		}
		refreshPools(l)
		return nil
	})
}

func describeSnapshot(is instance.Snapshotted, disks []kept, others []string) (string, error) {
	about, err := json.Marshal(is)
	if err != nil {
		return "", err
	}
	out := libvirtxml.DomainSnapshot{
		Name: snapshotName(is.ID), Description: string(about),
		Memory: &libvirtxml.DomainSnapshotMemory{Snapshot: "no"}, Disks: &libvirtxml.DomainSnapshotDisks{},
	}
	for _, disk := range disks {
		out.Disks.Disks = append(out.Disks.Disks, libvirtxml.DomainSnapshotDisk{
			Name: disk.target, Snapshot: "external", Driver: &libvirtxml.DomainDiskDriver{Type: "qcow2"},
			Source: &libvirtxml.DomainDiskSource{File: &libvirtxml.DomainDiskSourceFile{File: layerPath(disk.path, is.ID)}},
		})
	}
	for _, target := range others {
		out.Disks.Disks = append(out.Disks.Disks, libvirtxml.DomainSnapshotDisk{Name: target, Snapshot: "no"})
	}
	return out.Marshal()
}

// snapshotDisks lists the files that the snapshots of a VM need, whoever made them.
func snapshotDisks(l *golibvirt.Libvirt, ref golibvirt.Domain) ([]string, error) {
	list, _, err := l.DomainListAllSnapshots(ref, 1, 0)
	if err != nil {
		return nil, fmt.Errorf("list the snapshots of %s: %w", ref.Name, err)
	}
	var out []string
	for _, s := range list {
		text, err := l.DomainSnapshotGetXMLDesc(s, 0)
		if hasCode(err, golibvirt.ErrNoDomainSnapshot) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read a snapshot of %s: %w", ref.Name, err)
		}
		var parsed libvirtxml.DomainSnapshot
		if err := parsed.Unmarshal(text); err != nil {
			return nil, fmt.Errorf("read a snapshot of %s: %w", ref.Name, err)
		}
		if parsed.Disks != nil {
			for _, disk := range parsed.Disks.Disks {
				out = append(out, diskSource(libvirtxml.DomainDisk{Source: disk.Source}))
			}
		}
		devices := []*libvirtxml.DomainDeviceList{}
		if parsed.Domain != nil {
			devices = append(devices, parsed.Domain.Devices)
		}
		if parsed.InactiveDomain != nil {
			devices = append(devices, parsed.InactiveDomain.Devices)
		}
		for _, d := range devices {
			if d == nil {
				continue
			}
			for _, disk := range d.Disks {
				out = append(out, diskSource(disk))
			}
		}
	}
	return slices.DeleteFunc(out, func(path string) bool { return path == "" }), nil
}

// Snapshots implements driver.Snapshotter.
func (d *Driver) Snapshots(ctx context.Context, m instance.Managed) ([]instance.Snapshotted, error) {
	var out []instance.Snapshotted
	err := d.write(ctx, m, func(l *golibvirt.Libvirt, ref golibvirt.Domain) error {
		list, _, err := l.DomainListAllSnapshots(ref, 1, 0)
		if err != nil {
			return fmt.Errorf("list the snapshots: %w", err)
		}
		current := ""
		if len(list) > 0 {
			switch now, err := l.DomainSnapshotCurrent(ref, 0); {
			case err == nil:
				current = now.Name
			case !hasCode(err, golibvirt.ErrNoDomainSnapshot):
				return fmt.Errorf("read the current snapshot: %w", err)
			}
		}
		for _, s := range list {
			id, ours := strings.CutPrefix(s.Name, snapshotPrefix)
			if !ours {
				continue
			}
			text, err := l.DomainSnapshotGetXMLDesc(s, 0)
			if err != nil {
				return fmt.Errorf("read a snapshot: %w", err)
			}
			var parsed libvirtxml.DomainSnapshot
			if err := parsed.Unmarshal(text); err != nil {
				return fmt.Errorf("read a snapshot: %w", err)
			}
			is := instance.Snapshotted{}
			_ = json.Unmarshal([]byte(parsed.Description), &is) // someone may have changed it
			is.ID, is.Current, is.Parent = id, s.Name == current, ""
			if parsed.Parent != nil {
				is.Parent = strings.TrimPrefix(parsed.Parent.Name, snapshotPrefix)
			}
			out = append(out, is)
		}
		return nil
	})
	return out, err
}

// Revert implements driver.Snapshotter.
func (d *Driver) Revert(ctx context.Context, m instance.Managed, id string) error {
	return d.write(ctx, m, func(l *golibvirt.Libvirt, ref golibvirt.Domain) error {
		found, err := findSnapshot(l, ref, id)
		if err != nil {
			return err
		}
		if found == nil {
			return instance.Errorf(instance.CodeNotFound, "libvirt no longer has this snapshot of %q", m.Name())
		}
		state, _, err := l.DomainGetState(ref, 0)
		if err != nil {
			return err
		}
		if golibvirt.DomainState(state) != golibvirt.DomainShutoff {
			return instance.Errorf(instance.CodeRestart, "the VM %q runs: its disks cannot be replaced", m.Name())
		}
		before, err := persistent(l, ref)
		if err != nil {
			return err
		}
		// The marker goes back too, and would forget this.
		if err := reserve(l, reservationOf(before), reservation{}); err != nil {
			return err
		}
		undo, err := alignCurrent(l, ref, before)
		if err != nil {
			return err
		}
		// libvirt names the new files after the time, to the second.
		for range 5 {
			if err = l.DomainRevertToSnapshot(*found, 0); err == nil || !strings.Contains(err.Error(), "already exists") {
				break
			}
			time.Sleep(time.Second)
		}
		if err != nil {
			return fmt.Errorf("go back to the snapshot: %w", err)
		}
		refreshPools(l)
		if undo != nil && undo.name != found.Name {
			if err := describeAgain(l, ref, undo.text, 0); err != nil {
				return err
			}
		}
		return putBack(ctx, l, ref, before)
	})
}

// putBack gives a VM its read-only disks again, such as the seed. libvirt also puts a
// new file over those when it goes back to a snapshot, although it left them out.
func putBack(ctx context.Context, l *golibvirt.Libvirt, ref golibvirt.Domain, before *libvirtxml.Domain) error {
	after, err := persistent(l, ref)
	if err != nil {
		return err
	}
	forgotten := forgetChains(after)
	layers := restoreReadOnly(after, before)
	if len(layers) == 0 && !forgotten {
		return nil
	}
	if err := define(l, after); err != nil {
		return err
	}
	for _, path := range layers {
		volume, err := findVolume(ctx, l, path)
		if hasCode(err, golibvirt.ErrNoStorageVol) {
			continue // in no pool: it is empty, and nothing uses it
		}
		if err != nil {
			return fmt.Errorf("look up %s: %w", path, err)
		}
		if err := deleteVolume(l, volume); err != nil {
			return err
		}
	}
	return nil
}

// forgetChains lets libvirt find the files behind the disks when the VM starts. After a
// snapshot, its definition may name some of them and not the last ones. libvirt then
// completes the list, but AppArmor only opens the files that were named.
func forgetChains(domain *libvirtxml.Domain) bool {
	if domain.Devices == nil {
		return false
	}
	var changed bool
	for i := range domain.Devices.Disks {
		if disk := &domain.Devices.Disks[i]; disk.BackingStore != nil {
			disk.BackingStore, changed = nil, true
		}
	}
	return changed
}

// restoreReadOnly returns the files that nothing uses any more.
func restoreReadOnly(after, before *libvirtxml.Domain) []string {
	if after.Devices == nil || before.Devices == nil {
		return nil
	}
	var layers []string
	for i, disk := range after.Devices.Disks {
		if disk.Target == nil {
			continue
		}
		at := slices.IndexFunc(before.Devices.Disks, func(b libvirtxml.DomainDisk) bool {
			return b.Target != nil && b.Target.Dev == disk.Target.Dev && isReadOnly(b)
		})
		if at < 0 {
			continue
		}
		old, now := diskSource(before.Devices.Disks[at]), diskSource(disk)
		// "x-seed.iso" becomes "x-seed.1798089472", beside it.
		stem := strings.TrimSuffix(old, path.Ext(old))
		if number, found := strings.CutPrefix(now, stem+"."); old == "" || now == old || !found || strings.Trim(number, "0123456789") != "" {
			continue
		}
		after.Devices.Disks[i] = before.Devices.Disks[at]
		layers = append(layers, now)
	}
	return layers
}

// The three functions below keep what libvirt remembers of its files true. When it goes
// back to a snapshot, it deletes the files that the VM leaves. It finds them in the
// description of the current snapshot, which may name others: those that a snapshot
// needs. That happens once the last snapshot of a branch was deleted, for instance.
// See qemuSnapshotRevertExternalFinish in the code of libvirt.

type description struct{ name, text string }

// alignCurrent makes the current snapshot name the files that the VM uses. It returns
// what the description was, if others come from this snapshot: they need it once the
// VM has gone elsewhere.
func alignCurrent(l *golibvirt.Libvirt, ref golibvirt.Domain, domain *libvirtxml.Domain) (*description, error) {
	current, err := l.DomainSnapshotCurrent(ref, 0)
	if hasCode(err, golibvirt.ErrNoDomainSnapshot) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the current snapshot: %w", err)
	}
	if !strings.HasPrefix(current.Name, snapshotPrefix) {
		return nil, nil
	}
	text, err := l.DomainSnapshotGetXMLDesc(current, uint32(golibvirt.DomainSnapshotXMLSecure))
	if err != nil {
		return nil, fmt.Errorf("read a snapshot: %w", err)
	}
	files := map[string]string{}
	if domain.Devices != nil {
		for _, disk := range domain.Devices.Disks {
			if disk.Target != nil {
				files[disk.Target.Dev] = diskSource(disk)
			}
		}
	}
	aligned, err := alignSnapshot(text, files)
	if err != nil || aligned == text {
		return nil, err
	}
	if err := describeAgain(l, ref, aligned, uint32(golibvirt.DomainSnapshotCreateCurrent)); err != nil {
		return nil, err
	}
	children, err := l.DomainSnapshotNumChildren(current, 0)
	if err != nil {
		return nil, fmt.Errorf("count the snapshots: %w", err)
	}
	if children == 0 {
		return nil, nil
	}
	return &description{current.Name, text}, nil
}

// prepareDrop makes a snapshot name only files that can be merged or deleted.
func prepareDrop(l *golibvirt.Libvirt, ref golibvirt.Domain, snapshot golibvirt.DomainSnapshot) error {
	domain, err := persistent(l, ref)
	if err != nil {
		return err
	}
	if current, err := l.DomainSnapshotCurrent(ref, 0); err == nil && current.Name == snapshot.Name {
		_, err := alignCurrent(l, ref, domain)
		return err
	}
	text, err := l.DomainSnapshotGetXMLDesc(snapshot, uint32(golibvirt.DomainSnapshotXMLSecure))
	if err != nil {
		return fmt.Errorf("read a snapshot: %w", err)
	}
	aligned, err := alignSnapshot(text, nil)
	if err != nil || aligned == text {
		return err
	}
	return describeAgain(l, ref, aligned, 0)
}

func describeAgain(l *golibvirt.Libvirt, ref golibvirt.Domain, text string, flags uint32) error {
	if _, err := l.DomainSnapshotCreateXML(ref, text, uint32(golibvirt.DomainSnapshotCreateRedefine)|flags); err != nil {
		return fmt.Errorf("describe a snapshot: %w", err)
	}
	return nil
}

var (
	snapshotDisk = regexp.MustCompile(`(?s)<disk name=['"]([^'"]+)['"] snapshot=['"]external['"].*?</disk>`)
	snapshotFile = regexp.MustCompile(`<source file=(?:'[^']*'|"[^"]*")`)
)

// alignSnapshot changes the files of a snapshot to these, by target, and leaves its
// read-only disks out: it never kept them. The rest stays as libvirt wrote it.
func alignSnapshot(text string, files map[string]string) (string, error) {
	var parsed libvirtxml.DomainSnapshot
	if err := parsed.Unmarshal(text); err != nil {
		return "", fmt.Errorf("read a snapshot: %w", err)
	}
	readOnly := map[string]bool{}
	if parsed.Domain != nil && parsed.Domain.Devices != nil {
		for _, disk := range parsed.Domain.Devices.Disks {
			if disk.Target != nil && isReadOnly(disk) {
				readOnly[disk.Target.Dev] = true
			}
		}
	}
	return snapshotDisk.ReplaceAllStringFunc(text, func(disk string) string {
		target := snapshotDisk.FindStringSubmatch(disk)[1]
		if readOnly[target] {
			return "<disk name='" + target + "' snapshot='no'/>"
		}
		if files[target] == "" {
			return disk
		}
		var name strings.Builder
		_ = xml.EscapeText(&name, []byte(files[target])) // a Builder never fails
		return snapshotFile.ReplaceAllLiteralString(disk, "<source file='"+name.String()+"'")
	}), nil
}

func isReadOnly(disk libvirtxml.DomainDisk) bool {
	return disk.ReadOnly != nil || disk.Device == "cdrom" || disk.Device == "floppy"
}

// CheckDropSnapshot implements driver.Snapshotter.
func (d *Driver) CheckDropSnapshot(ctx context.Context, m instance.Managed, id string) error {
	return d.write(ctx, m, func(l *golibvirt.Libvirt, ref golibvirt.Domain) error {
		found, err := findSnapshot(l, ref, id)
		if err != nil || found == nil {
			return err
		}
		return checkMerge(ctx, l, m, ref, *found)
	})
}

// apparmorFiles is where libvirt writes what AppArmor allows each VM.
const apparmorFiles = "/etc/apparmor.d/libvirt"

// checkMerge refuses to delete a snapshot whose files AppArmor would not let QEMU merge.
// Trying is not harmless: libvirt then refuses to go back to the one before it.
func checkMerge(ctx context.Context, l *golibvirt.Libvirt, m instance.Managed, ref golibvirt.Domain, snapshot golibvirt.DomainSnapshot) error {
	merged, err := inUse(l, ref, snapshot.Name)
	if err != nil || !merged {
		return err
	}
	refused := func(hint string) error {
		return instance.Errorf(instance.CodeInvalid, "AppArmor does not let libvirt merge the files of this snapshot of %q, which stays usable: %s", m.Name(), hint)
	}
	current, err := describe(l, ref)
	if err != nil {
		return err
	}
	if active(current) == nil { // libvirt starts QEMU for this, without the VM
		version, err := l.ConnectGetLibVersion()
		if err != nil {
			return fmt.Errorf("read the version of libvirt: %w", err)
		}
		text, err := l.ConnectGetCapabilities()
		if err != nil {
			return fmt.Errorf("read what the node can do: %w", err)
		}
		if version < mergeVersion && strings.Contains(text, "<model>apparmor</model>") {
			return refused("update libvirt to 12.1 or later, or start the VM if this system has the fix")
		}
		return nil
	}
	label := ""
	for _, s := range current.XML.SecLabel {
		if s.Model == "apparmor" {
			label = s.Label
		}
	}
	if label == "" {
		return nil
	}
	rules, err := os.ReadFile(path.Join(apparmorFiles, path.Base(label)+".files"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read what AppArmor allows: %w", err)
	}
	text, err := l.DomainSnapshotGetXMLDesc(snapshot, 0)
	if err != nil {
		return fmt.Errorf("read a snapshot: %w", err)
	}
	var parsed libvirtxml.DomainSnapshot
	if err := parsed.Unmarshal(text); err != nil {
		return fmt.Errorf("read a snapshot: %w", err)
	}
	if parsed.Domain == nil {
		return nil
	}
	disks, _, err := keptDisks(ctx, l, m, &libvirtxml.Domain{Devices: parsed.Domain.Devices})
	if err != nil {
		return err
	}
	if deniesWrites(string(rules), disks) {
		return refused("update libvirt to 12.1 or later, then restart the VM")
	}
	return nil
}

// deniesWrites tells whether a profile forbids to write to one of these. A rule that
// allows it afterwards changes nothing.
func deniesWrites(rules string, disks []kept) bool {
	return slices.ContainsFunc(disks, func(disk kept) bool { return strings.Contains(rules, `deny "`+disk.path+`" w`) })
}

// inUse tells whether a VM writes to files that come after a snapshot. Otherwise there
// is nothing to merge when it goes away.
func inUse(l *golibvirt.Libvirt, ref golibvirt.Domain, name string) (bool, error) {
	at, err := l.DomainSnapshotCurrent(ref, 0)
	for err == nil && at.Name != name {
		at, err = l.DomainSnapshotGetParent(at, 0)
	}
	if hasCode(err, golibvirt.ErrNoDomainSnapshot) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read the snapshots: %w", err)
	}
	return true, nil
}

// DropSnapshot implements driver.Snapshotter.
func (d *Driver) DropSnapshot(ctx context.Context, m instance.Managed, id string) error {
	return d.write(ctx, m, func(l *golibvirt.Libvirt, ref golibvirt.Domain) error {
		found, err := findSnapshot(l, ref, id)
		if err != nil || found == nil {
			return err
		}
		if err := checkMerge(ctx, l, m, ref, *found); err != nil {
			return err
		}
		if err := prepareDrop(l, ref, *found); err != nil {
			return err
		}
		if err := l.DomainSnapshotDelete(*found, 0); err != nil && !hasCode(err, golibvirt.ErrNoDomainSnapshot) {
			return fmt.Errorf("delete the snapshot: %w", err)
		}
		refreshPools(l)
		after, err := persistent(l, ref)
		if err != nil || !forgetChains(after) {
			return err
		}
		return define(l, after)
	})
}

func keptBySnapshots(l *golibvirt.Libvirt, m instance.Managed) ([]string, error) {
	ref, err := find(l, m)
	if err != nil || ref == nil {
		return nil, err
	}
	return snapshotDisks(l, *ref)
}
