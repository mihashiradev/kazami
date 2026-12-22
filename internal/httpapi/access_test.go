package httpapi

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/authz"
)

func items(r result) []m {
	r.t.Helper()
	var out []m
	for _, x := range r.at("items").([]any) {
		out = append(out, x.(m))
	}
	return out
}

// find returns the item with the given value of a field.
func find(t *testing.T, list []m, key string, value any) m {
	t.Helper()
	n := slices.IndexFunc(list, func(x m) bool { return x[key] == value })
	require.GreaterOrEqual(t, n, 0, "%s=%v in %v", key, value, list)
	return list[n]
}

func userID(b *client, email string) string {
	b.h.t.Helper()
	return find(b.h.t, items(b.ok("GET", "/orgs/acme/users", nil)), "email", email)["id"].(string)
}

// newRole creates a role that may do only what is listed.
func newRole(b *client, name string, perms m) string {
	b.h.t.Helper()
	all := m{}
	for _, a := range authz.Areas {
		all[string(a)] = "none"
	}
	for k, v := range perms {
		all[k] = v
	}
	id := b.ok("POST", "/orgs/acme/roles", m{"name": name, "from": "viewer"}).at("id").(string)
	b.ok("PATCH", "/orgs/acme/roles/"+id, m{"permissions": all})
	return id
}

// Every route of an organization is tried by every role, by a token of every scope and by
// every role of a project, and the answer is compared with the expected matrix.
func TestPermissionMatrix(t *testing.T) {
	h, owner := ready(t)
	owner.ok("POST", "/orgs/acme/projects", m{"name": "Shop", "tint": "blue"})
	nobody := newRole(owner, "Nobody", nil)

	type caller struct {
		name  string
		b     *client
		perms authz.Perms // in the organization
		here  authz.Perms // in the project, together with the above
		token bool
	}
	callers := []caller{{name: "owner", b: owner, perms: authz.SystemRole(authz.Owner)}}
	for _, role := range []string{authz.Admin, authz.Editor, authz.Viewer} {
		callers = append(callers, caller{name: role, b: invite(h, owner, role+"@example.com", role), perms: authz.SystemRole(role)})
	}
	callers = append(callers, caller{name: "nobody", b: invite(h, owner, "nobody@example.com", nobody), perms: authz.Perms{}})
	for i := range callers {
		callers[i].here = callers[i].perms
	}
	for _, role := range []string{authz.Owner, authz.Admin, authz.Editor, authz.Viewer} {
		email := "project-" + role + "@example.com"
		b := invite(h, owner, email, nobody)
		owner.ok("POST", "/orgs/acme/projects/shop/members", m{"email": email, "role": role})
		callers = append(callers, caller{name: "project " + role, b: b, perms: authz.Perms{}, here: authz.ProjectRole(role)})
	}
	for _, scope := range []string{authz.ScopeRead, authz.ScopeWrite, authz.ScopeAdmin} {
		b := h.client()
		b.bearer = owner.ok("POST", "/orgs/acme/api-tokens", m{"name": scope, "scope": scope, "days": 30}).at("token").(string)
		p := authz.SystemRole(authz.Owner).WithScope(scope)
		callers = append(callers, caller{name: "token " + scope, b: b, perms: p, here: p, token: true})
	}

	tried := 0
	for _, rt := range (&api{h.deps}).routes() {
		if rt.access != inOrg && rt.access != inOrgPerson && rt.access != inProject || rt.area == "" {
			continue
		}
		path := strings.NewReplacer("{org}", "acme", "{id}", "shop", "{userId}", "unknown").Replace(rt.path)
		for _, c := range callers {
			var body any
			if rt.method != http.MethodGet {
				body = m{} // not enough to change anything
			}
			res := c.b.do(rt.method, path, body)
			what := c.name + " " + rt.method + " " + rt.path + ": " + res.text
			perms := c.perms
			if rt.access == inProject {
				perms = c.here
			}
			tried++
			switch {
			case c.token && rt.access == inOrgPerson:
				require.Equal(t, http.StatusForbidden, res.code, what)
			case rt.access == inProject && !perms.Allow(authz.Projects, authz.Read):
				require.Equal(t, http.StatusNotFound, res.code, what)
			case !perms.Allow(rt.area, rt.level):
				require.Equal(t, http.StatusForbidden, res.code, what)
				require.Equal(t, string(rt.area)+":"+rt.level.String(), res.at("error", "requiredPermission"), what)
			default:
				require.NotEqual(t, http.StatusUnauthorized, res.code, what)
				require.Less(t, res.code, 500, what)
				if res.code == http.StatusForbidden { // rules beyond the matrix: owners only
					require.NotEqual(t, string(rt.area)+":"+rt.level.String(), res.at("error", "requiredPermission"), what)
				}
			}
		}
	}
	require.Greater(t, tried, 200)
}

