// Package backup keeps copies of the instances in a directory of the node, and
// reads them back (ADR-0035). Each file is compressed with zstd, then encrypted
// with age: both tools can read it without VirtualFleet.
package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"filippo.io/age"
	"github.com/klauspost/compress/zstd"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	// witness says that a directory is really the one that was chosen, and not the
	// empty one where a disk or a NAS should be mounted.
	witness = "virtualfleet-backups.json"

	manifestFile = "manifest.age"
	extension    = ".zst.age"
	format       = 1

	// StateOwner takes the place of an instance for the state of VirtualFleet itself.
	StateOwner = "virtualfleet-state"

	maxManifest = 16 << 20
)

// ErrNotMounted means that the witness is missing.
var ErrNotMounted = errors.New("this directory is not the one that VirtualFleet prepared for the backups: the disk or the NAS is probably not mounted")

// Key encrypts the backups, and opens them.
type Key struct{ identity *age.HybridIdentity }

// NewKey makes a key.
func NewKey() (Key, error) {
	identity, err := age.GenerateHybridIdentity()
	return Key{identity}, err
}

// ParseKey reads a key as String gives it, or a file of the age tool.
func ParseKey(text string) (Key, error) {
	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		identity, err := age.ParseHybridIdentity(line)
		if err != nil {
			return Key{}, errors.New("this is not a key of the backups: it starts with AGE-SECRET-KEY-PQ-1")
		}
		return Key{identity}, nil
	}
	return Key{}, errors.New("there is no key there")
}

// String gives the secret.
func (k Key) String() string { return k.identity.String() }

// Name tells a key from the others, and is no secret.
func (k Key) Name() string {
	sum := sha256.Sum256([]byte(k.identity.Recipient().String()))
	return hex.EncodeToString(sum[:8])
}

// Consistency says what the data of a backup look like for a program.
type Consistency string

// The consistencies, from the best to the worst.
const (
	Clean  Consistency = "clean"  // the instance was stopped
	Frozen Consistency = "frozen" // the guest agent had written everything to the disks
	Crash  Consistency = "crash"  // as after a power cut
	Live   Consistency = "live"   // the files may come from different moments
)

// PartKind is what a file of a backup holds.
type PartKind string

// The kinds of parts.
const (
	Disk   PartKind = "disk"   // a qcow2 image
	Volume PartKind = "volume" // a tar archive, whose files are all under one directory
	Image  PartKind = "image"  // what docker save writes
	State  PartKind = "state"  // of VirtualFleet, a tar archive
)

// Part is one file of a backup.
type Part struct {
	File string   `json:"file"`
	Kind PartKind `json:"kind"`
	// Name is the one of the disk, empty for the first one, or of the volume. It is
	// empty for a volume that has none, which only Path tells.
	Name     string `json:"name,omitempty"`
	Path     string `json:"path,omitempty"`     // where the container has the volume
	Capacity int64  `json:"capacity,omitempty"` // of a disk
	Size     int64  `json:"size"`               // before the compression
	Stored   int64  `json:"stored"`
	Sum      string `json:"sum"` // SHA-256, before the compression
}

// Manifest describes a backup.
type Manifest struct {
	Format      int           `json:"format"`
	ID          string        `json:"id"`
	CreatedAt   time.Time     `json:"created_at"`
	Version     string        `json:"version,omitempty"` // of VirtualFleet
	InstanceID  string        `json:"instance_id"`
	Name        string        `json:"name"`
	Kind        instance.Kind `json:"kind,omitempty"`
	Group       string        `json:"group,omitempty"`
	Spec        instance.Spec `json:"spec"`
	Consistency Consistency   `json:"consistency,omitempty"`
	Parts       []Part        `json:"parts"`
	// Warnings say what the backup does not have.
	Warnings []string `json:"warnings,omitempty"`
}

// Stored is the room that the backup takes.
func (m Manifest) Stored() int64 {
	var out int64
	for _, p := range m.Parts {
		out += p.Stored
	}
	return out
}

// Has says whether the backup has a kind of part.
func (m Manifest) Has(kind PartKind) bool {
	return slices.ContainsFunc(m.Parts, func(p Part) bool { return p.Kind == kind })
}

// Destination is a directory that holds backups.
type Destination struct{ dir string }

type witnessed struct {
	About string `json:"about"`
	ID    string `json:"id"`
}

// Prepare makes a destination of a directory that exists, and returns its ID. One
// that already was a destination keeps its own.
func Prepare(dir, id string) (string, error) {
	info, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return "", instance.Errorf(instance.CodeInvalid, "the directory %s does not exist: create it, or mount the disk that has it", dir)
	}
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", instance.Errorf(instance.CodeInvalid, "%s is not a directory", dir)
	}
	if known, err := identify(dir); err == nil {
		return known, nil
	} else if !errors.Is(err, ErrNotMounted) {
		return "", err
	}
	text, err := json.MarshalIndent(witnessed{About: "VirtualFleet keeps backups here. Without this file, it would not write any more.", ID: id}, "", "  ")
	if err != nil {
		return "", err
	}
	if err := writeFile(filepath.Join(dir, witness), append(text, '\n')); err != nil {
		return "", instance.Errorf(instance.CodeInvalid, "VirtualFleet cannot write in %s: %s", dir, err)
	}
	return id, nil
}

