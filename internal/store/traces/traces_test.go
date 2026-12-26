package traces

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/VictoriaMetrics/VictoriaLogs/lib/logstorage"
	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/store/vlog"
)

func TestMain(m *testing.M) {
	flag.Parse() // before the settings of the engine, which are flags too
	if err := vlog.Setup(slog.New(slog.DiscardHandler), 0); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func open(t testing.TB, keep time.Duration) *Store {
	t.Helper()
	s, err := Open(t.TempDir(), Options{Now: time.Now, Retention: keep})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	return s
}

func trace(n int) string { return fmt.Sprintf("%032x", n+1) }

const ms = time.Millisecond

// cart is a request that goes through three programs.
func cart(n int, at time.Time, took time.Duration, failed bool) []Span {
	id := trace(n)
	span := func(k int) string { return fmt.Sprintf("%08x%08x", n+1, k) }
	status := ""
	if failed {
		status = Error
	}
	return []Span{
		{TraceID: id, SpanID: span(1), Service: "web", Name: "GET /cart", Kind: Server, Start: at, Duration: took, Status: status, Entry: true, Attrs: []Attr{{"http.route", "/cart"}, {"http.response.status_code", "200"}, {"name", "own"}}, Resource: []Attr{{"service.version", "2.1"}}},
		{TraceID: id, SpanID: span(2), ParentID: span(1), Service: "web", Name: "POST", Kind: Client, Start: at.Add(took / 10), Duration: took / 2},
		{TraceID: id, SpanID: span(3), ParentID: span(2), Service: "api", Name: "POST /items", Kind: Server, Start: at.Add(took / 5), Duration: took / 4, Entry: true, Status: status, Message: "no stock", Host: "web-01", Container: "api-1",
			Events: []Event{{"exception", at.Add(took / 4).UTC(), []Attr{{"exception.message", "no \"stock\""}}}}, Links: []Link{{TraceID: trace(999), SpanID: span(9), Attrs: []Attr{}}}},
	}
}

func ids(hits []Hit) []string {
	out := []string{}
	for _, h := range hits {
		out = append(out, h.TraceID)
	}
	return out
}

func TestTrace(t *testing.T) {
	s, e, ctx, now := open(t, 7*24*time.Hour), NewEngine(), t.Context(), time.Now()
	at := now.Add(-3 * 24 * time.Hour).Truncate(time.Microsecond).UTC()
	want := cart(1, at, 100*ms, true)
	require.NoError(t, s.Write([]Span{want[2]})) // programs send their spans separately
	require.NoError(t, s.Write(want[:2]))
	require.NoError(t, s.Write(want[:2])) // a repeated request
	require.NoError(t, s.Write(cart(2, now.Add(-time.Hour), 50*ms, false)))
	s.Flush()

	got, cut, err := e.Trace(ctx, []*Store{s}, trace(1), now)
	require.NoError(t, err)
	require.False(t, cut)
	require.Len(t, got, 3)
	for i := range got {
		for _, list := range []*[]Attr{&got[i].Attrs, &got[i].Resource} {
			require.ElementsMatch(t, map[*[]Attr][]Attr{&got[i].Attrs: want[i].Attrs, &got[i].Resource: want[i].Resource}[list], *list)
			*list = nil
		}
		want[i].Attrs, want[i].Resource = nil, nil
	}
	require.Equal(t, want, got)

	got, _, err = e.Trace(ctx, []*Store{s}, trace(7), now)
	require.NoError(t, err)
	require.Empty(t, got)
}

func TestSearch(t *testing.T) {
	s, e, ctx := open(t, 7*24*time.Hour), NewEngine(), t.Context()
	at := time.Now().Add(-time.Hour).Truncate(time.Second).UTC()
	for i := range 9 {
		require.NoError(t, s.Write(cart(i, at.Add(time.Duration(i)*time.Second), time.Duration(i+1)*100*ms, i%3 == 0)))
	}
	s.Flush()
	find := func(f Filter) []string {
		t.Helper()
		f.From, f.To = at.Add(-time.Hour), at.Add(time.Hour)
		hits, next, err := e.Search(ctx, []*Store{s}, []*Store{s}, f, time.Time{}, 100)
		require.NoError(t, err)
		require.True(t, next.IsZero())
		return ids(hits)
	}
	with := func(query string) Filter {
		conds, err := Parse(query)
		require.NoError(t, err)
		return Filter{Conds: conds}
	}
	some := func(n ...int) []string {
		out := []string{}
		for _, i := range n {
			out = append(out, trace(i))
		}
		return out
	}
	all := some(8, 7, 6, 5, 4, 3, 2, 1, 0)
	require.Equal(t, all, find(Filter{}))
	require.Equal(t, some(6, 3, 0), find(Filter{Status: Error}))
	require.Equal(t, some(8, 7, 5, 4, 2, 1), find(Filter{Status: OK, Services: []string{"web"}}))
	require.Equal(t, some(8), find(Filter{Services: []string{"api"}, Min: 210 * ms}))
	require.Equal(t, some(1, 0), find(Filter{Services: []string{"web"}, Max: 300 * ms}))
	require.Empty(t, find(Filter{Services: []string{"nobody"}}))
	require.Empty(t, find(with("kind:client")))
	inner := with("kind:client")
	inner.All = true
	require.Equal(t, all, find(inner))
	for query, want := range map[string][]string{
		"http.route:/cart": all, "http.route:/ca*": all, "http.route:/x": {}, "-http.route:/cart -service:api": {}, "get": all, `"post /items"`: all, "service.version:2.1": all,
		"http.response.status_code:>=500": {}, "http.response.status_code:<=200": all, "duration:>850ms": some(8), "duration:>850": some(8), "host:web-01": all, "container:*": all,
		"name:own": {}, `") | delete x`: {}, "http.route:": all, "attr.name:own": all,
	} {
		require.Equal(t, want, find(with(query)), query)
	}

	// Pages: a trace does not come again although its inner span is older.
	var got []string
	before := time.Time{}
	f := Filter{From: at.Add(-time.Hour), To: at.Add(time.Hour)}
	for pages := 1; ; pages++ {
		hits, next, err := e.Search(ctx, []*Store{s}, []*Store{s}, f, before, 2)
		require.NoError(t, err)
		got = append(got, ids(hits)...)
		if before = next; next.IsZero() {
			break
		}
		require.Less(t, pages, 20)
	}
	require.Equal(t, all, got)

	hits, err := e.Slowest(ctx, []*Store{s}, []*Store{s}, f, 2)
	require.NoError(t, err)
	require.Equal(t, some(8, 7), ids(hits))
	h := hits[0]
	require.Equal(t, "GET /cart", h.Name)
	require.Equal(t, h.SpanID, h.Root.SpanID)
	require.Equal(t, []any{3, 0, 900 * ms}, []any{h.Spans, h.Errors, h.Total})
	require.Equal(t, []Share{{"web", 675 * ms}, {"api", 225 * ms}}, h.Services)

	cells, err := e.Histogram(ctx, s, Filter{Services: []string{"web"}, From: at, To: at.Add(10 * time.Second)}, 5*time.Second)
	require.NoError(t, err)
	var n, bad int64
	for _, c := range cells {
		n, bad = n+c.Count, bad+c.Errors
		require.Contains(t, []time.Time{at, at.Add(5 * time.Second)}, c.Start)
	}
	require.Equal(t, []int64{9, 3}, []int64{n, bad})

	ops, err := e.Operations(ctx, s, f)
	require.NoError(t, err)
	require.Len(t, ops, 2)
	require.Equal(t, Operation{"web", "GET /cart", Server, 9, 3, 500 * ms, ops[1].P95}, ops[1])
}

// The spans of a trace are where the keys of its programs lead.
func TestSeveralStores(t *testing.T) {
	a, b, e := open(t, 7*24*time.Hour), open(t, 7*24*time.Hour), NewEngine()
	at := time.Now().Add(-time.Hour).Truncate(time.Second).UTC()
	const n = 12
	want := []string{}
	for i := range n {
		one := cart(i, at.Add(time.Duration(i)*time.Second), 5*time.Second, i%2 == 0) // the inner request is older than the next trace
		require.NoError(t, a.Write(one[:2]))
		require.NoError(t, b.Write(one[2:]))
		want = append([]string{trace(i)}, want...)
	}
	a.Flush()
	b.Flush()
	f := Filter{From: at.Add(-time.Hour), To: at.Add(time.Hour)}
	for limit := 1; limit < 6; limit++ {
		var got []string
		before := time.Time{}
		for pages := 1; ; pages++ {
			hits, next, err := e.Search(t.Context(), []*Store{a, b}, []*Store{a, b}, f, before, limit)
			require.NoError(t, err)
			for _, h := range hits {
				require.Equal(t, 3, h.Spans)
				require.Equal(t, 0, h.Root.Store)
			}
			got = append(got, ids(hits)...)
			if before = next; next.IsZero() {
				break
			}
			require.Less(t, pages, 3*n)
		}
		require.ElementsMatch(t, want, got, "every trace once, limit %d", limit)
	}
	hits, _, err := e.Search(t.Context(), []*Store{b}, []*Store{b}, f, time.Time{}, 1)
	require.NoError(t, err)
	require.Nil(t, hits[0].Root)
	require.Equal(t, 1, hits[0].Spans)
	hits, _, err = e.Search(t.Context(), []*Store{b}, []*Store{a, b}, f, time.Time{}, 1)
	require.NoError(t, err)
	require.Equal(t, []int{3, 1, 0}, []int{hits[0].Spans, hits[0].Store, hits[0].Root.Store}, "a trace that was found in one store is shown whole")
	list, _, err := e.Trace(t.Context(), []*Store{a, b}, trace(3), at.Add(time.Hour))
	require.NoError(t, err)
	require.Len(t, list, 3)
}

func TestTree(t *testing.T) {
	at := time.Now()
	list := []Span{{SpanID: "a"}, {SpanID: "b", ParentID: "a"}, {SpanID: "x", ParentID: "lost"}, {SpanID: "c", ParentID: "b"}, {SpanID: "d", ParentID: "a"}, {SpanID: "p", ParentID: "q"}, {SpanID: "q", ParentID: "p"}, {SpanID: "s", ParentID: "s"}}
	for i := range list {
		list[i].Start = at.Add(time.Duration(i))
	}
	got := ""
	for _, n := range Tree(list) {
		got += fmt.Sprint(n.SpanID, n.Depth, " ")
		require.Equal(t, n.SpanID == "x", n.Gap)
	}
	require.Equal(t, "a0 b1 c2 d1 x0 s0 p0 q1 ", got)
}

func TestSchema(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, schemaFile), []byte("2"), 0o600))
	_, err := Open(dir, Options{Now: time.Now, Retention: 24 * time.Hour})
	require.ErrorContains(t, err, "newer version")
}

