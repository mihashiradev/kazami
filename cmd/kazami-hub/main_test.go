package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/config"
	"github.com/mihashiradev/kazami/internal/platform/datadir"
)

func testEnv(name string) string {
	return map[string]string{
		config.EnvSecretKey: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		config.EnvPublicURL: "http://localhost:8080",
	}[name]
}

func noEnv(string) string { return "" }

func TestCommands(t *testing.T) {
	for _, tc := range []struct {
		name           string
		args           []string
		env            func(string) string
		code           int
		stdout, stderr string
	}{
		{"version", []string{"version"}, noEnv, exitOK, "kazami-hub dev", ""},
		{"help", []string{"help"}, noEnv, exitOK, "Usage:", ""},
		{"serve help", []string{"serve", "--help"}, noEnv, exitOK, "", "-data-dir"},
		{"unknown command", []string{"dance"}, testEnv, exitUsage, "", `unknown command "dance"`},
		{"unknown flag", []string{"--nope"}, testEnv, exitUsage, "", "nope"},
		{"no environment", nil, noEnv, exitUsage, "", "openssl rand -base64 32"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			require.Equal(t, tc.code, run(tc.args, tc.env, &stdout, &stderr))
			require.Contains(t, stdout.String(), tc.stdout)
			require.Contains(t, stderr.String(), tc.stderr)
		})
	}
}

func TestServeLifecycle(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	cfg, err := config.Load(config.Serve, []string{"--data-dir", dataDir, "--http-addr", "127.0.0.1:0"}, testEnv, io.Discard, nil)
	require.NoError(t, err)
	log := slog.New(slog.DiscardHandler)

	// The second start proves that a clean stop releases everything.
	for range 2 {
		ctx, stop := context.WithCancel(t.Context())
		addr, done := make(chan net.Addr, 1), make(chan error, 1)
		go func() { done <- serve(ctx, cfg, log, func(a net.Addr) { addr <- a }) }()

		var base string
		select {
		case a := <-addr:
			base = "http://" + a.String()
		case err := <-done:
			t.Fatalf("hub did not start: %v", err)
		case <-time.After(30 * time.Second):
			t.Fatal("hub did not start in time")
		}
		for path, want := range map[string]int{"/healthz": 200, "/readyz": 200, "/api/v1/instance": 200, "/api/v1/nope": 409} {
			resp, err := http.Get(base + path) //nolint:noctx // a local test request
			require.NoError(t, err)
			require.NoError(t, resp.Body.Close())
			require.Equal(t, want, resp.StatusCode, path)
		}
		require.ErrorIs(t, serve(ctx, cfg, log, nil), datadir.ErrLocked, "second hub on the same data")

		stop()
		select {
		case err := <-done:
			require.NoError(t, err)
		case <-time.After(30 * time.Second):
			t.Fatal("hub did not stop in time")
		}
	}
}

func TestServeFailsOnBusyAddress(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // a local test listener
	require.NoError(t, err)
	defer func() { _ = ln.Close() }()

	var out bytes.Buffer
	code := run([]string{"--data-dir", t.TempDir(), "--http-addr", ln.Addr().String()}, testEnv, &out, &out)
	require.Equal(t, exitError, code)
	require.Contains(t, out.String(), "listen")
}
