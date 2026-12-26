package logs

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/VictoriaMetrics/VictoriaLogs/lib/logstorage"

	"github.com/mihashiradev/kazami/internal/store/vlog"
)

// ErrGroups means that an answer would have too many groups.
var ErrGroups = errors.New("too many groups")

// Shard is a store that a count reads.
type Shard struct {
	Store    *Store
	Project  string // how the project is called in the answer
	Patterns []Pattern
}

// StatsRow is a row of an answer.
type StatsRow struct {
	Time   time.Time // the start of a step, zero if there are none
	By     []string
	Values []float64 // NaN if there is nothing to count
}

// StatsAnswer is what has been counted.
type StatsAnswer struct {
	Rows  []StatsRow
	Units []string // of the functions
	// More means that there are more groups than the answer shows.
	More bool
}

const (
	// Pages with several counts wait for each other here.
	countWait    = 30 * time.Second
	watchTimeout = 10 * time.Second

	// marker stands in a query for the part that every store has its own.
	marker    = internal + "store"
	countVar  = internal + "c"
	valueVar  = internal + "v"
	sampleVar = internal + "s"
)

// anyNumber excludes values that are not numbers.
func anyNumber(name string) string { return name + ":range[-inf, inf]" }

func (c Call) logsQL(r *reading) string {
	if c.Fn == Count && c.Field == "" {
		return "count()"
	}
	switch c.Fn {
	case Count:
		return "count(" + r.text(c.Field) + ")"
	case Uniq:
		return "count_uniq_hash(" + r.text(c.Field) + ")"
	}
	name := numberVar(r.need(c.Field, true))
	fn := c.Fn + "(" + name + ")"
	if p, ok := strings.CutPrefix(c.Fn, "p"); ok {
		n, _ := strconv.Atoi(p) // the parser lets only numbers through
		fn = "quantile(" + strconv.FormatFloat(float64(n)/100, 'f', -1, 64) + ", " + name + ")"
	}
	return fn + " if (" + anyNumber(name) + ")"
}

// numeric reports whether a function needs numbers.
func (c Call) numeric() bool { return c.Fn != Count && c.Fn != Uniq }

// Check finds functions that cannot work.
func (s Stats) Check() error {
	for _, c := range s.Calls {
		if c.numeric() && builtin(c.Field) != "" {
			return &StepError{StepField, c.String()}
		}
	}
	return nil
}

// need says which fields the lines must have: all fields that they are grouped by, and at least one
// of those that are counted.
func (s Stats) need(r *reading) (before, after []string) {
	for _, name := range s.By {
		if text := r.text(name); builtin(name) == "" {
			before = append(before, r.may(name))
			after = append(after, text+":*")
		}
	}
	var may, has []string
	for _, c := range s.Calls {
		switch {
		case c.Field == "":
			return before, after // every line counts
		case builtin(c.Field) != "":
			r.text(c.Field)
			return before, after
		case c.numeric():
			has = append(has, anyNumber(numberVar(r.need(c.Field, true))))
		default:
			has = append(has, r.text(c.Field)+":*")
		}
		may = append(may, r.may(c.Field))
	}
	return append(before, "("+strings.Join(may, " or ")+")"), append(after, "("+strings.Join(has, " or ")+")")
}

// column is the place of the column to sort by: a function, or a field if by is true.
func (s Stats) column() (i int, by bool) {
	if i := slices.IndexFunc(s.Calls, func(c Call) bool { return c.String() == s.Sort }); i >= 0 {
		return i, false
	}
	if i := slices.Index(s.By, s.Sort); i >= 0 {
		return i, true
	}
	return 0, false
}

