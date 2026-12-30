//go:build integration

package core

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/porttest"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// A copy has the data of the original and nothing else: no network, no port, no directory
// of the node. Nothing of it stays.
func TestTrialsOnRealDocker(t *testing.T) {
	porttest.HTTPS(t)
	y := newYard(t)
	y.local.TrialSteady, y.local.TrialBegins = 2*time.Second, 5*time.Second
	y.destinationAt("nas")
	good, bad := y.project+"-good", y.project+"-bad"
	docker := func(args ...string) string {
		out, err := exec.Command("docker", args...).CombinedOutput()
		if err != nil {
			t.Errorf("docker %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	volumes := func() string { return docker("volume", "ls", "-q", "--filter", "label=virtualfleet.id") }
	// Docker lists in any order the images made at the same second.
	listImages := func() []string {
		return slices.Sorted(slices.Values(strings.Fields(docker("images", "-q", "--no-trunc"))))
	}
	images := listImages()

	// In a copy, this one says what it sees, then stops: the outcome of the trial tells it.
	const look = `if [ -e /data/done ]; then
		cat /data/done; ls /sys/class/net | grep -c eth; wc -l < /proc/net/route; ls /node 2>&1; echo "$PASSWORD" | wc -c; exit 7
	fi; sleep 3600`
	y.done(y.Create(t.Context(), CreateRequest{Name: good, Kind: instance.Container, Spec: instance.Spec{
		Image: "alpine:3.22", Command: []string{"sleep", "3600"}, Ports: []instance.Port{{Container: 80}}, Restart: "always",
		Mounts: []instance.Mount{{Source: good + "-a", Target: "/data"}},
	}}))
	y.done(y.Create(t.Context(), CreateRequest{Name: bad, Kind: instance.Container, Spec: instance.Spec{
		Image: "alpine:3.22", Command: []string{"sh", "-c", look}, Env: map[string]string{"PASSWORD": "secret"},
		Mounts: []instance.Mount{{Source: bad + "-a", Target: "/data"}, {Source: "/etc", Target: "/node", ReadOnly: true}},
	}}))
	y.in(good, "echo precious > /data/file")
	y.in(bad, "echo precious > /data/done")
	before := volumes()

	y.schedule(true)
	first := y.tried("nightly", good)
	if first == nil || first.Status != store.TrialSucceeded || len(first.Notes) > 0 {
		t.Errorf("good = %+v", first)
	}
	i := slices.IndexFunc(y.backups(), func(b Backup) bool { return b.Instance == bad })
	second := y.backups()[i].Trial
	if second == nil || second.Status != store.TrialFailed || len(second.Notes) != 1 {
		t.Fatalf("bad = %+v", second)
	}
	t.Logf("bad: %q %q", second.Error, second.Notes)
	if want := "the copy started, then stopped with the code 7\nprecious\n0\n1\nls: /node: No such file or directory\n7"; second.Error != want {
		t.Errorf("bad saw %q, want %q", second.Error, want)
	}
	if left := docker("ps", "-a", "--format", "{{.Names}}", "--filter", "name="+instance.TrialPrefix); strings.TrimSpace(left) != "" {
		t.Errorf("containers left: %s", left)
	}
	if after := volumes(); after != before {
		t.Errorf("volumes: %q, then %q", before, after)
	}
	if after := listImages(); !slices.Equal(after, images) {
		t.Errorf("images: %q, then %q", images, after)
	}
	if got := y.in(good, "cat /data/file"); got != "precious" {
		t.Errorf("the original holds %q", got)
	}
}
