package libvirt

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"

	golibvirt "github.com/digitalocean/go-libvirt"
	"libvirt.org/go/libvirtxml"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// libvirt only knows the files that it listed in a pool, and snapshots add some without
// telling it. It refuses to list them again as long as it makes or copies a volume there,
// even for another VM.

const (
	rereadWait  = 10 * time.Minute // a copy may be long
	rereadEvery = 500 * time.Millisecond
	rereadSpare = 2 * time.Second // to answer before the context ends
)

// pools is what it takes to find a volume.
type pools interface {
	StorageVolLookupByPath(path string) (golibvirt.StorageVol, error)
	ConnectListAllStoragePools(needResults int32, flags golibvirt.ConnectListAllStoragePoolsFlags) ([]golibvirt.StoragePool, uint32, error)
	StoragePoolGetXMLDesc(pool golibvirt.StoragePool, flags golibvirt.StorageXMLFlags) (string, error)
	StoragePoolRefresh(pool golibvirt.StoragePool, flags uint32) error
}

// findVolume finds the volume of a file, even if libvirt does not know it yet.
func findVolume(ctx context.Context, l pools, file string) (golibvirt.StorageVol, error) {
	volume, missing := l.StorageVolLookupByPath(file)
	if !hasCode(missing, golibvirt.ErrNoStorageVol) {
		return volume, missing
	}
	list, _, err := l.ConnectListAllStoragePools(1, golibvirt.ConnectListStoragePoolsActive)
	if err != nil {
		return volume, fmt.Errorf("list storage pools: %w", err)
	}
	for _, pool := range list {
		text, err := l.StoragePoolGetXMLDesc(pool, 0)
		if hasCode(err, golibvirt.ErrNoStoragePool) {
			continue // deleted since the listing
		}
		if err != nil {
			return volume, fmt.Errorf("read storage pool: %w", err)
		}
		var parsed libvirtxml.StoragePool
		if err := parsed.Unmarshal(text); err != nil {
			return volume, fmt.Errorf("parse storage pool %s: %w", pool.Name, err)
		}
		if parsed.Target == nil || path.Clean(parsed.Target.Path) != path.Dir(file) {
			continue
		}
		if err := reread(ctx, l, pool, rereadWait); err != nil {
			return volume, err
		}
		return l.StorageVolLookupByPath(file)
	}
	return volume, missing
}

// reread makes libvirt list the files of a pool again. If it cannot now, it waits, but
// not for longer than this.
func reread(ctx context.Context, l pools, pool golibvirt.StoragePool, wait time.Duration) error {
	if end, ok := ctx.Deadline(); ok {
		wait = min(wait, time.Until(end)-rereadSpare)
	}
	end := time.Now().Add(wait)
	for {
		err := l.StoragePoolRefresh(pool, 0)
		if err == nil {
			return nil
		}
		if !strings.Contains(err.Error(), "asynchronous jobs") { // it has no code of its own
			return fmt.Errorf("read the files of the storage pool %s: %w", pool.Name, err)
		}
		if !time.Now().Add(rereadEvery).Before(end) {
			return instance.Errorf(instance.CodeBusy, "libvirt is making or copying a disk in the storage pool %q, and cannot read its files: try again once this is done", pool.Name)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(rereadEvery):
		}
	}
}

// refreshPools shows the files that libvirt made or deleted without its pools. It does
// not wait for a busy one: findVolume does, when it needs a file.
func refreshPools(l pools) {
	list, _, err := l.ConnectListAllStoragePools(1, golibvirt.ConnectListStoragePoolsActive)
	if err != nil {
		return
	}
	for _, pool := range list {
		_ = l.StoragePoolRefresh(pool, 0)
	}
}

// findDisks makes libvirt know every file of a VM, those of its snapshots included, so
// that none is left behind.
func findDisks(ctx context.Context, l *golibvirt.Libvirt, ref golibvirt.Domain) error {
	domain, err := persistent(l, ref)
	if err != nil {
		return err
	}
	files, err := snapshotDisks(l, ref)
	if err != nil {
		return err
	}
	if domain.Devices != nil {
		for _, disk := range domain.Devices.Disks {
			files = append(files, diskSource(disk))
		}
	}
	for _, file := range files {
		if !path.IsAbs(file) {
			continue
		}
		if _, err := findVolume(ctx, l, file); err != nil && !hasCode(err, golibvirt.ErrNoStorageVol) {
			return err
		}
	}
	return nil
}
