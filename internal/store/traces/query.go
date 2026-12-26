package traces

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mihashiradev/kazami/internal/store/vlog"
)

const (
	queryTimeout = 30 * time.Second
	// MaxSpans is how many spans of a trace are shown.
	MaxSpans = 5000
	// maxLight limits the spans that a page of the list is counted from.
	maxLight = 200_000
	// nearby is how far from a found span the rest of its trace is looked for in the list.
	nearby = time.Hour
	// aside is how many spans are asked for every trace of a page: a trace may have many that fit.
	aside     = 8
	maxRounds = 6
	maxGroups = 5000
)

// anySpan leaves the rows of the index out.
const anySpan = `{` + fieldService + `!=""}`

// Filter chooses spans. Empty lists mean everything.
type Filter struct {
	Services []string
	Status   string
	Min, Max time.Duration // Max is not included, 0 means no limit
	Conds    []Cond
	// All means all spans, otherwise only requests that came to a program from outside.
	All      bool
	From, To time.Time // both ends are included
}

func (f Filter) logsQL() string {
	parts := []string{anySpan}
	if len(f.Services) > 0 { // the engine finds services without reading spans
		parts[0] = "{" + fieldService + " in (" + vlog.QuoteAll(f.Services) + ")}"
	}
	if !f.All {
		parts = append(parts, fieldEntry+`:="1"`)
	}
	switch f.Status {
	case Error:
		parts = append(parts, fieldStatus+`:="error"`)
	case OK:
		parts = append(parts, "!"+fieldStatus+`:="error"`)
	}
	if f.Min > 0 {
		parts = append(parts, fmt.Sprintf("%s:>=%d", fieldDuration, f.Min))
	}
	if f.Max > 0 {
		parts = append(parts, fmt.Sprintf("%s:<%d", fieldDuration, f.Max))
	}
	for _, c := range f.Conds {
		parts = append(parts, c.logsQL())
	}
	return strings.Join(parts, " ")
}

// Engine runs queries. One heavy query must not take all processors.
type Engine struct {
	slots   vlog.Slots
	workers int
}

// NewEngine makes an engine for a number of processors.
func NewEngine() *Engine {
	cpus := runtime.GOMAXPROCS(0)
	workers := max(2, cpus/4)
	return &Engine{slots: make(vlog.Slots, max(2, cpus/workers)), workers: workers}
}

func (e *Engine) run(ctx context.Context, s *Store, query string, from, to time.Time, each func(b vlog.Block)) (uint64, error) {
	release, err := e.slots.Take(ctx)
	if err != nil {
		return 0, err
	}
	defer release()
	return s.Run(ctx, e.workers, query, from, to, each)
}

const lightFields = "_time, " + fieldTrace + ", " + fieldSpan + ", " + fieldParent + ", " + fieldService + ", " + fieldName + ", " + fieldKind + ", " + fieldStatus + ", " + fieldDuration + ", " + fieldEntry

// spans reads spans. Without full they have only what a list needs.
func (e *Engine) spans(ctx context.Context, s *Store, query string, from, to time.Time, full bool) (out []Span, err error) {
	if !full {
		query += " | fields " + lightFields
	}
	_, err = e.run(ctx, s, query, from, to, func(b vlog.Block) {
		at, trace, span, parent, service := b.Column(vlog.Time), b.Column(fieldTrace), b.Column(fieldSpan), b.Column(fieldParent), b.Column(fieldService)
		name, kind, status, took, entry := b.Column(fieldName), b.Column(fieldKind), b.Column(fieldStatus), b.Column(fieldDuration), b.Column(fieldEntry)
		for i := range b.Rows {
			start, err := time.Parse(time.RFC3339Nano, at[i])
			if err != nil {
				continue // the engine writes this field itself
			}
			ns, _ := strconv.ParseInt(took[i], 10, 64) // the hub writes it
			one := Span{
				TraceID: strings.Clone(trace[i]), SpanID: strings.Clone(span[i]), ParentID: strings.Clone(parent[i]), Service: strings.Clone(service[i]),
				Name: strings.Clone(name[i]), Kind: strings.Clone(kind[i]), Status: strings.Clone(status[i]), Start: start.UTC(), Duration: time.Duration(ns), Entry: entry[i] != "",
			}
			if full {
				one.rest(b, i)
			}
			out = append(out, one)
		}
	})
	return out, err
}

