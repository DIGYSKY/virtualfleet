//go:build integration

package integration

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/source"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
)

func code(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil { //nolint:gosec // code
			t.Fatal(err)
		}
	}
	return dir
}

func TestDockerBuild(t *testing.T) {
	together(t, needs{})
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	d := newDocker(t)
	host, private := privateRegistry(t, "camille", "a-secret")
	d.SetRegistries([]instance.RegistryAccount{{Host: host, Username: "camille", Password: "a-secret"}})
	image := "localhost/virtualfleet/" + unique("it") + ":1"
	t.Cleanup(func() { _ = exec.Command("docker", "rmi", image).Run() })

	b := instance.Build{
		Image: image, Context: "app", Args: map[string]string{"GREETING": "bonjour"},
		Secrets: map[string]string{"token": "hunter2-hunter2"}, Memory: 256 << 20, VCPU: 1, Fresh: true,
		Directory: code(t, map[string]string{
			"outside": "x",
			"app/Dockerfile": "FROM " + private + "\nARG GREETING\nCOPY hello /hello\n" +
				"RUN --mount=type=secret,id=token echo \"token=$(cat /run/secrets/token)\" && echo $GREETING >> /hello\n" +
				"RUN cat /proc/self/cgroup && ls /\nCMD [\"cat\", \"/hello\"]\n",
			"app/hello": "hello\n",
		}),
	}
	var lines []string
	if _, err := d.Build(ctx, b, func(line string) { lines = append(lines, line) }); err != nil {
		t.Fatalf("%v\n%s", err, strings.Join(lines, "\n"))
	}
	log := strings.Join(lines, "\n")
	t.Log(log)
	if !strings.Contains(log, "token=***") || strings.Contains(log, "hunter2") {
		t.Error("the log must hide the secret, and only it")
	}
	if got := dockerCLI(t, "run", "--rm", image); got != "hello\nbonjour" {
		t.Errorf("the image says %q", got)
	}
	if history := dockerCLI(t, "history", "--no-trunc", image); strings.Contains(history, "hunter2") {
		t.Error("the secret is in the image")
	}

	// A step that takes too much memory ends, and not the node.
	b.Directory = code(t, map[string]string{"app/Dockerfile": "FROM " + testImage + "\nRUN head -c 600m /dev/zero | tail | wc -c\n"})
	b.Secrets, lines = nil, nil
	if strings.Contains(log, "WARNING: this build may take all the memory") {
		t.Log("the limits are not tested: they take root")
	} else if _, err := d.Build(ctx, b, func(line string) { lines = append(lines, line) }); instance.CodeOf(err) != instance.CodeInvalid ||
		!strings.Contains(err.Error(), "137") {
		t.Errorf("too much memory: %v\n%s", err, strings.Join(lines, "\n"))
	}
	if _, err := d.Build(ctx, instance.Build{Image: image, Directory: b.Directory}, func(string) {}); err == nil || !strings.Contains(err.Error(), `has no "Dockerfile"`) {
		t.Errorf("without a Dockerfile: %v", err)
	}
}

// The code of a repository suits an image whose program is not root.
func TestBuildFromGitWithoutRoot(t *testing.T) {
	together(t, needs{})
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	image := "localhost/virtualfleet/" + unique("it") + ":1"
	t.Cleanup(func() { _ = exec.Command("docker", "rmi", image).Run() })
	f := sourcetest.New(t)
	f.Repository("app", map[string]string{
		"Dockerfile": "FROM " + testImage + "\nWORKDIR /app\nCOPY . .\nCOPY pages /pages\nUSER nobody\n" +
			"CMD [\"cat\", \"/app/pages/home\", \"/pages/home\"]\n",
		"pages/home": "hello\n",
	})
	node := agent.NewLocal(slog.New(slog.DiscardHandler), newDocker(t))
	node.Builds = t.TempDir()
	var lines []string
	if _, err := node.Build(ctx, agent.BuildOrder{
		Repository: source.Repository{URL: f.URL + "/app"}, Commit: f.Git(filepath.Join(f.Root, "app"), "rev-parse", "HEAD"),
		Build: instance.Build{Image: image},
	}, func(line string) { lines = append(lines, line) }); err != nil {
		t.Fatalf("%v\n%s", err, strings.Join(lines, "\n"))
	}
	if got := dockerCLI(t, "run", "--rm", image); got != "hello\nhello" {
		t.Errorf("the image says %q", got)
	}
}

