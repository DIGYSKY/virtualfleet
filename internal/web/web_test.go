package web

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

var script = strings.Repeat("console.log('virtualfleet');\n", 100)

func get(t *testing.T, dist fstest.MapFS, method, target string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	h, err := serve(dist)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, target, nil)
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func built() fstest.MapFS {
	return fstest.MapFS{
		".gitkeep":         {},
		"index.html":       {Data: []byte("<title>VirtualFleet</title>")},
		"favicon.svg":      {Data: []byte("<svg/>")},
		"favicon.ico":      {Data: []byte("ico")},
		"app.webmanifest":  {Data: []byte("{}")},
		"assets/app-1.js":  {Data: []byte(script)},
		"assets/a-1.woff2": {Data: []byte("font")},
	}
}

func TestFiles(t *testing.T) {
	const kept, checked = "public, max-age=31536000, immutable", "no-cache"
	for _, tt := range []struct {
		target, body, mediaType, cache string
	}{
		{"/", "<title>VirtualFleet</title>", "text/html; charset=utf-8", checked},
		{"/instances/web", "<title>VirtualFleet</title>", "text/html; charset=utf-8", checked},
		{"/../../etc/passwd", "<title>VirtualFleet</title>", "text/html; charset=utf-8", checked},
		{"/.gitkeep", "<title>VirtualFleet</title>", "text/html; charset=utf-8", checked},
		{"/favicon.svg", "<svg/>", "image/svg+xml", checked},
		{"/favicon.ico", "ico", "image/x-icon", checked},
		{"/app.webmanifest", "{}", "application/manifest+json", checked},
		{"/assets/app-1.js", script, "text/javascript; charset=utf-8", kept},
		{"/assets/a-1.woff2", "font", "font/woff2", kept},
	} {
		rec := get(t, built(), "GET", tt.target)
		if rec.Code != 200 || rec.Body.String() != tt.body {
			t.Errorf("%s: %d %.40q", tt.target, rec.Code, rec.Body)
		}
		if h := rec.Header(); h.Get("Content-Type") != tt.mediaType || h.Get("Cache-Control") != tt.cache {
			t.Errorf("%s: headers = %v", tt.target, h)
		}
	}
	// An old page must not receive HTML in place of a script.
	if rec := get(t, built(), "GET", "/assets/app-0.js"); rec.Code != http.StatusNotFound {
		t.Errorf("missing asset: %d", rec.Code)
	}
	if rec := get(t, built(), "POST", "/"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", rec.Code)
	}
}

func TestCompression(t *testing.T) {
	rec := get(t, built(), "GET", "/assets/app-1.js", "Accept-Encoding", "gzip, br")
	if rec.Header().Get("Content-Encoding") != "gzip" || rec.Body.Len() >= len(script) {
		t.Fatalf("not compressed: %v", rec.Header())
	}
	plain, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(plain); err != nil || string(got) != script {
		t.Errorf("got %.40q, %v", got, err)
	}
	if rec := get(t, built(), "GET", "/assets/a-1.woff2", "Accept-Encoding", "gzip"); rec.Header().Get("Content-Encoding") != "" {
		t.Error("a font is already compressed")
	}
}

func TestPolicy(t *testing.T) {
	policy := get(t, built(), "GET", "/").Header().Get("Content-Security-Policy")
	if strings.Contains(policy, "unsafe") || !strings.Contains(policy, "form-action https://github.com;") || !strings.Contains(policy, "frame-ancestors 'none'") {
		t.Errorf("policy = %s", policy)
	}
}

func TestWithoutInterface(t *testing.T) {
	rec := get(t, fstest.MapFS{".gitkeep": {}}, "GET", "/")
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "make web-build") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	if _, err := New(); err != nil {
		t.Error(err)
	}
}
