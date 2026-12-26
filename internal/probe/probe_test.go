package probe

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/dns/dnsmessage"

	"github.com/mihashiradev/kazami/pkg/agentproto"
)

var errNo = errors.New("no")

func free() Way {
	var d net.Dialer
	return Way{Dial: d.DialContext, Allow: func(netip.Addr) error { return nil }, Blocked: func(err error) bool { return errors.Is(err, errNo) }, Pause: time.Millisecond}
}

func ask(t *testing.T, w Way, c Check) Result {
	t.Helper()
	require.Empty(t, c.Clean())
	c.TimeoutS = 1
	r := w.Run(t.Context(), c)
	require.Positive(t, r.Took)
	require.False(t, r.At.IsZero())
	return r
}

func TestHTTP(t *testing.T) {
	var mu sync.Mutex
	calls := map[string]int{}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		calls[r.URL.Path]++
		switch r.URL.Path {
		case "/ok":
			time.Sleep(5 * time.Millisecond)
			_, _ = w.Write([]byte("Shop is open"))
		case "/bad":
			w.WriteHeader(503)
		case "/once":
			if calls[r.URL.Path] == 1 {
				w.WriteHeader(502)
			}
		case "/go":
			http.Redirect(w, r, "/ok", http.StatusFound)
		case "/round":
			http.Redirect(w, r, "/round", http.StatusFound)
		case "/slow":
			<-r.Context().Done()
		}
	})
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	for _, one := range []struct {
		path string
		Options
		code, detail string
	}{
		{"/ok", Options{}, "", ""},
		{"/ok", Options{Method: "HEAD"}, "", ""},
		{"/ok", Options{Text: "open"}, "", ""},
		{"/ok", Options{Text: "closed"}, agentproto.ProbeText, "missing"},
		{"/ok", Options{Text: "closed", NoText: true}, "", ""},
		{"/ok", Options{Text: "open", NoText: true}, agentproto.ProbeText, "found"},
		{"/ok", Options{Status: "404, 500-599"}, agentproto.ScrapeHTTP, "200"},
		{"/bad", Options{}, agentproto.ScrapeHTTP, "503"},
		{"/bad", Options{Status: "503"}, "", ""},
		{"/once", Options{}, "", ""},
		{"/go", Options{}, "", ""},
		{"/round", Options{}, agentproto.ProbeRedirects, ""},
		{"/slow", Options{}, agentproto.ScrapeTimeout, ""},
	} {
		r := ask(t, free(), Check{HTTP, s.URL + one.path, one.Options})
		require.Equal(t, []any{one.code, one.detail}, []any{r.Code, r.Detail}, "%+v", one)
		require.True(t, r.CertTo.IsZero())
		if one.path == "/ok" {
			require.Positive(t, r.Phases.Wait)
			require.LessOrEqual(t, r.Phases.Connect+r.Phases.Wait+r.Phases.Read, r.Took)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	require.Equal(t, 2, calls["/bad"]-1, "a failure is asked about twice")
}

func TestRefusals(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	at := ln.Addr().String()
	require.NoError(t, ln.Close())
	require.Equal(t, agentproto.ScrapeRefused, ask(t, free(), Check{Kind: TCP, Target: at}).Code)
	require.Equal(t, agentproto.ScrapeRefused, ask(t, free(), Check{Kind: HTTP, Target: "http://" + at}).Code)
	require.Equal(t, agentproto.ScrapeDNS, ask(t, free(), Check{Kind: TCP, Target: "nothing.invalid:80"}).Code)

	n := 0
	shut := free()
	shut.Dial = func(context.Context, string, string) (net.Conn, error) { n++; return nil, errNo }
	shut.Allow = func(netip.Addr) error { return errNo }
	require.Equal(t, agentproto.ScrapeForbidden, ask(t, shut, Check{Kind: HTTP, Target: "http://" + at}).Code)
	require.Equal(t, 1, n, "the owner of a machine does not change his mind in two seconds")
	require.Equal(t, agentproto.ScrapeForbidden, ask(t, shut, Check{Kind: Ping, Target: "127.0.0.1"}).Code)
}

// authority signs certificates.
func authority(t *testing.T) (pool *x509.CertPool, sign func(name string, from, to time.Time) tls.Certificate) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	raw, err := x509.CreateCertificate(rand.Reader, ca, ca, key.Public(), key)
	require.NoError(t, err)
	parsed, err := x509.ParseCertificate(raw)
	require.NoError(t, err)
	pool = x509.NewCertPool()
	pool.AddCert(parsed)
	return pool, func(name string, from, to time.Time) tls.Certificate {
		own := &x509.Certificate{SerialNumber: big.NewInt(2), NotBefore: from, NotAfter: to}
		if ip := net.ParseIP(name); ip != nil {
			own.IPAddresses = []net.IP{ip}
		} else {
			own.DNSNames = []string{name}
		}
		raw, err := x509.CreateCertificate(rand.Reader, own, ca, key.Public(), key)
		require.NoError(t, err)
		return tls.Certificate{Certificate: [][]byte{raw}, PrivateKey: key}
	}
}

