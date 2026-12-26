package core

import (
	"context"
	"time"

	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/store/metrics"
)

const day = 24 * time.Hour

// RetentionOf tells the store manager how long the data of a store lives. A store that is not
// in the database belongs to a deleted project.
func RetentionOf(store *meta.Store) func(context.Context, manager.Key) (manager.Keep, error) {
	return func(ctx context.Context, k manager.Key) (manager.Keep, error) {
		var days db.GetProjectRetentionRow
		var err error
		if k.Store == manager.Unbound {
			var r db.OrgRetention
			r, err = store.Read().GetRetention(ctx, k.Org)
			days = db.GetProjectRetentionRow{
				MetricsDays: r.MetricsDays, LogsDays: r.LogsDays, TracesDays: r.TracesDays,
				DownsampleEnabled: r.DownsampleEnabled, DownsampleAfterDays: r.DownsampleAfterDays, DownsampleStep: r.DownsampleStep,
			}
		} else {
			days, err = store.Read().GetProjectRetention(ctx, db.GetProjectRetentionParams{OrgID: k.Org, StoreID: k.Store})
		}
		if meta.NotFound(err) {
			return manager.Keep{}, manager.ErrUnknown
		}
		keep := manager.Keep{Metrics: metrics.Keep{For: time.Duration(days.MetricsDays) * day}, Logs: time.Duration(days.LogsDays) * day, Traces: time.Duration(days.TracesDays) * day}
		// Points that are deleted earlier do not need it.
		if days.DownsampleEnabled && days.DownsampleAfterDays < days.MetricsDays {
			keep.Metrics.Downsample = metrics.Downsample{After: time.Duration(days.DownsampleAfterDays) * day, Step: DownsampleSteps[days.DownsampleStep]}
		}
		return keep, err
	}
}

// DownsampleSteps are the steps to choose from.
var DownsampleSteps = map[string]time.Duration{"5m": 5 * time.Minute, "1h": time.Hour}
