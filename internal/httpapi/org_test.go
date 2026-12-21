package httpapi

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/crypto"
)

const guestPassword = "guest password 1"

// invite adds a person with a role and returns their browser.
func invite(h *hub, admin *client, email, role string) *client {
	h.t.Helper()
	res := admin.ok("POST", "/orgs/acme/invites", m{"emails": []string{email}, "role": role})
	require.Equal(h.t, true, res.at("items").([]any)[0].(m)["sent"], res.text)
	token := strings.TrimPrefix(h.mail.Next().Link(), "https://hub.example.com/invite/")
	b := h.client()
	b.ok("POST", "/invites/"+token, m{"name": "Guest", "password": guestPassword})
	b.signedIn()
	return b
}

func TestInvites(t *testing.T) {
	h, b := ready(t)
	res := b.ok("POST", "/orgs/acme/invites", m{"emails": []string{"Ann@example.com", "ann@example.com"}, "role": "editor", "lang": "en"})
	items := res.at("items").([]any)
	require.Len(t, items, 1)
	require.NotContains(t, res.text, "kz_inv_", "a mailed link is not shown")
	letter := h.mail.Next()
	require.Equal(t, "ann@example.com", letter.To)
	require.Equal(t, "Invitation to Acme", letter.Subject)
	require.Contains(t, letter.HTML, "Olha invites you")
	first := strings.TrimPrefix(letter.Link(), "https://hub.example.com/invite/")
	require.True(t, strings.HasPrefix(first, "kz_inv_"), first)

	// A new link replaces the old one.
	b.ok("POST", "/orgs/acme/invites/"+items[0].(m)["id"].(string)+"/resend", nil)
	token := strings.TrimPrefix(h.mail.Next().Link(), "https://hub.example.com/invite/")
	ann := h.client()
	ann.do("GET", "/invites/"+first, nil).fails(404, "link_expired")
	info := ann.ok("GET", "/invites/"+token, nil)
	require.Equal(t, "ann@example.com", info.at("email"))
	require.Equal(t, "Acme", info.at("orgName"))
	require.Equal(t, false, info.at("hasAccount"))
	require.Len(t, ann.do("POST", "/invites/"+token, m{"name": "", "password": "short"}).fails(422, "validation_failed").at("error", "fields"), 2)
	ann.ok("POST", "/invites/"+token, m{"name": "Ann", "password": guestPassword})
	require.Equal(t, "editor", ann.signedIn()["org"].(m)["role"])
	for _, u := range b.ok("GET", "/orgs/acme/users", nil).at("items").([]any) {
		require.NotNil(t, u.(m)["lastSeenAt"], "accepting an invitation is a visit")
	}
	h.client().do("POST", "/invites/"+token, m{"name": "Eve", "password": guestPassword}).fails(404, "link_expired")

	b.do("POST", "/orgs/acme/invites", m{"emails": []string{"ann@example.com"}, "role": "viewer"}).fails(422, "validation_failed")
	b.do("POST", "/orgs/acme/invites", m{"emails": []string{"nope"}, "role": "viewer"}).fails(422, "validation_failed")
	b.do("POST", "/orgs/acme/invites", m{"emails": []string{"x@example.com"}, "role": "king"}).fails(422, "validation_failed")
	require.True(t, h.mail.Empty())

	// Links live for a week.
	b.ok("POST", "/orgs/acme/invites", m{"emails": []string{"late@example.com"}, "role": "viewer"})
	late := strings.TrimPrefix(h.mail.Next().Link(), "https://hub.example.com/invite/")
	h.wait(7*24*time.Hour + time.Minute)
	h.client().do("GET", "/invites/"+late, nil).fails(404, "link_expired")
}

func TestInviteWithoutMail(t *testing.T) {
	h := newHub(t)
	mail := h.mail
	h.mail = nil // the wizard is finished without mail
	b := h.client()
	b.ok("POST", "/setup/verify", m{"code": h.setupCode()})
	b.ok("POST", "/setup/apply", setupInput(h))
	b.signedIn()
	item := b.ok("POST", "/orgs/acme/invites", m{"emails": []string{"ann@example.com"}, "role": "viewer"}).at("items").([]any)[0].(m)
	require.Equal(t, false, item["sent"])
	require.Contains(t, item["url"], "https://hub.example.com/invite/kz_inv_")
	require.True(t, mail.Empty())

	b.ok("DELETE", "/orgs/acme/invites/"+item["id"].(string), nil)
	h.client().do("GET", strings.TrimPrefix(item["url"].(string), "https://hub.example.com/invite"), nil)
	token := strings.TrimPrefix(item["url"].(string), "https://hub.example.com/invite/")
	h.client().do("GET", "/invites/"+token, nil).fails(404, "link_expired")

	require.Equal(t, false, b.ok("GET", "/instance", nil).at("passwordReset"))
	h.client().do("POST", "/auth/password/forgot", m{"email": ownerEmail}).fails(409, "mail_disabled")
}

