package org

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/sso"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
)

const (
	maxScopes   = 20
	maxMappings = 100
	maxSecret   = 1000
)

var reScope = regexp.MustCompile(`^[\x21\x23-\x5B\x5D-\x7E]{1,100}$`) // RFC 6749

// SSO is how people of an organization sign in through an identity provider.
type SSO struct {
	Version     int64          `json:"version"`
	Enabled     bool           `json:"enabled"`
	Protocol    string         `json:"protocol" enum:"oidc,saml"`
	Provider    string         `json:"provider" enum:"keycloak,okta,entra,google,authentik,other"`
	OIDC        SSOOIDC        `json:"oidc"`
	SAML        SSOSAML        `json:"saml"`
	Claims      SSOClaims      `json:"claims"`
	JIT         bool           `json:"jit" description:"Create people at their first sign-in"`
	DefaultRole string         `json:"defaultRole"`
	Domains     []string       `json:"domains" description:"Whom to create and to offer SSO; empty means any domain"`
	Enforce     bool           `json:"enforce" description:"Only owners may use a password"`
	Mappings    []GroupMapping `json:"mappings"`
	Hub         SSOHub         `json:"hub"`
	LastTest    *SSOTest       `json:"lastTest" description:"Null after a change of the connection"`
}

// SSOOIDC is the connection to an OpenID Connect provider.
type SSOOIDC struct {
	Issuer   string         `json:"issuer"`
	ClientID string         `json:"clientId"`
	Secret   core.SecretSet `json:"secret"`
	Scopes   []string       `json:"scopes"`
}

// SSOSAML is the connection to a SAML provider.
type SSOSAML struct {
	MetadataURL string `json:"metadataUrl"`
	Fingerprint string `json:"fingerprint" description:"SHA-256 of the signing certificate; empty trusts the metadata"`
}

// SSOClaims are the names of token claims or SAML attributes.
type SSOClaims struct {
	Email  string `json:"email"`
	Name   string `json:"name"`
	Groups string `json:"groups" description:"Empty when the provider has no groups"`
}

// GroupMapping gives a role to a group of the provider.
type GroupMapping struct {
	Group string `json:"group" minLength:"1" maxLength:"200"`
	Role  string `json:"role"`
}

// SSOHub is what the provider has to know about the hub.
type SSOHub struct {
	RedirectURL   string `json:"redirectUrl"`
	ACSURL        string `json:"acsUrl"`
	EntityID      string `json:"entityId" description:"Also the address of the metadata"`
	SAMLAvailable bool   `json:"samlAvailable" description:"SAML needs a public address with HTTPS"`
}

// SSOTest is the last check of the connection.
type SSOTest struct {
	OK     bool      `json:"ok"`
	At     time.Time `json:"at"`
	By     string    `json:"by"`
	Error  string    `json:"error,omitempty"`
	Email  string    `json:"email,omitempty" description:"From here on only after a test sign-in"`
	Groups []string  `json:"groups,omitempty"`
	Role   string    `json:"role,omitempty"`

	Problem *apperr.Msg `json:"-"`
}

