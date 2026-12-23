package httpapi

import (
	"context"

	"github.com/mihashiradev/kazami/internal/service/telemetry"
)

func (a *api) savedQueries(ctx context.Context, c *call, _ orgPath) (list[telemetry.SavedQuery], error) {
	items, err := a.Telemetry.SavedQueries(ctx, c.who, c.org)
	return list[telemetry.SavedQuery]{items}, err
}

type saveQueryIn struct {
	orgPath
	telemetry.SavedInput
}

func (a *api) saveQuery(ctx context.Context, c *call, in saveQueryIn) (telemetry.SavedQuery, error) {
	return a.Telemetry.SaveQuery(ctx, c.who, c.org, in.SavedInput)
}

type updateQueryIn struct {
	orgItemPath
	telemetry.SavedInput
}

func (a *api) updateQuery(ctx context.Context, c *call, in updateQueryIn) (telemetry.SavedQuery, error) {
	return a.Telemetry.UpdateQuery(ctx, c.who, c.org, in.ID, in.SavedInput)
}

func (a *api) deleteQuery(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.Telemetry.DeleteQuery(ctx, c.who, c.org, in.ID)
}

func (a *api) logMetrics(ctx context.Context, c *call, _ orgPath) (list[telemetry.LogMetric], error) {
	items, err := a.Telemetry.LogMetrics(ctx, c.org)
	return list[telemetry.LogMetric]{items}, err
}

type createLogMetricIn struct {
	orgPath
	telemetry.LogMetricInput
}

func (a *api) createLogMetric(ctx context.Context, c *call, in createLogMetricIn) (telemetry.LogMetric, error) {
	return a.Telemetry.CreateLogMetric(ctx, c.who, c.org, in.LogMetricInput)
}

func (a *api) deleteLogMetric(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.Telemetry.DeleteLogMetric(ctx, c.who, c.org, in.ID)
}
