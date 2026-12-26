package telemetry

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/traces"
	"github.com/mihashiradev/kazami/internal/store/vlog"
)

const (
	tracesLimit   = 50
	maxTraces     = 200
	maxOperations = 1000
)

// TraceChoice chooses spans of any time.
type TraceChoice struct {
	Query   string   `json:"query,omitempty" description:"Conditions that all have to fit: http.route:/cart, duration:>500ms, http.response.status_code:>=500, db.system:postgres*, -name:value, field:* for any value. A word alone is a part of the name of a span"`
	Service []string `json:"service,omitempty"`
	Name    string   `json:"name,omitempty" description:"The whole name of a span"`
	Status  string   `json:"status,omitempty" enum:",ok,error"`
	Project []string `json:"project,omitempty" description:"Short names of projects, - for data without a project"`
	MinMs   float64  `json:"minMs,omitempty" minimum:"0" description:"The shortest duration of a span in milliseconds"`
	MaxMs   float64  `json:"maxMs,omitempty" minimum:"0" description:"The longest duration, not included; 0 means no limit"`
	All     bool     `json:"all,omitempty" description:"Look at all spans. Otherwise only at requests that came to a service from outside"`
}

// TraceQuery chooses spans.
type TraceQuery struct {
	TraceChoice
	From time.Time `json:"from"`
	To   time.Time `json:"to" description:"Included"`
}

// TraceShare is how long a service has worked in a trace itself, without waiting for others.
type TraceShare struct {
	Service string `json:"service"`
	OwnNs   int64  `json:"ownNs"`
}

// SpanRef is a span in the list of traces.
type SpanRef struct {
	ID         string    `json:"id"`
	Service    string    `json:"service"`
	Name       string    `json:"name"`
	Kind       string    `json:"kind" enum:"server,client,producer,consumer,internal"`
	Status     string    `json:"status" enum:",ok,error" description:"Empty if the program has not told"`
	Start      time.Time `json:"start"`
	DurationNs int64     `json:"durationNs"`
	Project    *string   `json:"project"`
}

// TraceHit is a trace that has been found.
type TraceHit struct {
	ID         string       `json:"id"`
	Start      time.Time    `json:"start"`
	DurationNs int64        `json:"durationNs"`
	Spans      int          `json:"spans"`
	Errors     int          `json:"errors" description:"Spans with an error"`
	Root       *SpanRef     `json:"root" description:"Where the trace begins, null if this span is not here"`
	Found      SpanRef      `json:"found" description:"The longest of the spans that fit"`
	Services   []TraceShare `json:"services" description:"The first one is where the trace begins"`
}

// TracePage is a part of the traces that fit.
type TracePage struct {
	Traces   []TraceHit `json:"traces"`
	Next     *time.Time `json:"next" description:"The value of \"before\" for the next page, null if this is the last one"`
	Warnings []Warning  `json:"warnings"`
}

// spanStores are stores of traces in use.
type spanStores struct {
	places   []place
	refs     []*manager.TraceRef
	stores   []*traces.Store
	warnings []Warning
}

func (o *spanStores) release() {
	for _, r := range o.refs {
		r.Release()
	}
}

func (o *spanStores) project(n int) *string {
	if id := o.places[n].project; id != "" {
		return &id
	}
	return nil
}

func traceError(err error) error {
	switch {
	case errors.Is(err, traces.ErrConds):
		return apperr.New(http.StatusBadRequest, "bad_query", "err.traceConds")
	case errors.Is(err, traces.ErrValue):
		return apperr.New(http.StatusBadRequest, "bad_query", "err.traceValue")
	case errors.Is(err, vlog.ErrTimeout):
		return apperr.New(http.StatusUnprocessableEntity, "query_timeout", "err.traceTimeout")
	case errors.Is(err, vlog.ErrHeavy):
		return apperr.New(http.StatusUnprocessableEntity, "query_too_heavy", "err.traceHeavy")
	}
	return logError(err)
}

