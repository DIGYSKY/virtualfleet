package backup

import (
	"archive/tar"
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"sync/atomic"
)

// A volume is one archive, compressed then encrypted: nothing in it can be reached without
// reading what comes before. A backup therefore keeps the list of its files in a part of its
// own (ADR-0066), which older versions of VirtualFleet ignore.

// FileKind is what a file of a volume is.
type FileKind string

// The kinds of files. A usual one has none, since most are.
const (
	RegularFile FileKind = ""
	Directory   FileKind = "d"
	SymbolicOne FileKind = "l"
	HardLink    FileKind = "h" // the same file as Target, which comes before it
	SpecialFile FileKind = "o" // a socket, a pipe or a device

	// volumeStart comes before the files of a volume, whose path it gives.
	volumeStart FileKind = "v"
)

// File is one file of a volume, as the list tells it.
type File struct {
	Path     string   `json:"p"` // in the volume, empty for its own directory
	Kind     FileKind `json:"k,omitempty"`
	Size     int64    `json:"s,omitempty"`
	Modified int64    `json:"m,omitempty"` // in seconds
	Target   string   `json:"t,omitempty"` // of a link. In the volume for a hard link
}

// inVolume gives the path of an entry in its volume: all are under one directory.
func inVolume(name string) string {
	_, name, _ = strings.Cut(strings.TrimPrefix(path.Clean("/"+name), "/"), "/")
	return strings.ToValidUTF8(name, "\uFFFD") // as JSON would write it
}

func fileOf(h *tar.Header) File {
	f := File{Path: inVolume(h.Name), Modified: h.ModTime.Unix()}
	switch h.Typeflag {
	case tar.TypeReg:
		f.Size = h.Size
	case tar.TypeDir:
		f.Kind = Directory
	case tar.TypeSymlink:
		f.Kind, f.Target = SymbolicOne, strings.ToValidUTF8(h.Linkname, "\uFFFD")
	case tar.TypeLink:
		f.Kind, f.Target = HardLink, inVolume(h.Linkname)
	default:
		f.Kind = SpecialFile
	}
	return f
}

// WalkVolume gives the files of a volume, until see returns false.
func WalkVolume(volume io.Reader, see func(f File, h *tar.Header, content io.Reader) (bool, error)) error {
	in := tar.NewReader(volume)
	for {
		h, err := in.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if more, err := see(fileOf(h), h, in); err != nil || !more {
			return err
		}
	}
}

// listVolume writes the list of the files of a volume.
func listVolume(volume io.Reader, at string, to io.Writer) error {
	out := json.NewEncoder(to)
	out.SetEscapeHTML(false)
	if err := out.Encode(File{Path: at, Kind: volumeStart}); err != nil {
		return err
	}
	return WalkVolume(volume, func(f File, _ *tar.Header, _ io.Reader) (bool, error) { return true, out.Encode(f) })
}

// Lister writes the list of the files while the volumes go by.
type Lister struct {
	to     io.Writer
	failed error
}

// NewLister writes the list to a place.
func NewLister(to io.Writer) *Lister { return &Lister{to: to} }

// Err says why the list is not complete.
func (l *Lister) Err() error { return l.failed }

// Follow lists the volume that fill gives, on its way to another place. A list that fails
// does not stop it.
func (l *Lister) Follow(p Part, fill func(io.Writer) error) func(io.Writer) error {
	return func(to io.Writer) error {
		if l.failed != nil {
			return fill(to)
		}
		reader, writer := io.Pipe()
		listed := make(chan error, 1)
		go func() {
			err := listVolume(reader, p.Path, l.to)
			_, rest := io.Copy(io.Discard, reader) // the end of the archive, or all that follows a failure
			listed <- errors.Join(err, rest)
		}()
		err := fill(io.MultiWriter(to, writer))
		_ = writer.CloseWithError(err)
		if failed := <-listed; failed != nil {
			l.failed = fmt.Errorf("list the files of the volume %s: %w", p.Name, failed)
		}
		return err
	}
}

// List writes the list of the files of a backup. One that has none is read to its end:
// read then tells how much was.
func (a *Archive) List(ctx context.Context, to io.Writer, read *atomic.Int64) error {
	if p, there := a.First(Files); there {
		in, err := a.Part(ctx, p)
		if err != nil {
			return err
		}
		_, err = io.Copy(to, in)
		return errors.Join(err, in.Close())
	}
	for _, p := range a.Parts {
		if p.Kind != Volume {
			continue
		}
		in, err := a.Part(ctx, p)
		if err != nil {
			return err
		}
		through := io.TeeReader(in, &counter{to: io.Discard, total: read})
		if err = listVolume(through, p.Path, to); err == nil {
			_, err = io.Copy(io.Discard, through)
		}
		if err = errors.Join(err, in.Close()); err != nil {
			return damaged(err)
		}
	}
	return nil
}

// ReadList gives the files of a list, with the path of their volume.
func ReadList(list io.Reader, see func(volume string, f File) error) error {
	in := json.NewDecoder(bufio.NewReaderSize(list, 1<<16))
	volume := ""
	for {
		var f File
		if err := in.Decode(&f); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return fmt.Errorf("the list of the files is damaged: %w", err)
		}
		if f.Kind == volumeStart {
			volume = f.Path
			continue
		}
		if err := see(volume, f); err != nil {
			return err
		}
	}
}
