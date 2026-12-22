package autotls

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	ownKeyFile = "own-key.pem"
	// OwnCertFile is the certificate for programs that must trust the hub.
	OwnCertFile = "hub.crt"
	// Apple refuses certificates that live longer than 825 days.
	ownLife = 365 * 24 * time.Hour
)

// own is a certificate that the hub signs itself. Its key stays the same, so agents that know
// the pin do not notice a renewal.
type own struct {
	host, dir string
	key       crypto.Signer
	cert      atomic.Pointer[tls.Certificate]
}

// NewOwn makes a certificate without any authority, for a hub in a private network. Browsers warn
// about it, agents compare the pin.
func NewOwn(public *url.URL, dir string, log *slog.Logger) (*TLS, error) {
	key, err := loadKey(filepath.Join(dir, ownKeyFile))
	if err != nil {
		return nil, err
	}
	s := &own{host: public.Hostname(), dir: dir, key: key}
	t := &TLS{base: "https://" + public.Host, host: s.host, log: log, src: s}
	return t, s.renew(t)
}

// OwnPin returns the pin of the key that a hub has made in dir.
func OwnPin(dir string) (string, error) {
	key, err := readKey(filepath.Join(dir, ownKeyFile))
	if err != nil {
		return "", err
	}
	der, err := x509.MarshalPKIXPublicKey(key.Public())
	return agentproto.Pin(der), err
}

// Pin identifies the key of a certificate of its own, empty for the ones of an authority.
func (t *TLS) Pin() string {
	if _, ok := t.src.(*own); !ok {
		return ""
	}
	return agentproto.Pin(t.leaf.Load().RawSubjectPublicKeyInfo)
}

// Roots trusts only the certificate of its own, nil if there is an authority.
func (t *TLS) Roots() *x509.CertPool {
	if _, ok := t.src.(*own); !ok {
		return nil
	}
	pool := x509.NewCertPool()
	pool.AddCert(t.leaf.Load())
	return pool
}

func (s *own) config() *tls.Config { return &tls.Config{NextProtos: []string{"h2", "http/1.1"}} }

func (s *own) certificate(*tls.ClientHelloInfo) (*tls.Certificate, error) { return s.cert.Load(), nil }

func (s *own) challenges(next http.Handler) http.Handler { return next }

func (s *own) run(ctx context.Context, t *TLS) error {
	for sleep(ctx, renewIn(s.cert.Load().Leaf, time.Now())) {
		if err := s.renew(t); err != nil {
			return err
		}
	}
	return nil
}

// renew takes the saved certificate, or signs a new one if it is for another address or gets old.
func (s *own) renew(t *TLS) error {
	path := filepath.Join(s.dir, OwnCertFile)
	if raw, err := os.ReadFile(path); err == nil { //nolint:gosec // our own file in the data directory
		if keyRaw, err := encode(s.key, nil); err == nil {
			cert, err := tls.X509KeyPair(raw, keyRaw)
			if err == nil && cert.Leaf.VerifyHostname(s.host) == nil && renewIn(cert.Leaf, time.Now()) > 0 {
				s.cert.Store(&cert)
				t.ready(cert.Leaf)
				return nil
			}
		}
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return err
	}
	now := time.Now()
	draft := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: "Kazami " + s.host}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(ownLife),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true,
	}
	if ip := net.ParseIP(s.host); ip != nil {
		draft.IPAddresses = []net.IP{ip}
	} else {
		draft.DNSNames = []string{s.host}
	}
	der, err := x509.CreateCertificate(rand.Reader, draft, draft, s.key.Public(), s.key)
	if err != nil {
		return err
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return err
	}
	if err := writeFile(path, pemOf(der)); err != nil {
		return err
	}
	s.cert.Store(&tls.Certificate{Certificate: [][]byte{der}, PrivateKey: s.key, Leaf: leaf})
	t.ready(leaf)
	return nil
}
