package httpapi

import (
	"crypto/x509"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/sso"
	"github.com/mihashiradev/kazami/internal/sso/ssotest"
)

const ssoPath = "/orgs/acme/settings/sso"

func (h *hub) trust(cert *x509.Certificate) {
	h.deps.Net.RootCAs = x509.NewCertPool()
	h.deps.Net.RootCAs.AddCert(cert)
}

func withOIDC(h *hub, owner *client) *ssotest.OIDC {
	h.t.Helper()
	idp := ssotest.NewOIDC(h.t)
	h.trust(idp.Certificate())
	owner.ok("PATCH", ssoPath, m{"enabled": true, "issuer": idp.URL, "clientId": ssotest.ClientID, "secret": ssotest.ClientSecret})
	return idp
}

// visit goes to the provider and back and returns where the hub sends the browser then.
func visit(b *client, idp *ssotest.OIDC, query string) string {
	b.h.t.Helper()
	res := b.open(sso.OIDCStart + query)
	require.Equal(b.h.t, http.StatusSeeOther, res.code, res.text)
	to := res.header.Get("Location")
	if !strings.HasPrefix(to, idp.URL) {
		return to
	}
	res = b.open(sso.OIDCCallback + "?" + idp.Answer(to).Encode())
	require.Equal(b.h.t, http.StatusSeeOther, res.code, res.text)
	return res.header.Get("Location")
}

func TestSSOCreatesPeopleWithRolesOfGroups(t *testing.T) {
	h, owner := ready(t)
	b := h.client()
	require.Equal(t, "none", b.ok("GET", "/auth/sso", nil).at("ways"))
	require.Equal(t, "/login?sso=off", b.open(sso.OIDCStart).header.Get("Location"))
	idp := withOIDC(h, owner)
	require.Equal(t, sso.OIDCStart, b.ok("GET", "/auth/sso", nil).at("option", "url"))
	support := newRole(owner, "Support", m{"projects": "read"})
	owner.ok("PATCH", ssoPath, m{"domains": []string{"example.com"}, "mappings": []m{
		{"group": "support", "role": support}, {"group": "sre", "role": "editor"}, {"group": "/leads", "role": "admin"},
	}})

	idp.Person("1", "Anna@example.com", "Anna", "support", "/sre", "other")
	require.Equal(t, "/hosts?x=1", visit(b, idp, "?remember=1&next="+url.QueryEscape("/hosts?x=1")))
	me := b.signedIn()
	require.Equal(t, "anna@example.com", me["email"])
	require.Equal(t, "Anna", me["name"])
	require.Equal(t, "sso", me["auth"])
	require.Equal(t, "editor", me["org"].(m)["role"], "the widest of the roles")
	require.False(t, b.cookies[cookieSession].Expires.IsZero(), "remember")
	require.NotContains(t, b.cookies, cookieFlow)

	// The role follows the groups at every sign-in; the address may change, the subject may not.
	idp.Person("1", "anna.k@example.com", "Anna", "leads")
	require.Equal(t, "/", visit(b, idp, "?next=//evil.example.com"))
	require.Equal(t, "admin", b.signedIn()["org"].(m)["role"])
	require.Equal(t, "anna@example.com", b.signedIn()["email"])
	idp.Person("1", "anna@example.com", "Anna", "support")
	visit(b, idp, "")
	require.Equal(t, "Support", b.signedIn()["org"].(m)["roleName"])
	idp.Person("1", "anna@example.com", "Anna")
	visit(b, idp, "")
	require.Equal(t, "viewer", b.signedIn()["org"].(m)["role"], "no group matches")

	// Without mappings the role is up to the administrators.
	owner.ok("PATCH", ssoPath, m{"mappings": []m{}})
	owner.ok("PATCH", "/orgs/acme/users/"+userID(owner, "anna@example.com"), m{"role": "editor"})
	visit(b, idp, "")
	require.Equal(t, "editor", b.signedIn()["org"].(m)["role"])

	fails := func(code string) {
		t.Helper()
		require.Equal(t, "/login?sso="+code, visit(h.client(), idp, ""))
	}
	idp.Person("2", "bob@other.com", "Bob")
	fails("domain")
	idp.Person("2", "", "Bob")
	fails("email")
	idp.Person("2", "bob@example.com", "Bob")
	idp.Claims["email_verified"] = false
	fails("unverified")
	delete(idp.Claims, "email_verified")
	owner.ok("PATCH", ssoPath, m{"domains": []string{}})
	fails("unverified")
	owner.ok("PATCH", ssoPath, m{"domains": []string{"example.com"}, "jit": false})
	fails("noAccount")

	// An invitation is accepted by signing in, with its role and projects.
	owner.ok("POST", "/orgs/acme/projects", m{"name": "Shop", "tint": "blue"})
	owner.ok("POST", "/orgs/acme/invites", m{"emails": []string{"bob@example.com"}, "role": "viewer", "projects": []m{{"id": "shop", "role": "admin"}}})
	guest := h.client()
	info := guest.ok("GET", "/invites/"+strings.TrimPrefix(h.mail.Next().Link(), "https://hub.example.com/invite/"), nil)
	require.Equal(t, sso.OIDCStart+"?org=acme", info.at("sso", "url"))
	require.Equal(t, true, info.at("passwordAllowed"))
	require.Equal(t, "/", visit(guest, idp, "?org=acme"))
	require.Equal(t, "viewer", guest.signedIn()["org"].(m)["role"])
	require.Equal(t, "admin", guest.ok("GET", "/orgs/acme/projects/shop", nil).at("role"))

	owner.ok("PATCH", "/orgs/acme/users/"+userID(owner, "bob@example.com"), m{"status": "disabled"})
	fails("disabled")

	log := h.value("SELECT group_concat(action || ':' || params, ' ') FROM audit_log ORDER BY at")
	for _, want := range []string{"ssoChanged", "ssoSecret", "ssoUserCreated", `login:{"method":"sso"}`, `ssoFailed:{"reason":"noAccount"}`, `setRole:{"role":"admin"}`} {
		require.Contains(t, log, want)
	}
	require.NotContains(t, log, ssotest.ClientSecret)
	require.NotContains(t, h.log.String(), ssotest.ClientSecret)
}

