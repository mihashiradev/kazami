package ingest

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/prometheus/model/labels"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/plog"

	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/internal/store/logs"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/metrics"
)

const (
	// Lines per second. A burst lets an agent send what it has kept during a break. The engine
	// keeps fresh lines in memory for every project, so there is a limit for the whole hub too.
	keyLines, keyLinesBurst = 50_000, 1_000_000
	orgLines, orgLinesBurst = 100_000, 2_000_000
	hubLines, hubLinesBurst = 200_000, 1_000_000

	maxMessage   = 256 << 10
	maxAttrs     = 60
	maxAttrName  = 128
	maxAttrValue = 4 << 10
	maxSource    = 200

	fullRetry = time.Minute
	// How long the ids of accepted batches are remembered.
	batchMemory = 10 * time.Minute

	countEvery = 15 * time.Second
	countIdle  = time.Hour

	unknownService = "unknown_service"
	// MetricLines counts the lines of every source by level. The hub writes it.
	MetricLines = "log_lines_total"
)

// NoSource means that the hub cannot tell who has written the line.
const NoSource metrics.Reason = "no_source"

// LogBatch is one request with logs.
type LogBatch struct {
	ID string
	// Replay means that the hub may have some of the lines.
	Replay bool
	Rows   []logs.Row
}

// batchKey names a batch of an agent.
type batchKey struct {
	store manager.Key
	id    string
}

type batchState struct {
	at   time.Time
	done bool
}

type countKey struct {
	logs.Source
	service, compose, namespace, level string
}

// lineCount is the counter of one series of MetricLines.
type lineCount struct {
	n    float64
	last time.Time
	seen bool // it has been written at least once
}

type lineCounts struct {
	project string
	by      map[countKey]*lineCount
}

var levelNames = map[string]string{
	"trace": "debug", "debug": "debug", "verbose": "debug", "info": "info", "information": "info", "notice": "info",
	"warn": "warn", "warning": "warn", "error": "error", "err": "error", "fatal": "error", "critical": "error", "crit": "error", "alert": "error", "emergency": "error", "panic": "error",
}

func levelOf(number plog.SeverityNumber, text string) string {
	switch {
	case number >= plog.SeverityNumberError:
		return "error"
	case number >= plog.SeverityNumberWarn:
		return "warn"
	case number >= plog.SeverityNumberInfo:
		return "info"
	case number > plog.SeverityNumberUnspecified:
		return "debug"
	}
	if level := levelNames[strings.ToLower(strings.TrimSpace(text))]; level != "" {
		return level
	}
	return "info"
}

func attribute(m pcommon.Map, names ...string) string {
	for _, name := range names {
		if v, ok := m.Get(name); ok {
			if s := v.AsString(); s != "" {
				return s
			}
		}
	}
	return ""
}

// attrList turns attributes into fields of a line.
type attrList []logs.Attr

func (l *attrList) add(name, value string) { l.addBut(nil, name, value) }

// addBut adds a field if it is not among those that all lines of a resource share.
func (l *attrList) addBut(shared attrList, name, value string) {
	if value == "" || name == "" || len(*l)+len(shared) >= maxAttrs {
		return
	}
	if name = clip(name, maxAttrName); logs.Reserved(name) {
		name = "attr." + name
	}
	for _, list := range []attrList{shared, *l} {
		for _, a := range list {
			if a.Name == name {
				return
			}
		}
	}
	*l = append(*l, logs.Attr{Name: name, Value: clip(value, maxAttrValue)})
}

func (l *attrList) all(shared attrList, m pcommon.Map, skip ...string) {
	for name, v := range m.All() {
		known := false
		for _, s := range skip {
			known = known || s == name
		}
		if !known && len(*l)+len(shared) < maxAttrs {
			l.addBut(shared, name, v.AsString())
		}
	}
}

