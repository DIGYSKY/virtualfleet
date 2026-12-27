package docker

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// Measure implements driver.Driver.
func (d *Driver) Measure(ctx context.Context) ([]instance.Measured, error) {
	list, err := d.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]instance.Measured, len(list))
	var wg sync.WaitGroup
	slots := make(chan struct{}, inspectWorkers)
	for i, o := range list {
		out[i].Observed = o
		if o.State != instance.Running {
			continue
		}
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			if load, err := d.load(ctx, o.EngineID); err == nil { // else stopped meanwhile
				out[i].Load = &load
			}
		})
	}
	wg.Wait()
	return out, nil
}

func (d *Driver) load(ctx context.Context, id string) (instance.Load, error) {
	ctx, cancel := context.WithTimeout(ctx, statsTimeout)
	defer cancel()
	result, err := d.api.ContainerStats(ctx, id, client.ContainerStatsOptions{})
	if err != nil {
		return instance.Load{}, translate(err)
	}
	defer func() { _ = result.Body.Close() }()
	var stats container.StatsResponse
	if err := json.NewDecoder(result.Body).Decode(&stats); err != nil {
		return instance.Load{}, err
	}
	if stats.CPUStats.CPUUsage.TotalUsage == 0 { // Docker answers with zeros once it has stopped
		return instance.Load{}, instance.Errorf(instance.CodeNotFound, "container %s is not running", id)
	}
	return toLoad(stats), nil
}

func toLoad(stats container.StatsResponse) instance.Load {
	// Like "docker stats", leave out the page cache that can be reclaimed.
	used := stats.MemoryStats.Usage
	if cache := stats.MemoryStats.Stats["inactive_file"]; cache < used {
		used -= cache
	}
	out := instance.Load{
		Time: stats.Read.UTC(), Memory: int64(used), Resident: int64(used), //nolint:gosec // far below 2^63
		Counters: instance.Counters{CPUSeconds: float64(stats.CPUStats.CPUUsage.TotalUsage) / 1e9, Disk: &instance.Transfer{}},
	}
	if out.Time.Year() <= 1 {
		out.Time = time.Now().UTC()
	}
	for _, entry := range stats.BlkioStats.IoServiceBytesRecursive {
		switch strings.ToLower(entry.Op) { // capitalized with cgroup v1
		case "read":
			out.Disk.Out += entry.Value
		case "write":
			out.Disk.In += entry.Value
		}
	}
	// Without its own network, a container shares the one of the host or of
	// another container: its traffic cannot be told apart.
	if len(stats.Networks) > 0 {
		out.Network = &instance.Transfer{}
		for _, n := range stats.Networks {
			out.Network.In += n.RxBytes
			out.Network.Out += n.TxBytes
		}
	}
	return out
}

// Places implements driver.Driver.
func (d *Driver) Places(ctx context.Context) ([]instance.Place, error) {
	d.rootLock.Lock()
	defer d.rootLock.Unlock()
	if d.root == "" { // it only changes when Docker restarts, and rarely then
		info, err := d.api.Info(ctx, client.InfoOptions{})
		if err != nil {
			return nil, translate(err)
		}
		d.root = info.Info.DockerRootDir
	}
	if d.root == "" {
		return nil, nil
	}
	return []instance.Place{{Engine: instance.Docker, Name: string(instance.Docker), Path: d.root}}, nil
}