// openTraces opens the stores of the projects that the caller may read. Empty projects mean all.
func (s *Service) openTraces(ctx context.Context, m *core.Membership, projects []string) (*spanStores, error) {
	places, err := s.places(ctx, m)
	if err != nil {
		return nil, err
	}
	if len(projects) > 0 {
		places = slices.DeleteFunc(places, func(p place) bool { return !slices.Contains(projects, cmp.Or(p.project, noProject)) })
	}
	refs, errs := make([]*manager.TraceRef, len(places)), make([]error, len(places))
	var wg sync.WaitGroup
	for i, p := range places {
		wg.Go(func() { refs[i], errs[i] = s.Stores.ReadTraces(ctx, p.key) })
	}
	wg.Wait()
	out := &spanStores{warnings: []Warning{}}
	var failed error
	full := false
	for i, p := range places {
		switch err := errs[i]; {
		case err == nil:
			out.places, out.refs, out.stores = append(out.places, p), append(out.refs, refs[i]), append(out.stores, refs[i].Store)
			full = full || refs[i].Full()
		case errors.Is(err, manager.ErrNoData), errors.Is(err, manager.ErrUnknown):
		case errors.Is(err, manager.ErrBroken):
			out.warnings = append(out.warnings, Warning{ProjectUnavailable, p.name})
		default:
			failed = err
		}
	}
	if full {
		out.warnings = append(out.warnings, Warning{Code: DiskFull})
	}
	if failed != nil {
		out.release()
	}
	return out, traceError(failed)
}

func (in TraceQuery) filter() (traces.Filter, error) {
	f := apperr.Fields{}
	for name, list := range map[string][]string{"service": in.Service, "project": in.Project} {
		if len(list) > maxChosen {
			f.Add(name, "err.tooMany", "n", maxChosen)
		}
	}
	if len(in.Query) > maxQuery {
		f.Add("query", "err.long", "n", maxQuery)
	}
	if len(in.Name) > maxQuery {
		f.Add("name", "err.long", "n", maxQuery)
	}
	if in.Status != "" && in.Status != traces.OK && in.Status != traces.Error {
		f.Add("status", "err.value")
	}
	const longest = 1e12
	if in.MinMs < 0 || in.MinMs > longest {
		f.Add("minMs", "err.value")
	}
	if in.MaxMs < 0 || in.MaxMs > longest || in.MaxMs > 0 && in.MaxMs < in.MinMs {
		f.Add("maxMs", "err.value")
	}
	if in.From.IsZero() || in.From.After(in.To) {
		f.Add("from", "err.value")
	}
	if err := f.Err(); err != nil {
		return traces.Filter{}, err
	}
	conds, err := traces.Parse(in.Query)
	if err != nil {
		return traces.Filter{}, traceError(err)
	}
	if in.Name != "" {
		conds = append(conds, traces.Cond{Field: "name", Op: "=", Value: in.Name, Exact: true})
	}
	return traces.Filter{
		Services: in.Service, Status: in.Status, Min: time.Duration(in.MinMs * float64(time.Millisecond)), Max: time.Duration(in.MaxMs * float64(time.Millisecond)),
		Conds: conds, All: in.All, From: in.From, To: in.To,
	}, nil
}

func (o *spanStores) ref(s *traces.Span) SpanRef {
	return SpanRef{s.SpanID, s.Service, s.Name, s.Kind, s.Status, s.Start, s.Duration.Nanoseconds(), o.project(s.Store)}
}

// Orders of traces.
const (
	NewFirst  = "new"
	SlowFirst = "slow"
)

// SearchTraces returns the traces with spans that fit, new or slow ones first. Only the new ones have
// pages.
func (s *Service) SearchTraces(ctx context.Context, m *core.Membership, in TraceQuery, order string, before time.Time, limit int) (TracePage, error) {
	if limit <= 0 {
		limit = tracesLimit
	}
	limit = min(limit, maxTraces)
	f, err := in.filter()
	if err != nil {
		return TracePage{}, err
	}
	o, err := s.openTraces(ctx, m, nil)
	if err != nil {
		return TracePage{}, err
	}
	defer o.release()
	out := TracePage{Traces: []TraceHit{}, Warnings: o.warnings}
	var hits []traces.Hit
	var next time.Time
	// The filter chooses where to look, but a trace that has been found is shown whole.
	look := o.stores
	if len(in.Project) > 0 {
		look = nil
		for i, p := range o.places {
			if slices.Contains(in.Project, cmp.Or(p.project, noProject)) {
				look = append(look, o.stores[i])
			}
		}
	}
	if len(look) == 0 {
		return out, nil
	}
	if order == SlowFirst {
		hits, err = s.traces.Slowest(ctx, look, o.stores, f, limit)
	} else {
		hits, next, err = s.traces.Search(ctx, look, o.stores, f, before, limit)
	}
	if err != nil {
		return TracePage{}, traceError(err)
	}
	for i := range hits {
		h := &hits[i]
		one := TraceHit{ID: h.TraceID, Start: h.Start, DurationNs: h.Total.Nanoseconds(), Spans: h.Spans, Errors: h.Errors, Found: o.ref(&h.Span), Services: []TraceShare{}}
		if h.Root != nil {
			root := o.ref(h.Root)
			one.Root = &root
		}
		for _, x := range h.Services {
			one.Services = append(one.Services, TraceShare{x.Service, x.Took.Nanoseconds()})
		}
		out.Traces = append(out.Traces, one)
	}
	if !next.IsZero() {
		out.Next = &next
	}
	return out, nil
}