func (s *Service) ssoOf(ctx context.Context, q *db.Queries, row db.SsoSetting) (SSO, error) {
	hub := s.PublicURL.String()
	out := SSO{
		Version: row.Version, Enabled: row.Enabled, Protocol: row.Protocol, Provider: row.Provider,
		OIDC:   SSOOIDC{Issuer: row.Issuer, ClientID: row.ClientID, Secret: core.SecretSet{Last4: row.SecretLast4, SetAt: core.MillisPtr(row.SecretSetAt)}},
		SAML:   SSOSAML{MetadataURL: row.SamlMetadataUrl, Fingerprint: row.SamlFingerprint},
		Claims: SSOClaims{Email: row.ClaimEmail, Name: row.ClaimName, Groups: row.ClaimGroups},
		JIT:    row.Jit, DefaultRole: row.DefaultRole, Enforce: row.Enforce, Mappings: []GroupMapping{},
		Hub: SSOHub{
			RedirectURL: hub + sso.OIDCCallback, ACSURL: hub + sso.SAMLACS, EntityID: hub + sso.SAMLMetadata, SAMLAvailable: s.SAMLAvailable(),
		},
	}
	list, err := q.ListGroupMappings(ctx, row.OrgID)
	if err != nil {
		return out, err
	}
	for _, m := range list {
		out.Mappings = append(out.Mappings, GroupMapping{Group: m.GroupName, Role: m.RoleID})
	}
	last, err := core.LastSSOTest(row)
	if last != nil {
		out.LastTest = &SSOTest{
			OK: last.OK, At: core.Millis(last.At), By: last.By, Email: last.Email, Groups: last.Groups, Role: last.Role, Problem: last.Error,
		}
	}
	return out, errors.Join(err, json.Unmarshal([]byte(row.Scopes), &out.OIDC.Scopes), json.Unmarshal([]byte(row.Domains), &out.Domains))
}

// SSO reads the settings.
func (s *Service) SSO(ctx context.Context, m *core.Membership) (SSO, error) {
	row, err := s.Store.Read().GetSSOSettings(ctx, m.Org.ID)
	if err != nil {
		return SSO{}, err
	}
	return s.ssoOf(ctx, s.Store.Read(), row)
}

// SSOPatch holds the settings to change; nil keeps the old value.
type SSOPatch struct {
	Enabled     *bool           `json:"enabled,omitempty"`
	Protocol    *string         `json:"protocol,omitempty" enum:"oidc,saml"`
	Provider    *string         `json:"provider,omitempty" enum:"keycloak,okta,entra,google,authentik,other"`
	Issuer      *string         `json:"issuer,omitempty"`
	ClientID    *string         `json:"clientId,omitempty"`
	Secret      *string         `json:"secret,omitempty" description:"Never returned"`
	Scopes      *[]string       `json:"scopes,omitempty"`
	MetadataURL *string         `json:"metadataUrl,omitempty"`
	Fingerprint *string         `json:"fingerprint,omitempty"`
	ClaimEmail  *string         `json:"claimEmail,omitempty"`
	ClaimName   *string         `json:"claimName,omitempty"`
	ClaimGroups *string         `json:"claimGroups,omitempty"`
	JIT         *bool           `json:"jit,omitempty"`
	DefaultRole *string         `json:"defaultRole,omitempty"`
	Domains     *[]string       `json:"domains,omitempty"`
	Enforce     *bool           `json:"enforce,omitempty"`
	Mappings    *[]GroupMapping `json:"mappings,omitempty"`
}

// check normalizes the values that do not depend on the database. An empty connection is fine:
// the form is saved while it is being filled in.
func (in *SSOPatch) check(samlAvailable bool) error {
	f := apperr.Fields{}
	for _, v := range []*string{in.Issuer, in.ClientID, in.Secret, in.MetadataURL, in.Fingerprint, in.ClaimEmail, in.ClaimName, in.ClaimGroups} {
		if v != nil {
			*v = strings.TrimSpace(*v)
		}
	}
	if in.Protocol != nil {
		if !slices.Contains([]string{sso.ProtocolOIDC, sso.ProtocolSAML}, *in.Protocol) {
			f.Add("protocol", "err.value")
		} else if *in.Protocol == sso.ProtocolSAML && !samlAvailable {
			f.Add("protocol", "settings.sso.samlHttps")
		}
	}
	if in.Provider != nil && !slices.Contains(sso.Providers, *in.Provider) {
		f.Add("provider", "err.value")
	}
	if in.Issuer != nil && *in.Issuer != "" && !sso.ValidIssuer(*in.Issuer) {
		f.Add("issuer", "settings.sso.errIssuer")
	}
	if in.ClientID != nil && !valid.Text(*in.ClientID, 0, 255) {
		f.Add("clientId", "err.long", "n", 255)
	}
	if in.Secret != nil && !valid.Text(*in.Secret, 1, maxSecret) {
		f.Add("secret", "settings.sso.errSecret")
	}
	if in.Scopes != nil && (len(*in.Scopes) > maxScopes || slices.ContainsFunc(*in.Scopes, func(x string) bool { return !reScope.MatchString(x) })) {
		f.Add("scopes", "err.value")
	}
	if in.MetadataURL != nil && *in.MetadataURL != "" && !sso.ValidMetadataURL(*in.MetadataURL) {
		f.Add("metadataUrl", "settings.sso.errMetadata")
	}
	if in.Fingerprint != nil && *in.Fingerprint != "" {
		fp, ok := sso.Fingerprint(*in.Fingerprint)
		if !ok {
			f.Add("fingerprint", "settings.sso.errFingerprint")
		}
		in.Fingerprint = &fp
	}
	for field, v := range map[string]*string{"claimEmail": in.ClaimEmail, "claimName": in.ClaimName, "claimGroups": in.ClaimGroups} {
		if v != nil && (!valid.Text(*v, 0, 200) || *v == "" && field != "claimGroups") {
			f.Add(field, "err.value")
		}
	}
	if in.Domains != nil {
		domains, ok := sso.Domains(*in.Domains)
		if !ok {
			f.Add("domains", "err.domains")
		}
		in.Domains = &domains
	}
	if in.Mappings != nil {
		in.checkMappings(f)
	}
	return f.Err()
}

