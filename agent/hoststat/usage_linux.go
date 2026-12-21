package hoststat

import (
	"errors"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// A container sees only the disks that were mounted before its start.
var errNotVisible = errors.New("the disk was mounted after the agent had started, restart the agent")

func usage(root, mount string) (Usage, error) {
	path := filepath.Join(root, mount)
	if mount != "/" {
		var own, parent unix.Stat_t
		if err := unix.Stat(path, &own); err != nil {
			return Usage{}, err
		}
		if err := unix.Stat(filepath.Dir(path), &parent); err != nil {
			return Usage{}, err
		}
		if own.Dev == parent.Dev { // the size would be of another disk
			return Usage{}, errNotVisible
		}
	}
	var s unix.Statfs_t
	if err := unix.Statfs(path, &s); err != nil {
		return Usage{}, err
	}
	size := uint64(s.Bsize) //nolint:gosec // never negative
	return Usage{Total: s.Blocks * size, Used: (s.Blocks - s.Bfree) * size, Available: s.Bavail * size}, nil
}
