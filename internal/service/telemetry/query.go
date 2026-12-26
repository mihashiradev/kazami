package telemetry

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/common/model"
	"github.com/prometheus/prometheus/model/labels"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/metrics"
)

const (
	maxQuery  = 10_000 // characters
	maxPoints = 11_000 // per series
	// maxAnswer limits the points of all series together: every one takes about a hundred bytes of an
	// answer, and no chart can show so many.
	maxAnswer = 2_000_000
	maxSeries = 1000 // in lists
	maxMatch  = 20
	lookback  = 5 * time.Minute
)

// Warnings about an answer.
const (
	WindowSmall        = "windowSmall"
	NoMatch            = "noMatch"
	ProjectUnavailable = "projectUnavailable"
	// DiskFull means that new lines of logs are not stored.
	DiskFull = "diskFull"
	// Downsampled means that the beginning of a chart is made of downsampled points.
	Downsampled = "downsampled"
)

// Warning tells what may be wrong with an answer that is not an error.
type Warning struct {
	Code   string `json:"code" enum:"windowSmall,noMatch,projectUnavailable,diskFull,downsampled"`
	Detail string `json:"detail" description:"A selector without data or the name of a project whose data cannot be read"`
}

// Extra is what the hub adds to an answer of Prometheus.
type Extra struct {
	Unit     string    `json:"unit" enum:"none,percent,bytes,bytes_counter,bytes_rate,seconds,celsius,counter,per_sec"`
	Warnings []Warning `json:"warnings"`
}

// Answer is the result of a query in the format of Prometheus.
type Answer struct {
	Status   string   `json:"status" enum:"success"`
	Data     Data     `json:"data"`
	Warnings []string `json:"warnings,omitempty" description:"Remarks of the engine in English"`
	Kazami   Extra    `json:"kazami"`
}

// Data is a list of series.
type Data struct {
	ResultType string `json:"resultType" enum:"matrix,vector,scalar"`
	Result     []Row  `json:"result"`
}

// Row is a series: "values" for a range, "value" for a moment.
type Row struct {
	Metric map[string]string `json:"metric"`
	Values [][]any           `json:"values,omitempty" description:"Pairs of Unix time in seconds and a value as text"`
	Value  []any             `json:"value,omitempty" description:"The same for one moment"`
}

func (a Answer) points() (n int) {
	for _, r := range a.Data.Result {
		n += len(r.Values) + 1
	}
	return n
}

func pair(p metrics.Point) []any {
	return []any{float64(p.T) / 1000, strconv.FormatFloat(p.V, 'f', -1, 64)}
}

func parse(e *metrics.Engine, query string) (*metrics.Expr, error) {
	if strings.TrimSpace(query) == "" {
		return nil, apperr.Field("query", "err.required")
	}
	if len(query) > maxQuery {
		return nil, apperr.Field("query", "err.long", "n", maxQuery)
	}
	x, err := e.Parse(query)
	return x, queryError(query, err)
}

// ParseTime reads the time of a request, Unix seconds or RFC 3339.
func ParseTime(field, text string, fallback time.Time) (time.Time, error) {
	return parseTime(field, text, fallback)
}

// Period is the time between the ends of a request.
func Period(start, end string, now time.Time) (time.Duration, error) {
	from, err := parseTime("start", start, now)
	if err != nil {
		return 0, err
	}
	to, err := parseTime("end", end, now)
	return max(0, to.Sub(from)), err
}

// parseTime reads Unix seconds or RFC 3339.
func parseTime(field, text string, fallback time.Time) (time.Time, error) {
	if text == "" {
		return fallback, nil
	}
	if sec, err := strconv.ParseFloat(text, 64); err == nil && math.Abs(sec) < 1e11 {
		return time.UnixMilli(int64(math.Round(sec * 1000))), nil
	}
	at, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		return time.Time{}, apperr.Field(field, "err.value")
	}
	return at, nil
}

// Instant evaluates a query at a moment, now if at is empty.
func (s *Service) Instant(ctx context.Context, m *core.Membership, query, at string) (Answer, error) {
	x, err := parse(s.engine, query)
	if err != nil {
		return Answer{}, err
	}
	when, err := parseTime("time", at, s.Now())
	if err != nil {
		return Answer{}, err
	}
	return s.run(ctx, m, x, when, when, 0)
}

// Range evaluates a query at every step between two moments.
func (s *Service) Range(ctx context.Context, m *core.Membership, query, start, end, step string) (Answer, error) {
	x, err := parse(s.engine, query)
	if err != nil {
		return Answer{}, err
	}
	f := apperr.Fields{}
	to, err := parseTime("end", end, s.Now())
	if err != nil {
		f.Add("end", "err.value")
	}
	from, err := parseTime("start", start, to.Add(-time.Hour))
	if err != nil || from.After(to) {
		f.Add("start", "err.value")
	}
	every := ParseStep(step)
	if every < time.Second {
		f.Add("step", "err.value")
	} else if to.Sub(from)/every > maxPoints {
		f.Add("step", "err.stepSmall", "n", maxPoints)
	}
	if err := f.Err(); err != nil {
		return Answer{}, err
	}
	return s.run(ctx, m, x, from, to, every)
}

