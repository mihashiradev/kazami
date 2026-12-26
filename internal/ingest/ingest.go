// Package ingest accepts metrics, logs and traces from agents and other programs: Prometheus remote write
// and OTLP.
package ingest

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/common/model"
	"github.com/prometheus/prometheus/model/labels"
	"golang.org/x/time/rate"

	"github.com/mihashiradev/kazami/internal/crypto"
	"github.com/mihashiradev/kazami/internal/logmeter"
	"github.com/mihashiradev/kazami/internal/logwatch"
	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/service/hosts"
	"github.com/mihashiradev/kazami/internal/service/live"
	"github.com/mihashiradev/kazami/internal/store/logs"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/store/metrics"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	keyCache   = time.Minute
	touchEvery = time.Minute

	// Points per second. A burst lets an agent send what it has kept during a break.
	keyRate, keyBurst = 100_000, 2_000_000
	orgRate, orgBurst = 300_000, 5_000_000

	maxAhead      = 10 * time.Minute
	maxLabels     = 40
	maxLabelName  = 200
	maxLabelValue = 1024

	maxCompressed = 16 << 20
	maxUnpacked   = 32 << 20
	slotWait      = 5 * time.Second
	busyRetry     = 5 * time.Second
)

// Reasons to refuse a point, in addition to those of the store.
const (
	TooNew    metrics.Reason = "too_new"
	BadLabels metrics.Reason = "labels"
	// TooManyBuckets means a histogram or a summary with more than maxBuckets of them.
	TooManyBuckets metrics.Reason = "too_many_buckets"
	NativeHist     metrics.Reason = "native_histogram"
	Delta          metrics.Reason = "delta"
	// NoTracesHere means that traces are turned off.
	NoTracesHere metrics.Reason = "traces_unsupported"
)

// ErrKey means that the ingest key is wrong or has been revoked.
var ErrKey = errors.New("the ingest key is missing, wrong or revoked")

// BusyError asks the sender to repeat the request later.
type BusyError struct {
	After time.Duration
	Cause error
}

func (e *BusyError) Error() string { return "the hub is busy, repeat later: " + e.Cause.Error() }

func (e *BusyError) Unwrap() error { return e.Cause }

func busy(cause error) error { return &BusyError{busyRetry, cause} }

// Series is what a sender has written, before the hub adds its labels.
type Series struct {
	Labels []labels.Label
	Points []metrics.Point
}

// Meta describes a metric.
type Meta struct{ Name, Type, Unit, Help string }

// Batch is one request in a common form.
type Batch struct {
	Series []Series
	Meta   []Meta
	// Rejected counts what could not be translated.
	Rejected map[metrics.Reason]int
}

func (b *Batch) reject(why metrics.Reason, n int) {
	if n <= 0 {
		return
	}
	if b.Rejected == nil {
		b.Rejected = map[metrics.Reason]int{}
	}
	b.Rejected[why] += n
}

// rejection is the last refusal of a key, shown next to it in the UI.
type rejection struct {
	at           time.Time
	points       int
	reason       string
	org, project string
}

// Service checks keys and writes batches.
type Service struct {
	*core.Core
	trusted []netip.Prefix
	slots   chan struct{}
	reads   chan struct{} // answers of scraped targets that are read at once
	parts   int           // how many parts a request may have
	hosts   *hosts.Service
	checks  Checks
	// boot is different after every start: agents repeat the last data if the hub was restarted.
	boot    string
	engine  *logs.Engine
	bus     *live.Bus
	src     *sources
	scraper scraper
	syslog  syslogState
	// Tail shows new lines to open pages.
	Tail *logs.Tail
	// Watch compares new lines with the rules of alerts.
	Watch *logwatch.Watcher
	// Meter makes metrics of new lines.
	Meter *logmeter.Meter

	mu         sync.Mutex
	keys       map[string]*key // by the text of the key
	round      int             // grows when keys are forgotten
	perKey     map[string]*rate.Limiter
	perOrg     map[string]*rate.Limiter
	rejected   map[string]rejection
	known      map[manager.Key]map[string]known
	places     map[hostKey]*place
	batches    map[batchKey]*batchState
	counts     map[manager.Key]*lineCounts
	requests   map[manager.Key]*spanCounts
	counted    map[countedKey]time.Time // programs whose requests somebody else counts
	batchSweep time.Time
	sweepAt    time.Time

	samples  *prometheus.CounterVec
	lines    *prometheus.CounterVec
	spans    *prometheus.CounterVec
	refusals *prometheus.CounterVec
}

// key is a cached key.
type key struct {
	id, org, project string
	host             string // name, only for data of agents
	cluster          string // name, only for hosts in Kubernetes
	source           string // id, for data of sources
	paid             bool   // the lines have been taken from the limits already
	agent            bool
	created          int64
	store            manager.Key
	until            time.Time
	touched          time.Time
}

