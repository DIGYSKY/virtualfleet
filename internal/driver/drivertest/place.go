package drivertest

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

var _ driver.Placer = (*Fake)(nil)

// Volume makes what a volume holds, as a backup reads it. A name that ends with a slash is
// a directory, "-> " starts the target of a link, and "=> " the one of a hard link.
func Volume(files map[string]string) string {
	var out bytes.Buffer
	w := tar.NewWriter(&out)
	add := func(h tar.Header, content string) {
		h.Name, h.Mode, h.ModTime, h.Size = "data/"+h.Name, 0o644, time.Unix(1_700_000_000, 0), int64(len(content))
		if err := w.WriteHeader(&h); err != nil {
			panic(err)
		}
		_, _ = io.WriteString(w, content)
	}
	add(tar.Header{Typeflag: tar.TypeDir}, "")
	for _, name := range slices.Sorted(maps.Keys(files)) {
		content := files[name]
		target, soft := strings.CutPrefix(content, "-> ")
		linked, hard := strings.CutPrefix(content, "=> ")
		switch {
		case strings.HasSuffix(name, "/"):
			add(tar.Header{Name: name, Typeflag: tar.TypeDir}, "")
		case soft:
			add(tar.Header{Name: name, Typeflag: tar.TypeSymlink, Linkname: target}, "")
		case hard:
			add(tar.Header{Name: name, Typeflag: tar.TypeLink, Linkname: "data/" + linked}, "")
		default:
			add(tar.Header{Name: name, Typeflag: tar.TypeReg}, content)
		}
	}
	_ = w.Close()
	return out.String()
}

// Unpack reads an archive back, with the names that it has.
func Unpack(archive string) map[string]string {
	out := map[string]string{}
	in := tar.NewReader(strings.NewReader(archive))
	for {
		h, err := in.Next()
		if err != nil {
			return out
		}
		content, _ := io.ReadAll(in)
		switch h.Typeflag {
		case tar.TypeSymlink:
			out[h.Name] = "-> " + h.Linkname
		case tar.TypeLink:
			out[h.Name] = "=> " + h.Linkname
		default:
			out[h.Name] = string(content)
		}
	}
}

// Held gives what the volume of a container has.
func (f *Fake) Held(name string) map[string]string {
	out := map[string]string{}
	for at, content := range Unpack(f.Data(name)) {
		if at = strings.TrimPrefix(at, "data/"); at != "" {
			out[at] = strings.Replace(content, "=> data/", "=> ", 1)
		}
	}
	return out
}

// CheckPlace implements driver.Placer.
func (f *Fake) CheckPlace(_ context.Context, m instance.Managed, volume string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.find(m) == nil || path.Clean(volume) != f.part().Path {
		return instance.Errorf(instance.CodeInvalid, "%s has no volume at %s", m.Name(), volume)
	}
	return f.fail["place"]
}

// Place implements driver.Placer.
func (f *Fake) Place(ctx context.Context, m instance.Managed, volume string, fill func(func(string) (bool, error), io.Writer) error) error {
	if err := f.CheckPlace(ctx, m, volume); err != nil {
		return err
	}
	files := f.Held(m.Name())
	var archive bytes.Buffer
	err := fill(func(dir string) (bool, error) { _, there := files[dir+"/"]; return there, nil }, &archive)
	if err != nil {
		return errors.Join(err)
	}
	maps.Copy(files, Unpack(archive.String()))
	f.Write(m.Name(), Volume(files))
	return nil
}
