// Package backup copies the data of the hub to a storage and back. The storage is a bucket or a
// directory with this inside:
//
//	kazami-<hub>/backups/<time>-<key>.enc    a list of files, one for every backup
//	kazami-<hub>/parts/<key>/<xx>/<name>     the files themselves
//
// The files of the hub do not change after they are written, so a file goes to the storage once,
// and every backup is complete by itself: there is no chain to restore. Everything is encrypted
// before it leaves the hub.
package backup

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/crypto"
)

// What a backup contains.
const (
	All      = "all"
	NoLogs   = "no_logs"
	Settings = "settings"
)

// Contents lists the choices.
var Contents = []string{All, NoLogs, Settings}

const (
	format     = 1
	hubPrefix  = "kazami-"
	nameFormat = "20060102T150405Z"
	listEnd    = ".enc"
	metaFile   = "meta.db"
	dataDir    = "data"

	workers = 4
	tries   = 3
)

// Errors.
var (
	ErrNone     = errors.New("there are no backups here")
	ErrNotFound = errors.New("there is no such backup")
	ErrSeveral  = errors.New("there are backups of several hubs here")
)

// Storage is where backups are.
type Storage interface {
	// List calls fn for every file whose name begins with prefix.
	List(ctx context.Context, prefix string, fn func(name string, size int64) error) error
	// Dirs lists the directories whose names begin with prefix.
	Dirs(ctx context.Context, prefix string) ([]string, error)
	Put(ctx context.Context, name string, r io.Reader, size int64) error
	Get(ctx context.Context, name string) (io.ReadCloser, error)
	Delete(ctx context.Context, name string) error
}

// Manifest is the list of files of a backup.
type Manifest struct {
	Format    int       `json:"format"`
	Hub       string    `json:"hub"`
	Version   string    `json:"version"` // of the program
	CreatedAt time.Time `json:"createdAt"`
	Contents  string    `json:"contents"`
	Traces    bool      `json:"traces,omitempty"`
	Stores    []Store   `json:"stores"`
	// Skipped are the stores that could not be read.
	Skipped []string `json:"skipped,omitempty"`
	Files   []File   `json:"files"`
}

// Store is the data of a project. The names are for people.
type Store struct {
	Org     string `json:"org"`
	OrgSlug string `json:"orgSlug"`
	Store   string `json:"store"`
	Project string `json:"project,omitempty"` // id, empty for data without a project
	Name    string `json:"name,omitempty"`
}

// Dir is the place of the store in the data directory.
func (s Store) Dir() string { return path.Join(dataDir, s.Org, s.Store) }

// String names the store in messages.
func (s Store) String() string {
	if s.Project == "" {
		return s.OrgSlug + " (data without a project)"
	}
	return s.OrgSlug + "/" + s.Project
}

// File is a file of the data directory.
type File struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"modTime"` // nanoseconds
	SHA256  []byte `json:"sha256"`
}

// Bytes is the size of all files.
func (m Manifest) Bytes() (n int64) {
	for _, f := range m.Files {
		n += f.Size
	}
	return n
}

// Found is a backup in a storage.
type Found struct {
	Hub  string
	Name string // the time, for example 20261222T030000Z
	Key  string // id of the master key
}

func (f Found) at() string { return hubPrefix + f.Hub + "/backups/" + f.Name + "-" + f.Key + listEnd }

// Time is when the backup began.
func (f Found) Time() time.Time {
	t, _ := time.Parse(nameFormat, f.Name) // checked by List
	return t
}

func parts(hub, key string) string { return hubPrefix + hub + "/parts/" + key + "/" }

func partOf(hub string, keys *crypto.Keys, sha []byte) string {
	name := keys.PartName([32]byte(sha))
	return parts(hub, keys.ID().String()) + name[:2] + "/" + name
}

// List finds the backups of a hub, the newest first. An empty hub means all of them.
func List(ctx context.Context, st Storage, hub string) ([]Found, error) {
	hubs := []string{hub}
	if hub == "" {
		dirs, err := st.Dirs(ctx, hubPrefix)
		if err != nil {
			return nil, err
		}
		hubs = hubs[:0]
		for _, d := range dirs {
			hubs = append(hubs, strings.TrimPrefix(d, hubPrefix))
		}
	}
	var out []Found
	for _, h := range hubs {
		dir := hubPrefix + h + "/backups/"
		err := st.List(ctx, dir, func(name string, _ int64) error {
			when, key, ok := strings.Cut(strings.TrimSuffix(strings.TrimPrefix(name, dir), listEnd), "-")
			if _, err := time.Parse(nameFormat, when); err == nil && ok && strings.HasSuffix(name, listEnd) {
				out = append(out, Found{Hub: h, Name: when, Key: key})
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	slices.SortFunc(out, func(a, b Found) int { return strings.Compare(b.Name+b.Key, a.Name+a.Key) })
	return out, nil
}

// Load reads the list of files of a backup.
func Load(ctx context.Context, st Storage, keys *crypto.Keys, f Found) (m Manifest, err error) {
	if f.Key != keys.ID().String() {
		return m, fmt.Errorf("%w: the key of this hub is %s, the backup needs %s", crypto.ErrOtherKey, keys.ID(), f.Key)
	}
	raw, err := st.Get(ctx, f.at())
	if err != nil {
		return m, err
	}
	defer func() { _ = raw.Close() }()
	plain, err := keys.OpenFile(f.at(), raw)
	if err != nil {
		return m, err
	}
	z, err := gzip.NewReader(plain)
	if err != nil {
		return m, err
	}
	if err := json.NewDecoder(z).Decode(&m); err != nil {
		return m, fmt.Errorf("read the list of files: %w", err)
	}
	if m.Format != format {
		return m, fmt.Errorf("the backup is made by a newer hub (%s), update this one", m.Version)
	}
	return m, nil
}

func save(ctx context.Context, st Storage, keys *crypto.Keys, f Found, m Manifest) error {
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	if err := errors.Join(json.NewEncoder(z).Encode(m), z.Close()); err != nil {
		return err
	}
	size := crypto.SealedSize(int64(buf.Len()))
	return retry(ctx, func() error {
		sealed, err := keys.SealFile(f.at(), bytes.NewReader(buf.Bytes()))
		if err != nil {
			return err
		}
		return st.Put(ctx, f.at(), sealed, size)
	})
}

// retry repeats what may fail because of the network.
func retry(ctx context.Context, fn func() error) (err error) {
	for n := range tries {
		if err = fn(); err == nil || errors.Is(err, fs.ErrNotExist) ||
			errors.Is(err, crypto.ErrDamaged) || errors.Is(err, crypto.ErrOtherKey) || errors.Is(err, crypto.ErrNotBackup) {
			return err
		}
		if n == tries-1 {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(1+4*n) * time.Second):
		}
	}
	return err
}
