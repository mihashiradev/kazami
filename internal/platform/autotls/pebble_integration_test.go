//go:build integration

package autotls

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/platform/dockertest"
)

// Pebble is the test authority of Let's Encrypt. It visits the hub like the real one does.
func TestPebble(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the container must see the ports of this process")
	}
	const host = "hub.example.com"
	plain, secure, api := listenLocal(t), listenLocal(t), listenLocal(t)
	apiAddr := api.Addr().String()
	require.NoError(t, api.Close())
	config := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(config, fmt.Appendf(nil, `{"pebble":{"listenAddress":%q,"certificate":"test/certs/localhost/cert.pem","privateKey":"test/certs/localhost/key.pem",
		"httpPort":%d,"tlsPort":%d,"ocspResponderURL":""}}`, apiAddr, portOf(plain), portOf(secure)), 0o644))
	dockertest.Start(t, "ghcr.io/letsencrypt/pebble:2.10.3", []string{"--network", "host", "--add-host", host + ":127.0.0.1", "-e", "PEBBLE_VA_NOSLEEP=1",
		"-v", config + ":/config.json:ro"}, "-config", "/config.json")

	// Pebble has a certificate of its own authority.
	directory := "https://" + apiAddr + "/dir"
	insecure := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	require.Eventually(t, func() bool {
		resp, err := insecure.Get(directory)
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}, 30*time.Second, 200*time.Millisecond)

	dir := t.TempDir()
	hub := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "hub") })
	a := New(host, dir, directory, slog.New(slog.NewTextHandler(t.Output(), nil)))
	a.m.Client.HTTPClient = insecure
	for _, s := range []struct {
		srv *http.Server
		ln  net.Listener
	}{{&http.Server{Handler: a.Redirect(hub)}, plain}, {&http.Server{Handler: hub, TLSConfig: a.Config()}, tls.NewListener(secure, a.Config())}} {
		go func() { _ = s.srv.Serve(s.ln) }()
		t.Cleanup(func() { _ = s.srv.Close() })
	}
	require.NoError(t, a.Obtain(t.Context()))

	client := &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, network, secure.Addr().String())
		},
	}}
	resp, err := client.Get("https://" + host + "/")
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.NoError(t, resp.TLS.PeerCertificates[0].VerifyHostname(host))
	require.Contains(t, resp.TLS.PeerCertificates[0].Issuer.CommonName, "Pebble")

	// A restarted hub uses the certificate it has: nobody answers at this address.
	var log bytes.Buffer
	require.NoError(t, New(host, dir, "http://127.0.0.1:1/dir", slog.New(slog.NewTextHandler(&log, nil))).Obtain(t.Context()))
	require.Contains(t, log.String(), "the certificate is ready")
	files, err := filepath.Glob(filepath.Join(dir, host+"*"))
	require.NoError(t, err)
	require.NotEmpty(t, files)
	info, err := os.Stat(files[0])
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func listenLocal(t *testing.T) net.Listener {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	return ln
}

func portOf(ln net.Listener) int { return ln.Addr().(*net.TCPAddr).Port }
