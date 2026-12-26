package telemetry

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/logs"
	"github.com/mihashiradev/kazami/internal/store/manager"
)

const (
	logsLimit   = 200
	maxLogs     = 1000
	maxBuckets  = 200
	facetValues = 50
	maxAround   = 50
	maxChosen   = 200 // values of one filter

	// noProject stands for data without a project in filters.
	noProject = "-"
)

// LogChoice chooses lines of logs of any time.
type LogChoice struct {
	Query   string   `json:"query,omitempty" description:"Words, \"phrases\", prefix*, *part, -without, host:a,b, field:>=5, field:=\"exact value\" and /regexp/. Steps that count lines follow after |, only /logs/stats uses them: | p95(duration_ms) by path every 5m"`
	Level   []string `json:"level,omitempty" items.enum:"error,warn,info,debug"`
	Type    []string `json:"type,omitempty" items.enum:"container,system,service,file,cluster"`
	Project []string `json:"project,omitempty" description:"Short names of projects, - for data without a project"`
	Host    []string `json:"host,omitempty"`
	Name    []string `json:"name,omitempty" description:"Names of containers, services and files, journald for the log of a system"`
}

// LogQuery chooses lines of logs.
type LogQuery struct {
	LogChoice
	From time.Time `json:"from"`
	To   time.Time `json:"to" description:"Included"`
}

// LogLine is a line of a log.
type LogLine struct {
	ID      string            `json:"id"`
	Time    time.Time         `json:"time"`
	Level   string            `json:"level" enum:"error,warn,info,debug"`
	Message string            `json:"message"`
	Type    string            `json:"type" enum:"container,system,service,file,cluster"`
	Host    string            `json:"host" description:"Empty if a program does not name it"`
	Name    string            `json:"name"`
	Project *string           `json:"project"`
	TraceID string            `json:"traceId"`
	SpanID  string            `json:"spanId"`
	Attrs   map[string]string `json:"attrs"`
}

// LogPage is a part of the lines that fit, new ones first.
type LogPage struct {
	Lines    []LogLine   `json:"lines"`
	Next     *time.Time  `json:"next" description:"The value of \"to\" for the next page, null if this is the last one"`
	Terms    []logs.Term `json:"terms" description:"What to highlight"`
	Warnings []Warning   `json:"warnings"`
}

// logStore is a store of logs in use.
type logStore struct {
	place
	*manager.LogRef
	patterns []logs.Pattern
}

// logSearch is a query with the stores that it needs.
type logSearch struct {
	filter   logs.Filter
	projects []string // empty means all
	without  []string // projects that are not wanted
	stores   []logStore
	warnings []Warning
}

// of returns the filter for a store.
func (q *logSearch) of(s logStore) logs.Filter {
	f := q.filter
	f.Patterns, f.Project = s.patterns, cmp.Or(s.project, noProject)
	return f
}

func (q *logSearch) release() {
	for _, s := range q.stores {
		s.Release()
	}
}

func (q *logSearch) wants(p place) bool {
	name := cmp.Or(p.project, noProject)
	return (len(q.projects) == 0 || slices.Contains(q.projects, name)) && !slices.Contains(q.without, name)
}

func logError(err error) error {
	var (
		bad  *logs.RegexpError
		step *logs.StepError
	)
	switch {
	case err == nil:
		return nil
	case errors.As(err, &step):
		return apperr.New(http.StatusBadRequest, "bad_query", "err.logStep."+step.Kind, "text", step.Text)
	case errors.Is(err, logs.ErrGroups):
		return apperr.New(http.StatusUnprocessableEntity, "query_too_heavy", "err.logGroups")
	case errors.As(err, &bad):
		return apperr.New(http.StatusBadRequest, "bad_query", "err.logRegexp", "text", bad.Text)
	case errors.Is(err, logs.ErrTerms):
		return apperr.New(http.StatusBadRequest, "bad_query", "err.logTerms")
	case errors.Is(err, logs.ErrTimeout):
		return apperr.New(http.StatusUnprocessableEntity, "query_timeout", "err.logTimeout")
	case errors.Is(err, logs.ErrHeavy):
		return apperr.New(http.StatusUnprocessableEntity, "query_too_heavy", "err.logHeavy")
	case errors.Is(err, logs.ErrBusy), errors.Is(err, manager.ErrBusy):
		e := apperr.New(http.StatusTooManyRequests, "busy", "err.queryBusy")
		e.RetryAfter = 5 * time.Second
		return e
	}
	return err
}