// rest reads the fields that only the page of a trace needs.
func (s *Span) rest(b vlog.Block, i int) {
	for _, c := range b.All {
		v := c.Values[i]
		if v == "" {
			continue
		}
		v = strings.Clone(v)
		switch c.Name {
		case fieldNamespace:
			s.Namespace = v
		case fieldMessage:
			s.Message = v
		case fieldHost:
			s.Host = v
		case fieldContainer:
			s.Container = v
		case fieldScope:
			s.Scope = v
		case fieldEvents:
			_ = json.Unmarshal([]byte(v), &s.Events) // the hub has written it
		case fieldLinks:
			_ = json.Unmarshal([]byte(v), &s.Links)
		case fieldDropped:
			s.Dropped, _ = strconv.Atoi(v)
		default:
			if name, ok := strings.CutPrefix(c.Name, resourcePrefix); ok {
				s.Resource = append(s.Resource, Attr{strings.Clone(name), v})
			} else if name, ok := strings.CutPrefix(c.Name, attrPrefix); ok {
				s.Attrs = append(s.Attrs, Attr{strings.Clone(name), v})
			} else if !Reserved(c.Name) {
				s.Attrs = append(s.Attrs, Attr{strings.Clone(c.Name), v})
			}
		}
	}
	byName := func(a, b Attr) int { return strings.Compare(a.Name, b.Name) }
	slices.SortFunc(s.Attrs, byName)
	slices.SortFunc(s.Resource, byName)
}

// Tidy puts spans in the order of time. A sender that repeats a request writes its spans twice.
func Tidy(list []Span) []Span {
	slices.SortFunc(list, func(a, b Span) int {
		return cmp.Or(a.Start.Compare(b.Start), cmp.Compare(b.Duration, a.Duration), strings.Compare(a.SpanID, b.SpanID))
	})
	seen := make(map[string]bool, len(list))
	return slices.DeleteFunc(list, func(s Span) bool {
		key := s.TraceID + s.SpanID
		if seen[key] {
			return true
		}
		seen[key] = true
		return false
	})
}

// Trace reads all spans of a trace from all stores. cut means that there are more of them. The list is
// empty if there is no such trace.
func (e *Engine) Trace(ctx context.Context, stores []*Store, id string, now time.Time) (list []Span, cut bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	list, _, err = everywhere(ctx, stores, func(ctx context.Context, s *Store) ([]Span, error) {
		from, to, _, err := e.when(ctx, s, id, now)
		if err != nil || to.IsZero() {
			return nil, err
		}
		return e.spans(ctx, s, fmt.Sprintf("%s %s:=%s | sort by (_time) limit %d", anySpan, fieldTrace, vlog.Quote(id), 2*MaxSpans+1), from, to, true)
	})
	if err != nil {
		return nil, false, err
	}
	list = Tidy(list)
	return list[:min(len(list), MaxSpans)], len(list) > MaxSpans, nil
}

// when asks the index for the time of a trace. rows tells how much of the store it has looked at.
func (e *Engine) when(ctx context.Context, s *Store, id string, now time.Time) (from, to time.Time, rows uint64, err error) {
	rows, err = e.run(ctx, s, fmt.Sprintf("{%s=%s} %s:=%s | fields %s, %s", indexStream, vlog.Quote(partOf(id)), indexTrace, vlog.Quote(id), indexFrom, indexTo),
		now.Add(-s.Retention()-24*time.Hour), now.Add(vlog.Ahead), func(b vlog.Block) {
			first, last := b.Column(indexFrom), b.Column(indexTo)
			for i := range b.Rows {
				a, err1 := strconv.ParseInt(first[i], 10, 64)
				z, err2 := strconv.ParseInt(last[i], 10, 64)
				if err1 != nil || err2 != nil {
					continue // the hub writes it
				}
				if at := time.Unix(0, a); from.IsZero() || at.Before(from) {
					from = at
				}
				if at := time.Unix(0, z); at.After(to) {
					to = at
				}
			}
		})
	return from, to, rows, err
}

