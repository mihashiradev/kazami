package metrics

import (
	"cmp"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/prometheus/model/labels"
	value64 "github.com/prometheus/prometheus/model/value"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const scrape = 30 * time.Second

// fillReal writes days of a gauge with rare spikes, a counter with resets, a counter in a container
// that lives for a day only, and a histogram bucket.
func fillReal(t *testing.T, s *Store, from, to time.Time) {
	t.Helper()
	r := rand.New(rand.NewPCG(1, 2))
	gauge := Series{Labels: labels.FromStrings("__name__", "cpu", "host", "a")}
	counter := Series{Labels: labels.FromStrings("__name__", "requests_total", "host", "a")}
	short := Series{Labels: labels.FromStrings("__name__", "requests_total", "host", "b")}
	bucket := Series{Labels: labels.FromStrings("__name__", "took_seconds_bucket", "le", "+Inf")}
	var n, m float64
	i := 0
	for at := from; !at.After(to); at = at.Add(scrape) {
		v := 20 + 10*math.Sin(float64(i)/300) + r.Float64()
		if i%700 == 13 {
			v = 95
		}
		if n += 10 + r.Float64()*10; i%5000 == 4999 {
			n = 0
		}
		m += 3
		ts := at.UnixMilli()
		gauge.Points = append(gauge.Points, Point{ts, v})
		counter.Points = append(counter.Points, Point{ts, n})
		bucket.Points = append(bucket.Points, Point{ts, m})
		if at.Before(from.Add(day)) {
			short.Points = append(short.Points, Point{ts, m})
		} else if at.Before(from.Add(day + scrape)) {
			short.Points = append(short.Points, Point{ts, math.Float64frombits(value64.StaleNaN)})
		}
		i++
	}
	// The series come together, as from an agent: otherwise the second one would be too late.
	const part = 1000
	for from := 0; from < i; from += part {
		var list []Series
		for _, one := range []Series{gauge, counter, short, bucket} {
			if from < len(one.Points) {
				list = append(list, Series{Labels: one.Labels, Points: one.Points[from:min(from+part, len(one.Points))]})
			}
		}
		write(t, s, list...)
	}
}

// pair makes two stores with the same points; the second one downsamples them.
func pairOf(t *testing.T, step time.Duration) (raw, thin *Store, start time.Time, c *clock) {
	t.Helper()
	c = newClock()
	start = c.t.Add(-7 * time.Hour) // not at the beginning of a day
	c.t = start.Add(16 * day)
	o := options(c)
	o.Keep.For = 90 * day
	raw = open(t, t.TempDir(), o)
	o.Keep.Downsample = Downsample{After: 3 * day, Step: step}
	thin = open(t, t.TempDir(), o)
	var wg sync.WaitGroup
	for _, s := range []*Store{raw, thin} {
		wg.Go(func() {
			fillReal(t, s, start, c.t)
			assert.NoError(t, s.Maintain(t.Context()))
			assert.NoError(t, s.Maintain(t.Context())) // the first one makes blocks of points in memory
		})
	}
	wg.Wait()
	return raw, thin, start, c
}

func ranged(t *testing.T, s *Store, text string, from, to time.Time, step time.Duration) Result {
	t.Helper()
	e := engine()
	x, err := e.Parse(text)
	require.NoError(t, err)
	res, err := e.Range(t.Context(), []Source{{"", s}}, x, from, to, step)
	require.NoError(t, err)
	return res
}

// Blocks of two weeks take a while to make, so these tests share them.
func TestDownsampling(t *testing.T) {
	t.Parallel()
	raw, thin, start, c := pairOf(t, 5*time.Minute)
	t.Run("answers", func(t *testing.T) { testOldAnswers(t, raw, thin, start, c) })
	t.Run("finished series", func(t *testing.T) { testFinishedSeries(t, thin, start, c) })
	t.Run("two stores", func(t *testing.T) { testTwoStores(t, raw, thin, start, c) })
}

func testOldAnswers(t *testing.T, raw, thin *Store, start time.Time, c *clock) {

	// The original points are gone, except for the last days.
	border := time.UnixMilli(thin.rawFrom())
	require.True(t, border.After(start.Add(8*day)), border)
	require.False(t, border.After(c.t.Add(-3*day)), border)
	require.False(t, thin.oldestRaw() < border.UnixMilli())
	require.Zero(t, raw.rawFrom())

	// Ten days are one block, the rest are blocks of days.
	require.Less(t, len(thin.thin.blocks[thinMain]), 14)
	size := func(s *Store) (n int64) {
		require.NoError(t, filepath.WalkDir(s.db.Dir(), func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && filepath.Base(filepath.Dir(path)) == "chunks" {
				info, err := d.Info()
				require.NoError(t, err)
				n += info.Size()
			}
			return err
		}))
		return n
	}
	require.Less(t, size(thin), size(raw)/2)

	for _, tc := range []struct {
		query string
		same  string // what to ask the original points, if it is another query
		step  time.Duration
		error float64 // share
	}{
		{`cpu`, `avg_over_time(cpu[5m] offset 30s)`, time.Hour, 0.0001},
		{`avg_over_time(cpu[1h])`, "", time.Hour, 0.01},
		{`max_over_time(cpu[2h])`, "", time.Hour, 0.02},
		{`max_over_time(requests_total{host="a"}[2h])`, "", time.Hour, 0.02},
		{`rate(requests_total{host="a"}[1h])`, "", time.Hour, 0.03},
		{`rate(requests_total{host="a"}[5m])`, "", time.Hour, 0.35}, // the window becomes longer
		{`increase(requests_total{host="a"}[6h])`, "", 3 * time.Hour, 0.01},
		{`increase(took_seconds_bucket[5m])`, "", time.Hour, 0.02},
		{`sum(rate(requests_total{host="a"}[1h])) by (host)`, "", time.Hour, 0.03},
		{`max_over_time(rate(took_seconds_bucket[10m])[2h:10m])`, "", 2 * time.Hour, 0.02},
		{`rate(took_seconds_bucket[1h] offset 1d)`, "", time.Hour, 0.02},
	} {
		t.Run(tc.query, func(t *testing.T) {
			from, to := start.Add(30*time.Hour), c.t
			if tc.same != "" {
				to = border // after it the query itself is asked
			}
			want, got := ranged(t, raw, cmp.Or(tc.same, tc.query), from, to, tc.step), ranged(t, thin, tc.query, from, to, tc.step)
			require.True(t, got.Downsampled)
			require.False(t, want.Downsampled)
			require.Len(t, want.Rows, 1)
			require.Len(t, got.Rows, 1)
			if tc.same == "" {
				require.Equal(t, want.Rows[0].Labels.String(), got.Rows[0].Labels.String())
			}
			require.Equal(t, len(want.Rows[0].Points), len(got.Rows[0].Points), "there are no holes")
			for i, p := range want.Rows[0].Points {
				g := got.Rows[0].Points[i]
				require.Equal(t, p.T, g.T)
				require.InEpsilon(t, p.V, g.V, tc.error, "%s", time.UnixMilli(p.T).UTC())
			}
		})
	}

	// Recent steps are the same to the last digit.
	recent := ranged(t, thin, `rate(requests_total{host="a"}[5m])`, c.t.Add(-2*day), c.t, time.Hour)
	require.False(t, recent.Downsampled)
	require.Equal(t, ranged(t, raw, `rate(requests_total{host="a"}[5m])`, c.t.Add(-2*day), c.t, time.Hour), recent)
}

