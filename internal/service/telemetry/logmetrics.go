package telemetry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/logmeter"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/logs"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/store/metrics"
)

// maxLogMetrics limits the metrics of a project: every line is compared with all of them.
const maxLogMetrics = 20

// LogMetricInput is a metric to make of new lines.
type LogMetricInput struct {
	Name    string    `json:"name" maxLength:"120" description:"Name of the metric, like log_errors_total"`
	Project *string   `json:"project" description:"null for data without a project"`
	Choice  LogChoice `json:"choice" description:"With one function after |: count, sum, avg, min, max or p1…p99, and maybe by. The list of projects is not used"`
}

// LogMetric is a metric that the hub makes of new lines.
type LogMetric struct {
	LogMetricInput
	ID        string    `json:"id"`
	Type      string    `json:"type" enum:"counter,gauge" description:"Lines and sums are counters. Other functions give a value of every minute"`
	Labels    []string  `json:"labels"`
	Series    int       `json:"series" description:"How many series it has now"`
	Full      bool      `json:"full" description:"There are more series than fit, so new ones are not counted"`
	Error     string    `json:"error" description:"Why the last lines were not counted, for the owner of the hub"`
	CreatedBy string    `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
	CanEdit   bool      `json:"canEdit"`
}

var (
	reMetricName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]{0,119}$`)
	// Metrics that the hub and its agents make themselves.
	ownMetrics = regexp.MustCompile(`^(?:host_|container_|kazami_|log_lines_total$|up$|scrape_)`)
)

// ruleOf prepares the counting of lines. store may be empty when a form is only checked.
func ruleOf(r db.LogMetric, store manager.Key, patterns []db.LogPattern) (logmeter.Rule, error) {
	var c LogChoice
	out := logmeter.Rule{ID: r.ID, Store: store, Project: deref(r.ProjectID), Name: r.Name}
	if err := json.Unmarshal([]byte(r.Choice), &c); err != nil {
		return out, err
	}
	x, err := logs.Parse(c.Query)
	if err != nil {
		return out, err
	}
	if err := x.Stats.One(); err != nil {
		return out, err
	}
	out.Call = x.Stats.Calls[0]
	if !logmeter.Possible(out.Call) {
		return out, &logs.StepError{Kind: logs.StepLive, Text: out.Call.String()}
	}
	// A metric belongs to one project already.
	x.Stats.By = slices.DeleteFunc(x.Stats.By, func(name string) bool { return strings.EqualFold(name, logs.Project) })
	if slices.ContainsFunc(x.Fields, func(v logs.Values) bool { return v.Field == logs.Project }) {
		return out, &logs.StepError{Kind: logs.StepLive, Text: logs.Project}
	}
	f := logs.Filter{Levels: c.Level, Types: c.Type, Hosts: c.Host, Names: c.Name, Expr: x}
	for _, p := range patterns {
		if deref(p.ProjectID) == out.Project {
			f.Patterns = append(f.Patterns, patternOf(p))
		}
	}
	out.Labels = logs.LabelNames(x.Stats.By, metrics.ProjectLabel, "le", "quantile")
	out.Same = fmt.Sprintf("%s %s %q", store.Store, r.Choice, f.Patterns)
	out.Count, err = logs.NewLive(f)
	return out, err
}

// Prepare starts the metrics of all organizations.
func (s *Service) Prepare(ctx context.Context) error {
	orgs, err := s.Store.Read().ListOrgsWithLogMetrics(ctx)
	if err != nil {
		return err
	}
	for _, org := range orgs {
		if err := s.reloadMetrics(ctx, org); err != nil {
			return err
		}
	}
	return nil
}

// reloadMetrics tells ingestion what to count now. Counters whose rules are the same go on.
func (s *Service) reloadMetrics(ctx context.Context, org string) error {
	q := s.Store.Read()
	rows, err := q.ListLogMetrics(ctx, org)
	if err != nil {
		return err
	}
	patterns, err := q.ListLogPatterns(ctx, org)
	if err != nil {
		return err
	}
	stores, err := s.storesOf(ctx, org)
	if err != nil {
		return err
	}
	rules := make([]logmeter.Rule, 0, len(rows))
	for _, r := range rows {
		rule, err := ruleOf(r, stores[deref(r.ProjectID)], patterns)
		if err != nil { // it was checked when it was saved
			s.Log.ErrorContext(ctx, "a metric from logs does not work", "metric", r.Name, "error", err)
			continue
		}
		rules = append(rules, rule)
	}
	s.Meter.Set(org, rules)
	return nil
}

// storesOf finds the stores of projects, "" stands for data without a project.
func (s *Service) storesOf(ctx context.Context, org string) (map[string]manager.Key, error) {
	rows, err := s.Store.Read().ListProjects(ctx, db.ListProjectsParams{OrgID: org, AllProjects: 1})
	out := map[string]manager.Key{"": {Org: org, Store: manager.Unbound}}
	for _, p := range rows {
		out[p.ID] = manager.Key{Org: org, Store: p.StoreID}
	}
	return out, err
}

