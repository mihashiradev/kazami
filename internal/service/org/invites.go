package org

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/mail"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
)

const (
	inviteDays    = 7
	maxInvites    = 20
	parallelMails = 4
)

// InviteInput is the form of an invitation.
type InviteInput struct {
	Emails []string `json:"emails" minItems:"1" maxItems:"20"`
	Role   string   `json:"role"`
	// Projects are given together with the membership.
	Projects []core.ProjectGrant `json:"projects,omitempty"`
	Lang     string              `json:"lang,omitempty" enum:"ru,uk,en,cs,de,es,fr,hu,it,nl,pl,pt,ro,sk,sv" description:"Language of the letter, the language of the sender by default"`
}

// Invite is a sent invitation. The link is returned only when it was not mailed:
// whoever has it can create the account.
type Invite struct {
	ID        string      `json:"id"`
	Email     string      `json:"email"`
	Role      string      `json:"role"`
	ExpiresAt time.Time   `json:"expiresAt"`
	Sent      bool        `json:"sent" description:"The letter was accepted by the mail server"`
	URL       string      `json:"url,omitempty" description:"Link to hand over yourself, when there is no letter"`
	Problem   *apperr.Msg `json:"-"`
	Error     string      `json:"error,omitempty" description:"Why the letter was not sent"`
}

// CreateInvites invites people. A repeated invitation replaces the previous one.
func (s *Service) CreateInvites(ctx context.Context, who *core.Identity, m *core.Membership, in InviteInput) ([]Invite, error) {
	lang := i18n.Lang(in.Lang)
	if in.Lang == "" {
		lang = i18n.Lang(who.User.Lang)
	}
	seen := map[string]bool{}
	for _, p := range in.Projects {
		if seen[p.ID] || authz.ProjectRole(p.Role) == nil {
			return nil, apperr.Field("projects", "err.value")
		}
		seen[p.ID] = true
		if err := mayGrant(m, p.ID, p.Role); err != nil {
			return nil, err
		}
	}
	grants, err := json.Marshal(append([]core.ProjectGrant{}, in.Projects...))
	if err != nil {
		return nil, err
	}
	var emails, bad []string
	for _, e := range in.Emails {
		e = valid.NormEmail(e)
		if !valid.Email(e) {
			bad = append(bad, e)
		} else if !slices.Contains(emails, e) {
			emails = append(emails, e)
		}
	}
	f := apperr.Fields{}
	switch {
	case !i18n.Valid(string(lang)):
		f.Add("lang", "err.value")
	case len(bad) > 0:
		f.Add("emails", "err.emails", "list", strings.Join(bad, ", "))
	case len(emails) == 0:
		f.Add("emails", "auth.login.errEmail")
	case len(emails) > maxInvites:
		f.Add("emails", "err.tooMany", "n", maxInvites)
	}
	if err := f.Err(); err != nil {
		return nil, err
	}

	out := make([]Invite, len(emails))
	tokens := make([]string, len(emails))
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		if _, err := s.giveable(ctx, q, m, in.Role); err != nil {
			return err
		}
		for _, p := range in.Projects {
			if _, err := q.GetProject(ctx, db.GetProjectParams{OrgID: m.Org.ID, ID: p.ID}); meta.NotFound(err) {
				return apperr.Field("projects", "err.value")
			} else if err != nil {
				return err
			}
		}
		var members []string
		for i, email := range emails {
			n, err := q.IsMember(ctx, db.IsMemberParams{OrgID: m.Org.ID, Email: email})
			if err != nil {
				return err
			}
			if n > 0 {
				members = append(members, email)
				continue
			}
			if out[i], tokens[i], err = s.newInvite(ctx, q, who, m, email, in.Role, string(grants)); err != nil {
				return err
			}
		}
		if len(members) > 0 {
			return apperr.Field("emails", "err.members", "list", strings.Join(members, ", "))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, s.deliver(ctx, who, m, lang, out, tokens)
}

// newInvite stores an invitation instead of the previous one for the same address.
func (s *Service) newInvite(ctx context.Context, q *db.Queries, who *core.Identity, m *core.Membership, email, role, projects string) (inv Invite, token string, err error) {
	if err := q.DeletePendingInvite(ctx, db.DeletePendingInviteParams{OrgID: m.Org.ID, Email: email}); err != nil {
		return inv, "", err
	}
	now := s.Now()
	expires := now.AddDate(0, 0, inviteDays).UnixMilli()
	token = crypto.NewToken(crypto.TokenInvite)
	inv = Invite{ID: id.New(), Email: email, Role: role, ExpiresAt: core.Millis(expires)}
	if err := q.CreateInvite(ctx, db.CreateInviteParams{
		ID: inv.ID, OrgID: m.Org.ID, Email: email, RoleID: role, Projects: projects, TokenHash: s.Keys.HashToken(token),
		ExpiresAt: expires, InvitedBy: &who.User.ID, CreatedAt: now.UnixMilli(), UpdatedAt: now.UnixMilli(),
	}); err != nil {
		return inv, "", err
	}
	return inv, token, s.auditInvite(ctx, q, who, m, audit.InviteUser, inv)
}

func (s *Service) auditInvite(ctx context.Context, q *db.Queries, who *core.Identity, m *core.Membership, action string, inv Invite) error {
	return audit.Record(ctx, q, s.Now(), audit.Entry{
		OrgID: m.Org.ID, Actor: who.Actor(), Action: action, TargetKind: "invite", TargetID: inv.ID, TargetName: inv.Email,
		Params: map[string]any{"role": inv.Role},
	})
}

// deliver sends the letters, or fills in the links when there is no mail server.
func (s *Service) deliver(ctx context.Context, who *core.Identity, m *core.Membership, lang i18n.Lang, invites []Invite, tokens []string) error {
	server, on, err := s.MailServer(ctx, m.Org.ID)
	if err != nil {
		return err
	}
	slots := make(chan struct{}, parallelMails)
	var wg sync.WaitGroup
	for i := range invites {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			inv, link := &invites[i], s.Link("/invite/"+tokens[i])
			if !on {
				inv.URL = link
				return
			}
			letter := mail.Invite(inv.Email, lang, s.PublicURL.Host, m.Org.Name, who.User.Name, link, inviteDays)
			if err := mail.Send(ctx, s.Net, server, letter); err != nil {
				s.Log.WarnContext(ctx, "invitation was not sent", "invite", inv.ID, "error", err)
				inv.URL, inv.Problem = link, mail.Reason(err)
				return
			}
			inv.Sent = true
		})
	}
	wg.Wait()
	return nil
}

