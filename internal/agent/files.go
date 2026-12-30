package agent

import (
	"archive/tar"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	keptLists = 8
	keptFor   = time.Hour // since someone last looked at it
	maxFiles  = 2000      // of a directory
)

// ListState says whether the files of a backup are known.
type ListState string

// The states of a list.
const (
	ListReady   ListState = "ready"
	ListUnread  ListState = "unread"  // the backup has no list, and must be read to its end
	ListReading ListState = "reading" // which goes on
)

// Files is what a directory of a backup has. The paths are those of the container.
type Files struct {
	State ListState `json:"state"`
	Size  int64     `json:"size,omitempty"` // to read before the list is ready
	Read  int64     `json:"read,omitempty"`
	Path  string    `json:"path"`
	Items []File    `json:"items,omitempty"` // the directories first
	Total int       `json:"total,omitempty"` // more than the items when there are too many
}

// File is one of them.
type File struct {
	Path     string          `json:"path"`
	Kind     backup.FileKind `json:"kind"`
	Size     int64           `json:"size"`
	Modified time.Time       `json:"modified"`
	Target   string          `json:"target,omitempty"`
}

// listing is the list of the files of a backup. It stays on the node for a while, in a file
// that has no name any more: nothing is left of it when the server stops.
type listing struct {
	done   chan struct{}
	file   *os.File
	stored int64
	key    backup.Key
	err    error
	read   atomic.Int64
	used   time.Time
}

type listings struct {
	sync.Mutex
	byID map[string]*listing
}

// spool makes a file of the node that only an open program knows.
func (l *Local) spool() (*os.File, error) {
	if l.Transfers != "" {
		if err := os.MkdirAll(l.Transfers, 0o700); err != nil {
			return nil, err
		}
	}
	f, err := os.CreateTemp(l.Transfers, "files-")
	if err != nil {
		return nil, err
	}
	if err := os.Remove(f.Name()); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return f, nil
}

// write fills a list. It is sealed like a backup: the names of files are data too.
func (n *listing) write(fill func(io.Writer) error) error {
	out, err := backup.Seal(n.file, n.key)
	if err != nil {
		return err
	}
	if err := errors.Join(fill(out), out.Close()); err != nil {
		return err
	}
	n.stored, err = n.file.Seek(0, io.SeekCurrent)
	return err
}

func (n *listing) open() (io.ReadCloser, error) {
	return backup.Unseal(io.NewSectionReader(n.file, 0, n.stored), n.key)
}

// see gives each file of the list that the container could see: a volume hides what another
// one has under it.
func (n *listing) see(volumes []backup.Part, look func(volume backup.Part, f backup.File) error) error {
	in, err := n.open()
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	return backup.ReadList(in, func(at string, f backup.File) error {
		v, _, found := volumeOf(volumes, path.Join(at, f.Path))
		if !found || v.Path != at {
			return nil
		}
		return look(v, f)
	})
}

// volumeOf finds the volume that has a path of the container, and the path in it.
func volumeOf(volumes []backup.Part, at string) (v backup.Part, inside string, found bool) {
	for _, p := range volumes {
		if p.Kind != backup.Volume || found && len(p.Path) <= len(v.Path) {
			continue
		}
		if in, under := below(p.Path, at); under {
			v, inside, found = p, in, true
		}
	}
	return v, inside, found
}

// below gives the path of what is in a directory, or is that directory.
func below(dir, at string) (string, bool) {
	if at == dir {
		return "", true
	}
	return strings.CutPrefix(at, strings.TrimSuffix(dir, "/")+"/")
}

