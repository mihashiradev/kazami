package metrics

import (
	"context"
	"math"
	"slices"
	"time"

	"github.com/prometheus/common/model"
	"github.com/prometheus/prometheus/model/labels"
	"github.com/prometheus/prometheus/promql"
	"github.com/prometheus/prometheus/promql/parser"
	"github.com/prometheus/prometheus/storage"
)

// A window has to contain several points for rate() to work.
const windowSteps = 4

const forMax = "max_over_time"

// rawFrom is the moment before which only downsampled points are left, 0 if there is none.
func (s *Store) rawFrom() int64 { return s.thin.info().RawFrom }

// querier reads the original points, or with old also the downsampled ones. They are never mixed
// at the same time: before the last downsampled day only those are read, after it the original.
func (s *Store) querier(mint, maxt int64, old bool) (storage.Querier, error) {
	until := s.thin.info().Until
	if !old || until == 0 || mint >= until {
		return s.db.Querier(mint, maxt)
	}
	q := &oldQuerier{}
	main, err := s.thin.queriers(thinMain, mint, min(maxt, until-1))
	if err != nil {
		return nil, err
	}
	peaks, err := s.thin.queriers(thinPeaks, mint, min(maxt, until-1))
	q.main, q.peaks = storage.NewMergeQuerier(main, nil, storage.ChainedSeriesMerge), storage.NewMergeQuerier(peaks, nil, storage.ChainedSeriesMerge)
	q.Querier = q.main
	if err != nil {
		_ = q.main.Close()
		return nil, err
	}
	if maxt >= until {
		raw, err := s.db.Querier(until, maxt)
		if err != nil {
			_ = q.Close()
			return nil, err
		}
		q.raw = clamped{raw, until, maxt}
		q.Querier = storage.NewMergeQuerier([]storage.Querier{q.main, q.raw}, nil, storage.ChainedSeriesMerge)
	}
	return q, nil
}

// oldQuerier reads downsampled points and the original ones after them.
type oldQuerier struct {
	storage.Querier // averages and the original points
	main, peaks     storage.Querier
	raw             storage.Querier // nil if they are not needed
}

func (q *oldQuerier) Select(ctx context.Context, sorted bool, h *storage.SelectHints, ms ...*labels.Matcher) storage.SeriesSet {
	if h == nil || h.Func != forMax {
		return q.Querier.Select(ctx, sorted, h, ms...)
	}
	// There are no separate maximums of counters.
	sets := []storage.SeriesSet{q.peaks.Select(ctx, true, h, ms...), counters{q.main.Select(ctx, true, h, ms...)}}
	if q.raw != nil {
		sets = append(sets, q.raw.Select(ctx, true, h, ms...))
	}
	return storage.NewMergeSeriesSet(sets, 0, storage.ChainedSeriesMerge)
}

func (q *oldQuerier) Close() error {
	err := q.Querier.Close()
	if e := q.peaks.Close(); err == nil {
		err = e
	}
	return err
}

// counters leaves only the series of counters.
type counters struct{ storage.SeriesSet }

func (c counters) Next() bool {
	for c.SeriesSet.Next() {
		if isCounter(c.At().Labels().Get(model.MetricNameLabel)) {
			return true
		}
	}
	return false
}

// clamped narrows the hints: the engine of the store looks at them and not at its own bounds.
type clamped struct {
	storage.Querier
	mint, maxt int64
}

func (q clamped) Select(ctx context.Context, sorted bool, h *storage.SelectHints, ms ...*labels.Matcher) storage.SeriesSet {
	if h != nil {
		narrow := *h
		narrow.Start, narrow.End = max(h.Start, q.mint), min(h.End, q.maxt)
		h = &narrow
	}
	return q.Querier.Select(ctx, sorted, h, ms...)
}

// reach tells what a query reads: back is how far it looks from the moment of evaluation, fixed is
// the oldest absolute time that it names with @, and bound means that it depends on the whole
// period of the chart.
func (x *Expr) reach(from, to time.Time) (back time.Duration, fixed int64, bound bool) {
	fixed = math.MaxInt64
	parser.Inspect(x.tree, func(n parser.Node, path []parser.Node) error {
		sel, ok := n.(*parser.VectorSelector)
		if !ok {
			return nil
		}
		window := lookback
		if len(path) > 0 {
			if m, ok := path[len(path)-1].(*parser.MatrixSelector); ok {
				window = m.Range
			}
		}
		window += sel.OriginalOffset
		at := moment(sel.Timestamp, sel.StartOrEnd, from, to)
		bound = bound || sel.StartOrEnd != 0
		for _, up := range slices.Backward(path) {
			sub, ok := up.(*parser.SubqueryExpr)
			if !ok {
				continue
			}
			bound = bound || sub.StartOrEnd != 0
			if at == nil { // otherwise the subquery does not move the selector
				window += sub.Range + sub.OriginalOffset
				at = moment(sub.Timestamp, sub.StartOrEnd, from, to)
			}
		}
		if at != nil {
			fixed = min(fixed, *at-window.Milliseconds())
		} else {
			back = max(back, window)
		}
		return nil
	})
	return back, fixed, bound
}