// projectsOf takes conditions on the project out of an expression: a project is a store.
func (q *logSearch) projectsOf(x *logs.Expr) {
	x.Fields = slices.DeleteFunc(x.Fields, func(v logs.Values) bool {
		switch {
		case v.Field != logs.Project:
			return false
		case v.Not:
			q.without = append(q.without, v.Any...)
		case len(q.projects) == 0:
			q.projects = v.Any
		default:
			q.projects = slices.DeleteFunc(slices.Clone(q.projects), func(p string) bool { return !slices.Contains(v.Any, p) })
			if len(q.projects) == 0 {
				q.projects = []string{""} // nothing fits both
			}
		}
		return true
	})
}

// checkChoice checks everything except for the period and the grammar of the query.
func checkChoice(f apperr.Fields, in LogChoice) {
	for name, list := range map[string][]string{"level": in.Level, "type": in.Type, "project": in.Project, "host": in.Host, "name": in.Name} {
		if len(list) > maxChosen {
			f.Add(name, "err.tooMany", "n", maxChosen)
		}
	}
	if len(in.Query) > maxQuery {
		f.Add("query", "err.long", "n", maxQuery)
	}
}

// newSearch reads a query.
func newSearch(in LogQuery) (*logSearch, error) {
	f := apperr.Fields{}
	checkChoice(f, in.LogChoice)
	if in.From.IsZero() || in.From.After(in.To) {
		f.Add("from", "err.value")
	}
	if err := f.Err(); err != nil {
		return nil, err
	}
	x, err := logs.Parse(in.Query)
	if err != nil {
		return nil, logError(err)
	}
	q := &logSearch{projects: in.Project, warnings: []Warning{}}
	q.projectsOf(&x)
	q.filter = logs.Filter{Levels: in.Level, Types: in.Type, Hosts: in.Host, Names: in.Name, Expr: x, From: in.From, To: in.To}
	return q, nil
}

// search checks a query and opens the stores. With all it also opens the stores of projects
// that the filter leaves out.
func (s *Service) search(ctx context.Context, m *core.Membership, in LogQuery, all bool) (*logSearch, error) {
	q, err := newSearch(in)
	if err != nil {
		return nil, err
	}
	places, err := s.places(ctx, m)
	if err != nil {
		return nil, err
	}
	if !all {
		places = slices.DeleteFunc(places, func(p place) bool { return !q.wants(p) })
	}
	if err := s.openLogs(ctx, q, places); err != nil {
		return nil, err
	}
	if len(q.filter.Expr.Conds) > 0 || q.filter.Expr.Stats != nil {
		if err := s.addPatterns(ctx, m.Org.ID, q); err != nil {
			q.release()
			return nil, err
		}
	}
	return q, nil
}

func (s *Service) openLogs(ctx context.Context, q *logSearch, places []place) error {
	refs, errs := make([]*manager.LogRef, len(places)), make([]error, len(places))
	var wg sync.WaitGroup
	for i, p := range places {
		wg.Go(func() { refs[i], errs[i] = s.Stores.ReadLogs(ctx, p.key) })
	}
	wg.Wait()
	var failed error
	full := false
	for i, p := range places {
		switch err := errs[i]; {
		case err == nil:
			q.stores = append(q.stores, logStore{place: p, LogRef: refs[i]})
			full = full || refs[i].Full()
		case errors.Is(err, manager.ErrNoData), errors.Is(err, manager.ErrUnknown):
		case errors.Is(err, manager.ErrBroken):
			q.warnings = append(q.warnings, Warning{ProjectUnavailable, p.name})
		default:
			failed = err
		}
	}
	if full {
		q.warnings = append(q.warnings, Warning{Code: DiskFull})
	}
	if failed != nil {
		q.release()
	}
	return logError(failed)
}

// everywhere runs fn for all stores at once; the engine limits how many queries really run.
func everywhere(ctx context.Context, stores []logStore, fn func(ctx context.Context, i int, s logStore) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var wg sync.WaitGroup
	for i, s := range stores {
		wg.Go(func() {
			if err := fn(ctx, i, s); err != nil {
				cancel(err) // the answers of the others are of no use
			}
		})
	}
	wg.Wait()
	return logError(context.Cause(ctx))
}

func lineOf(project string, l logs.Line) LogLine {
	out := LogLine{
		ID: logs.LineID(l.Batch, l.Number), Time: l.Time, Level: l.Level, Message: l.Message, Type: l.Type, Host: l.Host, Name: l.Name,
		TraceID: l.TraceID, SpanID: l.SpanID, Attrs: make(map[string]string, len(l.Attrs)),
	}
	if project != "" {
		out.Project = &project
	}
	for _, a := range l.Attrs {
		out.Attrs[a.Name] = a.Value
	}
	return out
}