func TestOrganizations(t *testing.T) {
	h, owner := ready(t)
	editor := invite(h, owner, "editor@example.com", "editor")
	admin := invite(h, owner, "admin@example.com", "admin")

	// Only people who manage an organization create others.
	editor.do("POST", "/orgs", m{"name": "Mine"}).fails(403, "forbidden")
	mine := admin.ok("POST", "/orgs", m{"name": "Моя  команда"}).json()
	require.Equal(t, "moya-komanda", mine["slug"])
	require.Equal(t, "Моя команда", mine["name"])
	require.Equal(t, "owner", mine["role"])
	require.Equal(t, "Europe/Kyiv", mine["timezone"])
	require.Equal(t, "acme", admin.signedIn()["org"].(m)["slug"], "creating does not switch")

	owner.do("POST", "/orgs", m{"name": "ACME"}).fails(422, "validation_failed")
	owner.do("POST", "/orgs", m{"name": "Other", "slug": "acme"}).fails(422, "validation_failed")
	owner.do("POST", "/orgs", m{"name": "x", "slug": "A B", "tint": "red", "copyFrom": "moya-komanda"}).fails(422, "validation_failed")
	require.Equal(t, "acme-2", owner.ok("POST", "/orgs", m{"name": "acme!"}).at("slug"), "a free short name is found")

	// A copy takes roles, mappings and rules but no secrets.
	role := newRole(owner, "On call", m{"incidents": "write"})
	owner.ok("PATCH", "/orgs/acme/settings/security", m{"passwordMin": 14, "mfa": "off"})
	_, err := sqlExec(h, `UPDATE sso_settings SET enabled = 1, default_role = '`+role+`', domains = '["example.com"]';
		INSERT INTO sso_group_mappings (org_id, group_name, role_id, position) SELECT id, 'sre', '`+role+`', 0 FROM orgs WHERE slug = 'acme'`)
	require.NoError(t, err)
	dst := owner.ok("POST", "/orgs", m{"name": "Copy", "tint": "orange", "copyFrom": "acme", "switch": true}).json()
	require.Equal(t, "copy", owner.signedIn()["org"].(m)["slug"])
	copied := find(t, items(owner.ok("GET", "/orgs/copy/roles", nil)), "name", "On call")
	require.NotEqual(t, role, copied["id"])
	require.Equal(t, "write", copied["permissions"].(m)["incidents"])
	require.EqualValues(t, 14, owner.ok("GET", "/orgs/copy/settings/security", nil).at("passwordMin"))
	where := ` WHERE org_id = '` + dst["id"].(string) + `'`
	require.Equal(t, "0", h.value("SELECT enabled FROM sso_settings"+where))
	require.Equal(t, copied["id"], h.value("SELECT default_role FROM sso_settings"+where))
	require.Equal(t, copied["id"], h.value("SELECT role_id FROM sso_group_mappings"+where))

	// Settings.
	got := owner.ok("GET", "/orgs/copy", nil)
	require.Equal(t, ownerEmail, got.at("contactEmail"))
	res := owner.ok("PATCH", "/orgs/copy", m{"name": "Copy 2", "timezone": "UTC", "weekStart": 0, "timeFormat": "12", "contactEmail": ""}, "If-Match", "1")
	require.Equal(t, "Copy 2", res.at("name"))
	require.EqualValues(t, 0, res.at("weekStart"))
	require.EqualValues(t, 2, res.at("version"))
	owner.do("PATCH", "/orgs/copy", m{"tint": "ink"}, "If-Match", "1").fails(412, "version_mismatch")
	require.Len(t, owner.do("PATCH", "/orgs/copy", m{"name": "acme", "timezone": "Mars", "weekStart": 5, "timeFormat": "13", "contactEmail": "x"}).
		fails(422, "validation_failed").at("error", "fields"), 5)

	// Switching and leaving.
	list := items(owner.ok("GET", "/orgs", nil))
	require.Len(t, list, 3)
	require.EqualValues(t, 3, find(t, list, "slug", "acme")["members"])
	owner.ok("POST", "/orgs/acme/switch", nil)
	require.Equal(t, "acme", owner.signedIn()["org"].(m)["slug"])
	owner.do("POST", "/orgs/acme/leave", nil).fails(409, "owner")
	editor.do("POST", "/orgs/acme/leave", nil).fails(409, "only_org")
	admin.ok("POST", "/orgs/acme/leave", nil)
	require.Equal(t, "moya-komanda", admin.signedIn()["org"].(m)["slug"])
	admin.do("GET", "/orgs/acme", nil).fails(404, "not_found")

	// Deleting.
	admin.do("DELETE", "/orgs/moya-komanda", m{"name": "Моя команда"}).fails(409, "only_org")
	owner.do("DELETE", "/orgs/copy", m{"name": "copy 2"}).fails(422, "validation_failed")
	owner.ok("DELETE", "/orgs/copy", m{"name": "Copy 2"})
	owner.do("GET", "/orgs/copy", nil).fails(404, "not_found")
	h.jobs.Wait()
	require.Equal(t, "3", h.value("SELECT count(*) FROM orgs"))
	require.Equal(t, "0", h.value("SELECT count(*) FROM roles"+where))
	require.Contains(t, h.log.String(), "organization is deleted")

	// A deletion interrupted by a restart is finished at the next start.
	_, err = sqlExec(h, `UPDATE orgs SET state = 'deleting' WHERE slug = 'acme-2'`)
	require.NoError(t, err)
	require.NoError(t, h.deps.Org.Purge(t.Context()))
	require.Equal(t, "2", h.value("SELECT count(*) FROM orgs"))
}

