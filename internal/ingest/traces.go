package ingest

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/common/model"
	"github.com/prometheus/prometheus/model/labels"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.opentelemetry.io/collector/pdata/ptrace/ptraceotlp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/meta"
	"github.com/mihashiradev/kazami/internal/store/meta/db"
	"github.com/mihashiradev/kazami/internal/store/metrics"
	"github.com/mihashiradev/kazami/internal/store/traces"
	"github.com/mihashiradev/kazami/internal/store/vlog"
)

const (
	// Spans per second. What is over is refused at once: a program that repeats its spans only makes
	// things worse.
	projectSpans, projectSpansBurst = 20_000, 200_000
	orgSpans, orgSpansBurst         = 50_000, 500_000
	hubSpans, hubSpansBurst         = 100_000, 500_000

	maxSpanAttrs  = 60
	maxEvents     = 32
	maxEventAttrs = 16
	maxLinks      = 16
	// maxTrouble is for texts of errors with a stack.
	maxTrouble = 16 << 10
	// maxInside limits the events and links of a span.
	maxInside = 256 << 10
	maxName   = 256

	// maxSpanNames is how many names of requests a project may have in metrics, the rest are otherNames.
	maxSpanNames = 200
	otherNames   = "other"
	// ownFor is how long the hub leaves the metrics of a program to somebody who has sent them.
	ownFor = 10 * time.Minute
)

// Metrics that the hub makes of requests, with the names that Tempo and the Collector use.
const (
	MetricSpanCalls    = "traces_spanmetrics_calls_total"
	MetricSpanDuration = "traces_spanmetrics_duration_seconds"
)

// Reasons to refuse a span.
const (
	TooManySpans metrics.Reason = "too_many_spans"
	// BadSpan has no ids or no time.
	BadSpan metrics.Reason = "bad_span"
)

// spanBuckets are the ones that OpenTelemetry advises for requests, in seconds.
var spanBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.075, 0.1, 0.25, 0.5, 0.75, 1, 2.5, 5, 7.5, 10}

var spanKinds = map[ptrace.SpanKind]string{
	ptrace.SpanKindServer: traces.Server, ptrace.SpanKindClient: traces.Client, ptrace.SpanKindProducer: traces.Producer, ptrace.SpanKindConsumer: traces.Consumer,
}

// spanAttrs reads attributes. dropped tells how many are too many.
func spanAttrs(m pcommon.Map, limit int, skip ...string) (out []traces.Attr, dropped int) {
	out = make([]traces.Attr, 0, min(m.Len(), limit))
	for name, v := range m.All() {
		if contains(skip, name) || name == "" {
			continue
		}
		text := v.AsString()
		if text == "" {
			continue
		}
		if len(out) >= limit {
			dropped++
			continue
		}
		size := maxAttrValue
		if strings.HasPrefix(name, "exception.") {
			size = maxTrouble
		}
		out = append(out, traces.Attr{Name: clip(name, maxAttrName), Value: clip(text, size)})
	}
	return out, dropped
}

func sizeOf(attrs []traces.Attr) (n int) {
	for _, a := range attrs {
		n += len(a.Name) + len(a.Value)
	}
	return n
}

