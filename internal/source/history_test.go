package source

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
)

func TestHolds(t *testing.T) {
	f := sourcetest.New(t)
	first := f.Repository("app", map[string]string{"a": "1"})
	dir := filepath.Join(f.Root, "app")
	f.Git(dir, "checkout", "-q", "-b", "side")
	merged := f.Commit("app", "merged", map[string]string{"b": "1"})
	f.Git(dir, "checkout", "-q", "main")
	second := f.Commit("app", "second", map[string]string{"a": "2"})
	f.Git(dir, "merge", "-q", "--no-ff", "-m", "merge", "side")
	last := f.Commit("app", "last", map[string]string{"a": "3"})
	// A pull request: the forges give its commits, though no branch has them.
	f.Git(dir, "checkout", "-q", "-b", "proposed")
	foreign := f.Commit("app", "foreign", map[string]string{"a": "4"})
	f.Git(dir, "checkout", "-q", "main")
	f.Git(dir, "update-ref", "refs/pull/1/head", foreign)
	f.Git(dir, "branch", "-q", "-D", "proposed")
	f.Git(dir, "config", "uploadpack.allowAnySHA1InWant", "true")

	r := Repository{URL: f.URL + "/app"}
	for _, filters := range []string{"false", "true"} {
		f.Git(dir, "config", "uploadpack.allowFilter", filters)
		for hash, want := range map[string]bool{last: true, second: true, first: true, merged: true, foreign: false, strings.Repeat("a", 40): false} {
			if held, err := Holds(t.Context(), r, "main", hash, t.TempDir()); err != nil || held != want {
				t.Errorf("filters %s: %s is held: %v %v, want %v", filters, hash, held, err, want)
			}
		}
		if held, err := holds(t.Context(), r, "main", first, t.TempDir(), 2); err != nil || held {
			t.Errorf("filters %s: a commit older than the limit: %v %v", filters, held, err)
		}
	}
	if _, err := Holds(t.Context(), r, "nope", first, t.TempDir()); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("unknown branch: %v", err)
	}

	f.Git(f.Root, "clone", "-q", "--bare", dir, filepath.Join(f.Root, "private"))
	r = Repository{URL: f.URL + "/private", Password: sourcetest.Token}
	if held, err := Holds(t.Context(), r, "main", first, t.TempDir()); err != nil || !held {
		t.Errorf("private: %v %v", held, err)
	}
	r.Password = "wrong"
	if held, err := Holds(t.Context(), r, "main", first, t.TempDir()); err == nil || held {
		t.Errorf("without access: %v", held)
	}
}
