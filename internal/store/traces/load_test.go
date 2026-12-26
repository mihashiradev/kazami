//go:build load

package traces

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

// TestLoad fills a store with a week of traces and measures the queries of the UI:
//
//	KAZAMI_SPANS=50000000 go test -tags load -run TestLoad -timeout 20m -v ./internal/store/traces
func TestLoad(t *testing.T) {
	total := int64(10_000_000)
	if v := os.Getenv("KAZAMI_SPANS"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		require.NoError(t, err)
		total = n
	}
	const size, batch = 10, 200 // spans of a trace, traces of a request
	s := open(t, 8*24*time.Hour)
	end := time.Now().UTC().Truncate(time.Minute)
	begin := end.Add(-7 * 24 * time.Hour)
	count := total / size
	step := end.Sub(begin) / time.Duration(count)
	id := func(n int64) string {
		r := rand.New(rand.NewPCG(7, uint64(n)))
		return fmt.Sprintf("%016x%016x", r.Uint64(), r.Uint64())
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	started := time.Now()
	for w := range 6 {
		wg.Go(func() {
			r := rand.New(rand.NewPCG(1, uint64(w)))
			for {
				from := next.Add(batch) - batch
				if from >= count {
					return
				}
				spans := make([]Span, 0, batch*size)
				for n := from; n < from+batch; n++ {
					at, took := begin.Add(time.Duration(n)*step), time.Duration(5+r.ExpFloat64()*120)*ms
					for k := range size {
						x := Span{
							TraceID: id(n), SpanID: fmt.Sprintf("%016x", r.Uint64()), Service: fmt.Sprintf("svc-%d", (int(n)+k/3)%40), Name: fmt.Sprintf("GET /api/items/%d", r.IntN(200)), Kind: Client,
							Start: at.Add(time.Duration(k) * took / size), Duration: took / time.Duration(k+1), Host: fmt.Sprintf("host-%d", r.IntN(50)),
							Attrs:    []Attr{{"http.route", "/api/items/{id}"}, {"http.request.method", "GET"}, {"http.response.status_code", "200"}, {"url.path", fmt.Sprintf("/api/items/%d", r.IntN(1e6))}, {"user.id", strconv.Itoa(r.IntN(1e5))}},
							Resource: []Attr{{"service.version", "2.1.0"}, {"telemetry.sdk.language", "go"}, {"deployment.environment.name", "production"}},
						}
						if k%3 == 0 {
							x.Kind, x.Entry = Server, true
						}
						if r.IntN(200) == 0 {
							x.Status, x.Message = Error, "upstream timeout"
						}
						spans = append(spans, x)
					}
				}
				if err := s.Write(spans); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
	s.Flush()
	t.Logf("%d spans written in %s", count*size, time.Since(started).Round(time.Second))

	e, ctx, all := NewEngine(), context.Background(), []*Store{s}
	measure := func(name string, do func() (string, error)) {
		var worst time.Duration
		var note string
		for range 3 {
			at := time.Now()
			got, err := do()
			require.NoError(t, err, name)
			worst, note = max(worst, time.Since(at)), got
		}
		t.Logf("%-34s %8s  %s", name, worst.Round(time.Millisecond), note)
	}
	for _, back := range []time.Duration{time.Minute, 3 * 24 * time.Hour, 6*24*time.Hour + 20*time.Hour} {
		n := int64(end.Add(-back).Sub(begin) / step)
		measure("trace by id, "+back.String()+" ago", func() (string, error) {
			list, _, err := e.Trace(ctx, all, id(n), end)
			require.Len(t, list, size)
			return "", err
		})
	}
	measure("an id that is not there", func() (string, error) {
		list, _, err := e.Trace(ctx, all, trace(1), end)
		require.Empty(t, list)
		return "", err
	})
	conds := func(text string) []Cond {
		out, err := Parse(text)
		require.NoError(t, err)
		return out
	}
	for _, back := range []time.Duration{6 * time.Hour, 7 * 24 * time.Hour} {
		f := Filter{From: end.Add(-back), To: end}
		failed, attr := f, f
		failed.Status = Error
		attr.Conds = conds("user.id:777")
		span := " in " + back.String()
		for name, f := range map[string]Filter{"new": f, "failed": failed, "by an attribute": attr} {
			measure(name+span, func() (string, error) {
				hits, _, err := e.Search(ctx, all, all, f, time.Time{}, 50)
				return fmt.Sprint(len(hits), " traces"), err
			})
		}
		measure("slowest"+span, func() (string, error) { _, err := e.Slowest(ctx, all, all, f, 50); return "", err })
		measure("map"+span, func() (string, error) { _, err := e.Histogram(ctx, s, f, back/60); return "", err })
		measure("operations"+span, func() (string, error) { _, err := e.Operations(ctx, s, f); return "", err })
	}
}
