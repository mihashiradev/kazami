package metrics

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/prometheus/common/model"
	"github.com/prometheus/prometheus/model/labels"
	"github.com/prometheus/prometheus/promql"
	"github.com/prometheus/prometheus/promql/parser"
	"github.com/prometheus/prometheus/storage"
	"github.com/prometheus/prometheus/util/annotations"
)

const (
	// ProjectLabel is set by the hub on every point of a project.
	ProjectLabel = "project"
	// HostLabel is set by the hub on data of agents.
	HostLabel = "host"

	queryTimeout   = 30 * time.Second
	lookback       = 5 * time.Minute
	defaultSamples = 50_000_000
	sampleBytes    = 16
)

// Errors of queries.
var (
	ErrTooManyQueries = errors.New("too many queries at once")
	ErrTimeout        = errors.New("the query takes too long")
	ErrTooManySamples = errors.New("the query reads too many points")
)

// ParseError is a mistake in a query. Pos counts bytes from the start.
type ParseError struct {
	Pos  int
	Text string
}

func (e *ParseError) Error() string { return e.Text }

// Source is an open store together with the project it belongs to. The project is empty
// for data that does not belong to any.
type Source struct {
	Project string
	Store   *Store
}

// Engine evaluates PromQL.
type Engine struct {
	ql     *promql.Engine
	parser parser.Parser
	slots  chan struct{}
}

// NewEngine makes an engine. memory is the limit of the hub in bytes, 0 if there is none:
// one query may take at most half of it.
func NewEngine(log *slog.Logger, concurrent int, memory int64) *Engine {
	samples := int64(defaultSamples)
	if memory > 0 {
		samples = min(samples, memory/2/sampleBytes)
	}
	p := parser.NewParser(parser.Options{})
	return &Engine{
		parser: p,
		slots:  make(chan struct{}, concurrent),
		ql: promql.NewEngine(promql.EngineOpts{
			Logger: log, Parser: p, MaxSamples: int(samples), Timeout: queryTimeout, LookbackDelta: lookback,
			EnableAtModifier: true, EnableNegativeOffset: true,
			NoStepSubqueryIntervalFn: func(int64) int64 { return time.Minute.Milliseconds() },
		}),
	}
}

// Expr is a checked query.
type Expr struct {
	Text string
	tree parser.Expr
}

// Parse checks a query.
func (e *Engine) Parse(text string) (*Expr, error) {
	tree, err := e.parser.ParseExpr(text)
	if err != nil {
		var list parser.ParseErrors
		if errors.As(err, &list) && len(list) > 0 {
			return nil, &ParseError{Pos: int(list[0].PositionRange.Start), Text: list[0].Err.Error()}
		}
		return nil, &ParseError{Text: err.Error()}
	}
	return &Expr{Text: text, tree: tree}, nil
}

// ParseSelector reads a selector like up{job="x"} for lists of series and labels.
func (e *Engine) ParseSelector(text string) ([]*labels.Matcher, error) {
	x, err := e.Parse(text)
	if err != nil {
		return nil, err
	}
	sel, ok := x.tree.(*parser.VectorSelector)
	if !ok {
		return nil, &ParseError{Text: "a selector is expected, like up{job=\"api\"}"}
	}
	return sel.LabelMatchers, nil
}

// Pretty formats a query.
func (x *Expr) Pretty() string { return x.tree.Pretty(0) }

// Type is the type of the result: vector, matrix, scalar or string.
func (x *Expr) Type() string { return string(x.tree.Type()) }

// Needs reports whether the query can touch the data of a project. All points of a project have
// the same label, so the stores of the others may stay closed.
func (x *Expr) Needs(project string) bool {
	need := false
	parser.Inspect(x.tree, func(n parser.Node, _ []parser.Node) error {
		if sel, ok := n.(*parser.VectorSelector); ok {
			need = need || Matches(sel.LabelMatchers, project)
		}
		return nil
	})
	return need
}

// Matches reports whether a selector allows the data of a project.
func Matches(ms []*labels.Matcher, project string) bool {
	return !slices.ContainsFunc(ms, func(m *labels.Matcher) bool { return m.Name == ProjectLabel && !m.Matches(project) })
}

// SmallWindow finds a window like [1m] that is shorter than the step of the chart: such a
// chart skips a part of the points.
func (x *Expr) SmallWindow(step time.Duration) bool {
	found := false
	parser.Inspect(x.tree, func(n parser.Node, _ []parser.Node) error {
		if sel, ok := n.(*parser.MatrixSelector); ok && sel.Range < step {
			found = true
		}
		return nil
	})
	return found
}

