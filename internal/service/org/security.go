// Package org manages an organization: security rules, the audit log, API tokens
// and invitations. Permissions are checked by the HTTP layer before the calls.
package org

import (
	"context"
	"encoding/json"
	"net/netip"
	"slices"
	"strings"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

const maxNetworks = 200

// Service manages organizations.
type Service struct {
	*core.Core
	ingest Ingest
}

// Ingest is the part of the hub that accepts data. It remembers keys and projects for a while.
type Ingest interface {
	Forget(org string)
	ForgetStore(k manager.Key)
	ForgetSources(org string)
}

// New makes the service.
func New(c *core.Core, ingest Ingest) *Service { return &Service{Core: c, ingest: ingest} }

// dropped tells the others that a project or a whole organization is deleted.
func (s *Service) dropped(k manager.Key) {
	s.ingest.Forget(k.Org)
	s.ingest.ForgetStore(k)
	s.ingest.ForgetSources(k.Org)
}

// Security is the sign-in rules of an organization.
type Security struct {
	Version       int64    `json:"version"`
	PasswordLogin bool     `json:"passwordLogin"`
	PasswordMin   int64    `json:"passwordMin" minimum:"8" maximum:"64"`
	MFA           string   `json:"mfa" enum:"off,admins,all"`
	SessionHours  int64    `json:"sessionHours" enum:"8,12,24,72,168"`
	IdleMinutes   int64    `json:"idleMinutes" enum:"0,15,30,60,240" description:"0 turns the limit off"`
	IPAllowlist   []string `json:"ipAllowlist" description:"Addresses and networks; empty allows everyone"`
	AuditDays     int64    `json:"auditDays" enum:"90,180,365,730"`
}

func securityOf(r db.SecuritySetting) (Security, error) {
	s := Security{
		Version: r.Version, PasswordLogin: r.PasswordLogin, PasswordMin: r.PasswordMin, MFA: r.Mfa,
		SessionHours: r.SessionHours, IdleMinutes: r.IdleMinutes, IPAllowlist: []string{}, AuditDays: r.AuditDays,
	}
	return s, json.Unmarshal([]byte(r.IpAllowlist), &s.IPAllowlist)
}

// Security reads the rules.
func (s *Service) Security(ctx context.Context, m *core.Membership) (Security, error) {
	row, err := s.Store.Read().GetSecuritySettings(ctx, m.Org.ID)
	if err != nil {
		return Security{}, err
	}
	return securityOf(row)
}

// SecurityPatch holds the rules to change; nil keeps the old value.
type SecurityPatch struct {
	PasswordLogin *bool     `json:"passwordLogin,omitempty"`
	PasswordMin   *int64    `json:"passwordMin,omitempty" minimum:"8" maximum:"64"`
	MFA           *string   `json:"mfa,omitempty" enum:"off,admins,all"`
	SessionHours  *int64    `json:"sessionHours,omitempty" enum:"8,12,24,72,168"`
	IdleMinutes   *int64    `json:"idleMinutes,omitempty" enum:"0,15,30,60,240"`
	IPAllowlist   *[]string `json:"ipAllowlist,omitempty"`
	AuditDays     *int64    `json:"auditDays,omitempty" enum:"90,180,365,730"`
}

// SetSecurity changes the rules. version is the value of If-Match, 0 if there was none.
func (s *Service) SetSecurity(ctx context.Context, who *core.Identity, m *core.Membership, version int64, in SecurityPatch) (Security, error) {
	f := apperr.Fields{}
	oneOf := func(field string, v *int64, allowed ...int64) {
		if v != nil && !slices.Contains(allowed, *v) {
			f.Add(field, "err.value")
		}
	}
	if in.PasswordMin != nil && (*in.PasswordMin < 8 || *in.PasswordMin > 64) {
		f.Add("passwordMin", "err.range", "min", 8, "max", 64)
	}
	if in.MFA != nil && !slices.Contains([]string{core.MFAOff, core.MFAAdmins, core.MFAAll}, *in.MFA) {
		f.Add("mfa", "err.value")
	}
	oneOf("sessionHours", in.SessionHours, 8, 12, 24, 72, 168)
	oneOf("idleMinutes", in.IdleMinutes, 0, 15, 30, 60, 240)
	oneOf("auditDays", in.AuditDays, 90, 180, 365, 730)
	var networks []netip.Prefix
	if in.IPAllowlist != nil {
		var bad []string
		if networks, bad = parseNetworks(*in.IPAllowlist); len(bad) > 0 {
			f.Add("ipAllowlist", "settings.security.badIps", "list", strings.Join(bad, ", "))
		} else if len(networks) > maxNetworks {
			f.Add("ipAllowlist", "err.tooMany", "n", maxNetworks)
		} else if !core.InAllowlist(networks, who.IP) {
			// Otherwise the next request of this very person would be refused.
			f.Add("ipAllowlist", "err.ipSelf", "ip", who.IP.Unmap().String())
		}
	}
	if err := f.Err(); err != nil {
		return Security{}, err
	}

	var out Security
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		row, err := q.GetSecuritySettings(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		if version != 0 && version != row.Version {
			return apperr.Stale()
		}
		before, err := securityOf(row)
		if err != nil {
			return err
		}
		if in.PasswordLogin != nil {
			if !*in.PasswordLogin && row.PasswordLogin {
				if err := s.ssoWorks(ctx, q, m.Org.ID); err != nil {
					return err
				}
			}
			row.PasswordLogin = *in.PasswordLogin
		}
		set := func(to, from *int64) {
			if from != nil {
				*to = *from
			}
		}
		set(&row.PasswordMin, in.PasswordMin)
		set(&row.SessionHours, in.SessionHours)
		set(&row.IdleMinutes, in.IdleMinutes)
		set(&row.AuditDays, in.AuditDays)
		if in.MFA != nil {
			row.Mfa = *in.MFA
		}
		if in.IPAllowlist != nil {
			raw, err := json.Marshal(append([]netip.Prefix{}, networks...))
			if err != nil {
				return err
			}
			row.IpAllowlist = string(raw)
		}
		if out, err = securityOf(row); err != nil {
			return err
		}
		diff := diffSecurity(before, out)
		if len(diff) == 0 {
			return nil
		}
		if _, err := q.UpdateSecuritySettings(ctx, db.UpdateSecuritySettingsParams{
			PasswordLogin: row.PasswordLogin, PasswordMin: row.PasswordMin, Mfa: row.Mfa, SessionHours: row.SessionHours,
			IdleMinutes: row.IdleMinutes, IpAllowlist: row.IpAllowlist, AuditDays: row.AuditDays,
			UpdatedAt: s.Now().UnixMilli(), OrgID: m.Org.ID, Version: row.Version,
		}); err != nil {
			return err
		}
		out.Version++
		action := audit.SecurityChanged
		if _, ok := diff["ipAllowlist"]; ok && len(diff) == 1 {
			action = audit.IPAllowlistChanged
		}
		return audit.Record(ctx, q, s.Now(), audit.Entry{OrgID: m.Org.ID, Actor: who.Actor(), Action: action, Diff: diff})
	})
	return out, err
}