// logsQL writes the part of the query that is the same for all stores.
func (s Stats) logsQL(r *reading, step time.Duration, start time.Time, limit int) string {
	var by, names, calls []string
	if step > 0 {
		n := step.Nanoseconds()
		by = append(by, fmt.Sprintf("_time:%dns offset %dns", n, (n-start.UnixNano()%n)%n))
	}
	for _, name := range s.By {
		names = append(names, r.text(name))
	}
	by = append(by, names...)
	calls = append(calls, "count() "+countVar)
	for i, c := range s.Calls {
		calls = append(calls, c.logsQL(r)+" "+valueVar+strconv.Itoa(i))
		if c.numeric() {
			calls = append(calls, "any("+textVar(r.need(c.Field, true))+") "+sampleVar+strconv.Itoa(i))
		}
	}
	out := "stats "
	if len(by) > 0 {
		out += "by (" + strings.Join(by, ", ") + ") "
	}
	out += strings.Join(calls, ", ")
	if step > 0 || len(names) == 0 {
		return out + " | limit " + strconv.Itoa(limit)
	}
	i, field := s.column()
	order := valueVar + strconv.Itoa(i)
	if field {
		order = names[i]
	}
	if s.Asc {
		order += " asc"
	} else {
		order += " desc"
	}
	return out + " | sort by (" + order + ", " + strings.Join(names, ", ") + ") limit " + strconv.Itoa(limit)
}

// Stats counts the lines of several stores together. start and step come from Stats.Step.
func (e *Engine) Stats(ctx context.Context, parts []Shard, f Filter, step time.Duration, start time.Time) (StatsAnswer, error) {
	return e.stats(ctx, e.counting, e.counters, queryTimeout, parts, f, step, start)
}

// Watch counts for alerts: it has a place of its own and less time.
func (e *Engine) Watch(ctx context.Context, parts []Shard, f Filter) (StatsAnswer, error) {
	return e.stats(ctx, e.watching, e.watchers, watchTimeout, parts, f, 0, f.From)
}

func (e *Engine) stats(ctx context.Context, slot chan struct{}, workers int, limited time.Duration, parts []Shard, f Filter, step time.Duration, start time.Time) (StatsAnswer, error) {
	wait := time.NewTimer(countWait)
	defer wait.Stop()
	select {
	case slot <- struct{}{}:
		defer func() { <-slot }()
	case <-ctx.Done():
		return StatsAnswer{}, vlog.Stopped(ctx)
	case <-wait.C:
		return StatsAnswer{}, ErrBusy
	}
	ctx, cancel := context.WithTimeout(ctx, limited)
	defer cancel()
	s := *f.Expr.Stats
	if step == 0 {
		limit := min(MaxRows, cmp.Or(s.Limit, defaultRows))
		out, err := e.count(ctx, workers, parts, f, s, 0, start, limit+1)
		if out.More = len(out.Rows) > limit; out.More {
			out.Rows = out.Rows[:limit]
		}
		return out, err
	}
	limit := min(MaxLines, cmp.Or(s.Limit, defaultLines))
	out, err := e.count(ctx, workers, parts, f, s, step, start, maxFetch+1)
	if len(s.By) > 0 && (errors.Is(err, ErrHeavy) || err == nil && len(out.Rows) > maxFetch) {
		// There are too many groups to follow all of them, so find those that will be shown first.
		return e.countTop(ctx, workers, parts, f, s, step, start, limit)
	}
	if err != nil {
		return StatsAnswer{}, err
	}
	if len(out.Rows) > maxFetch {
		return StatsAnswer{}, ErrGroups
	}
	out.Rows, out.More = s.best(out.Rows, limit)
	return out, nil
}

func (e *Engine) countTop(ctx context.Context, workers int, parts []Shard, f Filter, s Stats, step time.Duration, start time.Time, limit int) (StatsAnswer, error) {
	top, err := e.count(ctx, workers, parts, f, s, 0, start, limit+1)
	if err != nil {
		return StatsAnswer{}, err
	}
	more := len(top.Rows) > limit
	if more {
		top.Rows = top.Rows[:limit]
	}
	if len(top.Rows) == 0 {
		return top, nil
	}
	only := func(r *reading) string {
		var b []string
		for _, row := range top.Rows {
			one := make([]string, len(s.By))
			for k, name := range s.By {
				one[k] = r.text(name) + ":=" + quote(row.By[k])
			}
			b = append(b, "("+strings.Join(one, " ")+")")
		}
		return strings.Join(b, " or ")
	}
	out, err := e.countOnly(ctx, workers, parts, f, s, step, start, maxFetch+1, only)
	if err != nil {
		return StatsAnswer{}, err
	}
	out.Rows, _ = s.best(out.Rows, limit)
	out.More = more
	return out, nil
}

