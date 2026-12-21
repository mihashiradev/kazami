// Package objstore works with the S3-compatible storage of hub backups.
package objstore

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/minio/minio-go/v7/pkg/encrypt"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/check"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
)

// Providers.
const (
	AWS = "aws"
	R2  = "r2"
	S3  = "s3" // anything S3-compatible
)

const (
	timeout  = 20 * time.Second
	testFile = "kazami-access-test-"
	authRole = "role" // an IAM role of the server instead of keys
	sseKMS   = "aws:kms"
	sseS3    = "AES256"
)

// Target is a bucket with credentials. Which fields matter depends on the provider,
// see src/data/s3.js. The secret is stored separately and never written to JSON.
type Target struct {
	Provider     string `json:"-"`
	Region       string `json:"region,omitempty"`
	Bucket       string `json:"bucket"`
	Prefix       string `json:"prefix"`
	StorageClass string `json:"storageClass,omitempty"`
	SSE          string `json:"sse,omitempty"`
	KMSKeyID     string `json:"kmsKeyId,omitempty"`
	Auth         string `json:"auth,omitempty"`
	AccountID    string `json:"accountId,omitempty"`
	Jurisdiction string `json:"jurisdiction,omitempty"`
	Preset       string `json:"preset,omitempty"`
	Endpoint     string `json:"endpoint,omitempty"`
	PathStyle    bool   `json:"pathStyle"`
	VerifyTLS    bool   `json:"verifyTls"`
	AccessKeyID  string `json:"accessKeyId,omitempty"`
	Secret       string `json:"-"`
}

var (
	reBucket    = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*[a-z0-9]$`)
	reR2Bucket  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*[a-z0-9]$`)
	reIP        = regexp.MustCompile(`^\d+\.\d+\.\d+\.\d+$`)
	reRegion    = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)
	reKMS       = regexp.MustCompile(`^(arn:aws:kms:[a-z0-9-]+:\d{12}:(key|alias)/\S+|alias/\S+|[0-9a-f-]{36})$`)
	reAWSKey    = regexp.MustCompile(`^(AKIA|ASIA)[A-Z0-9]{16}$`)
	reAWSSecret = regexp.MustCompile(`^[A-Za-z0-9/+=]{40}$`)
	reHex32     = regexp.MustCompile(`^[0-9a-f]{32}$`)
	reHex64     = regexp.MustCompile(`^[0-9a-f]{64}$`)
	reEndpoint  = regexp.MustCompile(`^https?://[^\s/?#@]+/?$`)
	reSlashes   = regexp.MustCompile(`/{2,}`)
)

func bucketError(name, provider string) string {
	switch {
	case name == "":
		return "s3.errors.bucketRequired"
	case len(name) < 3 || len(name) > 63:
		return "s3.errors.bucketLength"
	case provider == R2 && !reR2Bucket.MatchString(name):
		return "s3.errors.r2BucketChars"
	case !reBucket.MatchString(name):
		return "s3.errors.bucketChars"
	case strings.Contains(name, ".."):
		return "s3.errors.doubleDot"
	case reIP.MatchString(name):
		return "s3.errors.ipLike"
	}
	return ""
}

