package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
)

// Values of the "second factor" policy.
const (
	MFAOff    = "off"
	MFAAdmins = "admins"
	MFAAll    = "all"
)

// Memberships loads active organizations of a person.
func (c *Core) Memberships(ctx context.Context, q *db.Queries, user db.User, ip netip.Addr) ([]Membership, error) {
	rows, err := q.ListMemberships(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	projects, err := q.ListUserProjectRoles(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	byOrg := map[string]map[string]string{}
	for _, p := range projects {
		if byOrg[p.OrgID] == nil {
			byOrg[p.OrgID] = map[string]string{}
		}
		byOrg[p.OrgID][p.ProjectID] = p.Role
	}
	out := make([]Membership, 0, len(rows))
	for _, r := range rows {
		list, err := ParseAllowlist(r.SecuritySetting.IpAllowlist)
		if err != nil {
			return nil, fmt.Errorf("ip allowlist of %s: %w", r.Org.Slug, err)
		}
		perms, err := RolePerms(r.Role)
		if err != nil {
			return nil, err
		}
		blocked := !r.SecuritySetting.PasswordLogin
		if r.SsoEnabled && r.SsoEnforce && !blocked {
			domain, err := InDomains(r.SsoDomains, user.Email)
			if err != nil {
				return nil, err
			}
			blocked = r.SsoLinked || domain
		}
		out = append(out, Membership{
			Org: r.Org, Role: r.Role, Security: r.SecuritySetting, Perms: perms, Projects: byOrg[r.Org.ID],
			IPAllowed: InAllowlist(list, ip), AI: r.AiEnabled, Traces: c.Traces.On(), Checks: c.Checks.On(), Clusters: c.Clusters.On(),
			// The owner always has a way in, even when the identity provider is down.
			PasswordBlocked: blocked && r.Role.ID != authz.Owner,
		})
	}
	return out, nil
}

// RolePerms returns the permissions of a role: from the code for system roles, from the database for others.
func RolePerms(r db.Role) (authz.Perms, error) {
	if r.System {
		return authz.SystemRole(r.ID), nil
	}
	var levels map[string]string
	if err := json.Unmarshal([]byte(r.Perms), &levels); err != nil {
		return nil, fmt.Errorf("permissions of role %s: %w", r.ID, err)
	}
	// An area from a newer version is not an error: this version simply does not know it.
	p, _ := authz.ParsePerms(levels)
	return p, nil
}

// InDomains reports whether the domain of an address is in a stored list.
func InDomains(raw, email string) (bool, error) {
	var domains []string
	if err := json.Unmarshal([]byte(raw), &domains); err != nil {
		return false, err
	}
	return slices.Contains(domains, email[strings.LastIndexByte(email, '@')+1:]), nil
}

// ParseAllowlist reads the stored list of networks.
func ParseAllowlist(raw string) ([]netip.Prefix, error) {
	var list []netip.Prefix
	err := json.Unmarshal([]byte(raw), &list)
	return list, err
}

// InAllowlist reports whether an address is allowed. An empty list allows everyone.
func InAllowlist(list []netip.Prefix, ip netip.Addr) bool {
	ip = ip.Unmap()
	return len(list) == 0 || slices.ContainsFunc(list, func(p netip.Prefix) bool { return p.Contains(ip) })
}

// Policy is the strictest combination of the rules of all organizations of a person.
type Policy struct {
	PasswordLogin bool
	PasswordMin   int
	MFA           bool
	SessionHours  int64
	IdleMinutes   int64 // 0 means no limit
}

// PolicyOf combines the security settings.
func PolicyOf(orgs []Membership) Policy {
	p := Policy{PasswordLogin: true, PasswordMin: valid.PasswordMin, SessionHours: 12, IdleMinutes: 60}
	for i, m := range orgs {
		s := m.Security
		if m.PasswordBlocked {
			p.PasswordLogin = false
		}
		if i == 0 {
			p.PasswordMin, p.SessionHours, p.IdleMinutes = int(s.PasswordMin), s.SessionHours, 0
		}
		p.PasswordMin = max(p.PasswordMin, int(s.PasswordMin))
		p.SessionHours = min(p.SessionHours, s.SessionHours)
		if s.IdleMinutes > 0 && (p.IdleMinutes == 0 || s.IdleMinutes < p.IdleMinutes) {
			p.IdleMinutes = s.IdleMinutes
		}
		if s.Mfa == MFAAll || s.Mfa == MFAAdmins && authz.IsAdmin(m.Role.ID) {
			p.MFA = true
		}
	}
	return p
}