// ssoWorks refuses to turn passwords off until there is another proven way to sign in.
func (s *Service) ssoWorks(ctx context.Context, q *db.Queries, orgID string) error {
	row, err := q.GetSSOSettings(ctx, orgID)
	if err != nil {
		return err
	}
	var test struct {
		OK bool `json:"ok"`
	}
	if row.LastTest != nil {
		if err := json.Unmarshal([]byte(*row.LastTest), &test); err != nil {
			return err
		}
	}
	if !row.Enabled || !test.OK {
		return apperr.Field("passwordLogin", "settings.security.lockout")
	}
	return nil
}

func parseNetworks(list []string) (networks []netip.Prefix, bad []string) {
	for _, raw := range list {
		raw = strings.TrimSpace(raw)
		p, err := netip.ParsePrefix(raw)
		if err != nil {
			addr, err := netip.ParseAddr(raw)
			if err != nil || addr.Zone() != "" {
				bad = append(bad, raw)
				continue
			}
			addr = addr.Unmap()
			p = netip.PrefixFrom(addr, addr.BitLen())
		}
		if p = p.Masked(); !slices.Contains(networks, p) {
			networks = append(networks, p)
		}
	}
	return networks, bad
}

func diffSecurity(a, b Security) map[string]audit.Change {
	diff := map[string]audit.Change{}
	add := func(field string, from, to any, same bool) {
		if !same {
			diff[field] = audit.Change{From: from, To: to}
		}
	}
	add("passwordLogin", a.PasswordLogin, b.PasswordLogin, a.PasswordLogin == b.PasswordLogin)
	add("passwordMin", a.PasswordMin, b.PasswordMin, a.PasswordMin == b.PasswordMin)
	add("mfa", a.MFA, b.MFA, a.MFA == b.MFA)
	add("sessionHours", a.SessionHours, b.SessionHours, a.SessionHours == b.SessionHours)
	add("idleMinutes", a.IdleMinutes, b.IdleMinutes, a.IdleMinutes == b.IdleMinutes)
	add("ipAllowlist", a.IPAllowlist, b.IPAllowlist, slices.Equal(a.IPAllowlist, b.IPAllowlist))
	add("auditDays", a.AuditDays, b.AuditDays, a.AuditDays == b.AuditDays)
	return diff
}
