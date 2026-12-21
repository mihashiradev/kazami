// Package httpapi is the HTTP surface of the hub: routing, middleware and thin handlers.
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"
)

const readyTimeout = 2 * time.Second

// Deps are the dependencies of the HTTP layer.
type Deps struct {
	Log *slog.Logger
	// UI serves everything that is not an API path.
	UI http.Handler
	// Ready reports why the hub cannot serve requests, or nil.
	Ready func(ctx context.Context) error
}

// New builds the root handler.
func New(d Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel()
		if err := d.Ready(ctx); err != nil {
			// The reason goes to the log only: this endpoint is public.
			d.Log.WarnContext(ctx, "not ready", "error", err, "request_id", w.Header().Get(headerRequestID))
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	// Machine clients must never receive the UI page instead of an error.
	for _, prefix := range []string{"/api/", "/agent/", "/otlp/"} {
		mux.HandleFunc(prefix, func(w http.ResponseWriter, _ *http.Request) {
			writeError(w, http.StatusNotFound, "not_found", "Not found")
		})
	}
	mux.Handle("/", d.UI)

	return withRequestID(withLog(d.Log, withRecover(d.Log, withSecurityHeaders(mux))))
}

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	var body errorBody
	body.Error.Code, body.Error.Message = code, message
	writeJSON(w, status, body)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body) // the client is gone, nothing to do
}
