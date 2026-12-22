package httpapi

import (
	"context"

	"github.com/mihashiradev/kazami/internal/service/dashboards"
	"github.com/mihashiradev/kazami/internal/service/search"
)

func (a *api) dashboards(ctx context.Context, c *call, _ orgPath) (list[dashboards.Info], error) {
	items, err := a.Dashboards.List(ctx, c.who, c.org)
	return list[dashboards.Info]{items}, err
}

func (a *api) dashboard(ctx context.Context, c *call, in orgItemPath) (dashboards.Dashboard, error) {
	return a.Dashboards.Get(ctx, c.who, c.org, in.ID)
}

type createDashboardIn struct {
	orgPath
	dashboards.Input
}

func (a *api) createDashboard(ctx context.Context, c *call, in createDashboardIn) (dashboards.Dashboard, error) {
	return a.Dashboards.Create(ctx, c.who, c.org, in.Input)
}

type updateDashboardIn struct {
	orgItemPath
	ifMatch
	dashboards.Patch
}

func (a *api) updateDashboard(ctx context.Context, c *call, in updateDashboardIn) (dashboards.Dashboard, error) {
	return a.Dashboards.Update(ctx, c.who, c.org, in.IfMatch, in.ID, in.Patch)
}

func (a *api) deleteDashboard(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.Dashboards.Delete(ctx, c.who, c.org, in.ID)
}

func (a *api) addFavorite(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.Dashboards.SetFavorite(ctx, c.who, c.org, in.ID, true)
}

func (a *api) removeFavorite(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.Dashboards.SetFavorite(ctx, c.who, c.org, in.ID, false)
}

type renderIn struct {
	orgPath
	dashboards.RenderInput
}

func (a *api) renderWidget(ctx context.Context, c *call, in renderIn) (dashboards.Rendered, error) {
	return a.Dashboards.Render(ctx, c.org, in.RenderInput)
}

type searchIn struct {
	orgPath
	Q     string `query:"q" json:"-" description:"Words; without them the answer is what needs attention: silent hosts and alerts"`
	Limit int    `query:"limit" json:"-" description:"How many things of every kind, 6 by default, 20 at most"`
}

func (a *api) search(ctx context.Context, c *call, in searchIn) (list[search.Item], error) {
	items, err := a.Search.Find(ctx, c.who, c.org, in.Q, in.Limit)
	return list[search.Item]{items}, err
}
