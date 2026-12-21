package httpapi

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func newTest(ready error, ui http.HandlerFunc) (http.Handler, *bytes.Buffer) {
	var log bytes.Buffer
	return New(Deps{
		Log:   slog.New(slog.NewJSONHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})),
		UI:    ui,
		Ready: func(context.Context) error { return ready },
	}), &log
}

func page(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ui") }

func do(h http.Handler, method, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestHealth(t *testing.T) {
	h, _ := newTest(nil, page)
	for _, target := range []string{"/healthz", "/readyz"} {
		rec := do(h, http.MethodGet, target)
		require.Equal(t, http.StatusOK, rec.Code)
		require.JSONEq(t, `{"status":"ok"}`, rec.Body.String())
	}

	h, log := newTest(errors.New("disk is on fire"), page)
	require.Equal(t, http.StatusOK, do(h, http.MethodGet, "/healthz").Code)
	rec := do(h, http.MethodGet, "/readyz")
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	require.NotContains(t, rec.Body.String(), "fire")
	require.Contains(t, log.String(), "disk is on fire")
}

func TestUnknownAPIPathsReturnJSON(t *testing.T) {
	h, _ := newTest(nil, page)
	for _, target := range []string{"/api/v1/nope", "/agent/v1/report", "/otlp/v1/logs"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			rec := do(h, method, target)
			require.Equal(t, http.StatusNotFound, rec.Code, target)
			require.JSONEq(t, `{"error":{"code":"not_found","message":"Not found"}}`, rec.Body.String())
		}
	}
	require.Equal(t, "ui", do(h, http.MethodGet, "/hosts/web-01").Body.String())
}

func TestHeadersAndLog(t *testing.T) {
	h, log := newTest(nil, page)
	req := httptest.NewRequest(http.MethodGet, "/hosts?token=secret", nil)
	req.Header.Set(headerRequestID, "forged")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	id := rec.Header().Get(headerRequestID)
	require.Len(t, id, 16)
	require.Contains(t, log.String(), id)
	require.Contains(t, log.String(), `"status":200`)
	require.NotContains(t, log.String(), "secret")
	require.Contains(t, rec.Header().Get("Content-Security-Policy"), "img-src 'self' data: blob:;")
	require.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
}

func TestPanicBecomesError(t *testing.T) {
	h, log := newTest(nil, func(http.ResponseWriter, *http.Request) { panic("boom") })
	rec := do(h, http.MethodGet, "/")
	require.Equal(t, http.StatusInternalServerError, rec.Code)
	require.NotContains(t, rec.Body.String(), "boom")
	require.Contains(t, log.String(), "boom")

	h, _ = newTest(nil, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "partial")
		panic("late")
	})
	require.PanicsWithValue(t, http.ErrAbortHandler, func() { do(h, http.MethodGet, "/") })
}

func TestStreamingWorksThroughMiddleware(t *testing.T) {
	h, _ := newTest(nil, func(w http.ResponseWriter, _ *http.Request) {
		if err := http.NewResponseController(w).Flush(); err != nil {
			panic(err)
		}
	})
	require.True(t, do(h, http.MethodGet, "/").Flushed)
}
