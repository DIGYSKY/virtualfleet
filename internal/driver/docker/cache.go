package docker

import (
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
	pruneTimeout = 5 * time.Minute // it may delete gigabytes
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
	filter := make([]string, len(useless))
	for i, id := range useless {
		filter[i] = "id==" + id
	}
	// It keeps the steps that others come from.
	return busy, translate(builder.Prune(ctx, nil, client.PruneAll, client.WithFilter(filter)))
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
		if r.Shared {
			continue
		}
		out.Size += r.Size
		if slices.Contains(useless, r.ID) {
			out.Own += r.Size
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
		last := r.CreatedAt
		if r.LastUsedAt != nil {
			last = *r.LastUsedAt
		}
		switch {
		case !ours || last.Truncate(time.Millisecond).After(at) && !kept(r, cachePrefix):
		case held[r.ID]:
			busy = append(busy, r.ID)
		default:
			useless = append(useless, r.ID)
		}
	}
	return useless, busy
}