func identify(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, witness)) //nolint:gosec // the administrator chose the directory
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrNotMounted
	}
	if err != nil {
		return "", err
	}
	var w witnessed
	if err := json.Unmarshal(data, &w); err != nil || w.ID == "" {
		return "", fmt.Errorf("%s is damaged", filepath.Join(dir, witness))
	}
	return w.ID, nil
}

// At opens the destination of a directory, and makes sure that it is this one.
func At(dir, id string) (Destination, error) {
	found, err := identify(dir)
	if err != nil {
		return Destination{}, err
	}
	if found != id {
		return Destination{}, fmt.Errorf("%s has the backups of another destination: is the right disk mounted?", dir)
	}
	return Destination{dir}, nil
}

var validID = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// place gives the directory of a backup. It never leaves the destination.
func (d Destination) place(owner, id string) (string, error) {
	if !validID.MatchString(id) || owner != StateOwner && !validID.MatchString(owner) {
		return "", fmt.Errorf("invalid backup %s/%s", owner, id)
	}
	return filepath.Join(d.dir, owner, id), nil
}

// Writer makes one backup.
type Writer struct {
	dir     string
	key     Key
	parts   []Part
	written atomic.Int64
}

// Begin starts a backup. What an interrupted attempt left is deleted.
func (d Destination) Begin(owner, id string, key Key) (*Writer, error) {
	dir, err := d.place(owner, id)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(filepath.Join(dir, manifestFile)); err == nil {
		return nil, fmt.Errorf("the backup %s already exists", id)
	}
	if err := os.RemoveAll(dir); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &Writer{dir: dir, key: key}, nil
}

// Written counts the bytes received so far, before the compression.
func (w *Writer) Written() int64 { return w.written.Load() }