// SearchLogs returns the newest lines that fit.
func (s *Service) SearchLogs(ctx context.Context, m *core.Membership, in LogQuery, limit int) (LogPage, error) {
	if limit <= 0 {
		limit = logsLimit
	}
	limit = min(limit, maxLogs)
	q, err := s.search(ctx, m, in, false)
	if err != nil {
		return LogPage{}, err
	}
	defer q.release()
	out := LogPage{Lines: []LogLine{}, Terms: q.filter.Expr.Marks(), Warnings: q.warnings}
	found, nexts := make([][]logs.Line, len(q.stores)), make([]time.Time, len(q.stores))
	if err := everywhere(ctx, q.stores, func(ctx context.Context, i int, st logStore) (err error) {
		found[i], nexts[i], err = s.logs.Search(ctx, st.Store, q.of(st), limit)
		return err
	}); err != nil {
		return LogPage{}, err
	}
	// If a store has more lines, the older ones of the others belong to the next page too.
	var next time.Time
	for _, at := range nexts {
		if at.After(next) {
			next = at
		}
	}
	for i, list := range found {
		for _, l := range list {
			if next.IsZero() || l.Time.After(next) {
				out.Lines = append(out.Lines, lineOf(q.stores[i].project, l))
			}
		}
	}
	slices.SortStableFunc(out.Lines, func(a, b LogLine) int { return b.Time.Compare(a.Time) })
	if cut := pageEnd(out.Lines, limit); cut < len(out.Lines) {
		next = out.Lines[cut].Time
		out.Lines = out.Lines[:cut]
	}
	if !next.IsZero() {
		out.Next = &next
	}
	return out, nil
}

// pageEnd finds where to cut a list so that lines of one moment stay together.
func pageEnd(lines []LogLine, limit int) int {
	if len(lines) <= limit {
		return len(lines)
	}
	cut := limit
	for cut > 0 && lines[cut-1].Time.Equal(lines[cut].Time) {
		cut--
	}
	if cut > 0 {
		return cut
	}
	for cut = limit; cut < len(lines) && lines[cut].Time.Equal(lines[0].Time); {
		cut++
	}
	return cut
}

// LogHistogram is the number of lines over time.
type LogHistogram struct {
	From   time.Time  `json:"from"`
	StepMs int64      `json:"stepMs"`
	Counts [][4]int64 `json:"counts" description:"For every step: errors, warnings, info, debug"`
}

// LogHistogram counts lines by time and level.
func (s *Service) LogHistogram(ctx context.Context, m *core.Membership, in LogQuery, buckets int) (LogHistogram, error) {
	if buckets <= 0 || buckets > maxBuckets {
		return LogHistogram{}, apperr.Field("buckets", "err.range", "min", 1, "max", maxBuckets)
	}
	q, err := s.search(ctx, m, in, false)
	if err != nil {
		return LogHistogram{}, err
	}
	defer q.release()
	step := max(time.Millisecond, (in.To.Sub(in.From)/time.Duration(buckets) + time.Millisecond - 1).Truncate(time.Millisecond))
	out := LogHistogram{From: in.From, StepMs: step.Milliseconds(), Counts: make([][4]int64, buckets)}
	var mu sync.Mutex
	err = everywhere(ctx, q.stores, func(ctx context.Context, _ int, st logStore) error {
		list, err := s.logs.Histogram(ctx, st.Store, q.of(st), step)
		mu.Lock()
		defer mu.Unlock()
		for _, b := range list {
			// The end is included, so the last moment would open one more bucket.
			at := min(int(b.Start.Sub(in.From)/step), buckets-1)
			if level := slices.Index(logs.Levels, b.Level); at >= 0 && level >= 0 {
				out.Counts[at][level] += b.Count
			}
		}
		return err
	})
	return out, err
}

// FacetValue is a value that a filter can have.
type FacetValue struct {
	Value string `json:"value"`
	Count int64  `json:"count"`
}

// Facet lists the values of a field, the most frequent first.
type Facet struct {
	Values []FacetValue `json:"values"`
	Total  int          `json:"total" description:"How many values there are, the list may be shorter"`
}

// LogFacets counts the lines that every choice of a filter would give. A facet ignores its own
// filter.
type LogFacets struct {
	Lines   int64 `json:"lines" description:"How many lines fit the whole query"`
	Level   Facet `json:"level"`
	Type    Facet `json:"type"`
	Project Facet `json:"project"`
	Host    Facet `json:"host"`
	Name    Facet `json:"name"`
}

// tally adds up the counts of all stores.
type tally struct {
	mu     sync.Mutex
	lines  int64
	counts map[string]map[string]int64 // by facet and value
}