// spansOf translates the spans of a resource.
func spansOf(rs ptrace.ResourceSpans, at spot) (out []traces.Span, refused int) {
	res := rs.Resource().Attributes()
	resource, _ := spanAttrs(res, maxSpanAttrs, attrService, attrNamespace)
	service, namespace := cmp.Or(clip(attribute(res, attrService), maxSource), unknownService), clip(attribute(res, attrNamespace), maxSource)
	for _, ss := range rs.ScopeSpans().All() {
		scope := clip(ss.Scope().Name(), maxName)
		for _, s := range ss.Spans().All() {
			if s.TraceID().IsEmpty() || s.SpanID().IsEmpty() || s.StartTimestamp() == 0 {
				refused++
				continue
			}
			one := traces.Span{
				TraceID: s.TraceID().String(), SpanID: s.SpanID().String(), Service: service, Namespace: namespace, Name: cmp.Or(clip(s.Name(), maxName), "-"),
				Kind: cmp.Or(spanKinds[s.Kind()], traces.Internal), Start: s.StartTimestamp().AsTime(), Message: clip(s.Status().Message(), maxAttrValue),
				Host: at.host, Container: at.container, Scope: scope, Resource: resource,
			}
			if !s.ParentSpanID().IsEmpty() {
				one.ParentID = s.ParentSpanID().String()
			}
			if s.EndTimestamp() > s.StartTimestamp() {
				one.Duration = time.Duration(s.EndTimestamp() - s.StartTimestamp()) //nolint:gosec // no program works for centuries
			}
			switch s.Status().Code() {
			case ptrace.StatusCodeOk:
				one.Status = traces.OK
			case ptrace.StatusCodeError:
				one.Status = traces.Error
			}
			one.Entry = one.ParentID == "" || one.Kind == traces.Server || one.Kind == traces.Consumer
			lost := 0
			one.Attrs, lost = spanAttrs(s.Attributes(), maxSpanAttrs)
			one.Dropped = lost + int(s.DroppedAttributesCount()) + int(s.DroppedEventsCount()) + int(s.DroppedLinksCount())
			room := maxInside
			for _, e := range s.Events().All() {
				attrs, lost := spanAttrs(e.Attributes(), maxEventAttrs)
				if room -= sizeOf(attrs) + 100; len(one.Events) >= maxEvents || room < 0 {
					one.Dropped++
					continue
				}
				one.Events = append(one.Events, traces.Event{Name: clip(e.Name(), maxName), At: e.Timestamp().AsTime(), Attrs: attrs})
				one.Dropped += lost
			}
			for _, l := range s.Links().All() {
				attrs, lost := spanAttrs(l.Attributes(), maxEventAttrs)
				if room -= sizeOf(attrs) + 100; len(one.Links) >= maxLinks || room < 0 || l.TraceID().IsEmpty() {
					one.Dropped++
					continue
				}
				one.Links = append(one.Links, traces.Link{TraceID: l.TraceID().String(), SpanID: l.SpanID().String(), Attrs: attrs})
				one.Dropped += lost
			}
			out = append(out, one)
		}
	}
	return out, refused
}

// spot is where a program works.
type spot struct{ host, container string }

type spotKey struct {
	store manager.Key
	id    string
}

type knownSpot struct {
	spot
	until time.Time
}

// spotOf finds the container of a program among those that agents know, otherwise the program tells
// where it works.
func (s *Service) spotOf(ctx context.Context, src *source, resource pcommon.Map) spot {
	own := spot{clip(attribute(resource, attrHost), maxSource), clip(attribute(resource, "container.name", "k8s.container.name"), maxSource)}
	short := containerID(map[string]string{"container.id": attribute(resource, "container.id"), attrHost: own.host})
	if short == "" || src.project == "" {
		return own
	}
	k, now := spotKey{src.store, short}, s.Now()
	s.src.mu.Lock()
	at, ok := s.src.spots[k]
	s.src.mu.Unlock()
	if ok && now.Before(at.until) {
		return cmp.Or(at.spot, own)
	}
	at = knownSpot{until: now.Add(sourceCache)}
	q := s.Store.Read()
	c, err := q.FindDockerContainer(ctx, db.FindDockerContainerParams{OrgID: src.org, ProjectID: &src.project, ShortID: short})
	if err == nil {
		var h db.GetHostRow
		if h, err = q.GetHost(ctx, db.GetHostParams{OrgID: src.org, ID: c.HostID}); err == nil {
			at.spot = spot{h.Host.Name, c.Name}
		}
	}
	if err != nil && !meta.NotFound(err) && ctx.Err() == nil {
		s.Log.WarnContext(ctx, "the container of a program is not found", "error", err)
	}
	s.src.mu.Lock()
	defer s.src.mu.Unlock()
	if len(s.src.spots) >= maxPrograms {
		clear(s.src.spots)
	}
	s.src.spots[k] = at
	return cmp.Or(at.spot, own)
}

func (s *Service) exportTraces(ctx context.Context, proto string, k *key, req ptraceotlp.ExportRequest, from Seen) (ptraceotlp.ExportResponse, error) {
	res := ptraceotlp.NewExportResponse()
	rejected, err := s.writeTraces(ctx, proto, k, req.Traces(), from)
	if err != nil {
		return res, err
	}
	if n := lost(rejected); n > 0 {
		res.PartialSuccess().SetRejectedSpans(int64(n))
		res.PartialSuccess().SetErrorMessage(strconv.Itoa(n) + " spans were refused (" + summary(rejected) + ")")
	}
	return res, nil
}

