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

// startPebble runs the test authority of Let's Encrypt. It visits the hub like the real one does.
func startPebble(t *testing.T, plain, secure net.Listener) (directory string, insecure *http.Client) {
	if runtime.GOOS != "linux" {
		t.Skip("the container must see the ports of this process")
	}
	api := listenLocal(t)
	apiAddr := api.Addr().String()
	require.NoError(t, api.Close())
	config := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(config, fmt.Appendf(nil, `{"pebble":{"listenAddress":%q,"certificate":"test/certs/localhost/cert.pem","privateKey":"test/certs/localhost/key.pem",
		"httpPort":%d,"tlsPort":%d,"ocspResponderURL":"",
		"profiles":{"classic":{"description":"","validityPeriod":7776000},"shortlived":{"description":"","validityPeriod":576000}}}}`, apiAddr, portOf(plain), portOf(secure)), 0o644))
	dockertest.Start(t, "ghcr.io/letsencrypt/pebble:2.10.3", []string{"--network", "host", "--add-host", pebbleHost + ":127.0.0.1", "-e", "PEBBLE_VA_NOSLEEP=1",
		"-v", config + ":/config.json:ro"}, "-config", "/config.json")

	// Pebble has a certificate of its own authority.
	directory = "https://" + apiAddr + "/dir"
	insecure = &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	require.Eventually(t, func() bool {
		resp, err := insecure.Get(directory)
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}, 30*time.Second, 200*time.Millisecond)
	return directory, insecure
}

const pebbleHost = "hub.example.com"

func serveBoth(t *testing.T, a *TLS, plain, secure net.Listener) {
	hub := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "hub") })
	for _, s := range []struct {
		srv *http.Server
		ln  net.Listener
	}{{&http.Server{Handler: a.Redirect(hub)}, plain}, {&http.Server{Handler: hub}, tls.NewListener(secure, a.Config())}} {
		go func() { _ = s.srv.Serve(s.ln) }()
		t.Cleanup(func() { _ = s.srv.Close() })
	}
}

func TestPebbleAddress(t *testing.T) {
	plain, secure := listenLocal(t), listenLocal(t)
	directory, insecure := startPebble(t, plain, secure)
	dir := t.TempDir()
	a := New(address(t, "https://127.0.0.1"), dir, directory, slog.New(slog.NewTextHandler(t.Output(), nil)))
	a.src.(*byIP).client.HTTPClient = insecure
	serveBoth(t, a, plain, secure)
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error)
	go func() { done <- a.Run(ctx) }()
	require.Eventually(t, func() bool { return a.leaf.Load() != nil }, 30*time.Second, 50*time.Millisecond)
	resp, err := insecure.Get("https://" + secure.Addr().String())
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	leaf := resp.TLS.PeerCertificates[0]
	require.NoError(t, leaf.VerifyHostname("127.0.0.1"))
	require.Contains(t, leaf.Issuer.CommonName, "Pebble")
	require.InDelta(t, 160, leaf.NotAfter.Sub(leaf.NotBefore).Hours(), 1)
	stop()
	require.NoError(t, <-done)

	// The next certificate comes from the same account, when a third of the life is left.
	require.InDelta(t, 106, renewIn(leaf, time.Now()).Hours(), 2)
	again := New(address(t, "https://127.0.0.1"), dir, directory, slog.New(slog.DiscardHandler)).src.(*byIP)
	again.client.HTTPClient = insecure
	again.answers = a.src.(*byIP).answers // the running listener answers for both
	saved, err := again.load()
	require.NoError(t, err)
	require.Equal(t, leaf.SerialNumber, saved.Leaf.SerialNumber)
	renewed, err := again.issue(t.Context())
	require.NoError(t, err)
	require.NotEqual(t, leaf.SerialNumber, renewed.Leaf.SerialNumber)
	saved, err = again.load()
	require.NoError(t, err)
	require.Equal(t, renewed.Leaf.SerialNumber, saved.Leaf.SerialNumber)
}

func TestPebble(t *testing.T) {
	const host = pebbleHost
	plain, secure := listenLocal(t), listenLocal(t)
	directory, insecure := startPebble(t, plain, secure)
	dir := t.TempDir()
	a := New(address(t, "https://"+host), dir, directory, slog.New(slog.NewTextHandler(t.Output(), nil)))
	a.src.(*byName).m.Client.HTTPClient = insecure
	serveBoth(t, a, plain, secure)
	require.NoError(t, a.src.(*byName).check(a))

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
	again := New(address(t, "https://"+host), dir, "http://127.0.0.1:1/dir", slog.New(slog.NewTextHandler(&log, nil)))
	require.NoError(t, again.src.(*byName).check(again))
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