// TraceEvent is something that has happened inside of a span.
type TraceEvent struct {
	Name     string            `json:"name"`
	OffsetNs int64             `json:"offsetNs" description:"From the start of the trace"`
	Attrs    map[string]string `json:"attrs"`
}

// TraceLink leads to a span of another trace.
type TraceLink struct {
	TraceID string            `json:"traceId"`
	SpanID  string            `json:"spanId"`
	Attrs   map[string]string `json:"attrs"`
}

// TraceSpan is a span with everything that is known about it.
type TraceSpan struct {
	SpanRef
	ParentID  string            `json:"parentId" description:"Empty if the trace begins here"`
	Depth     int               `json:"depth"`
	Gap       bool              `json:"gap" description:"The parent is not here: it has not come, or the caller may not see its project"`
	OffsetNs  int64             `json:"offsetNs" description:"From the start of the trace"`
	OwnNs     int64             `json:"ownNs" description:"Without the time of the spans inside"`
	Message   string            `json:"message" description:"Text of the error"`
	Namespace string            `json:"namespace"`
	Host      string            `json:"host"`
	Container string            `json:"container"`
	Scope     string            `json:"scope" description:"The library that has made the span"`
	Attrs     map[string]string `json:"attrs"`
	Resource  map[string]string `json:"resource" description:"Attributes of the program"`
	Events    []TraceEvent      `json:"events"`
	Links     []TraceLink       `json:"links"`
	Dropped   int               `json:"dropped" description:"Attributes, events and links that are not stored"`
}

// Trace is the way of one request through services.
type Trace struct {
	ID         string       `json:"id"`
	Start      time.Time    `json:"start"`
	DurationNs int64        `json:"durationNs"`
	Errors     int          `json:"errors"`
	Services   []TraceShare `json:"services"`
	Spans      []TraceSpan  `json:"spans" description:"Every span comes after its parent, before the next one of the same level"`
	Cut        bool         `json:"cut" description:"There are more spans than here"`
	Warnings   []Warning    `json:"warnings"`
}

var reTraceID = regexp.MustCompile(`^[0-9a-f]{32}$`)

func attrMap(list []traces.Attr) map[string]string {
	out := make(map[string]string, len(list))
	for _, a := range list {
		out[a.Name] = a.Value
	}
	return out
}

// Trace returns a trace from all projects that the caller may read.
func (s *Service) Trace(ctx context.Context, m *core.Membership, id string) (Trace, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	missing := apperr.New(http.StatusNotFound, "trace_not_found", "err.traceNotFound")
	if !reTraceID.MatchString(id) {
		return Trace{}, missing
	}
	o, err := s.openTraces(ctx, m, nil)
	if err != nil {
		return Trace{}, err
	}
	defer o.release()
	list, cut, err := s.traces.Trace(ctx, o.stores, id, s.Now())
	if err != nil {
		return Trace{}, traceError(err)
	}
	if len(list) == 0 {
		return Trace{}, missing
	}
	out := Trace{ID: id, Start: list[0].Start, Cut: cut, Warnings: o.warnings, Services: []TraceShare{}, Spans: make([]TraceSpan, 0, len(list))}
	for _, x := range traces.Shares(list) {
		out.Services = append(out.Services, TraceShare{x.Service, x.Took.Nanoseconds()})
	}
	for _, n := range traces.Tree(list) {
		one := n.Span
		if end := one.End().Sub(out.Start).Nanoseconds(); end > out.DurationNs {
			out.DurationNs = end
		}
		if one.Failed() {
			out.Errors++
		}
		span := TraceSpan{
			SpanRef: o.ref(one), ParentID: one.ParentID, Depth: n.Depth, Gap: n.Gap, OffsetNs: one.Start.Sub(out.Start).Nanoseconds(), OwnNs: n.Own.Nanoseconds(),
			Message: one.Message, Namespace: one.Namespace, Host: one.Host, Container: one.Container, Scope: one.Scope, Attrs: attrMap(one.Attrs), Resource: attrMap(one.Resource),
			Events: make([]TraceEvent, len(one.Events)), Links: make([]TraceLink, len(one.Links)), Dropped: one.Dropped,
		}
		for i, e := range one.Events {
			span.Events[i] = TraceEvent{e.Name, e.At.Sub(out.Start).Nanoseconds(), attrMap(e.Attrs)}
		}
		for i, l := range one.Links {
			span.Links[i] = TraceLink{l.TraceID, l.SpanID, attrMap(l.Attrs)}
		}
		out.Spans = append(out.Spans, span)
	}
	return out, nil
}

