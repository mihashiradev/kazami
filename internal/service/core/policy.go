package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"slices"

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
func Memberships(ctx context.Context, q *db.Queries, userID string, ip netip.Addr) ([]Membership, error) {
	rows, err := q.ListMemberships(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]Membership, 0, len(rows))
	for _, r := range rows {
		list, err := ParseAllowlist(r.SecuritySetting.IpAllowlist)
		if err != nil {
			return nil, fmt.Errorf("ip allowlist of %s: %w", r.Org.Slug, err)
		}
		out = append(out, Membership{
			Org: r.Org, Role: r.RoleID, Security: r.SecuritySetting,
			Perms: authz.SystemRole(r.RoleID), IPAllowed: InAllowlist(list, ip),
		})
	}
	return out, nil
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
		// The owner always has a way in, even when the identity provider is down.
		if !s.PasswordLogin && m.Role != authz.Owner {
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
		if s.Mfa == MFAAll || s.Mfa == MFAAdmins && authz.IsAdmin(m.Role) {
			p.MFA = true
		}
	}
	return p
}
