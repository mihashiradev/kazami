package alerts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/prometheus/common/model"
	"github.com/prometheus/prometheus/model/labels"

	"github.com/mihashiradev/kazami/internal/alerting"
	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/logwatch"
	"github.com/mihashiradev/kazami/internal/notify"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/instance"
	"github.com/mihashiradev/kazami/internal/service/live"
	notifier "github.com/mihashiradev/kazami/internal/service/notify"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/store/metrics"
)

const (
	evalEvery   = 30 * time.Second
	together    = 200 * time.Millisecond // things that fail together are evaluated together
	orgsAtATime = 8
	// maxPerRule protects from a rule that matches every series of a big fleet.
	maxPerRule = 500
	// grace is how long after its start the hub does not take the lack of data for good news: agents
	// need time to send what they have kept.
	grace = 2 * time.Minute

	cleanEvery = time.Hour
	keepEvents = 90 * 24 * time.Hour

	diskFull = 85.0 // percent

	// maxCauses is how many alerts of one evaluation are explained: when everything falls, there is one cause.
	maxCauses = 50
)

// Rules of the hub itself. They cannot be changed, only silenced.
const (
	hubDisk    = notify.BuiltIn + "disk"
	hubStore   = notify.BuiltIn + "store"
	hubChannel = notifier.RuleChannel
	hubRule    = notify.BuiltIn + "rule"
	hubBackup  = notify.BuiltIn + "backup"
	hubIngest  = notify.BuiltIn + "ingest"
	hubCert    = notify.BuiltIn + "cert"
)

// Senders send every 15-60 seconds, so a problem that goes on is seen within this time.
const refusedLately = 3 * time.Minute

// builtIn describes the rules of the hub. The names are for matchers of routes and silences, people
// see translated ones.
var builtIn = map[string]working{
	hubDisk:    {name: "HubDiskFull", severity: alerting.Critical, unit: "percent"},
	hubStore:   {name: "HubStoreBroken", severity: alerting.Critical, unit: "none"},
	hubChannel: {name: "HubChannelFailing", severity: alerting.Warning, unit: "none", hold: time.Minute},
	hubRule:    {name: "HubRuleFailing", severity: alerting.Warning, unit: "none", hold: 5 * time.Minute},
	hubBackup:  {name: "HubBackupFailing", severity: alerting.Critical, unit: "none", hold: 2 * time.Minute},   // a hub that has just started makes the missed one
	hubCert:    {name: "HubCertificateEnds", severity: alerting.Critical, unit: "none", hold: 2 * time.Minute}, // a hub that was off for long renews it now
	hubIngest:  {name: "HubRefusesData", severity: alerting.Warning, unit: "none", hold: 5 * time.Minute},
}

// working is a rule with its alerts.
type working struct {
	id, name, severity, summary, project string
	kind, template                       string
	query, op                            string
	threshold                            float64
	hold                                 time.Duration
	unit                                 string
	labels                               map[string]string
	log                                  *logwatch.Cond // nil for rules on metrics; a count has no words in it
	alerts                               map[string]*alerting.Instance
	acks                                 map[string]*Ack
}

// labelsOf adds the labels of the rule to those of a series.
func (w *working) labelsOf(series map[string]string) map[string]string {
	out := maps.Clone(series)
	if out == nil {
		out = map[string]string{}
	}
	maps.Copy(out, w.labels)
	if w.project != "" {
		out[alerting.LabelProject] = w.project
	}
	out[alerting.LabelName], out[alerting.LabelSeverity] = w.name, w.severity
	return out
}

// orgState holds the alerts of an organization. The database has the same, except for the last values.
type orgState struct {
	mu    sync.Mutex
	rules map[string]*working
}

func (s *Service) org(id string) *orgState {
	s.mu.Lock()
	defer s.mu.Unlock()
	o := s.orgs[id]
	if o == nil {
		o = &orgState{rules: map[string]*working{}}
		s.orgs[id] = o
	}
	return o
}