func (in *SSOPatch) checkMappings(f apperr.Fields) {
	if len(*in.Mappings) > maxMappings {
		f.Add("mappings", "err.tooMany", "n", maxMappings)
	}
	list := make([]GroupMapping, 0, len(*in.Mappings))
	for _, m := range *in.Mappings {
		m.Group = strings.TrimSpace(m.Group)
		if !valid.Text(m.Group, 1, 200) {
			f.Add("mappings", "settings.sso.errGroup")
		} else if slices.ContainsFunc(list, func(x GroupMapping) bool { return sso.SameGroup(x.Group, m.Group) }) {
			f.Add("mappings", "settings.sso.errGroupTwice", "group", m.Group)
		}
		list = append(list, m)
	}
	in.Mappings = &list
}

// ssoRole checks a role that the provider will give to people.
func (s *Service) ssoRole(ctx context.Context, q *db.Queries, m *core.Membership, field, role string) error {
	if role == authz.Owner {
		return apperr.Field(field, "settings.sso.noOwner")
	}
	_, err := s.giveable(ctx, q, m, role)
	var bad *apperr.Error
	if errors.As(err, &bad) && bad.Fields != nil {
		return apperr.Field(field, "err.value")
	}
	return err
}

// SetSSO changes the settings. Whoever controls the provider can sign in as any member, so this
// takes all the rights of an administrator.
func (s *Service) SetSSO(ctx context.Context, who *core.Identity, m *core.Membership, version int64, in SSOPatch) (SSO, error) {
	if !m.Perms.Covers(authz.SystemRole(authz.Admin)) {
		return SSO{}, apperr.Forbidden("admin")
	}
	if err := in.check(s.SAMLAvailable()); err != nil {
		return SSO{}, err
	}
	var out SSO
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		row, err := q.GetSSOSettings(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		if version != 0 && version != row.Version {
			return apperr.Stale()
		}
		if in.DefaultRole != nil && *in.DefaultRole != row.DefaultRole {
			if err := s.ssoRole(ctx, q, m, "defaultRole", *in.DefaultRole); err != nil {
				return err
			}
		}
		before := row
		diff, err := in.apply(&row)
		if err != nil {
			return err
		}
		if in.Mappings != nil {
			if err := s.setMappings(ctx, q, m, *in.Mappings, diff); err != nil {
				return err
			}
		}
		if in.Secret != nil {
			row.Secret, row.SecretLast4 = s.Keys.Seal(crypto.AAD("sso_settings", "secret", row.OrgID), *in.Secret), crypto.Last4(*in.Secret)
			row.SecretSetAt = core.Ptr(s.Now().UnixMilli())
		}
		// The secret goes to the address of the issuer, so somebody who does not know it must not be
		// able to have it sent to a server of their own.
		if before.Issuer != row.Issuer && !before.Secret.IsZero() && in.Secret == nil {
			if row.Enabled {
				return apperr.Field("secret", "settings.sso.secretAgain")
			}
			row.Secret, row.SecretLast4, row.SecretSetAt = crypto.Secret{}, "", nil
		}
		if len(diff) == 0 && in.Secret == nil {
			out, err = s.ssoOf(ctx, q, row)
			return err
		}
		connection := in.Secret != nil
		for _, name := range []string{"protocol", "issuer", "clientId", "scopes", "metadataUrl", "fingerprint", "claimEmail", "claimName", "claimGroups"} {
			_, changed := diff[name]
			connection = connection || changed
		}
		if connection {
			row.LastTest = nil
		}
		if err := s.keepWayIn(ctx, q, before, row); err != nil {
			return err
		}
		// The subject of a SAML profile means something only together with the provider that
		// signed it, and this may be another one now.
		if before.SamlMetadataUrl != row.SamlMetadataUrl || before.SamlFingerprint != row.SamlFingerprint {
			if err := q.DeleteIdentities(ctx, db.DeleteIdentitiesParams{OrgID: row.OrgID, Protocol: sso.ProtocolSAML}); err != nil {
				return err
			}
		}
		if _, err := q.UpdateSSOSettings(ctx, db.UpdateSSOSettingsParams{
			Enabled: row.Enabled, Protocol: row.Protocol, Provider: row.Provider, Issuer: row.Issuer, ClientID: row.ClientID,
			Secret: row.Secret, SecretLast4: row.SecretLast4, SecretSetAt: row.SecretSetAt, Scopes: row.Scopes,
			ClaimEmail: row.ClaimEmail, ClaimName: row.ClaimName, ClaimGroups: row.ClaimGroups,
			SamlMetadataUrl: row.SamlMetadataUrl, SamlFingerprint: row.SamlFingerprint, Jit: row.Jit, DefaultRole: row.DefaultRole,
			Enforce: row.Enforce, Domains: row.Domains, LastTest: row.LastTest, UpdatedAt: s.Now().UnixMilli(),
			OrgID: row.OrgID, Version: row.Version,
		}); err != nil {
			return err
		}
		row.Version++
		if out, err = s.ssoOf(ctx, q, row); err != nil {
			return err
		}
		if in.Secret != nil {
			if err := audit.Record(ctx, q, s.Now(), audit.Entry{OrgID: m.Org.ID, Actor: who.Actor(), Action: audit.SSOSecret}); err != nil {
				return err
			}
		}
		if len(diff) == 0 {
			return nil
		}
		return audit.Record(ctx, q, s.Now(), audit.Entry{OrgID: m.Org.ID, Actor: who.Actor(), Action: audit.SSOChanged, Diff: diff})
	})
	return out, err
}