// union shows the stores of several projects as one.
type union []Source

func (u union) Querier(mint, maxt int64) (storage.Querier, error) {
	list := make([]storage.Querier, 0, len(u))
	for _, s := range u {
		q, err := s.Store.db.Querier(mint, maxt)
		if err != nil {
			for _, open := range list {
				_ = open.Close()
			}
			return nil, err
		}
		list = append(list, scoped{q, s.Project})
	}
	if len(list) == 1 {
		return list[0], nil
	}
	return storage.NewMergeQuerier(list, nil, storage.ChainedSeriesMerge), nil
}

// scoped does not read a store whose project the selector excludes.
type scoped struct {
	storage.Querier
	project string
}

func (q scoped) Select(ctx context.Context, sorted bool, h *storage.SelectHints, ms ...*labels.Matcher) storage.SeriesSet {
	if !Matches(ms, q.project) {
		return storage.EmptySeriesSet()
	}
	return q.Querier.Select(ctx, sorted, h, ms...)
}

// Row is a series of an answer.
type Row struct {
	Labels labels.Labels
	Points []Point
}

// Result is the answer to a query. A scalar is one row without labels.
type Result struct {
	Rows []Row
	// Notes are remarks of the engine, for example about rate() of a gauge.
	Notes []string
}

// Instant evaluates a query at a moment.
func (e *Engine) Instant(ctx context.Context, src []Source, x *Expr, at time.Time) (Result, error) {
	return e.run(ctx, func(ctx context.Context) (promql.Query, error) {
		return e.ql.NewInstantQuery(ctx, union(src), nil, x.Text, at)
	})
}

// Range evaluates a query at every step between two moments.
func (e *Engine) Range(ctx context.Context, src []Source, x *Expr, from, to time.Time, step time.Duration) (Result, error) {
	return e.run(ctx, func(ctx context.Context) (promql.Query, error) {
		return e.ql.NewRangeQuery(ctx, union(src), nil, x.Text, from, to, step)
	})
}

func (e *Engine) run(ctx context.Context, prepare func(context.Context) (promql.Query, error)) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	select {
	case e.slots <- struct{}{}:
		defer func() { <-e.slots }()
	case <-ctx.Done():
		return Result{}, ErrTooManyQueries
	}
	q, err := prepare(ctx)
	if err != nil {
		return Result{}, &ParseError{Text: err.Error()} // a range query of a string and the like
	}
	defer q.Close()
	res := q.Exec(ctx)
	if res.Err != nil {
		return Result{}, queryError(res.Err)
	}
	return resultOf(res), nil
}

func queryError(err error) error {
	var (
		timeout promql.ErrQueryTimeout
		samples promql.ErrTooManySamples
		store   promql.ErrStorage
	)
	switch {
	case errors.As(err, &timeout):
		return ErrTimeout
	case errors.As(err, &samples):
		return ErrTooManySamples
	case errors.As(err, &store), errors.Is(err, context.Canceled):
		return err
	}
	var canceled promql.ErrQueryCanceled
	if errors.As(err, &canceled) {
		return context.Canceled
	}
	// Everything else is about the query itself: labels that do not match, a wrong argument.
	return &ParseError{Text: err.Error()}
}

func resultOf(res *promql.Result) Result {
	out := Result{Rows: []Row{}}
	warnings, infos := res.Warnings.AsStrings("", 5, 5)
	out.Notes = append(warnings, infos...)
	switch v := res.Value.(type) {
	case promql.Matrix:
		for _, s := range v {
			row := Row{Labels: s.Metric, Points: make([]Point, len(s.Floats))}
			for i, p := range s.Floats {
				row.Points[i] = Point{T: p.T, V: p.F}
			}
			if len(row.Points) > 0 {
				out.Rows = append(out.Rows, row)
			}
		}
	case promql.Vector:
		for _, s := range v {
			out.Rows = append(out.Rows, Row{Labels: s.Metric, Points: []Point{{T: s.T, V: s.F}}})
		}
	case promql.Scalar:
		out.Rows = append(out.Rows, Row{Points: []Point{{T: v.T, V: v.V}}})
	}
	return out
}

