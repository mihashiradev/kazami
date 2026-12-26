package httpapi

import (
	"context"
	"time"

	"github.com/mihashiradev/kazami/internal/service/instance"
	"github.com/mihashiradev/kazami/internal/service/telemetry"
)

type searchTracesIn struct {
	orgPath
	telemetry.TraceQuery
	Order  string     `json:"order,omitempty" enum:"new,slow" description:"New ones first by default. The slow ones have no pages"`
	Before *time.Time `json:"before,omitempty" description:"The value of next of the last page"`
	Limit  int        `json:"limit,omitempty" minimum:"1" maximum:"200" description:"50 by default"`
}

func (a *api) searchTraces(ctx context.Context, c *call, in searchTracesIn) (telemetry.TracePage, error) {
	var before time.Time
	if in.Before != nil {
		before = *in.Before
	}
	return a.Telemetry.SearchTraces(ctx, c.org, in.TraceQuery, in.Order, before, in.Limit)
}

type traceHistogramIn struct {
	orgPath
	telemetry.TraceQuery
	Buckets int `json:"buckets" minimum:"1" maximum:"200"`
}

func (a *api) traceHistogram(ctx context.Context, c *call, in traceHistogramIn) (telemetry.TraceHistogram, error) {
	return a.Telemetry.TraceHistogram(ctx, c.org, in.TraceQuery, in.Buckets)
}

type traceOperationsIn struct {
	orgPath
	telemetry.TraceQuery
}

func (a *api) traceOperations(ctx context.Context, c *call, in traceOperationsIn) (list[telemetry.Operation], error) {
	items, err := a.Telemetry.Operations(ctx, c.org, in.TraceQuery)
	return list[telemetry.Operation]{items}, err
}

type tracePath struct {
	orgPath
	TraceID string `path:"trace" json:"-"`
}

func (a *api) trace(ctx context.Context, c *call, in tracePath) (telemetry.Trace, error) {
	return a.Telemetry.Trace(ctx, c.org, in.TraceID)
}

func (a *api) setModules(ctx context.Context, c *call, in instance.Modules) (none, error) {
	return none{}, a.Instance.SetModules(ctx, c.who, c.org, in)
}

func (a *api) deleteTraces(ctx context.Context, c *call, _ none) (empty, error) {
	return empty{}, a.Instance.DeleteTraces(ctx, c.who, c.org)
}
