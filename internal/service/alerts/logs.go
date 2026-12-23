package alerts

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/alerting"
	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/logwatch"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/telemetry"
	"github.com/mihashiradev/kazami/internal/store/logs"
	"github.com/mihashiradev/kazami/internal/valid"
)

// Kinds of rules.
const (
	KindMetric = "metric"
	KindLog    = "log"
	KindCount  = "count"
)

const (
	maxWords    = 20
	maxWord     = 200 // characters
	maxChosen   = 50
	minWindow   = time.Minute
	maxCount    = 1_000_000
	logBuckets  = 180
	logExamples = 5
)

func (w *working) watch() logwatch.Rule {
	return logwatch.Rule{ID: w.id, Project: w.project, Cond: *w.log}
}

// checkCond puts the condition of a rule on logs in order.
func checkCond(c *logwatch.Cond, f apperr.Fields) {
	texts := func(name, key string, list *[]string, least int) {
		out := []string{}
		for _, text := range *list {
			if text = strings.Join(strings.Fields(text), " "); text != "" && !slices.Contains(out, text) {
				out = append(out, text)
			}
		}
		bad := func(text string) bool { return !valid.Text(text, 1, maxWord) || logwatch.Compile(text) == nil }
		if len(out) < least || len(out) > maxWords || slices.ContainsFunc(out, bad) {
			f.Add(name, key, "n", maxWords, "len", maxWord)
		}
		*list = out
	}
	texts("words", "err.logWords", &c.Words, 1)
	texts("without", "err.logWithout", &c.Without, 0)
	checkSources(c, f)
}

// checkSources checks whose lines a rule looks at, and for how long.
func checkSources(c *logwatch.Cond, f apperr.Fields) {
	choice := func(name string, list *[]string, known ...string) {
		if *list == nil {
			*list = []string{}
		}
		if len(*list) > maxChosen {
			f.Add(name, "err.tooMany", "n", maxChosen)
		}
		if slices.ContainsFunc(*list, func(v string) bool {
			return !valid.Text(v, 1, 255) || len(known) > 0 && !slices.Contains(known, v)
		}) {
			f.Add(name, "err.value")
		}
	}
	choice("level", &c.Level, logs.Levels...)
	choice("type", &c.Type, logs.Container, logs.System, logs.Program)
	choice("host", &c.Host)
	choice("name", &c.Name)
	if c.WindowMs < minWindow.Milliseconds() || c.WindowMs > logwatch.MaxWindow.Milliseconds() {
		f.Add("windowMs", "err.value")
	}
}

// checkLog checks the part of the form that only rules on logs have. The alerts show lines, so the
// author has to have a right to read them.
func checkLog(m *core.Membership, in *RuleInput, f apperr.Fields) (string, error) {
	if !may(m, textOf(in.Project), authz.Telemetry, authz.Read) {
		return "", forbidden(authz.Telemetry, authz.Read)
	}
	if in.Log == nil {
		in.Log = &logwatch.Cond{}
	}
	checkCond(in.Log, f)
	in.Query, in.Op, in.ForMs = "", ">=", 0
	if !(in.Threshold >= 1 && in.Threshold <= maxCount) || in.Threshold != math.Trunc(in.Threshold) {
		f.Add("threshold", "err.range", "min", 1, "max", maxCount)
	}
	raw, err := json.Marshal(in.Log)
	return string(raw), err
}

// stepOf evaluates a rule of any kind.
func (s *Service) stepOf(ctx context.Context, org string, w *working, src *sources, now time.Time) (alerting.Step, error) {
	if w.kind != KindLog {
		return s.step(ctx, w, src.of(w.project), now)
	}
	w.unit = "none"
	hits, full := s.lines.Hits(org, w.id, now)
	list := []alerting.Sample{}
	for _, h := range hits {
		if float64(h.Count) >= w.threshold {
			list = append(list, alerting.Sample{Labels: h.Labels, Value: float64(h.Count), Line: h.Line})
		}
	}
	noData := map[string]bool{}
	if now.Sub(s.started) < max(grace, time.Duration(w.log.WindowMs)*time.Millisecond) {
		// The lines from before the start are not counted, so it is not known whether they were enough.
		for _, id := range alerting.Lost(w.id, w.alerts, list) {
			noData[id] = true
			w.alerts[id].Missing = -1
		}
	}
	var many error
	if full {
		many = errTooMany
	}
	return alerting.Advance(w.id, w.alerts, list, noData, w.hold, now), many
}

// LogPreviewInput is a rule on logs that is being written.
type LogPreviewInput struct {
	Project *string       `json:"project,omitempty"`
	Log     logwatch.Cond `json:"log"`
}

// LogPreview shows which lines of the last hours fit a rule.
type LogPreview struct {
	From   time.Time           `json:"from"`
	StepMs int64               `json:"stepMs"`
	Counts []int64             `json:"counts" description:"How many lines fit, over time"`
	Total  int64               `json:"total"`
	Lines  []telemetry.LogLine `json:"lines" description:"The last ones"`
	Query  string              `json:"query" description:"The same words in the language of the search in logs"`
}

// PreviewLogs looks for the lines of a rule in the last hours with the rights of the caller. This is
// the only time when a rule on logs reads the store.
func (s *Service) PreviewLogs(ctx context.Context, m *core.Membership, in LogPreviewInput) (LogPreview, error) {
	f := apperr.Fields{}
	checkCond(&in.Log, f)
	if err := f.Err(); err != nil {
		return LogPreview{}, err
	}
	now := s.Now()
	c := in.Log
	q := telemetry.LogQuery{Query: c.Search(), Level: c.Level, Type: c.Type, Host: c.Host, Name: c.Name, From: now.Add(-previewSpan), To: now}
	if in.Project != nil {
		q.Project = []string{*in.Project}
	}
	hist, err := s.telemetry.LogHistogram(ctx, m, q, logBuckets)
	if err != nil {
		return LogPreview{}, err
	}
	out := LogPreview{From: hist.From.UTC(), StepMs: hist.StepMs, Counts: make([]int64, len(hist.Counts)), Lines: []telemetry.LogLine{}, Query: q.Query}
	for i, levels := range hist.Counts {
		for _, n := range levels {
			out.Counts[i] += n
		}
		out.Total += out.Counts[i]
	}
	if out.Total == 0 {
		return out, nil
	}
	page, err := s.telemetry.SearchLogs(ctx, m, q, logExamples)
	if err != nil {
		return LogPreview{}, err
	}
	out.Lines = page.Lines[:min(len(page.Lines), logExamples)]
	return out, nil
}
