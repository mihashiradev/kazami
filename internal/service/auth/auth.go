// Package auth signs people in and out and recognizes sessions and API tokens.
package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/platform/limiter"
	"github.com/mihashiradev/kazami/internal/platform/realip"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/valid"
)

const (
	loginWindow      = 15 * time.Minute
	loginPerAccount  = 5
	loginPerIP       = 50
	mfaPerUser       = 10
	challengeTTL     = 5 * time.Minute
	challengeTries   = 5
	rememberFor      = 7 * 24 * time.Hour
	touchEvery       = time.Minute
	resetTTL         = time.Hour
	resetWindow      = time.Hour
	resetPerIP       = 10
	resetPerAccount  = 3
	maxUserAgent     = 400
	statusConflict   = http.StatusConflict
	statusForbidden  = http.StatusForbidden
	statusBadRequest = http.StatusUnprocessableEntity
)

// Service signs people in.
type Service struct {
	*core.Core
	byAccount, byIP, byUserMFA, resetIP, resetAccount, ssoIP *limiter.Limiter
}

// New makes the service.
func New(c *core.Core) *Service {
	return &Service{
		Core:         c,
		byAccount:    limiter.New(loginPerAccount, loginWindow, c.Now),
		byIP:         limiter.New(loginPerIP, loginWindow, c.Now),
		byUserMFA:    limiter.New(mfaPerUser, loginWindow, c.Now),
		resetIP:      limiter.New(resetPerIP, resetWindow, c.Now),
		resetAccount: limiter.New(resetPerAccount, resetWindow, c.Now),
		ssoIP:        limiter.New(ssoPerIP, ssoWindow, c.Now),
	}
}

// NewSession is a session that has just started. The token is shown only here.
type NewSession struct {
	Token     string
	ExpiresAt time.Time
	// Persistent sessions survive closing the browser.
	Persistent bool
}

// LoginResult is either a session or a challenge for the second factor.
type LoginResult struct {
	Session   *NewSession
	Challenge string
}

func errCredentials() error {
	return apperr.New(http.StatusUnauthorized, "wrong_credentials", "err.credentials")
}

func errCode() error { return apperr.Field("code", "err.code") }

// Login checks a password. The answer and its timing do not tell whether the account exists.
// pending is the value of SSOResult.Link when the password connects an account of a provider.
func (s *Service) Login(ctx context.Context, c core.Client, email, password string, remember bool, pending string) (LoginResult, error) {
	email = valid.NormEmail(email)
	ipKey := realip.Who(c.IP)
	accountKey := email + " " + ipKey
	if wait, ok := s.byIP.Take(ipKey); !ok {
		return LoginResult{}, apperr.TooMany(wait)
	}
	if wait, ok := s.byAccount.Take(accountKey); !ok {
		return LoginResult{}, apperr.TooMany(wait)
	}
	user, err := s.Store.Read().GetUserByEmail(ctx, email)
	if err != nil && !meta.NotFound(err) {
		return LoginResult{}, err
	}
	if err != nil || user.PasswordHash == nil || len(password) > valid.PasswordMax {
		crypto.VerifyNothing(password[:min(len(password), valid.PasswordMax)])
		return LoginResult{}, errCredentials()
	}
	ok, outdated, err := crypto.VerifyPassword(*user.PasswordHash, password)
	if err != nil {
		return LoginResult{}, err
	}
	orgs, err := core.Memberships(ctx, s.Store.Read(), user, c.IP)
	if err != nil {
		return LoginResult{}, err
	}
	if !ok {
		if err := s.Store.Tx(ctx, func(q *db.Queries) error {
			return s.Audit(ctx, q, orgs, audit.Entry{Actor: core.UserActor(user, c), Action: audit.LoginFailed})
		}); err != nil {
			return LoginResult{}, err
		}
		return LoginResult{}, errCredentials()
	}
	// The password is right, so the rest may be told openly.
	if err := s.mayEnter(ctx, user, orgs); err != nil {
		return LoginResult{}, err
	}
	l := s.linkOf(pending, user)
	if l == nil && !core.PolicyOf(orgs).PasswordLogin {
		return LoginResult{}, apperr.New(statusForbidden, "password_login_disabled", "auth.err.passwordDisabled")
	}
	s.byIP.Refund(ipKey)
	s.byAccount.Reset(accountKey)
	if outdated {
		hash := crypto.HashPassword(password)
		if err := s.Store.Tx(ctx, func(q *db.Queries) error {
			return q.RehashUserPassword(ctx, db.RehashUserPasswordParams{NewHash: &hash, ID: user.ID, OldHash: user.PasswordHash})
		}); err != nil {
			return LoginResult{}, err
		}
	}
	if user.MfaEnabled {
		token := crypto.NewToken(crypto.TokenChallenge)
		err := s.Store.Tx(ctx, func(q *db.Queries) error {
			return q.CreateMFAChallenge(ctx, db.CreateMFAChallengeParams{
				TokenHash: s.Keys.HashToken(token), UserID: user.ID, Remember: remember,
				ExpiresAt: s.Now().Add(challengeTTL).UnixMilli(),
			})
		})
		return LoginResult{Challenge: token}, err
	}
	sess, err := s.enter(ctx, c, user, remember, l, nil)
	return LoginResult{Session: sess}, err
}

