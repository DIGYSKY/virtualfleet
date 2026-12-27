// Package version exposes the build information of the binary.
package version

import (
	"fmt"
	"runtime"
	"runtime/debug"
)

// Set at link time by the Makefile.
var (
	version = "dev"
	commit  = ""
)

// Version returns the released version, or "dev" for a local build.
func Version() string { return version }

// Commit returns the short Git revision the binary was built from, or "unknown".
func Commit() string {
	if commit != "" {
		return commit
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 7 {
				return s.Value[:7]
			}
		}
	}
	return "unknown"
}

// String returns a one-line description of the build.
func String() string {
	return fmt.Sprintf("VirtualFleet %s (commit %s, %s, %s/%s)",
		Version(), Commit(), runtime.Version(), runtime.GOOS, runtime.GOARCH)
}
