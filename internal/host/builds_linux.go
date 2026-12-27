package host

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
)

const (
	cgroups    = "/sys/fs/cgroup"
	buildGroup = "virtualfleet-build"
	cpuPeriod  = 100_000 // microseconds
)

// LimitBuilds bounds the memory and the processors that the builds of images may
// use together, and returns the control group that holds them. 0 means no limit.
func LimitBuilds(memory int64, vcpu float64) (string, error) {
	return limitBuilds(cgroups, memory, vcpu)
}

func limitBuilds(root string, memory int64, vcpu float64) (string, error) {
	if _, err := os.Stat(filepath.Join(root, "cgroup.controllers")); err != nil {
		return "", errors.New("the node still uses the first version of the control groups")
	}
	dir := filepath.Join(root, buildGroup)
	if err := os.Mkdir(dir, 0o755); err != nil && !errors.Is(err, fs.ErrExist) { //nolint:gosec // as the others
		return "", err
	}
	limits := map[string]string{"memory.max": "max", "memory.swap.max": "max", "cpu.max": "max"}
	if memory > 0 {
		limits["memory.max"], limits["memory.swap.max"] = strconv.FormatInt(memory, 10), "0"
	}
	if vcpu > 0 {
		limits["cpu.max"] = fmt.Sprintf("%d %d", int64(vcpu*cpuPeriod), cpuPeriod)
	}
	for name, value := range limits {
		err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0o644) //nolint:gosec // as the others
		if errors.Is(err, fs.ErrNotExist) && (name == "memory.swap.max" || value == "max") {
			continue // no swap, or nothing to limit
		}
		if err != nil {
			return "", err
		}
	}
	return "/" + buildGroup, nil
}
