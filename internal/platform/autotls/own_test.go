package autotls

import (
	"crypto/tls"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func address(t *testing.T, s string) *url.URL {
	u, err := url.Parse(s)
	require.NoError(t, err)
	return u
}

func TestOwn(t *testing.T) {
	dir, log := t.TempDir(), slog.New(slog.DiscardHandler)
	_, err := OwnPin(dir)
	require.ErrorIs(t, err, os.ErrNotExist)
	own := func(at string) *TLS {
		c, err := NewOwn(address(t, at), dir, log)
		require.NoError(t, err)
		return c
	}
	a := own("https://127.0.0.1:8443")
	pin, err := OwnPin(dir)
	require.NoError(t, err)
	require.Equal(t, pin, a.Pin())

	ln, err := tls.Listen("tcp", "127.0.0.1:0", a.Config())
	require.NoError(t, err)
	srv := &http.Server{Handler: http.NotFoundHandler(), ReadHeaderTimeout: time.Second}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: a.Roots()}}}
	resp, err := client.Get("https://" + ln.Addr().String())
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	// A restart keeps the certificate, another address only the key.
	serial := a.leaf.Load().SerialNumber
	require.Equal(t, serial, own("https://127.0.0.1:8443").leaf.Load().SerialNumber)
	b := own("https://nas.local")
	require.NotEqual(t, serial, b.leaf.Load().SerialNumber)
	require.NoError(t, b.leaf.Load().VerifyHostname("nas.local"))
	require.Equal(t, pin, b.Pin())

	w := httptest.NewRecorder()
	a.Redirect(http.NotFoundHandler()).ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1/hosts", nil))
	require.Equal(t, "https://127.0.0.1:8443/hosts", w.Header().Get("Location"))

	_, overdue := b.Overdue(time.Now())
	require.False(t, overdue)
	days, overdue := b.Overdue(time.Now().Add(300 * 24 * time.Hour))
	require.True(t, overdue)
	require.InDelta(t, 65, days, 0.1)
}

func TestByIPWithoutCertificate(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, certFile), []byte("damaged"), 0o600))
	a := New(address(t, "https://203.0.113.7"), dir, "http://127.0.0.1:1", slog.New(slog.DiscardHandler))
	_, err := a.certificate(&tls.ClientHelloInfo{})
	require.ErrorIs(t, err, errNotYet)
	require.Empty(t, a.Pin())
	require.Nil(t, a.Roots())
	_, overdue := a.Overdue(time.Now())
	require.False(t, overdue)
	_, err = a.src.(*byIP).load()
	require.Error(t, err)
}
