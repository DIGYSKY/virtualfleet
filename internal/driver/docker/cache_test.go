package docker

import (
	"slices"
	"testing"
	"time"

	"github.com/moby/buildkit/client"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func TestCacheOfABuild(t *testing.T) {
	start := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	end := start.Add(time.Minute)
	record := func(id string, created, used time.Time, parents ...string) *client.UsageInfo {
		return &client.UsageInfo{ID: id, CreatedAt: created, LastUsedAt: &used, Parents: parents}
	}
	mount := func(id, name string) *client.UsageInfo {
		r := record(id, start.Add(time.Second), start.Add(10*time.Second))
		r.RecordType, r.Description = client.UsageRecordTypeCacheMount, `cached mount /root/.npm from exec /bin/sh -c npm ci with id "`+name+`/root/.npm"`
		return r
	}
	before := start.Add(-time.Hour)
	list := []*client.UsageInfo{
		record("base", before, before),
		record("copy", start.Add(time.Second), start.Add(time.Second), "base"),
		record("run", start.Add(30*time.Second), end, "copy"),
		mount("npm", "virtualfleet-1/"), mount("npm-of-another", "virtualfleet-12/"),
		record("other-build", start.Add(time.Second), start.Add(20*time.Second), "base"),
		record("old", before, before),
	}
	got := usedBy(list, "virtualfleet-1/", start, end)
	if len(got.All) != len(list) {
		t.Errorf("all = %v", got.All)
	}
	var used []string
	for _, s := range got.Used {
		if s.New {
			s.ID += " (new)"
		}
		used = append(used, s.ID)
	}
	if want := []string{"run (new)", "copy (new)", "base", "npm (new)"}; !slices.Equal(used, want) {
		t.Errorf("used = %v, want %v", used, want)
	}

	list[2].InUse = true
	list[3].LastUsedAt = new(end)
	list[6].LastUsedAt = new(end.Add(time.Hour)) // by someone else
	useless, busy := unused(list, append(got.Used, instance.CacheStep{ID: "unknown", UsedAt: end}, instance.CacheStep{ID: "old", UsedAt: before}))
	if !slices.Equal(useless, []string{"npm"}) || !slices.Equal(busy, []string{"base", "copy", "run"}) {
		t.Errorf("useless = %v, busy = %v", useless, busy)
	}
}

func TestRoomOfTheCache(t *testing.T) {
	at := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	record := func(id string, size int64, used time.Time) *client.UsageInfo {
		return &client.UsageInfo{ID: id, Size: size, CreatedAt: at, LastUsedAt: &used}
	}
	list := []*client.UsageInfo{
		record("ours", 1, at), record("shared", 10, at), record("taken-back", 100, at.Add(time.Hour)), record("busy", 1000, at), record("theirs", 10000, at),
	}
	list[1].Shared, list[3].InUse = true, true
	steps := []instance.CacheStep{{ID: "ours", UsedAt: at}, {ID: "shared", UsedAt: at}, {ID: "taken-back", UsedAt: at}, {ID: "busy", UsedAt: at}, {ID: "gone", UsedAt: at}}
	if got, want := measure(list, steps), (instance.CacheUse{Size: 11101, Own: 1}); got != want {
		t.Errorf("use = %+v, want %+v", got, want)
	}
}

func TestOldestOfTheCache(t *testing.T) {
	at := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	hour := func(n int) time.Time { return at.Add(time.Duration(n) * time.Hour) }
	record := func(id string, size int64, used int, parents ...string) *client.UsageInfo {
		last := hour(used)
		return &client.UsageInfo{ID: id, Size: size, CreatedAt: at, LastUsedAt: &last, Parents: parents}
	}
	list := []*client.UsageInfo{
		// "base" was used long ago, but the recent "app" comes from it: it stays as long.
		record("base", 100, 1), record("app", 10, 5, "base"),
		record("old", 40, 2), record("on-old", 30, 2, "old"),
		record("middle", 20, 3),
		record("theirs", 1000, 0),
		// What someone else built on stays, and so does what it comes from.
		record("below", 50, 0), record("on-below", 5, 0, "below"),
		record("shared", 500, 0),
	}
	list[8].Shared = true
	var steps []instance.CacheStep
	for _, id := range []string{"base", "app", "old", "on-old", "middle", "below", "shared"} {
		steps = append(steps, instance.CacheStep{ID: id, UsedAt: hour(6)})
	}
	// What counts for the limit: 100 + 10 + 40 + 30 + 20 + 50 = 250.
	for limit, want := range map[int64]struct {
		ids   []string
		freed int64
	}{
		250: {},
		249: {[]string{"shared", "on-old"}, 30},
		180: {[]string{"shared", "on-old", "old"}, 70},
		160: {[]string{"shared", "on-old", "old", "middle"}, 90},
		100: {[]string{"shared", "on-old", "old", "middle", "app", "base"}, 200},
		0:   {[]string{"shared", "on-old", "old", "middle", "app", "base"}, 200},
	} {
		ids, freed := oldest(list, steps, limit)
		if !slices.Equal(ids, want.ids) || freed != want.freed {
			t.Errorf("limit %d: %v, %d freed, want %v, %d", limit, ids, freed, want.ids, want.freed)
		}
	}
	list[1].InUse = true // a build holds it, and what it comes from
	if ids, _ := oldest(list, steps, 0); slices.Contains(ids, "app") || slices.Contains(ids, "base") {
		t.Errorf("in use: %v", ids)
	}
}
