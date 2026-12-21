package sso

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/check"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
)

// Providers are the choices of the UI. All of them are plain OpenID Connect.
var Providers = []string{"keycloak", "okta", "entra", "google", "authentik", "other"}

// Signatures made with a public key. The shared-secret ones are not accepted.
var algorithms = []string{"RS256", "RS384", "RS512", "ES256", "ES384", "ES512", "PS256", "PS384", "PS512", "EdDSA"}

// OIDC is an application at an OpenID Connect provider.
type OIDC struct {
	Provider     string
	Issuer       string
	ClientID     string
	ClientSecret string
	Scopes       []string
}

// Validate normalizes the fields and reports problems with the texts of the UI.
func (o *OIDC) Validate(f apperr.Fields) {
	o.Issuer, o.ClientID, o.ClientSecret = strings.TrimSpace(o.Issuer), strings.TrimSpace(o.ClientID), strings.TrimSpace(o.ClientSecret)
	if !slices.Contains(Providers, o.Provider) {
		f.Add("provider", "err.value")
	}
	if !ValidIssuer(o.Issuer) {
		f.Add("issuer", "setup.signin.issuerErr")
	}
	if o.ClientID == "" || len(o.ClientID) > 256 {
		f.Add("clientId", "setup.signin.clientIdErr")
	}
	if len(o.ClientSecret) < 8 || len(o.ClientSecret) > 1024 {
		f.Add("clientSecret", "setup.signin.secretErr")
	}
}

// ValidIssuer checks the address of a provider.
func ValidIssuer(s string) bool { return validURL(s) && !strings.Contains(s, "?") }

// Check loads the provider metadata and signing keys, then tries the client secret.
func (o OIDC) Check(ctx context.Context, n safenet.Net) check.Result {
	n.Timeout = timeout
	return o.check(ctx, n.Client())
}

// description is the part of the provider metadata that the hub uses.
type description struct {
	Issuer        string   `json:"issuer"`
	Authorization string   `json:"authorization_endpoint"`
	Token         string   `json:"token_endpoint"`
	UserInfo      string   `json:"userinfo_endpoint"`
	JWKS          string   `json:"jwks_uri"`
	AuthMethods   []string `json:"token_endpoint_auth_methods_supported"`
	Algorithms    []string `json:"id_token_signing_alg_values_supported"`
	Scopes        []string `json:"scopes_supported"`
}

// basic tells how the provider takes the client secret.
func (d *description) basic() bool {
	return len(d.AuthMethods) == 0 || slices.Contains(d.AuthMethods, "client_secret_basic")
}

func (o OIDC) discover(ctx context.Context, client *http.Client) (*description, *apperr.Msg) {
	doc := &description{}
	status, msg := getJSON(ctx, client, strings.TrimRight(o.Issuer, "/")+"/.well-known/openid-configuration", doc)
	if msg != nil {
		return nil, msg
	}
	if status != http.StatusOK || doc.Issuer == "" {
		return nil, check.Fail("sso.fail.discovery", "status", status)
	}
	if strings.TrimRight(doc.Issuer, "/") != strings.TrimRight(o.Issuer, "/") {
		return nil, check.Fail("sso.fail.issuer", "issuer", doc.Issuer)
	}
	for _, endpoint := range []string{doc.Authorization, doc.Token, doc.JWKS} {
		if !reURL.MatchString(endpoint) {
			return nil, check.Fail("sso.fail.endpoints")
		}
	}
	return doc, nil
}

