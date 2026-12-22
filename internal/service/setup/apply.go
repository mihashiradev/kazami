package setup

import (
	"context"
	"errors"
	"time"

	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/objstore"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/alerts"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/auth"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/dashboards"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

// sealed is a secret ready to be stored, with what may be shown about it.
type sealed struct {
	secret crypto.Secret
	last4  string
	setAt  *int64
}

// Apply writes the whole draft in one transaction. begin is called once the draft is
// valid, with the session of the owner, before any progress. progress gets the names of
// finished tasks: encrypt, org, owner, signin, mail, data, ai.
func (s *Service) Apply(ctx context.Context, c core.Client, in Input, begin func(*auth.NewSession), progress func(task string)) error {
	if s.Configured() {
		return errConfigured()
	}
	p, err := in.validate()
	if err != nil {
		return err
	}
	// The wizard ends signed in, "remembered" on this device.
	orgID, ownerID := id.New(), id.New()
	sess, session := s.auth.Prepare(c, ownerID, true, 0)
	begin(sess)

	now := s.Now()
	ms := now.UnixMilli()
	seal := func(table, column, row, value string) sealed {
		if value == "" {
			return sealed{}
		}
		return sealed{s.Keys.Seal(crypto.AAD(table, column, row), value), crypto.Last4(value), &ms}
	}
	var ssoSecret, mailPassword, storageSecret, aiKey sealed
	aiID := id.New()
	if p.sso != nil {
		ssoSecret = seal("sso_settings", "secret", orgID, p.sso.ClientSecret)
	}
	if p.mail != nil {
		mailPassword = seal("mail_settings", "password", orgID, p.mail.Password)
	}
	if p.storage != nil {
		storageSecret = seal("backup_settings", "secret", "1", p.storage.Secret)
	}
	if p.ai != nil {
		aiKey = seal("ai_providers", "api_key", aiID, p.ai.Key)
	}
	hash := crypto.HashPassword(p.owner.Password)
	progress("encrypt")

	// Reported after the commit: until then nothing is done, and the browser must not hold up the database.
	var done []string
	err = s.Store.Tx(ctx, func(q *db.Queries) error {
		// First of all: a second wizard must fail before it writes anything.
		if n, err := q.MarkConfigured(ctx, db.MarkConfiguredParams{ConfiguredAt: &ms, DefaultTz: p.org.Timezone, UpdatedAt: ms}); err != nil {
			return err
		} else if n == 0 {
			return errConfigured()
		}
		if err := q.DeleteSetupTokens(ctx); err != nil {
			return err
		}
		if err := q.CreateOrg(ctx, db.CreateOrgParams{
			ID: orgID, Slug: p.org.Slug, Name: p.org.Name, Tint: "blue", WeekStart: 1, Timezone: p.org.Timezone, TimeFormat: p.org.TimeFormat,
			ContactEmail: p.owner.Email, CreatedAt: ms, UpdatedAt: ms,
		}); err != nil {
			return err
		}
		done = append(done, "org")

		owner := db.User{ID: ownerID, Email: p.owner.Email, Name: p.owner.Name}
		if err := q.CreateUser(ctx, db.CreateUserParams{
			ID: owner.ID, Email: owner.Email, Name: owner.Name, Lang: p.owner.Lang, Auth: "password",
			PasswordHash: &hash, PasswordChangedAt: &ms, CurrentOrgID: &orgID, CreatedAt: ms, UpdatedAt: ms,
		}); err != nil {
			return err
		}
		if err := q.AddMember(ctx, db.AddMemberParams{OrgID: orgID, UserID: ownerID, RoleID: authz.Owner, JoinedAt: ms}); err != nil {
			return err
		}
		if err := q.CreateSession(ctx, session); err != nil {
			return err
		}
		if err := q.TouchUser(ctx, db.TouchUserParams{LastSeenAt: &ms, ID: ownerID}); err != nil {
			return err
		}
		done = append(done, "owner")

		if err := q.CreateSecuritySettings(ctx, db.CreateSecuritySettingsParams{OrgID: orgID, UpdatedAt: ms}); err != nil {
			return err
		}
		signin := db.CreateSSOSettingsParams{OrgID: orgID, Provider: "keycloak", Jit: true, DefaultRole: p.role, Domains: p.domains, UpdatedAt: ms}
		if p.sso != nil {
			signin.Enabled, signin.Provider, signin.Issuer, signin.ClientID, signin.Jit = true, p.sso.Provider, p.sso.Issuer, p.sso.ClientID, p.jit
			signin.Secret, signin.SecretLast4, signin.SecretSetAt = ssoSecret.secret, ssoSecret.last4, ssoSecret.setAt
		}
		if err := q.CreateSSOSettings(ctx, signin); err != nil {
			return err
		}
		done = append(done, "signin")

		post := db.CreateMailSettingsParams{OrgID: orgID, Port: 587, Security: "starttls", UpdatedAt: ms}
		if p.mail != nil {
			post.Enabled, post.Host, post.Port, post.Security = true, p.mail.Host, int64(p.mail.Port), p.mail.Security
			post.Username, post.FromAddress = p.mail.User, p.mail.From
			post.Password, post.PasswordLast4, post.PasswordSetAt = mailPassword.secret, mailPassword.last4, mailPassword.setAt
		}
		if err := q.CreateMailSettings(ctx, post); err != nil {
			return err
		}
		if p.mail != nil {
			done = append(done, "mail")
		}

		if err := q.CreateRetention(ctx, db.CreateRetentionParams{OrgID: orgID, MetricsDays: p.metrics, LogsDays: p.logs, UpdatedAt: ms}); err != nil {
			return err
		}
		backup := db.UpsertBackupSettingsParams{Timezone: p.org.Timezone, Provider: objstore.AWS, Config: "{}", UpdatedAt: ms}
		if p.storage != nil {
			backup.Enabled, backup.Provider, backup.Config = true, p.storage.Provider, p.storageKV
			backup.Secret, backup.SecretLast4, backup.SecretSetAt = storageSecret.secret, storageSecret.last4, storageSecret.setAt
		}
		if err := q.UpsertBackupSettings(ctx, backup); err != nil {
			return err
		}
		if p.starters {
			lang := i18n.Lang(p.owner.Lang)
			if err := errors.Join(alerts.AddStarters(ctx, q, orgID, lang, p.owner.Name, ms), dashboards.AddStarters(ctx, q, orgID, lang, p.owner.Name, ms)); err != nil {
				return err
			}
		}
		if err := errors.Join(q.SetAlertsReady(ctx, orgID), q.SetDashboardsReady(ctx, orgID)); err != nil {
			return err
		}
		done = append(done, "data")

		ai := db.CreateAISettingsParams{OrgID: orgID, UpdatedAt: ms}
		if p.ai != nil {
			ai.Enabled, ai.ModelProvider, ai.ModelID = true, p.ai.Provider, p.ai.Model
			ai.FastProvider, ai.FastModelID = p.ai.Provider, p.ai.FastModel()
			if err := q.CreateAIProvider(ctx, db.CreateAIProviderParams{
				ID: aiID, OrgID: orgID, Provider: p.ai.Provider, BaseUrl: p.ai.BaseURL, ApiKey: aiKey.secret,
				ApiKeyLast4: aiKey.last4, ApiKeySetAt: aiKey.setAt, AddedBy: &ownerID, UpdatedAt: ms,
			}); err != nil {
				return err
			}
		}
		if err := q.CreateAISettings(ctx, ai); err != nil {
			return err
		}
		if p.ai != nil {
			done = append(done, "ai")
		}
		return audit.Record(ctx, q, now, audit.Entry{
			OrgID: orgID, Actor: core.UserActor(owner, c), Action: audit.SetupDone,
			TargetKind: "org", TargetID: orgID, TargetName: p.org.Name,
		})
	})
	if err != nil {
		return err
	}
	s.configured.Store(true)
	for _, task := range done {
		progress(task)
	}
	s.Log.InfoContext(ctx, "setup is complete", "org", p.org.Slug, "took", time.Since(now).String())
	return nil
}
