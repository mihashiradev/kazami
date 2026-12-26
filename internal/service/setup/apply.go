package setup

import (
	"context"
	"errors"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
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
	"github.com/mihashiradev/kazami/internal/service/org"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

// How long data is kept until the owner decides otherwise, days.
const (
	metricsDays = 30
	logsDays    = 14
	tracesDays  = 7
)

// Apply writes the whole draft in one transaction. begin is called once the draft is
// valid, with the session of the owner, before any progress. progress gets the names of
// finished tasks: org, owner, data and agent.
func (s *Service) Apply(ctx context.Context, c core.Client, in Input, begin func(*auth.NewSession), progress func(task string)) error {
	if s.Configured() {
		return errConfigured()
	}
	if err := in.normalize(); err != nil {
		return err
	}
	traces, checks := in.Traces == nil || *in.Traces, in.Checks == nil || *in.Checks
	clusters := in.Clusters != nil && *in.Clusters
	// The wizard ends signed in, "remembered" on this device.
	orgID, ownerID := id.New(), id.New()
	sess, session := s.auth.Prepare(c, ownerID, true, 0)
	begin(sess)

	now := s.Now()
	ms := now.UnixMilli()
	hash := crypto.HashPassword(in.Owner.Password)

	// Reported after the commit: until then nothing is done, and the browser must not hold up the database.
	var done []string
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		// First of all: a second wizard must fail before it writes anything.
		if n, err := q.MarkConfigured(ctx, db.MarkConfiguredParams{ConfiguredAt: &ms, DefaultTz: in.Org.Timezone, Traces: traces, Checks: checks, Clusters: clusters, UpdatedAt: ms}); err != nil {
			return err
		} else if n == 0 {
			return errConfigured()
		}
		if err := q.DeleteSetupTokens(ctx); err != nil {
			return err
		}
		if err := q.CreateOrg(ctx, db.CreateOrgParams{
			ID: orgID, Slug: in.Org.Slug, Name: in.Org.Name, Tint: "blue", WeekStart: 1, Timezone: in.Org.Timezone, TimeFormat: in.Org.TimeFormat,
			ContactEmail: in.Owner.Email, Workloads: org.WorkloadServices, CreatedAt: ms, UpdatedAt: ms,
		}); err != nil {
			return err
		}
		done = append(done, "org")

		owner := db.User{ID: ownerID, Email: in.Owner.Email, Name: in.Owner.Name}
		if err := q.CreateUser(ctx, db.CreateUserParams{
			ID: owner.ID, Email: owner.Email, Name: owner.Name, Lang: in.Owner.Lang, Auth: "password",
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
		signin := db.CreateSSOSettingsParams{OrgID: orgID, Provider: "keycloak", Jit: true, DefaultRole: authz.Viewer, Domains: "[]", UpdatedAt: ms}
		if err := q.CreateSSOSettings(ctx, signin); err != nil {
			return err
		}
		post := db.CreateMailSettingsParams{OrgID: orgID, Port: 587, Security: "starttls", UpdatedAt: ms}
		if err := q.CreateMailSettings(ctx, post); err != nil {
			return err
		}
		if err := q.CreateRetention(ctx, db.CreateRetentionParams{OrgID: orgID, MetricsDays: metricsDays, LogsDays: logsDays, TracesDays: tracesDays, UpdatedAt: ms}); err != nil {
			return err
		}
		backup := db.UpsertBackupSettingsParams{Timezone: in.Org.Timezone, Provider: objstore.AWS, Config: "{}", UpdatedAt: ms}
		if err := q.UpsertBackupSettings(ctx, backup); err != nil {
			return err
		}
		lang := i18n.Lang(in.Owner.Lang)
		if err := errors.Join(alerts.AddStarters(ctx, q, orgID, lang, in.Owner.Name, ms), dashboards.AddStarters(ctx, q, orgID, lang, in.Owner.Name, ms)); err != nil {
			return err
		}
		if err := errors.Join(q.SetAlertsReady(ctx, orgID), q.SetDashboardsReady(ctx, orgID)); err != nil {
			return err
		}
		if err := q.CreateAISettings(ctx, db.CreateAISettingsParams{OrgID: orgID, UpdatedAt: ms}); err != nil {
			return err
		}
		done = append(done, "data")

		if s.AgentToken != "" {
			if err := q.CreateIngestKey(ctx, db.CreateIngestKeyParams{
				ID: id.New(), OrgID: orgID, Kind: "agent", Name: i18n.T(lang, apperr.Msg{Key: "setup.agentKey"}), Prefix: crypto.TokenPrefix(s.AgentToken),
				TokenHash: s.Keys.HashToken(s.AgentToken), KeyID: s.Keys.ID(), CreatedBy: &ownerID, CreatedAt: ms,
			}); err != nil {
				return err
			}
			done = append(done, "agent")
		}
		return audit.Record(ctx, q, now, audit.Entry{
			OrgID: orgID, Actor: core.UserActor(owner, c), Action: audit.SetupDone,
			TargetKind: "org", TargetID: orgID, TargetName: in.Org.Name,
		})
	})
	if err != nil {
		return err
	}
	s.Traces.Set(traces)
	s.Checks.Set(checks)
	s.Clusters.Set(clusters)
	s.configured.Store(true)
	for _, task := range done {
		progress(task)
	}
	s.Log.InfoContext(ctx, "setup is complete", "org", in.Org.Slug, "took", time.Since(now).String())
	return nil
}