func (t *tally) add(groups []logs.Group, facet string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, g := range groups {
		if v := g.Value(facet); v != "" {
			t.counts[facet][v] += g.Count
		}
	}
}

func (t *tally) facet(name string, chosen []string) Facet {
	counts := t.counts[name]
	out := Facet{Values: []FacetValue{}, Total: len(counts)}
	for _, value := range slices.SortedFunc(maps.Keys(counts), func(a, b string) int {
		return cmp.Or(cmp.Compare(counts[b], counts[a]), strings.Compare(a, b))
	}) {
		if len(out.Values) < facetValues || slices.Contains(chosen, value) {
			out.Values = append(out.Values, FacetValue{value, counts[value]})
		}
	}
	return out
}

// LogFacets counts lines by the values of the filters.
func (s *Service) LogFacets(ctx context.Context, m *core.Membership, in LogQuery) (LogFacets, error) {
	q, err := s.search(ctx, m, in, true)
	if err != nil {
		return LogFacets{}, err
	}
	defer q.release()
	t := &tally{counts: map[string]map[string]int64{logs.Project: {}}}
	for _, name := range logs.Facets {
		t.counts[name] = map[string]int64{}
	}
	if err := everywhere(ctx, q.stores, func(ctx context.Context, _ int, st logStore) error {
		return s.countFacets(ctx, q, st, t)
	}); err != nil {
		return LogFacets{}, err
	}
	return LogFacets{
		Lines: t.lines, Level: t.facet(logs.Level, in.Level), Type: t.facet(logs.Type, in.Type), Project: t.facet(logs.Project, in.Project),
		Host: t.facet(logs.Host, in.Host), Name: t.facet(logs.Name, in.Name),
	}, nil
}

// countFacets counts the lines of a store. One query serves all facets without a filter of
// their own.
func (s *Service) countFacets(ctx context.Context, q *logSearch, st logStore, t *tally) error {
	project, wanted := cmp.Or(st.project, noProject), q.wants(st.place)
	if slices.Contains(q.without, project) {
		return nil
	}
	groups, err := s.logs.Groups(ctx, st.Store, q.of(st), "")
	if err != nil {
		return err
	}
	var total int64
	for _, g := range groups {
		total += g.Count
	}
	t.mu.Lock()
	if total > 0 {
		t.counts[logs.Project][project] = total
	}
	if wanted {
		t.lines += total
	}
	t.mu.Unlock()
	if !wanted {
		return nil
	}
	for _, name := range logs.Facets {
		own := groups
		if q.filter.Chosen(name) {
			if own, err = s.logs.Groups(ctx, st.Store, q.of(st), name); err != nil {
				return err
			}
		}
		t.add(own, name)
	}
	return nil
}

// LogContext finds the neighbours of a line in its source, the old ones first.
func (s *Service) LogContext(ctx context.Context, m *core.Membership, project string, of logs.Source, lineID, at string, n int) ([]LogLine, error) {
	if n <= 0 || n > maxAround {
		n = 12
	}
	f := apperr.Fields{}
	dash := strings.LastIndexByte(lineID, '-')
	number, err := strconv.Atoi(lineID[dash+1:])
	if dash < 1 || err != nil {
		f.Add("id", "err.value")
	}
	when, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		f.Add("time", "err.value")
	}
	if err := f.Err(); err != nil {
		return nil, err
	}
	places, err := s.places(ctx, m)
	if err != nil {
		return nil, err
	}
	places = slices.DeleteFunc(places, func(p place) bool { return p.project != project })
	if len(places) == 0 {
		return nil, apperr.NotFound()
	}
	q := &logSearch{}
	if err := s.openLogs(ctx, q, places); err != nil {
		return nil, err
	}
	defer q.release()
	out := []LogLine{}
	for _, st := range q.stores {
		list, err := s.logs.Around(ctx, st.Store, of, when, lineID[:dash], number, n)
		if err != nil {
			return nil, logError(err)
		}
		for _, l := range list {
			out = append(out, lineOf(st.project, l))
		}
	}
	return out, nil
}

// WatchLogs gives new lines of a source as they come, wherever the caller may read them.
func (s *Service) WatchLogs(ctx context.Context, m *core.Membership, tail *logs.Tail, of logs.Source) (w *logs.Watch, stop func(), err error) {
	places, err := s.places(ctx, m)
	if err != nil {
		return nil, nil, err
	}
	stores := map[string]string{} // projects by store
	for _, p := range places {
		stores[p.key.String()] = p.project
	}
	w, stop = tail.Watch(stores, of)
	return w, stop, nil
}

// Watched describes a line that has just come.
func Watched(l logs.Fresh) LogLine { return lineOf(l.Project, l.Line) }