// best leaves the groups that go first by the chosen column.
func (s Stats) best(rows []StatsRow, limit int) ([]StatsRow, bool) {
	if len(s.By) == 0 {
		slices.SortFunc(rows, func(a, b StatsRow) int { return a.Time.Compare(b.Time) })
		return rows, false
	}
	const sep = "\x00"
	column, field := s.column()
	rank := map[string]float64{}
	for _, row := range rows {
		key := strings.Join(row.By, sep)
		was, seen := rank[key]
		v := row.Values[column]
		if field || math.IsNaN(v) {
			v = 0
		}
		switch fn := s.Calls[column].Fn; {
		case !seen:
			rank[key] = v
		case fn == Count || fn == Sum || fn == Uniq:
			rank[key] = was + v
		case s.Asc:
			rank[key] = min(was, v)
		default:
			rank[key] = max(was, v)
		}
	}
	keys := make([]string, 0, len(rank))
	for key := range rank {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(a, b string) int {
		by := cmp.Compare(rank[a], rank[b])
		if field {
			by = strings.Compare(strings.Split(a, sep)[column], strings.Split(b, sep)[column])
		}
		if !s.Asc {
			by = -by
		}
		return cmp.Or(by, strings.Compare(a, b))
	})
	more := len(keys) > limit
	place := map[string]int{}
	for i, key := range keys[:min(limit, len(keys))] {
		place[key] = i
	}
	rows = slices.DeleteFunc(rows, func(r StatsRow) bool { _, ok := place[strings.Join(r.By, sep)]; return !ok })
	slices.SortFunc(rows, func(a, b StatsRow) int {
		return cmp.Or(cmp.Compare(place[strings.Join(a.By, sep)], place[strings.Join(b.By, sep)]), a.Time.Compare(b.Time))
	})
	return rows, more
}

func (e *Engine) count(ctx context.Context, workers int, parts []Shard, f Filter, s Stats, step time.Duration, start time.Time, limit int) (StatsAnswer, error) {
	return e.countOnly(ctx, workers, parts, f, s, step, start, limit, nil)
}