// ParseStep reads seconds or a duration like 30s, 0 if the text is wrong.
func ParseStep(text string) time.Duration {
	if sec, err := strconv.ParseFloat(text, 64); err == nil {
		if sec > 0 && sec < 1e9 {
			return time.Duration(sec * float64(time.Second)).Round(time.Millisecond)
		}
		return 0
	}
	d, err := metrics.ParseDuration(text)
	if err != nil {
		return 0
	}
	return d
}

func (s *Service) run(ctx context.Context, m *core.Membership, x *metrics.Expr, from, to time.Time, step time.Duration) (Answer, error) {
	places, err := s.places(ctx, m)
	if err != nil {
		return Answer{}, err
	}
	places = needed(places, x.Needs)
	// Those who see the same projects share answers.
	key := fmt.Sprintf("%s|%d|%d|%d|%s", m.Org.ID, from.UnixMilli(), to.UnixMilli(), step, x.Text)
	for _, p := range places {
		key += "|" + p.key.Store
	}
	a, err := s.flight.do(ctx, key, func(ctx context.Context) (Answer, error) { return s.evaluate(ctx, places, x, from, to, step) })
	return a, queryError(x.Text, err)
}

func (s *Service) evaluate(ctx context.Context, places []place, x *metrics.Expr, from, to time.Time, step time.Duration) (Answer, error) {
	stores, err := s.open(ctx, places)
	if err != nil {
		return Answer{}, err
	}
	defer stores.release()

	var res metrics.Result
	if step == 0 {
		res, err = s.engine.Instant(ctx, stores.sources, x, to)
	} else {
		res, err = s.engine.Range(ctx, stores.sources, x, from, to, step)
	}
	if err != nil {
		return Answer{}, err
	}
	total := 0
	for _, r := range res.Rows {
		total += len(r.Points)
	}
	if total > maxAnswer {
		return Answer{}, metrics.ErrTooManySamples
	}
	out := Answer{Status: "success", Warnings: res.Notes, Data: Data{ResultType: "matrix", Result: make([]Row, len(res.Rows))}}
	if step == 0 {
		out.Data.ResultType = x.Type()
	}
	for i, r := range res.Rows {
		row := Row{Metric: r.Labels.Map()}
		if out.Data.ResultType != "matrix" {
			row.Value = pair(r.Points[0])
		} else {
			row.Values = make([][]any, len(r.Points))
			for k, p := range r.Points {
				row.Values[k] = pair(p)
			}
		}
		out.Data.Result[i] = row
	}
	out.Kazami = Extra{Unit: x.Unit(), Warnings: []Warning{}}
	for _, name := range stores.broken {
		out.Kazami.Warnings = append(out.Kazami.Warnings, Warning{ProjectUnavailable, name})
	}
	if res.Downsampled {
		out.Kazami.Warnings = append(out.Kazami.Warnings, Warning{Code: Downsampled})
	}
	if step > 0 && x.SmallWindow(step) {
		out.Kazami.Warnings = append(out.Kazami.Warnings, Warning{Code: WindowSmall})
	}
	if len(res.Rows) == 0 {
		for _, sel := range x.Selectors() {
			found, _, err := s.engine.Series(ctx, stores.sources, [][]*labels.Matcher{sel.Matchers}, from.Add(-lookback), to, 1)
			if err != nil {
				return Answer{}, err
			}
			if len(found) == 0 {
				out.Kazami.Warnings = append(out.Kazami.Warnings, Warning{NoMatch, sel.Text})
			}
		}
	}
	return out, nil
}

// Parsed is what the hub knows about a query without running it.
type Parsed struct {
	Type string `json:"type" enum:"matrix,vector,scalar,string"`
	Unit string `json:"unit"`
	Text string `json:"text" description:"The query in the standard format"`
}

// Check parses a query.
func (s *Service) Check(query string) (Parsed, error) {
	x, err := parse(s.engine, query)
	if err != nil {
		return Parsed{}, err
	}
	return Parsed{Type: x.Type(), Unit: x.Unit(), Text: x.Pretty()}, nil
}

// MetricsOf lists the names of the metrics that a query reads, nothing if it has a mistake.
func (s *Service) MetricsOf(query string) (out []string) {
	x, err := parse(s.engine, query)
	if err != nil {
		return nil
	}
	for _, sel := range x.Selectors() {
		for _, m := range sel.Matchers {
			if m.Name == model.MetricNameLabel && m.Type == labels.MatchEqual {
				out = append(out, m.Value)
			}
		}
	}
	return out
}

// List selects series for lists of names and labels.
type List struct {
	Match      []string
	Start, End string
	Limit      int
}