// Share is how long a program has worked in a trace itself, without waiting for others.
type Share struct {
	Service string
	Took    time.Duration
}

// Hit is a trace that has been found.
type Hit struct {
	// Span is the longest of the spans that fit.
	Span
	At       time.Time // of the newest span that fits: the list is in this order
	Root     *Span     // nil if there is no span without a parent
	Start    time.Time
	Total    time.Duration
	Spans    int
	Errors   int
	Services []Share // the first one is where the trace begins
}

// everywhere asks all stores at once; the slots limit how many queries really run. The spans get the
// number of their store.
func everywhere(ctx context.Context, stores []*Store, ask func(ctx context.Context, s *Store) ([]Span, error)) ([]Span, []int, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	found := make([][]Span, len(stores))
	var wg sync.WaitGroup
	for i, s := range stores {
		wg.Go(func() {
			var err error
			if found[i], err = ask(ctx, s); err != nil {
				cancel(err) // the answers of the others are of no use
			}
		})
	}
	wg.Wait()
	if err := context.Cause(ctx); err != nil {
		return nil, nil, err
	}
	var out []Span
	sizes := make([]int, len(stores))
	for i, list := range found {
		for k := range list {
			list[k].Store = i
		}
		out, sizes[i] = append(out, list...), len(list)
	}
	return out, sizes, nil
}

// newest reads the newest spans that fit from all stores. Everything that is not older than next is in
// the list, next is zero if there is nothing more.
func (e *Engine) newest(ctx context.Context, stores []*Store, where string, from, to time.Time, limit int) (list []Span, next time.Time, err error) {
	ends := make([]time.Time, len(stores))
	list, _, err = everywhere(ctx, stores, func(ctx context.Context, s *Store) ([]Span, error) {
		for ask := limit; ; ask *= 4 {
			got, err := e.spans(ctx, s, fmt.Sprintf("%s | sort by (_time desc) limit %d", where, ask), from, to, false)
			if err != nil || len(got) < ask {
				return got, err
			}
			end := slices.MinFunc(got, func(a, b Span) int { return a.Start.Compare(b.Start) }).Start
			// All of them may belong to one moment, then nobody can tell where to go on.
			if !slices.ContainsFunc(got, func(x Span) bool { return x.Start.After(end) }) {
				continue
			}
			ends[slices.Index(stores, s)] = end
			return got, nil
		}
	})
	if err != nil {
		return nil, next, err
	}
	// If a store has more spans, the older ones of the others belong to the next page too.
	for _, end := range ends {
		if end.After(next) {
			next = end
		}
	}
	if !next.IsZero() {
		list = slices.DeleteFunc(list, func(x Span) bool { return !x.Start.After(next) })
	}
	slices.SortFunc(list, func(a, b Span) int { return cmp.Or(b.Start.Compare(a.Start), strings.Compare(a.SpanID, b.SpanID)) })
	return list, next, nil
}