// countOnly counts in every store and joins the answers as a cluster of the engine does. only
// chooses the groups to count, nil means all.
func (e *Engine) countOnly(ctx context.Context, workers int, parts []Shard, f Filter, s Stats, step time.Duration, start time.Time, limit int, only func(*reading) string) (StatsAnswer, error) {
	need := func(r *reading) (before, after []string) {
		if before, after = s.need(r); only != nil {
			after = append(after, "("+only(r)+")")
		}
		return before, after
	}
	out := StatsAnswer{Units: make([]string, len(s.Calls))}
	if len(parts) == 0 {
		return out, nil
	}
	own := make([]string, len(parts))
	var r *reading
	for i, p := range parts {
		f.Patterns, f.Project = p.Patterns, p.Project
		var where, pipes string
		where, pipes, r = f.build("", need)
		own[i] = where + pipes
	}
	q, err := logstorage.ParseQuery(fmt.Sprintf("options(concurrency=%d) %s | %s", workers, quote(marker), s.logsQL(r, step, start, limit)))
	if err != nil {
		return out, fmt.Errorf("count logs: %w", err) // a mistake of the hub
	}
	var stats logstorage.QueryStats
	qctx := logstorage.NewQueryContext(ctx, &stats, []logstorage.TenantID{{}}, q, false, nil)
	var mu sync.Mutex
	join := logstorage.NewNetQueryRunner(qctx, func(*logstorage.QueryContext, logstorage.WriteDataBlockFunc) error {
		return errors.New("a count has no inner queries")
	}, func(_ uint, block *logstorage.DataBlock) {
		mu.Lock()
		defer mu.Unlock()
		out.add(s, r, block, step > 0)
	})
	err = join.Run(ctx, workers, func(stop <-chan struct{}, q *logstorage.Query, write logstorage.WriteDataBlockFunc) error {
		_, tail, ok := strings.Cut(q.String(), " | ")
		if !ok {
			return fmt.Errorf("count logs: no steps in %q", q.String())
		}
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		go func() {
			select {
			case <-stop:
				cancel()
			case <-ctx.Done():
			}
		}()
		for i, p := range parts { // one after another: a store uses all the processors that a count may take
			one, err := logstorage.ParseQuery(fmt.Sprintf("options(concurrency=%d) %s | %s", workers, own[i], tail))
			if err != nil {
				return fmt.Errorf("count logs %q: %w", own[i], err) // a mistake of the hub
			}
			one.AddTimeFilter(f.From.UnixNano(), f.To.UnixNano())
			var mu sync.Mutex
			if err := p.Store.RunQuery(qctx.WithContext(ctx).WithQuery(one), func(_ uint, block *logstorage.DataBlock) {
				mu.Lock()
				defer mu.Unlock()
				write(uint(i), block)
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if ctx.Err() != nil {
		return StatsAnswer{}, vlog.Stopped(ctx)
	}
	if err != nil && strings.Contains(err.Error(), "not enough memory") {
		return StatsAnswer{}, ErrHeavy
	}
	return out, err
}

func (a *StatsAnswer) add(s Stats, r *reading, block *logstorage.DataBlock, timed bool) {
	n := block.RowsCount()
	none := make([]string, n)
	column := func(name string) []string {
		if c := block.GetColumnByName(name); c != nil {
			return c.Values
		}
		return none
	}
	rows := make([]StatsRow, n)
	lines := column(countVar)
	for i := range rows {
		rows[i] = StatsRow{By: make([]string, len(s.By)), Values: make([]float64, len(s.Calls))}
	}
	if timed {
		for i, v := range column(fieldTime) {
			rows[i].Time, _ = time.Parse(time.RFC3339Nano, v) // the engine writes it
		}
	}
	for k, name := range s.By {
		for i, v := range column(r.text(name)) {
			rows[i].By[k] = strings.Clone(v)
		}
	}
	for k, c := range s.Calls {
		for i, v := range column(valueVar + strconv.Itoa(k)) {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				f = math.NaN()
			}
			rows[i].Values[k] = f
		}
		if c.numeric() {
			for _, v := range column(sampleVar + strconv.Itoa(k)) {
				a.Units[k] = cmp.Or(a.Units[k], unitOf(v))
			}
		}
	}
	for i, row := range rows {
		if lines[i] != "0" { // a count without groups answers even if nothing has been found
			a.Rows = append(a.Rows, row)
		}
	}
}

// One checks that there is one number for a group, as metrics and alerts need it.
func (s *Stats) One() error {
	switch {
	case s == nil:
		return &StepError{StepCount, ""}
	case len(s.Calls) > 1:
		return &StepError{StepOne, s.Calls[1].String()}
	case s.Every > 0 || s.Auto:
		return &StepError{StepOne, "every"}
	case s.Limit > 0:
		return &StepError{StepOne, "limit"}
	case s.Sort != "" || s.Asc:
		return &StepError{StepOne, "sort"}
	}
	return s.Check()
}

// Only leaves the lines that belong to a group of a count.
func (x *Expr) Only(by, values []string) {
	for i, name := range by {
		if b := builtin(name); b != "" && b != fieldMessage {
			x.Fields = append(x.Fields, Values{Field: b, Any: []string{values[i]}})
		} else {
			x.Conds = append(x.Conds, Cond{Field: name, Op: opEqual, Any: []string{values[i]}})
		}
	}
}
