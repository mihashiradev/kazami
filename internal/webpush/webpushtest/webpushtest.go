// Package webpushtest is an imitation of a service of push messages with a browser behind it.
package webpushtest

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/mihashiradev/kazami/internal/webpush"
)

// Message is what a browser has got.
type Message struct {
	Path   string
	Header http.Header
	Text   string
}

// Service takes messages for one browser at any path.
type Service struct {
	*httptest.Server
	key  *ecdh.PrivateKey
	auth []byte

	mu    sync.Mutex
	codes []int // the last one stays
	got   []Message
}

// New starts a service.
func New(t *testing.T) *Service {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{key: key, auth: []byte("0123456789abcdef"), codes: []int{http.StatusCreated}}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		text, err := s.open(body)
		if err != nil {
			t.Errorf("the browser cannot read a message: %v", err)
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		code := s.codes[0]
		if len(s.codes) > 1 {
			s.codes = s.codes[1:]
		}
		if code/100 == 2 {
			s.got = append(s.got, Message{Path: r.URL.Path, Header: r.Header, Text: text})
		}
		w.WriteHeader(code)
	}))
	t.Cleanup(s.Close)
	return s
}

// Pool trusts the certificate of the service.
func (s *Service) Pool() *x509.CertPool {
	p := x509.NewCertPool()
	p.AddCert(s.Certificate())
	return p
}

// Subscription is one of the browser.
func (s *Service) Subscription(name string) webpush.Subscription {
	enc := base64.RawURLEncoding
	return webpush.Subscription{Endpoint: s.URL + "/" + name, P256dh: enc.EncodeToString(s.key.PublicKey().Bytes()), Auth: enc.EncodeToString(s.auth)}
}

// Answer changes the statuses that the service answers with. The last one stays.
func (s *Service) Answer(codes ...int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.codes = codes
}

// Take returns the messages since the last time.
func (s *Service) Take() []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.got
	s.got = nil
	return out
}

func (s *Service) open(body []byte) (string, error) {
	const header = 16 + 4 + 1 + 65
	if len(body) < header {
		return "", errors.New("the message is short")
	}
	salt, public := body[:16], body[21:header]
	theirs, err := ecdh.P256().NewPublicKey(public)
	if err != nil {
		return "", err
	}
	shared, err := s.key.ECDH(theirs)
	if err != nil {
		return "", err
	}
	ikm, err := hkdf.Key(sha256.New, shared, s.auth, "WebPush: info\x00"+string(s.key.PublicKey().Bytes())+string(public), 32)
	if err != nil {
		return "", err
	}
	key, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return "", err
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	text, err := aead.Open(nil, nonce, body[header:], nil)
	if err != nil || len(text) == 0 || text[len(text)-1] != 2 {
		return "", errors.Join(err, errors.New("the record is wrong"))
	}
	return string(text[:len(text)-1]), nil
}
