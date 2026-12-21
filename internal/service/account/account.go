// Package account is the profile of the signed-in person: personal data, password,
// second factor, sessions and preferences.
package account

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/platform/limiter"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/auth"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
)

const (
	recoveryCodes  = 10
	guardWindow    = 15 * time.Minute
	guardPerPerson = 10
)

// Service manages the profile.
type Service struct {
	*core.Core
	auth *auth.Service
	// guard limits guesses of the password and codes by someone who found an open session.
	guard *limiter.Limiter
}

// New makes the service.
func New(c *core.Core, a *auth.Service) *Service {
	return &Service{Core: c, auth: a, guard: limiter.New(guardPerPerson, guardWindow, c.Now)}
}

// Me is everything the UI needs to know about the person after signing in.
type Me struct {
	ID        string    `json:"id"`
	Version   int64     `json:"version"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	Title     string    `json:"title"`
	Telegram  string    `json:"telegram"`
	Avatar    string    `json:"avatar" description:"data URL of a 160×160 JPEG, or an empty string"`
	Lang      string    `json:"lang" enum:"ru,uk,en"`
	Auth      string    `json:"auth" enum:"password,sso"`
	CreatedAt time.Time `json:"createdAt"`

	PasswordChangedAt *time.Time `json:"passwordChangedAt"`
	PasswordMin       int        `json:"passwordMin"`

	MFA MFAState `json:"mfa"`

	Org     *OrgInfo                   `json:"org" description:"The current organization"`
	Session *SessionInfo               `json:"session"`
	CSRF    string                     `json:"csrfToken" description:"Value of the X-Kazami-CSRF header for requests with a cookie"`
	Prefs   map[string]json.RawMessage `json:"prefs"`
	Notify  Notify                     `json:"notify"`
}

// MFAState is the state of the second factor.
type MFAState struct {
	Enabled      bool `json:"enabled"`
	Required     bool `json:"required" description:"A security policy of an organization demands it"`
	RecoveryLeft int  `json:"recoveryLeft"`
}

// OrgInfo is the current organization with the role of the person in it.
type OrgInfo struct {
	ID          string            `json:"id"`
	Slug        string            `json:"slug"`
	Name        string            `json:"name"`
	Tint        string            `json:"tint"`
	Timezone    string            `json:"timezone"`
	WeekStart   int64             `json:"weekStart"`
	TimeFormat  string            `json:"timeFormat"`
	Role        string            `json:"role"`
	Permissions map[string]string `json:"permissions" description:"Level by area: none, read or write"`
}

// Me collects the profile.
func (s *Service) Me(ctx context.Context, who *core.Identity) (Me, error) {
	q := s.Store.Read()
	user, err := q.GetUser(ctx, who.User.ID)
	if err != nil {
		return Me{}, err
	}
	policy := core.PolicyOf(who.Orgs)
	me := Me{
		ID: user.ID, Version: user.Version, Email: user.Email, Name: user.Name, Title: user.Title, Telegram: user.Telegram,
		Avatar: avatarURL(user.Avatar), Lang: user.Lang, Auth: user.Auth, CreatedAt: core.Millis(user.CreatedAt),
		PasswordChangedAt: core.MillisPtr(user.PasswordChangedAt), PasswordMin: policy.PasswordMin,
		MFA:   MFAState{Enabled: user.MfaEnabled, Required: policy.MFA},
		Prefs: map[string]json.RawMessage{},
	}
	var codes []json.RawMessage
	if err := json.Unmarshal([]byte(user.RecoveryHashes), &codes); err != nil {
		return Me{}, err
	}
	me.MFA.RecoveryLeft = len(codes)
	if m := who.Current(); m != nil {
		me.Org = &OrgInfo{
			ID: m.Org.ID, Slug: m.Org.Slug, Name: m.Org.Name, Tint: m.Org.Tint, Timezone: m.Org.Timezone,
			WeekStart: m.Org.WeekStart, TimeFormat: m.Org.TimeFormat, Role: m.Role, Permissions: m.Perms.Strings(),
		}
	}
	if who.Session != nil {
		info := sessionInfo(*who.Session, who.Session.ID)
		me.Session, me.CSRF = &info, s.Keys.CSRFToken(who.Session.ID)
	}
	prefs, err := q.ListUserPrefs(ctx, user.ID)
	if err != nil {
		return Me{}, err
	}
	me.Notify = defaultNotify()
	for _, p := range prefs {
		if p.Key == notifyKey {
			if err := json.Unmarshal([]byte(p.Value), &me.Notify); err != nil {
				return Me{}, err
			}
			continue
		}
		me.Prefs[p.Key] = json.RawMessage(p.Value)
	}
	return me, nil
}

// ProfilePatch holds the fields to change; nil keeps the old value.
type ProfilePatch struct {
	Name     *string `json:"name,omitempty"`
	Title    *string `json:"title,omitempty"`
	Telegram *string `json:"telegram,omitempty"`
	Lang     *string `json:"lang,omitempty" enum:"ru,uk,en"`
	Avatar   *string `json:"avatar,omitempty" description:"Data URL of a picture up to 10 MB, an empty string removes it"`
}

var reTelegram = regexp.MustCompile(`^@?[A-Za-z0-9_]{5,32}$`)

// Update changes personal data. version is the value of If-Match, 0 if there was none.
func (s *Service) Update(ctx context.Context, who *core.Identity, version int64, in ProfilePatch) (Me, error) {
	f := apperr.Fields{}
	trim := func(p *string) {
		if p != nil {
			*p = strings.TrimSpace(*p)
		}
	}
	trim(in.Name)
	trim(in.Title)
	trim(in.Telegram)
	if in.Name != nil && !valid.Text(*in.Name, 1, 80) {
		f.Add("name", "setup.owner.nameErr")
	}
	if in.Title != nil && !valid.Text(*in.Title, 0, 80) {
		f.Add("title", "err.long", "n", 80)
	}
	if in.Telegram != nil && *in.Telegram != "" && !reTelegram.MatchString(*in.Telegram) {
		f.Add("telegram", "err.telegram")
	}
	if in.Lang != nil && !i18n.Valid(*in.Lang) {
		f.Add("lang", "err.value")
	}
	var avatar []byte
	if in.Avatar != nil && *in.Avatar != "" {
		var key string
		if avatar, key = makeAvatar(*in.Avatar); key != "" {
			f.Add("avatar", key)
		}
	}
	if err := f.Err(); err != nil {
		return Me{}, err
	}
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		u, err := q.GetUser(ctx, who.User.ID)
		if err != nil {
			return err
		}
		if version != 0 && version != u.Version {
			return apperr.Stale()
		}
		set := func(to *string, from *string) {
			if from != nil {
				*to = *from
			}
		}
		set(&u.Name, in.Name)
		set(&u.Title, in.Title)
		set(&u.Telegram, in.Telegram)
		set(&u.Lang, in.Lang)
		if in.Avatar != nil {
			u.Avatar = avatar
		}
		_, err = q.UpdateUserProfile(ctx, db.UpdateUserProfileParams{
			Name: u.Name, Title: u.Title, Telegram: u.Telegram, Lang: u.Lang, Avatar: u.Avatar,
			UpdatedAt: s.Now().UnixMilli(), ID: u.ID, Version: u.Version,
		})
		return err
	})
	if err != nil {
		return Me{}, err
	}
	return s.Me(ctx, who)
}

// checkPassword proves that the person at the keyboard is the owner of the account.
func (s *Service) checkPassword(who *core.Identity, field, password string) error {
	if who.User.PasswordHash == nil {
		return apperr.New(409, "no_password", "auth.err.ssoAccount")
	}
	if wait, ok := s.guard.Take(who.User.ID); !ok {
		return apperr.TooMany(wait)
	}
	if len(password) > valid.PasswordMax {
		return apperr.Field(field, "err.password")
	}
	ok, _, err := crypto.VerifyPassword(*who.User.PasswordHash, password)
	if err != nil {
		return err
	}
	if !ok {
		return apperr.Field(field, "err.password")
	}
	s.guard.Reset(who.User.ID)
	return nil
}

// ChangePassword sets a new password. Other devices stay signed in, as the UI says:
// ending their sessions is a separate button.
func (s *Service) ChangePassword(ctx context.Context, who *core.Identity, current, next string) error {
	if err := s.checkPassword(who, "current", current); err != nil {
		return err
	}
	if next == current {
		return apperr.Field("next", "err.passwordSame")
	}
	if err := auth.CheckNewPassword("next", next, core.PolicyOf(who.Orgs).PasswordMin); err != nil {
		return err
	}
	hash := crypto.HashPassword(next)
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		now := s.Now().UnixMilli()
		if err := q.SetUserPassword(ctx, db.SetUserPasswordParams{PasswordHash: &hash, PasswordChangedAt: &now, UpdatedAt: now, ID: who.User.ID}); err != nil {
			return err
		}
		// Links and half-finished sign-ins that rely on the old password.
		if _, err := q.DeleteUserPasswordResets(ctx, who.User.ID); err != nil {
			return err
		}
		if err := q.DeleteUserMFAChallenges(ctx, who.User.ID); err != nil {
			return err
		}
		return s.Audit(ctx, q, who.Orgs, audit.Entry{Actor: who.Actor(), Action: audit.ChangePassword})
	})
}