func (o OIDC) check(ctx context.Context, client *http.Client) check.Result {
	var r check.Result
	var doc *description
	r.Do("discovery", func() (msg *apperr.Msg) {
		doc, msg = o.discover(ctx, client)
		return msg
	})
	r.Do("keys", func() *apperr.Msg {
		var jwks struct {
			Keys []json.RawMessage `json:"keys"`
		}
		status, reason := getJSON(ctx, client, doc.JWKS, &jwks)
		if reason != nil {
			return reason
		}
		if status != http.StatusOK || len(jwks.Keys) == 0 {
			return check.Fail("sso.fail.keys")
		}
		return nil
	})
	r.Do("client", func() *apperr.Msg {
		// Most providers do not allow this grant to a web application, but they check the secret first.
		status, code, reason := o.askToken(ctx, client, doc, url.Values{"grant_type": {"client_credentials"}})
		if reason == nil && code == "unauthorized_client" {
			// Keycloak says so about a wrong secret as well as about the grant. An unknown code
			// tells them apart: with the right secret only the code is wrong.
			status, code, reason = o.askToken(ctx, client, doc, url.Values{"grant_type": {"authorization_code"}, "code": {"kazami-check"}})
		}
		switch {
		case reason != nil:
			return reason
		case status == http.StatusUnauthorized || code == "invalid_client" || code == "unauthorized_client":
			return check.Fail("sso.fail.client")
		case status >= http.StatusInternalServerError:
			return check.Fail("sso.fail.discovery", "status", status)
		}
		return nil
	})
	return r
}

