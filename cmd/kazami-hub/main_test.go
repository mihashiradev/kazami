package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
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
	cfg, err := config.Load(config.Serve, []string{"--data-dir", dataDir, "--http-addr", "127.0.0.1:0",
		"--otlp-http-addr", "127.0.0.1:0", "--otlp-grpc-addr", "127.0.0.1:0", "--metrics-addr", "127.0.0.1:0"}, testEnv, io.Discard, nil)
	require.NoError(t, err)
	log := slog.New(slog.DiscardHandler)

	// The second start proves that a clean stop releases everything.
	for range 2 {
		ctx, stop := context.WithCancel(t.Context())
		addr, done := make(chan map[string]net.Addr, 1), make(chan error, 1)
		go func() { done <- serve(ctx, cfg, log, func(a map[string]net.Addr) { addr <- a }) }()

		var addrs map[string]net.Addr
		select {
		case addrs = <-addr:
		case err := <-done:
			t.Fatalf("hub did not start: %v", err)
		case <-time.After(30 * time.Second):
			t.Fatal("hub did not start in time")
		}
		require.Contains(t, addrs, "otlp-grpc")
		for path, want := range map[string]int{
			"http /healthz": 200, "http /readyz": 200, "http /api/v1/instance": 200, "http /api/v1/nope": 409,
			"otlp-http /v1/metrics": 405, "metrics /metrics": 200, "metrics /debug/pprof/heap": 200,
		} {
			name, path, _ := strings.Cut(path, " ")
			resp, err := http.Get("http://" + addrs[name].String() + path) //nolint:noctx // a local test request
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

func TestProfilesAreOnlyForThisMachine(t *testing.T) {
	h := metricsHandler(prometheus.NewRegistry())
	for from, code := range map[string]int{"127.0.0.1:5000": 200, "[::1]:5000": 200, "10.0.0.7:5000": 404, "203.0.113.5:5000": 404} {
		for _, path := range []string{"/debug/pprof/", "/debug/pprof/goroutine"} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.RemoteAddr = from
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			require.Equal(t, code, rec.Code, from+path)
		}
	}
}
