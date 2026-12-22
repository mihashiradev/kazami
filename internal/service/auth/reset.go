package auth

import (
	"context"
	"errors"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/mail"
	"github.com/mihashiradev/kazami/internal/platform/realip"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
)

// Forgot sends a link to set a new password. The answer is the same for any address,
// and everything that depends on it happens in the background.
func (s *Service) Forgot(ctx context.Context, c core.Client, email string) error {
	email = valid.NormEmail(email)
	if !valid.Email(email) {
		return apperr.Field("email", "auth.login.errEmail")
	}
	if wait, ok := s.resetIP.Take(realip.Who(c.IP)); !ok {
		return apperr.TooMany(wait)
	}
	server, on, err := s.MailServer(ctx, "")
	if err != nil {
		return err
	}
	if !on {
		return apperr.New(statusConflict, "mail_disabled", "err.mailOff")
	}
	if _, ok := s.resetAccount.Take(email); !ok {
		return nil // the letters are already on the way; saying so would confirm nothing useful
	}
	s.Go("password-reset-mail", func(ctx context.Context) error {
		if err := s.sendReset(ctx, server, email); err != nil {
			s.Log.WarnContext(ctx, "password reset mail was not sent", "error", err)
		}
		return nil // the person can ask again, there is nothing to retry
	})
	return nil
}

func (s *Service) sendReset(ctx context.Context, server mail.Server, email string) error {
	user, err := s.Store.Read().GetUserByEmail(ctx, email)
	if meta.NotFound(err) || err == nil && (user.Status != "active" || user.PasswordHash == nil) {
		return nil
	}
	if err != nil {
		return err
	}
	token, err := s.CreateReset(ctx, user.ID)
	if err != nil {
		return err
	}
	return mail.Send(ctx, s.Net, server, mail.Reset(user.Email, i18n.Lang(user.Lang), s.PublicURL.Host, s.ResetLink(token)))
}

// ResetLink is the address of the page that sets a new password.
func (s *Service) ResetLink(token string) string { return s.Link("/reset-password/" + token) }

// CreateReset makes a one-time token to set a new password.
func (s *Service) CreateReset(ctx context.Context, userID string) (string, error) {
	token := crypto.NewToken(crypto.TokenReset)
	return token, s.Store.Tx(ctx, func(q *db.Queries) error {
		return q.CreatePasswordReset(ctx, db.CreatePasswordResetParams{
			TokenHash: s.Keys.HashToken(token), UserID: userID, ExpiresAt: s.Now().Add(resetTTL).UnixMilli(),
		})
	})
}

// ResetInfo is what the "new password" page shows.
type ResetInfo struct {
	Email       string `json:"email"`
	PasswordMin int    `json:"passwordMin"`
}

func errLink() error { return apperr.New(404, "link_expired", "err.link") }

func (s *Service) resetTarget(ctx context.Context, c core.Client, token string) (db.User, []core.Membership, error) {
	q := s.Store.Read()
	row, err := q.GetPasswordReset(ctx, db.GetPasswordResetParams{TokenHash: s.Keys.HashToken(token), Now: s.Now().UnixMilli()})
	if meta.NotFound(err) {
		return db.User{}, nil, errLink()
	}
	if err != nil {
		return db.User{}, nil, err
	}
	user, err := q.GetUser(ctx, row.UserID)
	if err != nil {
		return db.User{}, nil, err
	}
	orgs, err := core.Memberships(ctx, q, user, c.IP)
	return user, orgs, err
}

// ResetInfo checks a link before the person types a new password.
func (s *Service) ResetInfo(ctx context.Context, c core.Client, token string) (ResetInfo, error) {
	user, orgs, err := s.resetTarget(ctx, c, token)
	if err != nil {
		return ResetInfo{}, err
	}
	return ResetInfo{Email: user.Email, PasswordMin: core.PolicyOf(orgs).PasswordMin}, nil
}

// Reset sets a new password by a link and ends all sessions.
func (s *Service) Reset(ctx context.Context, c core.Client, token, password string) error {
	user, orgs, err := s.resetTarget(ctx, c, token)
	if err != nil {
		return err
	}
	if err := CheckNewPassword("password", password, core.PolicyOf(orgs).PasswordMin); err != nil {
		return err
	}
	hash := crypto.HashPassword(password)
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		if n, err := q.DeleteUserPasswordResets(ctx, user.ID); err != nil {
			return err
		} else if n == 0 {
			return errLink() // someone was faster with the same link
		}
		now := s.Now().UnixMilli()
		if err := q.SetUserPassword(ctx, db.SetUserPasswordParams{PasswordHash: &hash, PasswordChangedAt: &now, UpdatedAt: now, ID: user.ID}); err != nil {
			return err
		}
		if err := errors.Join(q.DeleteUserSessions(ctx, user.ID), q.DeletePushOfUser(ctx, user.ID)); err != nil {
			return err
		}
		if err := q.DeleteUserMFAChallenges(ctx, user.ID); err != nil {
			return err
		}
		// Whoever knew the old password could have connected an account of their own.
		if err := q.UnconfirmIdentities(ctx, user.ID); err != nil {
			return err
		}
		return s.Audit(ctx, q, orgs, audit.Entry{Actor: core.UserActor(user, c), Action: audit.ResetPassword})
	})
}

// CheckNewPassword applies the length rules to a new password.
func CheckNewPassword(field, password string, minLen int) error {
	f := apperr.Fields{}
	AddPasswordProblem(f, field, password, minLen)
	return f.Err()
}

// AddPasswordProblem is CheckNewPassword for a form with other fields.
func AddPasswordProblem(f apperr.Fields, field, password string, minLen int) {
	if len([]rune(password)) < minLen {
		f.Add(field, "setup.owner.passwordErr", "n", minLen)
	} else if len(password) > valid.PasswordMax {
		f.Add(field, "err.passwordLong", "n", valid.PasswordMax)
	}
}