// askToken sends a request to the token endpoint and returns the status and the error code.
func (o OIDC) askToken(ctx context.Context, client *http.Client, doc *description, form url.Values) (status int, code string, reason *apperr.Msg) {
	if !doc.basic() {
		form.Set("client_id", o.ClientID)
		form.Set("client_secret", o.ClientSecret)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, doc.Token, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, "", check.Fail("sso.fail.endpoints")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if doc.basic() {
		req.SetBasicAuth(url.QueryEscape(o.ClientID), url.QueryEscape(o.ClientSecret))
	}
	var body struct {
		Error string `json:"error"`
	}
	status, reason = doJSON(client, req, &body)
	return status, body.Error, reason
}

// oauth describes the application for one sign-in.
func (o OIDC) oauth(doc *description, hub *url.URL) *oauth2.Config {
	scopes := []string{oidc.ScopeOpenID}
	for _, s := range o.Scopes {
		// "groups" is a common name, not a standard one: Keycloak refuses the whole sign-in
		// when it has no such scope.
		unknown := s == "groups" && len(doc.Scopes) > 0 && !slices.Contains(doc.Scopes, s)
		if !unknown && !slices.Contains(scopes, s) {
			scopes = append(scopes, s)
		}
	}
	style := oauth2.AuthStyleInHeader
	if !doc.basic() {
		style = oauth2.AuthStyleInParams
	}
	return &oauth2.Config{
		ClientID: o.ClientID, ClientSecret: o.ClientSecret, RedirectURL: hub.String() + OIDCCallback, Scopes: scopes,
		Endpoint: oauth2.Endpoint{AuthURL: doc.Authorization, TokenURL: doc.Token, AuthStyle: style},
	}
}

func (o OIDC) start(ctx context.Context, n safenet.Net, hub *url.URL, f *Flow) (string, error) {
	doc, msg := o.discover(ctx, n.Client())
	if msg != nil {
		return "", reason(msg)
	}
	f.Nonce, f.Verifier = oauth2.GenerateVerifier(), oauth2.GenerateVerifier()
	return o.oauth(doc, hub).AuthCodeURL(f.State, oidc.Nonce(f.Nonce), oauth2.S256ChallengeOption(f.Verifier)), nil
}

func (o OIDC) finish(ctx context.Context, n safenet.Net, hub *url.URL, f Flow, q url.Values, names Claims) (Profile, error) {
	if e := q.Get("error"); e != "" {
		code := CodeProvider
		if e == "access_denied" {
			code = CodeDenied
		}
		return Profile{}, fail(code, "%.100q: %.300q", e, q.Get("error_description"))
	}
	client := n.Client()
	ctx = oidc.ClientContext(ctx, client)
	doc, msg := o.discover(ctx, client)
	if msg != nil {
		return Profile{}, reason(msg)
	}
	// RFC 9207: the answer must come from the provider the person was sent to.
	if iss := q.Get("iss"); iss != "" && iss != doc.Issuer {
		return Profile{}, fail(CodeProvider, "the answer is from another issuer: %.200q", iss)
	}
	conf := o.oauth(doc, hub)
	token, err := conf.Exchange(ctx, q.Get("code"), oauth2.VerifierOption(f.Verifier))
	if err != nil {
		return Profile{}, fail(CodeProvider, "exchange the code: %w", err)
	}
	raw, _ := token.Extra("id_token").(string)
	algs := slices.DeleteFunc(slices.Clone(algorithms), func(a string) bool {
		return len(doc.Algorithms) > 0 && !slices.Contains(doc.Algorithms, a)
	})
	provider := (&oidc.ProviderConfig{
		IssuerURL: doc.Issuer, AuthURL: doc.Authorization, TokenURL: doc.Token, UserInfoURL: doc.UserInfo, JWKSURL: doc.JWKS, Algorithms: algs,
	}).NewProvider(ctx)
	id, err := provider.VerifierContext(ctx, &oidc.Config{ClientID: o.ClientID, SupportedSigningAlgs: algs}).Verify(ctx, raw)
	if err != nil {
		return Profile{}, fail(CodeProvider, "verify the ID token: %w", err)
	}
	if f.Nonce == "" || id.Nonce != f.Nonce {
		return Profile{}, fail(CodeProvider, "the ID token is for another sign-in")
	}
	claims := map[string]any{}
	if err := id.Claims(&claims); err != nil {
		return Profile{}, fail(CodeProvider, "read the ID token: %w", err)
	}
	// Some providers keep the ID token short and give the rest here.
	if doc.UserInfo != "" && (text(claims, names.Email) == "" || text(claims, names.Name) == "" || names.Groups != "" && lookup(claims, names.Groups) == nil) {
		info, err := provider.UserInfo(ctx, oauth2.StaticTokenSource(token))
		if err != nil {
			return Profile{}, fail(CodeProvider, "read the user info: %w", err)
		}
		more := map[string]any{}
		if err := info.Claims(&more); err != nil || info.Subject != id.Subject {
			return Profile{}, fail(CodeProvider, "the user info is about somebody else: %w", err)
		}
		for k, v := range more {
			if _, ok := claims[k]; !ok {
				claims[k] = v
			}
		}
	}
	p := Profile{Issuer: doc.Issuer, Subject: id.Subject, Email: text(claims, names.Email), Name: text(claims, names.Name)}
	if names.Groups != "" {
		p.Groups = texts(lookup(claims, names.Groups))
	}
	// The mark is about the standard claim, not about any other one.
	if p.Email != "" && p.Email == text(claims, "email") {
		switch claims["email_verified"] {
		case true, "true":
			p.Verified = Yes
		case false, "false":
			p.Verified = No
		}
	}
	return p, nil
}

// lookup finds a claim by its name or by a path: realm_access.roles.
func lookup(claims map[string]any, name string) any {
	if v, ok := claims[name]; ok {
		return v
	}
	first, rest, ok := strings.Cut(name, ".")
	if !ok {
		return nil
	}
	inner, _ := claims[first].(map[string]any)
	return lookup(inner, rest)
}

func text(claims map[string]any, name string) string {
	s, _ := lookup(claims, name).(string)
	return strings.TrimSpace(s)
}

func texts(v any) []string {
	switch v := v.(type) {
	case string:
		return []string{v}
	case []any:
		var out []string
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func getJSON(ctx context.Context, client *http.Client, address string, into any) (int, *apperr.Msg) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return 0, check.Fail("sso.fail.endpoints")
	}
	return doJSON(client, req, into)
}

func doJSON(client *http.Client, req *http.Request, into any) (int, *apperr.Msg) {
	resp, err := client.Do(req)
	if err != nil {
		return 0, check.Network(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return 0, check.Network(err)
	}
	_ = json.Unmarshal(raw, into) // the caller checks the fields it needs
	return resp.StatusCode, nil
}
