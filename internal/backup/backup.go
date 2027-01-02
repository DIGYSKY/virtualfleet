// Package backup keeps copies of the instances in a directory of the node or in an S3
// storage, and reads them back (ADR-0035, ADR-0061). Each file is compressed with zstd,
// then encrypted with age: both tools can read it without VirtualFleet.
package backup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"filippo.io/age"
	"github.com/klauspost/compress/zstd"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/s3"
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
	tidyTimeout = 5 * time.Minute
	listAtOnce  = 8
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
	Files  PartKind = "files"  // the list of what the volumes have
	Export PartKind = "export" // what the instance gave of its data itself, just before
	Users  PartKind = "users"  // those of the database of this export, in JSON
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
	// Export tells how the one that was asked for went. It is nil without one.
	Export *Exported `json:"export,omitempty"`
}

// Exported is what became of an export.
type Exported struct {
	Database string `json:"database,omitempty"` // postgresql or mariadb, or empty for a command of the user
	Size     int64  `json:"size,omitempty"`     // before the compression
	Error    string `json:"error,omitempty"`    // why the backup has none
	NoUsers  string `json:"no_users,omitempty"` // why it has the data of a database, but not its users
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
	_, there := m.First(kind)
	return there
}

// First finds the first part of a kind.
func (m Manifest) First(kind PartKind) (Part, bool) {
	i := slices.IndexFunc(m.Parts, func(p Part) bool { return p.Kind == kind })
	if i < 0 {
		return Part{}, false
	}
	return m.Parts[i], true
}

// Destination holds backups.
type Destination struct{ at shelf }

// Prepare makes a destination of a place that exists, and returns its ID. One that
// already was a destination keeps its own. The place that comes back has what the storage
// told of itself. When known is true, the place must already be this destination.
func Prepare(ctx context.Context, p Place, id string, known bool) (Place, string, error) {
	if p.Bucket == nil {
		if err := checkDirectory(p.Path); err != nil {
			return p, "", err
		}
	} else {
		b := *p.Bucket
		var err error
		if b.Region, err = s3.New(b).Once().Region(ctx); err != nil { // someone waits for the answer
			return p, "", err
		}
		p.Bucket = &b
		if known {
			if _, err := At(ctx, p, id); err != nil {
				return p, "", err
			}
		}
		if err := (bucket{s3.New(b).Once(), b.String()}).try(ctx); err != nil {
			return p, "", err
		}
	}
	id, err := sign(ctx, p.shelf(), id)
	return p, id, err
}

// sign leaves the witness, unless there is one.
func sign(ctx context.Context, at shelf, id string) (string, error) {
	if known, err := identify(ctx, at); err == nil {
		return known, nil
	} else if !errors.Is(err, ErrNotMounted) {
		return "", err
	}
	text, err := json.MarshalIndent(witnessed{About: "VirtualFleet keeps backups here. Without this file, it would not write any more.", ID: id}, "", "  ")
	if err != nil {
		return "", err
	}
	if err := at.put(ctx, witness, append(text, '\n')); err != nil {
		return "", instance.Errorf(instance.CodeInvalid, "VirtualFleet cannot write in %s: %s", at, err)
	}
	return id, nil
}

func checkDirectory(dir string) error {
	info, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return instance.Errorf(instance.CodeInvalid, "the directory %s does not exist: create it, or mount the disk that has it", dir)
	}
	if err == nil && !info.IsDir() {
		return instance.Errorf(instance.CodeInvalid, "%s is not a directory", dir)
	}
	return err
}

// At opens the destination of a place, and makes sure that it is this one. It says at
// once that a storage does not answer.
func At(ctx context.Context, p Place, id string) (Destination, error) {
	at := p.shelf()
	quick := at
	if b, ok := at.(bucket); ok {
		b.Client = b.Once()
		quick = b
	}
	found, err := identify(ctx, quick)
	if p.Far() && errors.Is(err, ErrNotMounted) {
		return Destination{}, instance.Errorf(instance.CodeInvalid, "%s does not have the file %s, which VirtualFleet left there: was the bucket emptied?", at, witness)
	}
	if err != nil {
		return Destination{}, err
	}
	if found != id {
		return Destination{}, fmt.Errorf("%s has the backups of another destination: is the right disk mounted?", at)
	}
	return Destination{at}, nil
}

// Browse opens a destination that VirtualFleet does not know, to get back what it has.
func Browse(ctx context.Context, p Place) (Destination, error) {
	if p.Bucket != nil {
		b := *p.Bucket
		var err error
		if b.Region, err = s3.New(b).Once().Region(ctx); err != nil {
			return Destination{}, err
		}
		p.Bucket = &b
	}
	id, err := identify(ctx, p.shelf())
	if errors.Is(err, ErrNotMounted) {
		return Destination{}, instance.Errorf(instance.CodeNotFound, "VirtualFleet never saved anything in %s", p.shelf())
	}
	if err != nil {
		return Destination{}, err
	}
	return At(ctx, p, id)
}

