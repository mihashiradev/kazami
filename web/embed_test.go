package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"
)

func get(h http.Handler, method, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestHandler(t *testing.T) {
	h := handler(fstest.MapFS{
		"index.html":           {Data: []byte("<html>app</html>")},
		"favicon.svg":          {Data: []byte("<svg/>")},
		"assets/app-1a2b.js":   {Data: []byte("app()")},
		"docs/img/en/host.jpg": {Data: []byte("jpg")},
		"sw.js":                {Data: []byte("push()")},
		"manifest.webmanifest": {Data: []byte("{}")},
	})
	const immutable = "public, max-age=31536000, immutable"

	for _, tc := range []struct {
		target, body, cache string
		code                int
	}{
		{"/", "<html>app</html>", "no-cache", 200},
		{"/index.html", "<html>app</html>", "no-cache", 200},
		{"/hosts/web-01.example.com", "<html>app</html>", "no-cache", 200},
		{"/hosts/a/../../../etc/passwd", "<html>app</html>", "no-cache", 200},
		{"/docs", "<html>app</html>", "no-cache", 200},
		{"/docs/img/", "<html>app</html>", "no-cache", 200},
		{"/favicon.svg", "<svg/>", "public, max-age=3600", 200},
		{"/docs/img/en/host.jpg", "jpg", "public, max-age=3600", 200},
		{"/assets/app-1a2b.js", "app()", immutable, 200},
		{"/sw.js", "push()", "no-cache", 200},
		{"/manifest.webmanifest", "{}", "no-cache", 200},
		{"/assets/old-9z.js", "404 page not found\n", "no-store", 404},
	} {
		rec := get(h, http.MethodGet, tc.target)
		require.Equal(t, tc.code, rec.Code, tc.target)
		require.Equal(t, tc.body, rec.Body.String(), tc.target)
		require.Equal(t, tc.cache, rec.Header().Get("Cache-Control"), tc.target)
	}

	require.Contains(t, get(h, http.MethodGet, "/").Header().Get("Content-Type"), "text/html")
	require.Contains(t, get(h, http.MethodGet, "/assets/app-1a2b.js").Header().Get("Content-Type"), "javascript")
	require.Contains(t, get(h, http.MethodGet, "/sw.js").Header().Get("Content-Type"), "javascript")
	require.Equal(t, "application/manifest+json", get(h, http.MethodGet, "/manifest.webmanifest").Header().Get("Content-Type"))
	require.Equal(t, http.StatusOK, get(h, http.MethodHead, "/").Code)
	require.Equal(t, http.StatusMethodNotAllowed, get(h, http.MethodPost, "/").Code)
}

func TestHandlerWithoutUI(t *testing.T) {
	h := handler(fstest.MapFS{".gitkeep": {}})
	for _, target := range []string{"/", "/.gitkeep"} {
		rec := get(h, http.MethodGet, target)
		require.Equal(t, http.StatusServiceUnavailable, rec.Code)
		require.Contains(t, rec.Body.String(), "make ui")
	}
}
