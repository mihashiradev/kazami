package logs

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/VictoriaMetrics/VictoriaLogs/lib/logstorage"
)

// Errors of queries.
var (
	ErrTimeout = errors.New("the query took too long")
	ErrHeavy   = errors.New("the query needs too much memory")
	ErrBusy    = errors.New("too many queries at once")
)

const (
	queryTimeout = 30 * time.Second
	slotWait     = 10 * time.Second
	maxGroups    = 100_000
	// nearby is how far from a line its neighbours are looked for.
	nearby = 24 * time.Hour
)

// Filter chooses lines. Empty lists mean everything.
type Filter struct {
	Levels, Types, Hosts, Names []string
	Expr                        Expr
	Patterns                    []Pattern // of the store
	Project                     string    // of the store, for counts by project
	From, To                    time.Time // both ends are included
}

// logsQL translates a filter without one of its lists.
func (f Filter) logsQL(skip string) string {
	where, pipes, _ := f.build(skip, nil)
	return where + pipes
}

// build returns the conditions on lines and the steps that read their fields and check them. need names
// the fields that the rest of the query uses, and the conditions before and after they are read.
func (f Filter) build(skip string, need func(*reading) (before, after []string)) (where, pipes string, r *reading) {
	r = &reading{patterns: f.Patterns, project: f.Project}
	var stream, parts, checks []string
	for _, one := range []Values{{Field: Type, Any: f.Types}, {Field: Host, Any: f.Hosts}, {Field: Name, Any: f.Names}} {
		if len(one.Any) > 0 && one.Field != skip {
			stream = append(stream, one.Field+" in ("+quoteAll(one.Any)+")")
		}
	}
	if len(stream) > 0 { // the engine finds sources without reading lines
		parts = append(parts, "{"+strings.Join(stream, ",")+"}")
	}
	if len(f.Levels) > 0 && skip != Level {
		parts = append(parts, Values{Field: Level, Any: f.Levels}.logsQL())
	}
	for _, v := range f.Expr.Fields {
		if v.Field != skip {
			parts = append(parts, v.logsQL())
		}
	}
	for _, t := range f.Expr.Terms {
		parts = append(parts, t.logsQL())
	}
	for _, c := range f.Expr.Conds {
		if c.Field == Message {
			parts = append(parts, Values{Field: fieldMessage, Any: c.Any, Not: c.Not}.logsQL())
			continue
		}
		checks = append(checks, c.after(r))
		if !c.Not {
			parts = append(parts, c.before(r))
		}
	}
	if need != nil {
		before, after := need(r)
		parts, checks = append(parts, before...), append(checks, after...)
	}
	if len(parts) == 0 {
		parts = []string{"*"}
	}
	pipes = r.pipes()
	if len(checks) > 0 {
		pipes += " | filter " + strings.Join(checks, " ")
	}
	return strings.Join(parts, " "), pipes, r
}

// Line is a line that has been found.
type Line struct {
	Row
	Batch string
}

// LineID names a line of a batch.
func LineID(batch string, number int) string { return batch + "-" + strconv.Itoa(number) }

func (l Line) before(o Line) int {
	return cmp.Or(l.Time.Compare(o.Time), strings.Compare(l.Batch, o.Batch), cmp.Compare(l.Number, o.Number))
}

// Engine runs queries. One heavy query must not take all processors.
type Engine struct {
	slots   chan struct{}
	workers int
	// Counting may take long. It has a place of its own, so it does not hold up the search, and at
	// most half of the processors, so alerts are checked in time.
	counting chan struct{}
	counters int
	// Counts for alerts wait neither for people nor for each other for long: they are short.
	watching chan struct{}
	watchers int
}

// NewEngine makes an engine for a number of processors.
func NewEngine() *Engine {
	cpus := runtime.GOMAXPROCS(0)
	workers := max(2, cpus/4)
	return &Engine{slots: make(chan struct{}, max(2, cpus/workers)), workers: workers, counting: make(chan struct{}, 1), counters: max(2, cpus/2),
		watching: make(chan struct{}, 1), watchers: max(1, cpus/4)}
}