func TestUsers(t *testing.T) {
	h, owner := ready(t)
	admin := invite(h, owner, "admin@example.com", "admin")
	ann := invite(h, owner, "ann@example.com", "viewer")
	owner.ok("POST", "/orgs/acme/invites", m{"emails": []string{"new@example.com"}, "role": "editor"})
	h.mail.Next()

	list := items(admin.ok("GET", "/orgs/acme/users", nil))
	require.Len(t, list, 4)
	require.Equal(t, "invited", find(t, list, "email", "new@example.com")["status"])
	require.Equal(t, "Olha", find(t, list, "email", "new@example.com")["invitedBy"])
	require.Equal(t, "Olha", find(t, list, "email", "ann@example.com")["invitedBy"])
	at := func(email string) string { return "/orgs/acme/users/" + userID(owner, email) }
	ownerAt, adminAt, annAt := at(ownerEmail), at("admin@example.com"), at("ann@example.com")

	// Nobody gives more than they have, and only an owner touches owners.
	admin.do("PATCH", annAt, m{"role": "owner"}).fails(403, "forbidden")
	admin.do("PATCH", ownerAt, m{"role": "viewer"}).fails(403, "forbidden")
	admin.do("DELETE", ownerAt, nil).fails(403, "forbidden")
	admin.do("POST", ownerAt+"/reset-mfa", nil).fails(403, "forbidden")
	hr := invite(h, owner, "hr@example.com", newRole(owner, "HR", m{"users": "write"}))
	hr.do("PATCH", annAt, m{"role": "editor"}).fails(403, "forbidden")
	hr.do("PATCH", annAt, m{"status": "disabled"}).fails(403, "forbidden")
	hr.do("POST", "/orgs/acme/invites", m{"emails": []string{"friend@example.com"}, "role": "admin"}).fails(403, "forbidden")

	require.Equal(t, "editor", admin.ok("PATCH", annAt, m{"role": "editor"}).at("role"))
	require.Equal(t, "editor", ann.signedIn()["org"].(m)["role"], "the new role works at once")
	admin.do("PATCH", annAt, m{"role": "king"}).fails(422, "validation_failed")
	admin.do("PATCH", annAt, m{"status": "gone"}).fails(422, "validation_failed")
	admin.do("PATCH", "/orgs/acme/users/nobody", m{"role": "viewer"}).fails(404, "not_found")

	// The last owner stays.
	owner.do("PATCH", ownerAt, m{"role": "admin"}).fails(409, "last_owner")
	owner.do("DELETE", ownerAt, nil).fails(409, "self")
	owner.do("PATCH", ownerAt, m{"status": "disabled"}).fails(409, "self")
	owner.ok("PATCH", adminAt, m{"role": "owner"})
	owner.ok("PATCH", ownerAt, m{"role": "admin"})
	admin.do("PATCH", adminAt, m{"role": "viewer"}).fails(409, "last_owner")
	admin.ok("PATCH", ownerAt, m{"role": "owner"})

	// Turning access off ends the sessions and refuses the sign-in.
	token := h.client()
	token.bearer = admin.ok("POST", "/orgs/acme/api-tokens", m{"name": "ci", "scope": "read", "days": 30}).at("token").(string)
	require.Equal(t, "disabled", owner.ok("PATCH", annAt, m{"status": "disabled"}).at("status"))
	ann.do("GET", "/me", nil).fails(401, "unauthorized")
	h.client().do("POST", "/auth/login", m{"email": "ann@example.com", "password": guestPassword}).fails(403, "account_disabled")
	owner.ok("PATCH", annAt, m{"status": "active"})
	ann = h.client().login("ann@example.com", guestPassword)

	// Removing.
	token.ok("GET", "/orgs/acme/users", nil)
	owner.ok("DELETE", adminAt, nil)
	token.do("GET", "/orgs/acme/users", nil).fails(401, "unauthorized")
	admin.do("GET", "/me", nil).fails(401, "unauthorized")
	require.Len(t, items(owner.ok("GET", "/orgs/acme/users", nil)), 4)

	// The second factor.
	owner.do("POST", annAt+"/reset-mfa", nil).fails(409, "mfa_off")
	_, err := sqlExec(h, `UPDATE users SET mfa_enabled = 1 WHERE email = 'ann@example.com'`)
	require.NoError(t, err)
	owner.ok("POST", annAt+"/reset-mfa", nil)
	ann.do("GET", "/me", nil).fails(401, "unauthorized")
	h.client().login("ann@example.com", guestPassword)
	// The account of someone who is also in a foreign organization is not touched.
	_, err = sqlExec(h, `UPDATE users SET mfa_enabled = 1 WHERE email = 'ann@example.com';
		INSERT INTO orgs (id, slug, name, tint, timezone, created_at, updated_at) VALUES ('F', 'foreign', 'Foreign', 'blue', 'UTC', 1, 1);
		INSERT INTO org_members (org_id, user_id, role_id, joined_at) SELECT 'F', id, 'viewer', 1 FROM users WHERE email = 'ann@example.com'`)
	require.NoError(t, err)
	owner.do("POST", annAt+"/reset-mfa", nil).fails(409, "other_orgs")
}

