// Package version holds build information injected with -ldflags.
package version

// Repository is where the source, the releases and the images come from.
const Repository = "https://github.com/mihashiradev/kazami"

// Releases tells about the latest release.
const Releases = "https://api.github.com/repos/mihashiradev/kazami/releases/latest"

// Set at build time, e.g. -X github.com/mihashiradev/kazami/internal/version.Version=1.0.0.
var (
	Version = "dev"
	Commit  = "unknown"
	Date    = "unknown"
)
