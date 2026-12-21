package httpapi

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/crypto"
)

func TestLoginAndLogout(t *testing.T) {
	h, _ := ready(t)
	b := h.client()

	wrong := b.do("POST", "/auth/login", m{"email": ownerEmail, "password": "wrong"}).fails(401, "wrong_credentials")
	unknown := b.do("POST", "/auth/login", m{"email": "nobody@example.com", "password": "wrong"}).fails(401, "wrong_credentials")
	require.Equal(t, wrong.text, unknown.text, "the answer must not tell whether the account exists")

	res := b.ok("POST", "/auth/login", m{"email": " Owner@Example.com ", "password": ownerPassword})
	require.Len(t, res.cookies, 1)
	cookie := res.cookies[0]
	require.True(t, cookie.HttpOnly && cookie.Secure)
	require.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
	require.Zero(t, cookie.MaxAge, "without remember the cookie dies with the browser")
	b.signedIn()

	remembered := h.client().ok("POST", "/auth/login", m{"email": ownerEmail, "password": ownerPassword, "remember": true})
	require.Greater(t, remembered.cookies[0].MaxAge, int((6 * 24 * time.Hour).Seconds()))

	stolen := b.cookies[cookieSession]
	b.ok("POST", "/auth/logout", nil)
	require.Empty(t, b.cookies)
	b.cookies[cookieSession] = stolen
	b.do("GET", "/me", nil).fails(401, "unauthorized")
}

func TestLoginRateLimit(t *testing.T) {
	h, _ := ready(t)
	b := h.client()
	last := 0
	for i := range 30 {
		res := b.do("POST", "/auth/login", m{"email": ownerEmail, "password": "wrong"})
		if last = res.code; last == 429 {
			require.GreaterOrEqual(t, i, 5)
			require.NotEmpty(t, res.header.Get("Retry-After"))
			break
		}
	}
	require.Equal(t, 429, last)
	b.do("POST", "/auth/login", m{"email": ownerEmail, "password": ownerPassword}).fails(429, "rate_limited")
	h.wait(time.Hour)
	b.login(ownerEmail, ownerPassword)
}

func TestSessionExpires(t *testing.T) {
	h, _ := ready(t)
	b := h.client().login(ownerEmail, ownerPassword)
	for range 4 { // an active session lives on
		h.wait(50 * time.Minute)
		b.ok("GET", "/me", nil)
	}
	h.wait(61 * time.Minute)
	b.do("GET", "/me", nil).fails(401, "unauthorized")

	b.login(ownerEmail, ownerPassword)
	for range 14 {
		h.wait(50 * time.Minute)
		b.do("GET", "/me", nil)
	}
	h.wait(50 * time.Minute)
	b.do("GET", "/me", nil).fails(401, "unauthorized") // 12 hours are over whatever the activity
}

func TestCSRF(t *testing.T) {
	_, b := ready(t)
	b.ok("PATCH", "/me", m{"title": "SRE"})
	token := b.csrf
	b.csrf = ""
	b.do("PATCH", "/me", m{"title": "x"}).fails(403, "csrf")
	b.csrf = "forged"
	b.do("PATCH", "/me", m{"title": "x"}).fails(403, "csrf")
	b.csrf = token
	b.do("PATCH", "/me", m{"title": "x"}, "Sec-Fetch-Site", "cross-site").fails(403, "cross_origin")
	b.do("POST", "/auth/login", m{"email": ownerEmail, "password": ownerPassword}, "Origin", "https://evil.example").fails(403, "cross_origin")
	require.Equal(t, "SRE", b.signedIn()["title"])
}

func TestBadBodies(t *testing.T) {
	_, b := ready(t)
	b.do("PATCH", "/me", m{"nmae": "typo"}).fails(400, "bad_request")
	b.do("PATCH", "/me", m{"name": 5}).fails(422, "validation_failed")
	b.do("PATCH", "/me", m{"name": "x"}, "Content-Type", "text/plain").fails(415, "bad_content_type")
	b.do("PATCH", "/me/prefs/big", m{"value": strings.Repeat("x", 2<<20)}).fails(413, "too_large")
}

func totp(t *testing.T, h *hub, secret string) string {
	t.Helper()
	code, err := crypto.TOTPCode(secret, h.now())
	require.NoError(t, err)
	require.Len(t, code, 6)
	return code
}

