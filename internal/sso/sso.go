// Package sso talks to identity providers: OpenID Connect and SAML 2.0. It checks their
// settings, sends people there and turns the answer into a profile. What the profile may do
// in Kazami is decided by the auth service.
package sso

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/check"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
)

// Protocols.
const (
	ProtocolOIDC = "oidc"
	ProtocolSAML = "saml"
)

// Paths of the hub that identity providers know.
const (
	OIDCStart    = "/auth/oidc/start"
	OIDCCallback = "/auth/oidc/callback"
	SAMLStart    = "/auth/saml/start"
	SAMLACS      = "/auth/saml/acs"
	SAMLMetadata = "/auth/saml/metadata" // also the entity ID of the hub
)

const (
	timeout    = 10 * time.Second
	maxBody    = 1 << 20
	maxDomains = 50
)

var (
	reURL    = regexp.MustCompile(`^https://[^\s/]+\S*$`)
	reDomain = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)
)

// Claims are the names of claims or attributes with personal data.
type Claims struct {
	Email, Name, Groups string
}

// Config is how one organization signs people in.
type Config struct {
	Protocol string
	OIDC     OIDC
	SAML     SAML
	Claims   Claims
}

// Ready reports whether everything needed for a sign-in is filled in.
func (c Config) Ready() bool {
	if c.Protocol == ProtocolSAML {
		return c.SAML.MetadataURL != ""
	}
	return c.OIDC.Issuer != "" && c.OIDC.ClientID != "" && c.OIDC.ClientSecret != ""
}

// Flow is what the hub remembers between sending a person to the provider and the answer.
type Flow struct {
	State     string `json:"s"`
	Nonce     string `json:"n,omitempty"`
	Verifier  string `json:"v,omitempty"`
	RequestID string `json:"r,omitempty"`
}

// Verified says how much the provider vouches for an address.
type Verified int

// Unknown means that the provider says nothing about it.
const (
	Unknown Verified = iota
	Yes
	No
)

// Profile is a person as the provider describes them.
type Profile struct {
	Issuer, Subject string
	Email, Name     string
	Verified        Verified
	Groups          []string
}

// Codes of failed sign-ins. The sign-in page has a text for each of them.
const (
	CodeProvider = "provider" // the provider is unreachable or its answer makes no sense
	CodeDenied   = "denied"   // the provider did not let the person in
	CodeExpired  = "expired"  // the sign-in took too long or was started in another browser
	CodeEmail    = "email"    // the profile has no address
)

// Error is a failed sign-in. The cause is for the log only.
type Error struct {
	Code  string
	Cause error
}

func (e *Error) Error() string { return fmt.Sprintf("%s: %v", e.Code, e.Cause) }

func (e *Error) Unwrap() error { return e.Cause }

func fail(code, format string, args ...any) error {
	return &Error{Code: code, Cause: fmt.Errorf(format, args...)}
}

func reason(m *apperr.Msg) error {
	return fail(CodeProvider, "%s %v", m.Key, m.Params)
}

// Check tries the settings without a person.
func (c Config) Check(ctx context.Context, n safenet.Net) check.Result {
	if c.Protocol == ProtocolSAML {
		return c.SAML.Check(ctx, n)
	}
	return c.OIDC.Check(ctx, n)
}

// Start begins a sign-in: it completes the flow and returns the address of the provider.
func (c Config) Start(ctx context.Context, n safenet.Net, hub *url.URL, f *Flow) (string, error) {
	n.Timeout = timeout
	if c.Protocol == ProtocolSAML {
		return c.SAML.start(ctx, n, hub, f)
	}
	return c.OIDC.start(ctx, n, hub, f)
}

// Finish reads the answer of the provider: the query of the OIDC callback or the form of the SAML one.
func (c Config) Finish(ctx context.Context, n safenet.Net, hub *url.URL, f Flow, answer url.Values) (Profile, error) {
	n.Timeout = timeout
	var p Profile
	var err error
	if c.Protocol == ProtocolSAML {
		p, err = c.SAML.finish(ctx, n, hub, f, answer, c.Claims)
	} else {
		p, err = c.OIDC.finish(ctx, n, hub, f, answer, c.Claims)
	}
	if err != nil {
		return p, err
	}
	p.Email = strings.ToLower(strings.TrimSpace(p.Email))
	p.Name = strings.Join(strings.Fields(p.Name), " ")
	if p.Subject == "" {
		return p, fail(CodeProvider, "the profile has no subject")
	}
	return p, nil
}

// SameGroup compares names of groups. Keycloak writes a group as a path: "/sre".
func SameGroup(a, b string) bool { return strings.TrimPrefix(a, "/") == strings.TrimPrefix(b, "/") }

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

func validURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Hostname() != "" && u.User == nil && u.Fragment == "" && reURL.MatchString(s)
}

var errNoAnswer = errors.New("the answer is empty")

func decodeBase64(s string) ([]byte, error) {
	if s == "" {
		return nil, errNoAnswer
	}
	return base64.StdEncoding.DecodeString(strings.NewReplacer("\r", "", "\n", "", " ", "").Replace(s))
}
