package objstore

import (
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/encrypt"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
)

const (
	// answerTimeout is how long a storage may think after it has got a file.
	answerTimeout = 2 * time.Minute
	idleTimeout   = time.Minute
	partSize      = 32 << 20 // of a large file; it is held in memory
)

// Bucket keeps files in a bucket. Names are relative to the prefix of the target.
type Bucket struct {
	target Target
	client *minio.Client
	sse    encrypt.ServerSide
}

// Open prepares access to the bucket. Nothing is sent yet, except for a role of AWS.
func (t Target) Open(n safenet.Net) (*Bucket, error) {
	n.Timeout = timeout
	transport := t.transport(n)
	transport.ResponseHeaderTimeout = answerTimeout
	// Thousands of small files must not mean thousands of handshakes.
	transport.DisableKeepAlives, transport.IdleConnTimeout, transport.MaxIdleConnsPerHost = false, idleTimeout, 16
	client, err := t.client(transport, 3)
	if err != nil {
		return nil, err
	}
	sse, err := t.encryption()
	if err != nil {
		return nil, err
	}
	return &Bucket{t, client, sse}, nil
}

func (t Target) transport(n safenet.Net) *http.Transport {
	transport := n.Transport()
	if t.Provider == S3 && !t.VerifyTLS {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // the owner switched it off for a self-signed certificate
	}
	return transport
}

// List calls fn for every file whose name begins with prefix.
func (b *Bucket) List(ctx context.Context, prefix string, fn func(name string, size int64) error) error {
	return b.list(ctx, prefix, true, fn)
}

// Dirs lists the directories whose names begin with prefix, without the slash at the end.
func (b *Bucket) Dirs(ctx context.Context, prefix string) (out []string, err error) {
	err = b.list(ctx, prefix, false, func(name string, _ int64) error {
		if dir, ok := strings.CutSuffix(name, "/"); ok {
			out = append(out, dir)
		}
		return nil
	})
	return out, err
}

func (b *Bucket) list(ctx context.Context, prefix string, deep bool, fn func(string, int64) error) error {
	ctx, stop := context.WithCancel(ctx) // stops the listing when fn does not want more
	defer stop()
	for o := range b.client.ListObjects(ctx, b.target.Bucket, minio.ListObjectsOptions{Prefix: b.target.Prefix + prefix, Recursive: deep}) {
		if o.Err != nil {
			return o.Err
		}
		if err := fn(strings.TrimPrefix(o.Key, b.target.Prefix), o.Size); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// Put writes a file of a known size.
func (b *Bucket) Put(ctx context.Context, name string, r io.Reader, size int64) error {
	class := b.target.StorageClass
	if class == "STANDARD" {
		class = "" // some servers do not know the name of the default class
	}
	_, err := b.client.PutObject(ctx, b.target.Bucket, b.target.Prefix+name, r, size, minio.PutObjectOptions{
		ServerSideEncryption: b.sse, StorageClass: class, ContentType: "application/octet-stream", NumThreads: 1, PartSize: partSize,
	})
	return err
}

// Get reads a file.
func (b *Bucket) Get(ctx context.Context, name string) (io.ReadCloser, error) {
	return b.client.GetObject(ctx, b.target.Bucket, b.target.Prefix+name, minio.GetObjectOptions{})
}

// Delete removes a file. It is not an error if there is none.
func (b *Bucket) Delete(ctx context.Context, name string) error {
	return b.client.RemoveObject(ctx, b.target.Bucket, b.target.Prefix+name, minio.RemoveObjectOptions{})
}

// Reason explains an error of a bucket to a person.
func Reason(err error) *apperr.Msg { return reason(err) }