// Validate normalizes the fields and reports problems with the texts of the UI.
func (t *Target) Validate(f apperr.Fields) {
	for _, s := range []*string{&t.Region, &t.Bucket, &t.Prefix, &t.KMSKeyID, &t.AccountID, &t.Endpoint, &t.AccessKeyID, &t.Secret} {
		*s = strings.TrimSpace(*s)
	}
	if key := bucketError(t.Bucket, t.Provider); key != "" {
		f.Add("bucket", key)
	}
	if strings.HasPrefix(t.Prefix, "/") || strings.Contains(t.Prefix, "..") || len(t.Prefix) > 512 {
		f.Add("prefix", "s3.errors.prefix")
	}
	if t.Prefix = reSlashes.ReplaceAllString(t.Prefix, "/"); t.Prefix != "" && !strings.HasSuffix(t.Prefix, "/") {
		t.Prefix += "/"
	}
	oneOf := func(field, value string, allowed ...string) {
		if !slices.Contains(allowed, value) {
			f.Add(field, "err.value")
		}
	}
	switch t.Provider {
	case AWS:
		if !reRegion.MatchString(t.Region) {
			f.Add("region", "s3.errors.region")
		}
		oneOf("storageClass", t.StorageClass, "", "STANDARD", "STANDARD_IA", "INTELLIGENT_TIERING", "GLACIER_IR")
		oneOf("sse", t.SSE, "", "none", sseS3, sseKMS)
		oneOf("auth", t.Auth, "keys", authRole)
		if t.SSE == sseKMS && t.KMSKeyID != "" && !reKMS.MatchString(t.KMSKeyID) {
			f.Add("kmsKeyId", "s3.errors.kmsKeyId")
		}
		if t.Auth == authRole {
			t.AccessKeyID, t.Secret = "", ""
			return
		}
		if !reAWSKey.MatchString(t.AccessKeyID) {
			f.Add("accessKeyId", "s3.errors.awsKeyId")
		}
	case R2:
		oneOf("jurisdiction", t.Jurisdiction, "", "default", "eu")
		oneOf("storageClass", t.StorageClass, "", "STANDARD", "STANDARD_IA")
		if !reHex32.MatchString(t.AccountID) {
			f.Add("accountId", "s3.errors.r2AccountId")
		}
		if !reHex32.MatchString(t.AccessKeyID) {
			f.Add("accessKeyId", "s3.errors.r2KeyId")
		}
	case S3:
		if u, err := url.Parse(t.Endpoint); err != nil || u.Hostname() == "" || !reEndpoint.MatchString(t.Endpoint) {
			f.Add("endpoint", "s3.errors.endpoint")
		}
		if !reRegion.MatchString(t.Region) {
			f.Add("region", "s3.errors.region")
		}
		oneOf("sse", t.SSE, "", "none", sseS3)
		if len(t.AccessKeyID) < 3 || len(t.AccessKeyID) > 256 {
			f.Add("accessKeyId", "s3.errors.keyIdRequired")
		}
	default:
		f.Add("provider", "err.value")
		return
	}
	switch {
	case t.Secret == "":
		f.Add("secret", "s3.errors.secretRequired")
	case t.Provider == AWS && !reAWSSecret.MatchString(t.Secret):
		f.Add("secret", "s3.errors.awsSecret")
	case t.Provider == R2 && !reHex64.MatchString(t.Secret):
		f.Add("secret", "s3.errors.r2Secret")
	case len(t.Secret) < 8 || len(t.Secret) > 1024:
		f.Add("secret", "s3.errors.secretShort")
	}
}

func (t Target) endpoint() string {
	switch t.Provider {
	case AWS:
		return "https://s3." + t.Region + ".amazonaws.com"
	case R2:
		eu := ""
		if t.Jurisdiction == "eu" {
			eu = ".eu"
		}
		return "https://" + t.AccountID + eu + ".r2.cloudflarestorage.com"
	}
	return t.Endpoint
}

func (t Target) client(transport http.RoundTripper) (*minio.Client, error) {
	u, err := url.Parse(t.endpoint())
	if err != nil {
		return nil, err
	}
	creds := credentials.NewStaticV4(t.AccessKeyID, t.Secret, "")
	if t.Provider == AWS && t.Auth == authRole {
		// The metadata service is closed for user addresses, so ask it with a separate client.
		v, err := credentials.NewIAM("").GetWithContext(&credentials.CredContext{Client: &http.Client{Timeout: timeout / 4}})
		if err != nil {
			return nil, err
		}
		creds = credentials.NewStaticV4(v.AccessKeyID, v.SecretAccessKey, v.SessionToken)
	}
	region, lookup := t.Region, minio.BucketLookupDNS
	if t.Provider == R2 {
		region = "auto"
	}
	if t.Provider == R2 || t.PathStyle {
		lookup = minio.BucketLookupPath
	}
	return minio.New(u.Host, &minio.Options{
		Creds: creds, Secure: u.Scheme == "https", Region: region, BucketLookup: lookup,
		Transport: transport, MaxRetries: 1,
	})
}

func (t Target) encryption() (encrypt.ServerSide, error) {
	switch t.SSE {
	case sseS3:
		return encrypt.NewSSE(), nil
	case sseKMS:
		return encrypt.NewSSEKMS(t.KMSKeyID, nil)
	}
	return nil, nil
}

