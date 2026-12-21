package sso

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/crewjam/saml"
	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/platform/safenet"
	"github.com/mihashiradev/kazami/internal/sso/ssotest"
)

var hubURL = &url.URL{Scheme: "https", Host: "hub.example.com"}

// trust makes a client that knows a test server.
func trust(cert *x509.Certificate) safenet.Net {
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return safenet.Net{AllowLoopback: true, Timeout: 5 * time.Second, RootCAs: pool}
}

func code(t *testing.T, err error) string {
	t.Helper()
	var bad *Error
	require.ErrorAs(t, err, &bad)
	return bad.Code
}

func TestOIDCFlow(t *testing.T) {
	idp := ssotest.NewOIDC(t)
	n := trust(idp.Certificate())
	conf := Config{
		Protocol: ProtocolOIDC,
		OIDC:     OIDC{Issuer: idp.URL + "/", ClientID: ssotest.ClientID, ClientSecret: ssotest.ClientSecret, Scopes: []string{"openid", "email", "groups"}},
		Claims:   Claims{Email: "email", Name: "name", Groups: "groups"},
	}
	require.Nil(t, conf.Check(t.Context(), n).Err)
	run := func(change func(f *Flow, answer url.Values)) (Profile, error) {
		f := Flow{State: "state"}
		address, err := conf.Start(t.Context(), n, hubURL, &f)
		require.NoError(t, err)
		answer := idp.Answer(address)
		require.Equal(t, "state", answer.Get("state"))
		if change != nil {
			change(&f, answer)
		}
		return conf.Finish(t.Context(), n, hubURL, f, answer)
	}

	idp.Person("42", "Anna@Example.com", " Anna  K ", "/sre", "dev")
	p, err := run(nil)
	require.NoError(t, err)
	require.Equal(t, Profile{Issuer: idp.URL, Subject: "42", Email: "anna@example.com", Name: "Anna K", Verified: Yes, Groups: []string{"/sre", "dev"}}, p)
	require.Equal(t, "openid email", idp.Scopes, "a scope the provider does not know is left out")

	// A short ID token, the rest comes from the user info. Groups lie deeper, as roles of Keycloak do.
	conf.Claims.Groups = "realm_access.roles"
	idp.Claims = map[string]any{"sub": "42"}
	idp.UserInfo = map[string]any{"email": "anna@example.com", "name": "Anna", "realm_access": map[string]any{"roles": []string{"sre"}}}
	p, err = run(nil)
	require.NoError(t, err)
	require.Equal(t, []string{"sre"}, p.Groups)
	require.Equal(t, Unknown, p.Verified)
	idp.UserInfo["sub"] = "43"
	_, err = run(nil)
	require.Equal(t, CodeProvider, code(t, err), "the user info is about somebody else")
	idp.UserInfo = nil

	idp.Person("42", "anna@example.com", "Anna", "sre")
	idp.Claims["email_verified"] = false
	p, err = run(nil)
	require.NoError(t, err)
	require.Equal(t, No, p.Verified)
	conf.Claims.Email = "upn"
	idp.Claims["upn"] = "other@example.com"
	p, err = run(nil)
	require.NoError(t, err)
	require.Equal(t, Unknown, p.Verified, "the mark is about another claim")
	conf.Claims.Email = "email"

	for name, spoil := range map[string]func(f *Flow, answer url.Values){
		"nonce":    func(f *Flow, _ url.Values) { f.Nonce = "other" },
		"no nonce": func(f *Flow, _ url.Values) { f.Nonce = "" },
		"verifier": func(f *Flow, _ url.Values) { f.Verifier = "other" },
		"code":     func(_ *Flow, a url.Values) { a.Set("code", "other") },
		"issuer":   func(_ *Flow, a url.Values) { a.Set("iss", "https://evil.example.com") },
		"error":    func(_ *Flow, a url.Values) { a.Set("error", "server_error") },
	} {
		_, err = run(spoil)
		require.Equal(t, CodeProvider, code(t, err), name)
	}
	_, err = run(func(_ *Flow, a url.Values) { a.Set("error", "access_denied") })
	require.Equal(t, CodeDenied, code(t, err))
	for name, v := range map[string]any{"iss": "https://evil.example.com", "aud": "another", "exp": time.Now().Add(-time.Hour).Unix(), "sub": ""} {
		idp.Person("42", "anna@example.com", "Anna")
		idp.Claims[name] = v
		_, err = run(nil)
		require.Equal(t, CodeProvider, code(t, err), name)
	}

	conf.OIDC.Issuer = idp.URL + "/other"
	_, err = conf.Start(t.Context(), n, hubURL, &Flow{State: "state"})
	require.Equal(t, CodeProvider, code(t, err))
}

