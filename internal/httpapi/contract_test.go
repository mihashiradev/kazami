package httpapi

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

const openapiFile = "../../api/openapi.json"

// The file is committed, so the UI types and reviews see every change of the API.
// KAZAMI_UPDATE=1 go test ./internal/httpapi -run TestOpenAPIIsFresh rewrites it.
func TestOpenAPIIsFresh(t *testing.T) {
	want, err := OpenAPI()
	require.NoError(t, err)
	if os.Getenv("KAZAMI_UPDATE") != "" {
		require.NoError(t, os.WriteFile(openapiFile, want, 0o644))
	}
	got, err := os.ReadFile(openapiFile)
	require.NoError(t, err)
	require.True(t, bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), want), "run: make openapi")
}

// Every private route must refuse a stranger before it does anything.
func TestStrangersAreRefused(t *testing.T) {
	h, _ := ready(t)
	for _, rt := range (&api{h.deps}).routes() {
		if rt.access < personal {
			continue
		}
		rec := httptest.NewRecorder()
		h.h.ServeHTTP(rec, httptest.NewRequest(rt.method, apiPrefix+rt.path, nil))
		require.Equal(t, http.StatusUnauthorized, rec.Code, "%s %s", rt.method, rt.path)
	}
}
