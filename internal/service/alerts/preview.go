package alerts

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/mihashiradev/kazami/internal/alerting"
	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/logwatch"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/store/metrics"
)

const (
	previewSpan  = 6 * time.Hour
	previewStep  = time.Minute
	previewLines = 8
	previewList  = 50
)

// PreviewInput is a rule that is being written.
type PreviewInput struct {
	Project   *string `json:"project,omitempty"`
	Query     string  `json:"query"`
	Op        string  `json:"op" enum:",>,>=,<,<=,==,!="`
	Threshold float64 `json:"threshold"`
	ForMs     int64   `json:"forMs"`
	Kind      string  `json:"kind,omitempty" enum:"metric,count"`
	// Log is only for a count: whose lines, and for how long.
	Log *logwatch.Cond `json:"log,omitempty"`
}

// PreviewLine is a series on the chart.
type PreviewLine struct {
	Labels map[string]string `json:"labels"`
	Values []*float64        `json:"values"`
}

// PreviewAlert is an alert that the rule would give now.
type PreviewAlert struct {
	Labels map[string]string `json:"labels"`
	Value  float64           `json:"value"`
	State  string            `json:"state" enum:"pending,firing"`
	Since  time.Time         `json:"since"`
}

// Preview shows what a rule would have done in the last hours.
type Preview struct {
	Unit   string         `json:"unit"`
	From   time.Time      `json:"from"`
	StepMs int64          `json:"stepMs"`
	Series []PreviewLine  `json:"series" description:"Series of the query, first those that would fire"`
	Alerts []PreviewAlert `json:"alerts" description:"Alerts that would be on now"`
	Total  int            `json:"total" description:"How many alerts would be on now, the list may be shorter"`
	Fired  int            `json:"fired" description:"How many times the rule would have fired in this time"`
}

// Preview evaluates a rule over the last hours with the rights of the caller.
func (s *Service) Preview(ctx context.Context, m *core.Membership, in PreviewInput) (Preview, error) {
	if !slices.Contains(alerting.Ops, in.Op) {
		return Preview{}, apperr.Field("op", "err.value")
	}
	if in.Kind == KindCount {
		return s.previewCount(ctx, m, in)
	}
	to := s.Now().Truncate(time.Second) // the last point must be of now, not of the last full minute
	from := to.Add(-previewSpan)
	project := textOf(in.Project)
	rows, unit, err := s.telemetry.Rows(ctx, m, project, in.Query, from, to, previewStep)
	if err != nil {
		return Preview{}, err
	}
	hits := rows
	if in.Op != "" {
		if hits, _, err = s.telemetry.Rows(ctx, m, project, alerting.Condition(in.Query, in.Op, in.Threshold), from, to, previewStep); err != nil {
			return Preview{}, err
		}
	}
	out := Preview{Unit: unit, From: from.UTC(), StepMs: previewStep.Milliseconds(), Series: []PreviewLine{}, Alerts: []PreviewAlert{}}
	hot := map[string]bool{}
	for _, r := range hits {
		series := seriesOf(r.Labels)
		fired, now := episodes(r.Points, previewStep, time.Duration(in.ForMs)*time.Millisecond, to)
		out.Fired += fired
		if now == nil {
			continue
		}
		hot[alerting.InstanceID("", series)] = true
		now.Labels = series
		out.Alerts = append(out.Alerts, *now)
	}
	out.Total = len(out.Alerts)
	slices.SortFunc(out.Alerts, func(a, b PreviewAlert) int { return cmp.Or(cmp.Compare(b.Value, a.Value), a.Since.Compare(b.Since)) })
	out.Alerts = out.Alerts[:min(len(out.Alerts), previewList)]

	last := func(r metrics.Row) float64 { return r.Points[len(r.Points)-1].V }
	rank := func(r metrics.Row) int {
		if hot[alerting.InstanceID("", seriesOf(r.Labels))] {
			return 0
		}
		return 1
	}
	rows = slices.Clone(rows)
	slices.SortStableFunc(rows, func(a, b metrics.Row) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(last(b), last(a)))
	})
	for _, r := range rows[:min(len(rows), previewLines)] {
		out.Series = append(out.Series, PreviewLine{Labels: seriesOf(r.Labels), Values: grid(r.Points, from, previewStep, int(previewSpan/previewStep)+1)})
	}
	return out, nil
}

// episodes counts how many times a condition held long enough and tells about the last time if it is
// not over.
func episodes(points []metrics.Point, every, hold time.Duration, end time.Time) (fired int, now *PreviewAlert) {
	step := every.Milliseconds()
	for i := 0; i < len(points); {
		k := i
		for k+1 < len(points) && points[k+1].T-points[k].T <= step {
			k++
		}
		lasted := time.Duration(points[k].T-points[i].T) * time.Millisecond
		if lasted >= hold {
			fired++
		}
		if points[k].T == end.UnixMilli() {
			now = &PreviewAlert{Value: finite(points[k].V), State: alerting.Pending, Since: time.UnixMilli(points[i].T).UTC()}
			if lasted >= hold {
				now.State = alerting.Firing
			}
		}
		i = k + 1
	}
	return fired, now
}

// ——— Starter rules ———