func TestSSOFlowCannotBeReused(t *testing.T) {
	h, owner := ready(t)
	idp := withOIDC(h, owner)
	idp.Person("1", "anna@example.com", "Anna")
	start := func(b *client) url.Values { return idp.Answer(b.open(sso.OIDCStart).header.Get("Location")) }
	finish := func(b *client, q url.Values) string {
		return b.open(sso.OIDCCallback + "?" + q.Encode()).header.Get("Location")
	}
	const expired = "/login?sso=expired"

	b := h.client()
	q := start(b)
	require.Equal(t, expired, finish(h.client(), q), "another browser")
	flow := *b.cookies[cookieFlow]
	require.True(t, flow.HttpOnly && flow.Secure && flow.SameSite == http.SameSiteLaxMode)
	require.Equal(t, "/", finish(b, q))
	b.cookies[cookieFlow] = &flow
	require.Equal(t, expired, finish(b, q), "twice")

	q = start(b)
	q.Set("state", "other")
	require.Equal(t, expired, finish(b, q))
	q = start(b)
	b.cookies[cookieFlow].Value += "x"
	require.Equal(t, expired, finish(b, q))
	q = start(b)
	h.wait(11 * time.Minute)
	require.Equal(t, expired, finish(b, q))
	h.wait(-11 * time.Minute)

	q = start(b)
	owner.ok("PATCH", ssoPath, m{"enabled": false})
	require.Equal(t, "/login?sso=off", finish(b, q))
	require.NoError(t, h.deps.Auth.Clean(t.Context()))
}