func TestInviteReportsMailProblems(t *testing.T) {
	h, b := ready(t)
	h.mail.Reject = "gone@example.com"
	items := b.ok("POST", "/orgs/acme/invites", m{"emails": []string{"gone@example.com", "fine@example.com"}, "role": "viewer"},
		"Accept-Language", "ru").at("items").([]any)
	require.Equal(t, "Сервер не принял адрес получателя", items[0].(m)["error"])
	require.Contains(t, items[0].(m)["url"], "/invite/kz_inv_")
	require.Equal(t, true, items[1].(m)["sent"])
}

func TestRoles(t *testing.T) {
	h, owner := ready(t)
	viewer := invite(h, owner, "viewer@example.com", "viewer")
	admin := invite(h, owner, "admin@example.com", "admin")

	res := viewer.do("POST", "/orgs/acme/invites", m{"emails": []string{"x@example.com"}, "role": "viewer"}).fails(403, "forbidden")
	require.Equal(t, "users:write", res.at("error", "requiredPermission"))
	viewer.do("PATCH", "/orgs/acme/settings/security", m{"passwordMin": 8}).fails(403, "forbidden")
	viewer.do("GET", "/orgs/other/audit", nil).fails(404, "not_found")

	admin.do("POST", "/orgs/acme/invites", m{"emails": []string{"x@example.com"}, "role": "owner"}).fails(403, "forbidden")
	admin.ok("POST", "/orgs/acme/invites", m{"emails": []string{"x@example.com"}, "role": "admin"})
	owner.ok("POST", "/orgs/acme/invites", m{"emails": []string{"y@example.com"}, "role": "owner"})
	h.client().do("GET", "/orgs/acme/audit", nil).fails(401, "unauthorized")
}

func TestSecuritySettings(t *testing.T) {
	h, b := ready(t)
	path := "/orgs/acme/settings/security"
	got := b.ok("GET", path, nil).json()
	require.Equal(t, "off", got["mfa"])
	require.EqualValues(t, 12, got["passwordMin"])

	res := b.ok("PATCH", path, m{"passwordMin": 20, "ipAllowlist": []string{"203.0.113.0/24", "2001:db8::1"}}, "If-Match", `"1"`)
	require.Equal(t, []any{"203.0.113.0/24", "2001:db8::1/128"}, res.at("ipAllowlist"))
	b.do("PATCH", path, m{"passwordMin": 21}, "If-Match", `"1"`).fails(412, "version_mismatch")

	b.do("PATCH", path, m{"ipAllowlist": []string{"198.51.100.0/24"}}).fails(422, "validation_failed") // locks the caller out
	b.do("PATCH", path, m{"ipAllowlist": []string{"nonsense"}}).fails(422, "validation_failed")
	b.do("PATCH", path, m{"passwordLogin": false}).fails(422, "validation_failed") // there is no tested SSO
	b.do("PATCH", path, m{"passwordMin": 7, "sessionHours": 9, "mfa": "maybe"}).fails(422, "validation_failed")

	away := h.client()
	away.ip = "198.51.100.7"
	away.do("POST", "/auth/login", m{"email": ownerEmail, "password": ownerPassword}).fails(403, "ip_not_allowed")
	b.do("GET", path, nil, "X-Forwarded-For", "198.51.100.7") // not a trusted proxy, the header is ignored
	require.Equal(t, 200, b.do("GET", path, nil, "X-Forwarded-For", "198.51.100.7").code)
	b.ip = "10.1.2.3" // the proxy
	require.Equal(t, 200, b.do("GET", path, nil, "X-Forwarded-For", "6.6.6.6, 203.0.113.9").code)
	b.do("GET", path, nil, "X-Forwarded-For", "203.0.113.9, 6.6.6.6").fails(403, "ip_not_allowed")
}

func TestAPITokens(t *testing.T) {
	h, b := ready(t)
	path := "/orgs/acme/api-tokens"
	create := func(name, scope string, days int) (id, value string) {
		res := b.ok("POST", path, m{"name": name, "scope": scope, "days": days})
		return res.at("id").(string), res.at("token").(string)
	}
	readID, read := create("reader", "read", 0)
	_, admin := create("admin", "admin", 30)
	list := b.ok("GET", path, nil)
	require.Len(t, list.at("items"), 2)
	require.NotContains(t, list.text, read)
	b.do("POST", path, m{"name": "", "scope": "all", "days": 5}).fails(422, "validation_failed")

	script := h.client()
	script.bearer = read
	script.ok("GET", "/orgs/acme/settings/security", nil)
	script.do("PATCH", "/orgs/acme/settings/security", m{"passwordMin": 8}).fails(403, "forbidden")
	script.do("GET", "/me", nil).fails(403, "session_required")
	script.do("GET", path, nil).fails(403, "session_required")

	script.bearer = admin
	script.ok("PATCH", "/orgs/acme/settings/security", m{"passwordMin": 8}) // no CSRF header for tokens
	log := b.ok("GET", "/orgs/acme/audit?action=securityChanged", nil).at("items").([]any)
	require.Len(t, log, 1)
	require.Equal(t, "token", log[0].(m)["actorKind"])
	require.Equal(t, "admin", log[0].(m)["actorName"])
	require.Equal(t, m{"from": 12.0, "to": 8.0}, log[0].(m)["diff"].(m)["passwordMin"])

	h.wait(31 * 24 * time.Hour)
	script.do("GET", "/orgs/acme/audit", nil).fails(401, "unauthorized")
	script.bearer = read
	script.ok("GET", "/orgs/acme/audit", nil)
	b.login(ownerEmail, ownerPassword)
	b.ok("DELETE", path+"/"+readID, nil)
	script.do("GET", "/orgs/acme/audit", nil).fails(401, "unauthorized")
	script.bearer = "kz_ses_whatever"
	script.do("GET", "/orgs/acme/audit", nil).fails(401, "unauthorized")
}

