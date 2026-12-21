package objstore

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/apperr"
)

func TestBucketNames(t *testing.T) {
	// The same table as in the UI, src/data/s3.js.
	for name, want := range map[string]string{
		"kazami-backups": "", "a.b.c": "", "": "s3.errors.bucketRequired", "ab": "s3.errors.bucketLength",
		strings.Repeat("a", 64): "s3.errors.bucketLength", "Backups": "s3.errors.bucketChars", "-ab": "s3.errors.bucketChars",
		"a..b": "s3.errors.doubleDot", "10.0.0.1": "s3.errors.ipLike",
	} {
		require.Equal(t, want, bucketError(name, AWS), name)
	}
	require.Equal(t, "s3.errors.r2BucketChars", bucketError("a.b.c", R2))
}

func TestValidate(t *testing.T) {
	aws := Target{Provider: AWS, Region: "eu-central-1", Bucket: "kazami", Auth: "keys", AccessKeyID: "AKIAIOSFODNN7EXAMPLE", Secret: strings.Repeat("a", 40)}
	r2 := Target{Provider: R2, Bucket: "kazami", AccountID: strings.Repeat("a", 32), AccessKeyID: strings.Repeat("b", 32), Secret: strings.Repeat("c", 64)}
	s3 := Target{Provider: S3, Endpoint: "http://minio:9000", Region: "us-east-1", Bucket: "kazami", AccessKeyID: "minio", Secret: "minio-secret"}
	for _, tc := range []struct {
		base   Target
		change func(*Target)
		want   map[string]string
	}{
		{aws, func(*Target) {}, nil},
		{aws, func(x *Target) { x.Auth, x.AccessKeyID, x.Secret = "role", "", "" }, nil},
		{aws, func(x *Target) { x.AccessKeyID, x.Secret = "x", "y" }, map[string]string{"accessKeyId": "s3.errors.awsKeyId", "secret": "s3.errors.awsSecret"}},
		{aws, func(x *Target) { x.SSE, x.KMSKeyID = "aws:kms", "??" }, map[string]string{"kmsKeyId": "s3.errors.kmsKeyId"}},
		{aws, func(x *Target) { x.StorageClass = "DEEP_ARCHIVE" }, map[string]string{"storageClass": "err.value"}},
		{r2, func(*Target) {}, nil},
		{r2, func(x *Target) { x.AccountID = "x" }, map[string]string{"accountId": "s3.errors.r2AccountId"}},
		{s3, func(*Target) {}, nil},
		{s3, func(x *Target) { x.Endpoint = "http://minio:9000/path" }, map[string]string{"endpoint": "s3.errors.endpoint"}},
		{s3, func(x *Target) { x.Secret = "" }, map[string]string{"secret": "s3.errors.secretRequired"}},
		{s3, func(x *Target) { x.Prefix = "/x" }, map[string]string{"prefix": "s3.errors.prefix"}},
		{s3, func(x *Target) { x.Provider = "ftp" }, map[string]string{"provider": "err.value"}},
	} {
		in, f := tc.base, apperr.Fields{}
		tc.change(&in)
		in.Validate(f)
		got := map[string]string{}
		for name, msg := range f {
			got[name] = msg.Key
		}
		if tc.want == nil {
			tc.want = map[string]string{}
		}
		require.Equal(t, tc.want, got, "%+v", in)
	}
	s3.Prefix = "hub//one"
	s3.Validate(apperr.Fields{})
	require.Equal(t, "hub/one/", s3.Prefix)
}