// BuildKit looks for a step that it did already without a look at the secrets.
func TestDockerBuildFollowsItsSecrets(t *testing.T) {
	together(t, needs{})
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	d := newDocker(t)
	name := unique("it")
	image := "localhost/virtualfleet/" + name + ":1"
	t.Cleanup(func() { _ = exec.Command("docker", "rmi", image).Run() })
	dir := code(t, map[string]string{"Dockerfile": "FROM " + testImage + "\n" +
		"RUN --mount=type=secret,id=token echo " + name + " && cut -c1-3 /run/secrets/token > /seen && date +%s%N >> /seen\n"})
	build := func(secret string) (seen, when string) {
		t.Helper()
		var lines []string
		b := instance.Build{Image: image, Directory: dir, Secrets: map[string]string{"token": secret}}
		if _, err := d.Build(ctx, b, func(line string) { lines = append(lines, line) }); err != nil {
			t.Fatalf("%v\n%s", err, strings.Join(lines, "\n"))
		}
		seen, when, _ = strings.Cut(dockerCLI(t, "run", "--rm", image, "cat", "/seen"), "\n")
		return seen, when
	}
	first, when := build("one-secret")
	if again, same := build("one-secret"); first != "one" || again != first || same != when {
		t.Errorf("the same secret: %q made at %s, then %q made at %s", first, when, again, same)
	}
	if other, _ := build("two-secret"); other != "two" {
		t.Errorf("another secret, and the step is the one of %q", other)
	}
}

// What the builds of an app left goes away with it, and nothing else.
func TestDockerDeletesTheCacheOfAnApp(t *testing.T) {
	together(t, needs{})
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	d := newDocker(t)
	name := unique("it")
	var steps []instance.CacheStep // of this test, for the last call of cache
	cache := func() string {       // their descriptions
		var out []string
		var id string
		steps = nil
		for line := range strings.Lines(dockerCLI(t, "builder", "du", "--verbose")) {
			if value, ok := strings.CutPrefix(line, "ID:"); ok {
				id = strings.TrimSpace(value)
			}
			if strings.Contains(line, name) {
				out, steps = append(out, line), append(steps, instance.CacheStep{ID: id, UsedAt: time.Now().Add(time.Hour)})
			}
		}
		return strings.Join(out, "")
	}
	defer func() {
		cache()
		if _, err := d.DeleteCache(context.WithoutCancel(ctx), steps); err != nil {
			t.Error(err)
		}
	}()
	build := func(ctx context.Context, owner, recipe string) ([]instance.CacheStep, error) {
		image := "localhost/virtualfleet/" + name + "-" + owner + ":1"
		t.Cleanup(func() { _ = exec.Command("docker", "rmi", image).Run() })
		left, err := d.Build(ctx, instance.Build{Image: image, Owner: name + owner, Directory: code(t, map[string]string{
			"Dockerfile": recipe, "code": name + owner,
		})}, func(line string) { t.Log(line) })
		return slices.DeleteFunc(left.Used, func(s instance.CacheStep) bool { return !s.New }), err
	}
	shared := "FROM " + testImage + "\nRUN echo " + name + "-shared > /shared\n"
	recipe := func(owner string) string {
		return shared + "COPY code /code\nRUN --mount=type=cache,target=/kept echo " + name + "-" + owner + " > /kept/x\n"
	}
	one, err := build(ctx, "one", recipe("one"))
	if err != nil {
		t.Fatal(err)
	}
	two, err := build(ctx, "two", recipe("two"))
	if err != nil {
		t.Fatal(err)
	}
	failed, err := build(ctx, "failed", recipe("failed")+"RUN false\n")
	if instance.CodeOf(err) != instance.CodeInvalid {
		t.Fatalf("the build should fail: %v", err)
	}
	short, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	canceled, err := build(short, "canceled", recipe("canceled")+"RUN sleep 60\n")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("the build should be canceled: %v", err)
	}
	foreign := exec.CommandContext(ctx, "docker", "build", "-q", "-t", name+"-foreign", "-f", "-", code(t, map[string]string{"code": "x"}))
	foreign.Stdin = strings.NewReader(recipe("foreign"))
	if out, err := foreign.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("docker", "rmi", name+"-foreign").Run() })

	for owner, steps := range map[string][]instance.CacheStep{"one": one, "failed": failed, "canceled": canceled} {
		if before := cache(); strings.Count(before, name+"-"+owner) != 2 { // the step, and what it keeps
			t.Errorf("before, %s has %d steps:\n%s", owner, strings.Count(before, name+"-"+owner), before)
		}
		if busy, err := d.DeleteCache(ctx, steps); err != nil || len(busy) > 0 {
			t.Errorf("delete the cache of %s: %v %v", owner, busy, err)
		}
		after := cache()
		if strings.Contains(after, name+"-"+owner) {
			t.Errorf("%s left something:\n%s", owner, after)
		}
		for _, other := range []string{"-shared", "-two", "-foreign"} {
			if !strings.Contains(after, name+other) {
				t.Errorf("deleting %s took %s away", owner, other)
			}
		}
	}
	if busy, err := d.DeleteCache(ctx, one); err != nil || len(busy) > 0 {
		t.Errorf("a second time: %v %v", busy, err)
	}
	if use, err := d.CacheUse(ctx, one); err != nil || use.Own != 0 || use.Size == 0 {
		t.Errorf("what is gone takes room: %+v %v", use, err)
	}
	if use, err := d.CacheUse(ctx, two); err != nil || use.Own == 0 || use.Own > use.Size {
		t.Errorf("room of the cache = %+v %v", use, err)
	}
}