func moment(at *int64, edge parser.ItemType, from, to time.Time) *int64 {
	switch edge {
	case parser.START:
		at = new(from.UnixMilli())
	case parser.END:
		at = new(to.UnixMilli())
	}
	return at
}

// oldSteps is how many first steps of a chart need points that are only downsampled.
func (x *Expr) oldSteps(src []Source, from, to time.Time, step time.Duration) int {
	var limit int64
	for _, s := range src {
		limit = max(limit, s.Store.rawFrom())
	}
	if limit == 0 {
		return 0
	}
	all := 1
	if step > 0 {
		all += int(to.Sub(from) / step)
	}
	back, fixed, bound := x.reach(from, to)
	if fixed < limit {
		return all
	}
	missing := limit - (from.UnixMilli() - back.Milliseconds())
	switch {
	case missing <= 0:
		return 0
	case bound || step == 0:
		return all
	}
	return min(all, int((missing+step.Milliseconds()-1)/step.Milliseconds()))
}

// forOld rewrites a query for downsampled points: a window that is too short for them becomes
// longer. It also returns how far to look for the last value of a series.
func (e *Engine) forOld(src []Source, x *Expr, from, to time.Time) (text string, look time.Duration) {
	back, fixed, _ := x.reach(from, to)
	var step time.Duration
	for _, s := range src {
		step = max(step, s.Store.thin.info().step(min(from.UnixMilli()-back.Milliseconds(), fixed), to.UnixMilli()))
	}
	tree, err := e.parser.ParseExpr(x.Text) // a copy
	if err != nil {
		return x.Text, lookback
	}
	return widen(tree, windowSteps*step).String(), max(lookback, step*3/2)
}

// widen makes windows at least as long as given. increase() and delta() grow together with the
// window, so their results are brought back to the length that was asked for.
func widen(e parser.Expr, least time.Duration) parser.Expr {
	switch n := e.(type) {
	case *parser.MatrixSelector:
		if n.Range < least {
			n.Range, n.RangeExpr = least, nil
		}
	case *parser.Call:
		share := 1.0
		for i, a := range n.Args {
			if m, ok := a.(*parser.MatrixSelector); ok && m.Range < least {
				share = float64(m.Range) / float64(least)
			}
			n.Args[i] = widen(a, least)
		}
		if share < 1 && (n.Func.Name == "increase" || n.Func.Name == "delta") {
			return &parser.ParenExpr{Expr: &parser.BinaryExpr{Op: parser.MUL, LHS: n, RHS: &parser.NumberLiteral{Val: share}}}
		}
	case *parser.AggregateExpr:
		n.Expr = widen(n.Expr, least)
		if n.Param != nil {
			n.Param = widen(n.Param, least)
		}
	case *parser.BinaryExpr:
		n.LHS, n.RHS = widen(n.LHS, least), widen(n.RHS, least)
	case *parser.ParenExpr:
		n.Expr = widen(n.Expr, least)
	case *parser.UnaryExpr:
		n.Expr = widen(n.Expr, least)
	case *parser.SubqueryExpr:
		n.Expr = widen(n.Expr, least)
	case *parser.StepInvariantExpr:
		n.Expr = widen(n.Expr, least)
	}
	return e
}

// evaluate answers a query for the steps from..to. A zero step means one moment.
func (e *Engine) evaluate(ctx context.Context, src []Source, x *Expr, from, to time.Time, step time.Duration, old bool) (Result, error) {
	text, opts := x.Text, promql.QueryOpts(nil)
	if old {
		var look time.Duration
		text, look = e.forOld(src, x, from, to)
		opts = promql.NewPrometheusQueryOpts(false, look, nil)
	}
	res, err := e.run(ctx, func(ctx context.Context) (promql.Query, error) {
		if step == 0 {
			return e.ql.NewInstantQuery(ctx, union{src, old}, opts, text, to)
		}
		return e.ql.NewRangeQuery(ctx, union{src, old}, opts, text, from, to, step)
	})
	res.Downsampled = old
	return res, err
}

// join puts the rows of the first part of a chart before those of the second.
func join(a, b Result) Result {
	at := make(map[uint64]int, len(b.Rows))
	for i, r := range b.Rows {
		at[r.Labels.Hash()] = i
	}
	for _, r := range a.Rows {
		if i, ok := at[r.Labels.Hash()]; ok {
			b.Rows[i].Points = append(r.Points, b.Rows[i].Points...)
		} else {
			b.Rows = append(b.Rows, r)
		}
	}
	slices.SortFunc(b.Rows, func(x, y Row) int { return labels.Compare(x.Labels, y.Labels) })
	for _, note := range a.Notes {
		if !slices.Contains(b.Notes, note) {
			b.Notes = append(b.Notes, note)
		}
	}
	b.Downsampled = true
	return b
}