// Check goes through everything backups need: the address, the keys, the bucket,
// writing, reading and deleting a small file.
func (t Target) Check(ctx context.Context, n safenet.Net) check.Result {
	var r check.Result
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	n.Timeout = timeout / 2
	transport := n.Transport()
	if t.Provider == S3 && !t.VerifyTLS {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // the owner switched it off for a self-signed certificate
	}

	r.Do("endpoint", func() *apperr.Msg {
		req, err := http.NewRequestWithContext(ctx, http.MethodHead, t.endpoint(), nil)
		if err != nil {
			return check.Fail("s3.errors.endpoint")
		}
		resp, err := transport.RoundTrip(req)
		if err != nil {
			return check.Network(err)
		}
		_ = resp.Body.Close() // any answer means that the server is there
		return nil
	})
	var client *minio.Client
	r.Do("auth", func() *apperr.Msg {
		var err error
		if client, err = t.client(transport); err != nil {
			return check.Fail("s3.fail.credentials")
		}
		// Listing one key needs a valid signature and the ListBucket permission.
		listCtx, stop := context.WithCancel(ctx)
		defer stop()
		first, ok := <-client.ListObjects(listCtx, t.Bucket, minio.ListObjectsOptions{Prefix: t.Prefix, MaxKeys: 1})
		if !ok || first.Err == nil {
			return nil // an empty bucket, or a file that is already there
		}
		switch minio.ToErrorResponse(first.Err).Code {
		case minio.NoSuchBucket, minio.AccessDenied:
			return nil // the keys are known, the next steps will tell the rest
		}
		return reason(first.Err)
	})
	r.Do("bucket", func() *apperr.Msg {
		ok, err := client.BucketExists(ctx, t.Bucket)
		if err != nil {
			return reason(err)
		}
		if !ok {
			return check.Fail("s3.fail.noBucket", "bucket", t.Bucket)
		}
		return nil
	})
	name, body := t.Prefix+testFile+rand.Text(), []byte("kazami "+rand.Text())
	r.Do("write", func() *apperr.Msg {
		sse, err := t.encryption()
		if err != nil {
			return check.Fail("s3.errors.kmsKeyId")
		}
		// The storage class is left out: cold classes charge for a minimum storage time.
		if _, err = client.PutObject(ctx, t.Bucket, name, bytes.NewReader(body), int64(len(body)),
			minio.PutObjectOptions{ServerSideEncryption: sse, ContentType: "text/plain"}); err != nil {
			return reason(err)
		}
		return nil
	})
	written := r.OK()
	r.Do("read", func() *apperr.Msg {
		obj, err := client.GetObject(ctx, t.Bucket, name, minio.GetObjectOptions{})
		if err != nil {
			return reason(err)
		}
		defer func() { _ = obj.Close() }()
		got, err := io.ReadAll(io.LimitReader(obj, 1024))
		if err != nil {
			return reason(err)
		}
		if !bytes.Equal(got, body) {
			return check.Fail("s3.fail.content")
		}
		return nil
	})
	if written && !r.OK() {
		_ = client.RemoveObject(ctx, t.Bucket, name, minio.RemoveObjectOptions{}) // do not leave the test file
	}
	r.Do("delete", func() *apperr.Msg {
		if err := client.RemoveObject(ctx, t.Bucket, name, minio.RemoveObjectOptions{}); err != nil {
			return reason(err)
		}
		return nil
	})
	return r
}

func reason(err error) *apperr.Msg {
	resp := minio.ToErrorResponse(err)
	switch resp.Code {
	case "InvalidAccessKeyId", "SignatureDoesNotMatch", "InvalidTokenId", "ExpiredToken", "Unauthorized", "InvalidSecurity":
		return check.Fail("s3.fail.credentials")
	case minio.NoSuchBucket:
		return check.Fail("s3.fail.noBucket", "bucket", resp.BucketName)
	case minio.AccessDenied, "AllAccessDisabled":
		return check.Fail("s3.fail.denied")
	case "PermanentRedirect", "AuthorizationHeaderMalformed", "IllegalLocationConstraintException":
		return check.Fail("s3.fail.region")
	case "RequestTimeTooSkewed":
		return check.Fail("s3.fail.clock")
	}
	if resp.StatusCode != 0 {
		return check.Fail("s3.fail.status", "code", resp.Code, "status", resp.StatusCode)
	}
	return check.Network(err)
}
