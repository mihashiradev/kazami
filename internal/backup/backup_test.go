package backup

import (
	"bytes"
	"context"
	"errors"
	"hash/crc32"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/crypto"
)

func keysOf(t *testing.T, fill byte) *crypto.Keys {
	t.Helper()
	k, err := crypto.Derive(bytes.Repeat([]byte{fill}, 32))
	require.NoError(t, err)
	return k
}

// memory is a storage in memory that counts what it gets and may fail.
type memory struct {
	mu    sync.Mutex
	files map[string][]byte
	puts  int
	fail  func(op, name string) error
}

func newMemory() *memory { return &memory{files: map[string][]byte{}} }

func (m *memory) check(op, name string) error {
	if m.fail == nil {
		return nil
	}
	return m.fail(op, name)
}

func (m *memory) List(_ context.Context, prefix string, fn func(string, int64) error) error {
	m.mu.Lock()
	names := map[string]int64{}
	for name, b := range m.files {
		if strings.HasPrefix(name, prefix) {
			names[name] = int64(len(b))
		}
	}
	m.mu.Unlock()
	for name, size := range names {
		if err := fn(name, size); err != nil {
			return err
		}
	}
	return m.check("list", prefix)
}

func (m *memory) Dirs(_ context.Context, prefix string) (out []string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	seen := map[string]bool{}
	for name := range m.files {
		if dir, _, ok := strings.Cut(name, "/"); ok && strings.HasPrefix(dir, prefix) && !seen[dir] {
			seen[dir] = true
			out = append(out, dir)
		}
	}
	return out, nil
}

func (m *memory) Put(_ context.Context, name string, r io.Reader, size int64) error {
	b, err := io.ReadAll(r)
	if err := errors.Join(err, m.check("put", name)); err != nil {
		return err
	}
	if int64(len(b)) != size {
		return errors.New("wrong size")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[name] = b
	m.puts++
	return nil
}

func (m *memory) Get(_ context.Context, name string) (io.ReadCloser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.files[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return io.NopCloser(bytes.NewReader(b)), m.check("get", name)
}

func (m *memory) Delete(_ context.Context, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.files, name)
	return nil
}

// hub is a data directory with files that a test can change.
type hub struct {
	t     *testing.T
	files map[string]string // by the path in the data directory
	keys  *crypto.Keys
	now   time.Time
	keep  int
	what  string
	bad   string // a store that does not open
}

func newHub(t *testing.T) *hub {
	return &hub{t: t, keys: keysOf(t, 1), now: time.Date(2026, 5, 10, 3, 0, 0, 0, time.UTC), keep: 2, what: All, files: map[string]string{
		"meta.db":                          "settings 1",
		"data/o1/s1/metrics/A/index":       "index of A",
		"data/o1/s1/metrics/A/chunks/1":    string(bytes.Repeat([]byte{7}, 2_100_000)), // more than a chunk
		"data/o1/s1/logs/partitions/1/x":   "lines",
		"data/o1/_unbound/metrics/B/index": "index of B",
	}}
}

func (h *hub) run(to Storage) (Result, error) {
	put := func(from, to string) error {
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(to, []byte(h.files[from]), 0o600); err != nil {
			return err
		}
		// A file keeps its time as long as it does not change.
		mod := time.Unix(1_700_000_000+int64(crc32.ChecksumIEEE([]byte(h.files[from]))%1000), 0)
		return os.Chtimes(to, mod, mod)
	}
	h.now = h.now.Add(24 * time.Hour)
	return Job{
		To: to, Keys: h.keys, Log: slog.New(slog.DiscardHandler), Hub: "abc", Version: "v1", Now: h.now, Contents: h.what, Keep: h.keep,
		Tmp:    filepath.Join(h.t.TempDir(), "tmp"),
		Stores: []Store{{Org: "o1", OrgSlug: "acme", Store: "s1", Project: "shop", Name: "Shop"}, {Org: "o1", OrgSlug: "acme", Store: "_unbound"}},
		Meta:   func(_ context.Context, path string) error { return put("meta.db", path) },
		Snapshot: func(_ context.Context, s Store, dir string, logs bool) error {
			if s.Store == h.bad {
				return errors.New("broken")
			}
			for name := range h.files {
				rel, ok := strings.CutPrefix(name, s.Dir()+"/")
				if !ok || !logs && strings.HasPrefix(rel, "logs") {
					continue
				}
				if err := put(name, filepath.Join(dir, rel)); err != nil {
					return err
				}
			}
			return nil
		},
	}.Run(h.t.Context())
}

func (h *hub) restore(from Storage, name string) map[string]string {
	h.t.Helper()
	m, err := Pick(h.t.Context(), from, h.keys, "", name)
	require.NoError(h.t, err)
	dir := h.t.TempDir()
	require.NoError(h.t, Source{From: from, Keys: h.keys, Manifest: m}.Fetch(h.t.Context(), dir, func(File) bool { return true }))
	out := map[string]string{}
	require.NoError(h.t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		rel, _ := filepath.Rel(dir, path)
		out[filepath.ToSlash(rel)] = string(raw)
		return err
	}))
	return out
}

