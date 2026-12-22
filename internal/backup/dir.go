package backup

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Dir keeps backups in a directory: a network disk, a USB drive.
type Dir string

const unfinished = ".tmp"

func (d Dir) path(name string) string { return filepath.Join(string(d), filepath.FromSlash(name)) }

// List implements Storage.
func (d Dir) List(ctx context.Context, prefix string, fn func(name string, size int64) error) error {
	from := prefix[:strings.LastIndexByte(prefix, '/')+1]
	err := filepath.WalkDir(d.path(from), func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return errors.Join(err, ctx.Err())
		}
		rel, err := filepath.Rel(string(d), path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if !strings.HasPrefix(name, prefix) || strings.HasSuffix(name, unfinished) {
			return nil
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		return fn(name, info.Size())
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// Dirs implements Storage.
func (d Dir) Dirs(_ context.Context, prefix string) (out []string, err error) {
	list, err := os.ReadDir(string(d))
	for _, e := range list {
		if e.IsDir() && strings.HasPrefix(e.Name(), prefix) {
			out = append(out, e.Name())
		}
	}
	return out, err
}

// Put implements Storage.
func (d Dir) Put(_ context.Context, name string, r io.Reader, _ int64) error {
	path := d.path(name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "*"+unfinished)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if err = errors.Join(err, f.Sync(), f.Close()); err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

// Get implements Storage.
func (d Dir) Get(_ context.Context, name string) (io.ReadCloser, error) { return os.Open(d.path(name)) }

// Delete implements Storage.
func (d Dir) Delete(_ context.Context, name string) error {
	if err := os.Remove(d.path(name)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
