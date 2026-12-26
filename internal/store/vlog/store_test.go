package vlog

import (
	"flag"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	flag.Parse() // before the settings of the engine, which are flags too
	if err := Setup(slog.New(slog.DiscardHandler), 0); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func TestStoreThatCrashesTheHub(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, guardFile)
	require.NoError(t, os.WriteFile(path, []byte("2"), 0o600))
	s, err := Open(dir, Options{Now: time.Now, Retention: 24 * time.Hour})
	require.NoError(t, err)
	require.NoError(t, s.Close())
	require.NoFileExists(t, path)

	require.NoError(t, os.WriteFile(path, []byte("3"), 0o600))
	o := Options{Now: time.Now, Retention: 24 * time.Hour}
	_, err = Open(dir, o)
	require.ErrorIs(t, err, ErrCrashes)
	o.Now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	s, err = Open(dir, o)
	require.NoError(t, err)
	require.NoError(t, s.Close())
}
