package statefile

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/nodeupdate"
	"github.com/DIGYSKY/virtualfleet/internal/roothelper"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	updatesDir = "updates"
	copiesKept = 3
	// brokenFor is how long after an update that broke the node the old version, which
	// someone installs again, takes its database back. Later, other versions may have worked
	// for long: nobody wants to lose what they wrote.
	brokenFor = 24 * time.Hour
	undone    = ".undone" // what the new version had written before the node went back
)

// Followed says what FollowUpdate did.
type Followed string

// What it may do.
const (
	Nothing Followed = ""
	Copied  Followed = "copied"
	PutBack Followed = "put back"
)

// FollowUpdate comes before anything opens the state. The new version of an update copies
// the database first, and the old one puts this copy back when the node returns to it: it
// could not read what the new one wrote (ADR-0064). version is the one of the package of
// this program, and path is the copy.
func FollowUpdate(ctx context.Context, dir string, a *nodeupdate.Attempt, version string) (did Followed, path string, err error) {
	if a == nil {
		return Nothing, "", nil
	}
	path = filepath.Join(dir, updatesDir, a.ID+".db")
	switch {
	case a.To == version && a.Phase.Going():
		did, err = copyBefore(ctx, dir, path)
	case a.From == version && (a.Phase == nodeupdate.Returning || a.Phase == nodeupdate.Returned ||
		a.Phase == nodeupdate.Broken && time.Since(a.Ended) < brokenFor):
		did, err = putBack(dir, path)
	}
	if err != nil {
		return Nothing, "", fmt.Errorf("the database of the update from %s to %s: %w", a.From, a.To, err)
	}
	return did, path, nil
}

func missing(path string) (bool, error) {
	_, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	return false, err
}

func copyBefore(ctx context.Context, dir, path string) (Followed, error) {
	database := filepath.Join(dir, Database)
	if none, err := missing(database); none || err != nil {
		return Nothing, err
	}
	// The second start of the new version may find what the first one wrote.
	if none, err := missing(path); !none || err != nil {
		return Nothing, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return Nothing, err
	}
	partial := path + ".partial"
	if err := errors.Join(roothelper.Erase(partial), store.CopyClosed(ctx, database, partial)); err != nil {
		return Nothing, err
	}
	if err := os.Rename(partial, path); err != nil {
		return Nothing, err
	}
	if err := roothelper.SyncDir(filepath.Dir(path)); err != nil {
		return Nothing, err
	}
	return Copied, trimCopies(filepath.Dir(path))
}

// putBack moves the copy, so that it happens once. A power cut between two steps leaves
// the next start finish.
func putBack(dir, path string) (Followed, error) {
	if none, err := missing(path); none || err != nil {
		return Nothing, err // the new version never opened the database
	}
	database := filepath.Join(dir, Database)
	free, err := store.Lock(database)
	if err != nil {
		return Nothing, err
	}
	defer free()
	aside := strings.TrimSuffix(path, ".db") + undone + ".db"
	if err := roothelper.Erase(database + "-shm"); err != nil { // SQLite makes it again
		return Nothing, err
	}
	for _, suffix := range []string{"-wal", ""} {
		if err := os.Rename(database+suffix, aside+suffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return Nothing, err
		}
	}
	if err := errors.Join(roothelper.SyncDir(filepath.Dir(path)), os.Rename(path, database), roothelper.SyncDir(dir)); err != nil {
		return Nothing, err
	}
	return PutBack, nil
}

// trimCopies keeps the files of the last updates. Their names begin with a date.
func trimCopies(dir string) error {
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var updates []string
	of := func(name string) string { id, _, _ := strings.Cut(name, "."); return id }
	for _, f := range files {
		if id := of(f.Name()); !slices.Contains(updates, id) {
			updates = append(updates, id)
		}
	}
	slices.Sort(updates)
	old := updates[:max(0, len(updates)-copiesKept)]
	for _, f := range files {
		if slices.Contains(old, of(f.Name())) {
			err = errors.Join(err, os.Remove(filepath.Join(dir, f.Name())))
		}
	}
	return err
}
