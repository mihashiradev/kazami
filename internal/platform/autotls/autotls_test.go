package autotls

import (
	"bytes"
	"crypto/tls"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRedirect(t *testing.T) {
	hub := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("hub")) })
	h := New(address(t, "https://hub.example.com"), t.TempDir(), "", slog.New(slog.DiscardHandler)).Redirect(hub)
	do := func(method, target string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, target, nil))
		return w
	}
	require.Equal(t, "hub", do("GET", "http://10.0.0.1/healthz").Body.String())
	for from, to := range map[string]string{
		"http://hub.example.com/hosts?q=a%20b": "https://hub.example.com/hosts?q=a%20b",
		"http://evil.example/":                 "https://hub.example.com/",
		"http://hub.example.com//evil.example": "https://hub.example.com//evil.example",
	} {
		w := do("GET", from)
		require.Equal(t, 301, w.Code)
		require.Equal(t, to, w.Header().Get("Location"))
	}
	w := do("POST", "http://hub.example.com/api/v1/write")
	require.Equal(t, 400, w.Code)
	require.Empty(t, w.Header().Get("Location"))
	require.Equal(t, 404, do("GET", "http://hub.example.com/.well-known/acme-challenge/nope").Code)
}

func TestFailureIsLoggedOnce(t *testing.T) {
	ca := httptest.NewServer(http.NotFoundHandler())
	defer ca.Close()
	var log bytes.Buffer
	a := New(address(t, "https://hub.example.com"), t.TempDir(), ca.URL, slog.New(slog.NewTextHandler(&log, nil)))
	require.NoError(t, a.src.(*byName).check(a))
	require.NoError(t, a.src.(*byName).check(a))
	require.Equal(t, 1, strings.Count(log.String(), "no certificate"))

	_, err := a.certificate(&tls.ClientHelloInfo{ServerName: "other.example.com"})
	require.Error(t, err)
	require.NotContains(t, log.String(), "other.example.com")
}
