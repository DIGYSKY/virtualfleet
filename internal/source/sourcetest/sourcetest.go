// Package sourcetest offers a forge for the tests.
package sourcetest

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/cgi" //nolint:gosec // only for the tests
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Token opens the private repositories.
const Token = "a-token"

// Forge serves the repositories of a directory. Those whose name starts with
// "private" ask for the token. It also answers like the API of Gitea.
type Forge struct {
	t    *testing.T
	Root string
	URL  string

	mu       sync.Mutex
	seen     []string // the passwords that came
	releases []string
	pulls    []Pull
	down     bool
}

// Pull is an open pull request. Its last commit is the one of its branch.
type Pull struct {
	Number  int
	Title   string
	Branch  string
	Fork    bool
	Draft   bool
	Labels  []string
	Updated time.Time // now when empty
}

// Propose says which pull requests are open, for every repository.
func (f *Forge) Propose(list ...Pull) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range list {
		if list[i].Updated.IsZero() {
			list[i].Updated = time.Now().Add(-time.Duration(i) * time.Second)
		}
	}
	f.pulls = list
}

// Seen returns the passwords that came with the requests of Git.
func (f *Forge) Seen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.seen)
}

// Break makes the forge fail, or work again.
func (f *Forge) Break(down bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.down = down
}

// Publish makes releases of these tags, the newest first, for every repository.
func (f *Forge) Publish(tags ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.releases = tags
}

// api answers like Gitea, to a token that may only read the repositories.
func (f *Forge) api(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/v1")
	var out any
	switch {
	case r.Header.Get("Authorization") != "Bearer "+Token:
		w.WriteHeader(http.StatusUnauthorized)
		return
	case path == "/repos/search":
		var list []map[string]any
		dirs, _ := filepath.Glob(filepath.Join(f.Root, "private", "*"))
		for _, dir := range dirs {
			name := "private/" + filepath.Base(dir)
			list = append(list, map[string]any{"full_name": name, "clone_url": f.URL + "/" + name, "private": true, "default_branch": "main"})
		}
		out = map[string]any{"data": list}
	case strings.HasSuffix(path, "/releases"):
		f.mu.Lock()
		list := []map[string]any{{"tag_name": "draft", "draft": true}, {"tag_name": "preview", "prerelease": true}}
		for i, tag := range f.releases {
			list = append(list, map[string]any{"tag_name": tag, "published_at": time.Date(2026, 1, 1, 0, 0, -i, 0, time.UTC)})
		}
		f.mu.Unlock()
		out = list
	case strings.Contains(path, "/git/commits/"):
		repository, hash, _ := strings.Cut(strings.TrimPrefix(path, "/repos/"), "/git/commits/")
		date := strings.TrimSpace(f.Git(filepath.Join(f.Root, repository), "show", "-s", "--format=%cI", hash))
		out = map[string]any{"commit": map[string]any{"committer": map[string]any{"date": date}}}
	case strings.HasSuffix(path, "/pulls"):
		dir := filepath.Join(f.Root, strings.TrimSuffix(strings.TrimPrefix(path, "/repos/"), "/pulls"))
		f.mu.Lock()
		list := []map[string]any{}
		for _, p := range f.pulls {
			commit, err := os.ReadFile(filepath.Join(dir, ".git", "refs", "heads", p.Branch)) //nolint:gosec // a repository of the test
			if err != nil {
				f.t.Error(err)
			}
			labels := []map[string]any{}
			for _, l := range p.Labels {
				labels = append(labels, map[string]any{"name": l})
			}
			from := 1
			if p.Fork {
				from = 2
			}
			list = append(list, map[string]any{
				"draft": p.Draft, "labels": labels, "number": p.Number, "title": p.Title, "updated_at": p.Updated, "user": map[string]any{"login": "dora"}, "html_url": f.URL + "/pulls/" + strconv.Itoa(p.Number),
				"head": map[string]any{"ref": p.Branch, "sha": strings.TrimSpace(string(commit)), "repo_id": from}, "base": map[string]any{"ref": "main", "repo_id": 1},
			})
		}
		f.mu.Unlock()
		if r.URL.Query().Get("page") != "1" {
			list = nil
		}
		out = list
	default:
		w.WriteHeader(http.StatusForbidden)
		return
	}
	_ = json.NewEncoder(w).Encode(out)
}

// New starts a forge without any repository.
func New(t *testing.T) *Forge {
	t.Helper()
	program, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git makes the repositories of this test")
	}
	f := &Forge{t: t, Root: t.TempDir()}
	backend := &cgi.Handler{Path: program, Args: []string{"http-backend"}, Env: []string{"GIT_PROJECT_ROOT=" + f.Root, "GIT_HTTP_EXPORT_ALL=1"}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, password, _ := r.BasicAuth()
		f.mu.Lock()
		down := f.down
		f.mu.Unlock()
		if down {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/v1/") {
			f.api(w, r)
			return
		}
		f.mu.Lock()
		f.seen = append(f.seen, password)
		f.mu.Unlock()
		if strings.HasPrefix(r.URL.Path, "/private") && password != Token {
			w.Header().Set("WWW-Authenticate", "Basic")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		backend.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	f.URL = srv.URL
	return f
}

// Git runs a command of Git.
func (f *Forge) Git(dir string, args ...string) string {
	f.t.Helper()
	cmd := exec.CommandContext(f.t.Context(), "git", args...) //nolint:gosec // only for the tests
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_ALLOW_PROTOCOL=file:http:https",
		"GIT_AUTHOR_NAME=Dora", "GIT_AUTHOR_EMAIL=d@example.org", "GIT_COMMITTER_NAME=Dora", "GIT_COMMITTER_EMAIL=d@example.org")
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// Repository makes one with these files, and returns its last commit.
func (f *Forge) Repository(name string, files map[string]string) string {
	f.t.Helper()
	dir := filepath.Join(f.Root, name)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		f.t.Fatal(err)
	}
	f.Git(dir, "init", "-q", "-b", "main")
	return f.Commit(name, "first\n\nwith details", files)
}

// Commit writes these files, and returns the new commit.
func (f *Forge) Commit(name, message string, files map[string]string) string {
	f.t.Helper()
	dir := filepath.Join(f.Root, name)
	for file, text := range files {
		file = filepath.Join(dir, file)
		if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o750), os.WriteFile(file, []byte(text), 0o600)); err != nil {
			f.t.Fatal(err)
		}
	}
	f.Git(dir, "add", "-A")
	f.Git(dir, "commit", "-q", "--allow-empty", "-m", message)
	return f.Git(dir, "rev-parse", "HEAD")
}

// Submodule adds one whose address is written as it is.
func (f *Forge) Submodule(name, path, address, hash string) {
	f.t.Helper()
	dir := filepath.Join(f.Root, name)
	text := "[submodule \"" + path + "\"]\n\tpath = " + path + "\n\turl = " + address + "\n"
	if err := os.WriteFile(filepath.Join(dir, ".gitmodules"), []byte(text), 0o600); err != nil {
		f.t.Fatal(err)
	}
	f.Git(dir, "add", ".gitmodules")
	f.Git(dir, "update-index", "--add", "--cacheinfo", "160000,"+hash+","+path)
	f.Git(dir, "commit", "-q", "-m", "submodule")
}