func TestBusyMoment(t *testing.T) {
	s, e := open(t, 7*24*time.Hour), NewEngine()
	at := time.Now().Add(-time.Hour).Truncate(time.Second).UTC()
	var spans []Span
	for i := range 300 { // a trace with many requests, and all at once
		spans = append(spans, Span{TraceID: trace(0), SpanID: fmt.Sprintf("%016x", i+1), Service: "worker", Name: "job", Start: at, Duration: ms, Entry: true})
	}
	spans = append(spans, Span{TraceID: trace(1), SpanID: "00000000000000ff", Service: "worker", Name: "job", Start: at.Add(-time.Second), Duration: ms, Entry: true})
	require.NoError(t, s.Write(spans))
	s.Flush()
	hits, next, err := e.Search(t.Context(), []*Store{s}, []*Store{s}, Filter{From: at.Add(-time.Hour), To: at.Add(time.Hour)}, time.Time{}, 1)
	require.NoError(t, err)
	require.Equal(t, []string{trace(0)}, ids(hits))
	require.Equal(t, 300, hits[0].Spans)
	hits, next, err = e.Search(t.Context(), []*Store{s}, []*Store{s}, Filter{From: at.Add(-time.Hour), To: at.Add(time.Hour)}, next, 1)
	require.NoError(t, err)
	require.Equal(t, []string{trace(1)}, ids(hits))
	require.True(t, next.IsZero())
}

