//go:build unix

package diskusage

import "golang.org/x/sys/unix"

// Of measures the disk of a directory.
func Of(dir string) (Usage, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return Usage{}, err
	}
	size := uint64(st.Bsize) //nolint:gosec,unconvert // the type depends on the system
	return Usage{Total: st.Blocks * size, Free: st.Bavail * size}, nil
}