// listed gives the list of a backup. Without wait, one that must be read to its end is only
// begun, when start says so: it is not done yet, and nil when nobody began it.
func (l *Local) listed(ctx context.Context, from Archive, a *backup.Archive, start, wait bool) (*listing, error) {
	id := from.ID + "@" + from.Vault.ID
	l.lists.Lock()
	n := l.lists.byID[id]
	far := !a.Has(backup.Files) // it takes a while
	if n == nil {
		if far && !start && !wait {
			l.lists.Unlock()
			return nil, nil //nolint:nilnil // there is none yet
		}
		key, err := backup.ParseKey(from.Vault.Key)
		if err != nil {
			l.lists.Unlock()
			return nil, err
		}
		n = &listing{done: make(chan struct{}), key: key}
		l.forgetLists()
		if l.lists.byID == nil {
			l.lists.byID = map[string]*listing{}
		}
		l.lists.byID[id] = n
		go func(ctx context.Context) { // it goes on for the next request
			defer close(n.done)
			if n.file, n.err = l.spool(); n.err == nil {
				n.err = n.write(func(to io.Writer) error { return a.List(ctx, to, &n.read) })
			}
		}(context.WithoutCancel(ctx))
	}
	n.used = time.Now()
	l.lists.Unlock()

	if !far || wait {
		select {
		case <-n.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	select {
	case <-n.done:
	default:
		return n, nil
	}
	if n.err != nil { // the next request tries again
		l.lists.Lock()
		if l.lists.byID[id] == n {
			delete(l.lists.byID, id)
		}
		l.lists.Unlock()
		return nil, n.err
	}
	return n, nil
}

func (n *listing) isDone() bool {
	select {
	case <-n.done:
		return true
	default:
		return false
	}
}

// forgetLists makes room for one more. Its files are closed once nobody reads them any
// more, by the garbage collector.
func (l *Local) forgetLists() {
	oldest := ""
	for id, n := range l.lists.byID {
		if !n.isDone() {
			continue
		}
		if time.Since(n.used) > keptFor {
			delete(l.lists.byID, id)
			continue
		}
		if oldest == "" || n.used.Before(l.lists.byID[oldest].used) {
			oldest = id
		}
	}
	if len(l.lists.byID) >= keptLists && oldest != "" {
		delete(l.lists.byID, oldest)
	}
}

func cleanPath(at string) string { return path.Clean("/" + at) }

// BrowseArchive implements Agent.
func (l *Local) BrowseArchive(ctx context.Context, from Archive, at string, start bool) (Files, error) {
	at = cleanPath(at)
	out := Files{State: ListReady, Path: at}
	a, err := from.open(ctx)
	if err != nil {
		return out, err
	}
	if !a.Has(backup.Volume) {
		return out, instance.Errorf(instance.CodeInvalid, "this backup has no volume of a container, and only their files can be reached one by one")
	}
	n, err := l.listed(ctx, from, a, start, false)
	if err != nil {
		return out, err
	}
	if n == nil || !n.isDone() {
		out.State = ListUnread
		for _, p := range a.Parts {
			if p.Kind == backup.Volume {
				out.Size += p.Size
			}
		}
		if n != nil {
			out.State, out.Read = ListReading, n.read.Load()
		}
		return out, nil
	}
	return out, l.browse(n, a.Parts, &out)
}

func (l *Local) browse(n *listing, volumes []backup.Part, out *Files) error {
	if _, _, found := volumeOf(volumes, out.Path); !found { // above the volumes
		for _, p := range volumes {
			if _, under := below(out.Path, p.Path); under && p.Kind == backup.Volume {
				out.Items = append(out.Items, File{Path: p.Path, Kind: backup.Directory})
			}
		}
		if len(out.Items) == 0 {
			return noFile(out.Path)
		}
		out.sort()
		return nil
	}
	there := false
	err := n.see(volumes, func(v backup.Part, f backup.File) error {
		full := path.Join(v.Path, f.Path)
		if full == out.Path {
			if there = true; f.Kind != backup.Directory {
				return instance.Errorf(instance.CodeInvalid, "%s is not a directory", full)
			}
			return nil
		}
		if path.Dir(full) == out.Path {
			out.Items = append(out.Items, inContainer(v, f))
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !there && len(out.Items) == 0 {
		return noFile(out.Path)
	}
	out.sort()
	return nil
}

func inContainer(v backup.Part, f backup.File) File {
	out := File{Path: path.Join(v.Path, f.Path), Kind: f.Kind, Size: f.Size, Modified: time.Unix(f.Modified, 0).UTC(), Target: f.Target}
	if f.Kind == backup.HardLink {
		out.Target = path.Join(v.Path, f.Target)
	}
	return out
}

func (f *Files) sort() {
	slices.SortFunc(f.Items, func(a, b File) int {
		if first := a.Kind == backup.Directory; first != (b.Kind == backup.Directory) {
			return map[bool]int{true: -1, false: 1}[first]
		}
		return cmp.Compare(a.Path, b.Path)
	})
	if f.Total = len(f.Items); f.Total > maxFiles {
		f.Items = f.Items[:maxFiles]
	}
}

func noFile(at string) error {
	return instance.Errorf(instance.CodeNotFound, "this backup has nothing at %s", at)
}

// picked is what someone wants of a backup.
type picked struct {
	volume backup.Part
	file   backup.File
	// source is where its content is, when it is a hard link.
	source string
	// others are the files out of the directory that a hard link in it needs, with the
	// first link that takes their place.
	others map[string]string
}

// pick finds a file or a directory in the list of a backup.
func (n *listing) pick(volumes []backup.Part, at string) (picked, error) {
	at = cleanPath(at)
	var out picked
	v, root, found := volumeOf(volumes, at)
	if !found {
		return out, noFile(at)
	}
	out.volume, found = v, false
	out.others = map[string]string{}
	err := n.see(volumes, func(in backup.Part, f backup.File) error {
		if in.Path != v.Path {
			return nil
		}
		if f.Path == root {
			out.file, found = f, true
		}
		if _, under := within(root, f.Path); under && f.Path != root && f.Kind == backup.HardLink {
			if _, both := within(root, f.Target); !both && out.others[f.Target] == "" {
				out.others[f.Target] = f.Path
			}
		}
		return nil
	})
	switch {
	case err != nil:
		return out, err
	case !found:
		return out, noFile(at)
	case out.file.Kind == backup.SymbolicOne:
		return out, instance.Errorf(instance.CodeInvalid, "%s is a link to %s: choose that one instead", at, out.file.Target)
	case out.file.Kind == backup.SpecialFile:
		return out, instance.Errorf(instance.CodeInvalid, "%s is a socket, a pipe or a device: it holds nothing", at)
	}
	out.source = root
	if out.file.Kind == backup.HardLink {
		out.source = out.file.Target
	}
	return out, nil
}

// within is below, for the paths of a volume: all is in its own directory.
func within(dir, at string) (string, bool) {
	if dir == "" {
		return at, true
	}
	return below(dir, at)
}

// one gives the content of a file.
func (p picked) one(volume io.Reader, take func(h *tar.Header, content io.Reader) error) error {
	found := false
	err := backup.WalkVolume(volume, func(f backup.File, h *tar.Header, content io.Reader) (bool, error) {
		if f.Path != p.source || f.Kind != backup.RegularFile {
			return true, nil
		}
		found = true
		return false, take(h, content)
	})
	if err == nil && !found {
		err = noFile(path.Join(p.volume.Path, p.file.Path))
	}
	return err
}

// copyTo writes what was chosen in an archive, where name says. there tells the directories
// that already exist where it goes: they stay as they are, and those that are missing above
// come too. It may be nil.
func (p picked) copyTo(volume io.Reader, to io.Writer, name func(inVolume string) string, there func(dir string) (bool, error)) error {
	out := tar.NewWriter(to)
	add := func(h *tar.Header, at string, content io.Reader) error {
		next := *h
		if next.Name = name(at); h.Typeflag == tar.TypeDir {
			next.Name = strings.TrimSuffix(next.Name, "/") + "/"
		}
		if err := out.WriteHeader(&next); err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg {
			return nil
		}
		_, err := io.Copy(out, content)
		return err
	}
	directory := func(h *tar.Header, at string) error {
		if there != nil {
			if at == "" {
				return nil
			}
			if known, err := there(at); err != nil || known {
				return err
			}
		}
		return add(h, at, nil)
	}
	root, entered := p.file.Path, false
	err := backup.WalkVolume(volume, func(f backup.File, h *tar.Header, content io.Reader) (bool, error) {
		if link := p.others[f.Path]; link != "" { // comes before the directory
			return true, add(h, link, content)
		}
		if p.file.Kind != backup.Directory && f.Path == p.source {
			entered = true
			return false, add(h, root, content)
		}
		if _, under := within(root, f.Path); !under {
			if _, above := within(f.Path, root); above && f.Kind == backup.Directory && there != nil {
				return true, directory(h, f.Path)
			}
			return !entered || p.file.Kind != backup.Directory, nil // what is in a directory comes at once
		}
		if p.file.Kind != backup.Directory {
			return true, nil // the link itself
		}
		entered = true
		switch f.Kind {
		case backup.Directory:
			return true, directory(h, f.Path)
		case backup.HardLink:
			first := cmp.Or(p.others[f.Target], f.Target)
			if first == f.Path {
				return true, nil // its content is there already
			}
			linked := *h
			linked.Linkname = name(first)
			return true, add(&linked, f.Path, nil)
		}
		return true, add(h, f.Path, content)
	})
	if err == nil && !entered {
		err = noFile(path.Join(p.volume.Path, root))
	}
	return errors.Join(err, out.Close())
}

// ReadFiles implements Agent.
func (l *Local) ReadFiles(ctx context.Context, from Archive, at string, begin func(name string, size int64) io.Writer) error {
	a, err := from.open(ctx)
	if err != nil {
		return err
	}
	n, err := l.listed(ctx, from, a, false, false)
	if err != nil {
		return err
	}
	if n == nil || !n.isDone() {
		return errUnread
	}
	p, err := n.pick(a.Parts, at)
	if err != nil {
		return err
	}
	in, err := a.Part(ctx, p.volume)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	base := path.Base(path.Join(p.volume.Path, p.file.Path))
	if p.file.Kind != backup.Directory {
		return p.one(in, func(h *tar.Header, content io.Reader) error {
			_, err := io.Copy(begin(base, h.Size), content)
			return err
		})
	}
	if base == "/" {
		base = "files"
	}
	return p.copyTo(in, begin(base+".tar", -1), func(at string) string {
		inside, _ := within(p.file.Path, at)
		return path.Join(base, inside)
	}, nil)
}

var errUnread = instance.Errorf(instance.CodeInvalid, "the files of this backup are not known yet: it was made before VirtualFleet kept their list, and must be read to its end first")

func (l *Local) placer(target instance.Managed) (driver.Placer, error) {
	d, err := l.driver(target.Kind())
	if err != nil {
		return nil, err
	}
	p, ok := d.(driver.Placer)
	if !ok || target.Parent().ID() != "" {
		return nil, instance.Errorf(instance.CodeInvalid, "VirtualFleet cannot put a file back in %q", target.Name())
	}
	return p, nil
}

// checkPlacing says why a file of a backup could not go back to its place.
func (l *Local) checkPlacing(ctx context.Context, a *backup.Archive, o Order) error {
	placer, err := l.placer(o.Target)
	if err != nil {
		return err
	}
	n, err := l.listed(ctx, *o.Archive, a, false, false)
	if err != nil {
		return err
	}
	if n == nil || !n.isDone() {
		return errUnread
	}
	p, err := n.pick(a.Parts, o.File)
	if err != nil {
		return err
	}
	return placer.CheckPlace(ctx, o.Target, p.volume.Path)
}

// placeFiles puts a file or a directory of a backup back where it was. The rest of the
// volume does not change, and the instance goes on.
func (l *Local) placeFiles(ctx context.Context, a *backup.Archive, o Order) error {
	placer, err := l.placer(o.Target)
	if err != nil {
		return err
	}
	n, err := l.listed(ctx, *o.Archive, a, false, true)
	if err != nil {
		return err
	}
	p, err := n.pick(a.Parts, o.File)
	if err != nil {
		return err
	}
	if err := placer.CheckPlace(ctx, o.Target, p.volume.Path); err != nil {
		return err
	}
	if o.Safety != nil {
		if err := l.saveBefore(ctx, o, instance.PauseMode); err != nil {
			return fmt.Errorf("nothing was replaced, since what is there could not be saved first: %w", err)
		}
	}
	err = placer.Place(ctx, o.Target, p.volume.Path, func(there func(string) (bool, error), to io.Writer) error {
		in, err := a.Part(ctx, p.volume)
		if err != nil {
			return err
		}
		defer func() { _ = in.Close() }()
		return p.copyTo(in, to, func(at string) string { return at }, there)
	})
	if err != nil && ctx.Err() == nil {
		err = fmt.Errorf("some files may have been replaced: %w", err)
		if o.Safety != nil {
			err = fmt.Errorf("%w. What was there is in the backup %s", err, o.Safety.ID)
		}
	}
	return err
}

// newList is the list of a backup being made. Without it, the backup is as good: only its
// files take longer to find.
type newList struct {
	*listing

	lister *backup.Lister
	sealed io.WriteCloser
	fail   func(error)
	used   bool
}

func (l *Local) newList(o BackupOrder, key backup.Key) *newList {
	out := &newList{listing: &listing{key: key}, fail: func(err error) {
		l.log.Warn("a backup has no list of its files", "instance", o.Target.Name(), "backup", o.ID, "error", err)
	}}
	if o.Target.Kind() != instance.Container {
		return out
	}
	var err error
	if out.file, err = l.spool(); err == nil {
		out.sealed, err = backup.Seal(out.file, key)
	}
	if err != nil {
		out.fail(err)
		return out
	}
	out.lister = backup.NewLister(out.sealed)
	return out
}

func (n *newList) follow(p backup.Part, fill func(io.Writer) error) func(io.Writer) error {
	if n.lister == nil {
		return fill
	}
	n.used = true
	return n.lister.Follow(p, fill)
}

// keep adds the list to the backup. Only a failure of the destination matters.
func (n *newList) keep(put func(backup.Part, func(io.Writer) error) error) error {
	if n.lister == nil || !n.used {
		return nil
	}
	err := errors.Join(n.lister.Err(), n.sealed.Close())
	if err == nil {
		n.stored, err = n.file.Seek(0, io.SeekCurrent)
	}
	var in io.ReadCloser
	if err == nil {
		in, err = n.open()
	}
	if err != nil {
		n.fail(err)
		return nil
	}
	defer func() { _ = in.Close() }()
	return put(backup.Part{Kind: backup.Files}, func(to io.Writer) error { _, err := io.Copy(to, in); return err })
}

func (n *newList) close() {
	if n.sealed != nil {
		_ = n.sealed.Close()
	}
	if n.file != nil {
		_ = n.file.Close()
	}
}
