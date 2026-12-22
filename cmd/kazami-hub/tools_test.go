package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/config"
)

const applyBody = `{"org":{"name":"Acme","slug":"acme","timezone":"UTC","timeFormat":"24"},
"owner":{"name":"Olha","email":"owner@example.com","password":"correct horse battery","lang":"en"},
"signin":{"sso":false},"mail":{"enabled":false},"data":{"retention":{"metrics":30,"logs":14},"backups":false},"ai":{"enabled":false}}`

// testHub is a hub that works in this process, with the browser of its owner.
type testHub struct {
	t       *testing.T
	cfg     config.Config
	base    string
	browser *http.Client
	csrf    string
	stop    func()
}

func startHub(t *testing.T, dir string) *testHub {
	t.Helper()
	cfg, err := config.Load(config.Serve, []string{"--data-dir", dir, "--http-addr", "127.0.0.1:0", "--otlp-http-addr", "", "--otlp-grpc-addr", ""}, testEnv, os.Stderr, nil)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	addr, done := make(chan map[string]net.Addr, 1), make(chan error, 1)
	go func() {
		done <- serve(ctx, cfg, slog.New(slog.DiscardHandler), func(a map[string]net.Addr) { addr <- a })
	}()
	h := &testHub{t: t, cfg: cfg}
	select {
	case a := <-addr:
		h.base = "http://" + a["http"].String() + "/api/v1"
	case err := <-done:
		cancel()
		t.Fatalf("hub did not start: %v", err)
	case <-time.After(30 * time.Second):
		cancel()
		t.Fatal("hub did not start in time")
	}
	var once sync.Once
	h.stop = func() {
		once.Do(func() {
			cancel()
			assert.NoError(t, <-done)
		})
	}
	t.Cleanup(h.stop)
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	h.browser = &http.Client{Jar: jar}
	return h
}

func (h *testHub) send(method, path, body string) (int, string) {
	h.t.Helper()
	req, err := http.NewRequestWithContext(h.t.Context(), method, h.base+path, strings.NewReader(body))
	require.NoError(h.t, err)
	req.Header.Set("Content-Type", "application/json")
	if h.csrf != "" {
		req.Header.Set("X-Kazami-CSRF", h.csrf)
	}
	resp, err := h.browser.Do(req)
	require.NoError(h.t, err)
	raw, err := io.ReadAll(resp.Body)
	require.NoError(h.t, err)
	require.NoError(h.t, resp.Body.Close())
	return resp.StatusCode, string(raw)
}

func TestMaintenanceCommands(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	tool := func(env func(string) string, args ...string) (int, string) {
		var out bytes.Buffer
		code := run(append(args, "--data-dir", dir), env, &out, &out)
		return code, out.String()
	}
	code, out := tool(testEnv, "setup-code")
	require.Equal(t, exitError, code)
	require.Contains(t, out, "start the hub first")
	require.NoDirExists(t, dir)

	hub := startHub(t, dir)
	post := func(path, body string) int {
		code, _ := hub.send("POST", path, body)
		return code
	}

	// The commands work next to a running hub.
	code, out = tool(testEnv, "reset-owner")
	require.Equal(t, exitError, code)
	require.Contains(t, out, "finish the setup first")
	code, out = tool(testEnv, "setup-code")
	require.Equal(t, exitOK, code, out)
	setup := regexp.MustCompile(`^[0-9A-Z]{4}-[0-9A-Z]{4}`).FindString(out)
	require.Equal(t, 200, post("/setup/verify", `{"code":"`+setup+`"}`))
	require.Equal(t, 200, post("/setup/apply", applyBody))
	code, out = tool(testEnv, "setup-code")
	require.Equal(t, exitError, code)
	require.Contains(t, out, "already")

	code, out = tool(testEnv, "reset-owner", "--email", "nobody@example.com")
	require.Equal(t, exitError, code)
	require.Contains(t, out, "owner@example.com")
	code, out = tool(testEnv, "reset-owner")
	require.Equal(t, exitOK, code, out)
	link := regexp.MustCompile(`^http://localhost:8080/reset-password/(kz_rst_\w+)`).FindStringSubmatch(out)
	require.Len(t, link, 2, out)
	require.Equal(t, 204, post("/auth/password/reset", `{"token":"`+link[1]+`","password":"a brand new password"}`))
	require.Equal(t, 200, post("/auth/login", `{"email":"owner@example.com","password":"a brand new password"}`))

	// A key rotation needs the hub to be stopped.
	oldKey := filepath.Join(t.TempDir(), "old")
	require.NoError(t, os.WriteFile(oldKey, []byte(testEnv(config.EnvSecretKey)+"\n"), 0o600))
	newEnv := func(name string) string {
		if name == config.EnvSecretKey {
			return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32))
		}
		return testEnv(name)
	}
	code, _ = tool(newEnv, "rotate-key", "--old-key-file", oldKey)
	require.Equal(t, exitError, code)
	hub.stop()
	code, out = tool(newEnv, "rotate-key")
	require.Equal(t, exitError, code)
	require.Contains(t, out, "--old-key-file")
	code, out = tool(newEnv, "rotate-key", "--old-key-file", oldKey)
	require.Equal(t, exitOK, code, out)

	require.ErrorContains(t, serve(t.Context(), hub.cfg, slog.New(slog.DiscardHandler), nil), "does not match", "the old key is gone")
}
