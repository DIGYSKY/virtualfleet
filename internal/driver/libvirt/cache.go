package libvirt

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sync"

	golibvirt "github.com/digitalocean/go-libvirt"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// shelf is where the images are kept: the storage pool of VirtualFleet.
type shelf interface {
	// find returns nil when there is no such image.
	find(ctx context.Context, name string) (*golibvirt.StorageVol, error)
	// newest returns the last version of an image, or nil.
	newest(ctx context.Context, key, format string) (*golibvirt.StorageVol, error)
	// add keeps a file that was downloaded.
	add(ctx context.Context, file, name, format string) (golibvirt.StorageVol, error)
}

// imageCache gives the images of the new VMs. Each version is kept, since the
// disks that exist depend on it.
type imageCache struct {
	shelf   shelf
	http    *http.Client
	tempDir string
	busy    nameLocks // by image, whatever its version
}

// get returns the volume that new disks start from, or the one of an ISO. It
// downloads it when it is missing.
func (c *imageCache) get(ctx context.Context, name, format string) (golibvirt.StorageVol, error) {
	var none golibvirt.StorageVol
	src, key, err := lookupImage(name)
	if err != nil {
		return none, err
	}
	// Two new VMs must not fetch the same image twice, nor wait for another one.
	unlock, err := c.busy.lock(ctx, key)
	if err != nil {
		return none, err
	}
	defer unlock()

	file := func(version string) string { return key + "-" + version + "." + format }
	_, chosen := splitVersion(name)
	if chosen != "" {
		if volume, err := c.shelf.find(ctx, file(chosen)); err != nil || volume != nil {
			return deref(volume), err
		}
	}
	version, sum, err := src.version(ctx, c.http)
	if err != nil {
		if chosen != "" {
			return none, fmt.Errorf("find image %s: %w", name, err)
		}
		last, lastErr := c.shelf.newest(ctx, key, format)
		if lastErr != nil || last == nil {
			return none, fmt.Errorf("find image %s: %w", name, errors.Join(err, lastErr))
		}
		return *last, nil // no Internet: the last known version will do
	}
	version = version[:checksumChars]
	if chosen != "" && version != chosen {
		return none, instance.Errorf(instance.CodeInvalid, "the version %s of the image %s is no longer published, and this node does not have it", chosen, key)
	}
	if volume, err := c.shelf.find(ctx, file(version)); err != nil || volume != nil {
		return deref(volume), err
	}
	downloaded, err := src.download(ctx, c.http, c.tempDir, sum)
	if err != nil {
		return none, err
	}
	defer func() { _ = os.Remove(downloaded) }()
	return c.shelf.add(ctx, downloaded, file(version), format)
}

func deref(v *golibvirt.StorageVol) golibvirt.StorageVol {
	if v == nil {
		return golibvirt.StorageVol{}
	}
	return *v
}

// nameLocks holds one lock for each name. Its zero value is ready.
type nameLocks struct {
	mu   sync.Mutex
	held map[string]chan struct{} // closed once the name is free again
}

// try takes the lock of a name, unless someone has it.
func (n *nameLocks) try(name string) (unlock func(), ok bool) {
	unlock, wait := n.take(name)
	return unlock, wait == nil
}

// lock waits for the lock of a name.
func (n *nameLocks) lock(ctx context.Context, name string) (unlock func(), err error) {
	for {
		unlock, wait := n.take(name)
		if wait == nil {
			return unlock, nil
		}
		select {
		case <-wait:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// take gives the lock, or what to wait for before asking again.
func (n *nameLocks) take(name string) (unlock func(), wait <-chan struct{}) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if done, taken := n.held[name]; taken {
		return nil, done
	}
	if n.held == nil {
		n.held = map[string]chan struct{}{}
	}
	done := make(chan struct{})
	n.held[name] = done
	return func() {
		n.mu.Lock()
		defer n.mu.Unlock()
		delete(n.held, name)
		close(done)
	}, nil
}