func TestSSOLinksExistingAccounts(t *testing.T) {
	h, owner := ready(t)
	idp := withOIDC(h, owner)

	// The organization already controls the account of its own member.
	invite(h, owner, "ed@example.com", "editor")
	idp.Person("ed", "ed@example.com", "Ed")
	b := h.client()
	require.Equal(t, "/", visit(b, idp, ""))
	require.Equal(t, "editor", b.signedIn()["org"].(m)["role"], "the default role is for new people only")

	// An owner has more to lose, so the password is asked once.
	idp.Person("boss", ownerEmail, "Boss")
	b = h.client()
	b.ok("GET", "/auth/sso", nil)
	b.do("GET", "/auth/sso/link", nil).fails(404, "not_found")
	require.Equal(t, "/login?link=1&next=%2Fhosts", visit(b, idp, "?next=/hosts"))
	require.NotContains(t, b.cookies, cookieSession)
	link := b.ok("GET", "/auth/sso/link", nil)
	require.Equal(t, m{"email": ownerEmail, "orgName": "Acme"}, link.json())
	b.do("POST", "/auth/login", m{"email": ownerEmail, "password": "wrong password", "link": true}).fails(401, "wrong_credentials")

	// A usual sign-in does not connect anything by accident.
	usual := h.client()
	usual.cookies[cookieLink] = b.cookies[cookieLink]
	usual.login(ownerEmail, ownerPassword)
	require.Equal(t, "/login?link=1", visit(h.client(), idp, ""))

	b.ok("POST", "/auth/login", m{"email": ownerEmail, "password": ownerPassword, "link": true})
	require.NotContains(t, b.cookies, cookieLink)
	require.Equal(t, "owner", b.signedIn()["org"].(m)["role"])
	require.Equal(t, "/", visit(h.client(), idp, ""), "from now on without the password")

	// The second factor belongs to the proof, but later the provider is enough.
	idp.Person("two", "two@example.com", "Two")
	two := invite(h, owner, "two@example.com", "editor")
	secret := two.ok("POST", "/me/mfa/totp/start", nil).at("secret").(string)
	two.ok("POST", "/me/mfa/totp/confirm", m{"code": totp(t, h, secret)})
	owner.ok("PATCH", "/orgs/acme/users/"+userID(owner, "two@example.com"), m{"role": "admin"})
	owner.ok("POST", "/orgs", m{"name": "Beta"})
	link = owner.ok("POST", "/orgs/beta/invites", m{"emails": []string{"two@example.com"}, "role": "viewer"}) // no mail there
	two.ok("POST", "/invites/"+strings.TrimPrefix(items(link)[0]["url"].(string), "https://hub.example.com/invite/"), m{})
	b = h.client()
	require.Equal(t, "/login?link=1", visit(b, idp, ""), "a member of another organization")
	res := b.ok("POST", "/auth/login", m{"email": "two@example.com", "password": guestPassword, "link": true})
	h.wait(time.Minute)
	b.ok("POST", "/auth/mfa", m{"challenge": res.at("challenge"), "code": totp(t, h, secret), "link": true})
	require.Equal(t, "acme", b.signedIn()["org"].(m)["slug"])
	require.Equal(t, "/", visit(h.client(), idp, ""))

	// A person without a password who came from another organization.
	owner.ok("PATCH", "/orgs/beta/settings/sso", m{"enabled": true, "issuer": idp.URL, "clientId": ssotest.ClientID, "secret": ssotest.ClientSecret})
	idp.Person("new", "new@example.com", "New")
	require.Equal(t, "/", visit(h.client(), idp, "?org=acme"))
	require.Equal(t, "/login?sso=otherAccount", visit(h.client(), idp, "?org=beta"))
	require.Equal(t, "/login?sso=off", visit(h.client(), idp, ""), "which of the two?")
}

func TestSSOByDomain(t *testing.T) {
	h, owner := ready(t)
	idp := withOIDC(h, owner)
	owner.ok("PATCH", ssoPath, m{"domains": []string{"acme.com", "both.com"}})
	owner.ok("POST", "/orgs", m{"name": "Beta"})
	owner.ok("PATCH", "/orgs/beta/settings/sso", m{
		"enabled": true, "issuer": idp.URL, "clientId": ssotest.ClientID, "secret": ssotest.ClientSecret, "domains": []string{"beta.com", "both.com"},
	})
	b := h.client()
	info := b.ok("GET", "/auth/sso", nil)
	require.Equal(t, m{"ways": "many", "option": nil}, info.json())
	require.Equal(t, sso.OIDCStart+"?org=beta", b.ok("GET", "/auth/sso?org=beta", nil).at("option", "url"))
	lookup := func(email string) any {
		return b.ok("POST", "/auth/sso/find", m{"email": email}).at("url")
	}
	require.Equal(t, sso.OIDCStart+"?org=acme", lookup("x@ACME.com"))
	require.Equal(t, sso.OIDCStart+"?org=beta", lookup("x@beta.com"))
	require.Equal(t, sso.OIDCStart+"?org=acme", lookup("x@both.com"))
	idp.Person("1", "x@both.com", "X")
	require.Equal(t, "/", visit(h.client(), idp, "?org=beta"))
	require.Equal(t, sso.OIDCStart+"?org=beta", lookup("x@both.com"), "the organization of the person wins")
	b.do("POST", "/auth/sso/find", m{"email": "x@other.com"}).fails(404, "sso_not_found")
	b.do("POST", "/auth/sso/find", m{"email": "x"}).fails(422, "validation_failed")
	for range 60 {
		b.do("POST", "/auth/sso/find", m{"email": "x@other.com"})
	}
	b.do("POST", "/auth/sso/find", m{"email": "x@other.com"}).fails(429, "rate_limited")
	require.Equal(t, "/login?sso=tooMany", visit(b, idp, "?org=acme"))
}

