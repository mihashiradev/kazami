package sso

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/crewjam/saml"
	"github.com/crewjam/saml/samlsp"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/check"
	"github.com/mihashiradev/kazami/internal/platform/safenet"
)

var reFingerprint = regexp.MustCompile(`^[0-9A-F]{64}$`)

// Names under which providers send an address when nobody has set a plain one up.
var emailAttributes = []string{
	"email", "mail", "urn:oid:0.9.2342.19200300.100.1.3", "http://schemas.xmlsoap.org/ws/2005/05/identity/claims/emailaddress",
}

// SAML is an identity provider that speaks SAML 2.0.
type SAML struct {
	MetadataURL string
	// Fingerprint is the SHA-256 of the signing certificate, like "AB:CD:…". When it is empty,
	// any certificate from the metadata is trusted.
	Fingerprint string
}

// ValidMetadataURL checks the address of the provider metadata.
func ValidMetadataURL(s string) bool { return validURL(s) }

// Fingerprint normalizes a SHA-256 fingerprint to the form "AB:CD:…".
func Fingerprint(s string) (string, bool) {
	s = strings.ToUpper(strings.NewReplacer(":", "", " ", "", "-", "").Replace(s))
	if !reFingerprint.MatchString(s) {
		return "", false
	}
	var pairs []string
	for i := 0; i < len(s); i += 2 {
		pairs = append(pairs, s[i:i+2])
	}
	return strings.Join(pairs, ":"), true
}

// hubProvider is the hub as a service provider.
func hubProvider(hub *url.URL) *saml.ServiceProvider {
	return &saml.ServiceProvider{
		EntityID: hub.String() + SAMLMetadata, MetadataURL: *hub.JoinPath(SAMLMetadata), AcsURL: *hub.JoinPath(SAMLACS),
		// Any kind of identifier will do, but Keycloak wants to see that said.
		AuthnNameIDFormat: saml.UnspecifiedNameIDFormat, SendUnspecifiedNameIDFormat: true,
		AssertionConsumerServiceBindings: []string{saml.HTTPPostBinding},
		MetadataOmitValidUntil:           true,
	}
}

// Metadata describes the hub to SAML providers.
func Metadata(hub *url.URL) ([]byte, error) {
	raw, err := xml.MarshalIndent(hubProvider(hub).Metadata(), "", "  ")
	return append([]byte(xml.Header), raw...), err
}

// describe loads the metadata of the provider and leaves only trusted certificates in it.
func (s SAML) describe(ctx context.Context, client *http.Client) (*saml.EntityDescriptor, *apperr.Msg) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.MetadataURL, nil)
	if err != nil {
		return nil, check.Fail("sso.fail.metadata")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, check.Network(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, check.Network(err)
	}
	idp, err := samlsp.ParseMetadata(raw)
	if resp.StatusCode != http.StatusOK || err != nil || len(idp.IDPSSODescriptors) == 0 {
		return nil, check.Fail("sso.fail.metadata")
	}
	total, trusted := 0, 0
	for i := range idp.IDPSSODescriptors {
		d := &idp.IDPSSODescriptors[i]
		for k := range d.KeyDescriptors {
			if d.KeyDescriptors[k].Use == "encryption" {
				continue
			}
			data := &d.KeyDescriptors[k].KeyInfo.X509Data
			var keep []saml.X509Certificate
			for _, c := range data.X509Certificates {
				total++
				if s.Fingerprint == "" || fingerprintOf(c.Data) == s.Fingerprint {
					keep = append(keep, c)
				}
			}
			data.X509Certificates = keep
			trusted += len(keep)
		}
	}
	if total == 0 {
		return nil, check.Fail("sso.fail.certificate")
	}
	if trusted == 0 {
		return nil, check.Fail("sso.fail.fingerprint")
	}
	return idp, nil
}

func fingerprintOf(cert string) string {
	der, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(cert), ""))
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(der)
	fp, _ := Fingerprint(hex.EncodeToString(sum[:]))
	return fp
}