// apply puts the new values into the row and tells what has changed.
func (in *SSOPatch) apply(row *db.SsoSetting) (map[string]audit.Change, error) {
	diff := map[string]audit.Change{}
	change(diff, "enabled", &row.Enabled, in.Enabled)
	change(diff, "protocol", &row.Protocol, in.Protocol)
	change(diff, "provider", &row.Provider, in.Provider)
	change(diff, "issuer", &row.Issuer, in.Issuer)
	change(diff, "clientId", &row.ClientID, in.ClientID)
	change(diff, "metadataUrl", &row.SamlMetadataUrl, in.MetadataURL)
	change(diff, "fingerprint", &row.SamlFingerprint, in.Fingerprint)
	change(diff, "claimEmail", &row.ClaimEmail, in.ClaimEmail)
	change(diff, "claimName", &row.ClaimName, in.ClaimName)
	change(diff, "claimGroups", &row.ClaimGroups, in.ClaimGroups)
	change(diff, "jit", &row.Jit, in.JIT)
	change(diff, "defaultRole", &row.DefaultRole, in.DefaultRole)
	change(diff, "enforce", &row.Enforce, in.Enforce)
	lists := func(name string, stored *string, next *[]string) error {
		if next == nil {
			return nil
		}
		var old []string
		if err := json.Unmarshal([]byte(*stored), &old); err != nil {
			return err
		}
		if slices.Equal(old, *next) {
			return nil
		}
		raw, err := json.Marshal(append([]string{}, *next...))
		diff[name] = audit.Change{From: old, To: *next}
		*stored = string(raw)
		return err
	}
	return diff, errors.Join(lists("scopes", &row.Scopes, in.Scopes), lists("domains", &row.Domains, in.Domains))
}