func TestSSOEnforce(t *testing.T) {
	h, owner := ready(t)
	ed := invite(h, owner, "ed@example.com", "editor")
	idp := withOIDC(h, owner)
	owner.do("PATCH", ssoPath, m{"enforce": true}).fails(422, "validation_failed")
	owner.do("PATCH", "/orgs/acme/settings/security", m{"passwordLogin": false}).fails(422, "validation_failed")
	require.Equal(t, true, owner.ok("POST", ssoPath+"/test", nil).at("lastTest", "ok"))
	owner.ok("PATCH", ssoPath, m{"enforce": true, "domains": []string{"corp.com"}})
	ed.signedIn()

	// Another domain and no account at the provider yet: the password still works.
	h.client().login("ed@example.com", guestPassword)
	idp.Person("ed", "ed@example.com", "Ed")
	visit(h.client(), idp, "")
	h.client().do("POST", "/auth/login", m{"email": "ed@example.com", "password": guestPassword}).fails(403, "password_login_disabled")
	h.client().login(ownerEmail, ownerPassword)

	owner.ok("POST", "/orgs/acme/invites", m{"emails": []string{"new@corp.com"}, "role": "viewer"})
	token := strings.TrimPrefix(h.mail.Next().Link(), "https://hub.example.com/invite/")
	require.Equal(t, false, h.client().ok("GET", "/invites/"+token, nil).at("passwordAllowed"))
	h.client().do("POST", "/invites/"+token, m{"name": "New", "password": guestPassword}).fails(403, "password_login_disabled")

	// The last way in stays.
	owner.ok("PATCH", "/orgs/acme/settings/security", m{"passwordLogin": false})
	owner.do("PATCH", ssoPath, m{"enabled": false}).fails(422, "validation_failed")
	owner.do("PATCH", ssoPath, m{"issuer": ""}).fails(422, "validation_failed")

	owner.ok("PATCH", "/orgs/acme/settings/security", m{"ipAllowlist": []string{"203.0.113.0/24"}})
	b := h.client()
	b.ip = "198.51.100.1"
	require.Equal(t, "/login?sso=ip", visit(b, idp, ""))

	// Rules about the second factor are for passwords: with SSO it is asked by the provider.
	owner.ok("PATCH", "/orgs/acme/settings/security", m{"mfa": "all"})
	b = h.client()
	visit(b, idp, "")
	b.signedIn()
	b.ok("GET", "/orgs/acme/projects", nil)
	ed.do("GET", "/orgs/acme/projects", nil).fails(403, "mfa_setup_required")
}

func TestSSOSettings(t *testing.T) {
	h, owner := ready(t)
	idp := ssotest.NewOIDC(t)
	h.trust(idp.Certificate())
	owner.do("POST", ssoPath+"/test", nil).fails(409, "sso_incomplete")
	res := owner.ok("PATCH", ssoPath, m{"issuer": " " + idp.URL + " ", "clientId": ssotest.ClientID, "secret": ssotest.ClientSecret})
	require.Equal(t, idp.URL, res.at("oidc", "issuer"))
	require.Equal(t, "cret", res.at("oidc", "secret", "last4"))
	require.NotContains(t, res.text, ssotest.ClientSecret)
	require.Equal(t, "https://hub.example.com/auth/oidc/callback", res.at("hub", "redirectUrl"))
	require.Equal(t, "none", h.client().ok("GET", "/auth/sso", nil).at("ways"), "not turned on yet")

	// A test sign-in works before that and shows what the provider says.
	owner.ok("PATCH", ssoPath, m{"mappings": []m{{"group": "sre", "role": "editor"}}})
	idp.Person("1", "anna@example.com", "Anna", "sre")
	require.Equal(t, "/sso-test", visit(owner, idp, "?org=acme&test=1"))
	test := owner.ok("GET", ssoPath, nil).at("lastTest").(m)
	require.Equal(t, true, test["ok"])
	require.Equal(t, "anna@example.com", test["email"])
	require.Equal(t, []any{"sre"}, test["groups"])
	require.Equal(t, "editor", test["role"])
	require.Equal(t, "Olha", test["by"])
	require.Equal(t, ownerEmail, owner.signedIn()["email"], "the session is the same")
	require.Equal(t, "/login", visit(h.client(), idp, "?org=acme&test=1"))
	ed := invite(h, owner, "ed@example.com", "editor")
	require.Equal(t, "/sso-test", visit(ed, idp, "?org=acme&test=1"))
	require.Equal(t, "Olha", owner.ok("GET", ssoPath, nil).at("lastTest", "by"))

	// A change of the connection makes the result worthless, also when it comes during the test.
	address := owner.open(sso.OIDCStart + "?org=acme&test=1").header.Get("Location")
	require.Nil(t, owner.ok("PATCH", ssoPath, m{"scopes": []string{"openid", "email"}}).at("lastTest"))
	owner.open(sso.OIDCCallback + "?" + idp.Answer(address).Encode())
	require.Nil(t, owner.ok("GET", ssoPath, nil).at("lastTest"))
	owner.ok("PATCH", ssoPath, m{"secret": "wrong secret"})
	res = owner.ok("POST", ssoPath+"/test", nil, "Accept-Language", "en")
	require.Equal(t, false, res.at("lastTest", "ok"))
	require.Equal(t, "The provider didn’t accept the client ID or secret", res.at("lastTest", "error"))

	for field, v := range map[string]any{
		"protocol": "ldap", "provider": "x", "issuer": "http://a.example.com", "secret": "", "scopes": []string{"a b"}, "metadataUrl": "ftp://x",
		"fingerprint": "AB", "claimEmail": "", "defaultRole": "owner", "domains": []string{"x"},
		"mappings": []m{{"group": "a", "role": "viewer"}, {"group": "/a", "role": "editor"}},
	} {
		res := owner.do("PATCH", ssoPath, m{field: v}).fails(422, "validation_failed")
		require.Contains(t, res.at("error", "fields"), field)
	}
	for _, role := range []string{"owner", "nope"} {
		owner.do("PATCH", ssoPath, m{"mappings": []m{{"group": "a", "role": role}}}).fails(422, "validation_failed")
	}
	owner.do("PATCH", ssoPath, m{"jit": false}, "If-Match", "1").fails(412, "version_mismatch")

	// Whoever controls the provider controls everybody, so half of the rights is not enough.
	half := invite(h, owner, "half@example.com", newRole(owner, "Half", m{"org": "write"}))
	half.ok("GET", ssoPath, nil)
	half.do("PATCH", ssoPath, m{"jit": false}).fails(403, "forbidden")
	admin := invite(h, owner, "admin@example.com", "admin")
	admin.ok("PATCH", ssoPath, m{"jit": false})
}

