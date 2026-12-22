// Package autotls gives the hub a certificate when it works without a reverse proxy: from Let's
// Encrypt for a domain or an address of the internet, or one of its own for a private network.
package autotls

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"sync"
	"sync/atomic"
	"time"
)

// A failure repeats with every connection; one line in this time is enough to see it.
const complainEvery = 10 * time.Minute

var errNotYet = errors.New("there is no certificate yet")

// source gets certificates.
type source interface {
	config() *tls.Config
	certificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error)
	// challenges answers the checks of the authority over plain HTTP and leaves the rest to next.
	challenges(next http.Handler) http.Handler
	run(ctx context.Context, t *TLS) error
}

// TLS keeps the certificate of one address.
type TLS struct {
	base string // https://host[:port]
	host string
	log  *slog.Logger
	src  source
	leaf atomic.Pointer[x509.Certificate]

	mu         sync.Mutex
	complained time.Time
}

// New prepares certificates from a public authority for the address of the hub. They are kept in
// dir. An empty directory means Let's Encrypt.
func New(public *url.URL, dir, directory string, log *slog.Logger) *TLS {
	t := &TLS{base: "https://" + public.Host, host: public.Hostname(), log: log}
	if ip, err := netip.ParseAddr(t.host); err == nil {
		t.src = newByIP(ip, dir, directory)
	} else {
		t.src = newByName(t.host, dir, directory)
	}
	return t
}

// Config is for the HTTPS listener.
func (t *TLS) Config() *tls.Config {
	cfg := t.src.config()
	cfg.MinVersion = tls.VersionTLS12
	cfg.GetCertificate = t.certificate
	return cfg
}

func (t *TLS) certificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	cert, err := t.src.certificate(hello)
	if err == nil && cert.Leaf != nil && (hello.ServerName == t.host || hello.ServerName == "") {
		t.leaf.Store(cert.Leaf)
	}
	// Scanners ask for other names all the time, that is not a problem of the owner.
	if err != nil && !errors.Is(err, errNotYet) && hello.ServerName == t.host {
		t.complain(err)
	}
	return cert, err
}

func (t *TLS) complain(err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if time.Since(t.complained) > complainEvery {
		t.complained = time.Now()
		t.log.Error("no certificate: the address must lead to this hub, and ports 80 and 443 must be open to the internet", "host", t.host, "error", err)
	}
}

// Run gets the certificate before the first visitor comes, and renews the ones that are not
// renewed on a visit.
func (t *TLS) Run(ctx context.Context) error { return t.src.run(ctx, t) }

func (t *TLS) ready(leaf *x509.Certificate) {
	t.leaf.Store(leaf)
	t.log.Info("the certificate is ready", "host", t.host, "expires", leaf.NotAfter)
}

// Overdue reports that the certificate ends soon although it should have been renewed long ago,
// with the days left. Without any certificate the hub does not know: the log tells why.
func (t *TLS) Overdue(now time.Time) (days float64, overdue bool) {
	leaf := t.leaf.Load()
	if leaf == nil {
		return 0, false
	}
	left := leaf.NotAfter.Sub(now)
	return max(0, left.Hours()/24), left < leaf.NotAfter.Sub(leaf.NotBefore)/4
}

// Redirect is for the HTTP listener: checks of the authority and of the state of the hub are
// answered, everything else goes to HTTPS.
func (t *TLS) Redirect(hub http.Handler) http.Handler {
	return t.src.challenges(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			hub.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			// A program that sends a key over plain HTTP must notice it.
			http.Error(w, "use "+t.base, http.StatusBadRequest)
			return
		}
		// The host of the request is not used: it may be anything.
		http.Redirect(w, r, t.base+r.URL.RequestURI(), http.StatusMovedPermanently) //nolint:gosec // the host is ours
	}))
}
