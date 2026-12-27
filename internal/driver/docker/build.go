package docker

import (
	"cmp"
	"context"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/moby/buildkit/client"
	"github.com/moby/buildkit/session"
	"github.com/moby/buildkit/session/auth"
	"github.com/moby/buildkit/session/secrets/secretsprovider"
	mobyclient "github.com/moby/moby/client"
	digest "github.com/opencontainers/go-digest"
	"github.com/tonistiigi/fsutil"
	"google.golang.org/grpc"

	"github.com/DIGYSKY/virtualfleet/internal/host"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	defaultDockerfile = "Dockerfile"
	hidden            = "***"
	minHidden         = 4 // letters: hiding a shorter value would hide half of the log
	builderHost       = "registry-1.docker.io"
	frontend          = "dockerfile.v0"
)

// safeBuilds is the first version of Docker whose builds cannot escape to the
// node by the known ways: CVE-2026-147367 and CVE-2026-147368.
var safeBuilds = []int{29, 10, 2}

// olderThan compares versions such as 29.10.2 or 29.10.2-rc.1.
func olderThan(version string, limit []int) bool {
	parts := strings.Split(version, ".")
	for i, want := range limit {
		if i >= len(parts) {
			return true
		}
		digits := parts[i]
		if end := strings.IndexFunc(digits, func(r rune) bool { return r < '0' || r > '9' }); end >= 0 {
			digits = digits[:end]
		}
		got, err := strconv.Atoi(digits)
		if err != nil || got != want {
			return err != nil || got < want
		}
	}
	return strings.Contains(version, "-rc")
}

// CheckBuild implements driver.Builder.
func (d *Driver) CheckBuild(ctx context.Context) error {
	version, err := d.api.ServerVersion(ctx, mobyclient.ServerVersionOptions{})
	if err != nil {
		return translate(err)
	}
	if olderThan(version.Version, safeBuilds) {
		return instance.Errorf(instance.CodeUnavailable,
			"docker %s has known flaws that let a build take over the node: update it to 29.10.2 or later to build images", version.Version)
	}
	return nil
}

// inCode finds a file or a directory of the code, and refuses to leave it, even
// by a link: the code may come from someone who has no right on the node.
func inCode(root, name string) (string, error) {
	outside := instance.Errorf(instance.CodeInvalid, "%q is not in the repository", name)
	if name == "" {
		name = "."
	}
	if !filepath.IsLocal(filepath.FromSlash(name)) {
		return "", outside
	}
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	full, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(name)))
	if errors.Is(err, fs.ErrNotExist) {
		return "", instance.Errorf(instance.CodeInvalid, "the repository has no %q", name)
	}
	if err != nil {
		return "", err
	}
	if rest, err := filepath.Rel(root, full); err != nil || !filepath.IsLocal(rest) {
		return "", outside
	}
	return full, nil
}

// Build implements driver.Builder.
func (d *Driver) Build(ctx context.Context, b instance.Build, log func(line string)) (left instance.BuildCache, err error) {
	if err := d.CheckBuild(ctx); err != nil {
		return left, err
	}
	code, err := inCode(b.Directory, b.Context)
	if err != nil {
		return left, err
	}
	name := cmp.Or(b.Dockerfile, path.Join(b.Context, defaultDockerfile))
	file, err := inCode(b.Directory, name)
	if err != nil {
		return left, err
	}
	if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() {
		return left, instance.Errorf(instance.CodeInvalid, "%q is not a file of the repository", name)
	}
	if info, err := os.Stat(code); err != nil || !info.IsDir() {
		return left, instance.Errorf(instance.CodeInvalid, "%q is not a directory of the repository", b.Context)
	}
	files, err := fsutil.NewFS(code)
	if err != nil {
		return left, err
	}
	recipe, err := fsutil.NewFS(filepath.Dir(file))
	if err != nil {
		return left, err
	}

	attrs := map[string]string{"filename": filepath.Base(file)}
	if b.Target != "" {
		attrs["target"] = b.Target
	}
	if b.Fresh {
		attrs["no-cache"] = ""
	}
	owner := cacheOwner(b)
	if owner != "" { // the directories that steps keep are not shared with the other apps
		attrs["build-arg:BUILDKIT_CACHE_MOUNT_NS"] = owner
	}
	for key, value := range b.Args {
		attrs["build-arg:"+key] = value
	}
	if d.node && (b.Memory > 0 || b.VCPU > 0) {
		group, err := host.LimitBuilds(b.Memory, b.VCPU)
		if err == nil {
			attrs["cgroup-parent"] = group
		} else {
			// Without root, for instance. A node may do without, but nobody should learn it too late.
			log("WARNING: this build may take all the memory and the processors of the node: " + err.Error())
		}
	}
	if len(b.Secrets) > 0 {
		host, err := secretHost(b.Secrets)
		if err != nil {
			return left, err
		}
		attrs["hostname"] = host
	}
	secrets := make(map[string][]byte, len(b.Secrets))
	for id, value := range b.Secrets {
		secrets[id] = []byte(value)
	}

	builder, err := d.buildkit(ctx)
	if err != nil {
		return left, err
	}
	defer func() { _ = builder.Close() }()
	start, err := d.clock(ctx)
	if err != nil {
		return left, err
	}

	progress := make(chan *client.SolveStatus)
	var reading sync.WaitGroup
	reading.Go(func() { newTranscript(log, b.Secrets).follow(progress) })
	_, err = builder.Solve(ctx, nil, client.SolveOpt{
		Frontend: frontend, FrontendAttrs: attrs, SharedKey: owner, // for the copy of the code
		LocalMounts: map[string]fsutil.FS{"context": files, "dockerfile": recipe},
		Exports:     []client.ExportEntry{{Type: "moby", Attrs: map[string]string{"name": b.Image}}},
		Session:     []session.Attachable{secretsprovider.FromMap(secrets), accounts{registries: &d.registries}},
	}, progress) // it closes progress
	reading.Wait()
	left, unknown := d.left(ctx, builder, owner, start)
	if unknown != nil {
		log("WARNING: what this build leaves on the node will stay when the app is deleted: " + unknown.Error())
	}
	switch {
	case ctx.Err() != nil:
		return left, ctx.Err()
	case err != nil:
		return left, instance.Errorf(instance.CodeInvalid, "the build failed: %s", hide(err.Error(), b.Secrets))
	}
	return left, nil
}

