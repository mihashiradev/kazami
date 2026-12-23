package logs

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/VictoriaMetrics/VictoriaLogs/lib/logstorage"
)

// Live finds what a count needs in lines that are not in the store yet. The lines go through the same
// steps of the engine as they would in a query, so both give the same numbers.
type Live struct {
	filter Filter
	call   Call
	by     []string // columns of the answer
	value  int      // the number of the field with the value, -1 if lines are counted
	query  string
}

// LiveRow is a line that is counted.
type LiveRow struct {
	By    []string
	Value float64 // 1 if lines are counted
	Unit  string  // of the value, as in StatsAnswer
}

// liveRows is how many lines the engine gets at once.
const liveRows = 1000

// NewLive prepares a count. The filter needs no period.
func NewLive(f Filter) (*Live, error) {
	s := f.Expr.Stats
	if err := s.One(); err != nil {
		return nil, err
	}
	l := &Live{filter: f, call: s.Calls[0], value: -1}
	// These are checked before the engine sees the lines, see fits.
	f.Levels, f.Types, f.Hosts, f.Names = nil, nil, nil, nil
	where, pipes, r := f.build("", s.need)
	columns := []string{Level} // one that every line has
	for _, name := range s.By {
		l.by = append(l.by, r.text(name))
	}
	if l.call.numeric() {
		l.value = r.need(l.call.Field, true)
		columns = append(columns, numberVar(l.value), textVar(l.value))
	}
	for _, name := range l.by {
		if !slices.Contains(columns, name) {
			columns = append(columns, name)
		}
	}
	// The engine runs everything after a limit on the blocks that it is given, not in a store.
	l.query = "options(concurrency=1) * | limit " + strconv.Itoa(math.MaxInt32)
	if where != "*" { // as a step it would leave out the lines without a text
		l.query += " | filter " + where
	}
	l.query += pipes + " | fields " + quoteAll(columns)
	if _, err := logstorage.ParseQuery(l.query); err != nil {
		return nil, fmt.Errorf("count new lines %q: %w", l.query, err) // a mistake of the hub
	}
	return l, nil
}

// fits checks the usual fields, which decide about most of the lines.
func (l *Live) fits(r *Row) bool {
	in := func(list []string, v string) bool { return len(list) == 0 || slices.Contains(list, v) }
	if !in(l.filter.Levels, r.Level) || !in(l.filter.Types, r.Type) || !in(l.filter.Hosts, r.Host) || !in(l.filter.Names, r.Name) {
		return false
	}
	for _, v := range l.filter.Expr.Fields {
		var have string
		switch v.Field {
		case Level:
			have = r.Level
		case Type:
			have = r.Type
		case Host:
			have = r.Host
		case Name:
			have = r.Name
		default:
			continue // the engine looks at the others
		}
		if slices.Contains(v.Any, have) == v.Not {
			return false
		}
	}
	return true
}

// Read returns the lines that are counted.
func (l *Live) Read(ctx context.Context, rows []Row) (out []LiveRow, err error) {
	fit := make([]*Row, 0, min(len(rows), liveRows))
	for i := range rows {
		if !l.fits(&rows[i]) {
			continue
		}
		if fit = append(fit, &rows[i]); len(fit) == liveRows {
			if out, err = l.read(ctx, fit, out); err != nil {
				return out, err
			}
			fit = fit[:0]
		}
	}
	if len(fit) == 0 {
		return out, nil
	}
	return l.read(ctx, fit, out)
}

