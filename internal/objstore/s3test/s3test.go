// Package s3test is a small S3 server in memory for tests. It does not check signatures, only
// the access key.
package s3test

import (
	"bufio"
	"crypto/md5" //nolint:gosec // ETag of S3
	"encoding/hex"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Credentials that the server knows.
const (
	KeyID  = "kazami-test"
	Secret = "storage-secret"
	Bucket = "backups"
)

const pageSize = 7 // small, so that every list has several pages

// Server is a server with one bucket.
type Server struct {
	URL string

	mu    sync.Mutex
	files map[string][]byte
	puts  int
	fail  func(r *http.Request) (status int, code string)
}

// Handler makes the server without a listener.
func Handler() *Server { return &Server{files: map[string][]byte{}} }

// New starts a server for a test.
func New(t testing.TB) *Server {
	t.Helper()
	s := Handler()
	h := httptest.NewServer(s)
	t.Cleanup(h.Close)
	s.URL = h.URL
	return s
}

// Fail makes requests fail: fn returns a status and a code of S3, or 0 to let the request through.
func (s *Server) Fail(fn func(r *http.Request) (int, string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail = fn
}

// Files lists the names in the bucket.
func (s *Server) Files() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.names("")
}

// Puts is how many files were written.
func (s *Server) Puts() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.puts
}

func (s *Server) names(prefix string) []string {
	var out []string
	for name := range s.files {
		if strings.HasPrefix(name, prefix) {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

type object struct {
	Key          string
	LastModified string
	ETag         string
	Size         int
}

type prefix struct{ Prefix string }

type listing struct {
	XMLName               xml.Name `xml:"ListBucketResult"`
	Name, Prefix          string
	KeyCount              int
	IsTruncated           bool
	NextContinuationToken string
	Contents              []object
	CommonPrefixes        []prefix
}

func problem(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, `<Error><Code>`+code+`</Code><Message>`+code+`</Message><BucketName>`+Bucket+`</BucketName></Error>`)
}

func etag(b []byte) string {
	sum := md5.Sum(b) //nolint:gosec // see above
	return `"` + hex.EncodeToString(sum[:]) + `"`
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	fail := s.fail
	s.mu.Unlock()
	if fail != nil {
		if status, code := fail(r); status != 0 {
			problem(w, status, code)
			return
		}
	}
	bucket, name, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	switch {
	case bucket == "":
		w.WriteHeader(http.StatusForbidden)
		return
	case !strings.Contains(r.Header.Get("Authorization"), "Credential="+KeyID+"/"):
		problem(w, http.StatusForbidden, "InvalidAccessKeyId")
		return
	case bucket != Bucket:
		problem(w, http.StatusNotFound, "NoSuchBucket")
		return
	}
	switch {
	case name == "" && r.Method == http.MethodHead:
	case name == "" && r.URL.Query().Has("location"):
		_, _ = io.WriteString(w, `<LocationConstraint xmlns="http://s3.amazonaws.com/doc/2006-03-01/">us-east-1</LocationConstraint>`)
	case name == "":
		s.list(w, r)
	case r.Method == http.MethodPut:
		body, err := payload(r)
		if err != nil {
			problem(w, http.StatusBadRequest, "IncompleteBody")
			return
		}
		s.mu.Lock()
		s.files[name] = body
		s.puts++
		s.mu.Unlock()
		w.Header().Set("ETag", etag(body))
	case r.Method == http.MethodDelete:
		s.mu.Lock()
		delete(s.files, name)
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	default:
		s.mu.Lock()
		body, ok := s.files[name]
		s.mu.Unlock()
		if !ok {
			problem(w, http.StatusNotFound, "NoSuchKey")
			return
		}
		w.Header().Set("ETag", etag(body))
		w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		if r.Method == http.MethodGet {
			_, _ = w.Write(body)
		}
	}
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	out := listing{Name: Bucket, Prefix: q.Get("prefix")}
	limit := pageSize
	if n, err := strconv.Atoi(q.Get("max-keys")); err == nil && n < limit {
		limit = n
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	after, seen := q.Get("continuation-token"), ""
	for _, name := range s.names(out.Prefix) {
		item := name
		if d := q.Get("delimiter"); d != "" {
			if at := strings.Index(name[len(out.Prefix):], d); at >= 0 {
				item = name[:len(out.Prefix)+at+len(d)]
			}
		}
		if item <= after || item == seen {
			continue
		}
		if out.KeyCount == limit {
			out.IsTruncated, out.NextContinuationToken = true, seen
			break
		}
		if seen = item; item != name {
			out.CommonPrefixes = append(out.CommonPrefixes, prefix{item})
		} else {
			out.Contents = append(out.Contents, object{Key: name, LastModified: time.Now().UTC().Format(time.RFC3339), ETag: etag(s.files[name]), Size: len(s.files[name])})
		}
		out.KeyCount++
	}
	w.Header().Set("Content-Type", "application/xml")
	_ = xml.NewEncoder(w).Encode(out)
}

// payload reads the body. Clients sign it in chunks: "<size in hex>;chunk-signature=…\r\n<data>\r\n".
func payload(r *http.Request) ([]byte, error) {
	if !strings.HasPrefix(r.Header.Get("X-Amz-Content-Sha256"), "STREAMING-") {
		return io.ReadAll(r.Body)
	}
	in := bufio.NewReader(r.Body)
	var out []byte
	for {
		line, err := in.ReadString('\n')
		if err != nil {
			return nil, err
		}
		size, _, _ := strings.Cut(strings.TrimSpace(line), ";")
		n, err := strconv.ParseInt(size, 16, 64)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			break
		}
		chunk := make([]byte, n+2)
		if _, err := io.ReadFull(in, chunk); err != nil {
			return nil, err
		}
		out = append(out, chunk[:n]...)
	}
	if want := r.Header.Get("X-Amz-Decoded-Content-Length"); want != strconv.Itoa(len(out)) {
		return nil, errors.New("wrong length")
	}
	_, err := io.Copy(io.Discard, in)
	return out, err
}