func (s *Service) setMappings(ctx context.Context, q *db.Queries, m *core.Membership, next []GroupMapping, diff map[string]audit.Change) error {
	rows, err := q.ListGroupMappings(ctx, m.Org.ID)
	if err != nil {
		return err
	}
	old := []GroupMapping{}
	for _, r := range rows {
		old = append(old, GroupMapping{Group: r.GroupName, Role: r.RoleID})
	}
	if slices.Equal(old, next) {
		return nil
	}
	diff["mappings"] = audit.Change{From: old, To: next}
	if err := q.DeleteGroupMappings(ctx, m.Org.ID); err != nil {
		return err
	}
	for i, g := range next {
		if !slices.Contains(old, g) {
			if err := s.ssoRole(ctx, q, m, "mappings", g.Role); err != nil {
				return err
			}
		}
		if err := q.AddGroupMapping(ctx, db.AddGroupMappingParams{OrgID: m.Org.ID, GroupName: g.Group, RoleID: g.Role, Position: int64(i)}); err != nil {
			return err
		}
	}
	return nil
}

// keepWayIn refuses changes after which people could not sign in.
func (s *Service) keepWayIn(ctx context.Context, q *db.Queries, before, after db.SsoSetting) error {
	if after.Enabled && after.Enforce && (!before.Enabled || !before.Enforce) {
		if last, err := core.LastSSOTest(after); err != nil {
			return err
		} else if last == nil || !last.OK {
			return apperr.Field("enforce", "settings.sso.needsTest")
		}
	}
	if s.SSOReady(before) && !s.SSOReady(after) {
		sec, err := q.GetSecuritySettings(ctx, after.OrgID)
		if err != nil {
			return err
		}
		if !sec.PasswordLogin {
			return apperr.Field("enabled", "settings.sso.onlyWay")
		}
	}
	return nil
}

// TestSSO checks the connection without a person and remembers the result.
func (s *Service) TestSSO(ctx context.Context, who *core.Identity, m *core.Membership) (SSO, error) {
	row, err := s.Store.Read().GetSSOSettings(ctx, m.Org.ID)
	if err != nil {
		return SSO{}, err
	}
	if !s.SSOComplete(row) {
		return SSO{}, conflict("sso_incomplete", "settings.sso.incomplete")
	}
	conf, err := s.SSOConfig(row)
	if err != nil {
		return SSO{}, err
	}
	r := conf.Check(ctx, s.Net)
	test := core.SSOTest{OK: r.OK(), At: s.Now().UnixMilli(), By: who.Actor().Name, Error: r.Err}
	raw, err := test.Store()
	if err != nil {
		return SSO{}, err
	}
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		now, err := q.GetSSOSettings(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		if now.Version != row.Version { // the result is about the old settings
			return apperr.Stale()
		}
		row.LastTest = raw
		if err := q.SetSSOTest(ctx, db.SetSSOTestParams{LastTest: raw, OrgID: m.Org.ID}); err != nil {
			return err
		}
		return audit.Record(ctx, q, s.Now(), audit.Entry{
			OrgID: m.Org.ID, Actor: who.Actor(), Action: audit.SSOTested, Params: map[string]any{"ok": test.OK},
		})
	})
	if err != nil {
		return SSO{}, err
	}
	return s.ssoOf(ctx, s.Store.Read(), row)
}