// mayEnter explains why a person with a right password still cannot enter.
func (s *Service) mayEnter(ctx context.Context, user db.User, orgs []core.Membership) error {
	shut := user.Status != "active"
	if !shut && len(orgs) == 0 {
		n, err := s.Store.Read().IsShutOut(ctx, db.IsShutOutParams{UserID: user.ID, Email: user.Email, Now: s.Now().UnixMilli()})
		if err != nil {
			return err
		}
		shut = n == 1
	}
	if shut {
		return apperr.New(statusForbidden, "account_disabled", "auth.err.disabled")
	}
	// Without organizations there is nothing to see but the profile and invitations.
	if len(orgs) > 0 && !slices.ContainsFunc(orgs, func(m core.Membership) bool { return m.IPAllowed }) {
		return core.ErrIP()
	}
	return nil
}

// VerifyMFA finishes a sign-in with a code from the app or a recovery code.
func (s *Service) VerifyMFA(ctx context.Context, c core.Client, challenge, code, pending string) (*NewSession, error) {
	expired := apperr.New(statusConflict, "challenge_expired", "err.challenge")
	hash := s.Keys.HashToken(challenge)
	var ch db.MfaChallenge
	err := s.Store.Tx(ctx, func(q *db.Queries) (err error) {
		ch, err = q.TryMFAChallenge(ctx, db.TryMFAChallengeParams{TokenHash: hash, Now: s.Now().UnixMilli(), MaxAttempts: challengeTries})
		return err
	})
	if meta.NotFound(err) {
		return nil, expired
	}
	if err != nil {
		return nil, err
	}
	// A person who knows the password could start a new challenge after every five guesses.
	if wait, ok := s.byUserMFA.Take(ch.UserID); !ok {
		return nil, apperr.TooMany(wait)
	}
	user, err := s.Store.Read().GetUser(ctx, ch.UserID)
	if err != nil {
		return nil, err
	}
	orgs, err := core.Memberships(ctx, s.Store.Read(), user, c.IP)
	if err != nil {
		return nil, err
	}
	if err := s.mayEnter(ctx, user, orgs); err != nil {
		return nil, err
	}
	l := s.linkOf(pending, user)
	if l == nil && !core.PolicyOf(orgs).PasswordLogin { // the page with the code outlived the link
		return nil, apperr.New(statusForbidden, "password_login_disabled", "auth.err.passwordDisabled")
	}
	sess, err := s.enter(ctx, c, user, ch.Remember, l, func(q *db.Queries) error {
		if n, err := q.DeleteMFAChallenge(ctx, hash); err != nil {
			return err
		} else if n == 0 {
			return expired
		}
		return s.UseSecondFactor(ctx, q, user.ID, code)
	})
	if err != nil {
		return nil, err
	}
	s.byUserMFA.Reset(ch.UserID)
	return sess, nil
}

// UseSecondFactor accepts a code from the app or a recovery code, each only once.
// It must run in the transaction of the action it protects.
func (s *Service) UseSecondFactor(ctx context.Context, q *db.Queries, userID, code string) error {
	user, err := q.GetUser(ctx, userID)
	if err != nil {
		return err
	}
	if !user.MfaEnabled {
		return errCode()
	}
	secret, err := s.Keys.Open(crypto.AAD("users", "mfa_secret", user.ID), user.MfaSecret)
	if err != nil {
		return err
	}
	if step, ok := crypto.VerifyTOTP(secret, code, s.Now(), user.MfaLastStep); ok {
		n, err := q.UseMFAStep(ctx, db.UseMFAStepParams{Step: step, ID: user.ID})
		if err == nil && n == 0 {
			return errCode()
		}
		return err
	}
	left, ok, err := s.useRecovery(user.RecoveryHashes, code)
	if err != nil {
		return err
	}
	if !ok {
		return errCode()
	}
	return q.SetRecoveryHashes(ctx, db.SetRecoveryHashesParams{RecoveryHashes: left, UpdatedAt: s.Now().UnixMilli(), ID: user.ID})
}

