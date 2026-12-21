// Package ssotest has small identity providers for tests: OpenID Connect and SAML.
package ssotest

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/crewjam/saml"
	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/require"
)

// Names that the hub under test uses at the provider.
const (
	ClientID     = "kazami"
	ClientSecret = "test-client-secret"
)

var key = sync.OnceValue(func() *rsa.PrivateKey {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return k
})

// OIDC is an OpenID Connect provider with one person at a time.
type OIDC struct {
	*httptest.Server
	t *testing.T

	// Claims of the ID token besides the standard ones; a change overrides those as well.
	Claims map[string]any
	// UserInfo are the claims that only the user info endpoint tells.
	UserInfo map[string]any
	// Scopes is the last requested scope.
	Scopes string

	codes map[string]url.Values
}

// NewOIDC starts a provider.
func NewOIDC(t *testing.T) *OIDC {
	p := &OIDC{t: t, Claims: map[string]any{}, codes: map[string]url.Values{}}
	mux := http.NewServeMux()
	send := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		send(w, map[string]any{
			"issuer": p.URL, "authorization_endpoint": p.URL + "/auth", "token_endpoint": p.URL + "/token",
			"userinfo_endpoint": p.URL + "/userinfo", "jwks_uri": p.URL + "/keys",
			"id_token_signing_alg_values_supported": []string{"HS256", "RS256"}, "scopes_supported": []string{"openid", "email", "profile"},
		})
	})
	mux.HandleFunc("GET /keys", func(w http.ResponseWriter, _ *http.Request) {
		send(w, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: key().Public(), KeyID: "1", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("GET /auth", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		code := rand.Text()
		p.codes[code], p.Scopes = q, q.Get("scope")
		http.Redirect(w, r, q.Get("redirect_uri")+"?"+url.Values{"code": {code}, "state": {q.Get("state")}, "iss": {p.URL}}.Encode(), http.StatusFound) //nolint:gosec // this is what a provider does
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		id, secret, _ := r.BasicAuth()
		if id != ClientID || secret != ClientSecret {
			w.WriteHeader(http.StatusUnauthorized)
			send(w, map[string]string{"error": "invalid_client"})
			return
		}
		q, ok := p.codes[r.PostFormValue("code")]
		delete(p.codes, r.PostFormValue("code"))
		sum := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
		if !ok || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") != base64.RawURLEncoding.EncodeToString(sum[:]) ||
			r.PostFormValue("redirect_uri") != q.Get("redirect_uri") {
			w.WriteHeader(http.StatusBadRequest)
			send(w, map[string]string{"error": "invalid_grant"})
			return
		}
		send(w, map[string]any{"access_token": "access", "token_type": "Bearer", "id_token": p.token(q.Get("nonce"))})
	})
	mux.HandleFunc("GET /userinfo", func(w http.ResponseWriter, _ *http.Request) {
		info := map[string]any{"sub": p.Claims["sub"]}
		for k, v := range p.UserInfo {
			info[k] = v
		}
		send(w, info)
	})
	p.Server = httptest.NewTLSServer(mux)
	t.Cleanup(p.Close)
	return p
}

func (p *OIDC) token(nonce string) string {
	now := time.Now()
	claims := map[string]any{"iss": p.URL, "aud": ClientID, "nonce": nonce, "iat": now.Unix(), "exp": now.Add(time.Minute).Unix()}
	for k, v := range p.Claims {
		claims[k] = v
	}
	raw, err := json.Marshal(claims)
	require.NoError(p.t, err)
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key(), KeyID: "1"}}, nil)
	require.NoError(p.t, err)
	sig, err := signer.Sign(raw)
	require.NoError(p.t, err)
	token, err := sig.CompactSerialize()
	require.NoError(p.t, err)
	return token
}

// Person sets who signs in next.
func (p *OIDC) Person(sub, email, name string, groups ...string) {
	p.Claims = map[string]any{"sub": sub, "email": email, "email_verified": true, "name": name, "groups": groups}
}

// Answer visits the provider like a browser and returns the query it sends the browser back with.
func (p *OIDC) Answer(address string) url.Values {
	client := p.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Get(address)
	require.NoError(p.t, err)
	defer func() { _ = resp.Body.Close() }()
	back, err := resp.Location()
	require.NoError(p.t, err)
	return back.Query()
}

// SAML is a SAML 2.0 provider with one person at a time.
type SAML struct {
	*httptest.Server
	t   *testing.T
	idp *saml.IdentityProvider

	// Session is who signs in next.
	Session saml.Session
	// Fingerprint of the signing certificate.
	Fingerprint [32]byte
	// Change spoils an assertion before it is signed.
	Change func(*saml.Assertion)
}

type hubs struct{ hub *saml.EntityDescriptor }

func (h hubs) GetServiceProvider(_ *http.Request, id string) (*saml.EntityDescriptor, error) {
	if id != h.hub.EntityID {
		return nil, os.ErrNotExist
	}
	return h.hub, nil
}

// NewSAML starts a provider that knows the hub by its metadata.
func NewSAML(t *testing.T, hubMetadata []byte) *SAML {
	p := &SAML{t: t}
	hub := &saml.EntityDescriptor{}
	require.NoError(t, xml.Unmarshal(hubMetadata, hub))
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "idp"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key().Public(), key())
	require.NoError(t, err)
	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	p.Fingerprint = sha256.Sum256(der)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /metadata", func(w http.ResponseWriter, r *http.Request) { p.idp.ServeMetadata(w, r) })
	p.Server = httptest.NewTLSServer(mux)
	t.Cleanup(p.Close)
	base, err := url.Parse(p.URL)
	require.NoError(t, err)
	p.idp = &saml.IdentityProvider{
		Key: key(), Certificate: cert, MetadataURL: *base.JoinPath("metadata"), SSOURL: *base.JoinPath("sso"),
		ServiceProviderProvider: hubs{hub},
	}
	return p
}

// Person sets who signs in next.
func (p *SAML) Person(id, email, name string, groups ...string) {
	p.Session = saml.Session{
		ID: "s1", Index: "s1", NameID: id, NameIDFormat: string(saml.PersistentNameIDFormat), CreateTime: time.Now(), ExpireTime: time.Now().Add(time.Hour),
		UserEmail: email, UserCommonName: name, Groups: groups,
	}
}

// Answer visits the provider like a browser and returns the form it makes the browser send.
func (p *SAML) Answer(address string) url.Values {
	r := httptest.NewRequest(http.MethodGet, address, nil)
	req, err := saml.NewIdpAuthnRequest(p.idp, r)
	require.NoError(p.t, err)
	require.NoError(p.t, req.Validate())
	require.NoError(p.t, saml.DefaultAssertionMaker{}.MakeAssertion(req, &p.Session))
	if p.Change != nil {
		p.Change(req.Assertion)
	}
	form, err := req.PostBinding()
	require.NoError(p.t, err)
	return url.Values{"SAMLResponse": {form.SAMLResponse}, "RelayState": {form.RelayState}}
}