// Temporary is a directory of the node that holds a backup on its way to another place.
func Temporary(dir string) Destination { return Destination{directory(dir)} }

var validID = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// place names a backup in the destination. It never leaves it.
func place(owner, id string) (string, error) {
	if !isPlace(owner, id) {
		return "", fmt.Errorf("invalid backup %s/%s", owner, id)
	}
	return path.Join(owner, id), nil
}

// Writer makes one backup.
type Writer struct {
	at      shelf
	place   string
	key     Key
	parts   []Part
	written atomic.Int64
}

// Begin starts a backup. What an interrupted attempt left is deleted.
func (d Destination) Begin(ctx context.Context, owner, id string, key Key) (*Writer, error) {
	at, err := place(owner, id)
	if err != nil {
		return nil, err
	}
	if ended, err := d.at.has(ctx, path.Join(at, manifestFile)); err != nil {
		return nil, err
	} else if ended {
		return nil, fmt.Errorf("the backup %s already exists", id)
	}
	if err := d.at.clear(ctx, at); err != nil {
		return nil, err
	}
	return &Writer{at: d.at, place: at, key: key}, nil
}

// Written counts the bytes received so far, before the compression.
func (w *Writer) Written() int64 { return w.written.Load() }

// Put writes one part, whose content fill gives.
func (w *Writer) Put(ctx context.Context, part Part, fill func(io.Writer) error) error {
	part.File = fmt.Sprintf("%d-%s", len(w.parts), part.Kind)
	return w.store(ctx, part.File, func(to io.Writer) error {
		stored := &counter{to: to}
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
		part.Size, part.Stored, part.Sum = in.count, stored.count, hex.EncodeToString(sum.Sum(nil))
		w.parts = append(w.parts, part)
		return nil
	})
}

// store writes one file, that fill gives.
func (w *Writer) store(ctx context.Context, name string, fill func(io.Writer) error) error {
	file, err := w.at.create(ctx, path.Join(w.place, name+extension))
	if err != nil {
		return err
	}
	if err := fill(file); err != nil {
		after, cancel := afterwards(ctx)
		defer cancel()
		return errors.Join(err, file.Abandon(after))
	}
	if err := file.Commit(ctx); err != nil {
		after, cancel := afterwards(ctx)
		defer cancel()
		_ = file.Abandon(after)
		return err
	}
	return nil
}

// afterwards is for what must be tidied even when nobody waits any more.
func afterwards(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), tidyTimeout)
}

// Finish writes the manifest: only then does the backup count.
func (w *Writer) Finish(ctx context.Context, m Manifest) (Manifest, error) {
	m.Format, m.Parts = format, w.parts
	data, err := json.Marshal(m)
	if err != nil {
		return m, err
	}
	var sealed bytes.Buffer
	out, err := age.Encrypt(&sealed, w.key.identity.Recipient())
	if err != nil {
		return m, err
	}
	if _, err := out.Write(data); err != nil {
		return m, err
	}
	if err := out.Close(); err != nil {
		return m, err
	}
	return m, w.at.put(ctx, path.Join(w.place, manifestFile), sealed.Bytes())
}

// Abandon deletes what was written, even when nobody waits any more.
func (w *Writer) Abandon(ctx context.Context) error {
	ctx, cancel := afterwards(ctx)
	defer cancel()
	return w.at.remove(ctx, w.place)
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

	at    shelf
	place string
	key   Key
}

