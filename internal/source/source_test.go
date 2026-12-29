package source

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
)

func read(t *testing.T, parts ...string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(parts...))
	if err != nil {
		t.Error(err)
	}
	return string(data)
}

func TestListAndFetch(t *testing.T) {
	f := sourcetest.New(t)
	first := f.Repository("app", map[string]string{"Dockerfile": "FROM a"})
	dir := filepath.Join(f.Root, "app")
	f.Git(dir, "tag", "-a", "v1", "-m", "one")
	f.Git(dir, "branch", "next")
	last := f.Commit("app", "second", map[string]string{"Dockerfile": "FROM b"})

	f.Git(dir, "config", "uploadpack.allowAnySHA1InWant", "true") // as the forges do
	r := Repository{URL: f.URL + "/app"}
	refs, err := List(t.Context(), r)
	if err != nil || refs.Default != "main" || refs.Branches["main"] != last || refs.Branches["next"] != first || refs.Tags["v1"] != first || len(refs.Tags) != 1 {
		t.Fatalf("refs = %+v %v", refs, err)
	}
	if hash, err := Latest(t.Context(), r, "main"); err != nil || hash != last {
		t.Errorf("latest = %s %v", hash, err)
	}
	if _, err := Latest(t.Context(), r, "nope"); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("unknown branch: %v", err)
	}
	for hash, want := range map[string]string{first: "FROM a", last: "FROM b"} {
		to := t.TempDir()
		got, err := Fetch(t.Context(), r, hash, to)
		if err != nil {
			t.Fatal(err)
		}
		if got.Hash != hash || got.Author != "Dora" || strings.Contains(got.Message, "details") || got.Time.IsZero() {
			t.Errorf("commit = %+v", got)
		}
		if text := read(t, to, "Dockerfile"); text != want {
			t.Errorf("%s holds %q", hash, text)
		}
	}
	if _, err := Fetch(t.Context(), r, strings.Repeat("a", 40), t.TempDir()); err == nil {
		t.Error("a commit that does not exist was fetched")
	}
	f.Git(dir, "config", "uploadpack.allowAnySHA1InWant", "false")
	old := f.Git(dir, "rev-parse", "HEAD")
	f.Commit("app", "third", map[string]string{"Dockerfile": "FROM c"})
	to := t.TempDir()
	if _, err := Fetch(t.Context(), r, old, to); err != nil || read(t, to, "Dockerfile") != "FROM b" {
		t.Errorf("an older commit of a plain server: %v", err)
	}
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := List(stopped, r); err == nil {
		t.Error("the end of the context is ignored")
	}
}

// The service has a stricter umask than whoever clones by hand, and an image keeps the
// rights of the files that it copies.
func TestFetchedFilesHaveTheirUsualModes(t *testing.T) {
	f := sourcetest.New(t)
	f.Repository("lib", map[string]string{"src/lib": "lib"})
	lib := f.Git(filepath.Join(f.Root, "lib"), "rev-parse", "HEAD")
	f.Repository("app", map[string]string{"Dockerfile": "FROM a", "bin/run": "#!/bin/sh"})
	dir := filepath.Join(f.Root, "app")
	f.Git(dir, "update-index", "--chmod=+x", "bin/run")
	if err := os.Symlink("bin/run", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	f.Git(dir, "add", "link")
	f.Git(dir, "commit", "-q", "-m", "modes")
	f.Submodule("app", "vendor/lib", "../lib", lib)

	to := t.TempDir()
	if err := os.Chmod(to, 0o700); err != nil { //nolint:gosec // a directory
		t.Fatal(err)
	}
	before := syscall.Umask(0o027)
	_, err := Fetch(t.Context(), Repository{URL: f.URL + "/app"}, f.Git(dir, "rev-parse", "HEAD"), to)
	syscall.Umask(before)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]os.FileMode{
		"": 0o700, "Dockerfile": 0o644, "bin": 0o755, "bin/run": 0o755, "vendor": 0o755, "vendor/lib/src": 0o755, "vendor/lib/src/lib": 0o644,
	} {
		info, err := os.Lstat(filepath.Join(to, name))
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%q has the mode %o, want %o", name, got, want)
		}
	}
	if link, err := os.Readlink(filepath.Join(to, "link")); err != nil || link != "bin/run" {
		t.Errorf("link = %q %v", link, err)
	}
}

