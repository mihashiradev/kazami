package ingest

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/common/model"
	"github.com/prometheus/prometheus/model/labels"
	"go.opentelemetry.io/collector/pdata/plog"

	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/platform/realip"
	"github.com/mihashiradev/kazami/internal/store/logs"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/store/metrics"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// Kinds of sources.
const (
	KindOTLP   = "otlp"
	KindRemote = "remote_write"
	KindScrape = "scrape"
	KindSyslog = "syslog"
)

// Signals of a source, as a bit mask.
const (
	SignalMetrics = 1
	SignalLogs    = 2
	SignalTraces  = 4
)

var allSignals = []int{SignalMetrics, SignalLogs, SignalTraces}

// SourceLabel is the hidden label with the id of the source of a series. Answers of the API do not
// show it.
const SourceLabel = "kz_source"

// ClusterLabel is the name of the cluster of a metric.
const ClusterLabel = "cluster"

// Counters of the data of sources, which the hub writes itself.
const (
	MetricSourcePoints = "source_points_total"
	MetricSourceLines  = "source_lines_total"
	MetricSourceSpans  = "source_spans_total"
)

var sourceCounters = map[int]string{SignalMetrics: MetricSourcePoints, SignalLogs: MetricSourceLines, SignalTraces: MetricSourceSpans}

// Reasons to drop data of a source on purpose. The sender is told that all is well.
const (
	Paused   metrics.Reason = "paused"
	Rejected metrics.Reason = "rejected"
	Filtered metrics.Reason = "filtered"
	// TooManySources means that the organization cannot have another source.
	TooManySources metrics.Reason = "too_many_sources"
)

const (
	sourceCache = time.Minute
	maxSources  = 2000 // per organization
	maxPrograms = 10_000
)

// Rule filters series of a source before they are written.
type Rule struct {
	ID      string `json:"id"`
	Type    string `json:"type" enum:"drop_metric,drop_label"`
	Pattern string `json:"pattern" description:"drop_metric: a name of a metric, * is any text; drop_label: a name of a label"`
	Enabled bool   `json:"enabled"`
}

// Rule types.
const (
	DropMetric = "drop_metric"
	DropLabel  = "drop_label"
)

// Seen describes a sender as the hub sees it.
type Seen struct {
	Name, Transport, Addr, Version string
	Senders                        string // syslog: networks as JSON
	Resource                       map[string]string
}

// source is a cached source.
type source struct {
	id, org, project string
	store            manager.Key
	paused, rejected bool
	rules            []Rule
	until            time.Time
}

// keep reports what to do with the data of a source: nothing is written while it is paused or
// rejected.
func (src *source) keep() (bool, metrics.Reason) {
	switch {
	case src.rejected:
		return false, Rejected
	case src.paused:
		return false, Paused
	}
	return true, ""
}

// sourceKey finds a source by what it sends, or by its id if an agent reads it.
type sourceKey struct{ org, kind, identity string }

// activity is what the hub has seen from a source since the last save.
type activity struct {
	org            string
	store          manager.Key
	project        string
	signals        int
	addr, version  string
	sent           map[int]float64 // by signal
	written        map[int]bool
	at             time.Time
	writtenProject string
}

// sources caches the sources of all organizations.
type sources struct {
	mu     sync.Mutex
	byKey  map[sourceKey]*source
	active map[string]*activity // by id
	// programs remembers the last source of a program of remote write, see writeRemote.
	programs map[string]string
	spots    map[spotKey]knownSpot
	round    int
}

func newSources() *sources {
	return &sources{byKey: map[sourceKey]*source{}, active: map[string]*activity{}, programs: map[string]string{}, spots: map[spotKey]knownSpot{}}
}

// ForgetSources makes the hub read the sources of an organization again: one has changed.
func (s *Service) ForgetSources(org string) {
	s.src.mu.Lock()
	defer s.src.mu.Unlock()
	s.src.round++
	maps.DeleteFunc(s.src.byKey, func(k sourceKey, _ *source) bool { return k.org == org })
}

