package host

import (
	"bufio"
	"cmp"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	ticksPerSecond = 100 // USER_HZ, the same on every architecture Go supports
	sectorSize     = 512 // whatever the disk says
)

// read takes the root of the machine, so that tests can give another one.
func read(root fs.FS) (instance.NodeLoad, error) {
	var out instance.NodeLoad
	for _, step := range []func(fs.FS, *instance.NodeLoad) error{readCPU, readMemory, readNetwork, readDisks} {
		if err := step(root, &out); err != nil {
			return out, err
		}
	}
	return out, nil
}

// fields calls handle with the words of each line.
func fields(root fs.FS, name string, handle func([]string)) error {
	f, err := root.Open(name)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 1<<20) // the line of the interrupts in /proc/stat is long
	for lines.Scan() {
		if words := strings.Fields(lines.Text()); len(words) > 0 {
			handle(words)
		}
	}
	return lines.Err()
}

func number(s string) uint64 {
	n, _ := strconv.ParseUint(s, 10, 64) // the kernel writes numbers there
	return n
}

func readCPU(root fs.FS, out *instance.NodeLoad) error {
	err := fields(root, "proc/stat", func(w []string) {
		switch {
		case w[0] == "cpu":
			// user nice system idle iowait irq softirq steal. The two that
			// follow are already counted in user and nice.
			var busy uint64
			for i, v := range w[1:min(len(w), 9)] {
				if i != 3 && i != 4 {
					busy += number(v)
				}
			}
			out.CPUSeconds = float64(busy) / ticksPerSecond
		case strings.HasPrefix(w[0], "cpu"):
			out.Cores++
		}
	})
	if err == nil && out.Cores == 0 {
		err = fmt.Errorf("no processor in /proc/stat")
	}
	return err
}

func readMemory(root fs.FS, out *instance.NodeLoad) error {
	values := map[string]int64{}
	if err := fields(root, "proc/meminfo", func(w []string) {
		if len(w) > 1 {
			values[w[0]] = int64(number(w[1])) << 10 //nolint:gosec // far below 2^63
		}
	}); err != nil {
		return err
	}
	out.MemoryTotal = values["MemTotal:"]
	available := values["MemAvailable:"]
	// The cache of ZFS is not counted as available, although it is given back.
	arc := map[string]int64{}
	_ = fields(root, "proc/spl/kstat/zfs/arcstats", func(w []string) { // missing without ZFS
		if len(w) == 3 {
			arc[w[0]] = int64(number(w[2])) //nolint:gosec // far below 2^63
		}
	})
	available += max(arc["size"]-arc["c_min"], 0)
	out.Memory = max(out.MemoryTotal-available, 0)
	return nil
}

// readNetwork adds up the physical cards: the traffic of a bridge or of a VPN
// also goes through one of them.
func readNetwork(root fs.FS, out *instance.NodeLoad) error {
	var cards, others instance.Transfer
	found := false
	err := fields(root, "proc/net/dev", func(w []string) {
		// "eth0:123 …" when the number is large, "eth0: 123 …" otherwise.
		name, rest, ok := strings.Cut(strings.Join(w, " "), ":")
		values := strings.Fields(rest)
		if !ok || len(values) < 9 || name == "lo" {
			return
		}
		sum := &others
		if _, err := fs.Stat(root, "sys/class/net/"+name+"/device"); err == nil {
			sum, found = &cards, true
		} else if virtual(name) {
			return
		}
		sum.In += number(values[0])
		sum.Out += number(values[8])
	})
	if !found { // inside a container, for example
		cards = others
	}
	out.Network = &cards
	return err
}

func virtual(card string) bool {
	for _, prefix := range []string{"veth", "br", "docker", "virbr", "vfbr", "vnet", "tap", "tun", "wg", "bond", "dummy"} {
		if strings.HasPrefix(card, prefix) {
			return true
		}
	}
	return false
}

// readDisks adds up the whole disks, not their partitions nor what is built on
// top of them.
func readDisks(root fs.FS, out *instance.NodeLoad) error {
	var sum instance.Transfer
	err := fields(root, "proc/diskstats", func(w []string) {
		if len(w) < 10 {
			return
		}
		if _, err := fs.Stat(root, "sys/block/"+strings.ReplaceAll(w[2], "/", "!")+"/device"); err != nil {
			return
		}
		sum.Out += number(w[5]) * sectorSize
		sum.In += number(w[9]) * sectorSize
	})
	out.Disk = &sum
	return err
}

// mountOf finds in /proc/self/mountinfo the mount point that holds a path.
func mountOf(mounts, path string) string {
	best := "/"
	for line := range strings.Lines(mounts) {
		w := strings.Fields(line)
		if len(w) < 5 {
			continue
		}
		mount := unescape(w[4])
		inside := path == mount || strings.HasPrefix(path, strings.TrimSuffix(mount, "/")+"/")
		if inside && len(mount) >= len(best) {
			best = mount
		}
	}
	return best
}

