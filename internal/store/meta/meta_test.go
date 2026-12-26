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

func TestRelativePath(t *testing.T) {
	t.Chdir(t.TempDir())
	s, err := Open(t.Context(), "meta.db")
	require.NoError(t, err)
	require.NoError(t, s.Close(t.Context()))
	require.FileExists(t, "meta.db")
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

func TestSnapshot(t *testing.T) {
	dir := t.TempDir()
	s := openTest(t, filepath.Join(dir, "meta.db"))
	defer func() { require.NoError(t, s.Close(t.Context())) }()
	exec := func(stmt string) {
		_, err := s.write.ExecContext(t.Context(), stmt)
		require.NoError(t, err)
	}
	exec("INSERT INTO backups (id, started_at, contents, state) VALUES ('a', 1, 'all', 'ok'), ('b', 2, 'all', 'running')")

	// The hub goes on writing meanwhile.
	tx, err := s.write.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	_, err = tx.ExecContext(t.Context(), "UPDATE instance SET configured_at = 42")
	require.NoError(t, err)
	path := filepath.Join(dir, "copy.db")
	require.NoError(t, s.Snapshot(t.Context(), path))
	require.NoError(t, tx.Commit())
	require.NoFileExists(t, path+"-wal", "the copy is one file")
	require.Error(t, s.Snapshot(t.Context(), path), "nothing is overwritten")

	c := openTest(t, path)
	defer func() { require.NoError(t, c.Close(t.Context())) }()
	var configured *int64
	var ids string
	require.NoError(t, c.read.QueryRowContext(t.Context(), "SELECT configured_at, (SELECT group_concat(id) FROM backups) FROM instance").Scan(&configured, &ids))
	require.Nil(t, configured)
	require.Equal(t, "a", ids, "the backup itself is not over yet")
}

// before returns the migrations that a hub had before this one.
func before(t *testing.T, number string) fstest.MapFS {
	t.Helper()
	all, err := fs.Sub(embedded, "migrations")
	require.NoError(t, err)
	names, err := fs.Glob(all, "*.sql")
	require.NoError(t, err)
	old := fstest.MapFS{}
	for _, name := range names {
		if name < number {
			raw, err := fs.ReadFile(all, name)
			require.NoError(t, err)
			old[name] = &fstest.MapFile{Data: raw}
		}
	}
	return old
}

// The tables of clusters are made anew for Kubernetes. What Swarm has told must stay.
func TestClustersOfSwarmStay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "meta.db")
	s, err := open(t.Context(), path, before(t, "00028"))
	require.NoError(t, err)
	for _, stmt := range []string{
		"INSERT INTO orgs (id, slug, name, tint, timezone, week_start, time_format, created_at, updated_at) VALUES ('o', 'o', 'o', 'blue', 'UTC', 1, '24', 1, 1)",
		"INSERT INTO clusters (org_id, id, kind, uid, name, speaker, state, created_at, reported_at) VALUES ('o', 'c', 'swarm', 'u', 'edge', 'h', '{}', 1, 2)",
		"INSERT INTO cluster_events VALUES ('o', 'c', 5, 'node_down', 'w1', ''), ('o', 'c', 6, 'node_ready', 'w1', '')",
	} {
		_, err := s.write.ExecContext(t.Context(), stmt)
		require.NoError(t, err)
	}
	require.NoError(t, s.Close(t.Context()))
	s = openTest(t, path)
	defer func() { require.NoError(t, s.Close(t.Context())) }()
	var got string
	require.NoError(t, s.read.QueryRowContext(t.Context(), "SELECT kind || name || reported_at || notes_at || (SELECT group_concat(kind) FROM cluster_events WHERE cluster_id = clusters.id) FROM clusters").Scan(&got))
	require.Equal(t, "swarmedge20node_down,node_ready", got)
	_, err = s.write.ExecContext(t.Context(), "DELETE FROM clusters")
	require.NoError(t, err)
	require.NoError(t, s.read.QueryRowContext(t.Context(), "SELECT count(*) FROM cluster_events").Scan(&got))
	require.Equal(t, "0", got, "events go together with their cluster")
}

func TestDownsamplingStaysOffInOldOrganizations(t *testing.T) {
	path := filepath.Join(t.TempDir(), "meta.db")
	s, err := open(t.Context(), path, before(t, "00011"))
	require.NoError(t, err)
	add := func(id string) {
		_, err := s.write.ExecContext(t.Context(), "INSERT INTO orgs (id, slug, name, tint, timezone, week_start, time_format, created_at, updated_at) VALUES (?1, ?1, ?1, 'blue', 'UTC', 1, '24', 1, 1)", id)
		require.NoError(t, err)
		_, err = s.write.ExecContext(t.Context(), "INSERT INTO org_retention (org_id, metrics_days, logs_days, updated_at) VALUES (?, 30, 14, 1)", id)
		require.NoError(t, err)
	}
	add("old")
	require.NoError(t, s.Close(t.Context()))
	s = openTest(t, path)
	defer func() { require.NoError(t, s.Close(t.Context())) }()
	add("new")
	on := map[string]bool{}
	for _, id := range []string{"old", "new"} {
		var v bool
		require.NoError(t, s.read.QueryRowContext(t.Context(), "SELECT downsample_enabled FROM org_retention WHERE org_id = ?", id).Scan(&v))
		on[id] = v
	}
	require.Equal(t, map[string]bool{"old": false, "new": true}, on)
	var uid string
	require.NoError(t, s.read.QueryRowContext(t.Context(), "SELECT uid FROM instance").Scan(&uid))
	require.Len(t, uid, 16)
}

// More languages have come: everybody keeps the one they have chosen.
func TestLanguagesStay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "meta.db")
	s, err := open(t.Context(), path, before(t, "00030"))
	require.NoError(t, err)
	exec := func(stmt string) {
		_, err := s.write.ExecContext(t.Context(), stmt)
		require.NoError(t, err)
	}
	exec("INSERT INTO orgs (id, slug, name, tint, timezone, week_start, time_format, created_at, updated_at) VALUES ('o', 'o', 'o', 'blue', 'UTC', 1, '24', 1, 1)")
	exec("INSERT INTO users (id, email, name, lang, created_at, updated_at) VALUES ('a', 'a@example.com', 'A', 'uk', 1, 1), ('b', 'b@example.com', 'B', 'ru', 1, 1)")
	exec("INSERT INTO channels (org_id, id, type, name, config, enabled, send_resolved, lang, created_at, updated_at) VALUES ('o', 'c', 'webhook', 'C', '{}', 1, 1, 'uk', 1, 1)")
	require.NoError(t, s.Close(t.Context()))
	s = openTest(t, path)
	defer func() { require.NoError(t, s.Close(t.Context())) }()
	var got string
	require.NoError(t, s.read.QueryRowContext(t.Context(), "SELECT group_concat(lang) || (SELECT lang FROM channels) FROM (SELECT lang FROM users ORDER BY id)").Scan(&got))
	require.Equal(t, "uk,ruuk", got)
	exec("UPDATE users SET lang = 'hu'")
}