func TestSAMLFlow(t *testing.T) {
	meta, err := Metadata(hubURL)
	require.NoError(t, err)
	idp := ssotest.NewSAML(t, meta)
	n := trust(idp.Certificate())
	fp, ok := Fingerprint(hex.EncodeToString(idp.Fingerprint[:]))
	require.True(t, ok)
	conf := Config{
		Protocol: ProtocolSAML, SAML: SAML{MetadataURL: idp.URL + "/metadata", Fingerprint: fp},
		Claims: Claims{Email: "email", Name: "cn", Groups: "eduPersonAffiliation"},
	}
	require.Nil(t, conf.Check(t.Context(), n).Err)
	run := func(change func(f *Flow, answer url.Values)) (Profile, error) {
		f := Flow{State: "state"}
		address, err := conf.Start(t.Context(), n, hubURL, &f)
		require.NoError(t, err)
		require.NotEmpty(t, f.RequestID)
		answer := idp.Answer(address)
		require.Equal(t, "state", answer.Get("RelayState"))
		if change != nil {
			change(&f, answer)
		}
		return conf.Finish(t.Context(), n, hubURL, f, answer)
	}

	idp.Person("id-42", "Anna@Example.com", "Anna K", "sre", "dev")
	p, err := run(nil)
	require.NoError(t, err)
	require.Equal(t, Profile{Issuer: idp.URL + "/metadata", Subject: "id-42", Email: "anna@example.com", Name: "Anna K", Verified: Yes, Groups: []string{"sre", "dev"}}, p)

	// A new identifier every time cannot be remembered, the address can.
	idp.Session.NameIDFormat = string(saml.TransientNameIDFormat)
	p, err = run(nil)
	require.NoError(t, err)
	require.Equal(t, "anna@example.com", p.Subject)
	idp.Person("id-42", "anna@example.com", "Anna")

	for name, spoil := range map[string]func(f *Flow, answer url.Values){
		"request":    func(f *Flow, _ url.Values) { f.RequestID = "id-other" },
		"no request": func(f *Flow, _ url.Values) { f.RequestID = "" },
		"empty":      func(_ *Flow, a url.Values) { a.Del("SAMLResponse") },
		"garbage":    func(_ *Flow, a url.Values) { a.Set("SAMLResponse", "!") },
		"changed": func(_ *Flow, a url.Values) {
			raw, err := base64.StdEncoding.DecodeString(a.Get("SAMLResponse"))
			require.NoError(t, err)
			require.Contains(t, string(raw), "id-42")
			a.Set("SAMLResponse", base64.StdEncoding.EncodeToString([]byte(strings.ReplaceAll(string(raw), "id-42", "id-43"))))
		},
	} {
		_, err = run(spoil)
		require.Equal(t, CodeProvider, code(t, err), name)
	}
	for name, spoil := range map[string]func(a *saml.Assertion){
		"audience": func(a *saml.Assertion) {
			a.Conditions.AudienceRestrictions[0].Audience.Value = "https://other.example.com"
		},
		"expired": func(a *saml.Assertion) { a.Conditions.NotOnOrAfter = time.Now().Add(-time.Hour) },
		"issuer":  func(a *saml.Assertion) { a.Issuer.Value = "https://evil.example.com" },
	} {
		idp.Change = spoil
		_, err = run(nil)
		require.Equal(t, CodeProvider, code(t, err), name)
	}
	idp.Change = nil

	conf.SAML.Fingerprint = strings.Repeat("AA:", 31) + "AA"
	require.Equal(t, "sso.fail.fingerprint", conf.Check(t.Context(), n).Err.Key)
	_, err = conf.Start(t.Context(), n, hubURL, &Flow{State: "state"})
	require.Equal(t, CodeProvider, code(t, err))
	conf.SAML.Fingerprint = ""
	_, err = run(nil)
	require.NoError(t, err)
	conf.SAML.MetadataURL = idp.URL + "/missing"
	require.Equal(t, "sso.fail.metadata", conf.Check(t.Context(), n).Err.Key)
}

func TestFingerprint(t *testing.T) {
	want := strings.TrimSuffix(strings.Repeat("AB:", 32), ":")
	for _, s := range []string{want, strings.ToLower(want), strings.Repeat("ab", 32), " " + want} {
		got, ok := Fingerprint(s)
		require.True(t, ok, s)
		require.Equal(t, want, got)
	}
	for _, s := range []string{"", "ab", strings.Repeat("xy", 32), strings.Repeat("ab", 20)} {
		_, ok := Fingerprint(s)
		require.False(t, ok, s)
	}
}

func TestSettingsShape(t *testing.T) {
	require.True(t, ValidIssuer("https://id.example.com/realms/a"))
	for _, s := range []string{"", "http://id.example.com", "https://", "https://u:p@id.example.com", "https://id.example.com/?a=b", "https://id.example.com/#x"} {
		require.False(t, ValidIssuer(s), s)
	}
	require.True(t, ValidMetadataURL("https://id.example.com/saml?app=1"))
	require.True(t, SameGroup("/sre", "sre"))
	require.False(t, SameGroup("/a/sre", "sre"))
	require.False(t, Config{Protocol: ProtocolSAML}.Ready())
	require.Equal(t, uint16(tls.VersionTLS12), safenet.Net{}.Transport().TLSClientConfig.MinVersion)
}