// Search returns traces with spans that fit, new ones first. More are left if next is not zero: it is
// the value of before for the next page, all the rest stays the same. A trace comes only once, also if
// its spans are in several stores. all are the stores that the rest of a trace may be in.
func (e *Engine) Search(ctx context.Context, stores, all []*Store, f Filter, before time.Time, limit int) (hits []Hit, next time.Time, err error) {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	where, to := f.logsQL(), f.To
	if !before.IsZero() && before.Before(to) {
		to = before
	}
	first := to
	var order []string         // of traces, by their newest span that fits
	found := map[string]*Hit{} // by trace
	for round := 1; ; round++ {
		var list []Span
		if list, next, err = e.newest(ctx, stores, where, f.From, to, limit*aside+1); err != nil {
			return nil, next, err
		}
		fresh := map[string]bool{}
		for _, one := range list {
			if found[one.TraceID] == nil {
				fresh[one.TraceID] = true
			}
		}
		if !before.IsZero() && len(fresh) > 0 {
			if err := e.unseen(ctx, stores, where, first, f.To, fresh); err != nil {
				return nil, next, err
			}
		}
		for _, one := range list {
			old := found[one.TraceID]
			switch {
			case old != nil && one.Duration > old.Duration:
				old.Span = one
			case old == nil && fresh[one.TraceID]:
				found[one.TraceID] = &Hit{Span: one, At: one.Start}
				order = append(order, one.TraceID)
			}
		}
		if len(order) > limit { // traces of one moment stay together
			cut := limit
			for cut > 0 && found[order[cut-1]].At.Equal(found[order[cut]].At) {
				cut--
			}
			if cut == 0 {
				for cut = limit; cut < len(order) && found[order[cut]].At.Equal(found[order[0]].At); {
					cut++
				}
			}
			if cut < len(order) {
				next, order = found[order[cut]].At, order[:cut]
			}
		}
		if next.IsZero() || len(order) >= limit || round == maxRounds {
			break
		}
		to = next
	}
	hits = make([]Hit, len(order))
	for i, id := range order {
		hits[i] = *found[id]
	}
	return hits, next, e.complete(ctx, all, stores, hits)
}

// unseen leaves only the traces that were not on the pages before: those have a newer span that fits.
func (e *Engine) unseen(ctx context.Context, stores []*Store, where string, before, to time.Time, traces map[string]bool) error {
	query := fmt.Sprintf("%s %s:in(%s) | uniq by (%s)", where, fieldTrace, vlog.QuoteAll(slices.Collect(maps.Keys(traces))), fieldTrace)
	list, _, err := everywhere(ctx, stores, func(ctx context.Context, s *Store) (out []Span, err error) {
		_, err = e.run(ctx, s, query, before.Add(1), to, func(b vlog.Block) {
			for _, id := range b.Column(fieldTrace) {
				out = append(out, Span{TraceID: strings.Clone(id)})
			}
		})
		return out, err
	})
	for _, one := range list {
		delete(traces, one.TraceID)
	}
	return err
}