// Check loads the metadata and looks for the signing certificate.
func (s SAML) Check(ctx context.Context, n safenet.Net) check.Result {
	n.Timeout = timeout
	var r check.Result
	r.Do("metadata", func() *apperr.Msg {
		idp, msg := s.describe(ctx, n.Client())
		if msg == nil && redirectAddress(idp) == "" {
			return check.Fail("sso.fail.binding")
		}
		return msg
	})
	return r
}

func redirectAddress(idp *saml.EntityDescriptor) string {
	sp := saml.ServiceProvider{IDPMetadata: idp}
	address := sp.GetSSOBindingLocation(saml.HTTPRedirectBinding)
	if !reURL.MatchString(address) {
		return ""
	}
	return address
}

func (s SAML) start(ctx context.Context, n safenet.Net, hub *url.URL, f *Flow) (string, error) {
	idp, msg := s.describe(ctx, n.Client())
	if msg != nil {
		return "", reason(msg)
	}
	sp := hubProvider(hub)
	sp.IDPMetadata = idp
	address := redirectAddress(idp)
	if address == "" {
		return "", fail(CodeProvider, "no HTTP-Redirect binding")
	}
	req, err := sp.MakeAuthenticationRequest(address, saml.HTTPRedirectBinding, saml.HTTPPostBinding)
	if err != nil {
		return "", fail(CodeProvider, "make the request: %w", err)
	}
	f.RequestID = req.ID
	u, err := req.Redirect(f.State, sp)
	if err != nil {
		return "", fail(CodeProvider, "make the request: %w", err)
	}
	return u.String(), nil
}

func (s SAML) finish(ctx context.Context, n safenet.Net, hub *url.URL, f Flow, form url.Values, names Claims) (Profile, error) {
	raw, err := decodeBase64(form.Get("SAMLResponse"))
	if err != nil {
		return Profile{}, fail(CodeProvider, "read the answer: %w", err)
	}
	idp, msg := s.describe(ctx, n.Client())
	if msg != nil {
		return Profile{}, reason(msg)
	}
	sp := hubProvider(hub)
	sp.IDPMetadata = idp
	if f.RequestID == "" { // an answer nobody asked for would match an empty identifier
		return Profile{}, fail(CodeProvider, "the request is unknown")
	}
	a, err := sp.ParseXMLResponse(raw, []string{f.RequestID}, sp.AcsURL)
	if err != nil {
		var bad *saml.InvalidResponseError
		if errors.As(err, &bad) {
			err = bad.PrivateErr // the public text says nothing
		}
		var status saml.ErrBadStatus
		if errors.As(err, &status) {
			return Profile{}, fail(CodeDenied, "%w", err)
		}
		return Profile{}, fail(CodeProvider, "check the answer: %w", err)
	}
	p := Profile{Issuer: a.Issuer.Value, Verified: Yes} // the provider answers for its own directory
	attrs := map[string][]string{}
	for _, st := range a.AttributeStatements {
		for _, at := range st.Attributes {
			var values []string
			for _, v := range at.Values {
				values = append(values, strings.TrimSpace(v.Value))
			}
			for _, name := range []string{at.Name, at.FriendlyName} {
				if name != "" {
					attrs[name] = append(attrs[name], values...)
				}
			}
			if at.Name != "" && at.Name == at.FriendlyName {
				attrs[at.Name] = attrs[at.Name][:len(attrs[at.Name])-len(values)]
			}
		}
	}
	first := func(name string) string {
		if v := attrs[name]; name != "" && len(v) > 0 {
			return v[0]
		}
		return ""
	}
	p.Email, p.Name = first(names.Email), first(names.Name)
	if names.Groups != "" {
		p.Groups = attrs[names.Groups]
	}
	for _, name := range emailAttributes {
		if p.Email == "" {
			p.Email = first(name)
		}
	}
	if id := a.Subject.NameID; id != nil {
		p.Subject = strings.TrimSpace(id.Value)
		if p.Email == "" && id.Format == string(saml.EmailAddressNameIDFormat) {
			p.Email = p.Subject
		}
		if id.Format == string(saml.TransientNameIDFormat) {
			p.Subject = strings.ToLower(p.Email) // a new identifier every time says nothing about the person
		}
	}
	return p, nil
}
