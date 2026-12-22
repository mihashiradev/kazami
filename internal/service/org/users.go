package org

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

// Statuses of a person in an organization.
const (
	active   = "active"
	disabled = "disabled"
	invited  = "invited"
)

// User is a member of an organization or someone invited to it.
type User struct {
	ID              string     `json:"id" description:"Id of the person, or of the invitation while it is not accepted"`
	Name            string     `json:"name" description:"Empty until the invitation is accepted"`
	Email           string     `json:"email"`
	Role            string     `json:"role"`
	Status          string     `json:"status" enum:"active,disabled,invited"`
	Auth            string     `json:"auth" enum:"password,sso" description:"How the person signs in"`
	MFA             bool       `json:"mfa"`
	JoinedAt        *time.Time `json:"joinedAt"`
	LastSeenAt      *time.Time `json:"lastSeenAt"`
	DisabledAt      *time.Time `json:"disabledAt"`
	InvitedAt       *time.Time `json:"invitedAt"`
	InvitedBy       string     `json:"invitedBy"`
	InviteExpiresAt *time.Time `json:"inviteExpiresAt"`
}

func userOf(u db.User, mem db.OrgMember, linked bool) User {
	out := User{
		ID: u.ID, Name: u.Name, Email: u.Email, Role: mem.RoleID, Status: mem.Status, Auth: u.Auth, MFA: u.MfaEnabled,
		JoinedAt: core.MillisPtr(&mem.JoinedAt), LastSeenAt: core.MillisPtr(u.LastSeenAt), DisabledAt: core.MillisPtr(mem.DisabledAt),
		InvitedAt: core.MillisPtr(mem.InvitedAt),
	}
	if linked {
		out.Auth = "sso"
	}
	return out
}

