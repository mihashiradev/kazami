package httpapi

import (
	"context"

	"github.com/mihashiradev/kazami/internal/ingest"
	"github.com/mihashiradev/kazami/internal/service/sources"
)

func (a *api) sourceList(ctx context.Context, c *call, _ orgPath) (list[sources.Source], error) {
	items, err := a.Sources.Sources(ctx, c.org)
	return list[sources.Source]{items}, err
}

func (a *api) sourceOne(ctx context.Context, c *call, in orgItemPath) (sources.Source, error) {
	return a.Sources.GetSource(ctx, c.org, in.ID)
}

type familiesOut struct {
	Items []sources.Family `json:"items"`
	Cut   bool             `json:"cut" description:"The source has more series than the hub looked through"`
}

func (a *api) sourceFamilies(ctx context.Context, c *call, in orgItemPath) (familiesOut, error) {
	items, cut, err := a.Sources.Families(ctx, c.org, in.ID)
	return familiesOut{items, cut}, err
}

type addSourceIn struct {
	orgPath
	sources.SourceInput
}

func (a *api) addSource(ctx context.Context, c *call, in addSourceIn) (sources.Source, error) {
	return a.Sources.AddSource(ctx, c.who, c.org, in.SourceInput)
}

type updateSourceIn struct {
	orgItemPath
	ifMatch
	sources.Patch
}

func (a *api) updateSource(ctx context.Context, c *call, in updateSourceIn) (sources.Source, error) {
	return a.Sources.UpdateSource(ctx, c.who, c.org, in.IfMatch, in.ID, in.Patch)
}

func (a *api) rejectSource(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.Sources.Reject(ctx, c.who, c.org, in.ID)
}

func (a *api) restoreSources(ctx context.Context, c *call, _ orgPath) (empty, error) {
	return empty{}, a.Sources.RestoreRejected(ctx, c.who, c.org)
}

func (a *api) removeSource(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.Sources.RemoveSource(ctx, c.who, c.org, in.ID)
}

func (a *api) scrapeSource(ctx context.Context, c *call, in orgItemPath) (ingest.ScrapeResult, error) {
	return a.Sources.Scrape(ctx, c.org, c.client.Lang, in.ID)
}

type checkTargetIn struct {
	orgPath
	sources.CheckInput
}

func (a *api) checkTarget(ctx context.Context, c *call, in checkTargetIn) (ingest.ScrapeResult, error) {
	return a.Sources.Check(ctx, c.org, c.client.Lang, in.CheckInput)
}

func (a *api) sourceSettings(ctx context.Context, c *call, _ orgPath) (sources.Settings, error) {
	return a.Sources.GetSettings(ctx, c.org)
}

type sourceSettingsIn struct {
	orgPath
	SyslogUnknown bool `json:"syslogUnknown"`
}

func (a *api) setSourceSettings(ctx context.Context, c *call, in sourceSettingsIn) (sources.Settings, error) {
	return a.Sources.SetSyslogUnknown(ctx, c.who, c.org, in.SyslogUnknown)
}
