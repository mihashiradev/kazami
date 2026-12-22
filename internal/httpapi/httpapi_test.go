package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

func do(h http.Handler, method, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func withUI(ui http.HandlerFunc) func(*Deps) { return func(d *Deps) { d.UI = ui } }

func TestHealth(t *testing.T) {
	h := newHub(t)
	rec := do(h.h, http.MethodGet, "/healthz")
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"status":"ok"`)
	rec = do(h.h, http.MethodGet, "/readyz")
	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, `{"status":"ok"}`, rec.Body.String())

	h = newHub(t, func(d *Deps) { d.Ready = func(context.Context) error { return errors.New("disk is on fire") } })
	require.Equal(t, http.StatusOK, do(h.h, http.MethodGet, "/healthz").Code)
	rec = do(h.h, http.MethodGet, "/readyz")
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	require.NotContains(t, rec.Body.String(), "fire")
	require.Contains(t, h.log.String(), "disk is on fire")
}

func TestUnknownAPIPathsReturnJSON(t *testing.T) {
	h, _ := ready(t)
	for _, target := range []string{"/api/v1/nope", "/agent/v1/other", "/otlp/v1/profiles"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			rec := do(h.h, method, target)
			require.Equal(t, http.StatusNotFound, rec.Code, target)
			require.JSONEq(t, `{"error":{"code":"not_found","message":"Not found"}}`, rec.Body.String())
		}
	}
	require.Equal(t, "ui", do(h.h, http.MethodGet, "/hosts/web-01").Body.String())
}

func TestHeadersAndLog(t *testing.T) {
	h := newHub(t)
	req := httptest.NewRequest(http.MethodGet, "/hosts?token=secret", nil)
	req.Header.Set(headerRequestID, "forged")
	rec := httptest.NewRecorder()
	h.h.ServeHTTP(rec, req)

	id := rec.Header().Get(headerRequestID)
	require.Len(t, id, 16)
	require.Contains(t, h.log.String(), id)
	require.Contains(t, h.log.String(), `"status":200`)
	require.NotContains(t, h.log.String(), "secret")
	require.Contains(t, rec.Header().Get("Content-Security-Policy"), "img-src 'self' data: blob:;")
	require.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	require.Equal(t, "max-age=31536000", rec.Header().Get("Strict-Transport-Security"))
	h.deps.PublicURL = &url.URL{Scheme: "http", Host: "10.0.0.5:8080"}
	require.Empty(t, do(New(h.deps), http.MethodGet, "/").Header().Get("Strict-Transport-Security"), "there is no https to insist on")

	do(h.h, http.MethodGet, "/invite/kz_inv_abcDEF123")
	require.Contains(t, h.log.String(), "/invite/kz_inv_***")
	require.NotContains(t, h.log.String(), "abcDEF123")
}

func TestPanicBecomesError(t *testing.T) {
	h := newHub(t, withUI(func(http.ResponseWriter, *http.Request) { panic("boom") }))
	rec := do(h.h, http.MethodGet, "/")
	require.Equal(t, http.StatusInternalServerError, rec.Code)
	require.NotContains(t, rec.Body.String(), "boom")
	require.Contains(t, h.log.String(), "boom")

	h = newHub(t, withUI(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "partial")
		panic("late")
	}))
	require.PanicsWithValue(t, http.ErrAbortHandler, func() { do(h.h, http.MethodGet, "/") })
}

func TestStreamingWorksThroughMiddleware(t *testing.T) {
	h := newHub(t, withUI(func(w http.ResponseWriter, _ *http.Request) {
		if err := http.NewResponseController(w).Flush(); err != nil {
			panic(err)
		}
	}))
	require.True(t, do(h.h, http.MethodGet, "/").Flushed)
}