// Users lists members and pending invitations.
func (s *Service) Users(ctx context.Context, m *core.Membership) ([]User, error) {
	q := s.Store.Read()
	members, err := q.ListMembers(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	invites, err := q.ListInvites(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	sso, err := q.GetSSOSettings(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	out := make([]User, 0, len(members)+len(invites))
	for _, r := range members {
		u := userOf(r.User, r.OrgMember, r.Linked)
		u.InvitedBy = r.InviterName
		out = append(out, u)
	}
	for _, r := range invites {
		u := User{
			ID: r.Invite.ID, Email: r.Invite.Email, Role: r.Invite.RoleID, Status: invited, Auth: "password",
			InvitedAt: core.MillisPtr(&r.Invite.UpdatedAt), InvitedBy: r.InviterName, InviteExpiresAt: core.MillisPtr(&r.Invite.ExpiresAt),
		}
		if sso.Enabled {
			if ok, err := core.InDomains(sso.Domains, u.Email); err != nil {
				return nil, err
			} else if ok {
				u.Auth = "sso"
			}
		}
		out = append(out, u)
	}
	return out, nil
}

// target loads the person an admin is going to change and checks that the admin may do it.
func target(ctx context.Context, q *db.Queries, m *core.Membership, userID string) (db.GetMemberRow, error) {
	row, err := q.GetMember(ctx, db.GetMemberParams{OrgID: m.Org.ID, UserID: userID})
	if meta.NotFound(err) {
		return row, apperr.NotFound()
	}
	if err != nil {
		return row, err
	}
	return row, covers(m, row.Role)
}

// keepOwner refuses to take the only working owner away: nobody could manage the organization.
func keepOwner(ctx context.Context, q *db.Queries, row db.GetMemberRow) error {
	if row.Role.ID != authz.Owner || row.OrgMember.Status != active {
		return nil
	}
	n, err := q.CountOwners(ctx, row.OrgMember.OrgID)
	if err == nil && n <= 1 {
		return conflict("last_owner", "err.lastOwner")
	}
	return err
}

// UserPatch holds the fields to change; nil keeps the old value.
type UserPatch struct {
	Role   *string `json:"role,omitempty"`
	Status *string `json:"status,omitempty" enum:"active,disabled"`
}

// UpdateUser changes the role of a person or turns the access off and on.
func (s *Service) UpdateUser(ctx context.Context, who *core.Identity, m *core.Membership, userID string, in UserPatch) (User, error) {
	if in.Status != nil && *in.Status != active && *in.Status != disabled {
		return User{}, apperr.Field("status", "err.value")
	}
	var out User
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		row, err := target(ctx, q, m, userID)
		if err != nil {
			return err
		}
		if in.Role != nil && *in.Role != row.Role.ID {
			role, err := s.giveable(ctx, q, m, *in.Role)
			if err != nil {
				return err
			}
			if err := keepOwner(ctx, q, row); err != nil {
				return err
			}
			if err := q.UpdateMemberRole(ctx, db.UpdateMemberRoleParams{RoleID: role.ID, OrgID: m.Org.ID, UserID: userID}); err != nil {
				return err
			}
			row.OrgMember.RoleID, row.Role = role.ID, role
			if err := s.auditUser(ctx, q, who, m, audit.SetRole, row.User, map[string]any{"role": role.Name}); err != nil {
				return err
			}
		}
		if in.Status != nil && *in.Status != row.OrgMember.Status {
			if err := s.setStatus(ctx, q, who, &row, *in.Status); err != nil {
				return err
			}
			action := audit.EnableUser
			if *in.Status == disabled {
				action = audit.DisableUser
			}
			if err := s.auditUser(ctx, q, who, m, action, row.User, nil); err != nil {
				return err
			}
		}
		out = userOf(row.User, row.OrgMember, row.Linked)
		return nil
	})
	return out, err
}

func (s *Service) setStatus(ctx context.Context, q *db.Queries, who *core.Identity, row *db.GetMemberRow, status string) error {
	mem := &row.OrgMember
	var at *int64
	if status == disabled {
		if mem.UserID == who.User.ID {
			return conflict("self", "err.self")
		}
		if err := keepOwner(ctx, q, *row); err != nil {
			return err
		}
		at = core.Ptr(s.Now().UnixMilli())
	}
	mem.Status, mem.DisabledAt = status, at
	if err := q.UpdateMemberStatus(ctx, db.UpdateMemberStatusParams{Status: status, DisabledAt: at, OrgID: mem.OrgID, UserID: mem.UserID}); err != nil {
		return err
	}
	if status == disabled {
		return endUselessSessions(ctx, q, mem.UserID)
	}
	return nil
}

// endUselessSessions signs out a person who has no access to any organization any more.
func endUselessSessions(ctx context.Context, q *db.Queries, userID string) error {
	left, err := q.ListMemberOrgIDs(ctx, userID)
	if err != nil || len(left) > 0 {
		return err
	}
	return errors.Join(q.DeleteUserSessions(ctx, userID), q.DeletePushOfUser(ctx, userID))
}

func (s *Service) auditUser(ctx context.Context, q *db.Queries, who *core.Identity, m *core.Membership, action string, u db.User, params map[string]any) error {
	return audit.Record(ctx, q, s.Now(), audit.Entry{
		OrgID: m.Org.ID, Actor: who.Actor(), Action: action, TargetKind: "user", TargetID: u.ID, TargetName: u.Email, Params: params,
	})
}

// takeOut ends a membership with everything that depends on it. The account itself stays.
func (s *Service) takeOut(ctx context.Context, q *db.Queries, orgID, userID string) error {
	now := s.Now().UnixMilli()
	if err := q.RevokeUserAPITokens(ctx, db.RevokeUserAPITokensParams{Now: &now, OrgID: orgID, UserID: userID}); err != nil {
		return err
	}
	if err := q.DeleteUserIdentities(ctx, db.DeleteUserIdentitiesParams{OrgID: orgID, UserID: userID}); err != nil {
		return err
	}
	if err := q.ForgetCurrentOrg(ctx, db.ForgetCurrentOrgParams{ID: userID, OrgID: &orgID}); err != nil {
		return err
	}
	_, err := q.DeleteMember(ctx, db.DeleteMemberParams{OrgID: orgID, UserID: userID}) // project roles go by the foreign key
	return err
}

// RemoveUser takes a person out of the organization.
func (s *Service) RemoveUser(ctx context.Context, who *core.Identity, m *core.Membership, userID string) error {
	if userID == who.User.ID {
		return conflict("self", "err.self")
	}
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		row, err := target(ctx, q, m, userID)
		if err != nil {
			return err
		}
		if err := keepOwner(ctx, q, row); err != nil {
			return err
		}
		if err := s.takeOut(ctx, q, m.Org.ID, userID); err != nil {
			return err
		}
		if err := endUselessSessions(ctx, q, userID); err != nil {
			return err
		}
		return s.auditUser(ctx, q, who, m, audit.RemoveUser, row.User, nil)
	})
}

// ResetMFA turns the second factor of a person off, for those who lost the phone and the
// recovery codes. The account is shared by all organizations of the person, so the caller
// must be able to manage them in each.
func (s *Service) ResetMFA(ctx context.Context, who *core.Identity, m *core.Membership, userID string) error {
	if userID == who.User.ID {
		return conflict("self", "err.self")
	}
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		row, err := target(ctx, q, m, userID)
		if err != nil {
			return err
		}
		orgs, err := q.ListEveryMemberOrgIDs(ctx, userID)
		if err != nil {
			return err
		}
		for _, orgID := range orgs {
			n := slices.IndexFunc(who.Orgs, func(m core.Membership) bool { return m.Org.ID == orgID })
			if n < 0 || !who.Orgs[n].Perms.Allow(authz.Users, authz.Write) {
				return conflict("other_orgs", "err.mfaOtherOrgs")
			}
			if _, err := target(ctx, q, &who.Orgs[n], userID); err != nil {
				return conflict("other_orgs", "err.mfaOtherOrgs")
			}
		}
		if !row.User.MfaEnabled {
			return conflict("mfa_off", "err.mfaOff")
		}
		if err := q.DisableMFA(ctx, db.DisableMFAParams{UpdatedAt: s.Now().UnixMilli(), ID: userID}); err != nil {
			return err
		}
		if err := errors.Join(q.DeleteUserSessions(ctx, userID), q.DeletePushOfUser(ctx, userID)); err != nil {
			return err
		}
		return s.auditUser(ctx, q, who, m, audit.ResetMFA, row.User, nil)
	})
}
