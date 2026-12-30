package agent

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/compose"
	"github.com/DIGYSKY/virtualfleet/internal/dockerfile"
	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/host"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/recipe"
	"github.com/DIGYSKY/virtualfleet/internal/source"
)

const (
	refsTimeout  = 30 * time.Second
	lookTimeout  = 3 * time.Minute // someone is waiting
	fetchTimeout = 15 * time.Minute
	buildTimeout = time.Hour // a first build downloads everything

	minBuildMemory = 1 << 30
)

// Repository implements Agent.
func (l *Local) Repository(ctx context.Context, r source.Repository) (source.Refs, error) {
	ctx, cancel := context.WithTimeout(ctx, refsTimeout)
	defer cancel()
	return source.List(ctx, r)
}

// Holds implements Agent.
func (l *Local) Holds(ctx context.Context, r source.Repository, branch, commit string) (held bool, err error) {
	if l.Builds == "" {
		return false, instance.Errorf(instance.CodeUnavailable, "this node cannot read repositories")
	}
	l.looking.Lock()
	defer l.looking.Unlock()
	ctx, cancel := context.WithTimeout(ctx, lookTimeout)
	defer cancel()
	dir := filepath.Join(l.Builds, "history")
	remove := func() error { return os.RemoveAll(dir) }
	if err := errors.Join(remove(), os.MkdirAll(dir, 0o700)); err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, remove()) }()
	return source.Holds(ctx, r, branch, commit, dir)
}

func (l *Local) builder(in instance.Managed) (driver.Builder, error) {
	d, err := l.driverOf(in, instance.Container)
	if err != nil {
		return nil, err
	}
	b, ok := d.(driver.Builder)
	if !ok || l.Builds == "" {
		return nil, instance.Errorf(instance.CodeUnavailable, "this node cannot build images")
	}
	return b, nil
}

// CheckBuild implements Agent.
func (l *Local) CheckBuild(ctx context.Context, in instance.Managed) error {
	b, err := l.builder(in)
	if err != nil {
		return err
	}
	return b.CheckBuild(ctx)
}

// clone gets one commit in a directory of its own, the same each time: a crash
// leaves one at most. The caller must call remove.
func (l *Local) clone(ctx context.Context, name string, r source.Repository, hash string) (dir string, commit source.Commit, remove func() error, err error) {
	dir = filepath.Join(l.Builds, name)
	remove = func() error { return os.RemoveAll(dir) }
	if err := remove(); err != nil {
		return dir, commit, remove, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return dir, commit, remove, err
	}
	fetch, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	if commit, err = source.Fetch(fetch, r, hash, dir); err != nil && fetch.Err() != nil && ctx.Err() == nil {
		err = instance.Errorf(instance.CodeInvalid, "the clone takes more than %s", fetchTimeout)
	}
	return dir, commit, remove, err
}

// Build implements Agent.
func (l *Local) Build(ctx context.Context, order BuildOrder, log func(line string)) (out Built, err error) {
	b, err := l.builder(order.In)
	if err != nil && (order.Script == "" || l.Builds == "") {
		return out, err
	}
	done, _ := l.trimming.giveWay()
	defer done()
	if !l.building.TryLock() {
		log("=> waiting for the cache of the builds to be cleared")
		l.building.Lock()
	}
	defer l.building.Unlock()
	if order.Compose == nil && order.Script == "" {
		if err := b.CheckBuild(ctx); err != nil {
			return out, err
		}
	}
	if order.Compose != nil && order.Compose.Bundle != nil {
		making, cancel := context.WithTimeout(ctx, buildTimeout)
		defer cancel()
		out.Bundle, out.Cache, err = l.compose(making, b, "", order, log)
		return out, err
	}
	log("=> clone " + order.Repository.URL)
	dir, commit, remove, err := l.clone(ctx, "code", order.Repository, order.Commit)
	defer func() { err = errors.Join(err, remove()) }()
	if err != nil {
		return out, err
	}
	out.Commit = commit
	log(fmt.Sprintf("=> commit %.12s: %s", commit.Hash, commit.Message))

	if order.Script != "" {
		out.Recipe, err = readRecipe(dir, order.Script)
		return out, err
	}
	making, cancel := context.WithTimeout(ctx, buildTimeout)
	defer cancel()
	if order.Compose != nil {
		out.Bundle, out.Cache, err = l.compose(making, b, dir, order, log)
	} else {
		build := order.Build
		build.Directory, build.Owner = dir, order.Owner
		if out.Image, err = readDockerfile(dir, build); err != nil {
			return out, err
		}
		build.Memory, build.VCPU = l.share(order.In)
		out.Cache, err = b.Build(making, build, log)
	}
	if err != nil && making.Err() != nil && ctx.Err() == nil {
		err = instance.Errorf(instance.CodeInvalid, "the build takes more than %s", buildTimeout)
	}
	return out, err
}

