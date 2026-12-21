package memlimit

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParse(t *testing.T) {
	for text, want := range map[string]Limit{"80%": {Percent: 80}, "2GiB": {Bytes: 2 << 30}, "512MiB": {Bytes: 512 << 20}, "500000000": {Bytes: 5e8}, "0": {}} {
		var l Limit
		require.NoError(t, l.Set(text), text)
		require.Equal(t, want, l, text)
	}
	for _, text := range []string{"", "5%", "100%", "lots", "10MiB", "-1", "99999999999GiB"} {
		require.Error(t, new(Limit).Set(text), text)
	}
	require.EqualValues(t, 2<<30, Limit{Bytes: 2 << 30}.Resolve())
	require.Zero(t, Limit{}.Resolve())
}

func TestAvailable(t *testing.T) {
	root := t.TempDir() + "/"
	put := func(name, text string) {
		require.NoError(t, os.MkdirAll(filepath.Dir(root+name), 0o700))
		require.NoError(t, os.WriteFile(root+name, []byte(text), 0o600))
	}
	require.Zero(t, available(root))
	put("proc/meminfo", "MemTotal:        8000000 kB\nMemFree:          1 kB\n")
	require.EqualValues(t, 8000000<<10, available(root))
	put("sys/fs/cgroup/memory.max", "max\n")
	require.EqualValues(t, 8000000<<10, available(root))
	put("sys/fs/cgroup/memory.max", "1073741824\n")
	require.EqualValues(t, 1<<30, available(root))
}
