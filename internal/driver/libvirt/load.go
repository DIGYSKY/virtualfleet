package libvirt

import (
	"context"
	"fmt"
	"strconv"
	"time"

	golibvirt "github.com/digitalocean/go-libvirt"
	"libvirt.org/go/libvirtxml"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	guestStatsPeriod = 10 // seconds between two reports of the guest on its memory
	guestStatsMaxAge = time.Minute
)

// Measure implements driver.Driver.
func (d *Driver) Measure(ctx context.Context) ([]instance.Measured, error) {
	list, err := d.List(ctx)
	if err != nil {
		return nil, err
	}
	loads, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) (map[string]instance.Load, error) {
		const what = golibvirt.DomainStatsCPUTotal | golibvirt.DomainStatsBalloon | golibvirt.DomainStatsInterface | golibvirt.DomainStatsBlock
		// Without waiting for a VM that is busy with something else.
		const which = golibvirt.ConnectGetAllDomainsStatsRunning | golibvirt.ConnectGetAllDomainsStatsNowait
		records, err := l.ConnectGetAllDomainStats(nil, uint32(what), uint32(which))
		if err != nil {
			return nil, fmt.Errorf("read the load of the domains: %w", err)
		}
		now := time.Now().UTC()
		out := make(map[string]instance.Load, len(records))
		for _, r := range records {
			if load, ok := toLoad(r.Params, now); ok {
				out[formatUUID(r.Dom.UUID)] = load
			}
		}
		return out, nil
	})
	if err != nil {
		return nil, translate(err)
	}
	out := make([]instance.Measured, len(list))
	for i, o := range list {
		out[i].Observed = o
		if load, ok := loads[o.EngineID]; ok && o.State == instance.Running {
			out[i].Load = &load
		}
	}
	return out, nil
}

// toLoad returns false when libvirt could not read the domain.
func toLoad(params []golibvirt.TypedParam, now time.Time) (instance.Load, bool) {
	values := make(map[string]uint64, len(params))
	for _, p := range params {
		switch v := p.Value.I.(type) {
		case uint64:
			values[p.Field] = v
		case uint32:
			values[p.Field] = uint64(v)
		case int64:
			values[p.Field] = uint64(max(v, 0))
		case int32:
			values[p.Field] = uint64(max(v, 0))
		}
	}
	cpu, ok := values[golibvirt.DomainStatsCPUTime]
	if !ok {
		return instance.Load{}, false
	}
	bytes := func(field string) int64 { return int64(values[field]) << 10 } //nolint:gosec // KiB, far below 2^63
	out := instance.Load{Time: now, Resident: bytes(golibvirt.DomainStatsBalloonRss)}
	out.CPUSeconds = float64(cpu) / 1e9
	out.Memory = out.Resident
	_, reported := values[golibvirt.DomainStatsBalloonUsable]
	updated := time.Unix(int64(values[golibvirt.DomainStatsBalloonLastUpdate]), 0) //nolint:gosec // a date
	if total := bytes(golibvirt.DomainStatsBalloonAvailable); reported && total > 0 && now.Sub(updated) < guestStatsMaxAge {
		out.Memory = max(total-bytes(golibvirt.DomainStatsBalloonUsable), 0)
	}
	out.Disk = sum(values, golibvirt.DomainStatsBlockPrefix, golibvirt.DomainStatsBlockCount,
		golibvirt.DomainStatsBlockSuffixWrBytes, golibvirt.DomainStatsBlockSuffixRdBytes)
	out.Network = sum(values, golibvirt.DomainStatsNetPrefix, golibvirt.DomainStatsNetCount,
		golibvirt.DomainStatsNetSuffixRxBytes, golibvirt.DomainStatsNetSuffixTxBytes)
	return out, true
}

// sum adds up the devices of a VM, or returns nil if it has none.
func sum(values map[string]uint64, prefix, count, in, out string) *instance.Transfer {
	if values[count] == 0 {
		return nil
	}
	var t instance.Transfer
	for i := range values[count] {
		device := prefix + strconv.FormatUint(i, 10)
		t.In += values[device+in]
		t.Out += values[device+out]
	}
	return &t
}

// Places implements driver.Driver.
func (d *Driver) Places(ctx context.Context) ([]instance.Place, error) {
	out, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) ([]instance.Place, error) {
		pools, _, err := l.ConnectListAllStoragePools(1, golibvirt.ConnectListStoragePoolsActive)
		if err != nil {
			return nil, fmt.Errorf("list storage pools: %w", err)
		}
		out := make([]instance.Place, 0, len(pools))
		for _, pool := range pools {
			text, err := l.StoragePoolGetXMLDesc(pool, 0)
			if err != nil {
				continue // deleted since the listing
			}
			var parsed libvirtxml.StoragePool
			if err := parsed.Unmarshal(text); err != nil {
				return nil, fmt.Errorf("parse storage pool %s: %w", pool.Name, err)
			}
			place := instance.Place{Engine: instance.Libvirt, Name: pool.Name}
			switch parsed.Type {
			case "dir", "fs", "netfs":
				if parsed.Target == nil {
					continue
				}
				place.Path = parsed.Target.Path
			default:
				_, capacity, used, _, err := l.StoragePoolGetInfo(pool)
				if err != nil {
					continue
				}
				place.Capacity, place.Used = int64(capacity), int64(used) //nolint:gosec // far below 2^63
			}
			out = append(out, place)
		}
		return out, nil
	})
	return out, translate(err)
}