// secretHost names the machine where the steps of a build run after its secrets.
// BuildKit does not look at the value of a secret before it takes the result of an
// earlier build: an image would keep what a step did with the former one, or with the
// one of another app. It looks at this name. Some tools write the name of the machine
// in what they make: the sum is slow, so that nobody finds a weak secret from it.
func secretHost(secrets map[string]string) (string, error) {
	var text strings.Builder
	for _, id := range slices.Sorted(maps.Keys(secrets)) {
		_, _ = fmt.Fprintf(&text, "%q=%q\n", id, secrets[id])
	}
	sum, err := pbkdf2.Key(sha256.New, text.String(), []byte("VirtualFleet build secrets"), 600_000, 8)
	if err != nil {
		return "", fmt.Errorf("name the machine of the build: %w", err)
	}
	return "build-" + hex.EncodeToString(sum), nil
}

// accounts opens the registries of the images that a build starts from.
type accounts struct {
	auth.UnimplementedAuthServer
	registries *registries
}

// Register implements session.Attachable.
func (a accounts) Register(server *grpc.Server) { auth.RegisterAuthServer(server, a) }

// Credentials implements auth.AuthServer.
func (a accounts) Credentials(_ context.Context, r *auth.CredentialsRequest) (*auth.CredentialsResponse, error) {
	name := r.GetHost()
	if name == builderHost {
		name = instance.DockerHub
	}
	a.registries.mu.Lock()
	defer a.registries.mu.Unlock()
	account := a.registries.accounts[name] // empty when there is none
	return &auth.CredentialsResponse{Username: account.Username, Secret: account.Password}, nil
}

func hide(text string, secrets map[string]string) string {
	// The longest first: one secret may hold another.
	values := slices.SortedFunc(maps.Values(secrets), func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	for _, value := range values {
		for line := range strings.Lines(value) { // a log is hidden line by line
			if line = strings.TrimSpace(line); len(line) >= minHidden {
				text = strings.ReplaceAll(text, line, hidden)
			}
		}
	}
	return text
}

// transcript turns the progress of a build into lines.
type transcript struct {
	log     func(string)
	secrets map[string]string
	seen    map[digest.Digest]bool
	partial map[digest.Digest]string // the line that has not ended
}

func newTranscript(log func(string), secrets map[string]string) *transcript {
	return &transcript{log: log, secrets: secrets, seen: map[digest.Digest]bool{}, partial: map[digest.Digest]string{}}
}

func (t *transcript) follow(progress <-chan *client.SolveStatus) {
	for s := range progress {
		for _, v := range s.Vertexes {
			if v.Started != nil && !t.seen[v.Digest] && !strings.HasPrefix(v.Name, "[internal]") {
				t.seen[v.Digest] = true
				name := v.Name
				if v.Cached {
					name += " (cached)"
				}
				t.say("=> " + name)
			}
			if v.Completed != nil {
				t.end(v.Digest)
			}
			if v.Error != "" {
				t.say("ERROR: " + v.Error)
			}
		}
		for _, l := range s.Logs {
			text := t.partial[l.Vertex] + string(l.Data)
			for {
				line, rest, found := strings.Cut(text, "\n")
				if !found {
					break
				}
				t.say(line)
				text = rest
			}
			t.partial[l.Vertex] = text
		}
		for _, w := range s.Warnings {
			t.say("WARNING: " + string(w.Short))
		}
	}
	for v := range t.partial {
		t.end(v)
	}
}

func (t *transcript) end(v digest.Digest) {
	if t.partial[v] != "" {
		t.say(t.partial[v])
	}
	delete(t.partial, v)
}

func (t *transcript) say(line string) {
	line = strings.TrimRight(line, "\r")
	if i := strings.LastIndexByte(line, '\r'); i >= 0 { // a progress bar draws over itself
		line = line[i+1:]
	}
	t.log(hide(line, t.secrets))
}
