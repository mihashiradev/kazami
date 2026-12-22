// Package autotls gets and renews the certificate of the hub from Let's Encrypt, for a hub that
// works without a reverse proxy.
package autotls

import (
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"
)

// A failure repeats with every connection; one line in this time is enough to see it.
const complainEvery = 10 * time.Minute

// TLS keeps the certificate of one host.
type TLS struct {
	host string
	log  *slog.Logger
	m    *autocert.Manager

	mu         sync.Mutex
	complained time.Time
}

// New prepares certificates for a host. They are kept in dir. An empty directory means Let's Encrypt.
func New(host, dir, directory string, log *slog.Logger) *TLS {
	m := &autocert.Manager{Prompt: autocert.AcceptTOS, Cache: autocert.DirCache(dir), HostPolicy: autocert.HostWhitelist(host)}
	if directory != "" {
		m.Client = &acme.Client{DirectoryURL: directory}
	}
	return &TLS{host: host, log: log, m: m}
}

// Config is for the HTTPS listener. It also answers one of the checks of Let's Encrypt.
func (t *TLS) Config() *tls.Config {
	cfg := t.m.TLSConfig()
	cfg.MinVersion = tls.VersionTLS12
	cfg.GetCertificate = t.certificate
	return cfg
}

func (t *TLS) certificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	cert, err := t.m.GetCertificate(hello)
	// Scanners ask for other names all the time, that is not a problem of the owner.
	if err != nil && hello.ServerName == t.host {
		t.mu.Lock()
		defer t.mu.Unlock()
		if time.Since(t.complained) > complainEvery {
			t.complained = time.Now()
			t.log.Error("no certificate: the domain must lead to this hub, and ports 80 and 443 must be open to the internet", "host", t.host, "error", err)
		}
	}
	return cert, err
}

// Obtain gets the certificate before the first visitor comes.
func (t *TLS) Obtain(context.Context) error {
	hello := &tls.ClientHelloInfo{ServerName: t.host, CipherSuites: []uint16{tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256}}
	cert, err := t.certificate(hello)
	if err != nil {
		return nil //nolint:nilerr // it is in the log; the next connection tries again
	}
	if cert.Leaf == nil {
		return errors.New("a certificate without its contents")
	}
	t.log.Info("the certificate is ready", "host", t.host, "expires", cert.Leaf.NotAfter)
	return nil
}

// Redirect is for the HTTP listener: checks of Let's Encrypt and of the state of the hub are
// answered, everything else goes to HTTPS.
func (t *TLS) Redirect(hub http.Handler) http.Handler {
	return t.m.HTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			hub.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			// A program that sends a key over plain HTTP must notice it.
			http.Error(w, "use https://"+t.host, http.StatusBadRequest)
			return
		}
		// The host of the request is not used: it may be anything.
		http.Redirect(w, r, "https://"+t.host+r.URL.RequestURI(), http.StatusMovedPermanently) //nolint:gosec // the host is ours
	}))
}
