// Package version records build metadata supplied by the linker.
package version

import "fmt"

// These values are overridden with -ldflags at release time.
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// String renders the build identity.
func String() string {
	return fmt.Sprintf("codeprobe %s (commit %s, built %s)", Version, Commit, Date)
}
