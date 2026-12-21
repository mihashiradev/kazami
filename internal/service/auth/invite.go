package auth

import (
	"context"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
)

// InviteInfo is what the invitation page shows.
type InviteInfo struct {
	Email     string    `json:"email"`
	OrgName   string    `json:"orgName"`
	Role      string    `json:"role" description:"Name of the role; for built-in roles it is the id"`
	ExpiresAt time.Time `json:"expiresAt"`
	// HasAccount means that the person must sign in instead of choosing a password.
	HasAccount  bool `json:"hasAccount"`
	PasswordMin int  `json:"passwordMin"`
	// PasswordAllowed is false when the organization lets such an address in only through SSO.
	PasswordAllowed bool       `json:"passwordAllowed"`
	SSO             *SSOOption `json:"sso" description:"Signing in this way accepts the invitation"`
}

// inviteWays tells how a person without an account may accept an invitation.
func (s *Service) inviteWays(ctx context.Context, inv db.Invite, slug string, sec db.SecuritySetting) (password bool, option *SSOOption, err error) {
	row, err := s.Store.Read().GetSSOSettings(ctx, inv.OrgID)
	if err != nil {
		return false, nil, err
	}
	domain, err := core.InDomains(row.Domains, inv.Email)
	if err != nil {
		return false, nil, err
	}
	if s.SSOReady(row) {
		option = optionOf(row, slug)
	}
	blocked := !sec.PasswordLogin || row.Enabled && row.Enforce && domain
	return !blocked || inv.RoleID == authz.Owner, option, nil
}

func (s *Service) invite(ctx context.Context, token string) (db.GetInviteByHashRow, error) {
	row, err := s.Store.Read().GetInviteByHash(ctx, db.GetInviteByHashParams{Hashes: s.Keys.TokenHashes(token), Now: s.Now().UnixMilli()})
	if meta.NotFound(err) {
		return row, errLink()
	}
	return row, err
}

// InviteInfo checks an invitation link.
func (s *Service) InviteInfo(ctx context.Context, token string) (InviteInfo, error) {
	row, err := s.invite(ctx, token)
	if err != nil {
		return InviteInfo{}, err
	}
	q := s.Store.Read()
	sec, err := q.GetSecuritySettings(ctx, row.Org.ID)
	if err != nil {
		return InviteInfo{}, err
	}
	role, err := q.GetRole(ctx, db.GetRoleParams{ID: row.Invite.RoleID, OrgID: &row.Org.ID})
	if err != nil {
		return InviteInfo{}, err
	}
	_, err = q.GetUserByEmail(ctx, row.Invite.Email)
	if err != nil && !meta.NotFound(err) {
		return InviteInfo{}, err
	}
	password, option, werr := s.inviteWays(ctx, row.Invite, row.Org.Slug, sec)
	if werr != nil {
		return InviteInfo{}, werr
	}
	return InviteInfo{
		PasswordAllowed: password, SSO: option,
		Email: row.Invite.Email, OrgName: row.Org.Name, Role: role.Name, ExpiresAt: core.Millis(row.Invite.ExpiresAt),
		HasAccount: err == nil, PasswordMin: int(sec.PasswordMin),
	}, nil
}

// AcceptInput is the form of the invitation page.
type AcceptInput struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

