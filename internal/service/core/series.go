package core

import (
	"context"

	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
)

// EndSeries finishes the metrics of something that is moved to another project or removed. Without
// it queries would count the thing twice for five minutes. A failure costs only that, so it is logged.
func (c *Core) EndSeries(ctx context.Context, org string, project *string, label, value string) {
	k := manager.Key{Org: org, Store: manager.Unbound}
	if project != nil {
		p, err := c.Store.Read().GetProject(ctx, db.GetProjectParams{OrgID: org, ID: *project})
		if err != nil {
			c.Log.WarnContext(ctx, "cannot finish old series", "error", err)
			return
		}
		k.Store = p.StoreID
	}
	if err := c.Stores.End(ctx, k, label, value); err != nil {
		c.Log.WarnContext(ctx, "cannot finish old series", "error", err)
	}
}