// hostKey finds a host by the id that its agent sends.
type hostKey struct{ org, id string }

// place is a cached host.
type place struct {
	hosts.Place
	until   time.Time
	sampled time.Time // when the registry was told about metrics
}

// Options configure the service.
type Options struct {
	// TrustedProxies are the networks whose X-Forwarded-For is believed.
	TrustedProxies []netip.Prefix
	Registry       prometheus.Registerer
	Hosts          *hosts.Service
	// Checks tells agents which addresses to ask, and takes the answers.
	Checks Checks
	Logs   *logs.Engine
	// Bus tells open pages about new sources.
	Bus *live.Bus
	// Meter makes metrics of new lines, one without rules by default.
	Meter *logmeter.Meter
	// Memory is the limit of the hub in bytes, 0 if there is none.
	Memory int64
}

// Checks are sites and other addresses that agents ask for the hub.
type Checks interface {
	Report(ctx context.Context, org string, in *agentproto.Report) ([]*agentproto.CheckTarget, error)
}

// New makes the service.
func New(c *core.Core, o Options) *Service {
	slots, parts := budget(o.Memory)
	if o.Meter == nil {
		o.Meter = logmeter.New()
	}
	s := &Service{
		engine: o.Logs, bus: o.Bus, src: newSources(), scraper: scraper{running: map[string]running{}, wake: make(chan struct{}, 1)}, syslog: syslogState{pending: map[string]*pendingLines{}, conns: map[netip.Addr]int{}}, Tail: logs.NewTail(), Watch: logwatch.New(), Meter: o.Meter, batches: map[batchKey]*batchState{}, counts: map[manager.Key]*lineCounts{},
		requests: map[manager.Key]*spanCounts{}, counted: map[countedKey]time.Time{},
		Core: c, hosts: o.Hosts, checks: o.Checks, boot: id.New(), places: map[hostKey]*place{}, trusted: o.TrustedProxies, slots: make(chan struct{}, slots), parts: parts, reads: make(chan struct{}, slots), keys: map[string]*key{},
		perKey: map[string]*rate.Limiter{}, perOrg: map[string]*rate.Limiter{},
		rejected: map[string]rejection{}, known: map[manager.Key]map[string]known{},
		samples: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "kazami_ingest_samples_total", Help: "Points written, by protocol.",
		}, []string{"proto"}),
		lines: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "kazami_ingest_log_lines_total", Help: "Lines of logs written, by protocol.",
		}, []string{"proto"}),
		spans: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "kazami_ingest_spans_total", Help: "Spans of traces written, by protocol.",
		}, []string{"proto"}),
		refusals: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "kazami_ingest_rejected_total", Help: "Points, lines and spans refused, by reason.",
		}, []string{"reason"}),
	}
	o.Registry.MustRegister(s.samples, s.lines, s.spans, s.refusals)
	return s
}

// slot limits how many requests are unpacked at once.
func (s *Service) slot(ctx context.Context) (release func(), err error) {
	wait := time.NewTimer(slotWait)
	defer wait.Stop()
	select {
	case s.slots <- struct{}{}:
		return func() { <-s.slots }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-wait.C:
		return nil, busy(errors.New("too many requests at once"))
	}
}

// authenticate finds a key by its text.
func (s *Service) authenticate(ctx context.Context, text string, ip netip.Addr) (*key, error) {
	if !strings.HasPrefix(text, string(crypto.TokenIngest)) {
		return nil, ErrKey
	}
	now := s.Now()
	s.mu.Lock()
	k, round := s.keys[text], s.round
	s.mu.Unlock()
	if k == nil || now.After(k.until) {
		row, err := s.Store.Read().FindIngestKey(ctx, s.Keys.TokenHashes(text))
		if meta.NotFound(err) {
			return nil, ErrKey
		}
		if err != nil {
			return nil, err
		}
		found := row.IngestKey
		k = &key{id: found.ID, org: found.OrgID, agent: found.Kind == "agent", created: found.CreatedAt, store: manager.Key{Org: found.OrgID, Store: manager.Unbound}, until: now.Add(keyCache)}
		if found.ProjectID != nil && row.StoreID != nil {
			k.project, k.store.Store = *found.ProjectID, *row.StoreID
		}
		if found.LastUsedAt != nil {
			k.touched = time.UnixMilli(*found.LastUsedAt)
		}
		s.mu.Lock()
		if s.round == round { // otherwise the key may have been revoked while it was read
			s.keys[text] = k
		}
		s.mu.Unlock()
	}
	s.mu.Lock()
	touch := now.Sub(k.touched) >= touchEvery
	if touch {
		k.touched = now
	}
	s.mu.Unlock()
	if touch {
		at := now.UnixMilli()
		if err := s.Store.Tx(ctx, func(q *db.Queries) error {
			return q.TouchIngestKey(ctx, db.TouchIngestKeyParams{LastUsedAt: &at, LastUsedIp: ip.String(), ID: k.id})
		}); err != nil {
			return nil, err
		}
	}
	return k, nil
}

