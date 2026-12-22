package logs

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

const snapshots = "snapshots"

// Snapshot makes a consistent copy of the store in a directory on the same disk. The files are
// links: the engine never changes them after writing.
func (s *Store) Snapshot(dir string) error {
	s.db.DebugFlush()
	var errs []error
	for _, path := range s.db.PartitionSnapshotMustCreate("") {
		day := filepath.Base(filepath.Dir(filepath.Dir(path)))
		if len(errs) == 0 {
			if err := link(path, filepath.Join(dir, partitions, day)); err != nil {
				errs = append(errs, err)
			}
		}
		if err := s.db.PartitionSnapshotDelete(path); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func link(from, to string) error {
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o700)
		}
		return os.Link(path, filepath.Join(to, rel)) //nolint:gosec // only the hub writes to its data directory
	})
}

// dropSnapshots removes what a crash in the middle of Snapshot has left.
func dropSnapshots(dir string) error {
	list, err := filepath.Glob(filepath.Join(dir, partitions, "*", snapshots))
	for _, path := range list {
		err = errors.Join(err, os.RemoveAll(path))
	}
	return err
}
