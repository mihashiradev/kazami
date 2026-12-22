package backup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/mihashiradev/kazami/internal/crypto"
)

// Source is a backup to read.
type Source struct {
	From     Storage
	Keys     *crypto.Keys
	Manifest Manifest
	// Progress gets the number of bytes that are ready.
	Progress func(int64)
}

// Pick finds a backup by its name, the newest one if the name is empty.
func Pick(ctx context.Context, st Storage, keys *crypto.Keys, hub, name string) (Manifest, error) {
	list, err := List(ctx, st, hub)
	if err != nil {
		return Manifest{}, err
	}
	if len(list) == 0 {
		return Manifest{}, ErrNone
	}
	found := list[:0:0]
	hubs := map[string]bool{}
	for _, f := range list {
		if name == "" || f.Name == name {
			found = append(found, f)
			hubs[f.Hub] = true
		}
	}
	if len(found) == 0 {
		return Manifest{}, fmt.Errorf("%w: %s", ErrNotFound, name)
	}
	if len(hubs) > 1 {
		return Manifest{}, ErrSeveral
	}
	return Load(ctx, st, keys, found[0])
}

// Meta reports whether a file is the database.
func (f File) Meta() bool { return f.Path == metaFile }

// Of reports whether a file belongs to a store.
func (f File) Of(s Store) bool { return strings.HasPrefix(f.Path, s.Dir()+"/") }

// Fetch writes the chosen files of the backup into a directory. With an empty directory it only
// checks that they can be read.
func (s Source) Fetch(ctx context.Context, dir string, want func(File) bool) error {
	g, group := errgroup.WithContext(ctx)
	g.SetLimit(workers)
	var ready atomic.Int64
	for _, f := range s.Manifest.Files {
		if !want(f) {
			continue
		}
		if group.Err() != nil {
			break
		}
		g.Go(func() error {
			if err := retry(group, func() error { return s.file(group, dir, f) }); err != nil {
				return fmt.Errorf("%s: %w", f.Path, err)
			}
			if n := ready.Add(f.Size); s.Progress != nil {
				s.Progress(n)
			}
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return err
	}
	return ctx.Err()
}

func (s Source) file(ctx context.Context, dir string, f File) (err error) {
	if len(f.SHA256) != sha256.Size || !filepath.IsLocal(filepath.FromSlash(f.Path)) {
		return crypto.ErrDamaged
	}
	part := partOf(s.Manifest.Hub, s.Keys, f.SHA256)
	raw, err := s.From.Get(ctx, part)
	if err != nil {
		return err
	}
	defer func() { _ = raw.Close() }()
	plain, err := s.Keys.OpenFile(part, raw)
	if err != nil {
		return err
	}
	h := sha256.New()
	if dir == "" {
		_, err = io.Copy(h, plain)
	} else {
		err = write(filepath.Join(dir, filepath.FromSlash(f.Path)), io.TeeReader(plain, h), time.Unix(0, f.ModTime))
	}
	if err == nil && !bytes.Equal(h.Sum(nil), f.SHA256) {
		err = crypto.ErrDamaged
	}
	return err
}

func write(path string, r io.Reader, mod time.Time) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600) //nolint:gosec // the path is checked by the caller
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Chtimes(path, mod, mod) // the next backup recognizes the file by it
}
