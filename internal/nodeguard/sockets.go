package nodeguard

import (
	"encoding/hex"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// listener is a socket that waits for anybody.
type listener struct {
	protocol string
	address  netip.Addr
	port     uint16
	inode    string
	// link is the only interface that it takes, by its number, or 0.
	link int
	// only6 says that an address of all does not take IPv4. It is known by bound.
	only6 bool
}

// bound is what the kernel only tells through its own protocol.
type bound struct {
	link  int
	only6 bool
}

// readListeners reads a table such as /proc/net/tcp6.
func readListeners(table, protocol string) []listener {
	const (
		local, remote, state, inode = 1, 2, 3, 9 // columns
	)
	listens := "0A"
	if protocol == "udp" {
		listens = "07"
	}
	var out []listener
	for line := range strings.Lines(table) {
		f := strings.Fields(line)
		if len(f) <= inode || f[state] != listens {
			continue
		}
		address, port, ok := socketAddress(f[local])
		_, other, ok2 := socketAddress(f[remote])
		if !ok || !ok2 || port == 0 || other != 0 {
			continue
		}
		out = append(out, listener{protocol: protocol, address: address, port: port, inode: f[inode]})
	}
	return out
}

// socketAddress reads an address and a port as the kernel shows them: each group of four
// bytes is in the order of the machine, which is little-endian on all those that
// VirtualFleet runs on.
func socketAddress(text string) (netip.Addr, uint16, bool) {
	a, p, ok := strings.Cut(text, ":")
	raw, err := hex.DecodeString(a)
	port, err2 := strconv.ParseUint(p, 16, 16)
	if !ok || err != nil || err2 != nil || len(raw)%4 != 0 {
		return netip.Addr{}, 0, false
	}
	for i := 0; i < len(raw); i += 4 {
		slices.Reverse(raw[i : i+4])
	}
	address, ok := netip.AddrFromSlice(raw)
	return address.Unmap(), uint16(port), ok
}

// owner is the program that has a socket.
type owner struct {
	program, unit, container string
}

var containerID = regexp.MustCompile(`[0-9a-f]{64}`)

// owners finds who has each of these sockets, by inode. It leaves out those that only
// root may know. nobody says that it found none at all.
func owners(root string, inodes map[string]bool) map[string]owner {
	out := map[string]owner{}
	processes := map[string]string{}
	files, _ := filepath.Glob(filepath.Join(root, "proc/[0-9]*/fd/*"))
	for _, file := range files {
		target, err := os.Readlink(file)
		if err != nil {
			continue
		}
		inode, ok := strings.CutPrefix(target, "socket:[")
		if inode = strings.TrimSuffix(inode, "]"); !ok || !inodes[inode] {
			continue
		}
		process := filepath.Base(filepath.Dir(filepath.Dir(file)))
		// systemd also holds the ports of others: only when nobody else has it does the port
		// belong to it.
		if before, ok := processes[inode]; !ok || before == "1" {
			processes[inode] = process
		}
	}
	for inode, process := range processes {
		dir := filepath.Join(root, "proc", process)
		name, err := os.ReadFile(filepath.Join(dir, "comm")) //nolint:gosec // a file of the kernel
		if err != nil {
			continue
		}
		o := owner{program: strings.TrimSpace(string(name))}
		group, _ := os.ReadFile(filepath.Join(dir, "cgroup")) //nolint:gosec // idem
		o.unit, o.container = placeOf(string(group))
		out[inode] = o
	}
	return out
}

// placeOf reads the control group of a process: the service of systemd, or the container,
// that runs it.
func placeOf(group string) (unit, container string) {
	for line := range strings.Lines(group) {
		parts := strings.SplitN(strings.TrimSpace(line), ":", 3)
		if len(parts) < 3 {
			continue
		}
		for _, part := range slices.Backward(strings.Split(parts[2], "/")) {
			if id := containerID.FindString(part); id != "" {
				return "", id
			}
			if strings.HasSuffix(part, ".service") && unit == "" {
				unit = part
			}
		}
	}
	return unit, ""
}

// defaults reads the tables of the routes, and gives the interfaces that lead to the
// Internet.
func defaults(table, table6 string) []string {
	var out []string
	for line := range strings.Lines(table) {
		if f := strings.Fields(line); len(f) > 7 && f[1] == "00000000" && f[7] == "00000000" {
			out = append(out, f[0])
		}
	}
	for line := range strings.Lines(table6) {
		if f := strings.Fields(line); len(f) > 9 && f[1] == "00" && f[9] != "lo" {
			out = append(out, f[9])
		}
	}
	return out
}
