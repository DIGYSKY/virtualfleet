// Package roothelper holds what the small services that run as root share: files that
// survive a power cut, and a socket on which the server gives them orders (ADR-0059).
package roothelper

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// Load reads a JSON file. A file that does not exist changes nothing.
func Load(path string, into any) error {
	data, err := os.ReadFile(path) //nolint:gosec // a file of a helper
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(data, into)
}

// Save writes a file all at once, and makes sure that it survives a power cut. group is
// the one that may read it, or 0.
func Save(path string, data []byte, mode fs.FileMode, group int) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".virtualfleet-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.Write(data)
	if group != 0 && GroupOf(f.Name()) != group {
		err = errors.Join(err, f.Chown(-1, group))
	}
	if err = errors.Join(err, f.Chmod(mode), f.Sync(), f.Close()); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	return SyncDir(filepath.Dir(path))
}

// SaveJSON writes a JSON file as Save does.
func SaveJSON(path string, value any, mode fs.FileMode) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return Save(path, data, mode, 0)
}

// Erase deletes a file that may be gone, for good.
func Erase(path string) error {
	err := os.Remove(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return SyncDir(filepath.Dir(path))
}

// SyncDir makes sure that what was renamed or deleted there stays so: the order of the
// steps matters after a power cut.
func SyncDir(dir string) error {
	f, err := os.Open(dir) //nolint:gosec // one of ours
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

// GroupOf returns the group of a file, or 0.
func GroupOf(path string) int {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	if s, ok := info.Sys().(*syscall.Stat_t); ok {
		return int(s.Gid)
	}
	return 0
}
