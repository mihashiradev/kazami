package backup

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/mihashiradev/kazami/internal/crypto"
)

// Job is one backup to make.
type Job struct {
	To       Storage
	Keys     *crypto.Keys
	Log      *slog.Logger
	Hub      string // id of the hub, so that several hubs can share a bucket
	Version  string
	Now      time.Time
	Contents string
	Traces   bool // copy traces too, if there is any data in the backup
	Keep     int  // how many backups to leave, 0 leaves all
	// Tmp is a new directory on the disk of the data. The job deletes it.
	Tmp string
	// Meta writes a copy of the database to a new file.
	Meta func(ctx context.Context, path string) error
	// Stores are the stores to copy, Snapshot makes links to the files of one of them.
	Stores   []Store
	Snapshot func(ctx context.Context, s Store, dir string) error
	// Progress is called from time to time.
	Progress func(Progress)
}

// Progress tells how far a backup is.
type Progress struct {
	Stores   int   `json:"stores" description:"Projects that are ready"`
	Of       int   `json:"of" description:"All projects"`
	Uploaded int64 `json:"uploaded" description:"Bytes sent so far"`
}

// Result is a finished backup.
type Result struct {
	Found
	Bytes    int64 // the size of the data
	Uploaded int64 // what was not in the storage before
	Skipped  []string
}

// writer is a job in progress.
type writer struct {
	Job
	known    map[string]int64 // parts in the storage by name
	before   map[string]File  // files of the previous backup by path
	uploaded atomic.Int64
	stores   atomic.Int64

	mu   sync.Mutex
	list Manifest
}

// Run makes a backup. Old ones are deleted only after the new one is complete.
func (j Job) Run(ctx context.Context) (Result, error) {
	defer func() { _ = os.RemoveAll(j.Tmp) }()
	if err := os.MkdirAll(j.Tmp, 0o700); err != nil {
		return Result{}, err
	}
	w := &writer{Job: j, known: map[string]int64{}, before: map[string]File{}}
	w.list = Manifest{Format: format, Hub: j.Hub, Version: j.Version, CreatedAt: j.Now.UTC(), Contents: j.Contents, Traces: j.Traces && j.Contents != Settings, Stores: []Store{}, Files: []File{}}
	name := Found{Hub: j.Hub, Name: j.Now.UTC().Format(nameFormat), Key: j.Keys.ID().String()}

	if err := retry(ctx, func() error {
		clear(w.known)
		return j.To.List(ctx, parts(j.Hub, name.Key), func(part string, size int64) error {
			w.known[part] = size
			return nil
		})
	}); err != nil {
		return Result{}, err
	}
	w.remember(ctx)

	if j.Contents != Settings {
		for _, s := range j.Stores {
			if err := w.store(ctx, s); err != nil {
				return Result{}, err
			}
			w.stores.Add(1)
			w.report()
		}
	}
	// The database is the last: a project that has just been created is in it, and its data will
	// be in the next backup. The other way round there would be data that belongs to nobody.
	if err := j.Meta(ctx, filepath.Join(j.Tmp, metaFile)); err != nil {
		return Result{}, err
	}
	if err := w.upload(ctx, j.Tmp, ""); err != nil {
		return Result{}, err
	}
	if err := save(ctx, j.To, j.Keys, name, w.list); err != nil {
		return Result{}, err
	}
	res := Result{Found: name, Bytes: w.list.Bytes(), Uploaded: w.uploaded.Load(), Skipped: w.list.Skipped}
	if len(res.Skipped) > 0 {
		return res, nil // an older backup may have the only copy of what is missing here
	}
	if err := w.rotate(ctx); err != nil {
		// The backup itself is fine, and the next one will try to clean up again.
		j.Log.WarnContext(ctx, "old backups are not deleted", "error", err)
	}
	return res, nil
}

// remember reads the previous backup: its files need no reading again.
func (w *writer) remember(ctx context.Context) {
	list, err := List(ctx, w.To, w.Hub)
	if err == nil {
		for _, f := range list {
			if f.Key != w.Keys.ID().String() {
				continue
			}
			var m Manifest
			if m, err = Load(ctx, w.To, w.Keys, f); err == nil {
				for _, one := range m.Files {
					w.before[one.Path] = one
				}
			}
			break
		}
	}
	if err != nil {
		w.Log.WarnContext(ctx, "the previous backup cannot be read, all files are checked again", "error", err)
	}
}