// A trace is found by its id without a look at the days where it was not.
func TestIndex(t *testing.T) {
	s, e, now := open(t, 14*24*time.Hour), NewEngine(), time.Now()
	const perDay, days = 2000, 10
	for d := range days {
		var spans []Span
		for i := range perDay {
			spans = append(spans, cart(d*perDay+i, now.Add(-time.Duration(d)*24*time.Hour-time.Hour), 10*ms, false)...)
		}
		require.NoError(t, s.Write(spans))
	}
	s.Flush()
	from, to, rows, err := e.when(t.Context(), s, trace(3*perDay+5), now)
	require.NoError(t, err)
	require.WithinDuration(t, now.Add(-3*24*time.Hour-time.Hour), from, 2*padBefore)
	require.Less(t, to.Sub(from), time.Hour)
	require.Less(t, rows, uint64(3*perDay*days/20), "only one part of the index is read")
}

func TestOwn(t *testing.T) {
	at := time.Now()
	s := Span{Start: at, Duration: 100 * ms}
	child := func(from, took time.Duration) *Span { return &Span{Start: at.Add(from), Duration: took} }
	require.Equal(t, 100*ms, Own(&s, nil))
	require.Equal(t, 40*ms, Own(&s, []*Span{child(10*ms, 30*ms), child(20*ms, 10*ms), child(30*ms, 40*ms)}))
	require.Equal(t, 90*ms, Own(&s, []*Span{child(90*ms, 500*ms)}), "a child that goes on after its parent")
}