// Only what this test built is given to the trim: the cache of the machine is shared. It
// runs alone: a build that ends at the same time as another may take its steps for its own.
func TestDockerTrimsTheCacheOfBuilds(t *testing.T) {
	alone(t)
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	d := newDocker(t)
	name := unique("it")
	var all []instance.CacheStep
	defer func() {
		if _, err := d.DeleteCache(context.WithoutCancel(ctx), all); err != nil {
			t.Error(err)
		}
	}()
	// Each one leaves 20 MiB in a directory that its steps keep, which no image holds.
	build := func(owner string) (string, []instance.CacheStep) {
		t.Helper()
		image := "localhost/virtualfleet/" + name + "-" + owner + ":1"
		t.Cleanup(func() { _ = exec.Command("docker", "rmi", image).Run() })
		left, err := d.Build(ctx, instance.Build{Image: image, Owner: name + owner, Directory: code(t, map[string]string{
			"Dockerfile": "FROM " + testImage + "\nRUN --mount=type=cache,target=/kept dd if=/dev/urandom of=/kept/" +
				name + "-" + owner + " bs=1M count=20 && echo " + name + "-" + owner + " > /made\nCMD [\"cat\", \"/made\"]\n",
		})}, func(line string) { t.Log(line) })
		if err != nil {
			t.Fatal(err)
		}
		made := slices.DeleteFunc(left.Used, func(s instance.CacheStep) bool { return !s.New })
		all = append(all, made...)
		return image, made
	}
	one, _ := build("one")
	two, newest := build("two")
	own := func(steps []instance.CacheStep) int64 {
		t.Helper()
		use, err := d.CacheUse(ctx, steps)
		if err != nil {
			t.Fatal(err)
		}
		return use.Own
	}
	before, last := own(all), own(newest)
	if before < 40<<20 || last < 20<<20 {
		t.Fatalf("the builds left %d, the last one %d", before, last)
	}
	if freed, err := d.TrimCache(ctx, all, before); err != nil || freed != 0 {
		t.Fatalf("within the limit: %d %v", freed, err)
	}
	limit := last + 5<<20
	freed, err := d.TrimCache(ctx, all, limit)
	if err != nil || freed < 20<<20 {
		t.Fatalf("freed %d %v", freed, err)
	}
	if after := own(all); after > limit {
		t.Errorf("%d stays, over the limit of %d", after, limit)
	}
	if after := own(newest); after < 20<<20 {
		t.Errorf("the last build lost what it keeps: %d of %d", after, last)
	}
	for _, image := range []string{one, two} { // the versions kept
		if out := dockerCLI(t, "run", "--rm", image); !strings.Contains(out, name) {
			t.Errorf("%s: %s", image, out)
		}
	}
}