// Open reads the manifest of a backup.
func (d Destination) Open(ctx context.Context, owner, id string, key Key) (*Archive, error) {
	at, err := place(owner, id)
	if err != nil {
		return nil, err
	}
	file, err := d.at.open(ctx, path.Join(at, manifestFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, instance.Errorf(instance.CodeNotFound, "the files of this backup are no longer in %s", d.at)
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
	a := &Archive{at: d.at, place: at, key: key}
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

func (a *Archive) file(ctx context.Context, p Part) (io.ReadCloser, error) {
	if p.File == "" || path.Base(p.File) != p.File {
		return nil, fmt.Errorf("invalid file %q", p.File)
	}
	return a.at.open(ctx, path.Join(a.place, p.File+extension))
}

// Part opens a file of the backup. The end of the file only comes if everything
// was right.
func (a *Archive) Part(ctx context.Context, p Part) (io.ReadCloser, error) {
	file, err := a.file(ctx, p)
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

// Raw gives a file of the backup as it is kept, compressed and encrypted.
func (a *Archive) Raw(ctx context.Context, p Part, to io.Writer) error {
	file, err := a.file(ctx, p)
	if err != nil {
		return err
	}
	_, err = io.Copy(&counter{to: to, ctx: ctx}, file)
	return errors.Join(err, file.Close())
}

// ErrSource means that a copy failed because of the backup that was read, and not of the
// place where it was going.
var ErrSource = errors.New("the first backup cannot be read")

// Copying says how to copy a backup.
type Copying struct {
	ID      string                     // of the new backup
	Began   func(written func() int64) // may be nil
	Through func(io.Writer) io.Writer  // what is written goes through it, unless it is nil
}

// CopyTo gives another destination a backup of its own, with the same data. They are read
// to their end on the way: what is damaged is not copied.
func (a *Archive) CopyTo(ctx context.Context, to Destination, c Copying) (Manifest, error) {
	w, err := to.Begin(ctx, a.InstanceID, c.ID, a.key)
	if err != nil {
		return Manifest{}, err
	}
	if c.Began != nil {
		c.Began(w.Written)
	}
	for _, p := range a.Parts {
		err := w.store(ctx, p.File, func(out io.Writer) error {
			if c.Through != nil {
				out = c.Through(out)
			}
			return a.pour(ctx, p, out, &w.written)
		})
		if err != nil {
			return Manifest{}, errors.Join(err, w.Abandon(ctx))
		}
		w.parts = append(w.parts, p)
	}
	m := a.Manifest
	m.ID = c.ID
	if m, err = w.Finish(ctx, m); err != nil {
		return m, errors.Join(err, w.Abandon(ctx))
	}
	return m, nil
}

// pour copies a file as it is, and checks what it holds at the same time.
func (a *Archive) pour(ctx context.Context, p Part, to io.Writer, total *atomic.Int64) error {
	file, err := a.file(ctx, p)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrSource, err)
	}
	out := &counter{to: to, ctx: ctx}
	// The writer keeps its own failure: the reader only knows that something went wrong.
	kept := &keepError{to: out}
	source := func(err error) error {
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case kept.err != nil:
			return kept.err
		}
		return fmt.Errorf("%w: %w", ErrSource, err)
	}
	tee := io.TeeReader(file, kept)
	in, err := Unseal(tee, a.key)
	if err != nil {
		_ = file.Close()
		return source(err)
	}
	content := &checked{ctx: ctx, in: in, file: file, sum: sha256.New(), part: p}
	defer func() { _ = content.Close() }()
	if _, err := io.Copy(&counter{to: io.Discard, total: total}, content); err != nil {
		return source(err)
	}
	if _, err := io.Copy(io.Discard, tee); err != nil { // what the reader did not need
		return source(err)
	}
	if out.count != p.Stored {
		return source(fmt.Errorf("%s has %d bytes instead of %d", p.File, out.count, p.Stored))
	}
	return nil
}

type keepError struct {
	to  io.Writer
	err error
}

func (k *keepError) Write(p []byte) (int, error) {
	n, err := k.to.Write(p)
	if err != nil {
		k.err = err
	}
	return n, err
}

// Verify reads every file to its end. read is told how much was read, and may be nil.
func (a *Archive) Verify(ctx context.Context, read func(bytes int64)) error {
	var total atomic.Int64
	for _, p := range a.Parts {
		in, err := a.Part(ctx, p)
		if err != nil {
			return damaged(err)
		}
		_, err = io.Copy(&counter{to: io.Discard, total: &total, tell: read}, in)
		_ = in.Close()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return damaged(err)
		}
	}
	return nil
}

// damaged says so, unless the storage only did not answer.
func damaged(err error) error {
	if instance.CodeOf(err) == instance.CodeUnavailable {
		return err
	}
	return fmt.Errorf("the backup is damaged: %w", err)
}

// Delete deletes a backup. One that is not there is already deleted.
func (d Destination) Delete(ctx context.Context, owner, id string) error {
	at, err := place(owner, id)
	if err != nil {
		return err
	}
	return d.at.remove(ctx, at)
}

// List reads every backup of the destination. Those that cannot be read are told
// apart: another key, or damaged.
func (d Destination) List(ctx context.Context, key Key) (found []Manifest, unreadable int, err error) {
	return d.list(ctx, "", key)
}

// States reads the backups of the state of VirtualFleet only.
func (d Destination) States(ctx context.Context, key Key) (found []Manifest, unreadable int, err error) {
	return d.list(ctx, StateOwner+"/", key)
}

func (d Destination) list(ctx context.Context, prefix string, key Key) (found []Manifest, unreadable int, err error) {
	places, err := d.at.places(ctx)
	if err != nil {
		return nil, 0, err
	}
	places = slices.DeleteFunc(places, func(at string) bool { return !strings.HasPrefix(at, prefix) })
	read := make([]*Archive, len(places))
	errs := make([]error, len(places))
	turns := make(chan struct{}, listAtOnce)
	var wg sync.WaitGroup
	for n, at := range places {
		turns <- struct{}{}
		wg.Go(func() {
			defer func() { <-turns }()
			owner, id := path.Split(at)
			read[n], errs[n] = d.Open(ctx, path.Clean(owner), id, key)
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	for n, a := range read {
		if instance.CodeOf(errs[n]) == instance.CodeUnavailable {
			return nil, 0, errs[n] // this says nothing of the backup
		}
		if errs[n] != nil {
			unreadable++
			continue
		}
		found = append(found, a.Manifest)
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
