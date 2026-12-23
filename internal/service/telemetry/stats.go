package telemetry

import (
	"cmp"
	"context"
	"math"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/logs"
)

// LogFunction is a column with numbers.
type LogFunction struct {
	Name  string `json:"name" description:"As in the query: p95(duration_ms)"`
	Fn    string `json:"fn" description:"count, uniq, sum, avg, min, max or p1…p99"`
	Field string `json:"field" description:"Empty if lines are counted"`
	Unit  string `json:"unit" enum:"none,seconds,bytes,percent"`
}

// LogGroup is a row of an answer.
type LogGroup struct {
	By     []string     `json:"by" description:"Values of the fields"`
	Values [][]*float64 `json:"values" description:"For every function: its values by step of time, one value if there are no steps; null if there is nothing to count"`
}

// LogStats is what has been counted.
type LogStats struct {
	Steps     string        `json:"steps" description:"The steps of the query in their usual form"`
	From      time.Time     `json:"from" description:"The start of the first step"`
	StepMs    int64         `json:"stepMs" description:"0 if the period is not divided"`
	By        []string      `json:"by" description:"Fields that the lines are grouped by"`
	Functions []LogFunction `json:"functions"`
	Groups    []LogGroup    `json:"groups"`
	More      bool          `json:"more" description:"There are more groups than here"`
	Warnings  []Warning     `json:"warnings"`
}

var (
	reMillis  = regexp.MustCompile(`(?:(?:^|[_.\-])(?:ms|millis|milliseconds)|[a-z]M(?:s|illis))$`)
	reSeconds = regexp.MustCompile(`(?:^|[_.\-])(?:s|sec|secs|seconds)$`)
	reBytes   = regexp.MustCompile(`(?:(?:^|[_.\-])bytes|[a-z]Bytes)$`)
	rePercent = regexp.MustCompile(`(?:^|[_.\-])(?:percent|pct)$`)
)

// logUnit tells the unit of a function and how to turn its values into this unit.
func logUnit(c logs.Call, found string) (unit string, scale float64) {
	switch {
	case c.Fn == logs.Count || c.Fn == logs.Uniq:
		return "none", 1
	case found == logs.Nanos:
		return "seconds", 1e-9
	case found == logs.Bytes, reBytes.MatchString(c.Field):
		return "bytes", 1
	case reMillis.MatchString(c.Field):
		return "seconds", 1e-3
	case reSeconds.MatchString(c.Field):
		return "seconds", 1
	case rePercent.MatchString(c.Field):
		return "percent", 1
	}
	return "none", 1
}

// LogStats counts lines. utcOffset is the clock of the reader in minutes from UTC: days begin at
// their midnight.
func (s *Service) LogStats(ctx context.Context, m *core.Membership, in LogQuery, utcOffset int) (LogStats, error) {
	if utcOffset < -14*60 || utcOffset > 14*60 {
		return LogStats{}, apperr.Field("utcOffset", "err.value")
	}
	q, err := s.search(ctx, m, in, false)
	if err != nil {
		return LogStats{}, err
	}
	defer q.release()
	what := q.filter.Expr.Stats
	if what == nil {
		return LogStats{}, logError(&logs.StepError{Kind: logs.StepCount})
	}
	if err := what.Check(); err != nil {
		return LogStats{}, logError(err)
	}
	step, start, err := what.Step(in.From, in.To, time.Duration(utcOffset)*time.Minute)
	if err != nil {
		return LogStats{}, logError(err)
	}
	parts := make([]logs.Shard, len(q.stores))
	for i, st := range q.stores {
		parts[i] = logs.Shard{Store: st.Store, Project: cmp.Or(st.project, noProject), Patterns: st.patterns}
	}
	found, err := s.logs.Stats(ctx, parts, q.filter, step, start)
	if err != nil {
		return LogStats{}, logError(err)
	}
	out := LogStats{
		Steps: what.String(), From: start, StepMs: step.Milliseconds(), By: append([]string{}, what.By...), Functions: make([]LogFunction, len(what.Calls)),
		Groups: []LogGroup{}, More: found.More, Warnings: q.warnings,
	}
	points, scales := 1, make([]float64, len(what.Calls))
	if step > 0 {
		points = int(in.To.Sub(start)/step) + 1
	}
	for i, c := range what.Calls {
		f := LogFunction{Name: c.String(), Fn: c.Fn, Field: c.Field}
		unit := ""
		if i < len(found.Units) {
			unit = found.Units[i]
		}
		f.Unit, scales[i] = logUnit(c, unit)
		out.Functions[i] = f
	}
	for _, row := range found.Rows {
		if n := len(out.Groups); n == 0 || step == 0 || !slices.Equal(out.Groups[n-1].By, row.By) {
			out.Groups = append(out.Groups, emptyGroup(what.Calls, row.By, points))
		}
		at := 0
		if step > 0 {
			at = int(row.Time.Sub(start) / step)
		}
		if at < 0 || at >= points {
			continue
		}
		for i, v := range row.Values {
			if v *= scales[i]; !math.IsNaN(v) && !math.IsInf(v, 0) {
				out.Groups[len(out.Groups)-1].Values[i][at] = &v
			}
		}
	}
	return out, nil
}

// emptyGroup has zeros where no line means zero lines.
func emptyGroup(calls []logs.Call, by []string, points int) LogGroup {
	g := LogGroup{By: append([]string{}, by...), Values: make([][]*float64, len(calls))}
	for i, c := range calls {
		g.Values[i] = make([]*float64, points)
		if c.Fn == logs.Count || c.Fn == logs.Uniq {
			for k := range g.Values[i] {
				g.Values[i][k] = new(float64)
			}
		}
	}
	return g
}

// LogField is a field that lines can be filtered and counted by.
type LogField struct {
	Name    string `json:"name" description:"As it is written in a query; @ means that a usual field has the same name"`
	From    string `json:"from" enum:"attribute,text,pattern"`
	Number  bool   `json:"number" description:"All values are numbers, durations or sizes"`
	Example string `json:"example"`
	Lines   int    `json:"lines" description:"How many of the newest lines have it"`
}

// LogFields lists the fields of the newest lines that fit a query.
func (s *Service) LogFields(ctx context.Context, m *core.Membership, in LogQuery) ([]LogField, error) {
	q, err := s.search(ctx, m, in, false)
	if err != nil {
		return nil, err
	}
	defer q.release()
	if err := s.addPatterns(ctx, m, q); err != nil {
		return nil, err
	}
	q.filter.Expr.Stats = nil
	all := map[string]*LogField{}
	var mu sync.Mutex
	if err := everywhere(ctx, q.stores, func(ctx context.Context, _ int, st logStore) error {
		list, err := s.logs.Fields(ctx, st.Store, q.of(st))
		mu.Lock()
		defer mu.Unlock()
		for _, f := range list {
			if was := all[f.Name]; was != nil {
				was.Number, was.Lines = was.Number && f.Number, was.Lines+f.Lines
				continue
			}
			all[f.Name] = &LogField{Name: f.Name, From: f.From, Number: f.Number, Example: f.Example, Lines: f.Lines}
		}
		return err
	}); err != nil {
		return nil, err
	}
	out := []LogField{}
	for _, f := range all {
		out = append(out, *f)
	}
	slices.SortFunc(out, func(a, b LogField) int { return cmp.Or(cmp.Compare(b.Lines, a.Lines), strings.Compare(a.Name, b.Name)) })
	return out, nil
}