func (w *writer) report() {
	if w.Progress != nil {
		w.Progress(Progress{Stores: int(w.stores.Load()), Of: len(w.Stores), Uploaded: w.uploaded.Load()})
	}
}

// store copies the data of one project. A store that does not open does not stop the others.
func (w *writer) store(ctx context.Context, s Store) error {
	dir := filepath.Join(w.Tmp, filepath.FromSlash(s.Dir()))
	defer func() { _ = os.RemoveAll(filepath.Join(w.Tmp, dataDir)) }()
	if err := w.Snapshot(ctx, s, dir); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		w.Log.ErrorContext(ctx, "a project is not in the backup", "project", s.String(), "error", err)
		w.list.Skipped = append(w.list.Skipped, s.String())
		return nil
	}
	w.list.Stores = append(w.list.Stores, s)
	return w.upload(ctx, dir, s.Dir())
}

// upload sends the files of a directory that are not in the storage yet.
func (w *writer) upload(ctx context.Context, dir, as string) error {
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(workers)
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && p == dir {
			return nil // a project without data
		}
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		g.Go(func() error { return w.file(ctx, p, path.Join(as, filepath.ToSlash(rel))) })
		return ctx.Err()
	})
	if e := g.Wait(); e != nil {
		return e
	}
	return err
}

func (w *writer) file(ctx context.Context, from, as string) error {
	info, err := os.Stat(from)
	if err != nil {
		return err
	}
	one := File{Path: as, Size: info.Size(), ModTime: info.ModTime().UnixNano()}
	if old, ok := w.before[as]; ok && old.Size == one.Size && old.ModTime == one.ModTime {
		one.SHA256 = old.SHA256
	} else if one.SHA256, err = hashOf(from); err != nil {
		return err
	}
	part := partOf(w.Hub, w.Keys, one.SHA256)
	want := crypto.SealedSize(one.Size)

	w.mu.Lock()
	w.list.Files = append(w.list.Files, one)
	size, ok := w.known[part]
	w.known[part] = want // the same contents may be in another file
	w.mu.Unlock()
	if ok && size == want {
		return nil
	}
	if err := retry(ctx, func() error { return w.send(ctx, from, part, want) }); err != nil {
		return fmt.Errorf("upload %s: %w", as, err)
	}
	w.uploaded.Add(want)
	w.report()
	return nil
}

func (w *writer) send(ctx context.Context, from, part string, size int64) (err error) {
	f, err := os.Open(from) //nolint:gosec // a file of our own snapshot
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	sealed, err := w.Keys.SealFile(part, f)
	if err != nil {
		return err
	}
	return w.To.Put(ctx, part, sealed, size)
}

func hashOf(path string) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // a file of our own snapshot
	if err != nil {
		return nil, err
	}
	h := sha256.New()
	_, err = io.Copy(h, f)
	return h.Sum(nil), errors.Join(err, f.Close())
}

// rotate deletes old backups and then the files that no backup needs.
func (w *writer) rotate(ctx context.Context) error {
	list, err := List(ctx, w.To, w.Hub)
	if err != nil {
		return err
	}
	if w.Keep > 0 && len(list) > w.Keep {
		for _, f := range list[w.Keep:] {
			if err := w.To.Delete(ctx, f.at()); err != nil {
				return err
			}
		}
		list = list[:w.Keep]
	}
	needed, keys := map[string]bool{}, map[string]bool{}
	for _, f := range list {
		keys[f.Key] = true
		if f.Key != w.Keys.ID().String() {
			continue // made before a change of the key, its files are in another directory
		}
		var m Manifest
		if err := retry(ctx, func() (err error) { m, err = Load(ctx, w.To, w.Keys, f); return err }); err != nil {
			return fmt.Errorf("backup %s: %w", f.Name, err) // its files are unknown, so nothing is deleted
		}
		for _, one := range m.Files {
			needed[partOf(w.Hub, w.Keys, one.SHA256)] = true
		}
	}
	var gone []string
	all := hubPrefix + w.Hub + "/parts/"
	if err := w.To.List(ctx, all, func(name string, _ int64) error {
		key, _, _ := strings.Cut(strings.TrimPrefix(name, all), "/")
		if key == w.Keys.ID().String() && !needed[name] || !keys[key] {
			gone = append(gone, name)
		}
		return nil
	}); err != nil {
		return err
	}
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(2 * workers)
	for _, name := range gone {
		g.Go(func() error { return w.To.Delete(ctx, name) })
	}
	return g.Wait()
}
