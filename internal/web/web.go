// Package web serves the web interface: the files built from web/ (ADR-0012).
// The interface runs in the browser, and only knows the public API.
package web

import (
	"bytes"
	"compress/gzip"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

// `make web-build` fills dist. Without it, the binary still builds and works,
// but says that it has no interface.
//
//go:embed all:dist
var embedded embed.FS

const (
	index = "index.html"
	// Everything comes from this server, and nothing may be written in the page. A
	// form only creates a GitHub App.
	policy = "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self' data:; manifest-src 'self'; connect-src 'self'; form-action https://github.com; frame-ancestors 'none'; base-uri 'none'"
)

type file struct {
	mediaType string
	plain     []byte
	gzipped   []byte // nil when it would not be smaller
}

// New returns the interface. The API is mounted elsewhere.
func New() (http.Handler, error) {
	dist, err := fs.Sub(embedded, "dist")
	if err != nil {
		return nil, fmt.Errorf("read the web interface: %w", err)
	}
	return serve(dist)
}

func serve(dist fs.FS) (http.Handler, error) {
	files, err := load(dist)
	if err != nil {
		return nil, fmt.Errorf("read the web interface: %w", err)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", policy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		found, ok := files[name]
		switch {
		case ok && strings.HasPrefix(name, "assets/"):
			// The name of an asset changes with its content.
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		case strings.HasPrefix(name, "assets/"):
			http.NotFound(w, r)
			return
		case !ok: // the address of a screen: the interface reads it
			if found, ok = files[index]; !ok {
				http.Error(w, "This binary was built without the web interface: run make web-build first.", http.StatusNotFound)
				return
			}
			fallthrough
		default:
			w.Header().Set("Cache-Control", "no-cache")
		}
		found.write(w, r)
	}), nil
}

func (f file) write(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", f.mediaType)
	content := f.plain
	if f.gzipped != nil {
		w.Header().Set("Vary", "Accept-Encoding")
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			w.Header().Set("Content-Encoding", "gzip")
			content = f.gzipped
		}
	}
	w.Header().Set("Content-Length", fmt.Sprint(len(content)))
	if r.Method != http.MethodHead {
		_, _ = w.Write(content) // the client has gone away
	}
}

// load reads and compresses every file once.
func load(dist fs.FS) (map[string]file, error) {
	files := map[string]file{}
	err := fs.WalkDir(dist, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			return err
		}
		plain, err := fs.ReadFile(dist, name)
		if err != nil {
			return err
		}
		loaded := file{mediaType: mediaType(name), plain: plain}
		var small bytes.Buffer
		compressor := gzip.NewWriter(&small)
		_, err = io.Copy(compressor, bytes.NewReader(plain))
		if err := errors.Join(err, compressor.Close()); err != nil {
			return err
		}
		if small.Len() < len(plain)*9/10 {
			loaded.gzipped = small.Bytes()
		}
		files[name] = loaded
		return nil
	})
	return files, err
}

// mediaType does not depend on what the system knows.
func mediaType(name string) string {
	switch ext := path.Ext(name); ext {
	case ".woff2":
		return "font/woff2"
	case ".ico":
		return "image/x-icon"
	case ".webmanifest":
		return "application/manifest+json"
	case ".js":
		return "text/javascript; charset=utf-8"
	default:
		if known := mime.TypeByExtension(ext); known != "" {
			return known
		}
		return "application/octet-stream"
	}
}
