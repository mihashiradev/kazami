package metrics

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/prometheus/prometheus/model/labels"
	"github.com/stretchr/testify/require"
)

const day = 24 * time.Hour

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newClock() *clock { return &clock{time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)} }

func options(c *clock) Options {
	return Options{Log: slog.New(slog.DiscardHandler), Now: c.now, Keep: Keep{For: 30 * day}, MaxSeries: 1000, Org: NewCounter(5000)}
}

func open(t *testing.T, dir string, o Options) *Store {
	t.Helper()
	s, err := Open(dir, o)
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func one(ts time.Time, v float64, kv ...string) Series {
	return Series{Labels: labels.FromStrings(kv...), Points: []Point{{ts.UnixMilli(), v}}}
}

func write(t *testing.T, s *Store, series ...Series) {
	t.Helper()
	bad, err := s.Append(t.Context(), series)
	require.NoError(t, err)
	require.Empty(t, bad)
}

func engine() *Engine { return NewEngine(slog.New(slog.DiscardHandler), 4, 0) }

func query(t *testing.T, e *Engine, src []Source, text string, at time.Time) map[string]float64 {
	t.Helper()
	x, err := e.Parse(text)
	require.NoError(t, err)
	res, err := e.Instant(t.Context(), src, x, at)
	require.NoError(t, err)
	out := map[string]float64{}
	for _, r := range res.Rows {
		out[r.Labels.String()] = r.Points[0].V
	}
	return out
}

func TestPointsSurviveReopening(t *testing.T) {
	c, dir := newClock(), t.TempDir()
	s := open(t, dir, options(c))
	write(t, s, one(c.t, 42, "__name__", "up", "project", "prod"))
	require.Equal(t, 1, s.Series())
	require.NoError(t, s.Close())

	o := options(c)
	o.MaxSeries = 0 // a limit does not concern what is already written
	s = open(t, dir, o)
	require.Equal(t, 1, s.Series())
	require.EqualValues(t, 1, o.Org.n.Load())
	require.Equal(t, map[string]float64{`{__name__="up", project="prod"}`: 42}, query(t, engine(), []Source{{"prod", s}}, "up", c.t))
	require.NoError(t, s.Close())
	require.Zero(t, o.Org.n.Load(), "a closed store does not count")
}

func TestLatePointsAreAccepted(t *testing.T) {
	c := newClock()
	s := open(t, t.TempDir(), options(c))
	write(t, s, one(c.t, 3, "__name__", "m"))
	write(t, s, one(c.t.Add(-23*time.Hour), 1, "__name__", "m")) // an agent sends its buffer
	write(t, s, one(c.t.Add(-23*time.Hour), 1, "__name__", "m")) // and once more

	bad, err := s.Append(t.Context(), []Series{one(c.t.Add(-25*time.Hour), 1, "__name__", "m")})
	require.NoError(t, err)
	require.Equal(t, map[Reason]int{TooOld: 1}, bad)
	bad, err = s.Append(t.Context(), []Series{one(c.t, 4, "__name__", "m")})
	require.NoError(t, err)
	require.Equal(t, map[Reason]int{Duplicate: 1}, bad)

	require.Equal(t, map[string]float64{"{}": 2}, query(t, engine(), []Source{{"", s}}, "count_over_time(m[30h])", c.t))
}

func TestSeriesLimits(t *testing.T) {
	c := newClock()
	o := options(c)
	o.MaxSeries, o.Org = 3, NewCounter(5)
	a, b := open(t, t.TempDir(), o), open(t, t.TempDir(), o)
	fill := func(s *Store, n int) map[Reason]int {
		var list []Series
		for i := range n {
			list = append(list, Series{Labels: labels.FromStrings("__name__", "m", "i", fmt.Sprint(i)), Points: []Point{{c.t.UnixMilli(), 1}, {c.t.UnixMilli() + 1, 1}}})
		}
		bad, err := s.Append(t.Context(), list)
		require.NoError(t, err)
		return bad
	}
	require.Equal(t, map[Reason]int{SeriesLimit: 4}, fill(a, 5), "two series with two points each")
	require.Equal(t, map[Reason]int{OrgLimit: 2}, fill(b, 3))
	c.t = c.t.Add(time.Minute)
	require.Empty(t, fill(a, 3), "known series are written even at the limit")
}

func TestLargeRequestIsWrittenWhole(t *testing.T) {
	c := newClock()
	s := open(t, t.TempDir(), options(c))
	big := Series{Labels: labels.FromStrings("__name__", "m")}
	for i := range 2*commitEvery + 7 {
		big.Points = append(big.Points, Point{c.t.UnixMilli() + int64(i), float64(i)})
	}
	write(t, s, big)
	at := time.UnixMilli(big.Points[len(big.Points)-1].T)
	require.Equal(t, map[string]float64{"{}": 2*commitEvery + 7}, query(t, engine(), []Source{{"", s}}, "count_over_time(m[1h])", at))
}

// fillDays writes a point every ten minutes.
func fillDays(t *testing.T, s *Store, from, to time.Time) {
	t.Helper()
	all := Series{Labels: labels.FromStrings("__name__", "m")}
	for at := from; !at.After(to); at = at.Add(10 * time.Minute) {
		all.Points = append(all.Points, Point{at.UnixMilli(), 1})
	}
	write(t, s, all)
}

func oldest(t *testing.T, s *Store, c *clock) time.Duration {
	t.Helper()
	got := query(t, engine(), []Source{{"", s}}, "min_over_time(timestamp(m)[200d:10m])", c.t)
	if len(got) == 0 {
		return 0
	}
	return c.t.Sub(time.Unix(int64(got["{}"]), 0))
}

func TestRetention(t *testing.T) {
	c := newClock()
	start := c.t
	o := options(c)
	o.Keep.For = 7 * day
	s := open(t, t.TempDir(), o)
	c.t = start.Add(12 * day)
	fillDays(t, s, start, c.t)

	require.NoError(t, s.Maintain(t.Context()))
	age := oldest(t, s, c)
	require.GreaterOrEqual(t, age, 7*day)
	require.LessOrEqual(t, age, 7*day+maxBlock, "a block lives until its last point is old")

	s.SetKeep(Keep{For: 3 * day})
	require.NoError(t, s.Maintain(t.Context()))
	require.LessOrEqual(t, oldest(t, s, c), 3*day+maxBlock)

	// A project that has gone silent has nothing to keep at some point.
	c.t = c.t.Add(3*day - time.Hour)
	require.False(t, s.Expired())
	c.t = c.t.Add(2 * time.Hour)
	require.True(t, s.Expired())
}

func TestProjectsAreIsolated(t *testing.T) {
	c := newClock()
	prod, dev := open(t, t.TempDir(), options(c)), open(t, t.TempDir(), options(c))
	write(t, prod, one(c.t, 1, "__name__", "secret", "project", "prod"))
	write(t, dev, one(c.t, 2, "__name__", "secret", "project", "dev"))
	e, mine := engine(), []Source{{"dev", dev}}

	for _, text := range []string{
		"secret", `secret{project="prod"}`, `secret{project=~".*"}`, `{__name__=~".+"}`, `secret or secret{project!="dev"}`,
		`sum(secret) by (project)`, `label_replace(secret, "project", "prod", "", "")`, `secret offset 0s`, `max_over_time(secret[1h])`,
	} {
		for l, v := range query(t, e, mine, text, c.t) {
			require.Equal(t, 2.0, v, "%s returned %s", text, l)
		}
	}
	names, err := e.LabelValues(t.Context(), mine, "project", nil, c.t.Add(-time.Hour), c.t)
	require.NoError(t, err)
	require.Equal(t, []string{"dev"}, names)

	both := []Source{{"prod", prod}, {"dev", dev}}
	require.Len(t, query(t, e, both, "secret", c.t), 2)
	require.Len(t, query(t, e, both, `secret{project="prod"}`, c.t), 1)
}

// Aggregates over several projects must be the same as over one store with everything.
func TestSeveralProjectsAnswerAsOne(t *testing.T) {
	c := newClock()
	e, all := engine(), open(t, t.TempDir(), options(c))
	rnd := rand.New(rand.NewPCG(1, 2))
	var parts []Source
	for _, p := range []string{"a", "b", "c"} {
		s := open(t, t.TempDir(), options(c))
		parts = append(parts, Source{p, s})
		for i := range 7 {
			l := []string{"__name__", "m_total", "host", fmt.Sprintf("%s-%d", p, i), "project", p}
			total := 0.0
			var list []Series
			for k := range 40 {
				total += rnd.Float64() * 10
				list = append(list, one(c.t.Add(time.Duration(k-39)*30*time.Second), total, l...))
			}
			write(t, s, list...)
			write(t, all, list...)
		}
	}
	for _, text := range []string{
		"avg(rate(m_total[5m]))", "quantile(0.9, m_total)", "topk(4, m_total)", "bottomk(3, increase(m_total[10m]))", "stddev(m_total)",
		"sum by (project) (rate(m_total[5m]))", "count(m_total > 50)", "m_total / on(project) group_left max by (project) (m_total)",
		"histogram_quantile(0.5, m_total)", "sort_desc(m_total)", "absent(m_total{project=\"z\"})",
	} {
		x, err := e.Parse(text)
		require.NoError(t, err, text)
		one, err := e.Range(t.Context(), []Source{{"", all}}, x, c.t.Add(-10*time.Minute), c.t, time.Minute)
		require.NoError(t, err, text)
		many, err := e.Range(t.Context(), parts, x, c.t.Add(-10*time.Minute), c.t, time.Minute)
		require.NoError(t, err, text)
		require.Equal(t, len(one.Rows), len(many.Rows), text)
		for i := range one.Rows {
			require.Equal(t, one.Rows[i].Labels.String(), many.Rows[i].Labels.String(), text)
			for k, p := range one.Rows[i].Points {
				require.InDelta(t, p.V, many.Rows[i].Points[k].V, 1e-9*math.Max(1, math.Abs(p.V)), text)
			}
		}
	}
}

func TestQueryChecks(t *testing.T) {
	e := engine()
	_, err := e.Parse("sum(up")
	var bad *ParseError
	require.ErrorAs(t, err, &bad)
	require.Equal(t, 6, bad.Pos)
	_, err = e.ParseSelector("rate(up[5m])")
	require.ErrorAs(t, err, &bad)

	for text, want := range map[string][2]bool{ // needs prod, needs dev
		`up`:                  {true, true},
		`up{project="prod"}`:  {true, false},
		`up{project!="prod"}`: {false, true},
		`up{project=~"d.*"}`:  {false, true},
		`up{project="prod"} / sum(up{project="dev"})`:    {true, true},
		`sum(rate(x_total{project="dev",code="1"}[5m]))`: {false, true},
		`1 + 1`: {false, false},
	} {
		x, err := e.Parse(text)
		require.NoError(t, err)
		require.Equal(t, want, [2]bool{x.Needs("prod"), x.Needs("dev")}, text)
	}

	x, err := e.Parse("rate(x_total[1m]) + rate(y_total[1h])")
	require.NoError(t, err)
	require.True(t, x.SmallWindow(5*time.Minute))
	require.False(t, x.SmallWindow(time.Minute))
}

func TestQueryLimits(t *testing.T) {
	c := newClock()
	s := open(t, t.TempDir(), options(c))
	var list []Series
	for i := range 200 {
		list = append(list, one(c.t, 1, "__name__", "m", "i", fmt.Sprint(i)))
	}
	write(t, s, list...)
	src := []Source{{"", s}}
	small := NewEngine(slog.New(slog.DiscardHandler), 1, 100*2*sampleBytes)
	x, err := small.Parse("m")
	require.NoError(t, err)
	_, err = small.Instant(t.Context(), src, x, c.t)
	require.ErrorIs(t, err, ErrTooManySamples)

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	small.slots <- struct{}{}
	_, err = small.Instant(ctx, src, x, c.t)
	require.ErrorIs(t, err, ErrTooManyQueries)
}

func TestLists(t *testing.T) {
	c := newClock()
	a, b := open(t, t.TempDir(), options(c)), open(t, t.TempDir(), options(c))
	write(t, a, one(c.t, 1, "__name__", "up", "job", "api", "project", "a"), one(c.t, 1, "__name__", "up", "job", "db", "project", "a"),
		one(c.t, 1, "__name__", "load", "cpu", "0", "project", "a"))
	write(t, b, one(c.t, 1, "__name__", "up", "job", "api", "project", "b"))
	e, src := engine(), []Source{{"a", a}, {"b", b}}
	from := c.t.Add(-time.Hour)

	up, err := e.ParseSelector("up")
	require.NoError(t, err)
	upB, err := e.ParseSelector(`up{project="b"}`)
	require.NoError(t, err)

	got, err := e.Labels(t.Context(), src, [][]*labels.Matcher{up}, from, c.t)
	require.NoError(t, err)
	require.Equal(t, []string{"__name__", "job", "project"}, got)
	got, err = e.LabelValues(t.Context(), src, "job", [][]*labels.Matcher{upB}, from, c.t)
	require.NoError(t, err)
	require.Equal(t, []string{"api"}, got)
	got, err = e.LabelValues(t.Context(), src, "__name__", nil, from, c.t)
	require.NoError(t, err)
	require.Equal(t, []string{"load", "up"}, got)

	series, cut, err := e.Series(t.Context(), src, [][]*labels.Matcher{up, upB}, from, c.t, 10)
	require.NoError(t, err)
	require.False(t, cut)
	require.Len(t, series, 3)
	_, cut, err = e.Series(t.Context(), src, [][]*labels.Matcher{up}, from, c.t, 2)
	require.NoError(t, err)
	require.True(t, cut)

	n, err := a.CountByName(t.Context())
	require.NoError(t, err)
	require.Equal(t, map[string]int{"up": 2, "load": 1}, n)
	require.True(t, slices.IsSorted(got))
}

func TestSync(t *testing.T) {
	s := open(t, t.TempDir(), options(&clock{time.Now()}))
	require.NoError(t, s.Sync(), "nothing to do")
	now := s.now()
	for _, at := range []time.Time{now, now.Add(-3 * time.Hour)} { // the second one goes to the log of late points
		_, err := s.Append(t.Context(), []Series{{Labels: labels.FromStrings("__name__", "a"), Points: []Point{{T: at.UnixMilli(), V: 1}}}})
		require.NoError(t, err)
		require.True(t, s.Unsynced())
		require.NoError(t, s.Sync())
		require.False(t, s.Unsynced())
	}
}

func TestEndedSeriesAreGoneAtOnce(t *testing.T) {
	c := newClock()
	s := open(t, t.TempDir(), options(c))
	write(t, s, one(c.t, 1, "__name__", "up", "host", "a"), one(c.t, 2, "__name__", "load", "host", "a"), one(c.t, 3, "__name__", "up", "host", "b"))
	require.NoError(t, s.End(t.Context(), "host", "a"))
	src := []Source{{Project: "p", Store: s}}
	e := engine()
	at := c.t.Add(time.Second)
	require.Equal(t, map[string]float64{`{__name__="up", host="b"}`: 3}, query(t, e, src, `{host=~".+"}`, at))
	require.Len(t, query(t, e, src, `last_over_time({host="a"}[1m])`, at), 2)
	write(t, s, one(at, 4, "__name__", "up", "host", "a"))
	require.Equal(t, map[string]float64{`{__name__="up", host="a"}`: 4}, query(t, e, src, `up{host="a"}`, at), "it may come back")
}