func (s *Service) logMetricOf(m *core.Membership, r db.LogMetric, store manager.Key) (LogMetric, error) {
	out := LogMetric{
		LogMetricInput: LogMetricInput{Name: r.Name, Project: r.ProjectID}, ID: r.ID, Type: "gauge", Labels: []string{},
		CreatedBy: r.CreatedBy, CreatedAt: core.Millis(r.CreatedAt), CanEdit: mayPattern(m, r.ProjectID, authz.Write),
	}
	if err := json.Unmarshal([]byte(r.Choice), &out.Choice); err != nil {
		return out, err
	}
	if rule, err := ruleOf(r, store, nil); err == nil {
		if out.Labels = rule.Labels; logmeter.Counter(rule.Call) {
			out.Type = "counter"
		}
	}
	now := s.Meter.State(store, r.ID)
	out.Series, out.Full, out.Error = now.Series, now.Full, now.Error
	return out, nil
}

// LogMetrics lists the metrics that are made of logs.
func (s *Service) LogMetrics(ctx context.Context, m *core.Membership) ([]LogMetric, error) {
	if _, err := s.places(ctx, m); err != nil {
		return nil, err
	}
	rows, err := s.Store.Read().ListLogMetrics(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	stores, err := s.storesOf(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	out := []LogMetric{}
	for _, r := range rows {
		if !mayPattern(m, r.ProjectID, authz.Read) {
			continue
		}
		one, err := s.logMetricOf(m, r, stores[deref(r.ProjectID)])
		if err != nil {
			return nil, err
		}
		out = append(out, one)
	}
	return out, nil
}

// CreateLogMetric starts to make a metric of new lines.
func (s *Service) CreateLogMetric(ctx context.Context, who *core.Identity, m *core.Membership, in LogMetricInput) (LogMetric, error) {
	if err := patternRight(m, in.Project); err != nil {
		return LogMetric{}, err
	}
	f := apperr.Fields{}
	in.Choice.Project = nil
	checkChoice(f, in.Choice)
	switch in.Name = strings.TrimSpace(in.Name); {
	case !reMetricName.MatchString(in.Name):
		f.Add("name", "err.metricName")
	case ownMetrics.MatchString(in.Name):
		f.Add("name", "err.metricTaken")
	}
	if err := f.Err(); err != nil {
		return LogMetric{}, err
	}
	row := db.LogMetric{
		OrgID: m.Org.ID, ID: id.New(), ProjectID: in.Project, Name: in.Name, Choice: choiceText(in.Choice), CreatedBy: who.Actor().Name, CreatedAt: s.Now().UnixMilli(),
	}
	if _, err := ruleOf(row, manager.Key{}, nil); err != nil {
		return LogMetric{}, logError(err)
	}
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		if err := s.knownProject(ctx, q, m.Org.ID, in.Project); err != nil {
			return err
		}
		rows, err := q.ListLogMetrics(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		own := slices.DeleteFunc(rows, func(r db.LogMetric) bool { return deref(r.ProjectID) != deref(in.Project) })
		if slices.ContainsFunc(own, func(r db.LogMetric) bool { return r.Name == in.Name }) {
			return apperr.Field("name", "err.metricTaken")
		}
		if len(own) >= maxLogMetrics {
			return apperr.Field("name", "err.tooMany", "n", maxLogMetrics)
		}
		return errors.Join(q.CreateLogMetric(ctx, db.CreateLogMetricParams(row)), s.record(ctx, q, who, m, audit.CreateLogMetric, "logMetric", row.ID, row.Name, row.ProjectID, nil))
	}); err != nil {
		return LogMetric{}, err
	}
	if err := s.reloadMetrics(ctx, m.Org.ID); err != nil {
		return LogMetric{}, err
	}
	stores, err := s.storesOf(ctx, m.Org.ID)
	if err != nil {
		return LogMetric{}, err
	}
	return s.logMetricOf(m, row, stores[deref(row.ProjectID)])
}

// DeleteLogMetric stops a metric. What it has gathered lives as long as other metrics.
func (s *Service) DeleteLogMetric(ctx context.Context, who *core.Identity, m *core.Membership, metricID string) error {
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		row, err := q.GetLogMetric(ctx, db.GetLogMetricParams{OrgID: m.Org.ID, ID: metricID})
		if meta.NotFound(err) || err == nil && !mayPattern(m, row.ProjectID, authz.Read) {
			return apperr.NotFound()
		}
		if err == nil {
			err = patternRight(m, row.ProjectID)
		}
		if err != nil {
			return err
		}
		return errors.Join(q.DeleteLogMetric(ctx, db.DeleteLogMetricParams{OrgID: m.Org.ID, ID: metricID}), s.record(ctx, q, who, m, audit.RemoveLogMetric, "logMetric", row.ID, row.Name, row.ProjectID, nil))
	}); err != nil {
		return err
	}
	return s.reloadMetrics(ctx, m.Org.ID)
}
