// Package alerts keeps the rules of alerts, evaluates them and remembers what has happened.
package alerts

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/mihashiradev/kazami/internal/alerting"
	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/authz"
	"github.com/mihashiradev/kazami/internal/ingest"
	"github.com/mihashiradev/kazami/internal/logwatch"
	"github.com/mihashiradev/kazami/internal/platform/autotls"
	"github.com/mihashiradev/kazami/internal/platform/diskusage"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/audit"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/live"
	"github.com/mihashiradev/kazami/internal/service/notify"
	"github.com/mihashiradev/kazami/internal/service/telemetry"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/store/metrics"
	"github.com/mihashiradev/kazami/internal/valid"
)

const (
	maxRules    = 500
	maxHold     = 24 * time.Hour
	maxLabels   = 10
	maxSummary  = 500
	maxComment  = 500
	maxSilence  = 90 * 24 * time.Hour
	nameMax     = 120
	eventsAtMax = 300
)

// Kinds of events.
const (
	EventFired      = "fired"
	EventResolved   = "resolved"
	EventAcked      = "acked"
	EventUnacked    = "unacked"
	EventSilenced   = "silenced"
	EventUnsilenced = "unsilenced"
)

// Service works with alerts.
type Service struct {
	*core.Core
	engine    *metrics.Engine // of its own: a heavy page must not delay alerts
	telemetry *telemetry.Service
	notify    *notify.Service
	bus       *live.Bus
	dir       string
	disk      func(dir string) (diskusage.Usage, error)
	refusals  func(org string, since time.Time) []ingest.Refusal
	cause     func(ctx context.Context, org string, labels map[string]string) (*alerting.Cause, error)
	lines     *logwatch.Watcher
	cert      *autotls.TLS
	started   time.Time

	mu   sync.Mutex
	orgs map[string]*orgState
	// hurried are organizations whose rules will be evaluated in a moment.
	hurried map[string]bool
	rest    map[string]time.Time // until when slow rules on counts are left alone

	took     prometheus.Histogram
	failures prometheus.Counter
}

// Options configure the service.
type Options struct {
	Telemetry *telemetry.Service
	Notify    *notify.Service
	Bus       *live.Bus
	Registry  prometheus.Registerer
	// Dir is the data directory, whose disk is watched.
	Dir string
	// Disk measures it, diskusage.Of by default.
	Disk func(dir string) (diskusage.Usage, error)
	// Memory is the limit of the hub in bytes, 0 if there is none.
	Memory int64
	// Refusals tells whose data the hub does not take.
	Refusals func(org string, since time.Time) []ingest.Refusal
	// Cause tells why something has failed by the labels of its alert, nil if nobody knows.
	Cause func(ctx context.Context, org string, labels map[string]string) (*alerting.Cause, error)
	// Lines compares new lines of logs with the rules.
	Lines *logwatch.Watcher
	// Certificate is the one that the hub renews itself, nil behind a reverse proxy.
	Certificate *autotls.TLS
}

const queriesAtOnce = 4

// New makes the service.
func New(c *core.Core, o Options) *Service {
	if o.Disk == nil {
		o.Disk = diskusage.Of
	}
	if o.Refusals == nil {
		o.Refusals = func(string, time.Time) []ingest.Refusal { return nil }
	}
	if o.Lines == nil {
		o.Lines = logwatch.New()
	}
	s := &Service{
		Core: c, engine: metrics.NewEngine(c.Log, queriesAtOnce, o.Memory), telemetry: o.Telemetry, notify: o.Notify, bus: o.Bus, dir: o.Dir, disk: o.Disk, refusals: o.Refusals, cause: o.Cause,
		lines: o.Lines, cert: o.Certificate, started: c.Now(), orgs: map[string]*orgState{}, hurried: map[string]bool{},
		took: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name: "kazami_rule_eval_duration_seconds", Help: "Time to evaluate the rules of an organization.", Buckets: []float64{.01, .03, .1, .3, 1, 3, 10, 30},
		}),
		failures: prometheus.NewCounter(prometheus.CounterOpts{Name: "kazami_rule_eval_failures_total", Help: "Rules that could not be evaluated."}),
	}
	o.Registry.MustRegister(s.took, s.failures)
	return s
}

func cmpText(a, b string) int { return strings.Compare(a, b) }

// may reports whether the caller has a right on alerts of a project, or on those without one.
func may(m *core.Membership, project string, area authz.Area, need authz.Level) bool {
	if project == "" {
		return m.Perms.Allow(area, need)
	}
	return m.InProject(project).Allow(area, need)
}

func forbidden(area authz.Area, need authz.Level) error {
	return apperr.Forbidden(string(area) + ":" + need.String())
}

// anywhere reports whether the caller has a right at least on the alerts of some project.
func anywhere(m *core.Membership, area authz.Area, need authz.Level) bool {
	ok := may(m, "", area, need)
	for project := range m.Projects {
		ok = ok || may(m, project, area, need)
	}
	return ok
}