func (s *Service) useRecovery(stored, code string) (left string, ok bool, err error) {
	var hashes [][]byte
	if err := json.Unmarshal([]byte(stored), &hashes); err != nil {
		return "", false, err
	}
	code = crypto.NormalizeRecoveryCode(code)
	for _, hash := range s.Keys.TokenHashes(code) {
		for i, h := range hashes {
			if string(h) == string(hash) {
				raw, err := json.Marshal(slices.Delete(hashes, i, i+1))
				return string(raw), true, err
			}
		}
	}
	return "", false, nil
}

// enter starts a session after a right password. before, if set, runs first in the same
// transaction. l, if set, connects an account of an identity provider.
func (s *Service) enter(ctx context.Context, c core.Client, user db.User, remember bool, l *link, before func(q *db.Queries) error) (sess *NewSession, err error) {
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		if before != nil {
			if err := before(q); err != nil {
				return err
			}
		}
		method, org := methodPass, ""
		if l != nil {
			if err := s.confirmLink(ctx, q, c, user, l); err != nil {
				return err
			}
			method, org = methodSSO, l.Org
		}
		sess, err = s.begin(ctx, q, c, user, remember, method, org)
		return err
	})
	if err != nil {
		return nil, err
	}
	return sess, nil
}

// begin stores a new session. A sign-in through the provider of an organization makes that
// organization current.
func (s *Service) begin(ctx context.Context, q *db.Queries, c core.Client, user db.User, remember bool, method, orgID string) (*NewSession, error) {
	orgs, err := core.Memberships(ctx, q, user, c.IP)
	if err != nil {
		return nil, err
	}
	if orgID != "" {
		if slices.ContainsFunc(orgs, func(m core.Membership) bool { return m.Org.ID == orgID && !m.IPAllowed }) {
			return nil, core.ErrIP()
		}
		if err := q.SetCurrentOrg(ctx, db.SetCurrentOrgParams{OrgID: &orgID, ID: user.ID}); err != nil {
			return nil, err
		}
	}
	sess, params := s.Prepare(c, user.ID, remember, time.Duration(core.PolicyOf(orgs).SessionHours)*time.Hour)
	if params.Method = method; method == methodSSO {
		params.SsoOrg = &orgID
	}
	if err := q.CreateSession(ctx, params); err != nil {
		return nil, err
	}
	if err := q.TouchUser(ctx, db.TouchUserParams{LastSeenAt: &params.CreatedAt, ID: user.ID}); err != nil {
		return nil, err
	}
	return sess, s.Audit(ctx, q, orgs, audit.Entry{Actor: core.UserActor(user, c), Action: audit.Login, Params: map[string]any{"method": method}})
}

// Prepare makes a session that the caller stores in its own transaction.
func (s *Service) Prepare(c core.Client, userID string, remember bool, length time.Duration) (*NewSession, db.CreateSessionParams) {
	now := s.Now()
	if remember {
		length = rememberFor
	}
	token := crypto.NewToken(crypto.TokenSession)
	sess := &NewSession{Token: token, ExpiresAt: now.Add(length), Persistent: remember}
	return sess, db.CreateSessionParams{
		ID: id.New(), UserID: userID, TokenHash: s.Keys.HashToken(token), KeyID: s.Keys.ID(),
		Method: methodPass, Remember: remember, CreatedAt: now.UnixMilli(), LastSeenAt: now.UnixMilli(),
		ExpiresAt: sess.ExpiresAt.UnixMilli(), Ip: c.IP.String(),
		UserAgent: c.UserAgent[:min(len(c.UserAgent), maxUserAgent)], Device: device(c.UserAgent),
	}
}

