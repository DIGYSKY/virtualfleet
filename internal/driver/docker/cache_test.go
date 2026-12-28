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
