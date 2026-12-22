package autotls

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"time"

	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"
)

// byName gets certificates for a domain. They are renewed while people visit the hub.
type byName struct {
	m    *autocert.Manager
	told bool // the log has the certificate
}

func newByName(host, dir, directory string) *byName {
	m := &autocert.Manager{Prompt: autocert.AcceptTOS, Cache: autocert.DirCache(dir), HostPolicy: autocert.HostWhitelist(host)}
	if directory != "" {
		m.Client = &acme.Client{DirectoryURL: directory}
	}
	return &byName{m: m}
}

// config also answers one of the checks of Let's Encrypt.
func (s *byName) config() *tls.Config { return s.m.TLSConfig() }

func (s *byName) certificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	return s.m.GetCertificate(hello)
}

func (s *byName) challenges(next http.Handler) http.Handler { return s.m.HTTPHandler(next) }

// checkEvery is how often the certificate is looked at when nobody visits the hub. autocert renews
// it in time, and a failure does not break the limits of the authority.
const checkEvery = time.Hour

func (s *byName) run(ctx context.Context, t *TLS) error {
	for {
		if err := s.check(t); err != nil {
			return err
		}
		if !sleep(ctx, checkEvery) {
			return nil
		}
	}
}

func (s *byName) check(t *TLS) error {
	hello := &tls.ClientHelloInfo{ServerName: t.host, CipherSuites: []uint16{tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256}}
	cert, err := t.certificate(hello)
	if err != nil {
		return nil //nolint:nilerr // it is in the log; the next connection tries again
	}
	if cert.Leaf == nil {
		return errors.New("a certificate without its contents")
	}
	if !s.told {
		s.told = true
		t.ready(cert.Leaf)
	}
	return nil
}
