package drivertest

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// OnBuild makes the builds do something, or fail.
func (f *Fake) OnBuild(do func(b instance.Build, log func(string)) error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.building = do
}

// OnRollout says whether the new versions become ready.
func (f *Fake) OnRollout(ready func(instance.Rollout) error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.awaiting = ready
}

// Builds returns what was built.
func (f *Fake) Builds() []instance.Build {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.builds)
}

// CheckBuild implements driver.Builder.
func (f *Fake) CheckBuild(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.down
}

// Build implements driver.Builder. The image is there once it ends.
func (f *Fake) Build(ctx context.Context, b instance.Build, log func(string)) (instance.BuildCache, error) {
	left := f.leave(b)
	f.mu.Lock()
	do := f.building
	f.builds = append(f.builds, b)
	f.mu.Unlock()
	if do != nil {
		if err := do(b, log); err != nil {
			return left, err
		}
	}
	if ctx.Err() != nil {
		return left, ctx.Err()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.images = append(f.images, instance.StoredImage{Kind: f.kind, ID: "sha256:" + b.Image, Name: b.Image, Version: "0", CreatedAt: time.Now()})
	return left, nil
}

// leave keeps a step for the image, and one that all the builds share.
func (f *Fake) leave(b instance.Build) (out instance.BuildCache) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cache == nil {
		f.cache = map[string]time.Time{}
	}
	now := time.Now()
	for _, id := range []string{"base", b.Image} {
		_, there := f.cache[id]
		f.cache[id] = now
		out.Used = append(out.Used, instance.CacheStep{ID: id, UsedAt: now, New: !there})
	}
	out.All = slices.Sorted(maps.Keys(f.cache))
	return out
}

// Cache names what the builds left.
func (f *Fake) Cache() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Sorted(maps.Keys(f.cache))
}

// DeleteCache implements driver.Builder.
func (f *Fake) DeleteCache(_ context.Context, steps []instance.CacheStep) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down != nil {
		return nil, f.down
	}
	for _, s := range steps {
		delete(f.cache, s.ID)
	}
	return nil, nil
}

// TrimCache implements driver.Builder.
func (f *Fake) TrimCache(_ context.Context, steps []instance.CacheStep, limit int64) (freed int64, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down != nil {
		return 0, f.down
	}
	var ours []string
	for _, s := range steps {
		if _, there := f.cache[s.ID]; there {
			ours = append(ours, s.ID)
		}
	}
	slices.SortFunc(ours, func(a, b string) int { return cmp.Or(f.cache[a].Compare(f.cache[b]), cmp.Compare(a, b)) })
	for ; int64(len(ours))*StepSize > limit; ours = ours[1:] {
		delete(f.cache, ours[0])
		freed += StepSize
	}
	return freed, nil
}

// StepSize is what each step of the cache takes.
const StepSize = 1 << 20

// CacheUse implements driver.Builder.
func (f *Fake) CacheUse(_ context.Context, steps []instance.CacheStep) (out instance.CacheUse, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range steps {
		if _, there := f.cache[s.ID]; there {
			out.Own += StepSize
		}
	}
	out.Size = int64(len(f.cache)) * StepSize
	return out, f.down
}

// OnClear makes the next ClearCache take its time.
func (f *Fake) OnClear(do func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clearing = do
}

// ClearCache implements driver.Builder.
func (f *Fake) ClearCache(context.Context) error {
	f.mu.Lock()
	do := f.clearing
	f.mu.Unlock()
	if do != nil {
		do()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down == nil {
		clear(f.cache)
	}
	return f.down
}

// BuildElsewhere leaves a step in the cache, as a build made without VirtualFleet does.
func (f *Fake) BuildElsewhere(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cache == nil {
		f.cache = map[string]time.Time{}
	}
	f.cache[id] = time.Now()
}

// Await implements driver.Roller.
func (f *Fake) Await(_ context.Context, _ instance.Managed, rollout instance.Rollout) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.awaiting == nil {
		return nil
	}
	return f.awaiting(rollout)
}

// Download implements driver.Builder.
func (f *Fake) Download(ctx context.Context, image string, _ bool) error {
	return f.FetchImage(ctx, image)
}

// WriteFiles implements driver.Builder.
func (f *Fake) WriteFiles(_ context.Context, volume, _ string, files []instance.File) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.files == nil {
		f.files = map[string][]instance.File{}
	}
	f.files[volume] = files
	return f.down
}

// FileVolumes implements driver.Builder.
func (f *Fake) FileVolumes(context.Context) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Sorted(maps.Keys(f.files)), f.down
}

// DeleteFiles implements driver.Builder.
func (f *Fake) DeleteFiles(_ context.Context, volume string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.files, volume)
	return f.down
}

// Files returns what was written in a volume.
func (f *Fake) Files(volume string) []instance.File {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.files[volume]
}
