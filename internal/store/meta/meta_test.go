package meta

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"
)

func openTest(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(t.Context(), path)
	require.NoError(t, err)
	return s
}

func TestOpenCreatesAndReopens(t *testing.T) {
	// Characters that are special in a DSN must survive in a path.
	path := filepath.Join(t.TempDir(), "a b%20#c", "meta.db")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))

	s := openTest(t, path)
	_, err := s.write.ExecContext(t.Context(), "UPDATE instance SET configured_at = 42")
	require.NoError(t, err)
	require.NoError(t, s.Close(t.Context()))
	require.FileExists(t, path)
	require.NoFileExists(t, path+"-wal", "a clean close must merge the WAL")

	s = openTest(t, path)
	defer func() { require.NoError(t, s.Close(t.Context())) }()
	var configured, created int64
	require.NoError(t, s.read.QueryRowContext(t.Context(), "SELECT configured_at, created_at FROM instance").Scan(&configured, &created))
	require.Equal(t, int64(42), configured, "migrations must not run twice")
	require.Greater(t, created, int64(1_700_000_000_000), "time is stored in unix milliseconds")
}

func TestPragmas(t *testing.T) {
	s := openTest(t, filepath.Join(t.TempDir(), "meta.db"))
	defer func() { require.NoError(t, s.Close(t.Context())) }()

	for pragma, want := range map[string]string{
		"journal_mode": "wal", "synchronous": "1", "foreign_keys": "1", "busy_timeout": "5000",
	} {
		var w, r string
		require.NoError(t, s.write.QueryRowContext(t.Context(), "PRAGMA "+pragma).Scan(&w))
		require.NoError(t, s.read.QueryRowContext(t.Context(), "PRAGMA "+pragma).Scan(&r))
		require.Equal(t, want, w, "%s on the writer", pragma)
		require.Equal(t, want, r, "%s on a reader", pragma)
	}
	_, err := s.read.ExecContext(t.Context(), "UPDATE instance SET version = 2")
	require.Error(t, err, "the reader pool must reject writes")
}

func TestReadersDoNotWaitForWriter(t *testing.T) {
	s := openTest(t, filepath.Join(t.TempDir(), "meta.db"))
	defer func() { require.NoError(t, s.Close(t.Context())) }()

	tx, err := s.write.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	_, err = tx.ExecContext(t.Context(), "UPDATE instance SET version = 2")
	require.NoError(t, err)

	var version int
	require.NoError(t, s.read.QueryRowContext(t.Context(), "SELECT version FROM instance").Scan(&version))
	require.Equal(t, 1, version)
	require.NoError(t, tx.Commit())
}

func TestUpgradeDowngradeAndFailedMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "meta.db")
	require.NoError(t, openTest(t, path).Close(t.Context()))

	first, err := fs.ReadFile(embedded, "migrations/00001_instance.sql")
	require.NoError(t, err)
	next := fstest.MapFS{"00001_instance.sql": {Data: first}}

	// A migration that fails halfway leaves no trace.
	next["99998_next.sql"] = &fstest.MapFile{Data: []byte("-- +goose Up\nCREATE TABLE extra (id INTEGER);\nINSERT INTO missing VALUES (1);\n")}
	_, err = open(t.Context(), path, next)
	require.Error(t, err)
	s := openTest(t, path)
	var n int
	require.NoError(t, s.read.QueryRowContext(t.Context(), "SELECT count(*) FROM sqlite_master WHERE name = 'extra'").Scan(&n))
	require.Zero(t, n)
	require.NoError(t, s.Close(t.Context()))

	// An older database is upgraded.
	next["99998_next.sql"] = &fstest.MapFile{Data: []byte("-- +goose Up\nCREATE TABLE extra (id INTEGER);\n")}
	s, err = open(t.Context(), path, next)
	require.NoError(t, err)
	require.NoError(t, s.Close(t.Context()))

	// The older hub then refuses to touch it.
	_, err = Open(t.Context(), path)
	require.ErrorIs(t, err, ErrNewerSchema)
}
