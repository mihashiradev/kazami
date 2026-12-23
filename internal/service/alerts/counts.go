package alerts

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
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
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/store/metrics"
)

// Rules on counts of lines read the store of logs, unlike other rules on logs. Nothing else waits for
// them: they have a loop and a place in the engine of their own, and a slow one is counted less often.

// restFactor is how many times longer than its last count a rule rests.
const restFactor = 20

const chartWait = 5 * time.Second

// counted is the answer for a rule, made before the state of alerts is locked.
type counted struct {
	version int64
	answer  telemetry.Counted
	err     error
}

func choiceOf(query string, c *logwatch.Cond) telemetry.LogChoice {
	return telemetry.LogChoice{Query: query, Level: c.Level, Type: c.Type, Host: c.Host, Name: c.Name}
}

// search tells where to look at the lines that a rule counts.
func (w *working) search() *alerting.Search {
	if w.kind != KindCount {
		return nil
	}
	return &alerting.Search{Query: w.query, Level: w.log.Level, Type: w.log.Type, Host: w.log.Host, Name: w.log.Name, Project: w.project, WindowMs: w.log.WindowMs}
}

// checkCount checks the part of the form that only rules on counts have.
func checkCount(m *core.Membership, in *RuleInput, f apperr.Fields) (string, error) {
	if !may(m, textOf(in.Project), authz.Telemetry, authz.Read) {
		return "", forbidden(authz.Telemetry, authz.Read)
	}
	if in.Log == nil {
		in.Log = &logwatch.Cond{}
	}
	in.Log.Words, in.Log.Without = []string{}, []string{}
	checkSources(in.Log, f)
	in.Query = strings.TrimSpace(in.Query)
	if _, err := telemetry.CheckCount(choiceOf(in.Query, in.Log)); err != nil {
		return "", err
	}
	if in.Op == "" {
		f.Add("op", "err.value")
	}
	raw, err := json.Marshal(in.Log)
	return string(raw), err
}

// drops reports whether an alert may come from a lack of lines.
func drops(op string) bool { return op != ">" && op != ">=" }

func holds(v float64, op string, threshold float64) bool {
	switch op {
	case ">":
		return v > threshold
	case ">=":
		return v >= threshold
	case "<":
		return v < threshold
	case "<=":
		return v <= threshold
	case "==":
		return v == threshold
	case "!=":
		return v != threshold
	}
	return false
}

// ask counts the lines for a rule.
func (s *Service) ask(ctx context.Context, r db.AlertRule, now time.Time) *counted {
	out := &counted{version: r.Version}
	var c logwatch.Cond
	if out.err = json.Unmarshal([]byte(r.Log), &c); out.err != nil {
		return out
	}
	window := time.Duration(c.WindowMs) * time.Millisecond
	out.answer, out.err = s.telemetry.WatchCount(ctx, r.OrgID, telemetry.CountStep{
		Choice: choiceOf(r.Query, &c), Project: textOf(r.ProjectID), To: now, Window: window, Asc: r.Op == "<" || r.Op == "<=", Limit: maxPerRule,
	}, now.Sub(s.started) < logwatch.MaxWindow)
	return out
}

// stepOfCount moves the alerts of a rule by its count.
func (s *Service) stepOfCount(w *working, c *counted, now time.Time) (alerting.Step, error) {
	early := now.Sub(s.started) < grace
	if c.err != nil {
		return alerting.Step{}, c.err
	}
	w.unit = c.answer.Unit
	if early && drops(w.op) {
		return alerting.Step{Now: w.alerts}, nil // agents have not sent yet what they have kept
	}
	list, noData := []alerting.Sample{}, map[string]bool{}
	for _, r := range c.answer.Rows {
		if v := r.Values[0]; v != nil && holds(*v, w.op, w.threshold) {
			list = append(list, alerting.Sample{Labels: r.Labels, Value: *v})
		}
	}
	// A group without lines has zero of them. For other functions it is not known how things are.
	if c.answer.Fn != logs.Count && c.answer.Fn != logs.Uniq || drops(w.op) || early {
		for _, id := range alerting.Lost(w.id, w.alerts, list) {
			noData[id] = true
		}
		for _, r := range c.answer.Rows {
			if r.Values[0] != nil {
				delete(noData, alerting.InstanceID(w.id, r.Labels))
			}
		}
		if early {
			for id := range noData {
				w.alerts[id].Missing = -1
			}
		}
	}
	var many error
	if c.answer.More && len(list) == maxPerRule {
		many = errTooMany
	}
	return alerting.Advance(w.id, w.alerts, list, noData, w.hold, now), many
}