// Put writes one part, whose content fill gives.
func (w *Writer) Put(ctx context.Context, part Part, fill func(io.Writer) error) (err error) {
	part.File = fmt.Sprintf("%d-%s", len(w.parts), part.Kind)
	file, err := os.OpenFile(filepath.Join(w.dir, part.File+extension), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if failed := file.Close(); err == nil {
			err = failed // a network share may only say now that it is full
		}
	}()
	stored := &counter{to: file}
	out, err := Seal(stored, w.key)
	if err != nil {
		return err
	}
	sum := sha256.New()
	in := &counter{to: io.MultiWriter(out, sum), ctx: ctx, total: &w.written}
	if err := fill(in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	part.Size, part.Stored, part.Sum = in.count, stored.count, hex.EncodeToString(sum.Sum(nil))
	w.parts = append(w.parts, part)
	return nil
}

// Finish writes the manifest: only then does the backup count.
func (w *Writer) Finish(m Manifest) (Manifest, error) {
	m.Format, m.Parts = format, w.parts
	data, err := json.Marshal(m)
	if err != nil {
		return m, err
	}
	partial := filepath.Join(w.dir, "partial")
	file, err := os.OpenFile(partial, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // in the destination
	if err != nil {
		return m, err
	}
	out, err := age.Encrypt(file, w.key.identity.Recipient())
	if err == nil {
		if _, err = out.Write(data); err == nil {
			err = out.Close()
		}
	}
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return m, err
	}
	if err := os.Rename(partial, filepath.Join(w.dir, manifestFile)); err != nil {
		return m, err
	}
	return m, syncDir(w.dir)
}

// Abandon deletes what was written.
func (w *Writer) Abandon() error {
	return errors.Join(os.RemoveAll(w.dir), removeEmpty(filepath.Dir(w.dir)))
}

// Seal compresses then encrypts what is written to it. It must be closed.
func Seal(to io.Writer, key Key) (io.WriteCloser, error) {
	locked, err := age.Encrypt(to, key.identity.Recipient())
	if err != nil {
		return nil, err
	}
	small, err := zstd.NewWriter(locked, zstd.WithEncoderConcurrency(2))
	if err != nil {
		return nil, err
	}
	return &sealer{small, locked}, nil
}

type sealer struct {
	*zstd.Encoder

	locked io.WriteCloser
}

func (s *sealer) Close() error {
	if err := s.Encoder.Close(); err != nil {
		return err
	}
	return s.locked.Close()
}

// Unseal reads what Seal wrote.
func Unseal(from io.Reader, key Key) (io.ReadCloser, error) {
	plain, err := age.Decrypt(from, key.identity)
	var other *age.NoIdentityMatchError
	if errors.As(err, &other) {
		return nil, errors.New("this backup was encrypted with another key")
	}
	if err != nil {
		return nil, fmt.Errorf("this file is damaged, or is not a backup: %w", err)
	}
	out, err := zstd.NewReader(plain)
	if err != nil {
		return nil, err
	}
	return out.IOReadCloser(), nil
}

// Archive is a backup that ended well.
type Archive struct {
	Manifest

	dir string
	key Key
}

// Open reads the manifest of a backup.
func (d Destination) Open(owner, id string, key Key) (*Archive, error) {
	dir, err := d.place(owner, id)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(filepath.Join(dir, manifestFile)) //nolint:gosec // in the destination
	if errors.Is(err, os.ErrNotExist) {
		return nil, instance.Errorf(instance.CodeNotFound, "the files of this backup are no longer in %s", d.dir)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	plain, err := age.Decrypt(file, key.identity)
	var other *age.NoIdentityMatchError
	if errors.As(err, &other) {
		return nil, errors.New("this backup was encrypted with another key")
	}
	var data []byte
	if err == nil {
		data, err = io.ReadAll(io.LimitReader(plain, maxManifest))
	}
	a := &Archive{dir: dir, key: key}
	if err == nil {
		err = json.Unmarshal(data, &a.Manifest)
	}
	if err != nil {
		return nil, fmt.Errorf("the manifest of this backup is damaged: %w", err)
	}
	if a.Format > format {
		return nil, errors.New("a newer version of VirtualFleet made this backup")
	}
	if a.ID != id || a.InstanceID != owner {
		return nil, errors.New("this backup has the manifest of another one")
	}
	return a, nil
}

// Part opens a file of the backup. The end of the file only comes if everything
// was right.
func (a *Archive) Part(ctx context.Context, p Part) (io.ReadCloser, error) {
	if p.File == "" || filepath.Base(p.File) != p.File {
		return nil, fmt.Errorf("invalid file %q", p.File)
	}
	file, err := os.Open(filepath.Join(a.dir, p.File+extension)) //nolint:gosec // checked above
	if err != nil {
		return nil, err
	}
	in, err := Unseal(file, a.key)
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	return &checked{ctx: ctx, in: in, file: file, sum: sha256.New(), part: p}, nil
}

// Verify reads every file to its end. read is told how much was read, and may be nil.
func (a *Archive) Verify(ctx context.Context, read func(bytes int64)) error {
	var total atomic.Int64
	for _, p := range a.Parts {
		in, err := a.Part(ctx, p)
		if err != nil {
			return fmt.Errorf("the backup is damaged: %w", err)
		}
		_, err = io.Copy(&counter{to: io.Discard, total: &total, tell: read}, in)
		_ = in.Close()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return fmt.Errorf("the backup is damaged: %w", err)
		}
	}
	return nil
}

// Delete deletes a backup. One that is not there is already deleted.
func (d Destination) Delete(owner, id string) error {
	dir, err := d.place(owner, id)
	if err != nil {
		return err
	}
	// First: what is left of a deletion that stops halfway is no longer a backup.
	if err := os.Remove(filepath.Join(dir, manifestFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return errors.Join(os.RemoveAll(dir), removeEmpty(filepath.Dir(dir)))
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

// List reads every backup of the destination. Those that cannot be read are told
// apart: another key, or damaged.
func (d Destination) List(ctx context.Context, key Key) (found []Manifest, unreadable int, err error) {
	owners, err := os.ReadDir(d.dir)
	if err != nil {
		return nil, 0, err
	}
	for _, owner := range owners {
		if !owner.IsDir() || owner.Name() != StateOwner && !validID.MatchString(owner.Name()) {
			continue
		}
		list, err := os.ReadDir(filepath.Join(d.dir, owner.Name()))
		if err != nil {
			return nil, 0, err
		}
		for _, one := range list {
			if err := ctx.Err(); err != nil {
				return nil, 0, err
			}
			if _, err := os.Stat(filepath.Join(d.dir, owner.Name(), one.Name(), manifestFile)); err != nil || !validID.MatchString(one.Name()) {
				continue // interrupted
			}
			a, err := d.Open(owner.Name(), one.Name(), key)
			if err != nil {
				unreadable++
				continue
			}
			found = append(found, a.Manifest)
		}
	}
	return found, unreadable, nil
}

// checked compares what it reads with the manifest.
type checked struct {
	ctx  context.Context //nolint:containedctx // an io.Reader has no other way
	in   io.ReadCloser
	file io.Closer
	sum  hash.Hash
	size int64
	part Part
}

func (c *checked) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := c.in.Read(p)
	c.sum.Write(p[:n])
	c.size += int64(n)
	if errors.Is(err, io.EOF) && (c.size != c.part.Size || hex.EncodeToString(c.sum.Sum(nil)) != c.part.Sum) {
		return n, fmt.Errorf("%s does not hold what was written", c.part.File)
	}
	return n, err
}

func (c *checked) Close() error { return errors.Join(c.in.Close(), c.file.Close()) }

// counter counts what goes through it, and stops when nobody waits any more.
type counter struct {
	to    io.Writer
	ctx   context.Context //nolint:containedctx // an io.Writer has no other way
	count int64
	total *atomic.Int64
	tell  func(int64)
}

func (c *counter) Write(p []byte) (int, error) {
	if c.ctx != nil && c.ctx.Err() != nil {
		return 0, c.ctx.Err()
	}
	n, err := c.to.Write(p)
	c.count += int64(n)
	if c.total != nil {
		now := c.total.Add(int64(n))
		if c.tell != nil {
			c.tell(now)
		}
	}
	return n, err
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
