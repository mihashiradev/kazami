// Package logmeter turns lines of logs into metrics while they come in. It never reads the store:
// every line is looked at once, so a metric costs nothing later and lives as long as metrics do.
package logmeter

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/prometheus/prometheus/model/labels"

	"github.com/mihashiradev/kazami/internal/store/logs"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/metrics"
)

const (
	// MaxSeries is how many series one metric may have.
	MaxSeries = 1000

	// window is how long values are gathered for a point of a metric that is not a counter.
	window = time.Minute
	// Numbers that are kept for a percentile: of one series, and of all series of a metric.
	keepOne  = 10_000
	keepAll  = 200_000
	keepSome = 100

	idle     = time.Hour
	maxValue = 200 // characters of a label
	sep      = "\x00"
)

// Rule is a metric to make.
type Rule struct {
	ID      string
	Store   manager.Key
	Project string // the label, empty for data without a project
	Name    string
	Count   *logs.Live
	Call    logs.Call
	Labels  []string // names for the values that Count returns
	// Same changes when the rule counts something else and has to start from zero.
	Same string
}

// Counter reports whether a function only grows: lines and sums do.
func Counter(c logs.Call) bool { return c.Fn == logs.Count || c.Fn == logs.Sum }

// Possible reports whether a function can become a metric. Different values cannot be counted without
// remembering all of them.
func Possible(c logs.Call) bool { return c.Fn != logs.Uniq }

// Meta describes a metric.
type Meta struct{ Name, Type, Unit, Help string }

// Found is what has to be written to a store.
type Found struct {
	Series []metrics.Series
	Meta   []Meta
}

type series struct {
	labels []string
	// n is the counter, or how many values there are in this window.
	n, sum, min, max float64
	values           []float64
	last             time.Time
	seen             bool // it has been written at least once
}

type meter struct {
	Rule
	mu      sync.Mutex
	by      map[string]*series
	at      int64 // the number of the window
	kept    int   // values
	unit    string
	pending []metrics.Series
	full    bool
	err     string
}

// Meter makes metrics for all stores.
type Meter struct {
	mu   sync.RWMutex
	orgs map[string]map[manager.Key][]*meter
}

// New makes a meter without rules.
func New() *Meter { return &Meter{orgs: map[string]map[manager.Key][]*meter{}} }

// Set replaces the rules of an organization. Those that count the same go on from where they are.
func (m *Meter) Set(org string, rules []Rule) {
	m.mu.Lock()
	defer m.mu.Unlock()
	old := map[string]*meter{}
	for _, list := range m.orgs[org] {
		for _, x := range list {
			old[x.ID] = x
		}
	}
	next := map[manager.Key][]*meter{}
	for _, r := range rules {
		x := old[r.ID]
		if x == nil || x.Same != r.Same {
			x = &meter{Rule: r, by: map[string]*series{}}
			if Counter(r.Call) && len(r.Labels) == 0 {
				x.by[""] = &series{} // nothing has happened yet, and this is worth knowing too
			}
		}
		next[r.Store] = append(next[r.Store], x)
	}
	if len(next) == 0 {
		delete(m.orgs, org)
		return
	}
	m.orgs[org] = next
}

func (m *Meter) of(store manager.Key) []*meter {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.orgs[store.Org][store]
}

// See counts the lines of a batch that has just been written.
func (m *Meter) See(ctx context.Context, store manager.Key, rows []logs.Row, now time.Time) {
	for _, x := range m.of(store) {
		found, err := x.Count.Read(context.WithoutCancel(ctx), rows) // the lines are stored whether the sender waits or not
		x.add(found, err, now)
	}
}

func (x *meter) add(found []logs.LiveRow, err error, now time.Time) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.err = ""; err != nil {
		x.err = err.Error()
	}
	x.turn(now)
	for _, r := range found {
		for i := range r.By {
			r.By[i] = short(r.By[i])
		}
		key := strings.Join(r.By, sep)
		s := x.by[key]
		if s == nil {
			if len(x.by) >= MaxSeries {
				x.full = true
				continue
			}
			s = &series{labels: r.By}
			x.by[key] = s
		}
		unit, scale := x.Call.Unit(r.Unit)
		x.unit = cmp.Or(x.unit, unit)
		x.put(s, r.Value*scale)
		s.last = now
	}
}

func short(s string) string {
	if utf8.RuneCountInString(s) <= maxValue {
		return s
	}
	return string([]rune(s)[:maxValue-1]) + "…"
}

