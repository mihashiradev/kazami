// Package version holds build information injected with -ldflags.
package version

// Set at build time, e.g. -X github.com/mihashiradev/kazami/internal/version.Version=1.0.0.
var (
	Version = "dev"
	Commit  = "unknown"
	Date    = "unknown"
)
