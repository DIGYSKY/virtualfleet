package setup

import (
	"context"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Service is the unit of VirtualFleet.
const Service = "virtualfleet.service"

// Stale says whether the service must start again: it only reads its environment file,
// and gets the groups of the engines, when it starts. In doubt, it must.
func Stale(ctx context.Context, files fs.FS, run func(ctx context.Context, name string, args ...string) (string, error)) bool {
	text, err := run(ctx, "systemctl", "show", Service, "--property=MainPID,ActiveEnterTimestamp", "--timestamp=unix")
	if err != nil {
		return true
	}
	shown := map[string]string{}
	for line := range strings.Lines(text) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		shown[key] = value
	}
	seconds, err := strconv.ParseInt(strings.TrimPrefix(shown["ActiveEnterTimestamp"], "@"), 10, 64)
	if err != nil || seconds == 0 {
		return true
	}
	if info, err := fs.Stat(files, Environment); err == nil && !info.ModTime().Before(time.Unix(seconds, 0)) {
		return true
	}
	status, err := fs.ReadFile(files, path.Join("proc", shown["MainPID"], "status"))
	if err != nil {
		return true
	}
	var has []string
	for line := range strings.Lines(string(status)) {
		if list, ok := strings.CutPrefix(line, "Groups:"); ok {
			has = strings.Fields(list)
		}
	}
	groups, err := fs.ReadFile(files, "etc/group")
	if err != nil {
		return true
	}
	for line := range strings.Lines(string(groups)) {
		if f := strings.Split(line, ":"); len(f) > 2 && (f[0] == "docker" || f[0] == "libvirt") && !slices.Contains(has, f[2]) {
			return true // an engine came since
		}
	}
	return false
}
