package docker

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"slices"
	"strings"
	"time"

	"github.com/moby/buildkit/client"
	mobyclient "github.com/moby/moby/client"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	cachePrefix  = "virtualfleet-" // of what only the builds of one owner share
	cacheTimeout = 30 * time.Second
	pruneTimeout = 30 * time.Minute // it may delete gigabytes, on a slow disk
	// BuildKit dates what a build used when it lets go of it: a moment after the end,
	// or later when the build was canceled.
	cacheMargin  = time.Second
	releaseWait  = 5 * time.Second
	releaseCheck = 100 * time.Millisecond
)

// buildkit talks to the builder of the engine.
func (d *Driver) buildkit(ctx context.Context) (*client.Client, error) {
	builder, err := client.New(ctx, "",
		client.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return d.streams.DialHijack(ctx, "/grpc", "h2c", nil)
		}),
		client.WithSessionDialer(func(ctx context.Context, proto string, meta map[string][]string) (net.Conn, error) {
			return d.streams.DialHijack(ctx, "/session", proto, meta)
		}))
	return builder, translate(err)
}

// clock gives the time of the engine, which may be in a VM.
func (d *Driver) clock(ctx context.Context) (time.Time, error) {
	info, err := d.api.Info(ctx, mobyclient.InfoOptions{})
	if err != nil {
		return time.Time{}, translate(err)
	}
	now, err := time.Parse(time.RFC3339Nano, info.Info.SystemTime)
	if err != nil {
		return now, fmt.Errorf("read the clock of docker: %w", err)
	}
	return now, nil
}

// cacheOwner names what only the builds of one owner share.
func cacheOwner(b instance.Build) string {
	if b.Owner == "" {
		return ""
	}
	return cachePrefix + b.Owner + "/"
}

// left says what a build that just ended left. BuildKit does not say which build made
// a step, but it dates all that a build used when that build ends.
func (d *Driver) left(ctx context.Context, builder *client.Client, owner string, start time.Time) (out instance.BuildCache, err error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cacheTimeout)
	defer cancel()
	end, err := d.clock(ctx)
	if err != nil {
		return out, err
	}
	var list []*client.UsageInfo
	for limit := time.Now().Add(releaseWait); ; time.Sleep(releaseCheck) {
		if list, err = builder.DiskUsage(ctx); err != nil {
			return out, translate(err)
		}
		busy := slices.ContainsFunc(list, func(r *client.UsageInfo) bool {
			return r.InUse && (!r.CreatedAt.Before(start) || kept(r, owner))
		})
		if !busy || time.Now().After(limit) {
			break
		}
	}
	return usedBy(list, owner, start, end), nil
}

// kept says whether a record is a directory that the steps of this owner keep, or
// those of any owner for cachePrefix.
func kept(r *client.UsageInfo, owner string) bool {
	return r.RecordType == client.UsageRecordTypeCacheMount && owner != "" && strings.Contains(r.Description, `with id "`+owner)
}

func usedBy(list []*client.UsageInfo, owner string, start, end time.Time) (out instance.BuildCache) {
	all := make(map[string]*client.UsageInfo, len(list))
	for _, r := range list {
		all[r.ID] = r
		out.All = append(out.All, r.ID)
	}
	seen := map[string]bool{}
	var use func(r *client.UsageInfo)
	use = func(r *client.UsageInfo) {
		if r == nil || seen[r.ID] {
			return
		}
		seen[r.ID] = true
		step := instance.CacheStep{ID: r.ID, UsedAt: r.CreatedAt, New: !r.CreatedAt.Before(start)}
		if r.LastUsedAt != nil {
			step.UsedAt = *r.LastUsedAt
		}
		out.Used = append(out.Used, step)
		for _, id := range r.Parents { // they have no date of their own
			use(all[id])
		}
	}
	for _, r := range list {
		// A directory that steps keep between builds is free before the end.
		if r.LastUsedAt != nil && !r.LastUsedAt.Before(end.Add(-cacheMargin)) ||
			kept(r, owner) {
			use(r)
		}
	}
	return out
}

// DeleteCache implements driver.Builder.
func (d *Driver) DeleteCache(ctx context.Context, steps []instance.CacheStep) (busy []string, err error) {
	ctx, cancel := context.WithTimeout(ctx, pruneTimeout)
	defer cancel()
	builder, err := d.buildkit(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = builder.Close() }()
	list, err := builder.DiskUsage(ctx)
	if err != nil {
		return nil, translate(err)
	}
	useless, busy := unused(list, steps)
	if len(useless) == 0 { // without a filter, it would delete everything
		return busy, nil
	}
	// It keeps the steps that others come from.
	return busy, prune(ctx, builder, useless)
}

// TrimCache implements driver.Builder.
func (d *Driver) TrimCache(ctx context.Context, steps []instance.CacheStep, limit int64) (freed int64, err error) {
	ctx, cancel := context.WithTimeout(ctx, pruneTimeout)
	defer cancel()
	builder, err := d.buildkit(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = builder.Close() }()
	list, err := builder.DiskUsage(ctx)
	if err != nil {
		return 0, translate(err)
	}
	old, freed := oldest(list, steps, limit)
	if len(old) == 0 { // without a filter, it would delete everything
		return 0, nil
	}
	if err := prune(ctx, builder, old); err != nil {
		return 0, err
	}
	return freed, nil
}