// readDockerfile reads the one of a build. The build itself says what is wrong with it.
func readDockerfile(dir string, build instance.Build) (*dockerfile.File, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return new(dockerfile.Read(root, cmp.Or(build.Dockerfile, path.Join(build.Context, dockerfile.Usual)))), nil
}

// compose makes or downloads the images of a file of Compose, and keeps the files
// that its services read. It also says what the builds left.
func (l *Local) compose(ctx context.Context, b driver.Builder, dir string, whole BuildOrder, log func(string)) (_ *compose.Bundle, left instance.BuildCache, err error) {
	order := *whole.Compose
	var bundle compose.Bundle
	if order.Bundle != nil {
		bundle = *order.Bundle
	} else {
		root, err := os.OpenRoot(dir)
		if err != nil {
			return nil, left, err
		}
		defer func() { _ = root.Close() }()
		log("=> read " + order.File)
		if bundle, err = compose.Collect(ctx, root, order.File, order.Options); err != nil {
			return nil, left, err
		}
	}
	plan, err := compose.Read(ctx, bundle, order.Options)
	if err != nil {
		return nil, left, err
	}
	for _, n := range plan.Notes {
		log(n.String())
	}
	if err := compose.RefuseMissing(plan.Missing(order.Options.Grants)); err != nil {
		return nil, left, err // before anything of it runs
	}
	files := make([]instance.File, len(plan.Contents))
	for i, c := range plan.Contents {
		files[i] = instance.File{Path: c.Path, Text: c.Text, UID: c.UID, GID: c.GID, Mode: c.Mode}
		if c.From != "" {
			if files[i].From, err = inCode(dir, c.From); err != nil {
				return nil, left, err
			}
		}
	}
	memory, vcpu := l.share(whole.In)
	downloaded := map[string]bool{}
	reader := ""
	for _, s := range plan.Services {
		if s.Files && reader == "" {
			reader = s.Spec.Image
		}
		if s.Build != nil {
			log("=> build " + s.Name)
			build := *s.Build
			build.Directory, build.Owner, build.Memory, build.VCPU = dir, whole.Owner, memory, vcpu
			one, err := b.Build(ctx, build, log)
			if left.Used = append(left.Used, one.Used...); one.All != nil {
				left.All = one.All
			}
			if err != nil {
				return nil, left, of(s.Name, err)
			}
			continue
		}
		if s.Spec.Pull == "never" || downloaded[s.Spec.Image] { // another service builds it
			continue
		}
		downloaded[s.Spec.Image] = true
		log("=> download " + s.Spec.Image)
		if err := b.Download(ctx, s.Spec.Image, s.Fetch); err != nil {
			return nil, left, of(s.Name, err)
		}
	}
	if len(files) > 0 {
		log("=> keep the files that the containers read")
		if err := b.WriteFiles(ctx, plan.Volume, reader, files); err != nil {
			return nil, left, err
		}
	}
	return &bundle, left, nil
}

// of says which service an error is about.
func of(service string, err error) error {
	var known *instance.Error
	if errors.As(err, &known) {
		return &instance.Error{Code: known.Code, Message: service + ": " + known.Message, Details: known.Details}
	}
	return fmt.Errorf("%s: %w", service, err)
}

// inCode finds a file of the code, and refuses to follow a link out of it.
func inCode(dir, name string) (string, error) {
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	full, err := filepath.EvalSymlinks(filepath.Join(dir, filepath.FromSlash(name)))
	if err != nil {
		return "", err
	}
	if rest, err := filepath.Rel(dir, full); err != nil || !filepath.IsLocal(rest) {
		return "", instance.Errorf(instance.CodeInvalid, "%q is not in the repository", name)
	}
	return full, nil
}

// Look implements Agent.
func (l *Local) Look(ctx context.Context, order LookOrder) (out Outline, err error) {
	if l.Builds == "" {
		return out, instance.Errorf(instance.CodeUnavailable, "this node cannot read repositories")
	}
	l.looking.Lock()
	defer l.looking.Unlock()
	ctx, cancel := context.WithTimeout(ctx, lookTimeout)
	defer cancel()
	dir, _, remove, err := l.clone(ctx, "look", order.Repository, order.Commit)
	defer func() { err = errors.Join(err, remove()) }()
	if err != nil {
		return out, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return out, err
	}
	defer func() { _ = root.Close() }()
	out.Files, out.Dockerfiles, err = compose.Find(root)
	if err != nil {
		return out, err
	}
	for _, name := range out.Dockerfiles {
		out.Images = append(out.Images, dockerfile.Read(root, name))
	}
	if out.Scripts, err = recipe.Find(root); err != nil {
		return out, err
	}
	out.File = order.File
	if out.File == "" && len(out.Files) > 0 {
		out.File = out.Files[0]
	}
	if out.File == "" {
		return out, nil
	}
	options := compose.Options{App: "app", Number: 1, Draft: true}
	bundle, err := compose.Collect(ctx, root, out.File, options)
	// Even when something is wrong, the rest is worth showing.
	plan, problem := compose.Read(ctx, bundle, options)
	if err = errors.Join(err, problem); err != nil && ctx.Err() == nil {
		first, _, _ := strings.Cut(err.Error(), "\n")
		out.Problem = first
	}
	out.Plan = &plan
	return out, ctx.Err()
}