func TestPrivateRepository(t *testing.T) {
	f := sourcetest.New(t)
	hash := f.Repository("private", nil)
	r := Repository{URL: f.URL + "/private"}
	for password, words := range map[string]string{"": "if it is private", "wrong": "may have expired"} {
		r.Password = password
		if _, err := List(t.Context(), r); instance.CodeOf(err) != instance.CodeInvalid || !strings.Contains(err.Error(), words) {
			t.Errorf("with %q: %v", password, err)
		}
	}
	r.Password = sourcetest.Token
	if _, err := Fetch(t.Context(), r, hash, t.TempDir()); err != nil {
		t.Error(err)
	}
}

func TestSubmodules(t *testing.T) {
	f, other := sourcetest.New(t), sourcetest.New(t)
	deep := f.Repository("private-deep", map[string]string{"deep": "deep"})
	f.Repository("private-lib", map[string]string{"lib": "lib"})
	f.Submodule("private-lib", "deep", "../private-deep", deep)
	lib := f.Git(filepath.Join(f.Root, "private-lib"), "rev-parse", "HEAD")
	f.Repository("private-app", nil)
	f.Submodule("private-app", "lib", "../private-lib", lib)
	app := f.Git(filepath.Join(f.Root, "private-app"), "rev-parse", "HEAD")

	r := Repository{URL: f.URL + "/private-app", Password: sourcetest.Token}
	to := t.TempDir()
	if _, err := Fetch(t.Context(), r, app, to); err != nil {
		t.Fatal(err)
	}
	if read(t, to, "lib", "lib") != "lib" || read(t, to, "lib", "deep", "deep") != "deep" {
		t.Error("the submodules are not there")
	}

	// Another server on the network of the node is none of its business.
	inside := other.Repository("inside", nil)
	f.Submodule("private-app", "lib", other.URL+"/inside", inside)
	app = f.Git(filepath.Join(f.Root, "private-app"), "rev-parse", "HEAD")
	if _, err := Fetch(t.Context(), r, app, t.TempDir()); instance.CodeOf(err) != instance.CodeInvalid || !strings.Contains(err.Error(), "private network") {
		t.Errorf("a private server: %v", err)
	}
	// Even when the node has just spoken to it, or when a redirection leads there.
	if _, err := Fetch(t.Context(), Repository{URL: other.URL + "/inside"}, inside, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	reached := len(other.Seen())
	turn := httptest.NewServer(http.RedirectHandler(other.URL+"/inside/info/refs?service=git-upload-pack", http.StatusFound))
	defer turn.Close()
	home := &servers{}
	if at, err := url.Parse(turn.URL); err == nil {
		home.add(at)
	}
	ctx := home.only(t.Context())
	for _, address := range []string{other.URL + "/inside", turn.URL + "/a"} {
		if _, err := List(ctx, Repository{URL: address}); !strings.Contains(fmt.Sprint(err), "private network") {
			t.Errorf("%s: %v", address, err)
		}
	}
	if got := len(other.Seen()); got != reached {
		t.Errorf("the private server received %d requests", got-reached)
	}

	// The token stays with its server.
	defer func(before func(netip.Addr) bool) { public = before }(public)
	public = func(netip.Addr) bool { return true }
	public := other.Repository("lib", map[string]string{"lib": "other"})
	f.Submodule("private-app", "lib", other.URL+"/lib", public)
	app = f.Git(filepath.Join(f.Root, "private-app"), "rev-parse", "HEAD")
	if _, err := Fetch(t.Context(), r, app, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(other.Seen(), ""); got != "" {
		t.Errorf("another server received %q", got)
	}

	// Nor does a repository read the files of the node.
	for _, address := range []string{filepath.Join(f.Root, "private-lib"), "file://" + f.Root + "/private-lib", "ssh://git@example.org/a"} {
		f.Submodule("private-app", "lib", address, lib)
		app = f.Git(filepath.Join(f.Root, "private-app"), "rev-parse", "HEAD")
		if _, err := Fetch(t.Context(), r, app, t.TempDir()); instance.CodeOf(err) != instance.CodeInvalid {
			t.Errorf("submodule %s: %v", address, err)
		}
	}
}

func TestAddresses(t *testing.T) {
	for given, want := range map[string]string{
		" https://github.com/a/b/ ": "https://github.com/a/b", "http://git.lan:3000/a/b.git?x=1#y": "http://git.lan:3000/a/b.git",
		"": "", "https://github.com": "", "file:///etc": "", "/etc": "", "git@github.com:a/b.git": "", "https://u:p@github.com/a": "",
	} {
		got, err := CheckURL(given)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("CheckURL(%q) = %q %v", given, got, err)
		}
		if err != nil && strings.Contains(err.Error(), "u:p") {
			t.Errorf("the error shows the password: %v", err)
		}
	}
	r := Repository{URL: "https://github.com/team/app", Password: sourcetest.Token}
	for given, want := range map[string]Repository{
		"../lib.git":               {URL: "https://github.com/team/lib.git", Password: sourcetest.Token},
		"git@github.com:a/b.git":   {URL: "https://github.com/a/b.git", Password: sourcetest.Token},
		"git@gitlab.com:a/b.git":   {URL: "https://gitlab.com/a/b.git"},
		"http://github.com/a/b":    {URL: "http://github.com/a/b"},
		"https://github.com:8/a/b": {URL: "https://github.com:8/a/b"},
	} {
		if got, err := r.submodule(given); err != nil || got != want {
			t.Errorf("submodule(%q) = %+v %v", given, got, err)
		}
	}
}

func TestPublicAddresses(t *testing.T) {
	for address, want := range map[string]bool{
		"140.82.121.4": true, "2606:50c0:8000::153": true, "64:ff9b::8c52:7904": true,
		"127.0.0.1": false, "::1": false, "0.0.0.0": false, "10.0.0.1": false, "192.168.1.1": false, "172.17.0.1": false, "100.64.0.1": false,
		"169.254.169.254": false, "fe80::1%eth0": false, "fd00::1": false, "2002:7f00:1::1": false, "198.18.0.1": false, "::ffff:127.0.0.1": false, "64:ff9b::a00:1": false,
	} {
		if got := public(netip.MustParseAddr(address)); got != want {
			t.Errorf("public(%s) = %v", address, got)
		}
	}
}

func TestThePublicAddressOfTheNodeIsNotOutside(t *testing.T) {
	own := []netip.Prefix{netip.MustParsePrefix("203.0.113.2/24"), netip.MustParsePrefix("2001:db8::2/64")}
	for address, want := range map[string]bool{"203.0.113.2": true, "203.0.113.3": false, "2001:db8::2": true, "2001:db8::3": true, "2001:db8:1::3": false} {
		if got := near(netip.MustParseAddr(address), own); got != want {
			t.Errorf("near(%s) = %v", address, got)
		}
	}
}

func TestSubmodulesOfARepositoryThatMoved(t *testing.T) {
	f := sourcetest.New(t)
	lib := f.Repository("lib", map[string]string{"lib": "lib"})
	f.Repository("app", nil)
	f.Submodule("app", "lib", "../lib", lib)
	former := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, f.URL+r.URL.RequestURI(), http.StatusMovedPermanently)
	}))
	defer former.Close()
	to := t.TempDir()
	if _, err := Fetch(t.Context(), Repository{URL: former.URL + "/app"}, f.Git(filepath.Join(f.Root, "app"), "rev-parse", "HEAD"), to); err != nil {
		t.Fatal(err)
	}
	if read(t, to, "lib", "lib") != "lib" {
		t.Error("the submodule is not there")
	}
}
