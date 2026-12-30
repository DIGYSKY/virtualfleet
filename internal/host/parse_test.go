package host

import (
	"fmt"
	"testing"
	"testing/fstest"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func file(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text)} }

func machine() fstest.MapFS {
	return fstest.MapFS{
		"proc/stat":    file("cpu  100 20 30 1000 50 5 5 40 60 10\ncpu0 1 1 1 1\ncpu1 1 1 1 1\nintr 1 2 3\n"),
		"proc/meminfo": file("MemTotal:       16000 kB\nMemFree:  1000 kB\nMemAvailable:    6000 kB\n"),
		"proc/net/dev": file("Inter-|   Receive |  Transmit\n face |bytes packets\n" +
			"    lo: 9 0 0 0 0 0 0 0 9 0 0 0 0 0 0 0\n" +
			"enp1s0:1000 0 0 0 0 0 0 0 200 0 0 0 0 0 0 0\n" +
			" veth1: 7 0 0 0 0 0 0 0 7 0 0 0 0 0 0 0\n"),
		"sys/class/net/enp1s0/device": file(""),
		"proc/diskstats":              file(" 254 0 vda 10 0 4 0 20 0 8 0 0 0 0\n 254 1 vda1 10 0 4 0 20 0 8 0 0 0 0\n 253 0 dm-0 1 0 4 0 2 0 8 0 0 0 0\n"),
		"sys/block/vda/device":        file(""),
	}
}

func TestRead(t *testing.T) {
	load, err := read(machine())
	if err != nil {
		t.Fatal(err)
	}
	if load.Cores != 2 || load.CPUSeconds != 2 { // without idle, iowait and what is counted twice
		t.Errorf("cpu = %d cores, %g s", load.Cores, load.CPUSeconds)
	}
	if load.MemoryTotal != 16000<<10 || load.Memory != 10000<<10 {
		t.Errorf("memory = %d of %d", load.Memory, load.MemoryTotal)
	}
	if want := (instance.Transfer{In: 1000, Out: 200}); *load.Network != want {
		t.Errorf("network = %+v, want %+v", *load.Network, want)
	}
	if want := (instance.Transfer{In: 8 * 512, Out: 4 * 512}); *load.Disk != want {
		t.Errorf("disk = %+v, want %+v", *load.Disk, want)
	}
}

func TestTheCacheOfZFSIsAvailable(t *testing.T) {
	root := machine()
	root["proc/spl/kstat/zfs/arcstats"] = file("13 1 0x01 147\nname type data\nc_min 4 1024000\nsize 4 5120000\n")
	load, err := read(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := int64(10000<<10 - 4096000); load.Memory != want {
		t.Errorf("memory = %d, want %d", load.Memory, want)
	}
}

func TestWithoutAPhysicalCard(t *testing.T) {
	root := machine()
	delete(root, "sys/class/net/enp1s0/device")
	load, err := read(root)
	if err != nil {
		t.Fatal(err)
	}
	if load.Network.In != 1000 {
		t.Errorf("network = %+v", *load.Network)
	}
}

func TestMountOf(t *testing.T) {
	const mounts = `29 1 254:1 / / rw - ext4 /dev/vda1 rw
30 29 254:2 / /srv rw - ext4 /dev/vdb rw
31 30 254:3 / /srv/my\040data rw - ext4 /dev/vdc rw
`
	for path, want := range map[string]string{
		"/var/lib/docker": "/", "/srv": "/srv", "/srv/x": "/srv", "/srvx": "/", "/srv/my data/pool": "/srv/my data", "/": "/",
	} {
		if got := mountOf(mounts, path); got != want {
			t.Errorf("mountOf(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestListening(t *testing.T) {
	const table = `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000:01BB 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 4242 1 0 100 0 0 10 0
   1: 0100007F:01BB 0100007F:C350 01 00000000:00000000 00:00000000 00000000     0        0 4243 1 0 100 0 0 10 0
   2: 00000000:0016 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 4244 1 0 100 0 0 10 0
`
	if got := listening(table, "tcp", 443); len(got) != 1 || got[0] != "4242" {
		t.Errorf("listening = %v", got)
	}
	packets := `   sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode ref pointer drops
  100: 00000000:0035 00000000:0000 07 00000000:00000000 00:00000000 00000000     0        0 4245 2 0000000000000000 0
  101: 0100007F:0035 0100007F:C350 01 00000000:00000000 00:00000000 00000000     0        0 4246 2 0000000000000000 0
`
	if got := listening(packets, "udp", 53); len(got) != 1 || got[0] != "4245" {
		t.Errorf("listening in UDP = %v", got)
	}
}

func TestRoutes(t *testing.T) {
	table := "Iface\tDestination\tGateway \tFlags\tRefCnt\tUse\tMetric\tMask\t\tMTU\tWindow\tIRTT\n" +
		"enp3s0\t00000000\t0101A8C0\t0003\t0\t0\t100\t00000000\t0\t0\t0\n" +
		"docker0\t000011AC\t00000000\t0001\t0\t0\t0\t0000FFFF\t0\t0\t0\n" +
		"enp3s0\t0001A8C0\t00000000\t0001\t0\t0\t100\t00FFFFFF\t0\t0\t0\n"
	ranges, gateways := routes(table)
	if got := fmt.Sprint(distinct(append(ranges, ranges...))); got != "[172.17.0.0/16 192.168.1.0/24]" {
		t.Errorf("ranges = %s", got)
	}
	if got := fmt.Sprint(gateways); got != "map[enp3s0:192.168.1.1]" {
		t.Errorf("gateways = %s", got)
	}
}

func TestRoutes6(t *testing.T) {
	const none = "00000000000000000000000000000000"
	table := "20010db8000100000000000000000000 40 " + none + " 00 " + none + " 00000100 00000001 00000000 00000001 enp3s0\n" +
		"fe800000000000000000000000000000 40 " + none + " 00 " + none + " 00000100 00000001 00000000 00000001 enp3s0\n" +
		none + " 00 " + none + " 00 fe800000000000000000000000000001 00000400 00000001 00000000 00450003 enp3s0\n" +
		none + " 00 " + none + " 00 fe800000000000000000000000000001 00000400 00000001 00000000 00000003 enp4s0\n" +
		"ff000000000000000000000000000000 08 " + none + " 00 " + none + " 00000100 00000004 00000000 00000001 enp3s0\n"
	ranges, learned := routes6(table)
	// enp4s0 has its route from a program, which keeps it.
	if got := fmt.Sprint(ranges, learned); got != "[2001:db8:1::/64] [enp3s0]" {
		t.Errorf("routes = %s", got)
	}
}

func TestDiscards(t *testing.T) {
	const mounts = `22 1 254:1 / / rw,relatime shared:1 - ext4 /dev/vda1 rw,discard,errors=remount-ro
30 22 254:2 / /var/lib/docker rw,relatime shared:2 - ext4 /dev/vdb rw
31 22 254:3 / /var/lib/containerd rw,discard shared:3 - ext4 /dev/vdc rw
32 22 0:40 / /var/lib/my\040disk rw,relatime - btrfs /dev/vdd rw,discard=async
`
	for path, want := range map[string]bool{
		"/":                         true,
		"/srv/data":                 true,
		"/var/lib/docker":           false,
		"/var/lib/docker/volumes":   false,
		"/var/lib/containerd":       true,
		"/var/lib/my disk/snapshot": false,
	} {
		if got := discards(mounts, path); got != want {
			t.Errorf("%s: %v", path, got)
		}
	}
}
