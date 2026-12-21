package core

import (
	"context"
	"time"

	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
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
			days = db.GetProjectRetentionRow{MetricsDays: r.MetricsDays, LogsDays: r.LogsDays}
		} else {
			days, err = store.Read().GetProjectRetention(ctx, db.GetProjectRetentionParams{OrgID: k.Org, StoreID: k.Store})
		}
		if meta.NotFound(err) {
			return manager.Keep{}, manager.ErrUnknown
		}
		return manager.Keep{Metrics: time.Duration(days.MetricsDays) * day, Logs: time.Duration(days.LogsDays) * day}, err
	}
}
