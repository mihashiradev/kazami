// Package check is the common result of "test the connection" buttons.
package check

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"syscall"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
)

// Step is one stage of a check.
type Step struct {
	ID string
	OK bool
	Ms int64
}

// Result lists the stages up to the first failed one. Err is nil on success.
type Result struct {
	Steps []Step
	Err   *apperr.Msg
}

// OK reports whether every step passed.
func (r Result) OK() bool { return r.Err == nil }

// Do runs the next step unless a previous one failed. fn returns nil or the reason.
func (r *Result) Do(id string, fn func() *apperr.Msg) {
	if r.Err != nil {
		return
	}
	started := time.Now()
	r.Err = fn()
	r.Steps = append(r.Steps, Step{ID: id, OK: r.Err == nil, Ms: time.Since(started).Milliseconds()})
}

// Fail makes a failure reason.
func Fail(key string, kv ...any) *apperr.Msg {
	m := apperr.M(key, kv...)
	return &m
}

const wsaECONNREFUSED = syscall.Errno(10061) // the Windows code, Go does not map it to ECONNREFUSED

// Network explains why a connection failed.
func Network(err error) *apperr.Msg {
	var (
		dns    *net.DNSError
		errno  syscall.Errno
		record tls.RecordHeaderError
		cert   *tls.CertificateVerificationError
		ca     x509.UnknownAuthorityError
		name   x509.HostnameError
		alert  tls.AlertError
		netErr net.Error
	)
	switch {
	case errors.Is(err, safenet.ErrBlocked):
		return Fail("net.blocked")
	case errors.As(err, &dns) && !dns.IsTimeout:
		return Fail("net.dns", "host", dns.Name)
	case errors.As(err, &errno) && (errno == syscall.ECONNREFUSED || errno == wsaECONNREFUSED):
		return Fail("net.refused")
	case errors.As(err, &cert), errors.As(err, &ca), errors.As(err, &name):
		return Fail("net.cert")
	case errors.As(err, &record), errors.As(err, &alert):
		return Fail("net.tls")
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return Fail("net.timeout")
	}
	return Fail("net.failed")
}