func testFinishedSeries(t *testing.T, thin *Store, start time.Time, c *clock) {
	at := start.Add(day)
	old := query(t, engine(), []Source{{"", thin}}, "requests_total", at.Add(20*time.Minute))
	require.Len(t, old, 1, "the container has stopped at %s", at)
	require.Len(t, query(t, engine(), []Source{{"", thin}}, "requests_total", at.Add(-time.Hour)), 2)

	// Lists know about series that have only downsampled points.
	names, err := engine().LabelValues(t.Context(), []Source{{"", thin}}, "host", nil, start, c.t)
	require.NoError(t, err)
	require.Equal(t, []string{"a", "b"}, names)
	found, _, err := engine().Series(t.Context(), []Source{{"", thin}}, [][]*labels.Matcher{{labels.MustNewMatcher(labels.MatchEqual, "host", "b")}}, start, c.t, 10)
	require.NoError(t, err)
	require.Len(t, found, 1)
}

func testTwoStores(t *testing.T, raw, thin *Store, start time.Time, c *clock) {
	x, err := engine().Parse(`sum(increase(took_seconds_bucket[1h]))`)
	require.NoError(t, err)
	res, err := engine().Range(t.Context(), []Source{{"a", raw}, {"b", thin}}, x, start.Add(day), c.t, time.Hour)
	require.NoError(t, err)
	require.Len(t, res.Rows, 1)
	for _, p := range res.Rows[0].Points {
		// The stores have equal labels here, so their points merge into one series.
		require.InEpsilon(t, 360, p.V, 0.03, time.UnixMilli(p.T).UTC())
	}

	// A fixed moment in the past reads old points even when the chart is recent.
	fixed := ranged(t, thin, `took_seconds_bucket @ `+itoa(start.Add(2*day).Unix()), c.t.Add(-time.Hour), c.t, 10*time.Minute)
	require.True(t, fixed.Downsampled)
	require.Len(t, fixed.Rows[0].Points, 7)
	require.InEpsilon(t, 3*2*2880, fixed.Rows[0].Points[0].V, 0.01)
	long := query(t, engine(), []Source{{"", thin}}, "increase(took_seconds_bucket[10d])", c.t)
	require.InEpsilon(t, 3*2880*10, long[`{le="+Inf"}`], 0.01, "a window that ends now and begins among old points")
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestDownsamplingSurvivesReopening(t *testing.T) {
	t.Parallel()
	c := newClock()
	dir, o := t.TempDir(), options(c)
	o.Keep.Downsample = Downsample{After: 3 * day, Step: 5 * time.Minute}
	s := open(t, dir, o)
	start := c.t
	c.t = start.Add(6 * day)
	fillReal(t, s, start, c.t)
	require.NoError(t, s.Maintain(t.Context()))
	require.NoError(t, s.Maintain(t.Context()))
	before := ranged(t, s, "avg_over_time(cpu[1h])", start.Add(time.Hour), c.t, time.Hour)
	require.True(t, before.Downsampled)
	copied := filepath.Join(t.TempDir(), "copy")
	require.NoError(t, s.Snapshot(t.Context(), copied))
	twin := open(t, copied, o)
	require.Equal(t, before, ranged(t, twin, "avg_over_time(cpu[1h])", start.Add(time.Hour), c.t, time.Hour), "a snapshot has both kinds of points")
	require.NoError(t, s.Close())

	// Leftovers of a crash: an unfinished block and one that is not in the state.
	main := filepath.Join(dir, ThinDir, "main")
	require.NoError(t, os.MkdirAll(filepath.Join(main, "01J0000000000000000000000A.tmp"), 0o700))
	w, err := newBlockWriter(t.Context(), main, []string{"__name__", "cpu"}, s.thin.state.Until, s.thin.state.Until+1000)
	require.NoError(t, err)
	require.NoError(t, w.add(labels.FromStrings("__name__", "cpu"), []Point{{s.thin.state.Until + 1, 7}}))
	extra, err := w.finish()
	require.NoError(t, err)

	s = open(t, dir, o)
	require.NoDirExists(t, extra)
	require.NoDirExists(t, filepath.Join(main, "01J0000000000000000000000A.tmp"))
	require.Equal(t, before, ranged(t, s, "avg_over_time(cpu[1h])", start.Add(time.Hour), c.t, time.Hour))

	// Turned off, it keeps what there is; new points stay as they are.
	s.SetKeep(Keep{For: 30 * day})
	until := s.thin.info().Until
	c.t = c.t.Add(5 * day)
	require.NoError(t, s.Maintain(t.Context()))
	require.Equal(t, until, s.thin.info().Until)
	require.Equal(t, before.Rows[0].Points[3], ranged(t, s, "avg_over_time(cpu[1h])", start.Add(time.Hour), c.t, time.Hour).Rows[0].Points[3])

	// Downsampled points have the same retention as all metrics.
	c.t = start.Add(33 * day)
	require.False(t, s.Expired())
	require.NoError(t, s.Maintain(t.Context()))
	require.Len(t, s.thin.blocks[thinMain], int((until-floorTo(c.t.Add(-30*day).UnixMilli(), day))/day.Milliseconds()))
	c.t = start.Add(40 * day)
	require.True(t, s.Expired())
}

func TestReducer(t *testing.T) {
	stale := math.Float64frombits(value64.StaleNaN)
	run := func(counter bool, values ...float64) (main, peaks []Point) {
		var r reducer
		r.start(counter, 100)
		for i, v := range values {
			r.add(int64(i*25), v)
		}
		r.finish()
		return r.main, r.peaks
	}
	main, peaks := run(false, 1, 2, 3, 6, 10, math.NaN(), 20)
	require.Equal(t, []Point{{75, 3}, {150, 15}}, main)
	require.Equal(t, []Point{{75, 6}, {150, 20}}, peaks)

	// The first value, the value before the reset and the one after it.
	main, peaks = run(true, 1, 2, 3, 6, 10, 2, 4, 5)
	require.Equal(t, []Point{{0, 1}, {75, 6}, {100, 10}, {125, 2}, {175, 5}}, main)
	require.Empty(t, peaks)

	main, _ = run(true, 5, stale, 1, 2)
	require.Len(t, main, 4)
	require.True(t, value64.IsStaleNaN(main[1].V))
	main, _ = run(false, math.NaN(), math.NaN())
	require.Len(t, main, 1)
	require.True(t, math.IsNaN(main[0].V))
	require.False(t, value64.IsStaleNaN(main[0].V))
}

func TestWiden(t *testing.T) {
	for in, want := range map[string]string{
		`rate(a[5m])`:                               `rate(a[20m])`,
		`rate(a[1h])`:                               `rate(a[1h])`,
		`sum by (x) (increase(a[5m])) / b > 3`:      `sum by (x) ((increase(a[20m]) * 0.25)) / b > 3`,
		`topk(3, -rate(a[1m] offset 1h))`:           `topk(3, -rate(a[20m] offset 1h))`,
		`max_over_time(rate(a[5m])[30m:1m])`:        `max_over_time(rate(a[20m])[30m:1m])`,
		`histogram_quantile(0.9, rate(a[5m]))`:      `histogram_quantile(0.9, rate(a[20m]))`,
		`label_replace(up, "a", "$1", "b", "(.*)")`: `label_replace(up, "a", "$1", "b", "(.*)")`,
	} {
		tree, err := engine().parser.ParseExpr(in)
		require.NoError(t, err)
		require.Equal(t, want, widen(tree, 20*time.Minute).String())
	}
}
