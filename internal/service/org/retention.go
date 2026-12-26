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

// MaxTracesDays is the longest term of traces: they are large and soon out of date.
const MaxTracesDays = 90

// Retention is how long an organization keeps its data. A project may have its own term.
type Retention struct {
	Version      int64 `json:"version"`
	Metrics      int64 `json:"metrics" description:"Days"`
	Logs         int64 `json:"logs" description:"Days"`
	Traces       int64 `json:"traces" description:"Days. Projects have no term of their own for traces"`
	MetricsBytes int64 `json:"metricsBytes" description:"Space that the metrics of the organization take now"`
	LogsBytes    int64 `json:"logsBytes"`
	TracesBytes  int64 `json:"tracesBytes"`

	Downsample Downsample `json:"downsample"`
}

// Downsample is how old metrics are thinned out: one point for every step instead of the original
// ones. It needs less space and makes charts of long periods faster.
type Downsample struct {
	Enabled   bool   `json:"enabled"`
	AfterDays int64  `json:"afterDays" minimum:"3" maximum:"3650" description:"How long the original points are kept"`
	Step      string `json:"step" enum:"5m,1h"`
}

// MinDownsampleDays leaves time for late points and for the work itself.
const MinDownsampleDays = 3

// Retention reads the terms.
func (s *Service) Retention(ctx context.Context, m *core.Membership) (Retention, error) {
	r, err := s.Store.Read().GetRetention(ctx, m.Org.ID)
	if err != nil {
		return Retention{}, err
	}
	size, err := s.Stores.Size(manager.Key{Org: m.Org.ID})
	return Retention{r.Version, r.MetricsDays, r.LogsDays, r.TracesDays, size.Metrics, size.Logs, size.Traces, Downsample{r.DownsampleEnabled, r.DownsampleAfterDays, r.DownsampleStep}}, err
}

// RetentionPatch changes the terms.
type RetentionPatch struct {
	Metrics *int64 `json:"metrics,omitempty" minimum:"1" maximum:"3650"`
	Logs    *int64 `json:"logs,omitempty" minimum:"1" maximum:"3650"`
	Traces  *int64 `json:"traces,omitempty" minimum:"1" maximum:"90"`
	Confirm bool   `json:"confirm,omitempty" description:"Required when a term becomes shorter or downsampling begins: older data is deleted"`

	Downsample *DownsamplePatch `json:"downsample,omitempty"`
}

// DownsamplePatch changes downsampling.
type DownsamplePatch struct {
	Enabled   *bool   `json:"enabled,omitempty"`
	AfterDays *int64  `json:"afterDays,omitempty" minimum:"3" maximum:"3650"`
	Step      *string `json:"step,omitempty" enum:"5m,1h"`
}

// shorter tells whether a term is shorter than it was.
func shorter(old, next db.OrgRetention) bool {
	return next.MetricsDays < old.MetricsDays || next.LogsDays < old.LogsDays || next.TracesDays < old.TracesDays
}

// losesPoints tells whether original points that exist now may be deleted.
func losesPoints(old, next db.OrgRetention) bool {
	if shorter(old, next) {
		return true
	}
	return next.DownsampleEnabled && next.DownsampleAfterDays < next.MetricsDays &&
		(!old.DownsampleEnabled || next.DownsampleAfterDays < old.DownsampleAfterDays)
}

// SetRetention changes the terms. A shorter one also applies to the data that is already there.
func (s *Service) SetRetention(ctx context.Context, who *core.Identity, m *core.Membership, version int64, in RetentionPatch) (Retention, error) {
	f := apperr.Fields{}
	for name, v := range map[string]*int64{"metrics": in.Metrics, "logs": in.Logs} {
		if v != nil && (*v < 1 || *v > MaxRetentionDays) {
			f.Add(name, "err.range", "min", 1, "max", MaxRetentionDays)
		}
	}
	if in.Traces != nil && (*in.Traces < 1 || *in.Traces > MaxTracesDays) {
		f.Add("traces", "err.range", "min", 1, "max", MaxTracesDays)
	}
	d := DownsamplePatch{}
	if in.Downsample != nil {
		d = *in.Downsample
	}
	if d.AfterDays != nil && (*d.AfterDays < MinDownsampleDays || *d.AfterDays > MaxRetentionDays) {
		f.Add("downsample.afterDays", "err.range", "min", MinDownsampleDays, "max", MaxRetentionDays)
	}
	if d.Step != nil && core.DownsampleSteps[*d.Step] == 0 {
		f.Add("downsample.step", "err.value")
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
		change(diff, "tracesDays", &row.TracesDays, in.Traces)
		change(diff, "downsample", &row.DownsampleEnabled, d.Enabled)
		change(diff, "downsampleAfterDays", &row.DownsampleAfterDays, d.AfterDays)
		change(diff, "downsampleStep", &row.DownsampleStep, d.Step)
		if len(diff) == 0 {
			return nil
		}
		if losesPoints(old, row) && !in.Confirm {
			if !shorter(old, row) {
				return apperr.New(http.StatusUnprocessableEntity, "confirm_required", "err.confirmDownsample")
			}
			return confirmRetention()
		}
		changed = true
		if err := q.UpdateRetention(ctx, db.UpdateRetentionParams{
			MetricsDays: row.MetricsDays, LogsDays: row.LogsDays, TracesDays: row.TracesDays, DownsampleEnabled: row.DownsampleEnabled,
			DownsampleAfterDays: row.DownsampleAfterDays, DownsampleStep: row.DownsampleStep, UpdatedAt: s.Now().UnixMilli(), OrgID: m.Org.ID,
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