func TestSAML(t *testing.T) {
	h, owner := ready(t)
	b := h.client()
	res := b.open(sso.SAMLMetadata)
	require.Equal(t, http.StatusOK, res.code)
	require.Contains(t, res.text, "https://hub.example.com/auth/saml/acs")
	idp := ssotest.NewSAML(t, []byte(res.text))
	h.trust(idp.Certificate())
	owner.ok("PATCH", ssoPath, m{
		"enabled": true, "protocol": "saml", "metadataUrl": idp.URL + "/metadata", "claimName": "cn", "claimGroups": "eduPersonAffiliation",
		"mappings": []m{{"group": "sre", "role": "editor"}},
	})
	require.Equal(t, true, owner.ok("POST", ssoPath+"/test", nil).at("lastTest", "ok"))
	require.Equal(t, m{"provider": "saml", "url": sso.SAMLStart}, b.ok("GET", "/auth/sso", nil).at("option"))

	idp.Person("id-1", "anna@example.com", "Anna", "sre")
	form := idp.Answer(b.open(sso.SAMLStart + "?next=/hosts").header.Get("Location"))
	flow := *b.cookies[cookieFlow]
	require.True(t, flow.Secure && flow.SameSite == http.SameSiteNoneMode)
	res = b.post(sso.SAMLACS, form)
	require.Equal(t, "/hosts", res.header.Get("Location"), res.text)
	require.Equal(t, "editor", b.signedIn()["org"].(m)["role"])

	b.cookies[cookieFlow] = &flow
	require.Equal(t, "/login?next=%2Fhosts&sso=expired", b.post(sso.SAMLACS, form).header.Get("Location"), "twice")
	require.Equal(t, "/login?sso=expired", h.client().post(sso.SAMLACS, form).header.Get("Location"), "nobody asked")
	b.open(sso.SAMLStart)
	require.Equal(t, "/login?sso=expired", b.open(sso.OIDCCallback+"?state="+form.Get("RelayState")).header.Get("Location"), "another protocol")

	// The same subject from another provider is another person.
	owner.ok("PATCH", ssoPath, m{"metadataUrl": idp.URL + "/metadata?new"})
	require.Equal(t, "0", h.value("SELECT count(*) FROM sso_identities"))
	require.Equal(t, http.StatusForbidden, b.post("/api/v1/auth/login", url.Values{}).code, "other forms from outside are still refused")

	h.deps.PublicURL.Scheme = "http"
	owner.do("PATCH", ssoPath, m{"protocol": "saml"}).fails(422, "validation_failed")
	require.Equal(t, "none", b.ok("GET", "/auth/sso", nil).at("ways"))
}
