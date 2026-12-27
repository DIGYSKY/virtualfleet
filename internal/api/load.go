package api

import (
	"math"
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/metrics"
)

func toLoad(l core.Loads) apiv1.Load {
	out := apiv1.Load{
		Time: l.Time, Warnings: l.Warnings,
		Storage: mapSlice(l.Storage, func(s core.StorageLoad) apiv1.StorageLoad {
			return apiv1.StorageLoad{
				Name: s.Name, Used: s.Used, Capacity: s.Capacity, FullAt: optionalTime(s.FullAt),
				Uses: mapSlice(s.Uses, func(p instance.Place) apiv1.StorageUse {
					return apiv1.StorageUse{Engine: apiv1.Engine(p.Engine), Name: p.Name}
				}),
			}
		}),
		Instances: mapSlice(l.Instances, func(i core.InstanceLoad) apiv1.InstanceLoad {
			return apiv1.InstanceLoad{
				Name: i.Name, Type: apiv1.InstanceType(i.Kind), Cpu: rounded(i.CPU), CpuLimit: i.CPULimit,
				Memory: i.Memory, MemoryLimit: i.MemoryLimit, Resident: i.Resident,
				Network: toNetworkLoad(i.Network), Disk: toDiskLoad(i.Disk),
			}
		}),
	}
	if n := l.Node; n != nil {
		out.Node = &apiv1.NodeLoad{
			Cores: n.Cores, Cpu: rounded(n.CPU), Memory: n.Memory, MemoryTotal: n.MemoryTotal,
			Network: toNetworkLoad(n.Network), Disk: toDiskLoad(n.Disk),
		}
	}
	return out
}

func toNetworkLoad(f *core.Flow) *apiv1.NetworkLoad {
	if f == nil {
		return nil
	}
	return &apiv1.NetworkLoad{Received: math.Round(f.In), Sent: math.Round(f.Out)}
}

func toDiskLoad(f *core.Flow) *apiv1.DiskLoad {
	if f == nil {
		return nil
	}
	return &apiv1.DiskLoad{Read: math.Round(f.Out), Written: math.Round(f.In)}
}

// rounded keeps a thousandth of a core.
func rounded(v *float64) *float64 {
	if v == nil {
		return nil
	}
	out := math.Round(*v*1000) / 1000
	return &out
}

func toHistory(h metrics.History) apiv1.History {
	return apiv1.History{
		From: h.From, Step: int(h.Step / time.Second),
		Series: mapSlice(h.Series, func(s metrics.Series) apiv1.Series {
			point := func(v float64) *float64 {
				if math.IsNaN(v) {
					return nil // JSON has no NaN
				}
				switch s.Metric {
				case metrics.CPU, metrics.Requests, metrics.Errors, metrics.Active:
					return rounded(&v)
				case metrics.Latency:
					v = math.Round(v*1e6) / 1e6
				default:
					v = math.Round(v)
				}
				return &v
			}
			return apiv1.Series{Metric: apiv1.SeriesMetric(s.Metric), Mean: mapSlice(s.Mean, point), Peak: mapSlice(s.Peak, point)}
		}),
	}
}

// fromPeriod applies the default of the contract.
func fromPeriod(period apiv1.HistoryPeriod, until *time.Time) core.HistoryRequest {
	if period == "" {
		period = apiv1.LastDay
	}
	req := core.HistoryRequest{Period: core.Period(period)}
	if until != nil {
		req.Until = *until
	}
	return req
}