// Forget makes the hub read the keys of an organization again: one of them has been revoked
// or its project has been deleted.
func (s *Service) Forget(org string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.round++
	maps.DeleteFunc(s.keys, func(_ string, k *key) bool { return k.org == org })
	maps.DeleteFunc(s.places, func(k hostKey, _ *place) bool { return k.org == org })
}

// ForgetStore drops what is remembered about the metrics of a deleted project.
func (s *Service) ForgetStore(k manager.Key) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.known, k)
}

// LastRejection returns the last refusal of a key since the start of the hub.
func (s *Service) LastRejection(keyID string) (at time.Time, points int, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.rejected[keyID]
	return r.at, r.points, r.reason
}

// Refusal is a key whose data the hub does not take.
type Refusal struct{ Key, Project, Reason string }

// Refusals returns the keys of an organization whose data was refused not long ago.
func (s *Service) Refusals(org string, since time.Time) (out []Refusal) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, r := range s.rejected {
		if r.org == org && r.at.After(since) {
			out = append(out, Refusal{id, r.project, r.reason})
		}
	}
	return out
}

type bucket struct {
	all          map[string]*rate.Limiter
	name         string
	speed, burst int
}

// allow takes points from the buckets of the key and of the organization.
func (s *Service) allow(k *key, points int) error {
	return s.take(points, "too many points per second", bucket{s.perKey, k.id, keyRate, keyBurst}, bucket{s.perOrg, k.org, orgRate, orgBurst})
}

// allowLines does the same with lines of logs, which also have a limit for the whole hub.
func (s *Service) allowLines(k *key, lines int) error {
	const prefix = "lines:"
	return s.take(lines, "too many lines per second", bucket{s.perKey, prefix + k.id, keyLines, keyLinesBurst},
		bucket{s.perOrg, prefix + k.org, orgLines, orgLinesBurst}, bucket{s.perOrg, prefix, hubLines, hubLinesBurst})
}

func (s *Service) take(n int, why string, buckets ...bucket) error {
	now := s.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if now.After(s.sweepAt) {
		// Nothing here is needed once a sender has been silent for an hour.
		s.sweepAt = now.Add(time.Hour)
		maps.DeleteFunc(s.keys, func(_ string, k *key) bool { return now.After(k.until) })
		maps.DeleteFunc(s.places, func(_ hostKey, p *place) bool { return now.After(p.until) })
		full := func(_ string, l *rate.Limiter) bool { return l.TokensAt(now) >= float64(l.Burst()) }
		maps.DeleteFunc(s.perKey, full)
		maps.DeleteFunc(s.perOrg, full)
	}
	var taken []*rate.Reservation
	for _, b := range buckets {
		l := b.all[b.name]
		if l == nil {
			l = rate.NewLimiter(rate.Limit(b.speed), b.burst)
			b.all[b.name] = l
		}
		r := l.ReserveN(now, min(n, b.burst))
		if wait := r.DelayFrom(now); wait > 0 {
			r.CancelAt(now)
			for _, r := range taken {
				r.CancelAt(now)
			}
			return &BusyError{wait, errors.New(why)}
		}
		taken = append(taken, r)
	}
	return nil
}

// write stores a batch. The result tells what was refused; those points must not be sent again.
func (s *Service) write(ctx context.Context, proto string, k *key, b Batch) (map[metrics.Reason]int, error) {
	total := 0
	for _, one := range b.Series {
		total += len(one.Points)
	}
	if err := s.allow(k, total); err != nil {
		return nil, err
	}
	series := s.prepare(k, &b)
	if len(series) > 0 {
		ref, err := s.Stores.Write(ctx, k.store)
		if errors.Is(err, manager.ErrUnknown) {
			s.Forget(k.org) // the project has just been deleted, the key belongs to no project now
		}
		if err != nil {
			return nil, busy(err)
		}
		refused, err := ref.Append(ctx, series)
		ref.Release()
		if err != nil {
			return nil, err
		}
		for why, n := range refused {
			b.reject(why, n)
		}
	}
	if err := s.describe(ctx, k.store, b.Meta); err != nil {
		// The points are written, so the sender must not repeat them.
		s.Log.ErrorContext(ctx, "descriptions of metrics are not saved", "error", err)
	}
	s.count(proto, k, total, b.Rejected)
	return b.Rejected, nil
}

func (s *Service) count(proto string, k *key, total int, rejected map[metrics.Reason]int) {
	n := s.refused(k, rejected)
	s.samples.WithLabelValues(proto).Add(float64(max(0, total-n)))
}