func TestAuditPages(t *testing.T) {
	_, b := ready(t)
	for range 5 {
		b.ok("POST", "/orgs/acme/api-tokens", m{"name": "x", "scope": "read", "days": 0})
	}
	var seen []string
	cursor := ""
	for pages := 0; ; pages++ {
		require.Less(t, pages, 10)
		res := b.ok("GET", "/orgs/acme/audit?limit=2&cursor="+cursor, nil)
		for _, r := range res.at("items").([]any) {
			seen = append(seen, r.(m)["id"].(string))
		}
		if cursor = res.at("nextCursor").(string); cursor == "" {
			break
		}
	}
	require.Len(t, seen, 6)
	require.IsDecreasing(t, seen)
	b.do("GET", "/orgs/acme/audit?limit=many", nil).fails(422, "validation_failed")
}

// After a change of the master key people sign in again, but tokens and links keep working.
func TestTokensSurviveKeyRotation(t *testing.T) {
	h, b := ready(t)
	token := b.ok("POST", "/orgs/acme/api-tokens", m{"name": "ci", "scope": "read", "days": 30}).at("token").(string)
	b.ok("POST", "/orgs/acme/invites", m{"emails": []string{"ann@example.com"}, "role": "viewer"})
	link := strings.TrimPrefix(h.mail.Next().Link(), "https://hub.example.com/invite/")

	next, err := crypto.Derive(bytes.Repeat([]byte{8}, 32))
	require.NoError(t, err)
	_, err = h.deps.Store.RotateKey(t.Context(), h.deps.Keys, next)
	require.NoError(t, err)
	require.NoError(t, h.deps.Store.BindKey(t.Context(), next))
	h.deps.Keys = next // what the next start of the hub does

	b.do("GET", "/me", nil).fails(401, "unauthorized")
	b.login(ownerEmail, ownerPassword)
	script := h.client()
	script.bearer = token
	script.ok("GET", "/orgs/acme/audit", nil)
	require.Equal(t, "ann@example.com", h.client().ok("GET", "/invites/"+link, nil).at("email"))
}

// A person with an account joins another organization after signing in to that account.
func TestInviteOfExistingPerson(t *testing.T) {
	h, b := ready(t)
	invite(h, b, "ann@example.com", "viewer")
	ann := h.client().login("ann@example.com", guestPassword)
	_, err := sqlExec(h, `DELETE FROM org_members WHERE role_id = 'viewer'`)
	require.NoError(t, err)
	require.Nil(t, ann.signedIn()["org"], "without organizations only the profile is left")
	ann.do("GET", "/orgs/acme/audit", nil).fails(404, "not_found")
	ann = h.client().login("ann@example.com", guestPassword)

	b.ok("POST", "/orgs/acme/invites", m{"emails": []string{"ann@example.com"}, "role": "editor"})
	token := strings.TrimPrefix(h.mail.Next().Link(), "https://hub.example.com/invite/")
	require.Equal(t, true, h.client().ok("GET", "/invites/"+token, nil).at("hasAccount"))
	h.client().do("POST", "/invites/"+token, m{"name": "Eve", "password": guestPassword}).fails(409, "login_required")
	b.do("POST", "/invites/"+token, m{"name": "", "password": ""}).fails(409, "login_required")
	ann.ok("POST", "/invites/"+token, m{"name": "", "password": ""})
	require.Equal(t, "editor", ann.signedIn()["org"].(m)["role"])
}

func TestHousekeeping(t *testing.T) {
	h, b := ready(t)
	h.client().ok("POST", "/auth/password/forgot", m{"email": ownerEmail})
	h.mail.Next()
	h.wait(364 * 24 * time.Hour)
	require.NoError(t, h.deps.Auth.Clean(t.Context()))
	require.Equal(t, "0", h.value("SELECT count(*) FROM sessions"))
	require.Equal(t, "0", h.value("SELECT count(*) FROM password_resets"))
	require.Equal(t, "1", h.value("SELECT count(*) FROM audit_log"))
	h.wait(2 * 24 * time.Hour)
	require.NoError(t, h.deps.Auth.Clean(t.Context()))
	require.Equal(t, "0", h.value("SELECT count(*) FROM audit_log"))
	b.do("GET", "/me", nil).fails(401, "unauthorized")
}
