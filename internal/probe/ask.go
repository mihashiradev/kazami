package probe

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	maxRedirects = 10
	maxPage      = 1 << 20 // bytes where the text is looked for
	// wsaRefused is ECONNREFUSED of Windows, where only tests run.
	wsaRefused = syscall.Errno(10061)
)

// notes are what a request tells about itself on the way. A client writes them from its own goroutines,
// which may outlive the request when it has run out of time.
type notes struct {
	mu   sync.Mutex
	r    Result
	done bool
}

func (n *notes) write(f func(r *Result)) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if !n.done {
		f(&n.r)
	}
}

// close gives the notes to the result. Nothing is written after that.
func (n *notes) close(r *Result) {
	n.write(func(own *Result) {
		r.Phases, r.CertFrom, r.CertTo = own.Phases, own.CertFrom, own.CertTo
		n.done = true
	})
}

// guard checks certificates itself, so that the term of a bad one is known too.
type guard struct {
	host     string
	insecure bool
	roots    *x509.CertPool // nil for those of the system
	n        *notes
}

// shake begins encryption on a connection.
func (g guard) shake(ctx context.Context, conn net.Conn, protocols ...string) (net.Conn, error) {
	c := tls.Client(conn, &tls.Config{
		ServerName: g.host, NextProtos: protocols, MinVersion: tls.VersionTLS10, // an old server is alive too, nothing secret goes there
		InsecureSkipVerify: true, //nolint:gosec // VerifyConnection does it
		VerifyConnection:   g.verify,
	})
	if err := c.HandshakeContext(ctx); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return c, nil
}

func (g guard) verify(s tls.ConnectionState) error {
	if len(s.PeerCertificates) == 0 {
		return &Failure{Code: agentproto.ScrapeTLS}
	}
	leaf := s.PeerCertificates[0]
	g.n.write(func(r *Result) {
		if r.CertTo.IsZero() || leaf.NotAfter.Before(r.CertTo) {
			r.CertFrom, r.CertTo = leaf.NotBefore, leaf.NotAfter
		}
	})
	// Even who trusts a certificate wants to know that it has ended.
	if now := time.Now(); now.After(leaf.NotAfter) {
		return &Failure{agentproto.ProbeCert, agentproto.CertExpired}
	}
	if g.insecure {
		return nil
	}
	between := x509.NewCertPool()
	for _, c := range s.PeerCertificates[1:] {
		between.AddCert(c)
	}
	_, err := leaf.Verify(x509.VerifyOptions{DNSName: g.host, Intermediates: between, Roots: g.roots})
	var name x509.HostnameError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &name):
		return &Failure{agentproto.ProbeCert, agentproto.CertName}
	}
	return &Failure{agentproto.ProbeCert, agentproto.CertUnknown}
}

// testRoots is set only by tests.
var testRoots *x509.CertPool

func (w Way) http(ctx context.Context, c Check, r *Result) error {
	n := &notes{}
	defer n.close(r)
	var dns, sent, first time.Time // under the lock of notes
	add := func(to *time.Duration, from time.Time) {
		if !from.IsZero() {
			*to += time.Since(from)
		}
	}
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		DNSStart:             func(httptrace.DNSStartInfo) { n.write(func(*Result) { dns = time.Now() }) },
		DNSDone:              func(httptrace.DNSDoneInfo) { n.write(func(r *Result) { add(&r.Phases.DNS, dns) }) },
		WroteRequest:         func(httptrace.WroteRequestInfo) { n.write(func(*Result) { sent = time.Now() }) },
		GotFirstResponseByte: func() { n.write(func(r *Result) { add(&r.Phases.Wait, sent); first = time.Now() }) },
	})
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		started := time.Now()
		var before time.Duration
		n.write(func(r *Result) { before = r.Phases.DNS })
		conn, err := w.Dial(ctx, network, address)
		if err == nil {
			n.write(func(r *Result) { r.Phases.Connect += max(0, time.Since(started)-(r.Phases.DNS-before)) })
		}
		return conn, err
	}
	transport := &http.Transport{
		DialContext: dial, DisableKeepAlives: true, ForceAttemptHTTP2: true, MaxResponseHeaderBytes: 64 << 10,
		DialTLSContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			conn, err := dial(ctx, network, address)
			if err != nil {
				return nil, err
			}
			host, _, _ := net.SplitHostPort(address)
			started := time.Now()
			defer n.write(func(r *Result) { add(&r.Phases.TLS, started) })
			return guard{host, c.Insecure, testRoots, n}.shake(ctx, conn, "h2", "http/1.1")
		},
	}
	client := http.Client{Transport: transport, CheckRedirect: func(_ *http.Request, via []*http.Request) error {
		if len(via) > maxRedirects {
			return &Failure{Code: agentproto.ProbeRedirects}
		}
		return nil
	}}
	method := c.Method
	if method == "" {
		method = http.MethodGet
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Target, nil)
	if err != nil {
		return &Failure{Code: agentproto.ScrapeFailed}
	}
	req.Header.Set("User-Agent", "Kazami")
	req.Header.Set("Cache-Control", "no-cache")
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	r.Status = res.StatusCode
	if !good(res.StatusCode, c.Status) {
		return &Failure{agentproto.ScrapeHTTP, strconv.Itoa(res.StatusCode)}
	}
	page, err := io.ReadAll(io.LimitReader(res.Body, maxPage))
	n.write(func(r *Result) { add(&r.Phases.Read, first) })
	if err != nil {
		return err
	}
	if c.Text != "" && strings.Contains(string(page), c.Text) == c.NoText {
		if c.NoText {
			return &Failure{agentproto.ProbeText, "found"}
		}
		return &Failure{agentproto.ProbeText, "missing"}
	}
	return nil
}

