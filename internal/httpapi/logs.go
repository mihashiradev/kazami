package httpapi

import (
	"context"
	"time"

	"github.com/mihashiradev/kazami/internal/service/telemetry"
	"github.com/mihashiradev/kazami/internal/store/logs"
)

const (
	// tailRate is how many lines a second a page gets; nobody reads faster.
	tailRate  = 50
	tailFlush = 200 * time.Millisecond
)

type searchLogsIn struct {
	orgPath
	telemetry.LogQuery
	Limit int `json:"limit,omitempty" minimum:"1" maximum:"1000" description:"200 by default"`
}

func (a *api) searchLogs(ctx context.Context, c *call, in searchLogsIn) (telemetry.LogPage, error) {
	return a.Telemetry.SearchLogs(ctx, c.org, in.LogQuery, in.Limit)
}

type logHistogramIn struct {
	orgPath
	telemetry.LogQuery
	Buckets int `json:"buckets" minimum:"1" maximum:"200"`
}

func (a *api) logHistogram(ctx context.Context, c *call, in logHistogramIn) (telemetry.LogHistogram, error) {
	return a.Telemetry.LogHistogram(ctx, c.org, in.LogQuery, in.Buckets)
}

type logFacetsIn struct {
	orgPath
	telemetry.LogQuery
}

func (a *api) logFacets(ctx context.Context, c *call, in logFacetsIn) (telemetry.LogFacets, error) {
	return a.Telemetry.LogFacets(ctx, c.org, in.LogQuery)
}

type logSourceIn struct {
	orgPath
	Type string `query:"type" json:"-" enum:"container,system,service,file,cluster"`
	Host string `query:"host" json:"-"`
	Name string `query:"name" json:"-"`
}

func (in logSourceIn) source() logs.Source {
	return logs.Source{Type: in.Type, Host: in.Host, Name: in.Name}
}

type logContextIn struct {
	logSourceIn
	Project string `query:"project" json:"-" description:"Of the line, empty if there is none"`
	ID      string `query:"id" json:"-"`
	Time    string `query:"time" json:"-"`
	Around  int    `query:"n" json:"-" description:"Lines on each side, 12 by default"`
}

func (a *api) logContext(ctx context.Context, c *call, in logContextIn) (list[telemetry.LogLine], error) {
	items, err := a.Telemetry.LogContext(ctx, c.org, in.Project, in.source(), in.ID, in.Time, in.Around)
	return list[telemetry.LogLine]{items}, err
}

type tailEvent struct {
	Lines   []telemetry.LogLine `json:"lines"`
	Dropped int64               `json:"dropped" description:"Lines that are not shown because there are too many; the search finds them"`
}

// tailLogs sends new lines of a source. The first event is empty: it means that the watch has
// begun.
func (a *api) tailLogs(ctx context.Context, c *call, in logSourceIn) error {
	watch, stop, err := a.Telemetry.WatchLogs(ctx, c.org, a.Ingest.Tail, in.source())
	if err != nil {
		return err
	}
	defer stop()
	send := openEvents(c)
	none := func() tailEvent { return tailEvent{Lines: []telemetry.LogLine{}} }
	if !send(eventText(none())) {
		return nil
	}
	ping, flush, life := time.NewTicker(eventsPing), time.NewTicker(tailFlush), time.NewTimer(eventsLife)
	defer ping.Stop()
	defer flush.Stop()
	defer life.Stop()
	next, budget := none(), float64(tailRate)
	for ok := true; ok; {
		select {
		case <-ctx.Done():
			return nil
		case <-life.C:
			return nil
		case <-ping.C:
			ok = send(eventAlive)
		case <-flush.C:
			budget = min(tailRate, budget+tailRate*tailFlush.Seconds())
			next.Dropped += watch.Missed()
			if len(next.Lines) > 0 || next.Dropped > 0 {
				ok = send(eventText(next))
				next = none()
			}
		case lines, open := <-watch.C:
			if !open {
				return nil
			}
			// The newest lines of a burst matter most.
			if room := int(budget); len(lines) > room {
				next.Dropped += int64(len(lines) - room)
				lines = lines[len(lines)-room:]
			}
			budget -= float64(len(lines))
			for _, l := range lines {
				next.Lines = append(next.Lines, telemetry.Watched(l))
			}
		}
	}
	return nil // the page is closed
}

type logStatsIn struct {
	orgPath
	telemetry.LogQuery
	UTCOffset int `json:"utcOffset,omitempty" minimum:"-840" maximum:"840" description:"The clock of the reader in minutes from UTC, so that days begin at their midnight"`
}

func (a *api) logStats(ctx context.Context, c *call, in logStatsIn) (telemetry.LogStats, error) {
	return a.Telemetry.LogStats(ctx, c.org, in.LogQuery, in.UTCOffset)
}

func (a *api) logFields(ctx context.Context, c *call, in logFacetsIn) (list[telemetry.LogField], error) {
	items, err := a.Telemetry.LogFields(ctx, c.org, in.LogQuery)
	return list[telemetry.LogField]{items}, err
}

func (a *api) logPatterns(ctx context.Context, c *call, _ orgPath) (list[telemetry.LogPattern], error) {
	items, err := a.Telemetry.LogPatterns(ctx, c.org)
	return list[telemetry.LogPattern]{items}, err
}

type createPatternIn struct {
	orgPath
	telemetry.PatternInput
}

func (a *api) createLogPattern(ctx context.Context, c *call, in createPatternIn) (telemetry.LogPattern, error) {
	return a.Telemetry.CreateLogPattern(ctx, c.who, c.org, in.PatternInput)
}

type updatePatternIn struct {
	orgItemPath
	Pattern string `json:"pattern" maxLength:"1000"`
}

func (a *api) updateLogPattern(ctx context.Context, c *call, in updatePatternIn) (telemetry.LogPattern, error) {
	return a.Telemetry.UpdateLogPattern(ctx, c.who, c.org, in.ID, in.Pattern)
}

func (a *api) deleteLogPattern(ctx context.Context, c *call, in orgItemPath) (empty, error) {
	return empty{}, a.Telemetry.DeleteLogPattern(ctx, c.who, c.org, in.ID)
}