// sourceOf finds out who has written the lines of a resource. host is set for agents: the hub
// knows the name of their host and of its cluster itself.
func sourceOf(res pcommon.Map, host, cluster string) (logs.Source, attrList, bool) {
	var common attrList
	if host != "" {
		switch attribute(res, "kazami.source") {
		case logs.Container:
			common.add("image", attribute(res, "container.image.name"))
			stack := "compose"
			if pod := attribute(res, "k8s.pod.name"); pod != "" {
				stack = "namespace"
				common.add("pod", pod)
				common.add("cluster", cluster)
			}
			common.add(stack, attribute(res, "compose.project"))
			name := clip(attribute(res, "container.name"), maxSource)
			common.add("service", cmp.Or(attribute(res, "compose.service"), name)) // a container alone is a service too
			if stack == "compose" {                                                // a pod has a name for that
				common.add("container_id", clip(attribute(res, "container.id"), 12))
			}
			return logs.Source{Type: logs.Container, Host: host, Name: name}, common, name != ""
		case logs.System:
			return logs.Source{Type: logs.System, Host: host, Name: logs.Journal}, common, true
		case logs.File:
			name := clip(attribute(res, "kazami.log.name"), maxSource)
			common.add("file", attribute(res, "log.file.path"))
			return logs.Source{Type: logs.File, Host: host, Name: name}, common, name != ""
		}
		return logs.Source{}, nil, false
	}
	name := clip(attribute(res, attrService, "k8s.container.name", "container.name"), maxSource)
	if name == "" {
		name = unknownService
	}
	common.all(nil, res, attrService, attrHost, "telemetry.sdk.name", "telemetry.sdk.language", "telemetry.sdk.version")
	return logs.Source{Type: logs.Program, Host: clip(attribute(res, attrHost), maxSource), Name: name}, common, true
}

// fromOTLPLogs translates a request. The number of a line is its place in the request, so that
// a repeated request gives the same numbers.
func fromOTLPLogs(ld plog.Logs, host, cluster string, now time.Time) (rows []logs.Row, refused int) {
	rows = make([]logs.Row, 0, ld.LogRecordCount())
	number := -1
	for _, rl := range ld.ResourceLogs().All() {
		source, common, ok := sourceOf(rl.Resource().Attributes(), host, cluster)
		for _, sl := range rl.ScopeLogs().All() {
			for _, r := range sl.LogRecords().All() {
				number++
				if !ok {
					refused++
					continue
				}
				row := logs.Row{Source: source, Number: number, Time: now, Level: levelOf(r.SeverityNumber(), r.SeverityText())}
				switch {
				case r.Timestamp() > 0:
					row.Time = r.Timestamp().AsTime()
				case r.ObservedTimestamp() > 0:
					row.Time = r.ObservedTimestamp().AsTime()
				}
				if row.Message = r.Body().AsString(); row.Message == "" {
					row.Message = r.EventName()
				}
				row.Message = clip(row.Message, maxMessage)
				if !r.TraceID().IsEmpty() {
					row.TraceID = r.TraceID().String()
				}
				if !r.SpanID().IsEmpty() {
					row.SpanID = r.SpanID().String()
				}
				var own attrList
				if v := attribute(r.Attributes(), "log.iostream"); v != "" {
					own.addBut(common, "stream", v)
				}
				own.all(common, r.Attributes(), "log.iostream")
				if host == "" {
					own.addBut(common, "scope", sl.Scope().Name())
				}
				row.Attrs, row.Shared = own, common
				if row.Message == "" && len(own) == 0 {
					continue // nothing to show
				}
				rows = append(rows, row)
			}
		}
	}
	return rows, refused
}

// begin remembers that a batch is being written. known means that it has been written already.
func (s *Service) begin(k batchKey) (known bool, err error) {
	now := s.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if now.Sub(s.batchSweep) > batchMemory {
		s.batchSweep = now
		maps.DeleteFunc(s.batches, func(_ batchKey, b *batchState) bool { return now.Sub(b.at) > batchMemory })
	}
	if b := s.batches[k]; b != nil {
		if !b.done {
			return false, busy(errors.New("the same batch is being written"))
		}
		return true, nil
	}
	s.batches[k] = &batchState{at: now}
	return false, nil
}

