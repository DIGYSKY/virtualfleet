package libvirt

import (
	"testing"
	"time"

	golibvirt "github.com/digitalocean/go-libvirt"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func TestLoad(t *testing.T) {
	now := time.Unix(10_000, 0)
	params := func(updated uint64) []golibvirt.TypedParam {
		param := func(name string, v any) golibvirt.TypedParam {
			return golibvirt.TypedParam{Field: name, Value: golibvirt.TypedParamValue{I: v}}
		}
		return []golibvirt.TypedParam{
			param("cpu.time", uint64(1_500_000_000)),
			param("balloon.rss", uint64(900)), param("balloon.available", uint64(1000)), param("balloon.usable", uint64(700)),
			param("balloon.last-update", updated),
			param("block.count", uint32(2)), param("block.0.name", "vda"),
			param("block.0.rd.bytes", uint64(5)), param("block.0.wr.bytes", uint64(6)), param("block.1.rd.bytes", uint64(1)),
			param("net.count", uint32(1)), param("net.0.rx.bytes", uint64(7)), param("net.0.tx.bytes", uint64(8)),
		}
	}
	load, ok := toLoad(params(9_990), now)
	if !ok || load.CPUSeconds != 1.5 || load.Memory != 300<<10 || load.Resident != 900<<10 {
		t.Errorf("load = %+v, %v", load, ok)
	}
	if *load.Disk != (instance.Transfer{In: 6, Out: 6}) || *load.Network != (instance.Transfer{In: 7, Out: 8}) {
		t.Errorf("disk = %+v, network = %+v", load.Disk, load.Network)
	}
	if load, _ := toLoad(params(1_000), now); load.Memory != 900<<10 { // the guest has stopped reporting
		t.Errorf("memory = %d, want what qemu takes", load.Memory)
	}
	if _, ok := toLoad(nil, now); ok {
		t.Error("a domain that could not be read has a load")
	}
}