func TestSecondFactor(t *testing.T) {
	h, b := ready(t)
	b.do("POST", "/me/mfa/totp/confirm", m{"code": "000000"}).fails(409, "mfa_not_started")

	start := b.ok("POST", "/me/mfa/totp/start", nil)
	secret := start.at("secret").(string)
	uri, err := url.Parse(start.at("uri").(string))
	require.NoError(t, err)
	require.Equal(t, strings.ReplaceAll(secret, " ", ""), uri.Query().Get("secret"))
	secret = uri.Query().Get("secret")

	b.do("POST", "/me/mfa/totp/confirm", m{"code": "abcdef"}).fails(422, "validation_failed")
	codes := b.ok("POST", "/me/mfa/totp/confirm", m{"code": totp(t, h, secret)}).at("recoveryCodes").([]any)
	require.Len(t, codes, 10)
	require.EqualValues(t, 10, b.signedIn()["mfa"].(m)["recoveryLeft"])

	// The password alone is not enough any more.
	h.wait(time.Minute)
	c := h.client()
	challenge := func() any {
		res := c.ok("POST", "/auth/login", m{"email": ownerEmail, "password": ownerPassword})
		require.Equal(t, true, res.at("mfaRequired"))
		require.Empty(t, res.cookies)
		return res.at("challenge")
	}
	ch := challenge()
	c.do("GET", "/me", nil).fails(401, "unauthorized")
	c.do("POST", "/auth/mfa", m{"challenge": "forged", "code": totp(t, h, secret)}).fails(409, "challenge_expired")
	c.do("POST", "/auth/mfa", m{"challenge": ch, "code": "000000"}).fails(422, "validation_failed")
	code := totp(t, h, secret)
	c.ok("POST", "/auth/mfa", m{"challenge": ch, "code": code})
	c.signedIn()

	// A code works once, a recovery code too.
	c.do("POST", "/auth/mfa", m{"challenge": challenge(), "code": code}).fails(422, "validation_failed")
	recovery := strings.ToUpper(codes[3].(string))
	c.ok("POST", "/auth/mfa", m{"challenge": challenge(), "code": recovery})
	require.EqualValues(t, 9, c.signedIn()["mfa"].(m)["recoveryLeft"])
	c.do("POST", "/auth/mfa", m{"challenge": challenge(), "code": recovery}).fails(422, "validation_failed")

	// Five wrong codes burn the challenge.
	h.wait(time.Hour)
	c = h.client()
	ch = challenge()
	for range 5 {
		c.do("POST", "/auth/mfa", m{"challenge": ch, "code": "000000"})
	}
	require.GreaterOrEqual(t, c.do("POST", "/auth/mfa", m{"challenge": ch, "code": totp(t, h, secret)}).code, 400)

	h.wait(time.Hour)
	c.ok("POST", "/auth/mfa", m{"challenge": challenge(), "code": totp(t, h, secret)})
	c.signedIn()
	c.do("POST", "/me/mfa/recovery-codes", m{"password": "wrong"}).fails(422, "validation_failed")
	fresh := c.ok("POST", "/me/mfa/recovery-codes", m{"password": ownerPassword}).at("recoveryCodes").([]any)
	require.NotContains(t, fresh, codes[0])
	c.do("DELETE", "/me/mfa", m{"password": "wrong"}).fails(422, "validation_failed")
	c.ok("DELETE", "/me/mfa", m{"password": ownerPassword})
	h.client().login(ownerEmail, ownerPassword)
}

func TestSecondFactorPolicy(t *testing.T) {
	h, b := ready(t)
	b.ok("PATCH", "/orgs/acme/settings/security", m{"mfa": "admins"})
	b.do("GET", "/me/sessions", nil).fails(403, "mfa_setup_required")
	b.do("GET", "/orgs/acme/audit", nil).fails(403, "mfa_setup_required")
	require.Equal(t, true, b.signedIn()["mfa"].(m)["required"])

	uri, err := url.Parse(b.ok("POST", "/me/mfa/totp/start", nil).at("uri").(string))
	require.NoError(t, err)
	b.ok("POST", "/me/mfa/totp/confirm", m{"code": totp(t, h, uri.Query().Get("secret"))})
	b.ok("GET", "/me/sessions", nil)
	b.do("DELETE", "/me/mfa", m{"password": ownerPassword}).fails(409, "mfa_required")
}

func TestPasswordReset(t *testing.T) {
	h, b := ready(t)
	guest := h.client()
	guest.ok("POST", "/auth/password/forgot", m{"email": "nobody@example.com"})
	h.jobs.Wait()
	require.True(t, h.mail.Empty())

	guest.ok("POST", "/auth/password/forgot", m{"email": ownerEmail})
	letter := h.mail.Next()
	require.Equal(t, ownerEmail, letter.To)
	require.Equal(t, "Новий пароль для Kazami", letter.Subject, "the language of the person")
	token, ok := strings.CutPrefix(letter.Link(), "https://hub.example.com/reset-password/")
	require.True(t, ok, letter.Link())

	require.Equal(t, ownerEmail, guest.ok("GET", "/auth/password/reset/"+token, nil).at("email"))
	guest.do("POST", "/auth/password/reset", m{"token": token, "password": "short"}).fails(422, "validation_failed")
	guest.ok("POST", "/auth/password/reset", m{"token": token, "password": "a brand new password"})
	b.do("GET", "/me", nil).fails(401, "unauthorized")
	guest.do("POST", "/auth/password/reset", m{"token": token, "password": "one more password"}).fails(404, "link_expired")
	guest.do("POST", "/auth/login", m{"email": ownerEmail, "password": ownerPassword}).fails(401, "wrong_credentials")
	guest.login(ownerEmail, "a brand new password")

	guest.ok("POST", "/auth/password/forgot", m{"email": ownerEmail})
	token, _ = strings.CutPrefix(h.mail.Next().Link(), "https://hub.example.com/reset-password/")
	h.wait(61 * time.Minute)
	guest.do("GET", "/auth/password/reset/"+token, nil).fails(404, "link_expired")
}