func TestBackup(t *testing.T) {
	for name, st := range map[string]Storage{"memory": newMemory(), "directory": Dir(t.TempDir())} {
		t.Run(name, func(t *testing.T) {
			h := newHub(t)
			first, err := h.run(st)
			require.NoError(t, err)
			require.Greater(t, first.Uploaded, int64(2_100_000))
			require.Equal(t, h.files, h.restore(st, ""))
			require.NoError(t, st.List(t.Context(), "", func(name string, _ int64) error {
				require.NotContains(t, name, "shop")
				require.True(t, strings.HasPrefix(name, "kazami-abc/"), name)
				return nil
			}))

			// The next one sends only what is new.
			h.files["meta.db"] = "settings 2"
			h.files["data/o1/s1/metrics/C/index"] = "index of C"
			delete(h.files, "data/o1/s1/metrics/A/index")
			second, err := h.run(st)
			require.NoError(t, err)
			require.Less(t, second.Uploaded, int64(300))
			require.Equal(t, first.Bytes, second.Bytes)
			require.Equal(t, h.files, h.restore(st, ""))
			require.Equal(t, "settings 1", h.restore(st, first.Name)["meta.db"])

			// The third one pushes the first one out together with the files that only it had.
			count := func() (n int) {
				require.NoError(t, st.List(t.Context(), "kazami-abc/parts/", func(string, int64) error { n++; return nil }))
				return n
			}
			before := count()
			h.files["meta.db"] = "settings 3"
			_, err = h.run(st)
			require.NoError(t, err)
			require.Equal(t, before+1-2, count(), "the new database instead of the oldest one and of a block")
			list, err := List(t.Context(), st, "")
			require.NoError(t, err)
			require.Len(t, list, 2)
			require.Equal(t, h.now, list[0].Time())
			_, err = Pick(t.Context(), st, h.keys, "", first.Name)
			require.ErrorIs(t, err, ErrNotFound)
		})
	}
}

func TestContents(t *testing.T) {
	h, st := newHub(t), newMemory()
	h.what = NoLogs
	_, err := h.run(st)
	require.NoError(t, err)
	got := h.restore(st, "")
	require.Len(t, got, 4)
	require.NotContains(t, got, "data/o1/s1/logs/partitions/1/x")
	h.what = Settings
	_, err = h.run(st)
	require.NoError(t, err)
	require.Equal(t, map[string]string{"meta.db": "settings 1"}, h.restore(st, ""))
}

func TestBrokenStoreKeepsOldBackups(t *testing.T) {
	h, st := newHub(t), newMemory()
	h.keep = 1
	first, err := h.run(st)
	require.NoError(t, err)
	h.bad = "s1"
	res, err := h.run(st)
	require.NoError(t, err)
	require.Equal(t, []string{"acme/shop"}, res.Skipped)
	require.Len(t, h.restore(st, ""), 2)
	require.Len(t, h.restore(st, first.Name), 5, "the last good copy is not deleted")
}

func TestKeyRotation(t *testing.T) {
	h, st := newHub(t), newMemory()
	old, err := h.run(st)
	require.NoError(t, err)
	h.keys = keysOf(t, 2)
	res, err := h.run(st)
	require.NoError(t, err)
	require.Equal(t, res.Bytes, h.sizeOf(), "everything is sent again with the new key")
	require.Equal(t, h.files, h.restore(st, ""))
	_, err = Pick(t.Context(), st, h.keys, "", old.Name)
	require.ErrorIs(t, err, crypto.ErrOtherKey)
	_, err = h.run(st)
	require.NoError(t, err)
	for name := range st.files {
		require.NotContains(t, name, old.Key, "the last backup with the old key is gone")
	}
}

func (h *hub) sizeOf() (n int64) {
	for _, s := range h.files {
		n += int64(len(s))
	}
	return n
}

func TestFailures(t *testing.T) {
	h, st := newHub(t), newMemory()
	_, err := h.run(st)
	require.NoError(t, err)

	// A short failure of the network is not noticed.
	failed := map[string]bool{}
	st.fail = func(op, name string) error {
		if op == "put" && !failed[name] {
			failed[name] = true
			return errors.New("connection reset")
		}
		return nil
	}
	h.files["meta.db"] = "settings 2"
	_, err = h.run(st)
	require.NoError(t, err)
	require.Len(t, failed, 2)
	st.fail = nil

	// A backup that has lost a file or has a damaged one says so.
	m, err := Pick(t.Context(), st, h.keys, "abc", "")
	require.NoError(t, err)
	check := func() error {
		return Source{From: st, Keys: h.keys, Manifest: m}.Fetch(t.Context(), "", func(File) bool { return true })
	}
	require.NoError(t, check())
	part := partOf("abc", h.keys, m.Files[0].SHA256)
	good := st.files[part]
	st.files[part] = append(bytes.Clone(good[:len(good)-1]), good[len(good)-1]^1)
	require.ErrorIs(t, check(), crypto.ErrDamaged)
	delete(st.files, part)
	require.ErrorIs(t, check(), fs.ErrNotExist)
	h.keep = 5
	_, err = h.run(st)
	require.NoError(t, err)
	require.Contains(t, st.files, part, "the next backup sends a lost file again")

	// Two hubs in one place do not touch each other.
	h.keep = 1
	st.files["kazami-other/backups/20260101T000000Z-00000001.enc"] = nil
	st.files["kazami-other/parts/00000001/aa/x"] = nil
	_, err = h.run(st)
	require.NoError(t, err)
	require.Contains(t, st.files, "kazami-other/parts/00000001/aa/x")
	_, err = Pick(t.Context(), st, h.keys, "", "")
	require.ErrorIs(t, err, ErrSeveral)
	_, err = Pick(t.Context(), newMemory(), h.keys, "", "")
	require.ErrorIs(t, err, ErrNone)
}
