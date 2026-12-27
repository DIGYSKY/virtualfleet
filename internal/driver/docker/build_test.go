package docker

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/moby/buildkit/client"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func TestOnlySafeDockerBuilds(t *testing.T) {
	for version, old := range map[string]bool{
		"29.10.2": false, "29.10.3-ce": false, "29.11.0": false, "30.0.0": false, "29.10.2+dfsg1": false,
		"29.10.1": true, "29.9.9": true, "28.5.2": true, "29.10": true, "29.10.2-rc.1": true, "dev": true, "": true,
	} {
		if got := olderThan(version, safeBuilds); got != old {
			t.Errorf("olderThan(%q) = %t", version, got)
		}
	}
}

func TestABuildStaysInTheCode(t *testing.T) {
	outside, root := t.TempDir(), t.TempDir()
	for _, dir := range []string{"api", "..data"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	for link, target := range map[string]string{"out": outside, "up": "../..", "alias": "api", "api/loop": ".."} {
		if err := os.Symlink(target, filepath.Join(root, link)); err != nil {
			t.Fatal(err)
		}
	}
	for name, ok := range map[string]bool{
		"": true, ".": true, "api": true, "alias": true, "..data": true, "api/loop/api": true,
		"out": false, "up": false, "..": false, "/etc": false, "api/../..": false, "nope": false,
	} {
		if _, err := inCode(root, name); (err == nil) != ok || err != nil && instance.CodeOf(err) != instance.CodeInvalid {
			t.Errorf("inCode(%q) = %v", name, err)
		}
	}
}

func TestTranscript(t *testing.T) {
	now := time.Now()
	var got []string
	secrets := map[string]string{"token": "hunter2", "long": "hunter2-and-more", "key": "first line\nsecond line\n", "short": "ab"}
	progress := make(chan *client.SolveStatus)
	go func() {
		defer close(progress)
		progress <- &client.SolveStatus{Vertexes: []*client.Vertex{
			{Digest: "a", Name: "[internal] load", Started: &now}, {Digest: "b", Name: "[1/2] FROM x", Started: &now, Cached: true}, {Digest: "c", Name: "[2/2] RUN y"},
		}}
		progress <- &client.SolveStatus{Vertexes: []*client.Vertex{{Digest: "c", Name: "[2/2] RUN y", Started: &now}}, Logs: []*client.VertexLog{{Vertex: "c", Data: []byte("one\nhunt")}}}
		progress <- &client.SolveStatus{Logs: []*client.VertexLog{{Vertex: "c", Data: []byte("er2-and-more ab\n10%\r100%\nsecond line")}}}
		progress <- &client.SolveStatus{Vertexes: []*client.Vertex{{Digest: "c", Name: "[2/2] RUN y", Started: &now, Completed: &now, Error: "exit code: 1"}}}
	}()
	newTranscript(func(line string) { got = append(got, line) }, secrets).follow(progress)
	want := []string{"=> [1/2] FROM x (cached)", "=> [2/2] RUN y", "one", "*** ab", "100%", "***", "ERROR: exit code: 1"}
	if !slices.Equal(got, want) {
		t.Errorf("transcript:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestSecretHost(t *testing.T) {
	host := func(secrets map[string]string) string {
		name, err := secretHost(secrets)
		if err != nil {
			t.Fatal(err)
		}
		return name
	}
	one := host(map[string]string{"a": "1", "b": "2"})
	if again := host(map[string]string{"b": "2", "a": "1"}); again != one {
		t.Errorf("the same secrets give %q and %q", one, again)
	}
	for _, other := range []map[string]string{{"a": "1", "b": "3"}, {"a": "1"}, {"a": "2", "b": "1"}, {"a": "1\"\n\"b\"=\"2"}} {
		if host(other) == one {
			t.Errorf("%v gives the name of other secrets", other)
		}
	}
}