func (e *Engine) read(ctx context.Context, src []Source, from, to time.Time, fn func(context.Context, storage.Querier) error) error {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	if len(src) == 0 {
		return nil
	}
	q, err := union(src).Querier(from.UnixMilli(), to.UnixMilli())
	if err != nil {
		return err
	}
	err = errors.Join(fn(ctx, q), q.Close())
	if errors.Is(err, context.DeadlineExceeded) {
		return ErrTimeout
	}
	return err
}

// Labels lists label names of the series that match any of the selectors, or of all series.
func (e *Engine) Labels(ctx context.Context, src []Source, sel [][]*labels.Matcher, from, to time.Time) ([]string, error) {
	return e.strings(ctx, src, sel, from, to, func(ctx context.Context, q storage.Querier, ms []*labels.Matcher) ([]string, annotations.Annotations, error) {
		return q.LabelNames(ctx, nil, ms...)
	})
}

// LabelValues lists the values of a label.
func (e *Engine) LabelValues(ctx context.Context, src []Source, name string, sel [][]*labels.Matcher, from, to time.Time) ([]string, error) {
	return e.strings(ctx, src, sel, from, to, func(ctx context.Context, q storage.Querier, ms []*labels.Matcher) ([]string, annotations.Annotations, error) {
		return q.LabelValues(ctx, name, nil, ms...)
	})
}

type lister func(context.Context, storage.Querier, []*labels.Matcher) ([]string, annotations.Annotations, error)

func (e *Engine) strings(ctx context.Context, src []Source, sel [][]*labels.Matcher, from, to time.Time, list lister) ([]string, error) {
	if len(sel) == 0 {
		sel = [][]*labels.Matcher{nil}
	}
	seen := map[string]struct{}{}
	for _, ms := range sel {
		// LabelNames and LabelValues do not go through scoped.Select
		open := slices.DeleteFunc(slices.Clone(src), func(s Source) bool { return !Matches(ms, s.Project) })
		err := e.read(ctx, open, from, to, func(ctx context.Context, q storage.Querier) error {
			found, _, err := list(ctx, q, ms)
			for _, v := range found {
				seen[string([]byte(v))] = struct{}{} // the original dies with the querier
			}
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return slices.Sorted(maps.Keys(seen)), nil
}

// Series lists label sets that match any of the selectors, at most limit of them.
func (e *Engine) Series(ctx context.Context, src []Source, sel [][]*labels.Matcher, from, to time.Time, limit int) (out []labels.Labels, cut bool, err error) {
	seen := map[uint64]struct{}{}
	for _, ms := range sel {
		err := e.read(ctx, src, from, to, func(ctx context.Context, q storage.Querier) error {
			set := q.Select(ctx, true, &storage.SelectHints{Start: from.UnixMilli(), End: to.UnixMilli(), Func: "series"}, ms...)
			for set.Next() {
				l := set.At().Labels()
				if _, ok := seen[l.Hash()]; ok {
					continue
				}
				if len(out) >= limit {
					cut = true
					break
				}
				seen[l.Hash()] = struct{}{}
				out = append(out, l.Copy())
			}
			return set.Err()
		})
		if err != nil {
			return nil, false, err
		}
	}
	return out, cut, nil
}

// CountByName tells how many active series every metric has.
func (s *Store) CountByName(ctx context.Context) (map[string]int, error) {
	idx, err := s.db.Head().Index()
	if err != nil {
		return nil, err
	}
	defer func() { _ = idx.Close() }()
	names, err := idx.LabelValues(ctx, model.MetricNameLabel, nil)
	if err != nil {
		return nil, err
	}
	out := make(map[string]int, len(names))
	for _, name := range names {
		p, err := idx.Postings(ctx, model.MetricNameLabel, name)
		if err != nil {
			return nil, err
		}
		n := 0
		for p.Next() {
			n++
		}
		if err := p.Err(); err != nil {
			return nil, err
		}
		out[name] = n
	}
	return out, nil
}

// Selectors lists the selectors of a query as they are written in it.
func (x *Expr) Selectors() (out []Selector) {
	parser.Inspect(x.tree, func(n parser.Node, _ []parser.Node) error {
		if sel, ok := n.(*parser.VectorSelector); ok {
			out = append(out, Selector{Text: sel.String(), Matchers: sel.LabelMatchers})
		}
		return nil
	})
	return out
}

// Selector is a part of a query that reads data.
type Selector struct {
	Text     string
	Matchers []*labels.Matcher
}

// ParseDuration reads a duration like 30s or 1h30m.
func ParseDuration(text string) (time.Duration, error) {
	d, err := model.ParseDuration(text)
	return time.Duration(d), err
}
