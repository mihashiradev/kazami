package deliver

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAlive(t *testing.T) {
	status, answer := 200, `{"status":"ok"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/readyz", r.URL.Path)
		require.Empty(t, r.Header.Get("Authorization"), "the key is not needed for it")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	defer srv.Close()
	at, err := url.Parse(srv.URL)
	require.NoError(t, err)
	hub, err := NewHub(HubOptions{URL: at, Token: "x"})
	require.NoError(t, err)
	require.NoError(t, hub.Alive(t.Context()))

	status, answer = 503, `{"status":"unavailable"}`
	require.ErrorContains(t, hub.Alive(t.Context()), "503")
	status, answer = 502, "Bad Gateway"
	require.ErrorContains(t, hub.Alive(t.Context()), "502")
	status, answer = 200, "<html>Welcome to nginx</html>"
	require.ErrorContains(t, hub.Alive(t.Context()), "something else")
	srv.Close()
	require.Error(t, hub.Alive(t.Context()))
}