func sourceOfRow(r db.Source, store *string, now time.Time) (*source, error) {
	src := &source{id: r.ID, org: r.OrgID, store: manager.Key{Org: r.OrgID, Store: manager.Unbound}, paused: r.PausedAt != nil, rejected: r.RejectedAt != nil, until: now.Add(sourceCache)}
	if r.ProjectID != nil && store != nil {
		src.project, src.store.Store = *r.ProjectID, *store
	}
	return src, json.Unmarshal([]byte(r.Rules), &src.rules)
}

// source finds the source of data, and registers it if the hub sees it for the first time. A new
// source belongs to the project of its key; without one it is unknown.
func (s *Service) source(ctx context.Context, org, project, keyID, kind, identity string, seen Seen) (*source, error) {
	k := sourceKey{org, kind, identity}
	now := s.Now()
	s.src.mu.Lock()
	src, round := s.src.byKey[k], s.src.round
	s.src.mu.Unlock()
	if src != nil && now.Before(src.until) {
		return src, nil
	}
	find := func() (*source, error) {
		row, err := s.Store.Read().FindSource(ctx, db.FindSourceParams{OrgID: org, Kind: kind, Identity: identity})
		if err != nil {
			return nil, err
		}
		if kind == KindOTLP {
			s.link(ctx, row.Source, seen.Resource)
		}
		return sourceOfRow(row.Source, row.StoreID, now)
	}
	src, err := find()
	if meta.NotFound(err) {
		err = s.Store.Tx(ctx, func(q *db.Queries) error {
			n, err := q.CountSources(ctx, org)
			if err != nil {
				return err
			}
			if n >= maxSources {
				return errTooManySources
			}
			resource, _ := json.Marshal(seen.Resource) // texts always encode
			at := now.UnixMilli()
			row := db.CreateSourceParams{
				OrgID: org, ID: id.New(), Kind: kind, Identity: identity, Name: clip(seen.Name, maxSource), Tags: "[]", Transport: seen.Transport, Addr: seen.Addr,
				Version: clip(seen.Version, 100), Resource: string(resource), Senders: cmp.Or(seen.Senders, "[]"), FirstSeen: &at, LastSeen: &at, CreatedAt: at, UpdatedAt: at,
			}
			if keyID != "" {
				row.IngestKey = &keyID
			}
			if project != "" {
				row.ProjectID = &project
			}
			return q.CreateSource(ctx, row)
		})
		if err == nil {
			src, err = find()
		}
		s.publish(org)
	}
	if err != nil {
		return nil, err
	}
	s.src.mu.Lock()
	if s.src.round == round {
		s.src.byKey[k] = src
	}
	s.src.mu.Unlock()
	return src, nil
}

// shortID is how many characters of the id of a container Docker shows, and gives as its name.
const shortID = 12

// containerID finds the id of the container of a program in the attributes of its resource. Without
// container.id the name of the host tells it, unless the owner has chosen another name.
func containerID(resource map[string]string) string {
	for _, v := range []string{resource["container.id"], resource[attrHost]} {
		if len(v) >= shortID && strings.Trim(v, "0123456789abcdef") == "" {
			return v[:shortID]
		}
	}
	return ""
}

// link finds the containers of a program that sends its data itself. The first ones stay while they
// exist: the same program may work in two places. A choice of a person stays forever.
func (s *Service) link(ctx context.Context, r db.Source, resource map[string]string) {
	short := containerID(resource)
	if short == "" || r.Linked || r.ProjectID == nil {
		return
	}
	err := func() error {
		q := s.Store.Read()
		if r.HostID != nil {
			if ok, err := q.HasContainerGroup(ctx, db.HasContainerGroupParams{OrgID: r.OrgID, HostID: *r.HostID, Name: r.Container}); ok || err != nil {
				return err
			}
		}
		c, err := q.FindDockerContainer(ctx, db.FindDockerContainerParams{OrgID: r.OrgID, ProjectID: r.ProjectID, ShortID: short})
		if meta.NotFound(err) {
			return nil // no agent there, or it has not told about the container yet
		}
		if err != nil {
			return err
		}
		defer s.publish(r.OrgID)
		return s.Store.Tx(ctx, func(q *db.Queries) error {
			return q.LinkSource(ctx, db.LinkSourceParams{HostID: &c.HostID, Container: agentproto.GroupOf(c.Name, c.ComposeProject, c.ComposeService), OrgID: r.OrgID, ID: r.ID})
		})
	}()
	if err != nil && ctx.Err() == nil {
		s.Log.WarnContext(ctx, "the containers of a source are not found", "error", err)
	}
}