// FileVolumes implements Agent.
func (l *Local) FileVolumes(ctx context.Context, in instance.Managed) ([]string, error) {
	b, err := l.builder(in)
	if err != nil {
		return nil, err
	}
	return b.FileVolumes(ctx)
}

// DeleteFiles implements Agent.
func (l *Local) DeleteFiles(ctx context.Context, in instance.Managed, volume string) error {
	b, err := l.builder(in)
	if err != nil {
		return err
	}
	return b.DeleteFiles(ctx, volume)
}

// DeleteCache implements Agent.
func (l *Local) DeleteCache(ctx context.Context, in instance.Managed, steps []instance.CacheStep) ([]string, error) {
	b, err := l.builder(in)
	if err != nil {
		return nil, err
	}
	done, _ := l.trimming.giveWay()
	defer done()
	l.building.Lock()
	defer l.building.Unlock()
	return b.DeleteCache(ctx, steps)
}

// CacheUse implements Agent.
func (l *Local) CacheUse(ctx context.Context, in instance.Managed, steps []instance.CacheStep) (instance.CacheUse, error) {
	b, err := l.builder(in)
	if err != nil {
		return instance.CacheUse{}, err
	}
	use, err := b.CacheUse(ctx, steps)
	if err == nil && in.ID() == "" { // the disks of a VM are not seen from here
		use.Discard = l.cacheDiscards(ctx)
	}
	return use, err
}

// containerdRoot is where Docker keeps the cache of the builds with the image store of
// containerd, the one of new installations.
const containerdRoot = "/var/lib/containerd"

func (l *Local) cacheDiscards(ctx context.Context) bool {
	paths := []string{containerdRoot}
	if d, err := l.driver(instance.Container); err == nil {
		places, _ := d.Places(ctx)
		for _, p := range places {
			paths = append(paths, p.Path)
		}
	}
	return slices.ContainsFunc(paths, l.Machine.Discards)
}

// ClearCache implements Agent.
func (l *Local) ClearCache(ctx context.Context, in instance.Managed, steps []instance.CacheStep, all bool) error {
	b, err := l.builder(in)
	if err != nil {
		return err
	}
	done, trimmed := l.trimming.giveWay()
	defer done()
	if trimmed { // it lets go of the builds in a moment
		l.building.Lock()
	} else if !l.building.TryLock() { // it would lose the steps that it has just made
		return instance.Errorf(instance.CodeBusy, "a version of an app is being built, or the cache is being cleared: try again once it is done")
	}
	defer l.building.Unlock()
	if all {
		return b.ClearCache(ctx)
	}
	_, err = b.DeleteCache(ctx, steps)
	return err
}

// trimming holds back the automatic trim of the cache: a build and what a person asks
// come first.
type trimming struct {
	mu      sync.Mutex
	waiting int                // who comes first
	stop    context.CancelFunc // of the trim in progress
}

// giveWay ends the trim in progress, and keeps a new one away until done is called.
func (t *trimming) giveWay() (done func(), trimmed bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.waiting++
	if t.stop != nil {
		t.stop()
		trimmed = true
	}
	return func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		t.waiting--
	}, trimmed
}

// TrimCache implements Agent.
func (l *Local) TrimCache(ctx context.Context, in instance.Managed, steps []instance.CacheStep, limit int64) (int64, error) {
	b, err := l.builder(in)
	if err != nil {
		return 0, err
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	t := &l.trimming
	t.mu.Lock()
	if t.waiting > 0 || !l.building.TryLock() {
		t.mu.Unlock()
		return 0, instance.Errorf(instance.CodeBusy, "a version of an app is being built, or the cache is being cleared")
	}
	t.stop = stop
	t.mu.Unlock()
	defer func() {
		t.mu.Lock()
		t.stop = nil
		t.mu.Unlock()
		l.building.Unlock()
	}()
	return b.TrimCache(ctx, steps, limit)
}

// share is what a build may use: half of the memory, and all the cores but one.
// What runs on the node comes first. A VM is a limit of its own.
func (l *Local) share(in instance.Managed) (memory int64, vcpu float64) {
	if in.ID() != "" {
		return 0, 0
	}
	load, err := l.Machine.Load()
	if err != nil {
		if !errors.Is(err, host.ErrUnsupported) {
			l.log.Warn("cannot measure the node: the build has no limit", "error", err)
		}
		return 0, 0
	}
	if load.MemoryTotal > 0 {
		memory = max(load.MemoryTotal/2, minBuildMemory)
	}
	return memory, float64(max(load.Cores-1, 1))
}
