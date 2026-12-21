package sso

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/apperr"
)

func TestValidate(t *testing.T) {
	f := apperr.Fields{}
	o := OIDC{Provider: "keycloak", Issuer: " https://id.example.com/realms/a ", ClientID: "kazami", ClientSecret: "12345678"}
	o.Validate(f)
	require.Empty(t, f)
	require.Equal(t, "https://id.example.com/realms/a", o.Issuer)
	o = OIDC{Provider: "custom", Issuer: "http://id.example.com", ClientSecret: "1"}
	o.Validate(f)
	require.Len(t, f, 4)
}

func TestDomains(t *testing.T) {
	got, ok := Domains([]string{" @Example.com", "example.com", "a-b.co"})
	require.True(t, ok)
	require.Equal(t, []string{"example.com", "a-b.co"}, got)
	for _, bad := range []string{"", "localhost", "a_b.com", "a..b"} {
		_, ok = Domains([]string{bad})
		require.False(t, ok, bad)
	}
}

func TestCheck(t *testing.T) {
	doc := map[string]any{}
	keys := `{"keys":[{}]}`
	keycloak := false // it gives the same answer about the secret and about the grant
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/.well-known/openid-configuration") && r.URL.Path != "/gone/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(doc)
		case r.URL.Path == "/keys":
			_, _ = w.Write([]byte(keys))
		case r.URL.Path == "/token":
			user, pass, _ := r.BasicAuth()
			right := user == "kazami" && pass == "right"
			if keycloak && (!right || r.FormValue("grant_type") == "client_credentials") {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"unauthorized_client"}`))
				return
			}
			if !right {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"invalid_client"}`))
				return
			}
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"unsupported_grant_type"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(issuer, secret string) (steps int, reason string) {
		doc["issuer"], doc["authorization_endpoint"], doc["token_endpoint"], doc["jwks_uri"] = srv.URL+"/", srv.URL+"/auth", srv.URL+"/token", srv.URL+"/keys"
		r := OIDC{Issuer: issuer, ClientID: "kazami", ClientSecret: secret}.check(t.Context(), srv.Client())
		if r.Err != nil {
			reason = r.Err.Key
		}
		return len(r.Steps), reason
	}
	steps, reason := run(srv.URL, "right")
	require.Empty(t, reason)
	require.Equal(t, 3, steps)
	_, reason = run(srv.URL, "wrong")
	require.Equal(t, "sso.fail.client", reason)
	keycloak = true
	_, reason = run(srv.URL, "right")
	require.Empty(t, reason)
	_, reason = run(srv.URL, "wrong")
	require.Equal(t, "sso.fail.client", reason)
	_, reason = run(srv.URL+"/other", "right")
	require.Equal(t, "sso.fail.issuer", reason)
	_, reason = run(srv.URL+"/gone", "right")
	require.Equal(t, "sso.fail.discovery", reason)
	keys = `{"keys":[]}`
	_, reason = run(srv.URL, "right")
	require.Equal(t, "sso.fail.keys", reason)
}