// discards says whether the filesystem that holds a path tells its disk of each
// deletion as it goes: the mount option "discard". With some disks, deleting gigabytes
// then takes hours. "discard=async", of btrfs, paces itself.
func discards(mounts, path string) bool {
	mount, out := mountOf(mounts, path), false
	for line := range strings.Lines(mounts) {
		w := strings.Fields(line)
		if len(w) < 7 || unescape(w[4]) != mount {
			continue
		}
		options := strings.Split(w[5]+","+w[len(w)-1], ",")
		out = slices.Contains(options, "discard") // the last one mounted there covers the others
	}
	return out
}

// unescape restores the spaces, which the kernel writes in octal.
func unescape(s string) string {
	return strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`).Replace(s)
}

// listening finds the sockets that listen on a port in /proc/net/tcp or
// /proc/net/udp.
func listening(table, network string, port uint16) []string {
	const (
		local, state, inode = 1, 3, 9 // columns
	)
	listen := "0A"
	if network == "udp" {
		listen = "07" // one that waits for anybody
	}
	suffix := fmt.Sprintf(":%04X", port)
	var out []string
	for line := range strings.Lines(table) {
		fields := strings.Fields(line)
		if len(fields) > inode && fields[state] == listen && strings.HasSuffix(fields[local], suffix) {
			out = append(out, fields[inode])
		}
	}
	return out
}

// routes reads /proc/net/route: the ranges that the machine reaches, and the
// gateway of each interface.
func routes(table string) (ranges []netip.Prefix, gateways map[string]netip.Addr) {
	gateways = map[string]netip.Addr{}
	for line := range strings.Lines(table) {
		fields := strings.Fields(line)
		if len(fields) < 8 {
			continue
		}
		destination, ok1 := hexAddress(fields[1])
		gateway, ok2 := hexAddress(fields[2])
		mask, ok3 := hexAddress(fields[7])
		if !ok1 || !ok2 || !ok3 {
			continue // the header
		}
		m := mask.As4()
		ones, _ := net.IPMask(m[:]).Size()
		if ones == 0 {
			if _, known := gateways[fields[0]]; !known && !gateway.IsUnspecified() {
				gateways[fields[0]] = gateway
			}
			continue
		}
		ranges = append(ranges, netip.PrefixFrom(destination, ones).Masked())
	}
	return ranges, gateways
}

const (
	routeDefault = 0x00010000 // RTF_DEFAULT
	routeLearned = 0x00040000 // RTF_ADDRCONF: by the kernel itself, from a router
)

// routes6 reads /proc/net/ipv6_route: the ranges that the machine reaches, and
// the cards where the kernel learned its way to the Internet from a router. It
// forgets it when the machine begins to pass the traffic of others on.
func routes6(table string) (ranges []netip.Prefix, learned []string) {
	for line := range strings.Lines(table) {
		f := strings.Fields(line)
		if len(f) < 10 {
			continue
		}
		raw, err := hex.DecodeString(f[0])
		address, ok := netip.AddrFromSlice(raw)
		bits, err2 := strconv.ParseUint(f[1], 16, 8)
		flags, err3 := strconv.ParseUint(f[8], 16, 32)
		if err != nil || !ok || err2 != nil || err3 != nil || bits > 128 {
			continue
		}
		if bits == 0 {
			if flags&(routeDefault|routeLearned) == routeDefault|routeLearned && !slices.Contains(learned, f[9]) {
				learned = append(learned, f[9])
			}
			continue
		}
		if address.IsGlobalUnicast() {
			ranges = append(ranges, netip.PrefixFrom(address, int(bits)).Masked()) //nolint:gosec // 128 at most
		}
	}
	return ranges, learned
}

// hexAddress reads an address written in the byte order of the machine, which is
// little-endian on every one that VirtualFleet runs on.
func hexAddress(s string) (netip.Addr, bool) {
	n, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return netip.Addr{}, false
	}
	var out [4]byte
	binary.LittleEndian.PutUint32(out[:], uint32(n)) //nolint:gosec // 32 bits
	return netip.AddrFrom4(out), true
}

// distinct sorts ranges and removes the duplicates, and those of the machine to
// itself.
func distinct(ranges []netip.Prefix) []netip.Prefix {
	ranges = slices.DeleteFunc(ranges, func(p netip.Prefix) bool { return p.Addr().IsLoopback() })
	slices.SortFunc(ranges, func(a, b netip.Prefix) int { return cmp.Or(a.Addr().Compare(b.Addr()), a.Bits()-b.Bits()) })
	return slices.Compact(ranges)
}