// Session recognizes a session cookie.
func (s *Service) Session(ctx context.Context, c core.Client, token string) (*core.Identity, error) {
	q := s.Store.Read()
	row, err := q.GetSessionByHash(ctx, s.Keys.HashToken(token))
	if meta.NotFound(err) {
		return nil, apperr.Unauthorized()
	}
	if err != nil {
		return nil, err
	}
	user, err := q.GetUser(ctx, row.UserID)
	if err != nil {
		return nil, err
	}
	who := &core.Identity{Client: c, User: user, Session: &row}
	if who.Orgs, err = core.Memberships(ctx, q, user, c.IP); err != nil {
		return nil, err
	}
	policy := core.PolicyOf(who.Orgs)
	// The second factor of a sign-in through SSO is a matter of the identity provider, but only
	// for the organization that has chosen this provider.
	others := who.Orgs
	if row.SsoOrg != nil {
		others = slices.DeleteFunc(slices.Clone(who.Orgs), func(m core.Membership) bool { return m.Org.ID == *row.SsoOrg })
		for i := range who.Orgs {
			m := &who.Orgs[i]
			m.SSORequired = m.PasswordBlocked && m.Org.ID != *row.SsoOrg
		}
	}
	now := s.Now().UnixMilli()
	idle := policy.IdleMinutes > 0 && now-row.LastSeenAt > policy.IdleMinutes*time.Minute.Milliseconds()
	if now >= row.ExpiresAt || idle || user.Status != "active" {
		if err := s.Store.Tx(ctx, func(q *db.Queries) error {
			_, err := q.DeleteSession(ctx, db.DeleteSessionParams{ID: row.ID, UserID: row.UserID})
			return err
		}); err != nil {
			return nil, err
		}
		return nil, apperr.Unauthorized()
	}
	if err := s.mayEnter(ctx, user, who.Orgs); err != nil {
		return nil, err
	}
	who.MFASetupRequired = core.PolicyOf(others).MFA && !user.MfaEnabled && user.PasswordHash != nil
	if ip := c.IP.String(); now-row.LastSeenAt >= touchEvery.Milliseconds() || ip != row.Ip {
		if err := s.Store.Tx(ctx, func(q *db.Queries) error {
			if err := q.TouchSession(ctx, db.TouchSessionParams{LastSeenAt: now, Ip: ip, ID: row.ID}); err != nil {
				return err
			}
			return q.TouchUser(ctx, db.TouchUserParams{LastSeenAt: &now, ID: user.ID})
		}); err != nil {
			return nil, err
		}
		row.LastSeenAt, row.Ip = now, ip
	}
	return who, nil
}

// Token recognizes an API token. It works in one organization with the rights of its
// creator at this moment, narrowed by the scope.
func (s *Service) Token(ctx context.Context, c core.Client, token string) (*core.Identity, error) {
	q := s.Store.Read()
	now := s.Now().UnixMilli()
	row, err := q.GetAPITokenByHash(ctx, db.GetAPITokenByHashParams{Hashes: s.Keys.TokenHashes(token), Now: &now})
	if meta.NotFound(err) {
		return nil, apperr.Unauthorized()
	}
	if err != nil {
		return nil, err
	}
	user, err := q.GetUser(ctx, row.CreatedBy)
	if err != nil {
		return nil, err
	}
	orgs, err := core.Memberships(ctx, q, user, c.IP)
	if err != nil {
		return nil, err
	}
	orgs = slices.DeleteFunc(orgs, func(m core.Membership) bool { return m.Org.ID != row.OrgID })
	if user.Status != "active" || len(orgs) == 0 {
		return nil, apperr.Unauthorized()
	}
	orgs[0].Perms, orgs[0].Scope = orgs[0].Perms.WithScope(row.Scope), row.Scope
	if row.LastUsedAt == nil || now-*row.LastUsedAt >= touchEvery.Milliseconds() || row.LastUsedIp != c.IP.String() {
		if err := s.Store.Tx(ctx, func(q *db.Queries) error {
			return q.TouchAPIToken(ctx, db.TouchAPITokenParams{LastUsedAt: &now, LastUsedIp: c.IP.String(), ID: row.ID})
		}); err != nil {
			return nil, err
		}
	}
	return &core.Identity{Client: c, User: user, Token: &row, Orgs: orgs}, nil
}

// Logout ends the current session.
func (s *Service) Logout(ctx context.Context, who *core.Identity) error {
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		if _, err := q.DeleteSession(ctx, db.DeleteSessionParams{ID: who.Session.ID, UserID: who.User.ID}); err != nil {
			return err
		}
		if err := q.DeletePushOfSession(ctx, db.DeletePushOfSessionParams{SessionID: who.Session.ID, UserID: who.User.ID}); err != nil {
			return err
		}
		return s.Audit(ctx, q, who.Orgs, audit.Entry{Actor: who.Actor(), Action: audit.Logout})
	})
}