func TestCertificates(t *testing.T) {
	pool, sign := authority(t)
	testRoots = pool
	t.Cleanup(func() { testRoots = nil })
	now := time.Now().Truncate(time.Second)
	good, old := sign("127.0.0.1", now.Add(-time.Hour), now.Add(48*time.Hour)), sign("127.0.0.1", now.Add(-48*time.Hour), now.Add(-time.Hour))
	other := sign("other.example.com", now.Add(-time.Hour), now.Add(48*time.Hour))
	_, stranger := authority(t)
	unknown := stranger("127.0.0.1", now.Add(-time.Hour), now.Add(48*time.Hour))
	for name, one := range map[string]struct {
		cert                   tls.Certificate
		code, detail, insecure string
	}{
		"good":    {good, "", "", ""},
		"expired": {old, agentproto.ProbeCert, agentproto.CertExpired, agentproto.ProbeCert},
		"name":    {other, agentproto.ProbeCert, agentproto.CertName, ""},
		"unknown": {unknown, agentproto.ProbeCert, agentproto.CertUnknown, ""},
	} {
		t.Run(name, func(t *testing.T) {
			s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(r.Proto)) }))
			s.EnableHTTP2 = true
			s.TLS = &tls.Config{Certificates: []tls.Certificate{one.cert}}
			s.Config.ErrorLog = log.New(io.Discard, "", 0)
			s.StartTLS()
			t.Cleanup(s.Close)
			for _, c := range []Check{{HTTP, s.URL, Options{Text: "HTTP/2"}}, {TCP, strings.TrimPrefix(s.URL, "https://"), Options{TLS: true}}} {
				r := ask(t, free(), c)
				require.Equal(t, []any{one.code, one.detail}, []any{r.Code, r.Detail}, c.Kind)
				require.True(t, r.CertTo.Equal(leaf(t, one.cert).NotAfter), "the term is known even if the certificate is bad")
				c.Insecure = true
				require.Equal(t, one.insecure, ask(t, free(), c).Code)
			}
		})
	}
	// It speaks no TLS at all.
	s := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(s.Close)
	require.Equal(t, agentproto.ScrapeTLS, ask(t, free(), Check{TCP, strings.TrimPrefix(s.URL, "http://"), Options{TLS: true}}).Code)
}

func leaf(t *testing.T, c tls.Certificate) *x509.Certificate {
	x, err := x509.ParseCertificate(c.Certificate[0])
	require.NoError(t, err)
	return x
}

func TestDNS(t *testing.T) {
	at := nameServer(t)
	for _, one := range []struct {
		name, record, expect, code, detail string
	}{
		{"shop.example.com", "", "", "", ""},
		{"shop.example.com", "A", "192.0.2.7", "", ""},
		{"shop.example.com", "A", "192.0.2.8", agentproto.ProbeRecord, "other"},
		{"shop.example.com", "MX", "mail.example.com.", "", ""},
		{"shop.example.com", "TXT", "spf1", "", ""},
		{"shop.example.com", "NS", "", agentproto.ProbeRecord, "missing"},
		{"none.example.com", "A", "", agentproto.ProbeRecord, "missing"},
	} {
		r := ask(t, free(), Check{DNS, one.name, Options{Record: one.record, Expect: one.expect, Server: at}})
		require.Equal(t, []any{one.code, one.detail}, []any{r.Code, r.Detail}, "%+v", one)
	}
}