// starters are the rules that a new organization gets.
var starters = []struct {
	key, query, op string
	threshold      float64
	hold           time.Duration
	severity       string
}{
	{"host", "host_up", "==", 0, 0, alerting.Critical},
	{"disk", "host_disk_usage_percent", ">", 90, 5 * time.Minute, alerting.Critical},
	{"storage", "host_storage_health", "<", 1, 0, alerting.Critical},
	{"memory", "container_memory_rss_bytes / container_memory_limit_bytes * 100", ">", 95, 5 * time.Minute, alerting.Warning},
	{"restarts", "increase(container_restarts_total[15m])", ">", 2, 0, alerting.Warning},
	{"health", "container_health_ok", "==", 0, 5 * time.Minute, alerting.Warning},
	{"target", "up", "==", 0, 5 * time.Minute, alerting.Warning},
}

// AddStarters gives an organization the starter rules in a language. It runs in the transaction that
// makes the organization.
func AddStarters(ctx context.Context, q *db.Queries, org string, lang i18n.Lang, by string, now int64) error {
	var errs []error
	for i, r := range starters {
		t := func(what string) string { return i18n.T(lang, apperr.M("alerts.starter."+r.key+"."+what)) }
		errs = append(errs, q.CreateAlertRule(ctx, db.CreateAlertRuleParams{
			OrgID: org, ID: id.New(), Name: t("name"), Query: r.query, Op: r.op, Threshold: r.threshold, ForMs: r.hold.Milliseconds(), Severity: r.severity,
			Summary: t("summary"), Labels: "{}", Enabled: true, Kind: KindMetric, CreatedBy: by, CreatedAt: now + int64(len(starters)-i), UpdatedAt: now,
		}))
	}
	return errors.Join(append(errs, addHubRules(ctx, q, "check", org, lang, by, now), addHubRules(ctx, q, "cluster", org, lang, by, now))...)
}

// addHubRules gives an organization the ready rules of one kind, check or cluster: all of them, or only some.
func addHubRules(ctx context.Context, q *db.Queries, kind, org string, lang i18n.Lang, by string, now int64, only ...string) error {
	var errs []error
	for i, r := range ofHub[kind] {
		if len(only) > 0 && !slices.Contains(only, r.Key) {
			continue
		}
		row := templateRow(kind+"/"+r.Key, lang)
		row.OrgID, row.ID, row.CreatedBy, row.CreatedAt, row.UpdatedAt = org, id.New(), by, now-int64(i), now
		errs = append(errs, q.CreateAlertRule(ctx, row))
	}
	return errors.Join(errs...)
}

// Prepare gives the starter rules to the organizations that are older than alerts.
func (s *Service) Prepare(ctx context.Context) error {
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		// Who has just got everything is not older than clusters any more.
		oldest, err := q.ListOrgsWithoutClusterRules(ctx)
		if err != nil {
			return err
		}
		kube, err := q.ListOrgsWithoutKubernetesRules(ctx)
		if err != nil {
			return err
		}
		given := map[string]bool{}
		list, err := q.ListOrgsWithoutRules(ctx)
		if err != nil {
			return err
		}
		for _, o := range list {
			given[o.ID] = true
			if err := errors.Join(AddStarters(ctx, q, o.ID, i18n.Lang(o.Lang), "Kazami", s.Now().UnixMilli()), q.SetAlertsReady(ctx, o.ID)); err != nil {
				return err
			}
		}
		older, err := q.ListOrgsWithoutCheckRules(ctx)
		if err != nil {
			return err
		}
		for _, o := range older {
			if err := errors.Join(addHubRules(ctx, q, "check", o.ID, i18n.Lang(o.Lang), "Kazami", s.Now().UnixMilli()), q.SetAlertsReady(ctx, o.ID)); err != nil {
				return err
			}
		}
		for _, o := range oldest {
			if given[o.ID] {
				continue
			}
			given[o.ID] = true
			if err := errors.Join(addHubRules(ctx, q, "cluster", o.ID, i18n.Lang(o.Lang), "Kazami", s.Now().UnixMilli()), q.SetAlertsReady(ctx, o.ID)); err != nil {
				return err
			}
		}
		for _, o := range kube {
			if given[o.ID] {
				continue
			}
			if err := errors.Join(addHubRules(ctx, q, "cluster", o.ID, i18n.Lang(o.Lang), "Kazami", s.Now().UnixMilli(), kubeRules...), q.SetAlertsReady(ctx, o.ID)); err != nil {
				return err
			}
		}
		return nil
	})
}

// Copy gives a new organization the rules of another one, except for those of its projects.
func Copy(ctx context.Context, q *db.Queries, from, to string, now int64) error {
	rows, err := q.ListAlertRules(ctx, from)
	if err != nil {
		return err
	}
	var errs []error
	for _, r := range rows {
		if r.ProjectID != nil {
			continue
		}
		errs = append(errs, q.CreateAlertRule(ctx, db.CreateAlertRuleParams{
			OrgID: to, ID: id.New(), Name: r.Name, Query: r.Query, Op: r.Op, Threshold: r.Threshold, ForMs: r.ForMs, Severity: r.Severity, Summary: r.Summary, Labels: r.Labels,
			Enabled: r.Enabled, CreatedBy: r.CreatedBy, CreatedAt: now, UpdatedAt: now, Kind: r.Kind, Log: r.Log, Template: r.Template,
		}))
	}
	return errors.Join(errs...)
}
