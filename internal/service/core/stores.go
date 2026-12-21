package core

import (
	"context"
	"time"

	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

const day = 24 * time.Hour

// RetentionOf tells the store manager how long the metrics of a store live. A store that is not
// in the database belongs to a deleted project.
func RetentionOf(store *meta.Store) func(context.Context, manager.Key) (time.Duration, error) {
	return func(ctx context.Context, k manager.Key) (time.Duration, error) {
		var days int64
		var err error
		if k.Store == manager.Unbound {
			var r db.OrgRetention
			r, err = store.Read().GetRetention(ctx, k.Org)
			days = r.MetricsDays
		} else {
			days, err = store.Read().GetProjectRetention(ctx, db.GetProjectRetentionParams{OrgID: k.Org, StoreID: k.Store})
		}
		if meta.NotFound(err) {
			return 0, manager.ErrUnknown
		}
		return time.Duration(days) * day, err
	}
}
