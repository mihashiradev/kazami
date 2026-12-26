package httpapi

import (
	"context"
	"encoding/json"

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
	dashboards.DashboardInput
}

func (a *api) createDashboard(ctx context.Context, c *call, in createDashboardIn) (dashboards.Dashboard, error) {
	return a.Dashboards.Create(ctx, c.who, c.org, in.DashboardInput)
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

// dashboardFile makes an endpoint that answers with a file of dashboards.
func dashboardFile[In any](fn func(ctx context.Context, c *call, in In) error) endpoint {
	e := file("application/json", fn)
	e.out = dashboards.DashboardFile{}
	return e
}

// sendDashboards writes a file as people keep it in Git: a line for every field.
func (a *api) sendDashboards(ctx context.Context, c *call, dashboardID string) error {
	f, err := a.Dashboards.Export(ctx, c.org, dashboardID)
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	h := c.w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Content-Disposition", `attachment; filename="kazami-dashboards.json"`)
	h.Set("Cache-Control", "no-store")
	_, _ = c.w.Write(append(raw, '\n')) // the client is gone, nothing to do
	return nil
}

func (a *api) exportDashboards(ctx context.Context, c *call, _ orgPath) error {
	return a.sendDashboards(ctx, c, "")
}

func (a *api) exportDashboard(ctx context.Context, c *call, in orgItemPath) error {
	return a.sendDashboards(ctx, c, in.ID)
}

type dashboardValuesIn struct {
	orgPath
	dashboards.ValuesInput
}

func (a *api) dashboardValues(ctx context.Context, c *call, in dashboardValuesIn) (dashboards.Values, error) {
	return a.Dashboards.Values(ctx, c.org, in.ValuesInput)
}

type importDashboardsIn struct {
	orgPath
	dashboards.ImportInput
}

func (a *api) importDashboards(ctx context.Context, c *call, in importDashboardsIn) (dashboards.DashboardImport, error) {
	return a.Dashboards.Import(ctx, c.who, c.org, in.ImportInput)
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