// writeTraces writes the spans of every resource to its source.
func (s *Service) writeTraces(ctx context.Context, proto string, k *key, td ptrace.Traces, from Seen) (map[metrics.Reason]int, error) {
	all, written := map[metrics.Reason]int{}, 0
	for _, rs := range td.ResourceSpans().All() {
		total := 0
		for _, ss := range rs.ScopeSpans().All() {
			total += ss.Spans().Len()
		}
		if total == 0 {
			continue
		}
		attrs := rs.Resource().Attributes()
		service := attribute(attrs, attrService)
		seen := from
		seen.Name, seen.Resource = cmp.Or(service, unknownService), resourceOf(attrs)
		src, err := s.source(ctx, k.org, k.project, k.id, KindOTLP, identityOTLP(k.id, attribute(attrs, attrNamespace), service), seen)
		if errors.Is(err, errTooManySources) {
			all[TooManySources] += total
			continue
		}
		if err != nil {
			return nil, busy(err)
		}
		if ok, why := src.keep(); !ok {
			all[why] += total
			continue
		}
		if s.allowSpans(src, total) != nil {
			all[TooManySpans] += total
			continue
		}
		spans, refused := spansOf(rs, s.spotOf(ctx, src, attrs))
		all[BadSpan] += refused
		n, err := s.writeSpans(ctx, k, src, spans, all)
		if err != nil {
			return nil, err
		}
		s.noted(src, SignalTraces, n, seen)
		written += n
	}
	maps.DeleteFunc(all, func(_ metrics.Reason, n int) bool { return n == 0 })
	s.refused(k, all)
	s.spans.WithLabelValues(proto).Add(float64(written))
	return all, nil
}

func (s *Service) allowSpans(src *source, spans int) error {
	const prefix = "spans:"
	return s.take(spans, "too many spans per second", bucket{s.perOrg, prefix + src.store.String(), projectSpans, projectSpansBurst},
		bucket{s.perOrg, prefix + src.org, orgSpans, orgSpansBurst}, bucket{s.perOrg, prefix, hubSpans, hubSpansBurst})
}

// writeSpans stores the spans of a source and counts its requests.
func (s *Service) writeSpans(ctx context.Context, k *key, src *source, spans []traces.Span, rejected map[metrics.Reason]int) (int, error) {
	if len(spans) == 0 {
		return 0, nil
	}
	ref, err := s.Stores.WriteTraces(ctx, src.store)
	if errors.Is(err, manager.ErrUnknown) {
		s.Forget(k.org) // the project has just been deleted
	}
	if err != nil {
		return 0, busy(err)
	}
	defer ref.Release()
	now := s.Now()
	kept := spans[:0]
	for _, one := range spans {
		switch {
		case one.Start.After(now.Add(vlog.Ahead)):
			rejected[TooNew]++
		case !ref.Fits(one.Start, now):
			rejected[metrics.TooOld]++
		default:
			kept = append(kept, one)
		}
	}
	if len(kept) == 0 {
		return 0, nil
	}
	if err := ref.Write(kept); err != nil {
		if errors.Is(err, vlog.ErrFull) {
			return 0, &BusyError{fullRetry, err}
		}
		return 0, err
	}
	s.countSpans(src, kept, now)
	return len(kept), nil
}

// ——— Metrics of requests ———

type spanKey struct{ source, service, job, name, kind, status, host string }

// spanCount is the counter and the histogram of one kind of requests.
type spanCount struct {
	n, sum  float64
	buckets [spanBands]float64 // every one has the requests of its own only
	last    time.Time
	seen    bool // it has been written at least once
}

// spanBands is the number of spanBuckets and one more for the longest requests.
const spanBands = 15

type spanName struct{ service, name string }

type spanCounts struct {
	project string
	names   map[spanName]time.Time // when the last one was
	by      map[spanKey]*spanCount
}

var spanStatuses = map[string]string{"": "STATUS_CODE_UNSET", traces.OK: "STATUS_CODE_OK", traces.Error: "STATUS_CODE_ERROR"}

// programOf names a program as its metrics do.
func programOf(namespace, service string) string {
	if namespace != "" {
		return namespace + "/" + service
	}
	return service
}

// foreign remembers that a program or a collector sends metrics of requests itself, so the hub must not
// count them twice.
func (s *Service) foreign(store manager.Key, ls labels.Labels) {
	service := cmp.Or(ls.Get("service"), ls.Get("service_name"))
	if service == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.counted) >= maxPrograms {
		clear(s.counted)
	}
	s.counted[countedKey{store, service}] = s.Now()
}

type countedKey struct {
	store   manager.Key
	service string
}

// countSpans counts requests for the metrics of the project.
func (s *Service) countSpans(src *source, spans []traces.Span, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	of := s.requests[src.store]
	if of == nil {
		of = &spanCounts{names: map[spanName]time.Time{}, by: map[spanKey]*spanCount{}}
		s.requests[src.store] = of
	}
	of.project = src.project
	for i := range spans {
		one := &spans[i]
		if one.Kind != traces.Server && one.Kind != traces.Consumer {
			continue
		}
		if at, ok := s.counted[countedKey{src.store, one.Service}]; ok && now.Sub(at) < ownFor {
			continue
		}
		name := spanName{one.Service, one.Name}
		if _, ok := of.names[name]; !ok && len(of.names) >= maxSpanNames {
			name.name = otherNames
		} else {
			of.names[name] = now
		}
		at := spanKey{src.id, one.Service, programOf(one.Namespace, one.Service), name.name, one.Kind, spanStatuses[one.Status], one.Host}
		c := of.by[at]
		if c == nil {
			c = &spanCount{}
			of.by[at] = c
		}
		seconds := one.Duration.Seconds()
		bucket := 0
		for bucket < len(spanBuckets) && seconds > spanBuckets[bucket] {
			bucket++
		}
		c.n++
		c.sum += seconds
		c.buckets[bucket]++
		c.last = now
	}
}

