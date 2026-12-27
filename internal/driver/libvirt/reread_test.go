package libvirt

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	golibvirt "github.com/digitalocean/go-libvirt"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// fakePools knows a file only once its pool was listed again, which it refuses until a
// copy ends.
type fakePools struct {
	files  []string // on the disk
	known  []string
	copied time.Time
	asked  []string // the pools listed again
	broken error
}

func (f *fakePools) StorageVolLookupByPath(path string) (golibvirt.StorageVol, error) {
	if !slices.Contains(f.known, path) {
		return golibvirt.StorageVol{}, golibvirt.Error{Code: uint32(golibvirt.ErrNoStorageVol), Message: "no storage vol with matching path"}
	}
	return golibvirt.StorageVol{Name: path}, nil
}

func (f *fakePools) ConnectListAllStoragePools(int32, golibvirt.ConnectListAllStoragePoolsFlags) ([]golibvirt.StoragePool, uint32, error) {
	return []golibvirt.StoragePool{{Name: "other"}, {Name: "vms"}}, 2, nil
}

func (f *fakePools) StoragePoolGetXMLDesc(pool golibvirt.StoragePool, _ golibvirt.StorageXMLFlags) (string, error) {
	return "<pool type='dir'><target><path>/" + pool.Name + "/</path></target></pool>", nil
}

func (f *fakePools) StoragePoolRefresh(pool golibvirt.StoragePool, _ uint32) error {
	f.asked = append(f.asked, pool.Name)
	if time.Now().Before(f.copied) {
		return golibvirt.Error{Code: uint32(golibvirt.ErrInternalError), Message: "internal error: pool '" + pool.Name + "' has asynchronous jobs running."}
	}
	if f.broken == nil {
		f.known = f.files
	}
	return f.broken
}

// A snapshot adds a file while another VM is being made in the same pool.
func TestANewFileIsFoundOnceTheCopyEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakePools{files: []string{"/vms/a.new"}, copied: time.Now().Add(3 * time.Minute)}
		start := time.Now()
		volume, err := findVolume(t.Context(), f, "/vms/a.new")
		if err != nil || volume.Name != "/vms/a.new" || time.Since(start) < 3*time.Minute || time.Since(start) > 3*time.Minute+rereadEvery {
			t.Errorf("volume = %+v, %v after %s", volume, err, time.Since(start))
		}
		if slices.Contains(f.asked, "other") {
			t.Error("a pool that has nothing to do with it was listed")
		}
		f.asked = nil
		if _, err := findVolume(t.Context(), f, "/vms/a.new"); err != nil || len(f.asked) != 0 {
			t.Errorf("a known file = %v, pools listed %q", err, f.asked)
		}
	})
}

func TestAFileThatCannotBeFound(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakePools{copied: time.Now().Add(time.Hour)}
		start := time.Now()
		if _, err := findVolume(t.Context(), f, "/vms/a"); instance.CodeOf(err) != instance.CodeBusy || time.Since(start) > rereadWait {
			t.Errorf("a copy that lasts = %v after %s", err, time.Since(start))
		}
		// The reason comes before the end of a short request.
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		if _, err := findVolume(ctx, f, "/vms/a"); instance.CodeOf(err) != instance.CodeBusy || ctx.Err() != nil {
			t.Errorf("a short request = %v", err)
		}
		if start = time.Now(); instance.CodeOf(reread(t.Context(), f, golibvirt.StoragePool{Name: "vms"}, 0)) != instance.CodeBusy || time.Since(start) != 0 {
			t.Errorf("without waiting, it took %s", time.Since(start))
		}
		ctx, cancel = context.WithCancel(t.Context())
		time.AfterFunc(time.Minute, cancel)
		if _, err := findVolume(ctx, f, "/vms/a"); !errors.Is(err, context.Canceled) {
			t.Errorf("a request that was cancelled = %v", err)
		}

		f.copied = time.Time{}
		for _, path := range []string{"/vms/gone", "/elsewhere/a"} {
			if _, err := findVolume(t.Context(), f, path); !hasCode(err, golibvirt.ErrNoStorageVol) {
				t.Errorf("%s = %v", path, err)
			}
		}
		f.broken = errors.New("the disk is gone")
		if _, err := findVolume(t.Context(), f, "/vms/a"); err == nil || !strings.Contains(err.Error(), "the disk is gone") {
			t.Errorf("a pool that cannot be read = %v", err)
		}
	})
}
