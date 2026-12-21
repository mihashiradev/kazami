//go:build integration

package objstore

import (
	"strings"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/platform/dockertest"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
)

// VersityGW is a small S3 server; MinIO no longer publishes images.
func TestCheckAgainstServer(t *testing.T) {
	addr := dockertest.Run(t, "versity/versitygw:v1.0.18", "7070/tcp",
		[]string{"ROOT_ACCESS_KEY=kazami", "ROOT_SECRET_KEY=storage-secret"}, "posix", "/tmp")
	good := Target{Provider: S3, Endpoint: "http://" + addr, Region: "us-east-1", Bucket: "backups", Prefix: "hub/", PathStyle: true,
		AccessKeyID: "kazami", Secret: "storage-secret"}
	net := safenet.Net{AllowLoopback: true, Timeout: 10 * time.Second}

	client, err := good.client(net.Transport())
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		return client.MakeBucket(t.Context(), "backups", minio.MakeBucketOptions{}) == nil
	}, 30*time.Second, 200*time.Millisecond)

	r := good.Check(t.Context(), net)
	require.True(t, r.OK(), "%+v", r)
	require.Len(t, r.Steps, 6)
	for obj := range client.ListObjects(t.Context(), "backups", minio.ListObjectsOptions{Recursive: true}) {
		t.Errorf("the check left %s behind", obj.Key)
	}

	for want, change := range map[string]func(*Target){
		"s3.fail.credentials": func(x *Target) { x.Secret = "wrong-secret" },
		"s3.fail.noBucket":    func(x *Target) { x.Bucket = "missing" },
		"net.refused":         func(x *Target) { x.Endpoint = "http://127.0.0.1:1" },
		"net.tls":             func(x *Target) { x.Endpoint = strings.Replace(x.Endpoint, "http:", "https:", 1) },
	} {
		bad := good
		change(&bad)
		r := bad.Check(t.Context(), net)
		require.False(t, r.OK(), want)
		require.Equal(t, want, r.Err.Key)
	}
}