func textOf(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// ——— Rules ———

// Label is an additional label of the alerts of a rule.
type Label struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// RuleInput is the form of a rule.
type RuleInput struct {
	Name      string  `json:"name" maxLength:"120"`
	Project   *string `json:"project" description:"The rule sees only the data of this project; null means the whole organization"`
	Kind      string  `json:"kind,omitempty" enum:"metric,log,count" description:"What the rule looks at: metrics, if it is empty, words in new lines of logs, or a count of lines"`
	Query     string  `json:"query" description:"PromQL. For a count: a search in logs with one function after |, like service:api | p95(duration) by path. Empty for a rule on words"`
	Op        string  `json:"op" enum:",>,>=,<,<=,==,!=" description:"Empty means that any data is an alert. Always >= for a rule on logs"`
	Threshold float64 `json:"threshold" description:"For a rule on logs, how many lines of one source are an alert"`
	ForMs     int64   `json:"forMs" description:"How long the condition has to hold"`
	Severity  string  `json:"severity" enum:"critical,warning,info"`
	Summary   string  `json:"summary" maxLength:"500" description:"Text of the message, with places like {{host}} and {{value}}"`
	Labels    []Label `json:"labels"`
	Enabled   bool    `json:"enabled"`
	// Log is only for rules on logs. A count has only the sources and the window.
	Log *logwatch.Cond `json:"log,omitempty"`
}

// Rule is a rule with its state.
type Rule struct {
	RuleInput
	ID         string     `json:"id"`
	Template   string     `json:"template" description:"A ready rule for a type of programs, like postgres/down; there is one for a project"`
	BuiltIn    bool       `json:"builtIn" description:"A rule of the hub about itself: it cannot be changed"`
	CreatedBy  string     `json:"createdBy"`
	CreatedAt  *time.Time `json:"createdAt"`
	Version    int64      `json:"version"`
	LastEvalAt *time.Time `json:"lastEvalAt"`
	LastError  string     `json:"lastError"`
	Pending    int        `json:"pending"`
	Firing     int        `json:"firing"`
	Channels   []string   `json:"channels" description:"Where its alerts go, as far as it is known without the labels of the series"`
}

func ruleOf(r db.AlertRule) (Rule, error) {
	out := Rule{
		RuleInput: RuleInput{
			Name: r.Name, Project: r.ProjectID, Query: r.Query, Op: r.Op, Threshold: r.Threshold, ForMs: r.ForMs, Severity: r.Severity, Summary: r.Summary, Labels: []Label{}, Enabled: r.Enabled,
			Kind: r.Kind,
		},
		ID: r.ID, Template: r.Template, CreatedBy: r.CreatedBy, CreatedAt: core.MillisPtr(&r.CreatedAt), Version: r.Version, LastEvalAt: core.MillisPtr(r.LastEvalAt), LastError: r.LastError, Channels: []string{},
	}
	set := map[string]string{}
	if err := json.Unmarshal([]byte(r.Labels), &set); err != nil {
		return out, err
	}
	if r.Kind != KindMetric {
		if err := json.Unmarshal([]byte(r.Log), &out.Log); err != nil {
			return out, err
		}
	}
	for k, v := range set {
		out.Labels = append(out.Labels, Label{k, v})
	}
	slices.SortFunc(out.Labels, func(a, b Label) int { return cmpText(a.Key, b.Key) })
	return out, nil
}

func (s *Service) count(o *orgState, r *Rule) {
	if w := o.rules[r.ID]; w != nil {
		for _, i := range w.alerts {
			if i.State == alerting.Firing {
				r.Firing++
			} else {
				r.Pending++
			}
		}
	}
}

// Rules lists the rules that the caller may see, the built-in ones are the last.
func (s *Service) Rules(ctx context.Context, m *core.Membership) ([]Rule, error) {
	if !anywhere(m, authz.Alerts, authz.Read) {
		return nil, forbidden(authz.Alerts, authz.Read)
	}
	rows, err := s.Store.Read().ListAlertRules(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	way, err := s.notify.Ways(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	first, err := s.Store.Read().FirstOrg(ctx)
	if err != nil {
		return nil, err
	}
	o := s.org(m.Org.ID)
	o.mu.Lock()
	defer o.mu.Unlock()
	out := []Rule{}
	for _, r := range rows {
		if s.sleeps(r) || !may(m, textOf(r.ProjectID), authz.Alerts, authz.Read) {
			continue
		}
		one, err := ruleOf(r)
		if err != nil {
			return nil, err
		}
		w, err := workingOf(r)
		if err != nil {
			return nil, err
		}
		one.Channels = way(w.labelsOf(nil)).Channels
		s.count(o, &one)
		out = append(out, one)
	}
	if may(m, "", authz.Alerts, authz.Read) {
		for _, id := range []string{hubDisk, hubStore, hubIngest, hubChannel, hubRule, hubBackup, hubCert} {
			if (id == hubBackup || id == hubCert) && m.Org.ID != first || id == hubCert && s.cert == nil {
				continue // not their business
			}
			b := builtIn[id]
			one := Rule{ID: id, BuiltIn: true, RuleInput: RuleInput{Name: b.name, Kind: KindMetric, Severity: b.severity, ForMs: b.hold.Milliseconds(), Labels: []Label{}, Enabled: true}, Channels: way(b.labelsOf(nil)).Channels}
			s.count(o, &one)
			out = append(out, one)
		}
	}
	return out, nil
}

var reLabel = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]{0,63}$`)

// check validates the form. The query runs once, so that a wrong one is not saved.
func (s *Service) checkRule(ctx context.Context, m *core.Membership, in *RuleInput) (labels, log string, err error) {
	f := apperr.Fields{}
	in.Kind = cmp.Or(in.Kind, KindMetric)
	switch in.Kind {
	case KindLog:
		if log, err = checkLog(m, in, f); err != nil {
			return "", "", err
		}
	case KindCount:
		if log, err = checkCount(m, in, f); err != nil {
			return "", "", err
		}
	case KindMetric:
		in.Log = nil
	default:
		f.Add("kind", "err.value")
	}
	if in.Name = strings.Join(strings.Fields(in.Name), " "); !valid.Text(in.Name, 1, nameMax) {
		f.Add("name", "err.name", "n", nameMax)
	}
	if !slices.Contains(alerting.Ops, in.Op) {
		f.Add("op", "err.value")
	}
	if math.IsNaN(in.Threshold) || math.IsInf(in.Threshold, 0) {
		f.Add("threshold", "err.value")
	}
	if in.ForMs < 0 || in.ForMs > maxHold.Milliseconds() {
		f.Add("forMs", "err.value")
	}
	if !slices.Contains(alerting.Severities, in.Severity) {
		f.Add("severity", "err.value")
	}
	if in.Summary = strings.TrimSpace(in.Summary); !valid.Text(in.Summary, 0, maxSummary) {
		f.Add("summary", "err.long", "n", maxSummary)
	}
	set := map[string]string{}
	for _, l := range in.Labels {
		l.Key = strings.TrimSpace(l.Key)
		reserved := l.Key == alerting.LabelName || l.Key == alerting.LabelSeverity || l.Key == alerting.LabelProject
		if !reLabel.MatchString(l.Key) || reserved || !valid.Text(l.Value, 1, 200) || len(in.Labels) > maxLabels {
			f.Add("labels", "err.ruleLabels", "n", maxLabels)
			break
		}
		set[l.Key] = l.Value
	}
	if err := f.Err(); err != nil {
		return "", "", err
	}
	if in.Kind == KindMetric {
		if _, err := s.telemetry.Instant(ctx, m, in.Query, ""); err != nil {
			return "", "", err
		}
		if in.Op != "" {
			if _, err := s.telemetry.Instant(ctx, m, alerting.Condition(in.Query, in.Op, in.Threshold), ""); err != nil {
				return "", "", err
			}
		}
	}
	raw, err := json.Marshal(set)
	return string(raw), log, err
}

func (s *Service) auditOf(ctx context.Context, q *db.Queries, who *core.Identity, m *core.Membership, action, kind, targetID, name, project string, diff map[string]audit.Change) error {
	params := map[string]any{}
	if project != "" {
		params["project"] = project
	}
	return audit.Record(ctx, q, s.Now(), audit.Entry{
		OrgID: m.Org.ID, Actor: who.Actor(), Action: action, TargetKind: kind, TargetID: targetID, TargetName: name, Params: params, Diff: diff,
	})
}

func knownProject(ctx context.Context, q *db.Queries, org string, project *string) error {
	if project == nil {
		return nil
	}
	_, err := q.GetProject(ctx, db.GetProjectParams{OrgID: org, ID: *project})
	if meta.NotFound(err) {
		return apperr.Field("project", "err.value")
	}
	return err
}

// CreateRule adds a rule.
func (s *Service) CreateRule(ctx context.Context, who *core.Identity, m *core.Membership, in RuleInput) (Rule, error) {
	if !may(m, textOf(in.Project), authz.Alerts, authz.Write) {
		return Rule{}, forbidden(authz.Alerts, authz.Write)
	}
	labels, log, err := s.checkRule(ctx, m, &in)
	if err != nil {
		return Rule{}, err
	}
	ruleID, now := id.New(), s.Now().UnixMilli()
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		if err := knownProject(ctx, q, m.Org.ID, in.Project); err != nil {
			return err
		}
		n, err := q.CountAlertRules(ctx, m.Org.ID)
		if err != nil {
			return err
		}
		if n >= maxRules {
			return apperr.Field("name", "err.tooMany", "n", maxRules)
		}
		if err := q.CreateAlertRule(ctx, db.CreateAlertRuleParams{
			OrgID: m.Org.ID, ID: ruleID, ProjectID: in.Project, Name: in.Name, Query: in.Query, Op: in.Op, Threshold: in.Threshold, ForMs: in.ForMs, Severity: in.Severity,
			Summary: in.Summary, Labels: labels, Enabled: in.Enabled, CreatedBy: who.Actor().Name, CreatedAt: now, UpdatedAt: now,
			Kind: in.Kind, Log: log,
		}); err != nil {
			return err
		}
		return s.auditOf(ctx, q, who, m, audit.CreateRule, "rule", ruleID, in.Name, textOf(in.Project), nil)
	}); err != nil {
		return Rule{}, err
	}
	s.check(m.Org.ID, ruleID)
	return s.rule(ctx, m, ruleID)
}

func (s *Service) rule(ctx context.Context, m *core.Membership, ruleID string) (Rule, error) {
	r, err := s.Store.Read().GetAlertRule(ctx, db.GetAlertRuleParams{OrgID: m.Org.ID, ID: ruleID})
	if meta.NotFound(err) {
		return Rule{}, apperr.NotFound()
	}
	if err != nil {
		return Rule{}, err
	}
	return ruleOf(r)
}

// find reads a rule that the caller may change.
func (s *Service) find(ctx context.Context, q *db.Queries, m *core.Membership, ruleID string) (db.AlertRule, error) {
	r, err := q.GetAlertRule(ctx, db.GetAlertRuleParams{OrgID: m.Org.ID, ID: ruleID})
	if meta.NotFound(err) || err == nil && !may(m, textOf(r.ProjectID), authz.Alerts, authz.Read) {
		return r, apperr.NotFound()
	}
	if err == nil && !may(m, textOf(r.ProjectID), authz.Alerts, authz.Write) {
		err = forbidden(authz.Alerts, authz.Write)
	}
	return r, err
}

// UpdateRule changes a rule. Alerts for which the new condition is still true go on.
func (s *Service) UpdateRule(ctx context.Context, who *core.Identity, m *core.Membership, version int64, ruleID string, in RuleInput) (Rule, error) {
	if !may(m, textOf(in.Project), authz.Alerts, authz.Write) {
		return Rule{}, forbidden(authz.Alerts, authz.Write)
	}
	labels, log, err := s.checkRule(ctx, m, &in)
	if err != nil {
		return Rule{}, err
	}
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		old, err := s.find(ctx, q, m, ruleID)
		if err != nil {
			return err
		}
		if version != 0 && version != old.Version {
			return apperr.Stale()
		}
		if err := knownProject(ctx, q, m.Org.ID, in.Project); err != nil {
			return err
		}
		diff := map[string]audit.Change{}
		for name, v := range map[string][2]any{
			"name": {old.Name, in.Name}, "project": {textOf(old.ProjectID), textOf(in.Project)}, "query": {old.Query, in.Query}, "op": {old.Op, in.Op}, "threshold": {old.Threshold, in.Threshold},
			"forMs": {old.ForMs, in.ForMs}, "severity": {old.Severity, in.Severity}, "summary": {old.Summary, in.Summary}, "labels": {old.Labels, labels}, "enabled": {old.Enabled, in.Enabled},
			"kind": {old.Kind, in.Kind}, "log": {old.Log, log},
		} {
			if v[0] != v[1] {
				diff[name] = audit.Change{From: v[0], To: v[1]}
			}
		}
		if len(diff) == 0 {
			return nil
		}
		if err := q.UpdateAlertRule(ctx, db.UpdateAlertRuleParams{
			OrgID: m.Org.ID, ID: ruleID, ProjectID: in.Project, Name: in.Name, Query: in.Query, Op: in.Op, Threshold: in.Threshold, ForMs: in.ForMs, Severity: in.Severity,
			Summary: in.Summary, Labels: labels, Enabled: in.Enabled, UpdatedAt: s.Now().UnixMilli(),
			Kind: in.Kind, Log: log,
		}); err != nil {
			return err
		}
		return s.auditOf(ctx, q, who, m, audit.UpdateRule, "rule", ruleID, in.Name, textOf(in.Project), diff)
	}); err != nil {
		return Rule{}, err
	}
	if in.Enabled {
		s.check(m.Org.ID, ruleID)
	} else if err := s.drop(ctx, m.Org.ID, ruleID, who.Actor().Name); err != nil {
		return Rule{}, err
	}
	s.publish(m.Org.ID)
	return s.rule(ctx, m, ruleID)
}

// drop ends the alerts of a rule that does not work any more. The history shows who has done it, and
// channels hear nothing: the trouble may still be there.
func (s *Service) drop(ctx context.Context, org, ruleID, by string) error {
	o := s.org(org)
	o.mu.Lock()
	defer o.mu.Unlock()
	w := o.rules[ruleID]
	if w != nil {
		now := s.Now()
		if err := s.Store.Tx(ctx, func(q *db.Queries) error {
			errs := []error{q.DeleteRuleAlerts(ctx, db.DeleteRuleAlertsParams{OrgID: org, RuleID: ruleID})}
			for _, i := range w.alerts {
				if i.State == alerting.Firing {
					errs = append(errs, q.AddAlertEvent(ctx, eventOf(org, w, i, EventResolved, now, by, "")))
				}
			}
			return errors.Join(errs...)
		}); err != nil {
			return err
		}
		delete(o.rules, ruleID)
	}
	return s.notify.Forget(ctx, org, func(a alerting.Alert) bool { return a.Rule == ruleID })
}

// DeleteRule removes a rule.
func (s *Service) DeleteRule(ctx context.Context, who *core.Identity, m *core.Membership, ruleID string) error {
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		r, err := s.find(ctx, q, m, ruleID)
		if err != nil {
			return err
		}
		if err := q.DeleteAlertRule(ctx, db.DeleteAlertRuleParams{OrgID: m.Org.ID, ID: ruleID}); err != nil {
			return err
		}
		return s.auditOf(ctx, q, who, m, audit.RemoveRule, "rule", ruleID, r.Name, textOf(r.ProjectID), nil)
	}); err != nil {
		return err
	}
	err := s.drop(ctx, m.Org.ID, ruleID, who.Actor().Name)
	s.publish(m.Org.ID)
	return err
}

// ——— Alerts ———

// Ack says who works on an alert.
type Ack struct {
	By   string    `json:"by"`
	At   time.Time `json:"at"`
	Note string    `json:"note"`
}

// Alert is an alert that is on now.
type Alert struct {
	ID       string            `json:"id"`
	Rule     string            `json:"rule"`
	Name     string            `json:"name"`
	Severity string            `json:"severity" enum:"critical,warning,info"`
	Summary  string            `json:"summary" description:"The text of the rule with places like {{host}}"`
	Project  *string           `json:"project"`
	Labels   map[string]string `json:"labels"`
	State    string            `json:"state" enum:"pending,firing"`
	Status   string            `json:"status" enum:"pending,firing,acked,silenced" description:"The state together with what people did"`
	Since    time.Time         `json:"since" description:"When the condition became true"`
	FiredAt  *time.Time        `json:"firedAt"`
	Value    float64           `json:"value"`
	Unit     string            `json:"unit"`
	Ack      *Ack              `json:"ack"`
	Silence  *string           `json:"silence" description:"Id of the silence that mutes it"`
	Channels []string          `json:"channels" description:"Ids of the channels where it goes"`
	Line     *alerting.Line    `json:"line" description:"The line that has raised an alert on logs, null for other alerts and for those who may not read logs"`
	Cause    *alerting.Cause   `json:"cause" description:"Why a container or a service of a cluster has failed, as it was known when the alert fired; null if nobody knows"`
}

func (s *Service) alertOf(w *working, i *alerting.Instance, silenced func(map[string]string) string, way func(map[string]string) notify.Way) Alert {
	all := w.labelsOf(i.Series)
	a := Alert{
		ID: i.ID, Rule: w.id, Name: w.name, Severity: w.severity, Summary: w.summary, Labels: all, State: i.State, Status: i.State, Since: i.Since.UTC(),
		Value: finite(i.Value), Unit: cmp.Or(w.unit, "none"), Ack: w.acks[i.ID], Channels: way(all).Channels,
		Line: i.Line, Cause: i.Cause,
	}
	if w.id == hubChannel { // it does not get the news about itself
		a.Channels = slices.DeleteFunc(a.Channels, func(c string) bool { return c == all[notify.LabelOfChannelID] })
	}
	if p := all[alerting.LabelProject]; p != "" {
		a.Project = &p
	}
	if !i.FiredAt.IsZero() {
		at := i.FiredAt.UTC()
		a.FiredAt = &at
	}
	if a.Ack != nil {
		a.Status = EventAcked
	}
	if silence := silenced(all); silence != "" {
		a.Silence, a.Status = &silence, EventSilenced
	}
	return a
}

// list collects the alerts that fit.
func (s *Service) list(ctx context.Context, m *core.Membership, fits func(*alerting.Instance) bool) ([]Alert, error) {
	if !anywhere(m, authz.Alerts, authz.Read) {
		return nil, forbidden(authz.Alerts, authz.Read)
	}
	silenced, err := notify.Silenced(ctx, s.Store.Read(), m.Org.ID, s.Now())
	if err != nil {
		return nil, err
	}
	way, err := s.notify.Ways(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	o := s.org(m.Org.ID)
	o.mu.Lock()
	defer o.mu.Unlock()
	out := []Alert{}
	for _, w := range o.rules {
		for _, i := range w.alerts {
			if !fits(i) {
				continue
			}
			if a := s.alertOf(w, i, silenced, way); may(m, textOf(a.Project), authz.Alerts, authz.Read) {
				if !may(m, textOf(a.Project), authz.Telemetry, authz.Read) {
					a.Line = nil
					if a.Cause != nil {
						a.Cause = new(*a.Cause)
						a.Cause.Line = ""
					}
				}
				out = append(out, a)
			}
		}
	}
	slices.SortFunc(out, func(a, b Alert) int { return cmp.Or(a.Since.Compare(b.Since), cmpText(a.ID, b.ID)) })
	return out, nil
}

// Active lists the alerts that are on now.
func (s *Service) Active(ctx context.Context, m *core.Membership) ([]Alert, error) {
	return s.list(ctx, m, func(*alerting.Instance) bool { return true })
}

// Chart is the value of the query of an alert around the time when it fired.
type Chart struct {
	From   time.Time  `json:"from"`
	StepMs int64      `json:"stepMs"`
	Values []*float64 `json:"values"`
}

// Details is everything about one alert.
type Details struct {
	Alert
	Query     string  `json:"query"`
	Op        string  `json:"op"`
	Threshold float64 `json:"threshold"`
	ForMs     int64   `json:"forMs"`
	Chart     *Chart  `json:"chart" description:"null for alerts of the hub itself"`
	Kind      string  `json:"kind" enum:"metric,log,count"`
	// Log is only for alerts on counts of lines.
	Log    *logwatch.Cond `json:"log,omitempty"`
	Events []Event        `json:"events" description:"The newest first"`
}

const chartPoints = 240

// Get describes an alert.
func (s *Service) Get(ctx context.Context, m *core.Membership, alertID string) (Details, error) {
	found, err := s.list(ctx, m, func(i *alerting.Instance) bool { return i.ID == alertID })
	if err != nil {
		return Details{}, err
	}
	if len(found) == 0 {
		return Details{}, apperr.NotFound()
	}
	d := Details{Alert: found[0], Kind: KindMetric}
	rows, err := s.Store.Read().ListEventsOfAlert(ctx, db.ListEventsOfAlertParams{OrgID: m.Org.ID, AlertID: alertID, Limit: 20})
	if err != nil {
		return d, err
	}
	if d.Events, err = eventsOf(m, rows); err != nil {
		return d, err
	}
	o := s.org(m.Org.ID)
	o.mu.Lock()
	w := o.rules[d.Rule]
	var series map[string]string
	if w != nil && w.alerts[alertID] != nil {
		series = w.alerts[alertID].Series
		d.Query, d.Op, d.Threshold, d.ForMs = w.query, w.op, w.threshold, w.hold.Milliseconds()
		d.Kind = cmp.Or(w.kind, KindMetric)
		if d.Kind == KindCount {
			d.Log = w.log
		}
	}
	o.mu.Unlock()
	if series == nil || d.Query == "" {
		return d, nil
	}
	if d.Kind == KindCount {
		d.Chart = s.chartOfCount(ctx, m.Org.ID, w, series, d.Since)
		return d, nil
	}
	d.Chart, err = s.chart(ctx, m.Org.ID, w, series, d.Since)
	return d, err
}

func (s *Service) chart(ctx context.Context, org string, w *working, series map[string]string, since time.Time) (*Chart, error) {
	src, _, err := s.open(ctx, s.Store.Read(), org)
	if err != nil {
		return nil, err
	}
	defer src.release()
	x, err := s.engine.Parse(w.query)
	if err != nil {
		return nil, nil //nolint:nilerr,nilnil // the rule shows its error itself
	}
	to := s.Now()
	span := min(max(to.Sub(since)*2, time.Hour), 24*time.Hour)
	step := max(15*time.Second, (span / chartPoints).Round(time.Second))
	to = to.Truncate(step)
	from := to.Add(-span).Truncate(step)
	res, err := s.engine.Range(ctx, src.of(w.project), x, from, to, step)
	if err != nil {
		return nil, nil //nolint:nilerr,nilnil // a page without a chart is better than none
	}
	want := alerting.InstanceID(w.id, series)
	for _, r := range res.Rows {
		if alerting.InstanceID(w.id, seriesOf(r.Labels)) == want {
			return &Chart{From: from.UTC(), StepMs: step.Milliseconds(), Values: grid(r.Points, from, step, int(to.Sub(from)/step)+1)}, nil
		}
	}
	return nil, nil //nolint:nilnil // there is no data
}

func grid(points []metrics.Point, from time.Time, step time.Duration, n int) []*float64 {
	out := make([]*float64, n)
	for _, p := range points {
		i := int((p.T - from.UnixMilli()) / step.Milliseconds())
		if i >= 0 && i < n && !math.IsNaN(p.V) {
			v := finite(p.V)
			out[i] = &v
		}
	}
	return out
}

// Acknowledge says that the caller works on an alert, or does not any more.
func (s *Service) Acknowledge(ctx context.Context, who *core.Identity, m *core.Membership, alertID string, on bool, note string) error {
	note = strings.TrimSpace(note)
	if !valid.Text(note, 0, maxComment) {
		return apperr.Field("note", "err.long", "n", maxComment)
	}
	o := s.org(m.Org.ID)
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, w := range o.rules {
		i := w.alerts[alertID]
		if i == nil {
			continue
		}
		project := w.labelsOf(i.Series)[alerting.LabelProject]
		if !may(m, project, authz.Alerts, authz.Read) {
			break
		}
		if !may(m, project, authz.Incidents, authz.Write) {
			return forbidden(authz.Incidents, authz.Write)
		}
		if on == (w.acks[alertID] != nil) {
			return nil
		}
		by, now := who.Actor().Name, s.Now()
		set := db.AckAlertParams{OrgID: m.Org.ID, ID: alertID, AckNote: note}
		kind, action := EventUnacked, audit.UnackAlert
		var ack *Ack
		if on {
			at := now.UnixMilli()
			set.AckedBy, set.AckedAt = &by, &at
			kind, action, ack = EventAcked, audit.AckAlert, &Ack{By: by, At: now.UTC(), Note: note}
		}
		if err := s.Store.Tx(ctx, func(q *db.Queries) error {
			return errors.Join(
				q.AckAlert(ctx, set), q.AddAlertEvent(ctx, eventOf(m.Org.ID, w, i, kind, now, by, note)),
				s.auditOf(ctx, q, who, m, action, "alert", alertID, w.name, project, nil),
			)
		}); err != nil {
			return err
		}
		delete(w.acks, alertID)
		if ack != nil {
			w.acks[alertID] = ack
		}
		s.publish(m.Org.ID)
		return s.notify.Update(ctx, m.Org.ID, o.firing())
	}
	return apperr.NotFound()
}

// ——— Events ———

// Event is something that has happened to an alert.
type Event struct {
	ID      string            `json:"id"`
	At      time.Time         `json:"at"`
	Kind    string            `json:"kind" enum:"fired,resolved,acked,unacked,silenced,unsilenced"`
	Alert   string            `json:"alert" description:"Empty for silences"`
	Rule    string            `json:"rule"`
	Project *string           `json:"project"`
	Labels  map[string]string `json:"labels"`
	Value   *float64          `json:"value"`
	Unit    string            `json:"unit"`
	By      string            `json:"by" description:"Empty if it happened by itself"`
	Note    string            `json:"note" description:"What a person has written, or the line that has raised an alert on logs"`
}

func eventsOf(m *core.Membership, rows []db.AlertEvent) ([]Event, error) {
	out := []Event{}
	for _, r := range rows {
		e := Event{ID: r.ID, At: core.Millis(r.At), Kind: r.Kind, Alert: r.AlertID, Rule: r.RuleID, Project: r.ProjectID, Value: r.Value, Unit: r.Unit, By: r.ByName, Note: r.Note}
		if err := json.Unmarshal([]byte(r.Labels), &e.Labels); err != nil {
			return nil, err
		}
		if e.Kind == EventFired && !may(m, textOf(e.Project), authz.Telemetry, authz.Read) {
			e.Note = "" // it is a line of a log
		}
		out = append(out, e)
	}
	return out, nil
}

// EventPage is a part of the history, the newest events first.
type EventPage struct {
	Items      []Event `json:"items"`
	NextCursor string  `json:"nextCursor" description:"Empty on the last page"`
}

// EventFilter selects events. Empty fields select everything.
type EventFilter struct {
	Project string
	Who     string // people or alerts
	Cursor  string
	Limit   int64
}

// Events reads the history of the last 90 days.
func (s *Service) Events(ctx context.Context, m *core.Membership, f EventFilter) (EventPage, error) {
	if !anywhere(m, authz.Alerts, authz.Read) {
		return EventPage{}, forbidden(authz.Alerts, authz.Read)
	}
	limit := f.Limit
	if limit <= 0 || limit > eventsAtMax {
		limit = eventsAtMax
	}
	out, before := EventPage{Items: []Event{}}, cmp.Or(f.Cursor, id.Max)
	for int64(len(out.Items)) < limit { // events of other projects are left out
		rows, err := s.Store.Read().ListAlertEvents(ctx, db.ListAlertEventsParams{OrgID: m.Org.ID, Before: before, Project: f.Project, Who: f.Who, Limit: eventsAtMax})
		if err != nil {
			return out, err
		}
		list, err := eventsOf(m, rows)
		if err != nil {
			return out, err
		}
		for _, e := range list {
			if before = e.ID; may(m, textOf(e.Project), authz.Alerts, authz.Read) {
				out.Items = append(out.Items, e)
				if int64(len(out.Items)) == limit {
					break
				}
			}
		}
		if len(rows) < eventsAtMax && (len(list) == 0 || before == list[len(list)-1].ID) {
			return out, nil
		}
	}
	out.NextCursor = before
	return out, nil
}

// ——— Silences ———

// Silence mutes the messages about alerts for a while.
type Silence struct {
	ID        string            `json:"id"`
	Matchers  alerting.Matchers `json:"matchers"`
	StartsAt  time.Time         `json:"startsAt"`
	EndsAt    time.Time         `json:"endsAt"`
	Comment   string            `json:"comment"`
	Author    string            `json:"author"`
	CreatedAt time.Time         `json:"createdAt"`
}

// SilenceInput is the form of a silence.
type SilenceInput struct {
	Matchers alerting.Matchers `json:"matchers" description:"All of them have to fit"`
	StartsAt time.Time         `json:"startsAt"`
	EndsAt   time.Time         `json:"endsAt"`
	Comment  string            `json:"comment" maxLength:"500"`
}

// projectOf returns the project that matchers are limited to, empty if they are not.
func projectOf(ms alerting.Matchers) string {
	for _, m := range ms {
		if m.Label == alerting.LabelProject && m.Op == "=" {
			return m.Value
		}
	}
	return ""
}

func silenceOf(r db.Silence) (Silence, error) {
	out := Silence{ID: r.ID, StartsAt: core.Millis(r.StartsAt), EndsAt: core.Millis(r.EndsAt), Comment: r.Comment, Author: r.Author, CreatedAt: core.Millis(r.CreatedAt)}
	return out, json.Unmarshal([]byte(r.Matchers), &out.Matchers)
}

// Silences lists the silences that the caller may see.
func (s *Service) Silences(ctx context.Context, m *core.Membership) ([]Silence, error) {
	if !anywhere(m, authz.Incidents, authz.Read) {
		return nil, forbidden(authz.Incidents, authz.Read)
	}
	rows, err := s.Store.Read().ListSilences(ctx, m.Org.ID)
	if err != nil {
		return nil, err
	}
	out := []Silence{}
	for _, r := range rows {
		one, err := silenceOf(r)
		if err != nil {
			return nil, err
		}
		if may(m, projectOf(one.Matchers), authz.Incidents, authz.Read) {
			out = append(out, one)
		}
	}
	return out, nil
}

// SaveSilence creates a silence when silenceID is empty, or changes one.
func (s *Service) SaveSilence(ctx context.Context, who *core.Identity, m *core.Membership, silenceID string, in SilenceInput) (Silence, error) {
	f := apperr.Fields{}
	var err error
	if in.Matchers, err = in.Matchers.Check(); err != nil || len(in.Matchers) == 0 {
		f.Add("matchers", "err.matcher")
	}
	if in.Comment = strings.TrimSpace(in.Comment); !valid.Text(in.Comment, 1, maxComment) {
		f.Add("comment", "err.required")
	}
	now := s.Now()
	if !in.EndsAt.After(in.StartsAt) || !in.EndsAt.After(now) || in.EndsAt.Sub(in.StartsAt) > maxSilence {
		f.Add("endsAt", "err.value")
	}
	if err := f.Err(); err != nil {
		return Silence{}, err
	}
	// Who has rights only in a project may mute only its alerts.
	if !may(m, projectOf(in.Matchers), authz.Incidents, authz.Write) {
		return Silence{}, forbidden(authz.Incidents, authz.Write)
	}
	raw, err := json.Marshal(in.Matchers)
	if err != nil {
		return Silence{}, err
	}
	var row db.Silence
	if err := s.Store.Tx(ctx, func(q *db.Queries) error {
		if silenceID != "" {
			old, err := s.silence(ctx, q, m, silenceID)
			if err != nil {
				return err
			}
			row = old
			row.Matchers, row.StartsAt, row.EndsAt, row.Comment = string(raw), in.StartsAt.UnixMilli(), in.EndsAt.UnixMilli(), in.Comment
			return errors.Join(
				q.UpdateSilence(ctx, db.UpdateSilenceParams{OrgID: row.OrgID, ID: row.ID, Matchers: row.Matchers, StartsAt: row.StartsAt, EndsAt: row.EndsAt, Comment: row.Comment}),
				s.auditOf(ctx, q, who, m, audit.UpdateSilence, "silence", row.ID, in.Comment, projectOf(in.Matchers), nil),
			)
		}
		row = db.Silence{
			OrgID: m.Org.ID, ID: id.New(), Matchers: string(raw), StartsAt: in.StartsAt.UnixMilli(), EndsAt: in.EndsAt.UnixMilli(), Comment: in.Comment, Author: who.Actor().Name, CreatedAt: now.UnixMilli(),
		}
		return errors.Join(
			q.CreateSilence(ctx, db.CreateSilenceParams(row)), s.silenceEvent(ctx, q, row, in.Matchers, EventSilenced, who.Actor().Name),
			s.auditOf(ctx, q, who, m, audit.CreateSilence, "silence", row.ID, in.Comment, projectOf(in.Matchers), nil),
		)
	}); err != nil {
		return Silence{}, err
	}
	s.publish(m.Org.ID)
	return silenceOf(row)
}

func (s *Service) silenceEvent(ctx context.Context, q *db.Queries, r db.Silence, ms alerting.Matchers, kind, by string) error {
	set := map[string]string{}
	for _, m := range ms {
		set[m.Label] = m.Value
	}
	raw, err := json.Marshal(set)
	if err != nil {
		return err
	}
	e := db.AddAlertEventParams{ID: id.New(), OrgID: r.OrgID, At: s.Now().UnixMilli(), Kind: kind, Labels: string(raw), ByName: by, Note: r.Comment}
	if p := projectOf(ms); p != "" {
		e.ProjectID = &p
	}
	return q.AddAlertEvent(ctx, e)
}

// silence reads a silence that the caller may change.
func (s *Service) silence(ctx context.Context, q *db.Queries, m *core.Membership, silenceID string) (db.Silence, error) {
	r, err := q.GetSilence(ctx, db.GetSilenceParams{OrgID: m.Org.ID, ID: silenceID})
	if meta.NotFound(err) {
		return r, apperr.NotFound()
	}
	if err != nil {
		return r, err
	}
	one, err := silenceOf(r)
	if err == nil && !may(m, projectOf(one.Matchers), authz.Incidents, authz.Write) {
		err = forbidden(authz.Incidents, authz.Write)
	}
	return r, err
}

// EndSilence ends a silence now. One that is over already is deleted.
func (s *Service) EndSilence(ctx context.Context, who *core.Identity, m *core.Membership, silenceID string) error {
	err := s.Store.Tx(ctx, func(q *db.Queries) error {
		r, err := s.silence(ctx, q, m, silenceID)
		if err != nil {
			return err
		}
		one, err := silenceOf(r)
		if err != nil {
			return err
		}
		now := s.Now().UnixMilli()
		var done error
		if r.EndsAt <= now {
			done = q.DeleteSilence(ctx, db.DeleteSilenceParams{OrgID: r.OrgID, ID: r.ID})
		} else {
			done = errors.Join(
				q.UpdateSilence(ctx, db.UpdateSilenceParams{OrgID: r.OrgID, ID: r.ID, Matchers: r.Matchers, StartsAt: min(r.StartsAt, now), EndsAt: now, Comment: r.Comment}),
				s.silenceEvent(ctx, q, r, one.Matchers, EventUnsilenced, who.Actor().Name),
			)
		}
		return errors.Join(done, s.auditOf(ctx, q, who, m, audit.RemoveSilence, "silence", r.ID, r.Comment, projectOf(one.Matchers), nil))
	})
	if err == nil {
		s.publish(m.Org.ID)
	}
	return err
}
