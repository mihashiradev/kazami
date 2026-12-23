// Package authz is the permission model: areas, levels and roles.
// "make rbac" turns these tables into src/lib/rbac.generated.js of the UI.
package authz

import "maps"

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
	// Containers is the right to start and stop them. It is apart from Hosts: whoever looks after
	// graphs does not have to be able to stop a database. Only Write gives something.
	Containers Area = "containers"
)

// Areas lists all areas in the order of the UI.
var Areas = []Area{Hosts, Containers, Telemetry, Dashboards, Alerts, Incidents, Notifications, Sources, AI, Projects, Users, Org}

// Level is how much a role may do in an area.
type Level int

// Levels, each includes the previous one.
const (
	None Level = iota
	Read
	Write
)

var levelNames = [...]string{"none", "read", "write"}

func (l Level) String() string { return levelNames[l] }

// ParseLevel reads the name of a level.
func ParseLevel(s string) (Level, bool) {
	for i, name := range levelNames {
		if name == s {
			return Level(i), true
		}
	}
	return None, false
}

// Roles that exist in every organization and cannot be changed. A person may also have
// one of them in a project.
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

// ParsePerms reads stored or received levels. Unknown areas and levels are reported in bad.
func ParsePerms(in map[string]string) (p Perms, bad []string) {
	p = Perms{}
	for name, level := range in {
		l, ok := ParseLevel(level)
		if !ok || !IsArea(name) {
			bad = append(bad, name)
			continue
		}
		p[Area(name)] = l
	}
	return p, bad
}

// IsArea reports whether an area exists.
func IsArea(name string) bool {
	for _, a := range Areas {
		if string(a) == name {
			return true
		}
	}
	return false
}

// Covers reports whether p allows everything that other allows. Nobody may give
// another person more than they have themselves.
func (p Perms) Covers(other Perms) bool {
	for a, l := range other {
		if p[a] < l {
			return false
		}
	}
	return true
}

// With returns the wider of two sets of permissions.
func (p Perms) With(other Perms) Perms {
	out := maps.Clone(p)
	if out == nil {
		out = Perms{}
	}
	for a, l := range other {
		out[a] = max(out[a], l)
	}
	return out
}

// Width orders roles from narrow to wide: the sum of all levels.
func (p Perms) Width() int {
	n := 0
	for _, l := range p {
		n += int(l)
	}
	return n
}

func all(areas []Area, level Level, except Perms) Perms {
	p := Perms{}
	for _, a := range areas {
		p[a] = level
	}
	maps.Copy(p, except)
	return p
}

// SystemRoles lists the built-in roles, the widest first.
var SystemRoles = []string{Owner, Admin, Editor, Viewer}

// SystemRole returns the permissions of a built-in role in an organization, nil if there is no such role.
func SystemRole(id string) Perms {
	switch id {
	case Owner, Admin:
		return all(Areas, Write, nil)
	case Editor:
		return all(Areas, Write, Perms{Containers: None, Notifications: Read, Sources: Read, Projects: Read, Users: None, Org: None})
	case Viewer:
		return all(Areas, Read, Perms{Containers: None, Sources: None, Users: None, Org: None})
	}
	return nil
}

// ProjectAreas are the areas whose things belong to a project.
var ProjectAreas = []Area{Hosts, Containers, Telemetry, Dashboards, Alerts, Incidents, Sources, Projects}

// ProjectRole returns what a role in a project adds there to the role in the organization,
// nil if there is no such role.
func ProjectRole(id string) Perms {
	switch id {
	case Owner, Admin:
		return all(ProjectAreas, Write, nil)
	case Editor:
		return all(ProjectAreas, Read, Perms{Hosts: Write, Containers: None, Dashboards: Write, Incidents: Write})
	case Viewer:
		return all(ProjectAreas, Read, Perms{Containers: None})
	}
	return nil
}

// WithScope narrows the permissions of a token's creator to the scope of the token:
// "read" only reads, "write" does not manage people and organization settings,
// "admin" may do what the creator may. No token starts or stops containers: programs that got one,
// AI among them, only look at them.
func (p Perms) WithScope(scope string) Perms {
	limit := Perms{}
	switch scope {
	case ScopeRead:
		limit = all(Areas, Read, nil)
	case ScopeWrite:
		limit = all(Areas, Write, Perms{Users: Read, Org: Read})
	case ScopeAdmin:
		limit = all(Areas, Write, nil)
	}
	limit[Containers] = None
	out := Perms{}
	for _, a := range Areas {
		out[a] = min(p[a], limit[a])
	}
	return out
}

// IsAdmin reports whether two-factor sign-in "for admins" applies to the role.
func IsAdmin(role string) bool { return role == Owner || role == Admin }
