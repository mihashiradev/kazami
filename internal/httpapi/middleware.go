package httpapi

import (
	"crypto/rand"
	"log/slog"
	"net/http"
	"regexp"
	"runtime/debug"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/meter"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	headerRequestID = "X-Request-Id"
	typeEvents      = "text/event-stream"
)

// blob: images are needed to resize an avatar in the browser before upload.
const contentSecurityPolicy = "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; " +
	"object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

// withRequestID gives every request an id that support can find in the log.
// Client values are ignored: they could be used to forge log entries.
func withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(headerRequestID, strings.ToLower(rand.Text()[:16]))
		next.ServeHTTP(w, r)
	})
}

// withSecurityHeaders tells browsers what the pages of the hub may do. secure means that people
// open the hub over https: then a browser must never try plain http again.
func withSecurityHeaders(secure bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), geolocation=(), microphone=(), payment=(), usb=()")
		if secure {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

// Links in letters carry a token in the path. It must not get into the log.
var reToken = regexp.MustCompile(`(kz_[a-z]{3}_)[0-9A-Za-z]+`)

// withLog writes one line per request. The query string is left out because it may hold secrets.
func withLog(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		rec := &recorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		took := time.Since(started)
		if w.Header().Get("Content-Type") != typeEvents {
			meter.Request(r.Pattern, rec.status, took)
		}

		level := slog.LevelDebug
		if rec.status >= http.StatusInternalServerError {
			level = slog.LevelWarn
		} else if (strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == pathMCP) && (r.URL.Path != agentproto.PathMetrics || rec.status >= http.StatusBadRequest) {
			level = slog.LevelInfo
		}
		log.LogAttrs(r.Context(), level, "http request",
			slog.String("request_id", w.Header().Get(headerRequestID)),
			slog.String("method", r.Method),
			slog.String("path", reToken.ReplaceAllString(r.URL.Path, "$1***")),
			slog.Int("status", rec.status),
			slog.Int64("bytes", rec.bytes),
			slog.Duration("duration", took),
		)
	})
}

func (a *api) withRecover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			p := recover()
			if p == nil {
				return
			}
			if p == http.ErrAbortHandler {
				panic(p) // the standard way to drop a connection
			}
			a.Log.ErrorContext(r.Context(), "http handler panic", "panic", p, "stack", string(debug.Stack()),
				"request_id", w.Header().Get(headerRequestID))
			if rec, ok := w.(*recorder); ok && rec.status != 0 {
				panic(http.ErrAbortHandler) // the response has started, it cannot become an error
			}
			a.fail(w, r, apperr.New(http.StatusInternalServerError, "internal", "err.internal"))
		}()
		next.ServeHTTP(w, r)
	})
}

// recorder remembers the status and size of a response.
type recorder struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (r *recorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *recorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += int64(n)
	return n, err
}

// Unwrap lets http.ResponseController reach the flusher, which streams need.
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