// run calls each for every block of the answer. Values are not valid after it returns.
func (e *Engine) run(ctx context.Context, s *Store, query string, from, to time.Time, each func(rows int, column func(string) []string, all []logstorage.BlockColumn)) error {
	wait := time.NewTimer(slotWait)
	defer wait.Stop()
	select {
	case e.slots <- struct{}{}:
		defer func() { <-e.slots }()
	case <-ctx.Done():
		return stopped(ctx)
	case <-wait.C:
		return ErrBusy
	}
	q, err := logstorage.ParseQuery(fmt.Sprintf("options(concurrency=%d) %s", e.workers, query))
	if err != nil {
		return fmt.Errorf("query of logs %q: %w", query, err) // a mistake of the hub
	}
	q.AddTimeFilter(from.UnixNano(), to.UnixNano())
	var stats logstorage.QueryStats
	qctx := logstorage.NewQueryContext(ctx, &stats, []logstorage.TenantID{{}}, q, false, nil)
	var mu sync.Mutex
	err = s.db.RunQuery(qctx, func(_ uint, block *logstorage.DataBlock) {
		mu.Lock()
		defer mu.Unlock()
		n := block.RowsCount()
		none := make([]string, n)
		each(n, func(name string) []string {
			if c := block.GetColumnByName(name); c != nil {
				return c.Values
			}
			return none
		}, block.GetColumns(false))
	})
	if ctx.Err() != nil {
		return stopped(ctx) // the engine returns a part of the answer without an error
	}
	if err != nil && strings.Contains(err.Error(), "not enough memory") {
		return ErrHeavy
	}
	return err
}

func stopped(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return ErrTimeout
	}
	return ctx.Err()
}

func (e *Engine) lines(ctx context.Context, s *Store, query string, from, to time.Time, limit int, order string) ([]Line, error) {
	var out []Line
	err := e.run(ctx, s, fmt.Sprintf("%s | sort by (_time%s) limit %d", query, order, limit), from, to, func(n int, column func(string) []string, all []logstorage.BlockColumn) {
		at, message, level := column(fieldTime), column(fieldMessage), column(Level)
		kind, host, name := column(Type), column(Host), column(Name)
		trace, span, batch, number := column(fieldTrace), column(fieldSpan), column(fieldBatch), column(fieldNumber)
		for i := range n {
			t, err := time.Parse(time.RFC3339Nano, at[i])
			if err != nil {
				continue // the engine writes this field itself
			}
			no, _ := strconv.Atoi(number[i]) // the hub writes this field itself
			l := Line{Batch: strings.Clone(batch[i]), Row: Row{
				Source: Source{strings.Clone(kind[i]), strings.Clone(host[i]), strings.Clone(name[i])},
				Number: no, Time: t.UTC(), Level: strings.Clone(level[i]), Message: strings.Clone(message[i]),
				TraceID: strings.Clone(trace[i]), SpanID: strings.Clone(span[i]),
			}}
			for _, c := range all {
				if !Reserved(c.Name) && !strings.HasPrefix(c.Name, internal) && c.Values[i] != "" {
					l.Attrs = append(l.Attrs, Attr{strings.Clone(c.Name), strings.Clone(c.Values[i])})
				}
			}
			out = append(out, l)
		}
	})
	slices.SortFunc(out, Line.before)
	return out, err
}

// Search returns the newest lines, new ones first. More are left if next is not zero: they are
// not newer than next. Lines of the same moment always come together.
func (e *Engine) Search(ctx context.Context, s *Store, f Filter, limit int) (lines []Line, next time.Time, err error) {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	for ask := limit + 1; ; ask *= 4 {
		lines, err = e.lines(ctx, s, f.logsQL(""), f.From, f.To, ask, " desc")
		if err != nil {
			return nil, time.Time{}, err
		}
		slices.Reverse(lines)
		if len(lines) < ask {
			return lines, time.Time{}, nil
		}
		last := lines[len(lines)-1].Time
		cut := slices.IndexFunc(lines, func(l Line) bool { return l.Time.Equal(last) })
		if cut > 0 {
			return lines[:cut], last, nil
		}
		// All of them belong to one moment, and there may be more.
	}
}

