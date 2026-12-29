package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/s3"
)

// Place is where a destination keeps its files: a directory of the node, or a bucket.
type Place struct {
	Path   string     `json:"path"`
	Bucket *s3.Bucket `json:"bucket,omitempty"`
}

// Far says that the files leave the node by the network, which may take hours.
func (p Place) Far() bool { return p.Bucket != nil }

func (p Place) shelf() shelf {
	if p.Bucket != nil {
		return bucket{s3.New(*p.Bucket), p.Bucket.String()}
	}
	return directory(p.Path)
}

// shelf keeps files. Their names have slashes, and the first two parts of the name of a
// file of a backup are its place: its owner and its ID.
type shelf interface {
	// clear deletes what an attempt left at a place, and gets the place ready.
	clear(ctx context.Context, place string) error
	create(ctx context.Context, name string) (upload, error)
	// put writes a small file, whole or not at all.
	put(ctx context.Context, name string, data []byte) error
	// open fails with fs.ErrNotExist when there is no such file.
	open(ctx context.Context, name string) (io.ReadCloser, error)
	has(ctx context.Context, name string) (bool, error)
	// remove deletes a backup. One that is not there is already deleted.
	remove(ctx context.Context, place string) error
	// places lists the backups that ended.
	places(ctx context.Context) ([]string, error)
	String() string
}

// upload is a file being written. Commit or Abandon ends it.
type upload interface {
	io.Writer
	Commit(ctx context.Context) error
	Abandon(ctx context.Context) error
}

func isPlace(owner, id string) bool {
	return validID.MatchString(id) && (owner == StateOwner || validID.MatchString(owner))
}

// directory is one of the node, where a NAS may be mounted.
type directory string

func (d directory) String() string          { return string(d) }
func (d directory) at(name string) string   { return filepath.Join(string(d), filepath.FromSlash(name)) }
func (d directory) tidy(place string) error { return removeEmpty(filepath.Dir(d.at(place))) }

func (d directory) clear(_ context.Context, place string) error {
	if err := os.RemoveAll(d.at(place)); err != nil {
		return err
	}
	return os.MkdirAll(d.at(place), 0o700)
}

