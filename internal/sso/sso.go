// Package sso connects identity providers. For now it validates and checks an OpenID
// Connect provider; signing in through it comes with the next stage.
package sso

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/check"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
)

const (
	timeout    = 10 * time.Second
	maxBody    = 1 << 20
	maxDomains = 50
)

var (
	reURL     = regexp.MustCompile(`^https://[^\s/]+\S*$`)
	reDomain  = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)
	providers = []string{"keycloak", "okta", "entra", "google", "authentik", "other"}
)

// OIDC is an application at an OpenID Connect provider.
type OIDC struct {
	Provider     string
	Issuer       string
	ClientID     string
	ClientSecret string
}

// Validate normalizes the fields and reports problems with the texts of the UI.
func (o *OIDC) Validate(f apperr.Fields) {
	o.Issuer, o.ClientID, o.ClientSecret = strings.TrimSpace(o.Issuer), strings.TrimSpace(o.ClientID), strings.TrimSpace(o.ClientSecret)
	if !slices.Contains(providers, o.Provider) {
		f.Add("provider", "err.value")
	}
	if u, err := url.Parse(o.Issuer); err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || !reURL.MatchString(o.Issuer) {
		f.Add("issuer", "setup.signin.issuerErr")
	}
	if o.ClientID == "" || len(o.ClientID) > 256 {
		f.Add("clientId", "setup.signin.clientIdErr")
	}
	if len(o.ClientSecret) < 8 || len(o.ClientSecret) > 1024 {
		f.Add("clientSecret", "setup.signin.secretErr")
	}
}

// Domains normalizes a list of mail domains, dropping duplicates.
func Domains(list []string) (domains []string, ok bool) {
	out := []string{}
	for _, d := range list {
		d = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(d)), "@")
		if len(d) > 253 || !reDomain.MatchString(d) {
			return nil, false
		}
		if !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	return out, len(out) <= maxDomains
}

// Check loads the provider metadata and signing keys, then tries the client secret.
func (o OIDC) Check(ctx context.Context, n safenet.Net) check.Result {
	n.Timeout = timeout
	return o.check(ctx, n.Client())
}

func (o OIDC) check(ctx context.Context, client *http.Client) check.Result {
	var r check.Result
	var doc struct {
		Issuer        string   `json:"issuer"`
		Authorization string   `json:"authorization_endpoint"`
		Token         string   `json:"token_endpoint"`
		JWKS          string   `json:"jwks_uri"`
		AuthMethods   []string `json:"token_endpoint_auth_methods_supported"`
	}
	r.Do("discovery", func() *apperr.Msg {
		status, reason := getJSON(ctx, client, strings.TrimRight(o.Issuer, "/")+"/.well-known/openid-configuration", &doc)
		if reason != nil {
			return reason
		}
		if status != http.StatusOK || doc.Issuer == "" {
			return check.Fail("sso.fail.discovery", "status", status)
		}
		if strings.TrimRight(doc.Issuer, "/") != strings.TrimRight(o.Issuer, "/") {
			return check.Fail("sso.fail.issuer", "issuer", doc.Issuer)
		}
		for _, endpoint := range []string{doc.Authorization, doc.Token, doc.JWKS} {
			if !reURL.MatchString(endpoint) {
				return check.Fail("sso.fail.endpoints")
			}
		}
		return nil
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
		// Most providers do not allow this grant to a web application, but they check the
		// secret first. Only "invalid_client" means that the id or the secret is wrong.
		form := url.Values{"grant_type": {"client_credentials"}}
		basic := len(doc.AuthMethods) == 0 || slices.Contains(doc.AuthMethods, "client_secret_basic")
		if !basic {
			form.Set("client_id", o.ClientID)
			form.Set("client_secret", o.ClientSecret)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, doc.Token, strings.NewReader(form.Encode()))
		if err != nil {
			return check.Fail("sso.fail.endpoints")
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept", "application/json")
		if basic {
			req.SetBasicAuth(url.QueryEscape(o.ClientID), url.QueryEscape(o.ClientSecret))
		}
		var body struct {
			Error string `json:"error"`
		}
		status, reason := doJSON(client, req, &body)
		if reason != nil {
			return reason
		}
		if status == http.StatusUnauthorized && body.Error != "unauthorized_client" || body.Error == "invalid_client" {
			return check.Fail("sso.fail.client")
		}
		if status >= http.StatusInternalServerError {
			return check.Fail("sso.fail.discovery", "status", status)
		}
		return nil
	})
	return r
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
