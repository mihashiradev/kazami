package crypto

import (
	"bytes"
	"crypto/rand"
	"io"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFiles(t *testing.T) {
	k := testKeys(t, 1)
	seal := func(name string, plain []byte) []byte {
		r, err := k.SealFile(name, bytes.NewReader(plain))
		require.NoError(t, err)
		out, err := io.ReadAll(r)
		require.NoError(t, err)
		return out
	}
	open := func(k *Keys, name string, sealed []byte) ([]byte, error) {
		r, err := k.OpenFile(name, bytes.NewReader(sealed))
		if err != nil {
			return nil, err
		}
		return io.ReadAll(r)
	}
	for _, size := range []int{0, 1, chunkSize - 1, chunkSize, chunkSize + 1, 3 * chunkSize} {
		plain := make([]byte, size)
		_, _ = rand.Read(plain)
		sealed := seal("a", plain)
		require.EqualValues(t, SealedSize(int64(size)), len(sealed), size)
		got, err := open(k, "a", sealed)
		require.NoError(t, err)
		require.True(t, bytes.Equal(plain, got), size)
	}

	plain := bytes.Repeat([]byte("kazami "), 400_000)
	sealed := seal("a", plain)
	require.NotContains(t, string(sealed), "kazami")
	require.NotEqual(t, sealed, seal("a", plain), "a key must not repeat")
	_, err := open(testKeys(t, 2), "a", sealed)
	require.ErrorIs(t, err, ErrOtherKey)
	_, err = open(k, "b", sealed)
	require.ErrorIs(t, err, ErrDamaged, "a file under another name")
	_, err = open(k, "a", []byte("something else, long enough for a header"))
	require.ErrorIs(t, err, ErrNotBackup)
	_, err = open(k, "a", nil)
	require.ErrorIs(t, err, ErrNotBackup)
	for _, cut := range []int{headerSize, headerSize + chunkSize + tagSize, len(sealed) - 1} {
		_, err = open(k, "a", sealed[:cut])
		require.ErrorIs(t, err, ErrDamaged, "cut at %d", cut)
	}
	for _, at := range []int{headerSize - 1, headerSize, headerSize + chunkSize + tagSize + 5, len(sealed) - 1} {
		bad := bytes.Clone(sealed)
		bad[at] ^= 1
		_, err = open(k, "a", bad)
		require.ErrorIs(t, err, ErrDamaged, "changed at %d", at)
	}
	// Chunks cannot change places.
	swapped := bytes.Clone(sealed)
	const one = chunkSize + tagSize
	copy(swapped[headerSize:], sealed[headerSize+one:headerSize+2*one])
	copy(swapped[headerSize+one:], sealed[headerSize:headerSize+one])
	_, err = open(k, "a", swapped)
	require.ErrorIs(t, err, ErrDamaged)
}

func TestPartName(t *testing.T) {
	a, b := testKeys(t, 1), testKeys(t, 2)
	require.Equal(t, a.PartName([32]byte{1}), a.PartName([32]byte{1}))
	require.NotEqual(t, a.PartName([32]byte{1}), a.PartName([32]byte{2}))
	require.NotEqual(t, a.PartName([32]byte{1}), b.PartName([32]byte{1}))
	// Names of parts in storages depend on this, so it must never change.
	require.Regexp(t, "^[0-9a-f]{64}$", a.PartName([32]byte{1}))
	require.Equal(t, "a7c1c23d", a.ID().String())
}
