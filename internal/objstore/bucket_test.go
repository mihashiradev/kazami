package objstore

import (
	"bytes"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/objstore/s3test"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
)

func TestBucket(t *testing.T) {
	server := s3test.New(t)
	target := Target{Provider: S3, Endpoint: server.URL, Region: "us-east-1", Bucket: s3test.Bucket, Prefix: "hub/", PathStyle: true, AccessKeyID: s3test.KeyID, Secret: s3test.Secret}
	net := safenet.Net{AllowLoopback: true, Timeout: 5 * time.Second}
	r := target.Check(t.Context(), net)
	require.True(t, r.OK(), "%+v", r.Err)
	require.Empty(t, server.Files())

	b, err := target.Open(net)
	require.NoError(t, err)
	big := bytes.Repeat([]byte("0123456789"), 300_000)
	for i := range 20 {
		require.NoError(t, b.Put(t.Context(), fmt.Sprintf("dir-%d/a/%02d", i%3, i), bytes.NewReader(big[:i*100_000]), int64(i*100_000)))
	}
	require.Contains(t, server.Files(), "hub/dir-1/a/01")
	sizes := map[string]int64{}
	require.NoError(t, b.List(t.Context(), "dir-1/", func(name string, size int64) error { sizes[name] = size; return nil }))
	require.Len(t, sizes, 7)
	require.EqualValues(t, 100_000, sizes["dir-1/a/01"])
	dirs, err := b.Dirs(t.Context(), "dir-")
	require.NoError(t, err)
	require.Equal(t, []string{"dir-0", "dir-1", "dir-2"}, dirs)
	stop := io.ErrClosedPipe
	require.ErrorIs(t, b.List(t.Context(), "", func(string, int64) error { return stop }), stop)

	f, err := b.Get(t.Context(), "dir-1/a/19")
	require.NoError(t, err)
	got, err := io.ReadAll(f)
	require.NoError(t, err)
	require.NoError(t, f.Close())
	require.True(t, bytes.Equal(big[:1_900_000], got))
	require.NoError(t, b.Delete(t.Context(), "dir-1/a/19"))
	require.NoError(t, b.Delete(t.Context(), "dir-1/a/19"), "it is gone already")

	target.AccessKeyID = "somebody"
	b, err = target.Open(net)
	require.NoError(t, err)
	err = b.Put(t.Context(), "x", bytes.NewReader(nil), 0)
	require.Error(t, err)
	require.Equal(t, "s3.fail.credentials", Reason(err).Key)
}