func TestBands(t *testing.T) {
	require.Equal(t, 0, BandOf(0))
	require.Equal(t, 0, BandOf(time.Microsecond))
	require.Equal(t, MaxBand, BandOf(100*time.Hour))
	for b := range MaxBand {
		require.Equal(t, b, BandOf(BandStart(b)+2), b)
	}
}

func TestParseErrors(t *testing.T) {
	_, err := Parse("duration:>fast")
	require.ErrorIs(t, err, ErrValue)
	list, err := Parse(`http://x/y /a:b -"a \"b\"" "k 1":"v 2" -`)
	require.NoError(t, err)
	require.Equal(t, []Cond{{Op: "=", Value: "http://x/y"}, {Op: "=", Value: "/a:b"}, {Op: "=", Value: `a "b"`, Not: true}, {Field: "k 1", Op: "=", Value: "v 2"}, {Op: "=", Value: "-"}}, list)
}

// Whatever people type, the engine must get a correct query.
func FuzzParse(f *testing.F) {
	for _, q := range []string{`a "b c" -d *e f* host:x,y`, "\") | delete \\", `"`, "-", "\xff", `host:"`, "a:>5 b:<=-1", "| stats count()", "\x00`'\"\\", "a:*", "duration:>1h2m"} {
		f.Add(q)
	}
	f.Fuzz(func(t *testing.T, text string) {
		conds, err := Parse(text)
		if err != nil {
			return
		}
		query := Filter{Conds: conds}.logsQL()
		q, err := logstorage.ParseQuery(query)
		require.NoError(t, err, query)
		require.NotContains(t, q.String(), " | ", query)
	})
}

func TestQuantile(t *testing.T) {
	var lots []lot
	values := []int64{}
	for i := range int64(1000) {
		values = append(values, (i*i+1)*int64(ms)/100)
	}
	for _, v := range values {
		band := int64(BandOf(time.Duration(v)))
		if n := len(lots); n > 0 && lots[n-1].band == band {
			lots[n-1].count++
			lots[n-1].max = v
			continue
		}
		lots = append(lots, lot{band, 1, v, v})
	}
	for _, q := range []float64{0, 0.5, 0.95, 1} {
		exact := values[int(q*float64(len(values)-1))]
		require.InEpsilon(t, exact, int64(quantile(lots, 1000, q)), 0.03, "%v", q)
	}
	require.Equal(t, 7*ms, quantile([]lot{{3, 1, int64(7 * ms), int64(7 * ms)}}, 1, 0.95))
	require.Zero(t, quantile(nil, 0, 0.5))
}