// TraceHistogram counts spans by time and duration.
type TraceHistogram struct {
	From   time.Time  `json:"from"`
	StepMs int64      `json:"stepMs"`
	Bands  []float64  `json:"bands" description:"Where every band of durations begins, milliseconds. The last one has no end"`
	Cells  [][4]int64 `json:"cells" description:"Number of the step, number of the band, spans, spans with an error"`
	Spans  int64      `json:"spans"`
	Errors int64      `json:"errors"`

	Warnings []Warning `json:"warnings"`
}

// TraceHistogram counts the spans that fit.
func (s *Service) TraceHistogram(ctx context.Context, m *core.Membership, in TraceQuery, buckets int) (TraceHistogram, error) {
	if buckets <= 0 || buckets > maxBuckets {
		return TraceHistogram{}, apperr.Field("buckets", "err.range", "min", 1, "max", maxBuckets)
	}
	f, err := in.filter()
	if err != nil {
		return TraceHistogram{}, err
	}
	o, err := s.openTraces(ctx, m, in.Project)
	if err != nil {
		return TraceHistogram{}, err
	}
	defer o.release()
	step := max(time.Millisecond, (in.To.Sub(in.From)/time.Duration(buckets) + time.Millisecond - 1).Truncate(time.Millisecond))
	out := TraceHistogram{From: in.From, StepMs: step.Milliseconds(), Cells: [][4]int64{}, Warnings: o.warnings}
	for b := range traces.MaxBand + 1 {
		out.Bands = append(out.Bands, float64(traces.BandStart(b))/float64(time.Millisecond))
	}
	out.Bands[0] = 0
	counts := map[[2]int64][2]int64{}
	if err := o.each(ctx, func(ctx context.Context, i int, mu *sync.Mutex) error {
		list, err := s.traces.Histogram(ctx, o.stores[i], f, step)
		mu.Lock()
		defer mu.Unlock()
		for _, c := range list {
			// The end is included, so the last moment would open one more bucket.
			at := [2]int64{min(int64(c.Start.Sub(in.From)/step), int64(buckets-1)), int64(c.Band)}
			was := counts[at]
			counts[at] = [2]int64{was[0] + c.Count, was[1] + c.Errors}
			out.Spans += c.Count
			out.Errors += c.Errors
		}
		return err
	}); err != nil {
		return TraceHistogram{}, err
	}
	for at, n := range counts {
		out.Cells = append(out.Cells, [4]int64{at[0], at[1], n[0], n[1]})
	}
	slices.SortFunc(out.Cells, func(a, b [4]int64) int { return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1])) })
	return out, nil
}

func (o *spanStores) each(ctx context.Context, fn func(ctx context.Context, i int, mu *sync.Mutex) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for i := range o.stores {
		wg.Go(func() {
			if err := fn(ctx, i, &mu); err != nil {
				cancel(err) // the answers of the others are of no use
			}
		})
	}
	wg.Wait()
	return traceError(context.Cause(ctx))
}

// Operation is a kind of requests of a service.
type Operation struct {
	Project *string `json:"project"`
	Service string  `json:"service"`
	Name    string  `json:"name"`
	Kind    string  `json:"kind" enum:"server,client,producer,consumer,internal"`
	Count   int64   `json:"count"`
	Errors  int64   `json:"errors"`
	P50Ns   int64   `json:"p50Ns"`
	P95Ns   int64   `json:"p95Ns"`
}

// Operations lists what services have done in a period, the most frequent first.
func (s *Service) Operations(ctx context.Context, m *core.Membership, in TraceQuery) ([]Operation, error) {
	f, err := in.filter()
	if err != nil {
		return nil, err
	}
	o, err := s.openTraces(ctx, m, in.Project)
	if err != nil {
		return nil, err
	}
	defer o.release()
	out := []Operation{}
	if err := o.each(ctx, func(ctx context.Context, i int, mu *sync.Mutex) error {
		list, err := s.traces.Operations(ctx, o.stores[i], f)
		mu.Lock()
		defer mu.Unlock()
		for _, x := range list {
			out = append(out, Operation{o.project(i), x.Service, x.Name, x.Kind, x.Count, x.Errors, x.P50.Nanoseconds(), x.P95.Nanoseconds()})
		}
		return err
	}); err != nil {
		return nil, err
	}
	slices.SortFunc(out, func(a, b Operation) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), strings.Compare(a.Service, b.Service), strings.Compare(a.Name, b.Name), strings.Compare(a.Kind, b.Kind))
	})
	return out[:min(len(out), maxOperations)], nil
}
