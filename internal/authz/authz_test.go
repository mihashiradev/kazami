package authz

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSystemRoles(t *testing.T) {
	for _, a := range Areas {
		require.True(t, SystemRole(Owner).Allow(a, Write), a)
		require.True(t, SystemRole(Admin).Allow(a, Write), a)
	}
	want := map[string]map[string]string{
		Editor: {
			"hosts": "write", "containers": "none", "telemetry": "write", "dashboards": "write", "alerts": "write", "incidents": "write",
			"notifications": "read", "sources": "read", "ai": "write", "projects": "read", "users": "none", "org": "none",
		},
		Viewer: {
			"hosts": "read", "containers": "none", "telemetry": "read", "dashboards": "read", "alerts": "read", "incidents": "read",
			"notifications": "read", "sources": "none", "ai": "read", "projects": "read", "users": "none", "org": "none",
		},
	}
	for role, levels := range want {
		require.Equal(t, levels, SystemRole(role).Strings())
	}
	require.Nil(t, SystemRole("nobody"))
	require.False(t, SystemRole("nobody").Allow(Hosts, Read))
}

func TestScope(t *testing.T) {
	owner := SystemRole(Owner)
	require.True(t, owner.WithScope(ScopeAdmin).Allow(Org, Write))
	require.True(t, owner.WithScope(ScopeWrite).Allow(Hosts, Write))
	require.False(t, owner.WithScope(ScopeWrite).Allow(Org, Write))
	require.False(t, owner.WithScope(ScopeWrite).Allow(Users, Write))
	require.True(t, owner.WithScope(ScopeRead).Allow(Org, Read))
	require.False(t, owner.WithScope(ScopeRead).Allow(Hosts, Write))
	require.False(t, owner.WithScope("bogus").Allow(Hosts, Read))
	require.False(t, owner.WithScope(ScopeAdmin).Allow(Containers, Read), "no token controls containers")
	// A token is never stronger than its creator.
	require.False(t, SystemRole(Viewer).WithScope(ScopeAdmin).Allow(Hosts, Write))
	require.False(t, SystemRole(Viewer).WithScope(ScopeRead).Allow(Org, Read))
}

func TestProjectRoles(t *testing.T) {
	// The whole matrix of roles and rights.
	want := map[string]map[Area]Level{
		Owner:  {Hosts: Write, Containers: Write, Telemetry: Write, Dashboards: Write, Alerts: Write, Incidents: Write, Sources: Write, Projects: Write},
		Admin:  {Hosts: Write, Containers: Write, Telemetry: Write, Dashboards: Write, Alerts: Write, Incidents: Write, Sources: Write, Projects: Write},
		Editor: {Hosts: Write, Telemetry: Read, Dashboards: Write, Alerts: Read, Incidents: Write, Sources: Read, Projects: Read},
		Viewer: {Hosts: Read, Telemetry: Read, Dashboards: Read, Alerts: Read, Incidents: Read, Sources: Read, Projects: Read},
	}
	for role, levels := range want {
		for _, a := range Areas { // areas outside of a project stay closed
			require.Equal(t, levels[a], ProjectRole(role)[a], "%s %s", role, a)
		}
	}
	require.Nil(t, ProjectRole("nobody"))

	// The wider of the two roles wins.
	p := SystemRole(Viewer).With(ProjectRole(Editor))
	require.True(t, p.Allow(Hosts, Write))
	require.True(t, p.Allow(Sources, Read))
	require.False(t, p.Allow(Alerts, Write))
	require.True(t, SystemRole(Admin).With(ProjectRole(Viewer)).Allow(Hosts, Write))
	require.False(t, SystemRole(Viewer).Allow(Hosts, Write), "With must not change its receiver")
	require.True(t, Perms(nil).With(ProjectRole(Viewer)).Allow(Hosts, Read))
}

func TestCompareAndParse(t *testing.T) {
	require.True(t, SystemRole(Admin).Covers(SystemRole(Editor)))
	require.False(t, SystemRole(Editor).Covers(SystemRole(Admin)))
	require.False(t, Perms{Users: Write}.Covers(SystemRole(Viewer)))
	require.Greater(t, SystemRole(Editor).Width(), SystemRole(Viewer).Width())

	p, bad := ParsePerms(map[string]string{"hosts": "write", "ai": "read"})
	require.Empty(t, bad)
	require.Equal(t, Perms{Hosts: Write, AI: Read}, p)
	_, bad = ParsePerms(map[string]string{"hosts": "all"})
	require.Equal(t, []string{"hosts"}, bad)
	_, bad = ParsePerms(map[string]string{"moon": "read"})
	require.Equal(t, []string{"moon"}, bad)
}

const rbacFile = "../../src/lib/rbac.generated.js"

// The UI hides what the role does not allow, so it needs the same tables.
// KAZAMI_UPDATE=1 go test ./internal/authz -run TestRBACFileIsFresh rewrites them.
func TestRBACFileIsFresh(t *testing.T) {
	var b bytes.Buffer
	line := func(name string, v any) {
		raw, err := json.Marshal(v)
		require.NoError(t, err)
		_, _ = fmt.Fprintf(&b, "export const %s = %s\n", name, raw)
	}
	roles := func(of func(string) Perms) map[string]map[string]string {
		out := map[string]map[string]string{}
		for _, id := range SystemRoles {
			out[id] = of(id).Strings()
		}
		return out
	}
	b.WriteString("// Generated from internal/authz by make rbac. Do not edit by hand.\n")
	line("LEVEL_IDS", levelNames)
	line("AREAS", Areas)
	line("ORG_ROLES", roles(SystemRole))
	line("PROJECT_ROLES", roles(ProjectRole))
	if os.Getenv("KAZAMI_UPDATE") != "" {
		require.NoError(t, os.WriteFile(rbacFile, b.Bytes(), 0o644))
	}
	got, err := os.ReadFile(rbacFile)
	require.NoError(t, err)
	require.Equal(t, b.String(), strings.ReplaceAll(string(got), "\r\n", "\n"), "run: make rbac")
}