// RunCounts evaluates the rules on counts until ctx is done.
func (s *Service) RunCounts(ctx context.Context) error {
	for {
		if err := s.CountAll(ctx); err != nil && ctx.Err() == nil {
			s.Log.ErrorContext(ctx, "alerts on counts of lines are not evaluated", "error", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(max(s.Now().Truncate(evalEvery).Add(evalEvery).Sub(s.Now()), time.Second)):
		}
	}
}

// CountAll evaluates the rules on counts whose time has come, one after another.
func (s *Service) CountAll(ctx context.Context) error {
	rows, err := s.Store.Read().ListWorkingRules(ctx)
	if err != nil {
		return err
	}
	next := map[string]time.Time{}
	var errs []error
	for _, r := range rows {
		if r.Kind != KindCount {
			continue
		}
		key := r.OrgID + "/" + r.ID
		if at := s.rest[key]; s.Now().Before(at) {
			next[key] = at
			continue
		}
		started := time.Now()
		if err := s.evaluate(ctx, r.OrgID, 0, r.ID); err != nil {
			errs = append(errs, err)
		}
		if took := time.Since(started) * restFactor; took > evalEvery {
			next[key] = s.Now().Add(took)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	s.rest = next // only this loop uses it
	return errors.Join(errs...)
}

// previewCount is Preview for a rule on a count: the last hours are divided into windows that follow
// each other, while the rule itself moves its window every half a minute.
func (s *Service) previewCount(ctx context.Context, m *core.Membership, in PreviewInput) (Preview, error) {
	if in.Log == nil {
		in.Log = &logwatch.Cond{}
	}
	f := apperr.Fields{}
	checkSources(in.Log, f)
	if in.Op == "" {
		f.Add("op", "err.value")
	}
	if err := f.Err(); err != nil {
		return Preview{}, err
	}
	step := time.Duration(in.Log.WindowMs) * time.Millisecond
	n := int(max(previewSpan/step, 1))
	to := s.Now()
	c := telemetry.CountStep{Choice: choiceOf(in.Query, in.Log), Project: textOf(in.Project), To: to, Window: step, Windows: n, Asc: in.Op == "<" || in.Op == "<=", Limit: logs.MaxLines}
	found, err := s.telemetry.CountOver(ctx, m, m.Org.ID, c)
	if err != nil {
		return Preview{}, err
	}
	out := Preview{Unit: found.Unit, From: to.Add(-step * time.Duration(n)).UTC(), StepMs: step.Milliseconds(), Series: []PreviewLine{}, Alerts: []PreviewAlert{}}
	hold := time.Duration(in.ForMs) * time.Millisecond
	hot := map[int]bool{}
	for i, r := range found.Rows {
		var points []metrics.Point // the windows where the condition is true, by their ends
		for k, v := range r.Values {
			if v != nil && holds(*v, in.Op, in.Threshold) {
				points = append(points, metrics.Point{T: to.Add(-step * time.Duration(n-1-k)).UnixMilli(), V: *v})
			}
		}
		fired, now := episodes(points, step, hold, to)
		out.Fired += fired
		if now != nil {
			hot[i], now.Labels = true, r.Labels
			out.Alerts = append(out.Alerts, *now)
		}
	}
	out.Total = len(out.Alerts)
	slices.SortFunc(out.Alerts, func(a, b PreviewAlert) int { return cmp.Compare(b.Value, a.Value) })
	out.Alerts = out.Alerts[:min(len(out.Alerts), previewList)]
	for _, first := range []bool{true, false} { // those that would fire go first
		for i, r := range found.Rows {
			if hot[i] == first && len(out.Series) < previewLines {
				out.Series = append(out.Series, PreviewLine{Labels: r.Labels, Values: r.Values})
			}
		}
	}
	return out, nil
}

// chartOfCount is the count of one group around the time when its alert fired.
func (s *Service) chartOfCount(ctx context.Context, org string, w *working, series map[string]string, since time.Time) *Chart {
	to, step := s.Now(), time.Duration(w.log.WindowMs)*time.Millisecond
	span := min(max(to.Sub(since)*2, time.Hour), 6*time.Hour)
	step = max(step, (span / chartPoints).Round(time.Second))
	n := int(max(span/step, 2))
	ctx, cancel := context.WithTimeout(ctx, chartWait) // the page must not wait for a big log
	defer cancel()
	found, err := s.telemetry.CountOver(ctx, nil, org, telemetry.CountStep{
		Choice: choiceOf(w.query, w.log), Project: w.project, To: to, Window: step, Windows: n, Limit: 1, Only: series,
	})
	if err != nil || len(found.Rows) == 0 {
		return nil // a page without a chart is better than none
	}
	return &Chart{From: to.Add(-step * time.Duration(n-1)).UTC(), StepMs: step.Milliseconds(), Values: found.Rows[0].Values}
}
