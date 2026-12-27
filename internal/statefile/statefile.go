// Package statefile saves the state of VirtualFleet in one encrypted file, and puts it back
// (ADR-0035).
package statefile

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/credentials"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/vault"
)

// Database is the name of the file of the state. The other files are what makes this
// server itself for its clients, and opens its secrets.
const Database = "virtualfleet.db"

// FormerDatabase is the name that it had before the product changed its own (ADR-0045).
const FormerDatabase = "amiral.db"

const (
	maxFile = 1 << 20 // of what is not the database
	restore = "the state of VirtualFleet was restored from a backup"
)

// Names lists the files of a copy.
func Names() []string { return append([]string{Database}, credentials.Files()...) }

// Copier copies the database while the server uses it.
type Copier interface {
	Copy(ctx context.Context, path string) error
}

// Write gives the files of the state directory as a tar archive, in clear.
func Write(ctx context.Context, to io.Writer, state Copier, dir string) error {
	work, err := os.MkdirTemp(dir, ".state-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(work) }()
	database := filepath.Join(work, Database)
	if err := state.Copy(ctx, database); err != nil {
		return fmt.Errorf("copy the database: %w", err)
	}
	out := tar.NewWriter(to)
	if err := add(out, database); err != nil {
		return err
	}
	for _, name := range credentials.Files() {
		if err := add(out, filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return out.Close()
}

func add(out *tar.Writer, path string) error {
	f, err := os.Open(path) //nolint:gosec // in the state directory
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if err := out.WriteHeader(&tar.Header{Name: filepath.Base(path), Mode: 0o600, Size: info.Size(), ModTime: info.ModTime()}); err != nil {
		return err
	}
	_, err = io.Copy(out, f)
	return err
}

// Restored says what Restore did.
type Restored struct {
	Aside       string // where the files that were there went, empty without any
	Interrupted int    // the operations that were under way then
}

// Restore puts a state back in a directory whose server is stopped. from is a file
// that Write made and that backup.Seal encrypted. Nothing changes until the whole copy
// has been read and opened, and what was there moves aside.
func Restore(ctx context.Context, from io.Reader, key backup.Key, dir string) (Restored, error) {
	var out Restored
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return out, err
	}
	release, err := store.Lock(filepath.Join(dir, Database))
	if err != nil {
		return out, fmt.Errorf("stop the server first: %w", err)
	}
	defer release()
	work, err := os.MkdirTemp(dir, ".restore-*")
	if err != nil {
		return out, err
	}
	defer func() { _ = os.RemoveAll(work) }()
	if err := extract(from, key, work); err != nil {
		return out, err
	}

	state, err := store.Open(ctx, filepath.Join(work, Database), func(sealed bool) (*vault.Vault, error) { return credentials.Vault(work, sealed) })
	if err != nil {
		return out, fmt.Errorf("this copy cannot be used: %w", err)
	}
	out.Interrupted, err = state.Interrupt(ctx, restore)
	if err := errors.Join(err, state.Close()); err != nil {
		return out, err
	}
	if err := os.WriteFile(filepath.Join(work, credentials.BackupKeyFile), []byte(key.String()+"\n"), 0o600); err != nil {
		return out, err
	}
	if out.Aside, err = swap(work, dir); err != nil {
		return out, err
	}
	return out, giveBack(dir)
}

// giveBack leaves nothing of root in the directory of the account that runs the server.
func giveBack(dir string) error {
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !ok || os.Geteuid() != 0 || owner.Uid == 0 {
		return nil
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	return fs.WalkDir(root.FS(), ".", func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return root.Lchown(path, int(owner.Uid), int(owner.Gid))
	})
}

func extract(from io.Reader, key backup.Key, work string) error {
	plain, err := backup.Unseal(from, key)
	if err != nil {
		return err
	}
	defer func() { _ = plain.Close() }()
	missing := Names()
	in := tar.NewReader(plain)
	for {
		h, err := in.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("this file is damaged, or is not the state of VirtualFleet: %w", err)
		}
		at := slices.Index(missing, h.Name)
		if at < 0 || h.Typeflag != tar.TypeReg || h.Name != Database && h.Size > maxFile {
			return fmt.Errorf("this file is not the state of VirtualFleet: it has %q", h.Name)
		}
		missing = slices.Delete(missing, at, at+1)
		if err := extractOne(in, filepath.Join(work, h.Name)); err != nil { //nolint:gosec // the name is one of ours
			return err
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("this file is not the state of VirtualFleet: %v is missing", missing)
	}
	_, err = io.Copy(io.Discard, plain) // to its end, which authenticates it
	return err
}

func extractOne(from io.Reader, path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // the name is one of ours
	if err != nil {
		return err
	}
	_, err = io.Copy(f, from) //nolint:gosec // it comes from the administrator
	return errors.Join(err, f.Sync(), f.Close())
}

// swap moves the files that are there aside, then the new ones in. The database comes
// last: without it the server would begin a new state, and would say so.
func swap(work, dir string) (aside string, err error) {
	names := append(credentials.Files(), credentials.BackupKeyFile, Database+"-wal", Database+"-shm", Database)
	var moved []string
	aside = filepath.Join(dir, "replaced-"+time.Now().UTC().Format("20060102-150405"))
	undo := func(err error) (string, error) {
		for _, name := range moved {
			err = errors.Join(err, os.Rename(filepath.Join(aside, name), filepath.Join(dir, name)))
		}
		return "", err
	}
	for _, name := range names {
		if _, err := os.Lstat(filepath.Join(dir, name)); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return undo(err)
		}
		if err := os.MkdirAll(aside, 0o700); err != nil {
			return undo(err)
		}
		if err := os.Rename(filepath.Join(dir, name), filepath.Join(aside, name)); err != nil {
			return undo(err)
		}
		moved = append(moved, name)
	}
	if len(moved) == 0 {
		aside = ""
	}
	for _, name := range names {
		if err := os.Rename(filepath.Join(work, name), filepath.Join(dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return aside, fmt.Errorf("the state is only half restored, what was there is in %s: %w", aside, err)
		}
	}
	return aside, nil
}