func (x *meter) put(s *series, v float64) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return
	}
	if Counter(x.Call) {
		if v > 0 || x.Call.Fn == logs.Count { // a counter cannot go down
			s.n += v
		}
		return
	}
	if s.n == 0 {
		s.min, s.max = v, v
	}
	s.n++
	s.sum, s.min, s.max = s.sum+v, min(s.min, v), max(s.max, v)
	if x.Call.Fn[0] != 'p' {
		return
	}
	if len(s.values) < keepOne && (x.kept < keepAll || len(s.values) < keepSome) {
		s.values = append(s.values, v)
		x.kept++
	} else if i := rand.Int64N(int64(s.n)); i < int64(len(s.values)) { //nolint:gosec // a sample needs no secrets
		s.values[i] = v
	}
}

// turn ends a window: its values become points at its end.
func (x *meter) turn(now time.Time) {
	at := now.UnixNano() / int64(window)
	if Counter(x.Call) || at == x.at {
		return
	}
	end := (x.at + 1) * window.Milliseconds()
	for _, s := range x.by {
		if s.n == 0 {
			continue
		}
		x.pending = append(x.pending, metrics.Series{Labels: x.labels(s), Points: []metrics.Point{{T: end, V: x.value(s)}}})
	}
	x.by, x.at, x.kept = map[string]*series{}, at, 0
}

func (x *meter) value(s *series) float64 {
	switch x.Call.Fn {
	case logs.Avg:
		return s.sum / s.n
	case logs.Min:
		return s.min
	case logs.Max:
		return s.max
	}
	n, _ := strconv.Atoi(x.Call.Fn[1:]) // p1…p99, the parser lets nothing else through
	slices.Sort(s.values)
	i := int(float64(n) / 100 * float64(len(s.values))) // as the engine does
	return s.values[min(i, len(s.values)-1)]
}

func (x *meter) labels(s *series) labels.Labels {
	set := map[string]string{"__name__": x.Name}
	for i, name := range x.Labels {
		if s.labels != nil {
			set[name] = s.labels[i]
		}
	}
	if x.Project != "" {
		set[metrics.ProjectLabel] = x.Project
	}
	maps.DeleteFunc(set, func(_, v string) bool { return v == "" })
	return labels.FromMap(set)
}

// Take returns what has been counted. every is how often it is asked.
func (m *Meter) Take(now time.Time, every time.Duration) map[manager.Key]Found {
	m.mu.RLock()
	var all []*meter
	for _, stores := range m.orgs {
		for _, list := range stores {
			all = append(all, list...)
		}
	}
	m.mu.RUnlock()
	out := map[manager.Key]Found{}
	for _, x := range all {
		if list, about := x.take(now, every); len(list) > 0 {
			f := out[x.Store]
			f.Series, f.Meta = append(f.Series, list...), append(f.Meta, about)
			out[x.Store] = f
		}
	}
	return out
}

func (x *meter) take(now time.Time, every time.Duration) ([]metrics.Series, Meta) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.turn(now)
	about := Meta{Name: x.Name, Type: "gauge", Unit: x.unit, Help: fmt.Sprintf("Counted in the lines of logs: %s", x.Call)}
	if about.Unit == "none" {
		about.Unit = ""
	}
	out := x.pending
	x.pending = nil
	if !Counter(x.Call) {
		return out, about
	}
	about.Type = "counter"
	for key, s := range x.by {
		if len(x.Labels) > 0 && now.Sub(s.last) > idle {
			delete(x.by, key)
			continue
		}
		one := metrics.Series{Labels: x.labels(s)}
		if !s.seen { // without a zero nobody would see that the counter has grown
			s.seen = true
			one.Points = append(one.Points, metrics.Point{T: now.Add(-every).UnixMilli()})
		}
		one.Points = append(one.Points, metrics.Point{T: now.UnixMilli(), V: s.n})
		out = append(out, one)
	}
	return out, about
}

// State tells how a rule is doing.
type State struct {
	Series int
	Full   bool // more series than fit, the new ones are not counted
	Error  string
}

// State describes a rule of a store.
func (m *Meter) State(store manager.Key, id string) (out State) {
	for _, x := range m.of(store) {
		if x.ID == id {
			x.mu.Lock()
			defer x.mu.Unlock()
			return State{Series: len(x.by), Full: x.full, Error: x.err}
		}
	}
	return out
}
