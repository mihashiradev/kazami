// Package safenet makes outgoing connections to addresses typed by users.
// It refuses addresses that would turn the hub into a way to reach itself or
// the cloud metadata service. Private networks are allowed: mail servers, MinIO
// and Ollama usually live there.
package safenet

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// ErrBlocked means the address is not allowed.
var ErrBlocked = errors.New("address is not allowed")

const maxRedirects = 3

// Metadata services outside of the link-local range.
var metadata = []netip.Addr{
	netip.MustParseAddr("fd00:ec2::254"),
	netip.MustParseAddr("100.100.100.200"),
}

// Net opens outgoing connections.
type Net struct {
	// AllowLoopback is for a hub that itself runs on localhost for testing.
	AllowLoopback bool
	Timeout       time.Duration
	// Deny are more networks that must not be reached.
	Deny []netip.Prefix
	// RootCAs are trusted instead of the ones of the system. For tests.
	RootCAs *x509.CertPool
}

// nat64 leads to addresses of IPv4: the last four bytes are such an address.
var nat64 = netip.MustParsePrefix("64:ff9b::/96")

// Check refuses addresses that must not be reached.
func (n Net) Check(addr netip.Addr) error {
	addr = addr.Unmap()
	if nat64.Contains(addr) {
		b := addr.As16()
		addr = netip.AddrFrom4([4]byte(b[12:]))
	}
	for _, p := range n.Deny {
		if p.Contains(addr) {
			return fmt.Errorf("%w: %s", ErrBlocked, addr)
		}
	}
	if addr.IsLoopback() && n.AllowLoopback {
		return nil
	}
	if addr.IsLoopback() || addr.IsUnspecified() || addr.IsLinkLocalUnicast() || addr.IsMulticast() {
		return fmt.Errorf("%w: %s", ErrBlocked, addr)
	}
	for _, m := range metadata {
		if addr == m {
			return fmt.Errorf("%w: %s", ErrBlocked, addr)
		}
	}
	return nil
}

// DialContext connects to an address. The check runs on the resolved IP right
// before connecting, so a DNS name cannot lead around it.
func (n Net) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	d := net.Dialer{Timeout: n.Timeout, Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil {
			return err
		}
		return n.Check(ap.Addr())
	}}
	return d.DialContext(ctx, network, address)
}

// Transport returns an HTTP transport without connection reuse and proxies.
func (n Net) Transport() *http.Transport {
	return &http.Transport{
		DialContext:           n.DialContext,
		TLSClientConfig:       &tls.Config{RootCAs: n.RootCAs, MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:   n.Timeout,
		ResponseHeaderTimeout: n.Timeout,
		DisableKeepAlives:     true,
		ForceAttemptHTTP2:     true,
	}
}

// Client returns an HTTP client with a total timeout and few redirects.
func (n Net) Client() *http.Client {
	return &http.Client{
		Transport: n.Transport(),
		Timeout:   n.Timeout,
		CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			if len(via) > maxRedirects {
				return errors.New("too many redirects")
			}
			return nil
		},
	}
}

// Direct returns the usual client that does not follow redirects. It is for requests with a key: a
// redirect could take the key to somebody else.
func (n Net) Direct() *http.Client {
	c := n.Client()
	c.CheckRedirect = stay
	return c
}

func stay(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// Streaming returns an HTTP client for answers that come for minutes: only the connection has a
// time limit, the rest is up to the context. It does not follow redirects, because they could take
// a key in a header to somebody else.
func (n Net) Streaming() *http.Client {
	t := n.Transport()
	t.ResponseHeaderTimeout = 0
	return &http.Client{Transport: t, CheckRedirect: stay}
}