func workingOf(r db.AlertRule) (*working, error) {
	w := &working{
		id: r.ID, name: r.Name, kind: r.Kind, template: r.Template, severity: r.Severity, summary: r.Summary, query: r.Query, op: r.Op, threshold: r.Threshold, hold: time.Duration(r.ForMs) * time.Millisecond,
		labels: map[string]string{}, alerts: map[string]*alerting.Instance{}, acks: map[string]*Ack{},
	}
	if r.ProjectID != nil {
		w.project = *r.ProjectID
	}
	if w.summary == "" {
		w.summary = r.Name
	}
	if r.Kind != KindMetric {
		if err := json.Unmarshal([]byte(r.Log), &w.log); err != nil {
			return nil, err
		}
	}
	return w, json.Unmarshal([]byte(r.Labels), &w.labels)
}

// Load restores the alerts after a restart, so that nobody is told about them again.
func (s *Service) Load(ctx context.Context) error {
	q := s.Store.Read()
	rules, err := q.ListWorkingRules(ctx)
	if err != nil {
		return err
	}
	watched := map[string][]logwatch.Rule{}
	for _, r := range rules {
		w, err := workingOf(r)
		if err != nil {
			return err
		}
		s.org(r.OrgID).rules[r.ID] = w
		if w.kind == KindLog {
			watched[r.OrgID] = append(watched[r.OrgID], w.watch())
		}
	}
	for org, list := range watched {
		s.lines.Set(org, list)
	}
	rows, err := q.ListAlerts(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		o := s.org(r.OrgID)
		w := o.rules[r.RuleID]
		if w == nil {
			b, ok := builtIn[r.RuleID]
			if !ok {
				continue // its rule was turned off when the hub stopped
			}
			w = newBuiltIn(r.RuleID, b)
			o.rules[r.RuleID] = w
		}
		i := &alerting.Instance{ID: r.ID, State: r.State, Since: time.UnixMilli(r.Since), Value: r.Value}
		if err := json.Unmarshal([]byte(r.Series), &i.Series); err != nil {
			return err
		}
		if r.FiredAt != nil {
			i.FiredAt = time.UnixMilli(*r.FiredAt)
		}
		if r.Line != "" {
			if err := json.Unmarshal([]byte(r.Line), &i.Line); err != nil {
				return err
			}
		}
		if r.Cause != "" {
			if err := json.Unmarshal([]byte(r.Cause), &i.Cause); err != nil {
				return err
			}
		}
		w.alerts[i.ID] = i
		if r.AckedBy != nil && r.AckedAt != nil {
			w.acks[i.ID] = &Ack{By: *r.AckedBy, At: time.UnixMilli(*r.AckedAt).UTC(), Note: r.AckNote}
		}
	}
	return nil
}

func newBuiltIn(id string, b working) *working {
	b.id, b.alerts, b.acks, b.labels = id, map[string]*alerting.Instance{}, map[string]*Ack{}, map[string]string{}
	return &b
}

// Run evaluates the rules until ctx is done.
func (s *Service) Run(ctx context.Context) error {
	var cleaned time.Time
	for {
		if err := s.EvaluateAll(ctx); err != nil && ctx.Err() == nil {
			s.Log.ErrorContext(ctx, "alerts are not evaluated", "error", err)
		}
		now := s.Now()
		if now.Sub(cleaned) >= cleanEvery {
			cleaned = now
			if err := s.Store.Tx(ctx, func(q *db.Queries) error {
				old := now.Add(-keepEvents).UnixMilli()
				return errors.Join(q.DeleteOldAlertEvents(ctx, old), q.DeleteOldSilences(ctx, old))
			}); err != nil && ctx.Err() == nil {
				s.Log.ErrorContext(ctx, "old events of alerts are not deleted", "error", err)
			}
		}
		next := now.Truncate(evalEvery).Add(evalEvery).Sub(s.Now())
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(max(next, time.Second)):
		}
	}
}