// nameServer knows one name.
func nameServer(t *testing.T) string {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			var m dnsmessage.Message
			if m.Unpack(buf[:n]) != nil || len(m.Questions) != 1 {
				continue
			}
			q := m.Questions[0]
			m.Response, m.Authoritative, m.Additionals = true, true, nil
			h := dnsmessage.ResourceHeader{Name: q.Name, Type: q.Type, Class: q.Class, TTL: 1}
			switch {
			case q.Name.String() != "shop.example.com.":
				m.RCode = dnsmessage.RCodeNameError
			case q.Type == dnsmessage.TypeA:
				m.Answers = []dnsmessage.Resource{{Header: h, Body: &dnsmessage.AResource{A: [4]byte{192, 0, 2, 7}}}}
			case q.Type == dnsmessage.TypeMX:
				m.Answers = []dnsmessage.Resource{{Header: h, Body: &dnsmessage.MXResource{Pref: 1, MX: dnsmessage.MustNewName("mail.example.com.")}}}
			case q.Type == dnsmessage.TypeTXT:
				m.Answers = []dnsmessage.Resource{{Header: h, Body: &dnsmessage.TXTResource{TXT: []string{"v=spf1 -all"}}}}
			}
			raw, _ := m.Pack()
			_, _ = conn.WriteTo(raw, from)
		}
	}()
	return conn.LocalAddr().String()
}

// A system may forbid ICMP, and then the check says so.
func TestPing(t *testing.T) {
	r := ask(t, free(), Check{Kind: Ping, Target: "127.0.0.1"})
	if r.Code == agentproto.ProbeNoPing {
		t.Skip("the system does not allow ICMP")
	}
	require.Empty(t, r.Code)
	require.Less(t, r.Took, time.Second)
}

func TestClean(t *testing.T) {
	for _, one := range []struct {
		in            Check
		target, wrong string
	}{
		{Check{Kind: HTTP, Target: " shop.example.com/a#b "}, "https://shop.example.com/a", ""},
		{Check{Kind: HTTP, Target: "http://10.0.0.5:8080"}, "http://10.0.0.5:8080", ""},
		{Check{Kind: HTTP, Target: "http://[2001:db8::1]:8080/"}, "http://[2001:db8::1]:8080/", ""},
		{Check{Kind: HTTP, Target: "ftp://shop"}, "", "target"},
		{Check{Kind: HTTP, Target: "https://a:b@shop"}, "", "target"},
		{Check{Kind: HTTP, Target: "https://"}, "", "target"},
		{Check{HTTP, "shop", Options{Status: "20x"}}, "", "status"},
		{Check{HTTP, "shop", Options{Method: "POST"}}, "", "method"},
		{Check{HTTP, "shop", Options{Method: "HEAD", Text: "a"}}, "", "text"},
		{Check{HTTP, "shop", Options{TimeoutS: 11}}, "", "timeoutS"},
		{Check{Kind: TCP, Target: "db.local:5432"}, "db.local:5432", ""},
		{Check{Kind: TCP, Target: "db.local"}, "", "target"},
		{Check{Kind: TCP, Target: "db.local:0"}, "", "target"},
		{Check{Kind: Ping, Target: "10.0.0.5"}, "10.0.0.5", ""},
		{Check{Kind: Ping, Target: "http://shop"}, "", "target"},
		{Check{Kind: DNS, Target: "example.com."}, "example.com", ""},
		{Check{Kind: DNS, Target: "10.0.0.5"}, "", "target"},
		{Check{DNS, "example.com", Options{Record: "SOA"}}, "", "record"},
		{Check{DNS, "example.com", Options{Server: "1.1.1.1"}}, "example.com", ""},
		{Check{DNS, "example.com", Options{Server: "a b"}}, "", "server"},
		{Check{Kind: "smtp", Target: "a"}, "", "kind"},
	} {
		wrong := one.in.Clean()
		require.Equal(t, one.wrong, wrong, "%+v", one.in)
		if wrong == "" {
			require.Equal(t, one.target, one.in.Target)
		}
	}
	c := Check{Ping, "shop", Options{Status: "200", Text: "x", TLS: true, Server: "1.1.1.1"}}
	require.Empty(t, c.Clean())
	require.Equal(t, Options{}, c.Options, "options of other kinds are dropped")
}