func (s *Service) end(k batchKey, written bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !written {
		delete(s.batches, k)
	} else if b := s.batches[k]; b != nil {
		b.done = true
	}
}

// writeLogs stores a batch. The result tells what was refused; those lines must not be sent again.
func (s *Service) writeLogs(ctx context.Context, proto string, k *key, b LogBatch, refused int) (rejected map[metrics.Reason]int, err error) {
	rejected = map[metrics.Reason]int{}
	if refused > 0 {
		rejected[NoSource] = refused
	}
	total := len(b.Rows) + refused
	if !k.paid {
		if err := s.allowLines(k, total); err != nil {
			return nil, err
		}
	}
	if b.ID == "" {
		b.ID = id.New()
	} else {
		at := batchKey{k.store, b.ID}
		known, wait := s.begin(at)
		if known || wait != nil {
			return rejected, wait
		}
		defer func() { s.end(at, err == nil) }()
	}
	if len(b.Rows) == 0 {
		s.countLines(proto, k, total, rejected)
		return rejected, nil
	}
	ref, err := s.Stores.WriteLogs(ctx, k.store)
	if errors.Is(err, manager.ErrUnknown) {
		s.Forget(k.org) // the project has just been deleted, the key belongs to no project now
	}
	if err != nil {
		return nil, busy(err)
	}
	defer ref.Release()

	now := s.Now()
	rows := b.Rows[:0]
	for _, r := range b.Rows {
		switch {
		case r.Time.After(now.Add(logs.Ahead)):
			rejected[TooNew]++
		case !ref.Fits(r.Time, now):
			rejected[metrics.TooOld]++
		default:
			rows = append(rows, r)
		}
	}
	if b.Replay && len(rows) > 0 {
		if rows, err = s.missing(ctx, ref.Store, b.ID, rows); err != nil {
			return nil, busy(err)
		}
	}
	if len(rows) > 0 {
		if err := ref.Write(b.ID, rows); err != nil {
			if errors.Is(err, logs.ErrFull) {
				return nil, &BusyError{fullRetry, err}
			}
			return nil, err
		}
		s.Tail.Publish(k.store.String(), b.ID, rows)
		s.Watch.See(k.org, k.project, b.ID, rows, now)
		s.addCounts(k, rows)
		s.Meter.See(ctx, k.store, rows, now)
	}
	s.countLines(proto, k, total, rejected)
	return rejected, nil
}

// missing leaves the lines that are not in the store yet: the hub was restarted and does not
// know which of the last lines had reached the disk.
func (s *Service) missing(ctx context.Context, store *logs.Store, batch string, rows []logs.Row) ([]logs.Row, error) {
	from, to := rows[0].Time, rows[0].Time
	for _, r := range rows {
		if r.Time.Before(from) {
			from = r.Time
		}
		if r.Time.After(to) {
			to = r.Time
		}
	}
	have, err := s.engine.Written(ctx, store, batch, from, to)
	if err != nil {
		return nil, err
	}
	out := make([]logs.Row, 0, len(rows))
	for _, r := range rows {
		if !have[r.Number] {
			out = append(out, r)
		}
	}
	return out, nil
}

func (s *Service) countLines(proto string, k *key, total int, rejected map[metrics.Reason]int) {
	n := s.refused(k, rejected)
	s.lines.WithLabelValues(proto).Add(float64(max(0, total-n)))
}

// addCounts counts lines for the metric of the project.
func (s *Service) addCounts(k *key, rows []logs.Row) {
	now := s.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	of := s.counts[k.store]
	if of == nil {
		of = &lineCounts{by: map[countKey]*lineCount{}}
		s.counts[k.store] = of
	}
	of.project = k.project
	for _, r := range rows {
		at := countKey{Source: r.Source, level: r.Level}
		at.service, at.compose, at.namespace = r.Program()
		c := of.by[at]
		if c == nil {
			c = &lineCount{}
			of.by[at] = c
		}
		c.n++
		c.last = now
	}
}