func TestCustomRoles(t *testing.T) {
	h, owner := ready(t)
	role := owner.ok("POST", "/orgs/acme/roles", m{"name": "  On  call ", "description": "Nights", "from": "editor"})
	require.Equal(t, "On call", role.at("name"))
	require.Equal(t, "write", role.at("permissions", "hosts"))
	at := "/orgs/acme/roles/" + role.at("id").(string)
	owner.do("POST", "/orgs/acme/roles", m{"name": "ON CALL", "from": "editor"}).fails(422, "validation_failed")
	owner.do("POST", "/orgs/acme/roles", m{"name": "", "description": strings.Repeat("x", 121), "from": "editor"}).fails(422, "validation_failed")
	owner.do("POST", "/orgs/acme/roles", m{"name": "New", "from": "nobody"}).fails(422, "validation_failed")

	ann := invite(h, owner, "ann@example.com", role.at("id").(string))
	require.Equal(t, "On call", ann.signedIn()["org"].(m)["roleName"])
	ann.do("GET", "/orgs/acme/users", nil).fails(403, "forbidden")
	res := owner.ok("PATCH", at, m{"permissions": m{"users": "read"}}, "If-Match", "1")
	require.Equal(t, "read", res.at("permissions", "users"))
	require.Equal(t, "write", res.at("permissions", "hosts"))
	owner.do("PATCH", at, m{"name": "Night"}, "If-Match", "1").fails(412, "version_mismatch")
	owner.do("PATCH", at, m{"permissions": m{"moon": "read"}}).fails(422, "validation_failed")
	owner.do("PATCH", at, m{"permissions": m{"users": "all"}}).fails(422, "validation_failed")
	owner.do("PATCH", "/orgs/acme/roles/viewer", m{"name": "x"}).fails(409, "system_role")
	owner.do("DELETE", "/orgs/acme/roles/admin", nil).fails(409, "system_role")
	require.EqualValues(t, 1, find(t, items(ann.ok("GET", "/orgs/acme/roles", nil)), "name", "On call")["users"])

	// Someone who manages people but nothing else cannot widen anything.
	hr := invite(h, owner, "hr@example.com", newRole(owner, "HR", m{"users": "write"}))
	hr.do("PATCH", at, m{"permissions": m{"org": "write"}}).fails(403, "forbidden")
	hr.do("POST", "/orgs/acme/roles", m{"name": "Boss", "from": "admin"}).fails(403, "forbidden")
	own := find(t, items(hr.ok("GET", "/orgs/acme/roles", nil)), "name", "HR")["id"].(string)
	hr.do("PATCH", "/orgs/acme/roles/"+own, m{"permissions": m{"org": "write"}}).fails(403, "forbidden")

	// Everyone with a deleted role becomes a viewer, and invited people too.
	owner.ok("POST", "/orgs/acme/invites", m{"emails": []string{"new@example.com"}, "role": role.at("id").(string)})
	owner.ok("DELETE", at, nil)
	list := items(owner.ok("GET", "/orgs/acme/users", nil))
	require.Equal(t, "viewer", find(t, list, "email", "ann@example.com")["role"])
	require.Equal(t, "viewer", find(t, list, "email", "new@example.com")["role"])
	require.Equal(t, "viewer", ann.signedIn()["org"].(m)["role"])
}