// Around returns the neighbours of a line in its source, in the order of time.
func (e *Engine) Around(ctx context.Context, s *Store, of Source, at time.Time, batch string, number, n int) ([]Line, error) {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	f := Filter{Types: []string{of.Type}, Names: []string{of.Name}}
	if of.Host != "" {
		f.Hosts = []string{of.Host}
	}
	query := f.logsQL("")
	if of.Host == "" {
		query += ` host:""`
	}
	before, err := e.beside(ctx, s, query, at.Add(-nearby), at, n, true)
	if err != nil {
		return nil, err
	}
	after, err := e.beside(ctx, s, query, at, at.Add(nearby), n, false)
	if err != nil {
		return nil, err
	}
	all := slices.Concat(before, after)
	slices.SortFunc(all, Line.before)
	all = slices.CompactFunc(all, func(a, b Line) bool { return a.before(b) == 0 })
	i := slices.IndexFunc(all, func(l Line) bool { return l.Batch == batch && l.Number == number })
	if i < 0 {
		return []Line{}, nil
	}
	return all[max(0, i-n):min(len(all), i+n+1)], nil
}

// beside returns all lines of the moment at one end of a period and at least n lines next to them.
func (e *Engine) beside(ctx context.Context, s *Store, query string, from, to time.Time, n int, back bool) ([]Line, error) {
	moment, order := from, ""
	if back {
		moment, order = to, " desc"
	}
	for ask := n + 50; ; ask *= 4 {
		list, err := e.lines(ctx, s, query, from, to, ask, order)
		if err != nil || len(list) < ask {
			return list, err
		}
		others := 0
		for _, l := range list {
			if !l.Time.Equal(moment) {
				others++
			}
		}
		if others >= n {
			return list, nil
		}
	}
}

// Bucket counts lines of a level from a moment on.
type Bucket struct {
	Start time.Time
	Level string
	Count int64
}

// Histogram counts lines by time and level. The first bucket starts at the start of the filter.
// The engine subtracts the offset from the start of a bucket.
func (e *Engine) Histogram(ctx context.Context, s *Store, f Filter, step time.Duration) ([]Bucket, error) {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	var out []Bucket
	err := e.run(ctx, s, fmt.Sprintf("%s | stats by (_time:%dns offset %dns, level) count() n", f.logsQL(""), step.Nanoseconds(), step.Nanoseconds()-f.From.UnixNano()%step.Nanoseconds()), f.From, f.To, func(n int, column func(string) []string, _ []logstorage.BlockColumn) {
		at, level, count := column(fieldTime), column(Level), column("n")
		for i := range n {
			t, err := time.Parse(time.RFC3339Nano, at[i])
			c, err2 := strconv.ParseInt(count[i], 10, 64)
			if err == nil && err2 == nil {
				out = append(out, Bucket{t, strings.Clone(level[i]), c})
			}
		}
	})
	return out, err
}

// Facets are the fields whose values can be chosen.
var Facets = []string{Level, Type, Host, Name}

// Chosen reports whether the filter limits a field.
func (f Filter) Chosen(field string) bool { return f.logsQL("") != f.logsQL(field) }

// Group counts lines of one level from one source.
type Group struct {
	Source
	Level string
	Count int64
}

// Value returns the value of a facet.
func (g Group) Value(facet string) string {
	switch facet {
	case Level:
		return g.Level
	case Type:
		return g.Type
	case Host:
		return g.Host
	}
	return g.Name
}

// Groups counts lines by source and level. The choice of the field skip does not matter: people
// want to see what another choice would give.
func (e *Engine) Groups(ctx context.Context, s *Store, f Filter, skip string) ([]Group, error) {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	var out []Group
	err := e.run(ctx, s, fmt.Sprintf("%s | stats by (%s) count() n | limit %d", f.logsQL(skip), strings.Join(Facets, ", "), maxGroups), f.From, f.To, func(n int, column func(string) []string, _ []logstorage.BlockColumn) {
		level, kind, host, name, count := column(Level), column(Type), column(Host), column(Name), column("n")
		for i := range n {
			c, _ := strconv.ParseInt(count[i], 10, 64) // the engine writes numbers
			out = append(out, Group{Source{strings.Clone(kind[i]), strings.Clone(host[i]), strings.Clone(name[i])}, strings.Clone(level[i]), c})
		}
	})
	return out, err
}

// Written returns the numbers of the lines of a batch that are already in the store. The times
// of the batch limit where to look.
func (e *Engine) Written(ctx context.Context, s *Store, batch string, from, to time.Time) (map[int]bool, error) {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	out := map[int]bool{}
	err := e.run(ctx, s, fieldBatch+":="+quote(batch)+" | fields "+fieldNumber, from, to, func(_ int, column func(string) []string, _ []logstorage.BlockColumn) {
		for _, v := range column(fieldNumber) {
			if n, err := strconv.Atoi(v); err == nil {
				out[n] = true
			}
		}
	})
	return out, err
}