func (d directory) create(_ context.Context, name string) (upload, error) {
	file, err := os.OpenFile(d.at(name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	return localFile{file}, err
}

type localFile struct{ *os.File }

func (f localFile) Commit(context.Context) error {
	return errors.Join(f.Sync(), f.Close()) // a network share may only say now that it is full
}

func (f localFile) Abandon(context.Context) error {
	return errors.Join(f.Close(), os.Remove(f.Name()))
}

func (d directory) put(_ context.Context, name string, data []byte) error {
	partial := filepath.Join(filepath.Dir(d.at(name)), "partial")
	if err := writeFile(partial, data); err != nil {
		return err
	}
	if err := os.Rename(partial, d.at(name)); err != nil {
		return err
	}
	return syncDir(filepath.Dir(partial))
}

func (d directory) open(_ context.Context, name string) (io.ReadCloser, error) {
	return os.Open(d.at(name))
}

func (d directory) has(_ context.Context, name string) (bool, error) {
	_, err := os.Stat(d.at(name))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func (d directory) remove(_ context.Context, place string) error {
	// First: what is left of a deletion that stops halfway is no longer a backup.
	if err := os.Remove(d.at(path.Join(place, manifestFile))); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return errors.Join(os.RemoveAll(d.at(place)), d.tidy(place))
}

func (d directory) places(ctx context.Context) ([]string, error) {
	owners, err := os.ReadDir(string(d))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, owner := range owners {
		if !owner.IsDir() || owner.Name() != StateOwner && !validID.MatchString(owner.Name()) {
			continue
		}
		list, err := os.ReadDir(d.at(owner.Name()))
		if err != nil {
			return nil, err
		}
		for _, one := range list {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			place := path.Join(owner.Name(), one.Name())
			if _, err := os.Stat(d.at(path.Join(place, manifestFile))); err == nil && isPlace(owner.Name(), one.Name()) {
				out = append(out, place)
			}
		}
	}
	return out, nil
}

// removeEmpty deletes the directory of an instance that has no backup left.
func removeEmpty(dir string) error {
	left, err := os.ReadDir(dir)
	if err != nil || len(left) > 0 {
		return nil //nolint:nilerr // it is only tidiness
	}
	_ = os.Remove(dir)
	return nil
}

func writeFile(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // the administrator chose the directory
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	return errors.Join(err, file.Close())
}

// syncDir makes a new name last. Some network shares cannot do it.
func syncDir(dir string) error {
	file, err := os.Open(dir) //nolint:gosec // in the destination
	if err != nil {
		return err
	}
	_ = file.Sync()
	return file.Close()
}

// forgotten is after how long what never became a backup is deleted from a bucket. No
// backup takes so long, not even one of another node that shares the bucket.
const forgotten = 72 * time.Hour

// bucket is one of an S3 storage.
type bucket struct {
	*s3.Client

	name string
}

func (b bucket) String() string { return b.name }

func (b bucket) create(ctx context.Context, name string) (upload, error) {
	return b.Create(ctx, name), nil
}

func (b bucket) put(ctx context.Context, name string, data []byte) error {
	return b.Put(ctx, name, data)
}

func (b bucket) open(ctx context.Context, name string) (io.ReadCloser, error) {
	return b.Open(ctx, name)
}

func (b bucket) has(ctx context.Context, name string) (bool, error) { return b.Has(ctx, name) }

// clear also deletes what other attempts left for long: when the storage does not answer,
// an attempt that fails cannot tidy up.
func (b bucket) clear(ctx context.Context, place string) error {
	pending, err := b.Pendings(ctx, "")
	if err != nil {
		return err
	}
	for _, p := range pending {
		if owner, id, _, ok := split(p.Name); ok && (owner+"/"+id == place || time.Since(p.Started) > forgotten) {
			if err := b.Drop(ctx, p); err != nil {
				return err
			}
		}
	}
	files, err := b.List(ctx, "")
	if err != nil {
		return err
	}
	ended := map[string]bool{}
	for _, f := range files {
		if owner, id, name, ok := split(f.Name); ok && name == manifestFile {
			ended[owner+"/"+id] = true
		}
	}
	for _, f := range files {
		owner, id, _, ok := split(f.Name)
		if at := owner + "/" + id; ok && (at == place || !ended[at] && time.Since(f.Modified) > forgotten) {
			if err := b.Delete(ctx, f.Name); err != nil {
				return err
			}
		}
	}
	return nil
}

// split tells the backup of a file, and leaves alone what is not ours.
func split(name string) (owner, id, file string, ok bool) {
	parts := strings.Split(name, "/")
	if len(parts) != 3 || !isPlace(parts[0], parts[1]) {
		return "", "", "", false
	}
	return parts[0], parts[1], parts[2], true
}

func (b bucket) remove(ctx context.Context, place string) error {
	if err := b.Delete(ctx, path.Join(place, manifestFile)); err != nil {
		return err
	}
	pending, err := b.Pendings(ctx, place+"/")
	if err != nil {
		return err
	}
	for _, p := range pending {
		if err := b.Drop(ctx, p); err != nil {
			return err
		}
	}
	files, err := b.List(ctx, place+"/")
	if err != nil {
		return err
	}
	for _, f := range files {
		if err := b.Delete(ctx, f.Name); err != nil {
			return err
		}
	}
	return nil
}

func (b bucket) places(ctx context.Context) ([]string, error) {
	files, err := b.List(ctx, "")
	var out []string
	for _, f := range files {
		if owner, id, name, ok := split(f.Name); ok && name == manifestFile {
			out = append(out, owner+"/"+id)
		}
	}
	return out, err
}

// try makes sure that the keys of a bucket may do all that the backups need.
func (b bucket) try(ctx context.Context) error {
	name, text := "virtualfleet-test-"+uuid.NewV4().String(), []byte("VirtualFleet makes sure that it can write here.\n")
	if err := b.Put(ctx, name, text); err != nil {
		return refused("write", err)
	}
	in, err := b.Open(ctx, name)
	if err == nil {
		var got []byte
		got, err = io.ReadAll(io.LimitReader(in, 1<<10))
		_ = in.Close()
		if err == nil && string(got) != string(text) {
			err = errors.New("the storage does not give back what was written")
		}
	}
	if err != nil {
		return errors.Join(refused("read", err), b.Delete(ctx, name))
	}
	found, err := b.List(ctx, name)
	if err == nil && len(found) != 1 {
		err = errors.New("the storage does not list what was written")
	}
	if err == nil {
		_, err = b.Pendings(ctx, name)
	}
	if err != nil {
		return errors.Join(refused("list the files", err), b.Delete(ctx, name))
	}
	if err := b.Delete(ctx, name); err != nil {
		return refused("delete", err)
	}
	return nil
}

func refused(what string, err error) error {
	code := instance.CodeOf(err)
	if code != instance.CodeUnavailable {
		code = instance.CodeInvalid
	}
	return instance.Errorf(code, "VirtualFleet cannot %s there: %s", what, err)
}

type witnessed struct {
	About string `json:"about"`
	ID    string `json:"id"`
}

func identify(ctx context.Context, at shelf) (string, error) {
	in, err := at.open(ctx, witness)
	if errors.Is(err, fs.ErrNotExist) {
		return "", ErrNotMounted
	}
	if err != nil {
		return "", err
	}
	data, err := io.ReadAll(io.LimitReader(in, maxManifest))
	_ = in.Close()
	if err != nil {
		return "", err
	}
	var w witnessed
	if err := json.Unmarshal(data, &w); err != nil || w.ID == "" {
		return "", fmt.Errorf("%s in %s is damaged", witness, at)
	}
	return w.ID, nil
}
