package autotls

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/acme"
)

const (
	// Let's Encrypt gives certificates for addresses only with this profile. They live for 160 hours.
	shortLived = acme.ProfileName("shortlived")

	issueTimeout = 5 * time.Minute
	accountFile  = "acme-ip-account.pem"
	certFile     = "acme-ip.pem"
)

// An authority allows about five failures an hour, so it is not asked more often.
var retries = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour}

// byIP gets certificates for an address without a domain. autocert cannot do that.
type byIP struct {
	ip     netip.Addr
	dir    string
	client *acme.Client
	cert   atomic.Pointer[tls.Certificate]

	mu      sync.Mutex
	answers map[string]string // path → answer to a check that goes on now
}

func newByIP(ip netip.Addr, dir, directory string) *byIP {
	if directory == "" {
		directory = acme.LetsEncryptURL
	}
	return &byIP{ip: ip, dir: dir, client: &acme.Client{DirectoryURL: directory}, answers: map[string]string{}}
}

func (s *byIP) config() *tls.Config { return &tls.Config{NextProtos: []string{"h2", "http/1.1"}} }

// certificate ignores the name: browsers do not send one for an address.
func (s *byIP) certificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	if c := s.cert.Load(); c != nil {
		return c, nil
	}
	return nil, errNotYet
}

func (s *byIP) challenges(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		answer, ok := s.answers[r.URL.Path]
		s.mu.Unlock()
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		_, _ = w.Write([]byte(answer))
	})
}

// renewIn tells when a certificate has to be replaced: when a third of its life is left.
func renewIn(leaf *x509.Certificate, now time.Time) time.Duration {
	return leaf.NotAfter.Add(-leaf.NotAfter.Sub(leaf.NotBefore) / 3).Sub(now)
}

func (s *byIP) run(ctx context.Context, t *TLS) error {
	if cert, err := s.load(); err == nil {
		s.cert.Store(cert)
		t.ready(cert.Leaf)
	} else if !errors.Is(err, fs.ErrNotExist) {
		t.log.Warn("the saved certificate is not used", "error", err)
	}
	failures := 0
	for {
		wait := time.Duration(0)
		if c := s.cert.Load(); c != nil {
			wait = renewIn(c.Leaf, time.Now())
		}
		if failures > 0 {
			wait = max(wait, retries[min(failures, len(retries))-1])
		}
		if !sleep(ctx, wait) {
			return nil
		}
		cert, err := s.issue(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			failures++
			t.complain(err)
			continue
		}
		failures = 0
		s.cert.Store(cert)
		t.ready(cert.Leaf)
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(max(0, d))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (s *byIP) issue(ctx context.Context) (*tls.Certificate, error) {
	ctx, cancel := context.WithTimeout(ctx, issueTimeout)
	defer cancel()
	if err := s.register(ctx); err != nil {
		return nil, fmt.Errorf("account: %w", err)
	}
	order, err := s.client.AuthorizeOrder(ctx, acme.IPIDs(s.ip.String()), acme.WithOrderIssuanceProfile(shortLived))
	if err != nil {
		return nil, fmt.Errorf("order: %w", err)
	}
	for _, url := range order.AuthzURLs {
		if err := s.prove(ctx, url); err != nil {
			return nil, fmt.Errorf("check of the address: %w", err)
		}
	}
	if order, err = s.client.WaitOrder(ctx, order.URI); err != nil {
		return nil, fmt.Errorf("order: %w", err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{IPAddresses: []net.IP{s.ip.AsSlice()}}, key)
	if err != nil {
		return nil, err
	}
	chain, _, err := s.client.CreateCertFromOrder(ctx, order, csr, true)
	if err != nil {
		return nil, fmt.Errorf("certificate: %w", err)
	}
	raw, err := encode(key, chain)
	if err != nil {
		return nil, err
	}
	cert, err := s.parse(raw)
	if err != nil {
		return nil, err
	}
	return cert, writeFile(filepath.Join(s.dir, certFile), raw)
}

// prove answers the check over plain HTTP, the only one that needs nothing but port 80.
func (s *byIP) prove(ctx context.Context, url string) error {
	z, err := s.client.GetAuthorization(ctx, url)
	if err != nil || z.Status == acme.StatusValid {
		return err
	}
	for _, c := range z.Challenges {
		if c.Type != "http-01" {
			continue
		}
		answer, err := s.client.HTTP01ChallengeResponse(c.Token)
		if err != nil {
			return err
		}
		path := s.client.HTTP01ChallengePath(c.Token)
		s.mu.Lock()
		s.answers[path] = answer
		s.mu.Unlock()
		defer func() {
			s.mu.Lock()
			delete(s.answers, path)
			s.mu.Unlock()
		}()
		if _, err := s.client.Accept(ctx, c); err != nil {
			return err
		}
		_, err = s.client.WaitAuthorization(ctx, url)
		return err
	}
	return errors.New("the authority does not offer a check over HTTP")
}

func (s *byIP) register(ctx context.Context) error {
	if s.client.Key == nil {
		key, err := loadKey(filepath.Join(s.dir, accountFile))
		if err != nil {
			return err
		}
		s.client.Key = key
	}
	_, err := s.client.Register(ctx, &acme.Account{}, acme.AcceptTOS)
	if errors.Is(err, acme.ErrAccountAlreadyExists) {
		return nil
	}
	return err
}

func (s *byIP) load() (*tls.Certificate, error) {
	raw, err := os.ReadFile(filepath.Join(s.dir, certFile))
	if err != nil {
		return nil, err
	}
	return s.parse(raw)
}

// parse checks that a certificate is for this address and still works.
func (s *byIP) parse(raw []byte) (*tls.Certificate, error) {
	cert, err := tls.X509KeyPair(raw, raw)
	if err != nil {
		return nil, err
	}
	if err := cert.Leaf.VerifyHostname(s.ip.String()); err != nil {
		return nil, err
	}
	if !time.Now().Before(cert.Leaf.NotAfter) {
		return nil, errors.New("it has expired")
	}
	return &cert, nil
}

func encode(key crypto.Signer, chain [][]byte) ([]byte, error) {
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	out := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	for _, c := range chain {
		out = append(out, pemOf(c)...)
	}
	return out, nil
}

// loadKey reads a key or makes a new one if there is none.
func loadKey(path string) (crypto.Signer, error) {
	key, err := readKey(path)
	if !errors.Is(err, fs.ErrNotExist) {
		return key, err
	}
	fresh, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	raw, err := encode(fresh, nil)
	if err != nil {
		return nil, err
	}
	return fresh, writeFile(path, raw)
}

func readKey(path string) (crypto.Signer, error) {
	raw, err := os.ReadFile(path) //nolint:gosec // our own file in the data directory
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, fmt.Errorf("%s has no key", path)
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	signer, ok := key.(crypto.Signer)
	if !ok {
		return nil, fmt.Errorf("%s has a key of another kind", path)
	}
	return signer, nil
}

// writeFile replaces a file at once, so that a crash does not leave half of it.
func writeFile(path string, raw []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func pemOf(cert []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert})
}