func (l *Live) read(ctx context.Context, rows []*Row, out []LiveRow) ([]LiveRow, error) {
	q, err := logstorage.ParseQuery(l.query) // a query keeps the state of its run
	if err != nil {
		return out, err
	}
	var stats logstorage.QueryStats
	qctx := logstorage.NewQueryContext(ctx, &stats, []logstorage.TenantID{{}}, q, false, nil)
	var mu sync.Mutex
	run := logstorage.NewNetQueryRunner(qctx, func(*logstorage.QueryContext, logstorage.WriteDataBlockFunc) error {
		return errors.New("a count has no inner queries")
	}, func(_ uint, block *logstorage.DataBlock) {
		mu.Lock()
		defer mu.Unlock()
		out = l.take(block, out)
	})
	err = run.Run(ctx, 1, func(_ <-chan struct{}, _ *logstorage.Query, write logstorage.WriteDataBlockFunc) error {
		write(0, blockOf(rows))
		return nil
	})
	if err != nil && strings.Contains(err.Error(), "not enough memory") {
		err = ErrHeavy
	}
	return out, err
}

// blockOf arranges lines as the store does, see Store.Write.
func blockOf(rows []*Row) *logstorage.DataBlock {
	n := len(rows)
	fixed := []string{Type, Host, Name, Level, fieldMessage, fieldTrace, fieldSpan}
	columns, at := make([]logstorage.BlockColumn, 0, len(fixed)+8), map[string]int{}
	set := func(name string, i int, v string) {
		k, ok := at[name]
		if !ok {
			k = len(columns)
			at[name] = k
			columns = append(columns, logstorage.BlockColumn{Name: name, Values: make([]string, n)})
		}
		columns[k].Values[i] = v
	}
	for i, r := range rows {
		for k, v := range [...]string{r.Type, r.Host, r.Name, r.Level, r.Message, r.TraceID, r.SpanID} {
			set(fixed[k], i, v)
		}
		for _, list := range [][]Attr{r.Shared, r.Attrs} {
			for _, a := range list {
				set(a.Name, i, a.Value)
			}
		}
	}
	b := &logstorage.DataBlock{}
	b.SetColumns(columns)
	return b
}

func (l *Live) take(block *logstorage.DataBlock, out []LiveRow) []LiveRow {
	n := block.RowsCount()
	column := func(name string) []string {
		if c := block.GetColumnByName(name); c != nil {
			return c.Values
		}
		return make([]string, n)
	}
	by := make([][]string, len(l.by))
	for k, name := range l.by {
		by[k] = column(name)
	}
	var values, texts []string
	if l.value >= 0 {
		values, texts = column(numberVar(l.value)), column(textVar(l.value))
	}
	for i := range n {
		row := LiveRow{By: make([]string, len(by)), Value: 1}
		for k := range by {
			row.By[k] = strings.Clone(by[k][i])
		}
		if l.value >= 0 {
			v, err := strconv.ParseFloat(values[i], 64)
			if err != nil {
				continue // the engine lets only numbers through
			}
			row.Value, row.Unit = v, unitOf(texts[i])
		}
		out = append(out, row)
	}
	return out
}

var (
	reMillis     = regexp.MustCompile(`(?:(?:^|[_.\-])(?:ms|millis|milliseconds)|[a-z]M(?:s|illis))$`)
	reSeconds    = regexp.MustCompile(`(?:^|[_.\-])(?:s|sec|secs|seconds)$`)
	reBytes      = regexp.MustCompile(`(?:(?:^|[_.\-])bytes|[a-z]Bytes)$`)
	rePercentage = regexp.MustCompile(`(?:^|[_.\-])(?:percent|pct)$`)
)

// Unit tells the unit of the values of a function and how to turn them into it. found is what the
// engine has read.
func (c Call) Unit(found string) (unit string, scale float64) {
	switch {
	case !c.numeric():
		return "none", 1
	case found == Nanos:
		return "seconds", 1e-9
	case found == Bytes, reBytes.MatchString(c.Field):
		return "bytes", 1
	case reMillis.MatchString(c.Field):
		return "seconds", 1e-3
	case reSeconds.MatchString(c.Field):
		return "seconds", 1
	case rePercentage.MatchString(c.Field):
		return "percent", 1
	}
	return "none", 1
}