func TestProjects(t *testing.T) {
	h, owner := ready(t)
	shop := owner.ok("POST", "/orgs/acme/projects", m{"name": "Интернет-магазин одежды и обуви", "tint": "green", "description": "Витрина"})
	require.Equal(t, "internet-magazin-odezhdy", shop.at("id"))
	require.Equal(t, "И", shop.at("letter"))
	require.Equal(t, "owner", shop.at("role"))
	require.Nil(t, shop.at("retentionDays"))
	at := "/orgs/acme/projects/internet-magazin-odezhdy"
	owner.do("POST", "/orgs/acme/projects", m{"name": "интернет-магазин одежды и ОБУВИ", "tint": "green"}).fails(422, "validation_failed")
	owner.do("POST", "/orgs/acme/projects", m{"name": strings.Repeat("x", 41), "tint": "red", "description": strings.Repeat("x", 201)}).fails(422, "validation_failed")
	require.Equal(t, "internet-magazin-odezh-2", owner.ok("POST", "/orgs/acme/projects", m{"name": "Интернет-магазин одежды", "tint": "ink"}).at("id"))
	require.Equal(t, "project", owner.ok("POST", "/orgs/acme/projects", m{"name": "店", "tint": "ink"}).at("id"))

	res := owner.ok("PATCH", at, m{"name": "Shop", "letter": "ш", "retentionDays": 90}, "If-Match", "1")
	require.Equal(t, "Ш", res.at("letter"))
	require.EqualValues(t, 90, res.at("retentionDays"))
	owner.do("PATCH", at, m{"tint": "ink"}, "If-Match", "1").fails(412, "version_mismatch")
	require.Nil(t, owner.ok("PATCH", at, m{"retentionDays": 0, "confirm": true}).at("retentionDays"))
	require.Len(t, owner.do("PATCH", at, m{"name": "", "letter": "AB", "tint": "x", "retentionDays": 5}).fails(422, "validation_failed").at("error", "fields"), 4)

	// A person without rights in the organization sees only their projects.
	nobody := newRole(owner, "Nobody", nil)
	ann := invite(h, owner, "ann@example.com", nobody)
	require.Empty(t, items(ann.ok("GET", "/orgs/acme/projects", nil)))
	ann.do("GET", at, nil).fails(404, "not_found")
	added := owner.ok("POST", at+"/members", m{"email": "Ann@example.com", "role": "admin"})
	require.Nil(t, added.at("invite"))
	owner.do("POST", at+"/members", m{"email": "ann@example.com", "role": "viewer"}).fails(422, "validation_failed")
	mine := items(ann.ok("GET", "/orgs/acme/projects", nil))
	require.Len(t, mine, 1)
	require.Equal(t, "admin", mine[0]["role"])
	require.Equal(t, "write", mine[0]["permissions"].(m)["hosts"])
	require.Equal(t, "none", mine[0]["permissions"].(m)["users"])
	require.Len(t, mine[0]["members"], 2)

	// A project admin manages people but not owners and does not delete the project.
	ownerIn := at + "/members/" + userID(owner, ownerEmail)
	annIn := at + "/members/" + userID(owner, "ann@example.com")
	ann.do("PATCH", ownerIn, m{"role": "viewer"}).fails(403, "forbidden")
	ann.do("DELETE", ownerIn, nil).fails(403, "forbidden")
	ann.do("PATCH", annIn, m{"role": "owner"}).fails(403, "forbidden")
	ann.do("POST", at+"/members", m{"email": "eve@example.com", "role": "owner"}).fails(403, "forbidden")
	ann.do("DELETE", at, m{"name": "Shop"}).fails(403, "forbidden")
	owner.do("PATCH", ownerIn, m{"role": "viewer"}).fails(409, "last_owner")
	owner.do("DELETE", ownerIn, nil).fails(409, "last_owner")
	owner.do("PATCH", annIn, m{"role": "king"}).fails(422, "validation_failed")

	// Someone new is invited to the organization together with the project.
	// That gives a look at all projects, which only those who have it may give.
	ann.do("POST", at+"/members", m{"email": "new@example.com", "role": "editor"}).fails(403, "forbidden")
	res = owner.ok("POST", at+"/members", m{"email": "new@example.com", "role": "editor"})
	require.Equal(t, true, res.at("member", "invited"))
	require.Equal(t, "viewer", res.at("invite", "role"))
	require.Equal(t, true, res.at("invite", "sent"))
	token := strings.TrimPrefix(h.mail.Next().Link(), "https://hub.example.com/invite/")
	owner.ok("POST", "/orgs/acme/projects/project/members", m{"email": "new@example.com", "role": "viewer"})
	require.True(t, h.mail.Empty(), "one letter is enough")
	invited := at + "/members/" + res.at("member", "id").(string)
	require.Equal(t, "admin", ann.ok("PATCH", invited, m{"role": "admin"}).at("role"))
	guest := h.client()
	guest.ok("POST", "/invites/"+token, m{"name": "New", "password": guestPassword})
	guest.signedIn()
	list := items(guest.ok("GET", "/orgs/acme/projects", nil))
	require.Len(t, list, 3, "a viewer of the organization sees all projects")
	require.Equal(t, "admin", find(t, list, "name", "Shop")["role"])
	require.Equal(t, "viewer", find(t, list, "id", "project")["role"])
	guest.do("PATCH", "/orgs/acme/projects/project", m{"name": "x"}).fails(403, "forbidden")
	guest.ok("PATCH", at, m{"description": "New text"})

	// An invitation from the settings may give projects too.
	owner.ok("POST", "/orgs/acme/invites", m{"emails": []string{"dev@example.com"}, "role": nobody, "projects": []m{{"id": "project", "role": "editor"}}})
	owner.do("POST", "/orgs/acme/invites", m{"emails": []string{"dev2@example.com"}, "role": nobody, "projects": []m{{"id": "none", "role": "editor"}}}).fails(422, "validation_failed")
	token = strings.TrimPrefix(h.mail.Next().Link(), "https://hub.example.com/invite/")
	owner.do("DELETE", "/orgs/acme/projects/project", m{"name": "wrong"}).fails(422, "validation_failed")
	owner.ok("DELETE", "/orgs/acme/projects/project", m{"name": "店"})
	dev := h.client()
	dev.ok("POST", "/invites/"+token, m{"name": "Dev", "password": guestPassword})
	dev.signedIn()
	require.Empty(t, items(dev.ok("GET", "/orgs/acme/projects", nil)), "the project is gone")

	// Leaving the organization takes the person out of its projects.
	owner.ok("DELETE", annIn, nil)
	require.Empty(t, items(ann.ok("GET", "/orgs/acme/projects", nil)))
	owner.ok("DELETE", "/orgs/acme/users/"+userID(owner, "new@example.com"), nil)
	require.Equal(t, "1", h.value("SELECT count(*) FROM project_members WHERE project_id = 'internet-magazin-odezhdy'"))
}