var errTooManySources = errors.New("the organization has too many sources; delete those that are not needed")

// noted remembers that a source has sent n points, lines or spans. The registry is updated in the
// background.
func (s *Service) noted(src *source, signal, n int, seen Seen) {
	s.src.mu.Lock()
	defer s.src.mu.Unlock()
	a := s.src.active[src.id]
	if a == nil {
		a = &activity{org: src.org, sent: map[int]float64{}, written: map[int]bool{}}
		s.src.active[src.id] = a
	}
	a.store, a.project = src.store, src.project
	a.signals |= signal
	a.sent[signal] += float64(n)
	a.at = s.Now()
	if seen.Addr != "" {
		a.addr = clip(seen.Addr, 100)
	}
	if seen.Version != "" {
		a.version = clip(seen.Version, 100)
	}
}

// saveActivity writes what sources have sent: the time in the registry and the counters of points,
// lines and spans to the metrics of their projects.
func (s *Service) saveActivity(ctx context.Context, now time.Time) {
	type seenRow struct {
		org, id, addr, version string
		at                     int64
		signals                int
	}
	var rows []seenRow
	todo := map[manager.Key][]metrics.Series{}
	s.src.mu.Lock()
	for sid, a := range s.src.active {
		if now.Sub(a.at) > countIdle {
			delete(s.src.active, sid)
			continue
		}
		if a.at.After(now.Add(-countEvery)) {
			rows = append(rows, seenRow{a.org, sid, a.addr, a.version, a.at.UnixMilli(), a.signals})
		}
		if a.writtenProject != a.project { // a new store: the counter starts again there
			clear(a.written)
			a.writtenProject = a.project
		}
		for _, signal := range allSignals {
			n := a.sent[signal]
			if n == 0 && !a.written[signal] {
				continue
			}
			one := metrics.Series{Labels: sourceCounter(sourceCounters[signal], sid, a.project)}
			if !a.written[signal] {
				a.written[signal] = true
				one.Points = append(one.Points, metrics.Point{T: now.Add(-countEvery).UnixMilli()})
			}
			one.Points = append(one.Points, metrics.Point{T: now.UnixMilli(), V: n})
			todo[a.store] = append(todo[a.store], one)
		}
	}
	s.src.mu.Unlock()
	if len(rows) > 0 {
		if err := s.Store.Tx(ctx, func(q *db.Queries) error {
			for _, r := range rows {
				if err := q.SeeSource(ctx, db.SeeSourceParams{At: r.at, Signals: int64(r.signals), Addr: r.addr, Version: r.version, OrgID: r.org, ID: r.id}); err != nil {
					return err
				}
			}
			return nil
		}); err != nil && ctx.Err() == nil {
			s.Log.ErrorContext(ctx, "the registry of sources is not updated", "error", err)
		}
	}
	for store, series := range todo {
		ref, err := s.Stores.Write(ctx, store)
		if err == nil {
			_, err = ref.Append(ctx, series)
			ref.Release()
		}
		if err != nil && !errors.Is(err, manager.ErrUnknown) && ctx.Err() == nil {
			s.Log.ErrorContext(ctx, "counters of sources are not saved", "error", err)
		}
	}
}