// RunCounts writes the numbers of lines to the metrics of projects until ctx is done.
func (s *Service) RunCounts(ctx context.Context) error {
	tick := time.NewTicker(countEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			s.WriteCounts(ctx)
		}
	}
}

// WriteCounts writes the numbers of lines and requests and what sources have sent once.
func (s *Service) WriteCounts(ctx context.Context) {
	now := s.Now()
	s.saveActivity(ctx, now)
	todo := map[manager.Key][]metrics.Series{}
	s.mu.Lock()
	for store, of := range s.counts {
		maps.DeleteFunc(of.by, func(_ countKey, c *lineCount) bool { return now.Sub(c.last) > countIdle })
		if len(of.by) == 0 {
			delete(s.counts, store)
			continue
		}
		for at, c := range of.by {
			one := metrics.Series{Labels: countLabels(of.project, at)}
			if !c.seen { // without a zero nobody would see that the counter has grown
				c.seen = true
				one.Points = append(one.Points, metrics.Point{T: now.Add(-countEvery).UnixMilli()})
			}
			one.Points = append(one.Points, metrics.Point{T: now.UnixMilli(), V: c.n})
			todo[store] = append(todo[store], one)
		}
	}
	asked := map[manager.Key]bool{}
	s.requestSeries(now, func(store manager.Key, one metrics.Series) {
		asked[store] = true
		todo[store] = append(todo[store], one)
	})
	s.mu.Unlock()
	for store := range asked {
		if err := s.describe(ctx, store, requestMeta); err != nil && !errors.Is(err, manager.ErrUnknown) && ctx.Err() == nil {
			s.Log.ErrorContext(ctx, "descriptions of metrics of requests are not saved", "error", err)
		}
	}
	for store, found := range s.Meter.Take(now, countEvery) {
		todo[store] = append(todo[store], found.Series...)
		list := make([]Meta, len(found.Meta))
		for i, m := range found.Meta {
			list[i] = Meta(m)
		}
		if err := s.describe(ctx, store, list); err != nil && ctx.Err() == nil {
			s.Log.ErrorContext(ctx, "descriptions of metrics from logs are not saved", "error", err)
		}
	}
	for store, series := range todo {
		ref, err := s.Stores.Write(ctx, store)
		if err == nil {
			_, err = ref.Append(ctx, series) // a point over the limit of series is lost, the lines are not
			ref.Release()
		}
		if errors.Is(err, manager.ErrUnknown) {
			s.mu.Lock()
			delete(s.counts, store)
			delete(s.requests, store)
			s.mu.Unlock()
		} else if err != nil && ctx.Err() == nil {
			s.Log.ErrorContext(ctx, "numbers of log lines and requests are not saved", "error", err)
		}
	}
}

func countLabels(project string, at countKey) labels.Labels {
	ls := []labels.Label{
		{Name: "__name__", Value: MetricLines}, {Name: "source", Value: at.Name}, {Name: "type", Value: at.Type}, {Name: "level", Value: at.level},
	}
	if at.service != "" {
		ls = append(ls, labels.Label{Name: metrics.ServiceLabel, Value: at.service})
	}
	if at.compose != "" {
		ls = append(ls, labels.Label{Name: "compose", Value: at.compose})
	}
	if at.namespace != "" {
		ls = append(ls, labels.Label{Name: "namespace", Value: at.namespace})
	}
	if at.Host != "" {
		ls = append(ls, labels.Label{Name: metrics.HostLabel, Value: at.Host})
	}
	if project != "" {
		ls = append(ls, labels.Label{Name: metrics.ProjectLabel, Value: project})
	}
	return labels.New(ls...)
}

// linesText is the message about refused lines.
func linesText(rejected map[metrics.Reason]int) string {
	return strconv.Itoa(lost(rejected)) + " lines were refused (" + summary(rejected) + ")"
}