func (w Way) tcp(ctx context.Context, c Check, r *Result) error {
	conn, err := w.Dial(ctx, "tcp", c.Target)
	if err != nil {
		return err
	}
	if c.TLS {
		host, _, _ := net.SplitHostPort(c.Target) // Clean has checked it
		n := &notes{}
		defer n.close(r)
		if conn, err = (guard{host, c.Insecure, testRoots, n}).shake(ctx, conn); err != nil {
			return err
		}
	}
	return conn.Close()
}

// dns asks for records. The answer is not shown to anybody, only whether it is the right one.
func (w Way) dns(ctx context.Context, c Check) error {
	from := net.Resolver{PreferGo: true}
	if c.Server != "" {
		at := c.Server
		if _, _, ok := splitPort(at); !ok {
			at = net.JoinHostPort(at, "53")
		}
		from.Dial = func(ctx context.Context, network, _ string) (net.Conn, error) { return w.Dial(ctx, network, at) }
	}
	name := c.Target + "." // the domains of the machine must not be added
	var found []string
	var err error
	switch c.Record {
	case "", "A", "AAAA":
		network := "ip4"
		if c.Record == "AAAA" {
			network = "ip6"
		}
		var list []net.IP
		list, err = from.LookupIP(ctx, network, name)
		for _, ip := range list {
			found = append(found, ip.String())
		}
	case "CNAME":
		var one string
		one, err = from.LookupCNAME(ctx, name)
		if !strings.EqualFold(one, name) { // a name without a CNAME gives itself
			found = append(found, one)
		}
	case "MX":
		var list []*net.MX
		list, err = from.LookupMX(ctx, name)
		for _, mx := range list {
			found = append(found, mx.Host)
		}
	case "NS":
		var list []*net.NS
		list, err = from.LookupNS(ctx, name)
		for _, ns := range list {
			found = append(found, ns.Host)
		}
	case "TXT":
		found, err = from.LookupTXT(ctx, name)
	}
	var lookup *net.DNSError
	if errors.As(err, &lookup) && lookup.IsNotFound || err == nil && len(found) == 0 {
		return &Failure{agentproto.ProbeRecord, "missing"}
	}
	if err != nil {
		return err
	}
	if c.Expect == "" {
		return nil
	}
	want := strings.ToLower(strings.TrimSuffix(c.Expect, "."))
	for _, one := range found {
		one = strings.ToLower(strings.TrimSuffix(one, "."))
		if one == want || c.Record == "TXT" && strings.Contains(one, want) {
			return nil
		}
	}
	return &Failure{agentproto.ProbeRecord, "other"}
}

// network turns an error of a connection into a code. The text of the error stays here.
func network(err error) *Failure {
	var (
		dns    *net.DNSError
		record tls.RecordHeaderError
		alert  tls.AlertError
		slow   net.Error
	)
	code := agentproto.ScrapeFailed
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &slow) && slow.Timeout():
		code = agentproto.ScrapeTimeout
	case errors.As(err, &dns):
		code = agentproto.ScrapeDNS
	case errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, wsaRefused):
		code = agentproto.ScrapeRefused
	case errors.Is(err, http.ErrSchemeMismatch), errors.As(err, &record), errors.As(err, &alert):
		code = agentproto.ScrapeTLS
	}
	return &Failure{Code: code}
}