func sourceCounter(name, sourceID, project string) labels.Labels {
	ls := []labels.Label{{Name: model.MetricNameLabel, Value: name}, {Name: "source_id", Value: sourceID}}
	if project != "" {
		ls = append(ls, labels.Label{Name: metrics.ProjectLabel, Value: project})
	}
	return labels.New(ls...)
}

// filter applies the rules of a source to a batch.
func filter(rules []Rule, b *Batch) {
	if len(rules) == 0 {
		return
	}
	var drops, names []string
	for _, r := range rules {
		switch {
		case !r.Enabled:
		case r.Type == DropMetric:
			names = append(names, r.Pattern)
		case r.Type == DropLabel:
			drops = append(drops, r.Pattern)
		}
	}
	out := b.Series[:0]
	for _, one := range b.Series {
		name := ""
		for _, l := range one.Labels {
			if l.Name == model.MetricNameLabel {
				name = l.Value
			}
		}
		if Matches(names, name) {
			b.reject(Filtered, len(one.Points))
			continue
		}
		if len(drops) > 0 {
			kept := one.Labels[:0]
			for _, l := range one.Labels {
				if !contains(drops, l.Name) || l.Name == model.MetricNameLabel {
					kept = append(kept, l)
				}
			}
			one.Labels = kept
		}
		out = append(out, one)
	}
	b.Series = out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Matches reports whether a name fits one of the patterns of drop_metric: * is any text.
func Matches(patterns []string, name string) bool {
	for _, p := range patterns {
		if glob(p, name) {
			return true
		}
	}
	return false
}

// glob compares a text with a pattern in which only * is special.
func glob(pattern, text string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == text
	}
	last := len(parts) - 1
	text, ok := strings.CutPrefix(text, parts[0])
	if !ok || len(text) < len(parts[last]) || !strings.HasSuffix(text, parts[last]) {
		return false
	}
	text = text[:len(text)-len(parts[last])]
	for _, part := range parts[1:last] {
		i := strings.Index(text, part)
		if i < 0 {
			return false
		}
		text = text[i+len(part):]
	}
	return true
}

// writeSource writes the metrics of a source.
func (s *Service) writeSource(ctx context.Context, proto string, k *key, src *source, b Batch, seen Seen) (map[metrics.Reason]int, error) {
	total := points(b)
	if ok, why := src.keep(); !ok {
		b.reject(why, total)
		s.count(proto, k, 0, b.Rejected)
		return nil, nil // the sender must not repeat this
	}
	filter(src.rules, &b)
	own := *k
	own.project, own.store, own.source = src.project, src.store, src.id
	rejected, err := s.write(ctx, proto, &own, b)
	if err == nil {
		s.noted(src, SignalMetrics, total-lost(rejected), seen)
	}
	return rejected, err
}

// seenHTTP describes the sender of a request.
func seenHTTP(r *http.Request, trusted []netip.Prefix) Seen {
	return Seen{Transport: "HTTP", Addr: realip.Of(r, trusted).String(), Version: product(r.UserAgent())}
}

// product keeps the first word of a User-Agent: "OpenTelemetry Collector Contrib/0.104.0 (linux)"
// becomes "OpenTelemetry Collector Contrib/0.104.0".
func product(agent string) string {
	if i := strings.Index(agent, " ("); i > 0 {
		agent = agent[:i]
	}
	return clip(strings.TrimSpace(agent), 100)
}

// identityOTLP names a service: a source of OTLP is a service of a key.
func identityOTLP(keyID, namespace, service string) string {
	if service == "" {
		service = unknownService
	}
	return keyID + "|" + namespace + "|" + service
}

// writeParts writes the metrics of every resource to its source.
func (s *Service) writeParts(ctx context.Context, proto string, k *key, parts []part, from Seen) (map[metrics.Reason]int, error) {
	all := map[metrics.Reason]int{}
	for _, p := range parts {
		seen := from
		seen.Name, seen.Resource = cmp.Or(p.service, unknownService), p.resource
		src, err := s.source(ctx, k.org, k.project, k.id, KindOTLP, identityOTLP(k.id, p.namespace, p.service), seen)
		if errors.Is(err, errTooManySources) {
			all[TooManySources] += points(p.batch)
			continue
		}
		if err != nil {
			return nil, busy(err)
		}
		rejected, err := s.writeSource(ctx, proto, k, src, p.batch, seen)
		if err != nil {
			return nil, err
		}
		for why, n := range rejected {
			all[why] += n
		}
	}
	return all, nil
}