// AcceptInvite joins an organization. A new person gets an account and a session;
// a person with an account must be signed in (who), and keeps the session (nil result).
func (s *Service) AcceptInvite(ctx context.Context, c core.Client, who *core.Identity, token string, in AcceptInput) (*NewSession, error) {
	row, err := s.invite(ctx, token)
	if err != nil {
		return nil, err
	}
	inv := row.Invite
	now := s.Now().UnixMilli()
	join := func(q *db.Queries, user db.User) error { return s.join(ctx, q, c, inv, user) }

	if _, err := s.Store.Read().GetUserByEmail(ctx, inv.Email); err == nil {
		if who == nil || who.Session == nil || who.User.Email != inv.Email {
			return nil, apperr.New(statusConflict, "login_required", "err.inviteLogin", "email", inv.Email)
		}
		return nil, s.Store.Tx(ctx, func(q *db.Queries) error { return join(q, who.User) })
	} else if !meta.NotFound(err) {
		return nil, err
	}

	sec, err := s.Store.Read().GetSecuritySettings(ctx, inv.OrgID)
	if err != nil {
		return nil, err
	}
	allow, err := core.ParseAllowlist(sec.IpAllowlist)
	if err != nil {
		return nil, err
	}
	if !core.InAllowlist(allow, c.IP) {
		return nil, core.ErrIP()
	}
	if ok, _, err := s.inviteWays(ctx, inv, row.Org.Slug, sec); err != nil {
		return nil, err
	} else if !ok {
		return nil, apperr.New(statusForbidden, "password_login_disabled", "auth.err.passwordDisabled")
	}
	in.Name = strings.TrimSpace(in.Name)
	f := apperr.Fields{}
	if !valid.Text(in.Name, 1, 80) {
		f.Add("name", "setup.owner.nameErr")
	}
	AddPasswordProblem(f, "password", in.Password, int(sec.PasswordMin))
	if err := f.Err(); err != nil {
		return nil, err
	}
	hash := crypto.HashPassword(in.Password)
	user := db.User{ID: id.New(), Email: inv.Email, Name: in.Name}
	sess, params := s.Prepare(c, user.ID, false, time.Duration(sec.SessionHours)*time.Hour)
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		if err := q.CreateUser(ctx, db.CreateUserParams{
			ID: user.ID, Email: user.Email, Name: user.Name, Lang: string(c.Lang), Auth: "password",
			PasswordHash: &hash, PasswordChangedAt: &now, CurrentOrgID: &inv.OrgID, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			return err
		}
		if err := join(q, user); err != nil {
			return err
		}
		if err := q.CreateSession(ctx, params); err != nil {
			return err
		}
		return q.TouchUser(ctx, db.TouchUserParams{LastSeenAt: &now, ID: user.ID})
	})
	if err != nil {
		return nil, err
	}
	return sess, nil
}

// join makes a person a member by an invitation, which works only once.
func (s *Service) join(ctx context.Context, q *db.Queries, c core.Client, inv db.Invite, user db.User) error {
	now := s.Now().UnixMilli()
	if n, err := q.AcceptInvite(ctx, db.AcceptInviteParams{AcceptedAt: &now, UpdatedAt: now, ID: inv.ID}); err != nil {
		return err
	} else if n == 0 {
		return errLink()
	}
	if err := q.AddMember(ctx, db.AddMemberParams{
		OrgID: inv.OrgID, UserID: user.ID, RoleID: inv.RoleID, InvitedBy: inv.InvitedBy, InvitedAt: &inv.CreatedAt, JoinedAt: now,
	}); err != nil {
		return err
	}
	grants, err := core.ParseGrants(inv.Projects)
	if err != nil {
		return err
	}
	for _, g := range grants {
		if _, err := q.GetProject(ctx, db.GetProjectParams{OrgID: inv.OrgID, ID: g.ID}); meta.NotFound(err) {
			continue // the project was deleted meanwhile
		} else if err != nil {
			return err
		}
		if err := q.SetProjectMember(ctx, db.SetProjectMemberParams{
			OrgID: inv.OrgID, ProjectID: g.ID, UserID: user.ID, Role: g.Role, CreatedAt: now,
		}); err != nil {
			return err
		}
	}
	return audit.Record(ctx, q, s.Now(), audit.Entry{
		OrgID: inv.OrgID, Actor: core.UserActor(user, c), Action: audit.AcceptInvite,
		TargetKind: "user", TargetID: user.ID, TargetName: user.Email,
	})
}
