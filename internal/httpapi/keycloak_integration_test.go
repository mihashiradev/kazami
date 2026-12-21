//go:build integration

package httpapi

import (
	"bytes"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/platform/dockertest"
	"github.com/mihashiradev/kazami/internal/sso"
)

const (
	keycloakImage = "quay.io/keycloak/keycloak:26.4"
	keycloakAdmin = "admin-password"
	personPass    = "person-password"
	clientSecret  = "keycloak-client-secret"
)

var (
	reLoginForm = regexp.MustCompile(`<form[^>]+id="kc-form-login"[^>]+action="([^"]+)"`)
	reInput     = regexp.MustCompile(`(?i)<input[^>]+name="(SAMLResponse|RelayState)"[^>]+value="([^"]*)"`)
)

// keycloak is a real provider behind an HTTPS proxy: the hub accepts nothing less.
type keycloak struct {
	t   *testing.T
	srv *httptest.Server
}

func newKeycloak(t *testing.T) *keycloak {
	t.Helper()
	var target atomic.Pointer[url.URL]
	srv := httptest.NewTLSServer(&httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(target.Load())
			r.Out.Host = r.In.Host
			r.SetXForwarded()
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) { w.WriteHeader(http.StatusBadGateway) },
	})
	t.Cleanup(srv.Close)
	target.Store(&url.URL{Scheme: "http", Host: dockertest.Run(t, keycloakImage, "8080/tcp", []string{
		"KC_BOOTSTRAP_ADMIN_USERNAME=admin", "KC_BOOTSTRAP_ADMIN_PASSWORD=" + keycloakAdmin,
		"KC_HOSTNAME=" + srv.URL, "KC_PROXY_HEADERS=xforwarded", "KC_HTTP_ENABLED=true",
	}, "start-dev")})
	k := &keycloak{t: t, srv: srv}
	require.Eventually(t, func() bool {
		code, _ := k.send(k.browser(), "GET", srv.URL+"/realms/master", "", nil, "")
		return code == http.StatusOK
	}, 3*time.Minute, time.Second)
	k.addRealm()
	return k
}

func (k *keycloak) issuer() string { return k.srv.URL + "/realms/acme" }