// Slowest returns the traces with the longest spans that fit, the longest first.
func (e *Engine) Slowest(ctx context.Context, stores, all []*Store, f Filter, limit int) ([]Hit, error) {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	list, _, err := everywhere(ctx, stores, func(ctx context.Context, s *Store) ([]Span, error) {
		return e.spans(ctx, s, fmt.Sprintf("%s | sort by (%s desc) limit %d", f.logsQL(), fieldDuration, limit*aside), f.From, f.To, false)
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(list, func(a, b Span) int { return cmp.Or(cmp.Compare(b.Duration, a.Duration), b.Start.Compare(a.Start)) })
	seen := map[string]bool{}
	hits := []Hit{}
	for _, one := range list {
		if !seen[one.TraceID] && len(hits) < limit {
			seen[one.TraceID] = true
			hits = append(hits, Hit{Span: one, At: one.Start})
		}
	}
	return hits, e.complete(ctx, all, stores, hits)
}

// complete adds what is known about the whole traces. The spans that have been found get the numbers of
// their stores among all.
func (e *Engine) complete(ctx context.Context, all, found []*Store, hits []Hit) error {
	if len(hits) == 0 {
		return nil
	}
	from, to, ids := hits[0].Span.Start, hits[0].Span.Start, make([]string, len(hits))
	for i := range hits {
		at := hits[i].Span.Start
		ids[i] = hits[i].TraceID
		hits[i].Store = slices.Index(all, found[hits[i].Store])
		if at.Before(from) {
			from = at
		}
		if at.After(to) {
			to = at
		}
	}
	query := fmt.Sprintf("%s %s:in(%s) | limit %d", anySpan, fieldTrace, vlog.QuoteAll(ids), maxLight)
	list, _, err := everywhere(ctx, all, func(ctx context.Context, s *Store) ([]Span, error) {
		return e.spans(ctx, s, query, from.Add(-nearby), to.Add(nearby), false)
	})
	if err != nil {
		return err
	}
	byTrace := make(map[string][]Span, len(hits))
	for _, one := range Tidy(list) {
		byTrace[one.TraceID] = append(byTrace[one.TraceID], one)
	}
	for i := range hits {
		hits[i].sumUp(byTrace[hits[i].TraceID])
	}
	return nil
}

func (h *Hit) sumUp(all []Span) {
	h.Start, h.Total, h.Spans = h.Span.Start, h.Duration, len(all)
	if len(all) == 0 {
		return // it has just been deleted
	}
	h.Start = all[0].Start
	end := h.Start
	for i := range all {
		one := &all[i]
		if one.End().After(end) {
			end = one.End()
		}
		if one.Failed() {
			h.Errors++
		}
		if one.ParentID == "" && h.Root == nil {
			h.Root = one
		}
	}
	h.Total, h.Services = end.Sub(h.Start), Shares(all)
}

// Node is a span in the tree of its trace.
type Node struct {
	*Span
	Depth int
	Own   time.Duration
	// Gap means that the trace has no span that the parent id leads to.
	Gap bool
}

// Tree puts spans after their parents. The list is in the order of time.
func Tree(list []Span) []Node {
	byID, children := make(map[string]*Span, len(list)), map[string][]*Span{}
	for i := range list {
		byID[list[i].SpanID] = &list[i]
	}
	var roots []*Span
	for i := range list {
		one := &list[i]
		if byID[one.ParentID] == nil || one.ParentID == one.SpanID {
			roots = append(roots, one)
		} else {
			children[one.ParentID] = append(children[one.ParentID], one)
		}
	}
	out, seen := make([]Node, 0, len(list)), make(map[string]bool, len(list))
	var add func(s *Span, depth int)
	add = func(s *Span, depth int) {
		if seen[s.SpanID] {
			return
		}
		seen[s.SpanID] = true
		out = append(out, Node{s, depth, Own(s, children[s.SpanID]), s.ParentID != "" && byID[s.ParentID] == nil})
		for _, c := range children[s.SpanID] {
			add(c, depth+1)
		}
	}
	for _, s := range roots {
		add(s, 0)
	}
	for i := range list { // parents that lead in a circle
		add(&list[i], 0)
	}
	return out
}

// Shares tells how long every program has worked itself: the time of its spans without the time of what
// they have called. Spans are in the order of time.
func Shares(all []Span) []Share {
	children := map[string][]*Span{}
	for i := range all {
		if p := all[i].ParentID; p != "" {
			children[p] = append(children[p], &all[i])
		}
	}
	at := map[string]int{}
	var out []Share
	for i := range all {
		one := &all[i]
		k, ok := at[one.Service]
		if !ok {
			k = len(out)
			at[one.Service] = k
			out = append(out, Share{Service: one.Service})
		}
		out[k].Took += Own(one, children[one.SpanID])
	}
	return out
}

// Own is the time of a span without the time of its children, which are in the order of time and may work
// at once.
func Own(s *Span, children []*Span) time.Duration {
	busy, reached, end := time.Duration(0), s.Start, s.End()
	for _, c := range children {
		from, to := c.Start, c.End()
		if from.Before(reached) {
			from = reached
		}
		if to.After(end) {
			to = end
		}
		if to.After(from) {
			busy += to.Sub(from)
			reached = to
		}
	}
	return s.Duration - busy
}

// Cell counts spans of a band of durations from a moment on.
type Cell struct {
	Start         time.Time
	Band          int
	Count, Errors int64
}

// Histogram counts spans by time and duration. The first step starts at the start of the filter.
func (e *Engine) Histogram(ctx context.Context, s *Store, f Filter, step time.Duration) (out []Cell, err error) {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	ns := step.Nanoseconds()
	_, err = e.run(ctx, s, fmt.Sprintf(`%s | stats by (_time:%dns offset %dns, %s) count() n, count() if (%s:="error") bad`, f.logsQL(), ns, ns-f.From.UnixNano()%ns, fieldBand, fieldStatus), f.From, f.To, func(b vlog.Block) {
		at, band, n, bad := b.Column(vlog.Time), b.Column(fieldBand), b.Column("n"), b.Column("bad")
		for i := range b.Rows {
			start, err := time.Parse(time.RFC3339Nano, at[i])
			one := Cell{Start: start}
			one.Band, _ = strconv.Atoi(band[i]) // the hub and the engine write numbers
			one.Count, _ = strconv.ParseInt(n[i], 10, 64)
			one.Errors, _ = strconv.ParseInt(bad[i], 10, 64)
			if err == nil {
				out = append(out, one)
			}
		}
	})
	return out, err
}

// Operation is a kind of work of a program.
type Operation struct {
	Service, Name, Kind string
	Count, Errors       int64
	P50, P95            time.Duration
}

// lot is the spans of an operation with durations of one band.
type lot struct {
	band, count int64
	min, max    int64 // nanoseconds
}

// quantile finds a duration among lots that are sorted by band. Inside of a band durations are taken as even.
func quantile(lots []lot, count int64, q float64) time.Duration {
	rank := int64(q * float64(count-1))
	for _, l := range lots {
		if rank < l.count {
			if l.count == 1 {
				return time.Duration(l.min)
			}
			return time.Duration(l.min + int64(float64(l.max-l.min)*float64(rank)/float64(l.count-1)))
		}
		rank -= l.count
	}
	return 0
}

// Operations counts spans by program and name, the most frequent first.
//
// The engine keeps samples of values for its own quantiles, which takes gigabytes for thousands of operations.
// Bands need only a few numbers for each of them.
func (e *Engine) Operations(ctx context.Context, s *Store, f Filter) ([]Operation, error) {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	type key struct{ service, name, kind string }
	type sum struct {
		count, errors int64
		lots          []lot
	}
	sums := map[key]*sum{}
	_, err := e.run(ctx, s, fmt.Sprintf(`%s | stats by (%s, %s, %s, %s) count() n, count() if (%s:="error") bad, min(%s) low, max(%s) high`,
		f.logsQL(), fieldService, fieldName, fieldKind, fieldBand, fieldStatus, fieldDuration, fieldDuration), f.From, f.To, func(b vlog.Block) {
		service, name, kind, band := b.Column(fieldService), b.Column(fieldName), b.Column(fieldKind), b.Column(fieldBand)
		n, bad, low, high := b.Column("n"), b.Column("bad"), b.Column("low"), b.Column("high")
		for i := range b.Rows {
			num := func(v string) int64 { x, _ := strconv.ParseInt(v, 10, 64); return x } // the hub and the engine write numbers
			k := key{service[i], name[i], kind[i]}
			x := sums[k]
			if x == nil {
				x = &sum{}
				sums[key{strings.Clone(k.service), strings.Clone(k.name), strings.Clone(k.kind)}] = x
			}
			x.count += num(n[i])
			x.errors += num(bad[i])
			x.lots = append(x.lots, lot{num(band[i]), num(n[i]), num(low[i]), num(high[i])})
		}
	})
	if err != nil {
		return nil, err
	}
	out := make([]Operation, 0, len(sums))
	for k, x := range sums {
		slices.SortFunc(x.lots, func(a, b lot) int { return cmp.Compare(a.band, b.band) })
		out = append(out, Operation{k.service, k.name, k.kind, x.count, x.errors, quantile(x.lots, x.count, 0.5), quantile(x.lots, x.count, 0.95)})
	}
	slices.SortFunc(out, func(a, b Operation) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), strings.Compare(a.Service, b.Service), strings.Compare(a.Name, b.Name), strings.Compare(a.Kind, b.Kind))
	})
	return out[:min(len(out), maxGroups)], nil
}