// refused counts what was not written and shows it next to the key.
func (s *Service) refused(k *key, rejected map[metrics.Reason]int) (lost int) {
	var reasons []string
	for why, n := range rejected {
		s.refusals.WithLabelValues(string(why)).Add(float64(n))
		if intended(why) {
			continue // a repeated request is normal, the rest is what people have chosen
		}
		lost += n
		reasons = append(reasons, string(why))
	}
	if lost == 0 {
		return 0
	}
	main := slices.MaxFunc(reasons, func(a, b string) int { return rejected[metrics.Reason(a)] - rejected[metrics.Reason(b)] })
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rejected[k.id] = rejection{s.Now(), lost, main, k.org, k.project}
	return lost
}

// prepare checks labels and times and adds the labels of the hub.
func (s *Service) prepare(k *key, b *Batch) []metrics.Series {
	now := s.Now()
	oldest, newest := now.Add(-metrics.Window).UnixMilli(), now.Add(maxAhead).UnixMilli()
	out := make([]metrics.Series, 0, len(b.Series))
	for _, one := range b.Series {
		ls, ok := stamp(one.Labels, k.project, k.host, k.cluster, k.source)
		if !ok {
			b.reject(BadLabels, len(one.Points))
			continue
		}
		if ls.Get(model.MetricNameLabel) == MetricSpanCalls {
			s.foreign(k.store, ls)
		}
		points := one.Points[:0]
		for _, p := range one.Points {
			switch {
			case p.T < oldest:
				b.reject(metrics.TooOld, 1)
			case p.T > newest:
				b.reject(TooNew, 1)
			default:
				points = append(points, p)
			}
		}
		if len(points) > 0 {
			out = append(out, metrics.Series{Labels: ls, Points: points})
		}
	}
	return out
}

// stamp makes the labels that are stored. The label "project" and labels that start with "kz_"
// belong to the hub, a sender cannot set them. The label "host" belongs to the hub if the data
// comes from an agent, and so does "cluster" if the host is a node of Kubernetes.
func stamp(in []labels.Label, project, host, cluster, source string) (labels.Labels, bool) {
	if len(in) > 2*maxLabels { // some may be empty
		return labels.EmptyLabels(), false
	}
	out := make([]labels.Label, 0, len(in)+3)
	named := false
	has := func(name string) bool {
		return slices.ContainsFunc(in, func(l labels.Label) bool { return l.Name == name })
	}
	for _, l := range in {
		if l.Value == "" || strings.HasPrefix(l.Name, "kz_") {
			continue
		}
		if l.Name == metrics.ProjectLabel || l.Name == metrics.HostLabel && host != "" || l.Name == ClusterLabel && cluster != "" {
			for l.Name = "exported_" + l.Name; has(l.Name); {
				l.Name = "exported_" + l.Name
			}
		}
		if len(l.Name) > maxLabelName || len(l.Value) > maxLabelValue || !valid(l) {
			return labels.EmptyLabels(), false
		}
		named = named || l.Name == model.MetricNameLabel
		out = append(out, l)
	}
	if !named || len(out) > maxLabels {
		return labels.EmptyLabels(), false
	}
	if project != "" {
		out = append(out, labels.Label{Name: metrics.ProjectLabel, Value: project})
	}
	if host != "" {
		out = append(out, labels.Label{Name: metrics.HostLabel, Value: host})
	}
	if cluster != "" {
		out = append(out, labels.Label{Name: ClusterLabel, Value: cluster})
	}
	if source != "" {
		out = append(out, labels.Label{Name: SourceLabel, Value: source})
	}
	ls := labels.New(out...)
	_, twice := ls.HasDuplicateLabelNames()
	return ls, !twice
}

// summary lists reasons for a log of the sender.
func summary(rejected map[metrics.Reason]int) string {
	parts := make([]string, 0, len(rejected))
	for _, why := range slices.Sorted(maps.Keys(rejected)) {
		if !intended(why) {
			parts = append(parts, fmt.Sprintf("%s: %d", why, rejected[why]))
		}
	}
	return strings.Join(parts, ", ")
}

func lost(rejected map[metrics.Reason]int) (n int) {
	for why, count := range rejected {
		if !intended(why) {
			n += count
		}
	}
	return n
}

// intended reports whether data was dropped on purpose: the sender has done nothing wrong.
func intended(why metrics.Reason) bool {
	return why == metrics.Duplicate || why == Paused || why == Rejected || why == Filtered
}

func (s *Service) publish(org string) {
	if s.bus != nil {
		s.bus.Publish(org, live.Event{Topic: live.Sources})
	}
}

func valid(l labels.Label) bool {
	return l.Name != "" && utf8.ValidString(l.Name) && utf8.ValidString(l.Value)
}
