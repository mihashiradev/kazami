//go:build load

package logs

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestLoad fills a store with a day of logs and measures the queries of the UI:
//
//	KAZAMI_LINES=100000000 go test -tags load -run TestLoad -timeout 20m -v ./internal/store/logs
//
// KAZAMI_COUNTS=1 measures only counts.
func TestLoad(t *testing.T) {
	total := int64(10_000_000)
	if v := os.Getenv("KAZAMI_LINES"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		require.NoError(t, err)
		total = n
	}
	const batch, containers = 5000, 10_000
	s, e := open(t, t.TempDir()), NewEngine()
	defer func() { require.NoError(t, s.Close()) }()
	end := time.Now().UTC().Truncate(time.Minute)
	begin := end.Add(-24 * time.Hour)
	step := end.Sub(begin) / time.Duration(total)
	var next atomic.Int64
	var wg sync.WaitGroup
	started := time.Now()
	for w := range 6 {
		wg.Go(func() {
			r := rand.New(rand.NewPCG(1, uint64(w)))
			rows := make([]Row, batch)
			for {
				from := next.Add(batch) - batch
				if from >= total {
					return
				}
				c := r.IntN(containers)
				src := Source{Container, fmt.Sprintf("host-%03d", c%500), fmt.Sprintf("app-%d", c/500)}
				for i := range rows {
					rows[i] = Row{Source: src, Number: i, Time: begin.Add(time.Duration(from+int64(i)) * step), Level: "info", Attrs: []Attr{{"image", "shop/app:2.14"}, {"compose", "shop"}, {"stream", "stdout"}}}
					switch n := r.IntN(1000); {
					case n < 700:
						rows[i].Message = fmt.Sprintf(`10.0.%d.%d "GET /api/products?page=%d HTTP/1.1" 200 %d rt=0.%03d request_id=%016x`, r.IntN(4), r.IntN(250), r.IntN(50), r.IntN(24000), r.IntN(200), r.Uint64())
					case n < 980:
						rows[i].Message = fmt.Sprintf("processing job id=%016x type=report.generate duration=%dms", r.Uint64(), r.IntN(900))
					case n < 995:
						rows[i].Level, rows[i].Message = "warn", fmt.Sprintf("slow request path=/v1/invoices duration=%dms", r.IntN(3000))
					default:
						rows[i].Level, rows[i].Message = "error", fmt.Sprintf("upstream timeout path=/v1/payments after=5000ms request_id=%016x", r.Uint64())
					}
					if (from+int64(i))%(total/100) == 0 {
						rows[i].Message = "Rarest line of all"
					}
				}
				if err := s.Write(fmt.Sprint("B", from), rows); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
	s.Flush()
	t.Logf("%d lines written in %s", total, time.Since(started).Round(time.Second))

	ctx := context.Background()
	for _, query := range []string{
		"level:error | count by name", "| count by name every auto", "| top 10 host", "name:app-3 | p95(duration) by type every 5m", "name:app-3 | top 10 path",
		"status:>=500 | top 10 path", "| p95(duration) by type", "| avg(rt)", "| top 10 request_id",
	} {
		x, err := Parse(query)
		require.NoError(t, err)
		f := Filter{Expr: x, From: begin, To: end}
		span, start, err := x.Stats.Step(begin, end, 0)
		require.NoError(t, err)
		// A search must not wait for the count.
		counted := make(chan struct{})
		slowest := time.Duration(0)
		go func() {
			defer close(counted)
			at := time.Now()
			out, err := e.Stats(ctx, []Shard{{Store: s, Project: "shop", Patterns: []Pattern{{Container, "app-3", `"<method> <path> HTTP/1.1" <status> `}}}}, f, span, start)
			t.Logf("%-46s %8s, %d rows, error %v", query, time.Since(at).Round(time.Millisecond), len(out.Rows), err)
		}()
		for done := false; !done; {
			at := time.Now()
			_, _, err := e.Search(ctx, s, Filter{Hosts: []string{"host-007"}, Names: []string{"app-3"}, From: begin, To: end}, 200)
			require.NoError(t, err)
			slowest = max(slowest, time.Since(at))
			select {
			case <-counted:
				done = true
			case <-time.After(200 * time.Millisecond):
			}
		}
		t.Logf("%-46s the slowest search meanwhile %s", "", slowest.Round(time.Millisecond))
	}
	// What a rule on a count does every 30 seconds.
	for _, query := range []string{"level:error | count by name", "name:app-3 | p95(duration) by type", "| count by name", "| p95(duration) by type"} {
		x, err := Parse(query)
		require.NoError(t, err)
		for _, window := range []time.Duration{5 * time.Minute, time.Hour} {
			at := time.Now()
			out, err := e.Watch(ctx, []Shard{{Store: s, Project: "shop"}}, Filter{Expr: x, From: end.Add(-window), To: end})
			t.Logf("rule: %-40s %6s %8s, %d rows, error %v", query, window, time.Since(at).Round(time.Millisecond), len(out.Rows), err)
		}
	}
	if os.Getenv("KAZAMI_COUNTS") != "" {
		return
	}
	for _, q := range []struct {
		name, query string
		change      func(*Filter)
	}{
		{"everything", "", nil},
		{"errors", "", func(f *Filter) { f.Levels = []string{"error"} }},
		{"one container", "", func(f *Filter) { f.Hosts, f.Names = []string{"host-007"}, []string{"app-3"} }},
		{"a rare word", "rarest", nil},
		{"a common word", "timeout", nil},
		{"a very common word", "products", nil},
		{"a part, one hour", "*arest", func(f *Filter) { f.From = f.To.Add(-time.Hour) }},
		{"a part, one day", "*arest", nil},
	} {
		x, err := Parse(q.query)
		require.NoError(t, err)
		f := Filter{Expr: x, From: begin, To: end}
		if q.change != nil {
			q.change(&f)
		}
		measure := func(run func() error) string {
			at := time.Now()
			if err := run(); err != nil {
				return err.Error()
			}
			return time.Since(at).Round(time.Millisecond).String()
		}
		n := 0
		search := measure(func() error {
			lines, _, err := e.Search(ctx, s, f, 200)
			n = len(lines)
			return err
		})
		hist := measure(func() error { _, err := e.Histogram(ctx, s, f, 24*time.Minute); return err })
		groups := measure(func() error { _, err := e.Groups(ctx, s, f, ""); return err })
		t.Logf("%-20s search %8s (%d lines), histogram %8s, facets %8s", q.name, search, n, hist, groups)
	}
}
