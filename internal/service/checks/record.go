package checks

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/prometheus/common/model"
	"github.com/prometheus/prometheus/model/labels"
	"github.com/prometheus/prometheus/model/value"

	"github.com/mihashiradev/kazami/internal/platform/safenet"
	"github.com/mihashiradev/kazami/internal/probe"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/store/metrics"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	hubAtOnce   = 50
	reloadEvery = 30 * time.Second
	cleanEvery  = time.Hour
	// history is for how long days and incidents are kept.
	history = 400 * 24 * time.Hour

	// checkLabel holds the id of a check, answers do not show it.
	checkLabel = "kz_check"
	// fromHub is who asks if it is not an agent.
	fromHub = "hub"

	maxResults = 5000 // of one check in a report
	maxCode    = 40
	// maxTime is the end of the year 9999.
	maxTime = 253402300799000
)

// way is how the hub gets to addresses.
func (s *Service) way() probe.Way {
	return probe.Way{
		Dial:    s.Net.DialContext,
		Allow:   func(a netip.Addr) error { return s.Net.Check(a) },
		Blocked: func(err error) bool { return errors.Is(err, safenet.ErrBlocked) },
	}
}

// Run makes the checks of the hub until ctx is done.
func (s *Service) Run(ctx context.Context) error {
	defer s.runner.Wait()
	tick := time.NewTicker(reloadEvery)
	defer tick.Stop()
	var cleaned time.Time
	for {
		if err := s.reload(ctx); err != nil && ctx.Err() == nil {
			s.Log.ErrorContext(ctx, "checks are not read", "error", err)
		}
		if now := s.Now(); now.Sub(cleaned) >= cleanEvery {
			cleaned = now
			old := now.Add(-history)
			at := old.UnixMilli()
			if err := s.Store.Tx(ctx, func(q *db.Queries) error {
				return errors.Join(q.DeleteOldCheckDays(ctx, old.UTC().Format(time.DateOnly)), q.DeleteOldIncidents(ctx, &at))
			}); err != nil && ctx.Err() == nil {
				s.Log.ErrorContext(ctx, "old results of checks are not deleted", "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		case <-s.wake:
		}
	}
}

func probeOf(c db.Check) (probe.Check, error) {
	out := probe.Check{Kind: c.Kind, Target: c.Target}
	return out, json.Unmarshal([]byte(c.Options), &out.Options)
}

func (s *Service) reload(ctx context.Context) error {
	if !s.Checks.On() {
		s.runner.Set(ctx, nil)
		return nil
	}
	rows, err := s.Store.Read().ListHubChecks(ctx)
	if err != nil {
		return err
	}
	list := make([]probe.Job, 0, len(rows))
	for _, r := range rows {
		c, err := probeOf(r)
		if err != nil {
			return err
		}
		list = append(list, probe.Job{ID: r.OrgID + "/" + r.ID, Version: r.VersionN, Every: time.Duration(r.IntervalS) * time.Second, Check: c})
	}
	s.runner.Set(ctx, list)
	return nil
}

func (s *Service) done(ctx context.Context, j probe.Job, r probe.Result) {
	org, checkID, _ := strings.Cut(j.ID, "/")
	r.At = s.Now().Add(-time.Since(r.At)) // by the clock of the service, tests move it
	if err := s.record(ctx, org, checkID, j.Version, []probe.Result{r}); err != nil && ctx.Err() == nil {
		s.Log.ErrorContext(ctx, "a result of a check is not saved", "check", checkID, "error", err)
	}
}

// Report takes the results of an agent and tells it what to check. Results that have come twice
// are not counted twice.
func (s *Service) Report(ctx context.Context, org string, in *agentproto.Report) ([]*agentproto.CheckTarget, error) {
	if in.GetAgent().GetChecks() != agentproto.ChecksOn || !s.Checks.On() {
		return nil, nil
	}
	type of struct {
		id      string
		version int64
	}
	host := in.GetHostId()
	rows, err := s.Store.Read().ListHostChecks(ctx, db.ListHostChecksParams{OrgID: org, HostID: &host})
	if err != nil {
		return nil, err
	}
	all := map[of][]probe.Result{}
	for _, r := range in.GetChecks() {
		k := of{r.GetId(), int64(r.GetVersion())} //nolint:gosec // a wrong one fits no check
		if len(all[k]) < maxResults {
			all[k] = append(all[k], resultOf(r))
		}
	}
	var out []*agentproto.CheckTarget
	for _, r := range rows {
		// Only checks of this host are here, so an agent cannot speak for others.
		if list := all[of{r.ID, r.VersionN}]; len(list) > 0 {
			if err := s.record(ctx, org, r.ID, r.VersionN, list); err != nil {
				return nil, err
			}
		}
		c, err := probeOf(r)
		if err != nil {
			return nil, err
		}
		out = append(out, &agentproto.CheckTarget{
			Id: r.ID, Version: uint64(r.VersionN), Kind: c.Kind, Target: c.Target, IntervalS: uint32(r.IntervalS), TimeoutS: uint32(c.TimeoutS), //nolint:gosec // checked before they are saved
			Method: c.Method, Status: c.Status, Text: c.Text, NoText: c.NoText, Insecure: c.Insecure, Tls: c.TLS, Record: c.Record, Expect: c.Expect, Server: c.Server,
		})
	}
	return out, nil
}

func resultOf(r *agentproto.CheckResult) probe.Result {
	us := func(n uint64) time.Duration {
		return time.Duration(min(n, uint64(time.Hour/time.Microsecond))) * time.Microsecond
	}
	at := func(ms int64) time.Time {
		if ms <= 0 || ms > maxTime {
			return time.Time{}
		}
		return time.UnixMilli(ms)
	}
	return probe.Result{
		At: time.UnixMilli(r.GetAtMs()), Took: us(r.GetTookUs()), Code: clip(r.GetCode()), Detail: clip(r.GetDetail()), Status: int(min(r.GetStatus(), 999)),
		CertFrom: at(r.GetCertFromMs()), CertTo: at(r.GetCertToMs()),
		Phases: probe.Phases{DNS: us(r.GetDnsUs()), Connect: us(r.GetConnectUs()), TLS: us(r.GetTlsUs()), Wait: us(r.GetWaitUs()), Read: us(r.GetReadUs())},
	}
}

// clip keeps only what a code may have.
func clip(s string) string {
	for i := range len(s) {
		if c := s[i]; i == maxCode || (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '_' {
			return s[:i]
		}
	}
	return s
}

// record saves results of one check, the oldest first: the state, the days, the incidents and the metrics.
func (s *Service) record(ctx context.Context, org, checkID string, version int64, list []probe.Result) error {
	slices.SortStableFunc(list, func(a, b probe.Result) int { return cmp.Compare(a.At.UnixMilli(), b.At.UnixMilli()) })
	var row db.GetWorkingCheckRow
	var taken []probe.Result
	news, turned := false, false
	err := s.Store.Tx(ctx, func(q *db.Queries) (err error) {
		taken, news, turned = nil, false, false
		row, err = q.GetWorkingCheck(ctx, db.GetWorkingCheckParams{OrgID: org, ID: checkID})
		if meta.NotFound(err) {
			return nil
		}
		c := &row.Check
		if err != nil || c.VersionN != version || c.PausedAt != nil {
			return err // the check has been changed while the answer was on its way
		}
		loc, now := s.location(row.Timezone), s.Now().UnixMilli()
		for _, r := range list {
			at := min(r.At.UnixMilli(), now) // the clock of a machine may be fast
			if c.LastAt != nil && at <= *c.LastAt || at < now-history.Milliseconds() {
				continue
			}
			r.At = time.UnixMilli(at)
			state, good, took := Down, int64(0), int64(0)
			if r.OK() {
				state, good, took = Up, 1, r.Took.Microseconds()
			}
			if err := q.AddCheckDay(ctx, db.AddCheckDayParams{OrgID: org, CheckID: checkID, Day: r.At.In(loc).Format(time.DateOnly), Good: good, TookUs: took}); err != nil {
				return err
			}
			news = news || c.State != state || c.Code != r.Code || c.Detail != r.Detail
			if c.State != state {
				turned = turned || c.State != "" || state == Down
				if state == Down {
					err = q.StartIncident(ctx, db.StartIncidentParams{OrgID: org, CheckID: checkID, StartedAt: at, Code: r.Code, Detail: r.Detail})
				} else {
					err = q.EndIncidents(ctx, db.EndIncidentsParams{EndedAt: &at, OrgID: org, CheckID: checkID})
				}
				if err != nil {
					return err
				}
				c.State, c.Since = state, &at
			}
			c.LastAt, c.TookUs, c.Code, c.Detail, c.Status = &at, r.Took.Microseconds(), r.Code, r.Detail, int64(r.Status)
			if !r.CertTo.IsZero() {
				from, to := r.CertFrom.UnixMilli(), r.CertTo.UnixMilli()
				c.CertFrom, c.CertTo = &from, &to
			} else if r.OK() { // while a site is down, its certificate still ends
				c.CertFrom, c.CertTo = nil, nil
			}
			taken = append(taken, r)
		}
		if len(taken) == 0 {
			return nil
		}
		return q.SetCheckResult(ctx, db.SetCheckResultParams{
			State: c.State, Since: c.Since, LastAt: c.LastAt, TookUs: c.TookUs, Code: c.Code, Detail: c.Detail, Status: c.Status, CertFrom: c.CertFrom, CertTo: c.CertTo, OrgID: org, ID: checkID,
		})
	})
	if err != nil || len(taken) == 0 {
		return err
	}
	k := manager.Key{Org: org, Store: manager.Unbound}
	if row.StoreID != nil {
		k.Store = *row.StoreID
	}
	if err := s.write(ctx, k, seriesOf(row, taken)); err != nil && !errors.Is(err, manager.ErrUnknown) {
		return err
	}
	if news {
		s.publish(org)
	}
	if turned {
		s.alarm(org)
	}
	return nil
}

func (s *Service) write(ctx context.Context, k manager.Key, list []metrics.Series) error {
	ref, err := s.Stores.Write(ctx, k)
	if err != nil {
		return err
	}
	defer ref.Release()
	_, err = ref.Append(ctx, list)
	return err
}

// seriesOf turns results into metrics with the names of the blackbox exporter. A failure has no
// time of an answer, so the graph gets a hole there.
func seriesOf(row db.GetWorkingCheckRow, list []probe.Result) []metrics.Series {
	c := row.Check
	from := row.HostName
	if c.HostID == nil {
		from = fromHub
	}
	common := []labels.Label{{Name: checkLabel, Value: c.ID}, {Name: "check", Value: c.Name}, {Name: "target", Value: c.Target}, {Name: "kind", Value: c.Kind}, {Name: "from", Value: from}}
	if c.ProjectID != nil {
		common = append(common, labels.Label{Name: metrics.ProjectLabel, Value: *c.ProjectID})
	}
	var out []metrics.Series
	add := func(name string, of func(r probe.Result) (float64, bool), more ...labels.Label) {
		one := metrics.Series{Labels: labels.New(append(append([]labels.Label{{Name: model.MetricNameLabel, Value: name}}, common...), more...)...)}
		for _, r := range list {
			v, ok := of(r)
			if !ok {
				v = math.Float64frombits(value.StaleNaN)
			}
			one.Points = append(one.Points, metrics.Point{T: r.At.UnixMilli(), V: v})
		}
		out = append(out, one)
	}
	add("probe_success", func(r probe.Result) (float64, bool) {
		if r.OK() {
			return 1, true
		}
		return 0, true
	})
	add("probe_duration_seconds", func(r probe.Result) (float64, bool) { return r.Took.Seconds(), r.OK() })
	if c.Kind == probe.HTTP {
		add("probe_http_status_code", func(r probe.Result) (float64, bool) { return float64(r.Status), r.Status != 0 })
		for name, of := range map[string]func(probe.Phases) time.Duration{
			"resolve": func(p probe.Phases) time.Duration { return p.DNS }, "connect": func(p probe.Phases) time.Duration { return p.Connect },
			"tls": func(p probe.Phases) time.Duration { return p.TLS }, "processing": func(p probe.Phases) time.Duration { return p.Wait },
			"transfer": func(p probe.Phases) time.Duration { return p.Read },
		} {
			add("probe_http_duration_seconds", func(r probe.Result) (float64, bool) { return of(r.Phases).Seconds(), r.OK() }, labels.Label{Name: "phase", Value: name})
		}
	}
	if c.CertFrom != nil && c.CertTo != nil {
		add("probe_ssl_earliest_cert_expiry", func(probe.Result) (float64, bool) { return float64(*c.CertTo) / 1000, true })
		add("probe_ssl_cert_left_percent", func(r probe.Result) (float64, bool) {
			return float64(*c.CertTo-r.At.UnixMilli()) / float64(max(1, *c.CertTo-*c.CertFrom)) * 100, true
		})
	}
	return out
}