// browser keeps cookies and stops at redirects.
func (k *keycloak) browser() *http.Client {
	jar, err := cookiejar.New(nil)
	require.NoError(k.t, err)
	return &http.Client{
		Transport: k.srv.Client().Transport, Jar: jar, Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func (k *keycloak) send(c *http.Client, method, to, contentType string, body []byte, bearer string) (code int, text string) {
	k.t.Helper()
	req, err := http.NewRequestWithContext(k.t.Context(), method, to, bytes.NewReader(body))
	require.NoError(k.t, err)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	res, err := c.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(res.Body)
	require.NoError(k.t, err)
	if to := res.Header.Get("Location"); to != "" {
		return res.StatusCode, to
	}
	return res.StatusCode, string(raw)
}

const formType = "application/x-www-form-urlencoded"

func (k *keycloak) addRealm() {
	k.t.Helper()
	form := url.Values{"grant_type": {"password"}, "client_id": {"admin-cli"}, "username": {"admin"}, "password": {keycloakAdmin}}
	code, text := k.send(k.browser(), "POST", k.srv.URL+"/realms/master/protocol/openid-connect/token", formType, []byte(form.Encode()), "")
	require.Equal(k.t, http.StatusOK, code, text)
	var token struct {
		Access string `json:"access_token"`
	}
	require.NoError(k.t, json.Unmarshal([]byte(text), &token))

	person := func(name string, groups ...string) m {
		return m{
			"username": name, "enabled": true, "email": name + "@example.com", "emailVerified": true, "firstName": name, "lastName": "Example",
			"groups": groups, "credentials": []m{{"type": "password", "value": personPass, "temporary": false}},
		}
	}
	samlMapper := func(name, kind string, config m) m {
		return m{"name": name, "protocol": "saml", "protocolMapper": kind, "config": config}
	}
	realm, err := json.Marshal(m{
		"realm": "acme", "enabled": true,
		"groups": []m{{"name": "sre"}, {"name": "leads"}},
		"users":  []m{person("anna", "/sre"), person("bob"), person("lee", "/sre", "/leads")},
		"clients": []m{
			{
				"clientId": "kazami-hub", "secret": clientSecret, "redirectUris": []string{"https://hub.example.com" + sso.OIDCCallback},
				"protocolMappers": []m{{
					"name": "groups", "protocol": "openid-connect", "protocolMapper": "oidc-group-membership-mapper",
					"config": m{"claim.name": "groups", "full.path": "true", "id.token.claim": "true", "userinfo.token.claim": "true"},
				}},
			},
			{
				"clientId": "https://hub.example.com" + sso.SAMLMetadata, "protocol": "saml", "redirectUris": []string{"https://hub.example.com" + sso.SAMLACS},
				"attributes": m{"saml.client.signature": "false", "saml.assertion.signature": "true", "saml.authnstatement": "true", "saml.force.post.binding": "true", "saml_name_id_format": "persistent"},
				"protocolMappers": []m{
					samlMapper("email", "saml-user-property-mapper", m{"user.attribute": "email", "attribute.name": "email", "attribute.nameformat": "Basic"}),
					samlMapper("name", "saml-user-property-mapper", m{"user.attribute": "firstName", "attribute.name": "name", "attribute.nameformat": "Basic"}),
					samlMapper("groups", "saml-group-membership-mapper", m{"attribute.name": "groups", "attribute.nameformat": "Basic", "full.path": "false", "single": "true"}),
				},
			},
		},
	})
	require.NoError(k.t, err)
	code, text = k.send(k.browser(), "POST", k.srv.URL+"/admin/realms", "application/json", realm, token.Access)
	require.Equal(k.t, http.StatusCreated, code, text)
}

// signIn fills in the form of Keycloak and returns its answer: an address or a page.
func (k *keycloak) signIn(to, name string) string {
	k.t.Helper()
	b := k.browser()
	code, page := k.send(b, "GET", to, "", nil, "")
	require.Equal(k.t, http.StatusOK, code, page)
	form := reLoginForm.FindStringSubmatch(page)
	require.NotNil(k.t, form, page)
	_, answer := k.send(b, "POST", html.UnescapeString(form[1]), formType, []byte(url.Values{"username": {name}, "password": {personPass}}.Encode()), "")
	return answer
}

func TestKeycloak(t *testing.T) {
	k := newKeycloak(t)

	t.Run("oidc", func(t *testing.T) {
		h, owner := ready(t)
		h.trust(k.srv.Certificate())
		owner.ok("PATCH", ssoPath, m{
			"enabled": true, "provider": "keycloak", "issuer": k.issuer(), "clientId": "kazami-hub", "secret": "wrong secret",
			"mappings": []m{{"group": "sre", "role": "editor"}, {"group": "leads", "role": "admin"}},
		})
		require.Equal(t, false, owner.ok("POST", ssoPath+"/test", nil).at("lastTest", "ok"))
		owner.ok("PATCH", ssoPath, m{"secret": clientSecret})
		test := owner.ok("POST", ssoPath+"/test", nil)
		require.Equal(t, true, test.at("lastTest", "ok"), test.text)

		for name, role := range map[string]string{"anna": "editor", "bob": "viewer", "lee": "admin"} {
			b := h.client()
			back := k.signIn(b.open(sso.OIDCStart+"?next=/hosts").header.Get("Location"), name)
			require.True(t, strings.HasPrefix(back, "https://hub.example.com"+sso.OIDCCallback), back)
			require.Equal(t, "/hosts", b.open(strings.TrimPrefix(back, "https://hub.example.com")).header.Get("Location"))
			me := b.signedIn()
			require.Equal(t, name+"@example.com", me["email"])
			require.Equal(t, role, me["org"].(m)["role"], name)
		}
	})

	t.Run("saml", func(t *testing.T) {
		h, owner := ready(t)
		h.trust(k.srv.Certificate())
		owner.ok("PATCH", ssoPath, m{
			"enabled": true, "protocol": "saml", "metadataUrl": k.issuer() + "/protocol/saml/descriptor",
			"mappings": []m{{"group": "sre", "role": "editor"}, {"group": "leads", "role": "admin"}},
		})
		test := owner.ok("POST", ssoPath+"/test", nil)
		require.Equal(t, true, test.at("lastTest", "ok"), test.text)

		for name, role := range map[string]string{"anna": "editor", "bob": "viewer", "lee": "admin"} {
			b := h.client()
			page := k.signIn(b.open(sso.SAMLStart+"?next=/hosts").header.Get("Location"), name)
			form := url.Values{}
			for _, in := range reInput.FindAllStringSubmatch(page, -1) {
				form.Set(in[1], html.UnescapeString(in[2]))
			}
			require.Len(t, form, 2, page)
			require.Equal(t, "/hosts", b.post(sso.SAMLACS, form).header.Get("Location"))
			me := b.signedIn()
			require.Equal(t, name+"@example.com", me["email"])
			require.Equal(t, role, me["org"].(m)["role"], name)
		}
	})
}
