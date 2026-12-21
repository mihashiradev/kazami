// Package authz is the permission model: areas, levels and roles.
// It mirrors src/lib/rbac.js of the UI.
package authz

// Area is a part of the product that a role gives access to.
type Area string

// Areas.
const (
	Hosts         Area = "hosts"
	Telemetry     Area = "telemetry"
	Dashboards    Area = "dashboards"
	Alerts        Area = "alerts"
	Incidents     Area = "incidents"
	Notifications Area = "notifications"
	Sources       Area = "sources"
	AI            Area = "ai"
	Projects      Area = "projects"
	Users         Area = "users"
	Org           Area = "org"
)

// Areas lists all areas in the order of the UI.
var Areas = []Area{Hosts, Telemetry, Dashboards, Alerts, Incidents, Notifications, Sources, AI, Projects, Users, Org}

// Level is how much a role may do in an area.
type Level int

// Levels, each includes the previous one.
const (
	None Level = iota
	Read
	Write
)

func (l Level) String() string { return [...]string{"none", "read", "write"}[l] }

// Roles that exist in every organization and cannot be changed.
const (
	Owner  = "owner"
	Admin  = "admin"
	Editor = "editor"
	Viewer = "viewer"
)

// Scopes of API tokens.
const (
	ScopeRead  = "read"
	ScopeWrite = "write"
	ScopeAdmin = "admin"
)

// Perms are the levels of a role by area. A missing area means None.
type Perms map[Area]Level

// Allow reports whether the permissions are enough.
func (p Perms) Allow(area Area, need Level) bool { return p[area] >= need }

// Strings returns levels as the UI expects them.
func (p Perms) Strings() map[string]string {
	out := make(map[string]string, len(Areas))
	for _, a := range Areas {
		out[string(a)] = p[a].String()
	}
	return out
}

func all(level Level, except Perms) Perms {
	p := Perms{}
	for _, a := range Areas {
		p[a] = level
	}
	for a, l := range except {
		p[a] = l
	}
	return p
}

// SystemRole returns the permissions of a built-in role, nil if there is no such role.
func SystemRole(id string) Perms {
	switch id {
	case Owner, Admin:
		return all(Write, nil)
	case Editor:
		return all(Write, Perms{Notifications: Read, Sources: Read, Projects: Read, Users: None, Org: None})
	case Viewer:
		return all(Read, Perms{Sources: None, Users: None, Org: None})
	}
	return nil
}

// WithScope narrows the permissions of a token's creator to the scope of the token:
// "read" only reads, "write" does not manage people and organization settings,
// "admin" may do what the creator may.
func (p Perms) WithScope(scope string) Perms {
	limit := all(None, nil)
	switch scope {
	case ScopeRead:
		limit = all(Read, nil)
	case ScopeWrite:
		limit = all(Write, Perms{Users: Read, Org: Read})
	case ScopeAdmin:
		limit = all(Write, nil)
	}
	out := Perms{}
	for _, a := range Areas {
		out[a] = min(p[a], limit[a])
	}
	return out
}

// IsAdmin reports whether two-factor sign-in "for admins" applies to the role.
func IsAdmin(role string) bool { return role == Owner || role == Admin }