// ResendInvite makes a new link for a pending invitation; the old one stops working.
func (s *Service) ResendInvite(ctx context.Context, who *core.Identity, m *core.Membership, inviteID string) (Invite, error) {
	token := crypto.NewToken(crypto.TokenInvite)
	var inv Invite
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		row, err := q.GetInvite(ctx, db.GetInviteParams{OrgID: m.Org.ID, ID: inviteID})
		if meta.NotFound(err) {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		if _, err := s.giveable(ctx, q, m, row.RoleID); err != nil {
			return err
		}
		now := s.Now()
		expires := now.AddDate(0, 0, inviteDays).UnixMilli()
		if err := q.RenewInvite(ctx, db.RenewInviteParams{
			TokenHash: s.Keys.HashToken(token), ExpiresAt: expires, UpdatedAt: now.UnixMilli(), ID: row.ID,
		}); err != nil {
			return err
		}
		inv = Invite{ID: row.ID, Email: row.Email, Role: row.RoleID, ExpiresAt: core.Millis(expires)}
		return s.auditInvite(ctx, q, who, m, audit.ResendInvite, inv)
	})
	if err != nil {
		return Invite{}, err
	}
	list := []Invite{inv}
	err = s.deliver(ctx, who, m, i18n.Lang(who.User.Lang), list, []string{token})
	return list[0], err
}

// RevokeInvite deletes a pending invitation.
func (s *Service) RevokeInvite(ctx context.Context, who *core.Identity, m *core.Membership, inviteID string) error {
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		row, err := q.GetInvite(ctx, db.GetInviteParams{OrgID: m.Org.ID, ID: inviteID})
		if meta.NotFound(err) {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		if _, err := q.DeleteInvite(ctx, db.DeleteInviteParams{OrgID: m.Org.ID, ID: inviteID}); err != nil {
			return err
		}
		return s.auditInvite(ctx, q, who, m, audit.RevokeInvite, Invite{ID: row.ID, Email: row.Email, Role: row.RoleID})
	})
}
