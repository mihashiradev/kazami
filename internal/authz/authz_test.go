package authz

import (
	"os"
	"regexp"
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
			"hosts": "write", "telemetry": "write", "dashboards": "write", "alerts": "write", "incidents": "write",
			"notifications": "read", "sources": "read", "ai": "write", "projects": "read", "users": "none", "org": "none",
		},
		Viewer: {
			"hosts": "read", "telemetry": "read", "dashboards": "read", "alerts": "read", "incidents": "read",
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
	// A token is never stronger than its creator.
	require.False(t, SystemRole(Viewer).WithScope(ScopeAdmin).Allow(Hosts, Write))
	require.False(t, SystemRole(Viewer).WithScope(ScopeRead).Allow(Org, Read))
}

func TestAreasMatchUI(t *testing.T) {
	src, err := os.ReadFile("../../src/lib/rbac.js")
	require.NoError(t, err)
	list := regexp.MustCompile(`RESOURCES = \[([^\]]+)\]`).FindSubmatch(src)
	require.NotNil(t, list)
	var ui []Area
	for _, m := range regexp.MustCompile(`'(\w+)'`).FindAllSubmatch(list[1], -1) {
		ui = append(ui, Area(m[1]))
	}
	require.Equal(t, ui, Areas)
}
