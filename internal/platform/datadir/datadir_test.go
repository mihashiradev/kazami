package datadir

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOpenLocksDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "kazami")

	first, err := Open(path)
	require.NoError(t, err)
	require.Equal(t, filepath.Join(path, "meta.db"), first.MetaDB())

	_, err = Open(path)
	require.ErrorIs(t, err, ErrLocked)

	require.NoError(t, first.Close())
	again, err := Open(path)
	require.NoError(t, err)
	require.NoError(t, again.Close())
}
