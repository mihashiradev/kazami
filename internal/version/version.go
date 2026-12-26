// Package version holds build information injected with -ldflags.
package version

import "regexp"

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

var release = regexp.MustCompile(`^v?(\d+\.\d+\.\d+(?:-(?:alpha|beta|rc)[.0-9]*)?)$`)

// Release returns the number of a release, like 1.0.0 or 1.1.0-rc.1, and nothing for other builds: only
// releases have images and charts of their own.
func Release() string {
	if m := release.FindStringSubmatch(Version); m != nil {
		return m[1]
	}
	return ""
}
