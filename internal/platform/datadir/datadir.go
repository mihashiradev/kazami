// Package datadir prepares the hub data directory and guards it with a lock,
// so that two hubs never write to the same volume.
package datadir

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrLocked means another hub is already using the directory.
var ErrLocked = errors.New("data directory is used by another kazami-hub process")

// Dir is a locked data directory.
type Dir struct {
	path string
	lock *os.File
}

// Open creates the directory if needed and takes the lock.
func Open(path string) (*Dir, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data directory: %w", err)
	}
	if err := os.MkdirAll(abs, 0o700); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	f, err := os.OpenFile(filepath.Join(abs, ".lock"), os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // the path comes from the operator
	if err != nil {
		return nil, fmt.Errorf("open lock file: %w", err)
	}
	if err := tryLock(f); err != nil {
		_ = f.Close()
		if errors.Is(err, ErrLocked) {
			return nil, fmt.Errorf("%w: %s", ErrLocked, abs)
		}
		return nil, fmt.Errorf("lock data directory: %w", err)
	}
	return &Dir{path: abs, lock: f}, nil
}

// MetaDB is the path of the metadata database.
func (d *Dir) MetaDB() string { return filepath.Join(d.path, "meta.db") }

// Certs is where the certificate of the hub is.
func (d *Dir) Certs() string { return Certs(d.path) }

// Certs is the same for a directory that another process may have open.
func Certs(dir string) string { return filepath.Join(dir, "certs") }

// Path is the absolute path of the directory.
func (d *Dir) Path() string { return d.path }

// Close releases the lock. The OS also releases it if the process dies.
func (d *Dir) Close() error { return d.lock.Close() }
