package core

import (
	"encoding/json"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/sso"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

// SSOConfig decrypts the settings of an identity provider.
func (c *Core) SSOConfig(row db.SsoSetting) (sso.Config, error) {
	conf := sso.Config{
		Protocol: row.Protocol,
		OIDC:     sso.OIDC{Provider: row.Provider, Issuer: row.Issuer, ClientID: row.ClientID},
		SAML:     sso.SAML{MetadataURL: row.SamlMetadataUrl, Fingerprint: row.SamlFingerprint},
		Claims:   sso.Claims{Email: row.ClaimEmail, Name: row.ClaimName, Groups: row.ClaimGroups},
	}
	if err := json.Unmarshal([]byte(row.Scopes), &conf.OIDC.Scopes); err != nil {
		return conf, err
	}
	if row.Secret.IsZero() {
		return conf, nil
	}
	var err error
	conf.OIDC.ClientSecret, err = c.Keys.Open(crypto.AAD("sso_settings", "secret", row.OrgID), row.Secret)
	return conf, err
}

// SAMLAvailable reports whether SAML can work: its answer comes from another site, and
// browsers send the cookie of the sign-in along only over HTTPS.
func (c *Core) SAMLAvailable() bool { return c.PublicURL.Scheme == "https" }

// SSOReady reports whether people can sign in with these settings.
func (c *Core) SSOReady(row db.SsoSetting) bool { return row.Enabled && c.SSOComplete(row) }

// SSOComplete reports whether everything needed is filled in, so the settings can be tested.
func (c *Core) SSOComplete(row db.SsoSetting) bool {
	if row.Protocol == sso.ProtocolSAML {
		return row.SamlMetadataUrl != "" && c.SAMLAvailable()
	}
	return row.Issuer != "" && row.ClientID != "" && !row.Secret.IsZero()
}

// SSOTest is the result of the last check of an identity provider. A test sign-in also
// tells what the provider says about the person.
type SSOTest struct {
	OK     bool        `json:"ok"`
	At     int64       `json:"at"`
	By     string      `json:"by"`
	Error  *apperr.Msg `json:"error,omitempty"`
	Email  string      `json:"email,omitempty"`
	Groups []string    `json:"groups,omitempty"`
	Role   string      `json:"role,omitempty"`
}

// LastSSOTest reads the stored result, nil if there was no check since the last change.
func LastSSOTest(row db.SsoSetting) (*SSOTest, error) {
	if row.LastTest == nil {
		return nil, nil
	}
	t := &SSOTest{}
	return t, json.Unmarshal([]byte(*row.LastTest), t)
}

// Store makes the text for the database.
func (t *SSOTest) Store() (*string, error) {
	raw, err := json.Marshal(t)
	s := string(raw)
	return &s, err
}
