package host

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// Load reads what the machine uses.
func (Machine) Load() (instance.NodeLoad, error) {
	load, err := read(os.DirFS("/"))
	load.Time = time.Now().UTC()
	return load, err
}

// Holding returns the filesystem of a path. A directory that cannot be entered
// is on the filesystem of its parent, unless it is a mount point.
func (Machine) Holding(path string) (Filesystem, error) {
	mounts, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return Filesystem{}, err
	}
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	mount := mountOf(string(mounts), path)
	var stat syscall.Statfs_t
	for at := path; ; at = filepath.Dir(at) {
		err := syscall.Statfs(at, &stat)
		if err == nil {
			break
		}
		if at == mount || at == filepath.Dir(at) || !errors.Is(err, fs.ErrPermission) && !errors.Is(err, fs.ErrNotExist) {
			return Filesystem{}, err
		}
	}
	block := uint64(stat.Bsize) //nolint:gosec // a size
	used := (stat.Blocks - stat.Bfree) * block
	return Filesystem{
		Mount: mount, Used: int64(used), //nolint:gosec // far below 2^63
		Capacity: int64(used + stat.Bavail*block), //nolint:gosec // far below 2^63
	}, nil
}

// Discards says whether what holds this path is mounted with "discard". A path that
// does not exist is not.
func (Machine) Discards(path string) bool {
	target, err := filepath.EvalSymlinks(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err == nil {
		path = target
	}
	mounts, err := os.ReadFile("/proc/self/mountinfo")
	return err == nil && discards(string(mounts), path)
}

// Boot changes each time the machine starts.
func (Machine) Boot() string {
	id, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(id))
}