// points counts the points of a batch.
func points(b Batch) (n int) {
	for _, one := range b.Series {
		n += len(one.Points)
	}
	return n
}

// writeLogParts writes the lines of every resource to its source.
func (s *Service) writeLogParts(ctx context.Context, proto string, k *key, ld plog.Logs, from Seen) (map[metrics.Reason]int, error) {
	all := map[metrics.Reason]int{}
	type piece struct {
		src     *source
		seen    Seen
		rows    []logs.Row
		refused int
	}
	var todo []piece
	for _, rl := range ld.ResourceLogs().All() {
		one := plog.NewLogs()
		rl.CopyTo(one.ResourceLogs().AppendEmpty())
		attrs := rl.Resource().Attributes()
		service := attribute(attrs, attrService)
		seen := from
		seen.Name, seen.Resource = cmp.Or(service, unknownService), resourceOf(attrs)
		src, err := s.source(ctx, k.org, k.project, k.id, KindOTLP, identityOTLP(k.id, attribute(attrs, attrNamespace), service), seen)
		if errors.Is(err, errTooManySources) {
			all[TooManySources] += one.LogRecordCount()
			continue
		}
		if err != nil {
			return nil, busy(err)
		}
		rows, refused := fromOTLPLogs(one, "", "", s.Now())
		todo = append(todo, piece{src, seen, rows, refused})
	}
	// A sender repeats a request that was refused, and nobody can tell its lines from new ones. So
	// everything that may refuse it comes before the first line is written.
	if err := s.allowLines(k, ld.LogRecordCount()); err != nil {
		return nil, err
	}
	paid := *k
	paid.paid = true
	for _, p := range todo {
		rejected, err := s.writeSourceLogs(ctx, proto, &paid, p.src, LogBatch{Rows: p.rows}, p.refused, p.seen)
		if err != nil {
			return nil, err
		}
		for why, n := range rejected {
			all[why] += n
		}
	}
	return all, nil
}

// writeSourceLogs writes the lines of a source.
func (s *Service) writeSourceLogs(ctx context.Context, proto string, k *key, src *source, b LogBatch, refused int, seen Seen) (map[metrics.Reason]int, error) {
	if ok, why := src.keep(); !ok {
		s.refusals.WithLabelValues(string(why)).Add(float64(len(b.Rows) + refused))
		return nil, nil
	}
	own := *k
	own.project, own.store, own.source = src.project, src.store, src.id
	rejected, err := s.writeLogs(ctx, proto, &own, b, refused)
	if err == nil {
		s.noted(src, SignalLogs, len(b.Rows)+refused-lost(rejected), seen)
	}
	return rejected, err
}

// common returns the value of a label that all series of a batch share, empty if they do not. A
// metric of a database may have a label cluster of its own.
func common(b Batch, label string) (value string) {
	for i, one := range b.Series {
		own := ""
		for _, l := range one.Labels {
			if l.Name == label {
				own = l.Value
			}
		}
		if own == "" || i > 0 && own != value {
			return ""
		}
		value = own
	}
	return value
}

// identityRemote names a program that sends remote write: a Prometheus or an Alloy of a key. The
// label cluster or prometheus, if a sender adds one to all its series, tells two of them apart.
func identityRemote(keyID, agent string, b Batch) (identity, name string) {
	prog, _, _ := strings.Cut(product(agent), "/")
	for _, label := range []string{"cluster", "prometheus"} {
		if name = common(b, label); name != "" {
			break
		}
	}
	return keyID + "|" + strings.ToLower(prog) + "|" + name, cmp.Or(name, strings.ToLower(prog), "remote_write")
}