// prune deletes these records, but not those that others come from.
func prune(ctx context.Context, builder *client.Client, ids []string) error {
	filter := make([]string, len(ids))
	for i, id := range ids {
		filter[i] = "id==" + id
	}
	return translate(builder.Prune(ctx, nil, client.PruneAll, client.WithFilter(filter)))
}

// oldest picks what to delete so that what DeleteCache would free takes no more than
// limit: what was used the longest ago goes first, and a step never goes before those
// that come from it.
func oldest(list []*client.UsageInfo, steps []instance.CacheStep, limit int64) (ids []string, freed int64) {
	useless, _ := unused(list, steps)
	ours := make(map[string]bool, len(useless))
	for _, id := range useless {
		ours[id] = true
	}
	var total int64
	from := map[string][]*client.UsageInfo{} // the steps that come from each one
	for _, r := range list {
		if ours[r.ID] {
			total += room(r)
		}
		for _, id := range r.Parents {
			from[id] = append(from[id], r)
		}
	}
	if total <= limit {
		return nil, 0
	}
	// A step is as recent as what comes from it, and cannot go while one of those stays.
	type rank struct {
		used   time.Time
		height int
		free   bool
	}
	ranks := map[string]rank{}
	var rankOf func(r *client.UsageInfo) rank
	rankOf = func(r *client.UsageInfo) rank {
		if found, ok := ranks[r.ID]; ok {
			return found
		}
		out := rank{used: lastUse(r), free: ours[r.ID]}
		for _, child := range from[r.ID] {
			under := rankOf(child)
			out.free = out.free && under.free
			out.height = max(out.height, under.height+1)
			if under.used.After(out.used) {
				out.used = under.used
			}
		}
		ranks[r.ID] = out
		return out
	}
	free := slices.DeleteFunc(slices.Clone(list), func(r *client.UsageInfo) bool { return !rankOf(r).free })
	slices.SortFunc(free, func(a, b *client.UsageInfo) int {
		x, y := ranks[a.ID], ranks[b.ID]
		return cmp.Or(x.used.Compare(y.used), cmp.Compare(x.height, y.height), cmp.Compare(a.ID, b.ID))
	})
	for _, r := range free {
		if total-freed <= limit {
			break
		}
		ids = append(ids, r.ID)
		freed += room(r)
	}
	return ids, freed
}

// room is what a record takes on its own.
func room(r *client.UsageInfo) int64 {
	if r.Shared { // an image holds it too
		return 0
	}
	return max(r.Size, 0)
}

func lastUse(r *client.UsageInfo) time.Time {
	if r.LastUsedAt != nil {
		return *r.LastUsedAt
	}
	return r.CreatedAt
}

// CacheUse implements driver.Builder. What an image holds too takes no room of its own.
func (d *Driver) CacheUse(ctx context.Context, steps []instance.CacheStep) (out instance.CacheUse, err error) {
	ctx, cancel := context.WithTimeout(ctx, cacheTimeout)
	defer cancel()
	builder, err := d.buildkit(ctx)
	if err != nil {
		return out, err
	}
	defer func() { _ = builder.Close() }()
	list, err := builder.DiskUsage(ctx)
	if err != nil {
		return out, translate(err)
	}
	return measure(list, steps), nil
}

func measure(list []*client.UsageInfo, steps []instance.CacheStep) (out instance.CacheUse) {
	useless, _ := unused(list, steps)
	for _, r := range list {
		out.Size += room(r)
		if slices.Contains(useless, r.ID) {
			out.Own += room(r)
		}
	}
	return out
}

// ClearCache implements driver.Builder.
func (d *Driver) ClearCache(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, pruneTimeout)
	defer cancel()
	builder, err := d.buildkit(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = builder.Close() }()
	return translate(builder.Prune(ctx, nil, client.PruneAll))
}

// unused finds the steps that nobody used since: the others belong to someone else now.
// What a busy step comes from is busy too. The date of a directory that steps keep says
// nothing: BuildKit changes it after the build, and no one else can use it.
func unused(list []*client.UsageInfo, steps []instance.CacheStep) (useless, busy []string) {
	since := make(map[string]time.Time, len(steps))
	for _, s := range steps {
		since[s.ID] = s.UsedAt
	}
	all := make(map[string]*client.UsageInfo, len(list))
	for _, r := range list {
		all[r.ID] = r
	}
	held := map[string]bool{}
	var hold func(r *client.UsageInfo)
	hold = func(r *client.UsageInfo) {
		if r == nil || held[r.ID] {
			return
		}
		held[r.ID] = true
		for _, id := range r.Parents {
			hold(all[id])
		}
	}
	for _, r := range list {
		if r.InUse {
			hold(r)
		}
	}
	for _, r := range list {
		at, ours := since[r.ID]
		switch {
		case !ours || lastUse(r).Truncate(time.Millisecond).After(at) && !kept(r, cachePrefix):
		case held[r.ID]:
			busy = append(busy, r.ID)
		default:
			useless = append(useless, r.ID)
		}
	}
	return useless, busy
}