// lists opens the stores that match the selectors and calls fn.
func (s *Service) lists(ctx context.Context, m *core.Membership, in List, fn func(src []metrics.Source, sel [][]*labels.Matcher, from, to time.Time) error) error {
	to, err := parseTime("end", in.End, s.Now())
	if err != nil {
		return err
	}
	from, err := parseTime("start", in.Start, to.Add(-time.Hour))
	if err != nil {
		return err
	}
	if len(in.Match) > maxMatch {
		return apperr.Field("match[]", "err.tooMany", "n", maxMatch)
	}
	var sel [][]*labels.Matcher
	for _, text := range in.Match {
		one, err := s.engine.ParseSelector(text)
		if err != nil {
			return queryError(text, err)
		}
		sel = append(sel, one)
	}
	places, err := s.places(ctx, m)
	if err != nil {
		return err
	}
	stores, err := s.open(ctx, needed(places, func(project string) bool {
		return len(sel) == 0 || slices.ContainsFunc(sel, func(ms []*labels.Matcher) bool { return metrics.Matches(ms, project) })
	}))
	if err != nil {
		return queryError("", err)
	}
	defer stores.release()
	return queryError("", fn(stores.sources, sel, from, to))
}

// Series lists the labels of series.
func (s *Service) Series(ctx context.Context, m *core.Membership, in List) (out []map[string]string, cut bool, err error) {
	if len(in.Match) == 0 {
		return nil, false, apperr.Field("match[]", "err.required")
	}
	out = []map[string]string{}
	err = s.lists(ctx, m, in, func(src []metrics.Source, sel [][]*labels.Matcher, from, to time.Time) error {
		found, more, err := s.engine.Series(ctx, src, sel, from, to, limitOf(in.Limit, maxSeries))
		cut = more
		for _, l := range found {
			out = append(out, l.Map())
		}
		return err
	})
	return out, cut, err
}

func limitOf(asked, top int) int {
	if asked <= 0 || asked > top {
		return top
	}
	return asked
}

// Labels lists the names of labels.
func (s *Service) Labels(ctx context.Context, m *core.Membership, in List) (out []string, err error) {
	err = s.lists(ctx, m, in, func(src []metrics.Source, sel [][]*labels.Matcher, from, to time.Time) error {
		out, err = s.engine.Labels(ctx, src, sel, from, to)
		return err
	})
	return notNil(out), err
}

// LabelValues lists the values of a label.
func (s *Service) LabelValues(ctx context.Context, m *core.Membership, name string, in List) (out []string, cut bool, err error) {
	err = s.lists(ctx, m, in, func(src []metrics.Source, sel [][]*labels.Matcher, from, to time.Time) error {
		out, err = s.engine.LabelValues(ctx, src, name, sel, from, to)
		return err
	})
	if n := limitOf(in.Limit, 10*maxSeries); len(out) > n {
		out, cut = out[:n], true
	}
	return notNil(out), cut, err
}

func notNil(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

// Rows evaluates a query over a period with the rights of the caller, for programs of the hub. With a
// project only its data is read.
func (s *Service) Rows(ctx context.Context, m *core.Membership, project, query string, from, to time.Time, step time.Duration) (rows []metrics.Row, unit string, err error) {
	x, err := parse(s.engine, query)
	if err != nil {
		return nil, "", err
	}
	places, err := s.places(ctx, m)
	if err != nil {
		return nil, "", err
	}
	stores, err := s.open(ctx, needed(places, func(p string) bool { return x.Needs(p) && (project == "" || p == project) }))
	if err != nil {
		return nil, "", queryError(query, err)
	}
	defer stores.release()
	res, err := s.engine.Range(ctx, stores.sources, x, from, to, step)
	return res.Rows, x.Unit(), queryError(query, err)
}

// Value is a series at one moment.
type Value struct {
	Labels map[string]string
	V      float64
}

// Latest evaluates a query of the hub itself for now. Without the right to read metrics the
// answer is empty: the caller shows what it can.
func (s *Service) Latest(ctx context.Context, m *core.Membership, query string) ([]Value, error) {
	return s.At(ctx, m, query, s.Now().Truncate(keepAnswer)) // pages that ask at about the same time share the answer
}

// At is Latest for another moment.
func (s *Service) At(ctx context.Context, m *core.Membership, query string, at time.Time) ([]Value, error) {
	x, err := parse(s.engine, query)
	if err != nil {
		return nil, err
	}
	a, err := s.run(ctx, m, x, at, at, 0)
	var known *apperr.Error
	if errors.As(err, &known) && known.Status == http.StatusForbidden {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]Value, 0, len(a.Data.Result))
	for _, r := range a.Data.Result {
		text, _ := r.Value[1].(string)
		v, err := strconv.ParseFloat(text, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		out = append(out, Value{r.Metric, v})
	}
	return out, nil
}
