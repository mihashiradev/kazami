package httpapi

import (
	"context"

	"github.com/mihashiradev/kazami/internal/service/hosts"
	"github.com/mihashiradev/kazami/internal/service/org"
	"github.com/mihashiradev/kazami/internal/service/sources"
	"github.com/mihashiradev/kazami/internal/service/telemetry"
)

// ——— Ingest keys ———

func (a *api) ingestKeys(ctx context.Context, c *call, _ orgPath) (list[sources.Key], error) {
	items, err := a.Sources.Keys(ctx, c.org)
	return list[sources.Key]{items}, err
}

type createIngestKeyIn struct {
	orgPath
	sources.Input
}

func (a *api) createIngestKey(ctx context.Context, c *call, in createIngestKeyIn) (sources.NewKey, error) {
	return a.Sources.Create(ctx, c.who, c.org, in.Input)
}

func (a *api) revokeIngestKey(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.Sources.Revoke(ctx, c.who, c.org, in.ID)
}

func (a *api) deleteIngestKey(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.Sources.Delete(ctx, c.who, c.org, in.ID)
}

func (a *api) firstSeen(ctx context.Context, c *call, in orgItemPath) (sources.FirstSeen, error) {
	return a.Sources.FirstSeen(ctx, c.org, in.ID)
}

// ——— Hosts ———

func (a *api) hosts(ctx context.Context, c *call, _ orgPath) (list[hosts.Host], error) {
	items, err := a.Hosts.List(ctx, c.org)
	return list[hosts.Host]{items}, err
}

func (a *api) removeHost(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	err := a.Hosts.Remove(ctx, c.who, c.org, in.ID)
	if err == nil {
		a.Ingest.Forget(c.org.Org.ID)
	}
	return empty{}, err
}

// ——— Queries ———

type queryIn struct {
	Query string `query:"query" json:"-" description:"PromQL"`
	Time  string `query:"time" json:"-" description:"Unix seconds or RFC 3339, now by default"`
}

func (a *api) query(ctx context.Context, c *call, in queryIn) (telemetry.Answer, error) {
	return a.Telemetry.Instant(ctx, c.org, in.Query, in.Time)
}

type orgQueryIn struct {
	orgPath
	queryIn
}

func (a *api) orgQuery(ctx context.Context, c *call, in orgQueryIn) (telemetry.Answer, error) {
	return a.query(ctx, c, in.queryIn)
}

type queryRangeIn struct {
	Query string `query:"query" json:"-" description:"PromQL"`
	Start string `query:"start" json:"-" description:"Unix seconds or RFC 3339, an hour before the end by default"`
	End   string `query:"end" json:"-" description:"Now by default"`
	Step  string `query:"step" json:"-" description:"Seconds or a duration like 30s"`
}

func (a *api) queryRange(ctx context.Context, c *call, in queryRangeIn) (telemetry.Answer, error) {
	return a.Telemetry.Range(ctx, c.org, in.Query, in.Start, in.End, in.Step)
}

type orgQueryRangeIn struct {
	orgPath
	queryRangeIn
}

func (a *api) orgQueryRange(ctx context.Context, c *call, in orgQueryRangeIn) (telemetry.Answer, error) {
	return a.queryRange(ctx, c, in.queryRangeIn)
}

type matchIn struct {
	orgPath
	Match []string `query:"match[]" json:"-" description:"Selectors like up{job=\"api\"}"`
	Start string   `query:"start" json:"-" description:"Unix seconds or RFC 3339, an hour before the end by default"`
	End   string   `query:"end" json:"-" description:"Now by default"`
	Limit int      `query:"limit" json:"-"`
}

func (in matchIn) list() telemetry.List {
	return telemetry.List{Match: in.Match, Start: in.Start, End: in.End, Limit: in.Limit}
}

type catalogOut struct {
	Items     []telemetry.Metric `json:"items"`
	Truncated bool               `json:"truncated" description:"There are more metrics than fit into the answer"`
}

func (a *api) catalog(ctx context.Context, c *call, in matchIn) (catalogOut, error) {
	items, cut, err := a.Telemetry.Catalog(ctx, c.org, in.list())
	return catalogOut{items, cut}, err
}

// promList is a list in the format of Prometheus.
type promList struct {
	Status    string   `json:"status" enum:"success"`
	Data      []string `json:"data"`
	Truncated bool     `json:"truncated"`
}

type seriesOut struct {
	Status    string              `json:"status" enum:"success"`
	Data      []map[string]string `json:"data"`
	Truncated bool                `json:"truncated"`
}

func (a *api) series(ctx context.Context, c *call, in matchIn) (seriesOut, error) {
	data, cut, err := a.Telemetry.Series(ctx, c.org, in.list())
	return seriesOut{"success", data, cut}, err
}

func (a *api) labelNames(ctx context.Context, c *call, in matchIn) (promList, error) {
	data, err := a.Telemetry.Labels(ctx, c.org, in.list())
	return promList{"success", data, false}, err
}

type labelIn struct {
	matchIn
	Name string `path:"name" json:"-"`
}

func (a *api) labelValues(ctx context.Context, c *call, in labelIn) (promList, error) {
	data, cut, err := a.Telemetry.LabelValues(ctx, c.org, in.Name, in.list())
	return promList{"success", data, cut}, err
}

type metadataIn struct {
	orgPath
	Metric string `query:"metric" json:"-" description:"One metric, all of them by default"`
}

type metadataOut struct {
	Status string                             `json:"status" enum:"success"`
	Data   map[string][]telemetry.Description `json:"data"`
}

func (a *api) metadata(ctx context.Context, c *call, in metadataIn) (metadataOut, error) {
	data, err := a.Telemetry.Metadata(ctx, c.org, in.Metric)
	return metadataOut{"success", data}, err
}

type exprIn struct {
	orgPath
	Query string `query:"query" json:"-" description:"PromQL"`
}

type formatOut struct {
	Status string `json:"status" enum:"success"`
	Data   string `json:"data"`
}

func (a *api) formatQuery(_ context.Context, _ *call, in exprIn) (formatOut, error) {
	p, err := a.Telemetry.Check(in.Query)
	return formatOut{"success", p.Text}, err
}

type parseOut struct {
	Status string           `json:"status" enum:"success"`
	Data   telemetry.Parsed `json:"data"`
}

func (a *api) parseQuery(_ context.Context, _ *call, in exprIn) (parseOut, error) {
	p, err := a.Telemetry.Check(in.Query)
	return parseOut{"success", p}, err
}

// ——— Volume and retention ———

func (a *api) usage(ctx context.Context, c *call, in orgItemPath) (telemetry.Usage, error) {
	return a.Telemetry.Usage(ctx, c.org, in.ID)
}

func (a *api) retention(ctx context.Context, c *call, _ orgPath) (org.Retention, error) {
	return a.Org.Retention(ctx, c.org)
}

type setRetentionIn struct {
	orgPath
	ifMatch
	org.RetentionPatch
}

func (a *api) setRetention(ctx context.Context, c *call, in setRetentionIn) (org.Retention, error) {
	return a.Org.SetRetention(ctx, c.who, c.org, in.IfMatch, in.RetentionPatch)
}
