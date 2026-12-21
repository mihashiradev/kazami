package org

import (
	"context"
	"net/http"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

// MaxRetentionDays is the longest retention.
const MaxRetentionDays = 3650

// Retention is how long an organization keeps its data. A project may have its own term.
type Retention struct {
	Version      int64 `json:"version"`
	Metrics      int64 `json:"metrics" description:"Days"`
	Logs         int64 `json:"logs" description:"Days"`
	MetricsBytes int64 `json:"metricsBytes" description:"Space that the metrics of the organization take now"`
	LogsBytes    int64 `json:"logsBytes"`
}

// Retention reads the terms.
func (s *Service) Retention(ctx context.Context, m *core.Membership) (Retention, error) {
	r, err := s.Store.Read().GetRetention(ctx, m.Org.ID)
	if err != nil {
		return Retention{}, err
	}
	metrics, logs, err := s.Stores.Size(manager.Key{Org: m.Org.ID})
	return Retention{r.Version, r.MetricsDays, r.LogsDays, metrics, logs}, err
}

// RetentionPatch changes the terms.
type RetentionPatch struct {
	Metrics *int64 `json:"metrics,omitempty" minimum:"1" maximum:"3650"`
	Logs    *int64 `json:"logs,omitempty" minimum:"1" maximum:"3650"`
	Confirm bool   `json:"confirm,omitempty" description:"Required when a term becomes shorter: older data is deleted"`
}

// SetRetention changes the terms. A shorter one also applies to the data that is already there.
func (s *Service) SetRetention(ctx context.Context, who *core.Identity, m *core.Membership, version int64, in RetentionPatch) (Retention, error) {
	f := apperr.Fields{}
	for name, v := range map[string]*int64{"metrics": in.Metrics, "logs": in.Logs} {
		if v != nil && (*v < 1 || *v > MaxRetentionDays) {
			f.Add(name, "err.range", "min", 1, "max", MaxRetentionDays)
		}
	}
	if err := f.Err(); err != nil {
		return Retention{}, err
	}
	changed := false
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		row, err := q.GetRetention(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		if version != 0 && version != row.Version {
			return apperr.Stale()
		}
		old := row
		diff := map[string]audit.Change{}
		change(diff, "metricsDays", &row.MetricsDays, in.Metrics)
		change(diff, "logsDays", &row.LogsDays, in.Logs)
		if len(diff) == 0 {
			return nil
		}
		if (row.MetricsDays < old.MetricsDays || row.LogsDays < old.LogsDays) && !in.Confirm {
			return confirmRetention()
		}
		changed = true
		if err := q.UpdateRetention(ctx, db.UpdateRetentionParams{
			MetricsDays: row.MetricsDays, LogsDays: row.LogsDays, UpdatedAt: s.Now().UnixMilli(), OrgID: m.Org.ID,
		}); err != nil {
			return err
		}
		return audit.Record(ctx, q, s.Now(), audit.Entry{
			OrgID: m.Org.ID, Actor: who.Actor(), Action: audit.RetentionChanged, TargetKind: "org", TargetID: m.Org.ID, TargetName: m.Org.Name, Diff: diff,
		})
	})
	if err != nil {
		return Retention{}, err
	}
	if changed {
		s.applyRetention(m.Org.ID)
	}
	return s.Retention(ctx, m)
}

func confirmRetention() error {
	return apperr.New(http.StatusUnprocessableEntity, "confirm_required", "err.confirmRetention")
}

func (s *Service) applyRetention(orgID string) {
	s.Go("apply-retention", func(ctx context.Context) error { return s.Stores.Maintain(ctx, orgID) })
}