// requestSeries gives the metrics of requests that have to be written now. The caller holds the lock.
func (s *Service) requestSeries(now time.Time, add func(store manager.Key, one metrics.Series)) {
	maps.DeleteFunc(s.counted, func(_ countedKey, at time.Time) bool { return now.Sub(at) > ownFor })
	for store, of := range s.requests {
		maps.DeleteFunc(of.by, func(_ spanKey, c *spanCount) bool { return now.Sub(c.last) > countIdle })
		maps.DeleteFunc(of.names, func(_ spanName, at time.Time) bool { return now.Sub(at) > countIdle })
		if len(of.by) == 0 {
			delete(s.requests, store)
			continue
		}
		for at, c := range of.by {
			put := func(name, le string, v float64) {
				one := metrics.Series{Labels: requestLabels(of.project, at, name, le)}
				if !c.seen { // without a zero nobody would see that the counter has grown
					one.Points = append(one.Points, metrics.Point{T: now.Add(-countEvery).UnixMilli()})
				}
				one.Points = append(one.Points, metrics.Point{T: now.UnixMilli(), V: v})
				add(store, one)
			}
			put(MetricSpanCalls, "", c.n)
			put(MetricSpanDuration+"_count", "", c.n)
			put(MetricSpanDuration+"_sum", "", c.sum)
			sum := 0.0
			for i, n := range c.buckets {
				le := "+Inf"
				if i < len(spanBuckets) {
					le = strconv.FormatFloat(spanBuckets[i], 'f', -1, 64)
				}
				sum += n
				put(MetricSpanDuration+"_bucket", le, sum)
			}
			c.seen = true
		}
	}
}

func requestLabels(project string, at spanKey, name, le string) labels.Labels {
	ls := make([]labels.Label, 0, 11)
	for _, l := range []labels.Label{
		{Name: model.MetricNameLabel, Value: name}, {Name: metrics.ServiceLabel, Value: at.service}, {Name: "job", Value: at.job}, {Name: "span_name", Value: at.name},
		{Name: "span_kind", Value: "SPAN_KIND_" + strings.ToUpper(at.kind)}, {Name: "status_code", Value: at.status}, {Name: metrics.HostLabel, Value: at.host},
		{Name: metrics.ProjectLabel, Value: project}, {Name: SourceLabel, Value: at.source}, {Name: model.BucketLabel, Value: le},
	} {
		if l.Value != "" {
			ls = append(ls, l)
		}
	}
	return labels.New(ls...)
}

var requestMeta = []Meta{
	{Name: MetricSpanCalls, Type: "counter", Help: "Requests to services, counted from traces by the hub"},
	{Name: MetricSpanDuration, Type: "histogram", Unit: "seconds", Help: "Duration of requests to services, measured from traces by the hub"},
}

// ——— Requests of OTLP ———

// Traces accepts traces over OTLP/HTTP, unless the hub does not need them.
func (s *Service) Traces(w http.ResponseWriter, r *http.Request) {
	if !s.Core.Traces.On() {
		s.refusals.WithLabelValues(string(NoTracesHere)).Inc()
		http.Error(w, "the hub does not accept traces", http.StatusNotFound)
		return
	}
	req := ptraceotlp.NewExportRequest()
	s.otlpHTTP(w, r, req, tracesShape, func(ctx context.Context, k *key) (answer, error) {
		return s.exportTraces(ctx, "otlp_http", k, req, seenHTTP(r, s.trusted))
	})
}

func (s *Service) grpcTraces(_ any, stream grpc.ServerStream) error {
	if !s.Core.Traces.On() { // a sender does not repeat this
		s.refusals.WithLabelValues(string(NoTracesHere)).Inc()
		return status.Error(codes.Unimplemented, "the hub does not accept traces")
	}
	req := ptraceotlp.NewExportRequest()
	return s.otlpGRPC(stream, req, tracesShape, func(ctx context.Context, k *key, from Seen) (answer, error) {
		return s.exportTraces(ctx, "otlp_grpc", k, req, from)
	})
}