// EvaluateAll evaluates the rules of all organizations once.
func (s *Service) EvaluateAll(ctx context.Context) error {
	q := s.Store.Read()
	orgs, err := q.ListActiveOrgs(ctx)
	if err != nil {
		return err
	}
	used := s.diskUsed(ctx)
	var wg sync.WaitGroup
	slots := make(chan struct{}, orgsAtATime)
	errs := make([]error, len(orgs))
	for i, org := range orgs {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			started := time.Now()
			errs[i] = s.evaluate(ctx, org, used, "")
			s.took.Observe(time.Since(started).Seconds())
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

func (s *Service) diskUsed(ctx context.Context) float64 {
	u, err := s.disk(s.dir)
	if err != nil {
		s.Log.WarnContext(ctx, "the space on the disk is not known", "error", err)
		return 0
	}
	return u.Percent()
}

// sources are the open stores of an organization by project.
type sources struct {
	list []metrics.Source
	refs []*manager.Ref
}

func (s *sources) release() {
	for _, r := range s.refs {
		r.Release()
	}
}

func (s *sources) of(project string) []metrics.Source {
	if project == "" {
		return s.list
	}
	return slices.DeleteFunc(slices.Clone(s.list), func(x metrics.Source) bool { return x.Project != project })
}

// open takes the stores that are open: a store that nobody has written to for an hour has nothing
// for the rules, and they must not keep it in memory.
func (s *Service) open(ctx context.Context, q *db.Queries, org string) (*sources, map[string]string, error) {
	projects, err := q.ListProjects(ctx, db.ListProjectsParams{OrgID: org, AllProjects: 1})
	if err != nil {
		return nil, nil, err
	}
	out, names := &sources{}, map[string]string{}
	add := func(project, store string) {
		if ref := s.Stores.Open(manager.Key{Org: org, Store: store}); ref != nil {
			out.refs = append(out.refs, ref)
			out.list = append(out.list, metrics.Source{Project: project, Store: ref.Store})
		}
	}
	for _, p := range projects {
		names[p.StoreID] = p.ID
		add(p.ID, p.StoreID)
	}
	add("", manager.Unbound)
	return out, names, nil
}

func seriesOf(l labels.Labels) map[string]string {
	out := l.Map()
	delete(out, model.MetricNameLabel)
	return out
}

func (s *Service) samples(ctx context.Context, src []metrics.Source, query string, at time.Time) ([]alerting.Sample, error) {
	x, err := s.engine.Parse(query)
	if err != nil {
		return nil, err
	}
	res, err := s.engine.Instant(ctx, src, x, at)
	if err != nil {
		return nil, err
	}
	out := make([]alerting.Sample, 0, len(res.Rows))
	for _, r := range res.Rows {
		if v := r.Points[0].V; !math.IsNaN(v) {
			out = append(out, alerting.Sample{Labels: seriesOf(r.Labels), Value: v})
		}
	}
	return out, nil
}

var errTooMany = fmt.Errorf("the rule gives more than %d alerts, only the first ones are shown", maxPerRule)

// step evaluates a rule at a moment.
func (s *Service) step(ctx context.Context, w *working, src []metrics.Source, now time.Time) (alerting.Step, error) {
	x, err := s.engine.Parse(w.query)
	if err != nil {
		return alerting.Step{}, err
	}
	w.unit = x.Unit()
	list, err := s.samples(ctx, src, alerting.Condition(w.query, w.op, w.threshold), now)
	if err != nil {
		return alerting.Step{}, err
	}
	var many error
	if len(list) > maxPerRule {
		// The same ones every time, otherwise alerts would come and go.
		slices.SortFunc(list, func(a, b alerting.Sample) int {
			return cmpText(alerting.InstanceID(w.id, a.Labels), alerting.InstanceID(w.id, b.Labels))
		})
		list, many = list[:maxPerRule], errTooMany
	}
	noData := map[string]bool{}
	early := now.Sub(s.started) < grace
	if lost := alerting.Lost(w.id, w.alerts, list); len(lost) > 0 && (w.op != "" || early) {
		have, err := s.samples(ctx, src, w.query, now)
		if err != nil {
			return alerting.Step{}, err
		}
		for _, id := range lost {
			noData[id] = true
		}
		for _, h := range have {
			delete(noData, alerting.InstanceID(w.id, h.Labels))
		}
		if early {
			for id := range noData {
				w.alerts[id].Missing = -1 // it does not count yet
			}
		}
	}
	return alerting.Advance(w.id, w.alerts, list, noData, w.hold, now), many
}

// changes are what an evaluation has to save.
type changes struct {
	put     []db.PutAlertParams
	gone    []string
	events  []db.AddAlertEventParams
	results []db.SetRuleEvaluatedParams
}

// evaluate evaluates the rules of an organization, or one of them if only is set.
func (s *Service) evaluate(ctx context.Context, org string, disk float64, only string) error {
	q, now := s.Store.Read(), s.Now()
	var count *counted
	if only != "" {
		r, err := q.GetAlertRule(ctx, db.GetAlertRuleParams{OrgID: org, ID: only})
		if meta.NotFound(err) || err == nil && !r.Enabled {
			return nil
		}
		if err != nil {
			return err
		}
		if r.Kind == KindCount { // it may take seconds, and others must not wait
			if count = s.ask(ctx, r, now); ctx.Err() != nil {
				return ctx.Err()
			}
		}
	}
	o := s.org(org)
	o.mu.Lock()
	defer o.mu.Unlock()
	now = s.Now() // it may have waited for others
	rows, err := q.ListAlertRules(ctx, org)
	if err != nil {
		return err
	}
	src, stores, err := s.open(ctx, q, org)
	if err != nil {
		return err
	}
	defer src.release()

	var save changes
	alive := map[string]bool{}
	failing := []alerting.Sample{}
	rows = slices.DeleteFunc(rows, func(r db.AlertRule) bool { return !r.Enabled || s.sleeps(r) })
	working, watched := make([]*working, len(rows)), []logwatch.Rule{}
	for i, r := range rows {
		if working[i], err = workingOf(r); err != nil {
			return err
		}
		if working[i].kind == KindLog {
			watched = append(watched, working[i].watch())
		}
	}
	s.lines.Set(org, watched)
	for i, r := range rows {
		alive[r.ID] = true
		w := working[i]
		if was := o.rules[r.ID]; was != nil {
			w.alerts, w.acks, w.unit = was.alerts, was.acks, was.unit
		}
		o.rules[r.ID] = w
		text := r.LastError
		due := only == "" || only == r.ID
		if w.kind == KindCount { // CountAll looks after them; the rule may have been changed since the count
			due = count != nil && only == r.ID && count.version == r.Version
		}
		if due {
			var step alerting.Step
			var err error
			if w.kind == KindCount {
				step, err = s.stepOfCount(w, count, now)
			} else {
				step, err = s.stepOf(ctx, org, w, src, now)
			}
			if err != nil && ctx.Err() != nil {
				return err
			}
			if text = ""; err != nil {
				text = errorText(err)
				s.failures.Inc()
			}
			at := now.UnixMilli()
			save.results = append(save.results, db.SetRuleEvaluatedParams{LastEvalAt: &at, LastError: text, OrgID: org, ID: r.ID})
			if err == nil || errors.Is(err, errTooMany) { // otherwise the alerts stay as they are
				s.explain(ctx, org, w, step.Fired)
				s.apply(org, w, step, now, &save)
			}
		}
		if text != "" {
			failing = append(failing, alerting.Sample{Labels: map[string]string{"rule": r.Name, "rule_id": r.ID}})
			if r.ProjectID != nil {
				failing[len(failing)-1].Labels[alerting.LabelProject] = *r.ProjectID
			}
		}
	}
	if only == "" {
		list, err := s.hubSamples(ctx, q, org, disk, stores)
		if err != nil {
			return err
		}
		list[hubRule] = failing
		for id, b := range builtIn {
			alive[id] = true
			w := o.rules[id]
			if w == nil {
				w = newBuiltIn(id, b)
				o.rules[id] = w
			}
			s.apply(org, w, alerting.Advance(id, w.alerts, list[id], nil, w.hold, now), now, &save)
		}
		for id := range o.rules {
			if !alive[id] {
				delete(o.rules, id)
			}
		}
	}
	if err := s.save(ctx, org, save); err != nil {
		return err
	}
	if len(save.events) > 0 {
		s.publish(org)
	}
	return s.notify.Update(ctx, org, o.firing())
}

// errorText describes a failure of a rule. Texts for people have no language here, so it is English.
func errorText(err error) string {
	var known *apperr.Error
	if errors.As(err, &known) {
		return i18n.T(i18n.EN, known.Message)
	}
	return err.Error()
}

// hubSamples looks at the state of the hub itself.
func (s *Service) hubSamples(ctx context.Context, q *db.Queries, org string, disk float64, stores map[string]string) (map[string][]alerting.Sample, error) {
	out := map[string][]alerting.Sample{}
	if disk > diskFull {
		out[hubDisk] = []alerting.Sample{{Labels: map[string]string{}, Value: disk}}
	}
	for _, b := range s.Stores.Broken() {
		if b.Org != org {
			continue
		}
		l := map[string]string{"store": b.Store, "kind": b.Kind}
		if project := stores[b.Store]; project != "" {
			l["store"], l[alerting.LabelProject] = project, project
		}
		out[hubStore] = append(out[hubStore], alerting.Sample{Labels: l})
	}
	// Backups and the certificate are the business of the owners of the first organization.
	if first, err := q.FirstOrg(ctx); err != nil {
		return nil, err
	} else if first == org {
		if late, err := instance.Late(ctx, q, s.Now()); err != nil {
			return nil, err
		} else if late {
			out[hubBackup] = []alerting.Sample{{Labels: map[string]string{}}}
		}
		if s.cert != nil {
			if days, overdue := s.cert.Overdue(s.Now()); overdue {
				out[hubCert] = []alerting.Sample{{Labels: map[string]string{}, Value: days}}
			}
		}
	}
	if refused := s.refusals(org, s.Now().Add(-refusedLately)); len(refused) > 0 {
		keys, err := q.ListIngestKeys(ctx, org)
		if err != nil {
			return nil, err
		}
		for _, r := range refused {
			i := slices.IndexFunc(keys, func(k db.ListIngestKeysRow) bool { return k.IngestKey.ID == r.Key })
			if i < 0 {
				continue
			}
			// The reason may change from request to request, so it is not a label.
			l := map[string]string{"key": keys[i].IngestKey.Name, "key_id": r.Key}
			if r.Project != "" {
				l[alerting.LabelProject] = r.Project
			}
			out[hubIngest] = append(out[hubIngest], alerting.Sample{Labels: l})
		}
	}
	channels, err := q.ListChannels(ctx, org)
	if err != nil {
		return nil, err
	}
	for _, c := range channels {
		if c.Enabled && c.LastError != "" {
			out[hubChannel] = append(out[hubChannel], alerting.Sample{Labels: map[string]string{"channel": c.Name, notifier.LabelOfChannelID: c.ID}})
		}
	}
	return out, nil
}

// explain finds out why the things have failed that alerts are about.
func (s *Service) explain(ctx context.Context, org string, w *working, fired []*alerting.Instance) {
	if s.cause == nil || w.kind != KindMetric {
		return
	}
	for _, i := range fired[:min(len(fired), maxCauses)] {
		c, err := s.cause(ctx, org, i.Series)
		if err != nil {
			if ctx.Err() == nil {
				s.Log.WarnContext(ctx, "the cause of an alert is not found", "rule", w.id, "error", err)
			}
			continue // the alert is worth more than its cause
		}
		i.Cause = c
	}
}

// apply takes the result of an evaluation and notes what has to be saved.
func (s *Service) apply(org string, w *working, step alerting.Step, now time.Time, save *changes) {
	event := func(kind string, i *alerting.Instance) {
		save.events = append(save.events, eventOf(org, w, i, kind, now, "", ""))
	}
	for id, i := range step.Now {
		if was := w.alerts[id]; was != nil && was.State == i.State {
			continue
		}
		save.put = append(save.put, putOf(org, w.id, i))
	}
	for id := range w.alerts {
		if step.Now[id] == nil {
			save.gone = append(save.gone, id)
			delete(w.acks, id)
		}
	}
	for _, i := range step.Fired {
		event(EventFired, i)
		if i.Line != nil {
			save.events[len(save.events)-1].Note = i.Line.Text
		} else if i.Cause != nil {
			save.events[len(save.events)-1].Note = i.Cause.Line
		}
	}
	for _, i := range step.Resolved {
		event(EventResolved, i)
	}
	w.alerts = step.Now
}

func putOf(org, rule string, i *alerting.Instance) db.PutAlertParams {
	series, _ := json.Marshal(i.Series) // texts always encode
	p := db.PutAlertParams{OrgID: org, ID: i.ID, RuleID: rule, Series: string(series), State: i.State, Since: i.Since.UnixMilli(), Value: finite(i.Value)}
	if !i.FiredAt.IsZero() {
		at := i.FiredAt.UnixMilli()
		p.FiredAt = &at
	}
	if i.Line != nil {
		line, _ := json.Marshal(i.Line) // it always encodes
		p.Line = string(line)
	}
	if i.Cause != nil {
		cause, _ := json.Marshal(i.Cause) // it always encodes
		p.Cause = string(cause)
	}
	return p
}

// finite replaces values that neither the database nor JSON can hold.
func finite(v float64) float64 {
	switch {
	case math.IsInf(v, 1):
		return math.MaxFloat64
	case math.IsInf(v, -1):
		return -math.MaxFloat64
	case math.IsNaN(v):
		return 0
	}
	return v
}

func eventOf(org string, w *working, i *alerting.Instance, kind string, now time.Time, by, note string) db.AddAlertEventParams {
	all := w.labelsOf(i.Series)
	raw, _ := json.Marshal(all) // texts always encode
	v := finite(i.Value)
	e := db.AddAlertEventParams{
		ID: id.New(), OrgID: org, At: now.UnixMilli(), Kind: kind, AlertID: i.ID, RuleID: w.id, Labels: string(raw), Value: &v, Unit: w.unit, ByName: by, Note: note,
	}
	if p := all[alerting.LabelProject]; p != "" {
		e.ProjectID = &p
	}
	return e
}

func (s *Service) save(ctx context.Context, org string, c changes) error {
	if len(c.put)+len(c.gone)+len(c.events)+len(c.results) == 0 {
		return nil
	}
	return s.Store.Tx(ctx, func(q *db.Queries) error {
		var errs []error
		for _, p := range c.put {
			errs = append(errs, q.PutAlert(ctx, p))
		}
		for _, alertID := range c.gone {
			errs = append(errs, q.DeleteAlert(ctx, db.DeleteAlertParams{OrgID: org, ID: alertID}))
		}
		for _, e := range c.events {
			errs = append(errs, q.AddAlertEvent(ctx, e))
		}
		for _, r := range c.results {
			errs = append(errs, q.SetRuleEvaluated(ctx, r))
		}
		return errors.Join(errs...)
	})
}

// firing lists the firing alerts for the routes.
func (o *orgState) firing() []alerting.Alert {
	out := []alerting.Alert{}
	for _, w := range o.rules {
		for _, i := range w.alerts {
			if i.State != alerting.Firing {
				continue
			}
			all := w.labelsOf(i.Series)
			out = append(out, alerting.Alert{
				ID: i.ID, Rule: w.id, Name: w.name, Severity: w.severity, Project: all[alerting.LabelProject], Labels: all, Summary: w.summary,
				Value: finite(i.Value), Unit: w.unit, FiredAt: i.FiredAt.UTC(), Acked: w.acks[i.ID] != nil, Line: i.Line, Search: w.search(), Cause: i.Cause,
			})
		}
	}
	return out
}

func (s *Service) publish(org string) { s.bus.Publish(org, live.Event{Topic: live.Alerts}) }

// Hurry evaluates the rules of an organization in a moment: something has begun to fail.
func (s *Service) Hurry(org string) {
	s.mu.Lock()
	waits := s.hurried[org]
	s.hurried[org] = true
	s.mu.Unlock()
	if waits {
		return
	}
	s.Go("check-rules", func(ctx context.Context) error {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(together):
		}
		s.mu.Lock()
		delete(s.hurried, org)
		s.mu.Unlock()
		return s.evaluate(ctx, org, s.diskUsed(ctx), "")
	})
}

// Check evaluates one rule now: people want to see at once what a new rule does.
func (s *Service) check(org, rule string) {
	s.Go("check-rule", func(ctx context.Context) error {
		err := s.evaluate(ctx, org, 0, rule)
		s.publish(org)
		return err
	})
}
