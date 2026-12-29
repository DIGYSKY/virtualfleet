package host

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Listener finds the program that listens on a port, in tcp or udp. Its name is empty when
// this one is not allowed to know it.
func (Machine) Listener(network string, port uint16) (name string, found bool) {
	inodes := map[string]bool{}
	for _, table := range []string{"/proc/net/" + network, "/proc/net/" + network + "6"} {
		data, err := os.ReadFile(table) //nolint:gosec // a table of the kernel
		if err == nil {
			for _, inode := range listening(string(data), network, port) {
				inodes["socket:["+inode+"]"] = true
			}
		}
	}
	if len(inodes) == 0 {
		return "", false
	}
	holder := ""
	files, _ := filepath.Glob("/proc/[0-9]*/fd/*")
	for _, file := range files {
		target, err := os.Readlink(file)
		if err != nil || !inodes[target] {
			continue
		}
		process := strings.Split(file, "/")[2]
		if _, err := strconv.Atoi(process); err != nil {
			continue
		}
		name, err := os.ReadFile("/proc/" + process + "/comm") //nolint:gosec // a number
		if err != nil {
			continue
		}
		if holder = strings.TrimSpace(string(name)); process != "1" {
			break
		}
		// systemd also holds the ports of others, such as those of VirtualFleet: only when
		// nobody else has it does the port belong to it.
	}
	return holder, true
}
