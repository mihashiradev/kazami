package logs

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// tally counts lines as they come in, in the way the hub does it for its metrics.
func tally(t require.TestingT, f Filter, rows []Row) map[string]float64 {
	l, err := NewLive(f)
	require.NoError(t, err, "%+v", f.Expr)
	for i := range rows {
		rows[i].Level = cmp.Or(rows[i].Level, "info")
	}
	found, err := l.Read(context.Background(), rows)
	require.NoError(t, err)
	out := map[string]float64{}
	for _, r := range found {
		key := strings.Join(r.By, ",")
		was, seen := out[key]
		switch f.Expr.Stats.Calls[0].Fn {
		case Max:
			if seen {
				r.Value = max(r.Value, was)
			}
			out[key] = r.Value
		default:
			out[key] = was + r.Value
		}
	}
	return out
}

func inStore(t require.TestingT, part Shard, f Filter) map[string]float64 {
	answer, err := NewEngine().Stats(context.Background(), []Shard{part}, f, 0, f.From)
	require.NoError(t, err)
	out := map[string]float64{}
	for _, r := range answer.Rows {
		out[strings.Join(r.By, ",")] = r.Values[0]
	}
	return out
}

var liveQueries = []string{
	"| count", "| count by name", "level:error | count by name, host", "name:nginx -worker | count", "-level:error | count by level",
	"status:>=500 | count by path", "status:500 | count", "status:=500 | count", "path:/ca* | count by status", "path:* | count", "-path:* | count", "-status:200 | count by status",
	"| count(took)", "| sum(duration_ms) by path", "| max(took) by name", "| sum(size)", "took:>1s | count by name", "/50[0-9]/ | count by type", "\"plain text\" | count",
	"err* | count", "*rker | count", "| count by @name", "| count by message", "message:=done | count", "| count by project", "user.id:u1 | count by user.id", "nothing | count by name",
}

func TestLiveCountsLikeTheStore(t *testing.T) {
	parts, f := board(t)
	for _, text := range liveQueries {
		x, err := Parse(text)
		require.NoError(t, err, text)
		f.Expr = x
		for i, rows := range [][]Row{shopRows(), bankRows()} {
			f.Patterns, f.Project = parts[i].Patterns, parts[i].Project
			require.Equal(t, inStore(t, parts[i], f), tally(t, f, rows), "%s in %s", text, parts[i].Project)
		}
	}
	empty := []Row{{Source: api, Attrs: []Attr{{"path", "/x"}}}}
	require.Equal(t, map[string]float64{"": 1}, tally(t, Filter{Expr: Expr{Stats: &Stats{Calls: []Call{{Fn: Count}}}}}, empty), "a line without a text")

	f.Expr, f.Hosts = Expr{Stats: &Stats{Calls: []Call{{Fn: Count}}}}, []string{"web-01"}
	want := tally(t, f, shopRows())
	require.Equal(t, inStore(t, parts[0], f), want)
	require.NotEmpty(t, want)
}

func TestLiveReadsManyLines(t *testing.T) {
	x, err := Parse("n:<2000 | sum(n)")
	require.NoError(t, err)
	rows := slices.Repeat([]Row{{Source: api, Message: "n=1"}, {Source: api, Message: "n=5000"}}, liveRows+7)
	require.Equal(t, map[string]float64{"": liveRows + 7}, tally(t, Filter{Expr: x}, rows))
}

func TestLiveRefuses(t *testing.T) {
	for _, text := range []string{"a", "| count, max(x)", "| count every 5m", "| count every auto", "| top 5 path", "| count | sort asc"} {
		x, err := Parse(text)
		require.NoError(t, err)
		_, err = NewLive(Filter{Expr: x})
		var bad *StepError
		require.ErrorAs(t, err, &bad, text)
	}
	x, err := Parse("| sum(name)")
	require.NoError(t, err)
	_, err = NewLive(Filter{Expr: x})
	require.Error(t, err)
}

func FuzzLive(f *testing.F) {
	for _, text := range liveQueries {
		f.Add(text, "status=500 path=/x took=3s")
	}
	// One store for all lines: opening it takes most of the time. Every line has a minute of its own.
	s, err := Open(f.TempDir(), Options{Now: time.Now, Retention: 7 * 24 * time.Hour})
	require.NoError(f, err)
	f.Cleanup(func() { _ = s.Close() })
	at := time.Now().Add(-6 * 24 * time.Hour)
	f.Fuzz(func(t *testing.T, text, line string) {
		x, err := Parse(text)
		if err != nil || x.Stats.One() != nil || x.Stats.Calls[0].Fn != Count && x.Stats.Calls[0].Fn != Max {
			return
		}
		if slices.ContainsFunc(x.Fields, func(v Values) bool { return v.Field == Project }) {
			return // the services choose the store by it
		}
		at = at.Add(time.Minute)
		if time.Since(at) < time.Hour {
			at = time.Now().Add(-6*24*time.Hour + 30*time.Second)
		}
		require.NoError(t, s.Write("F"+at.String(), []Row{{Source: api, Time: at, Level: "info", Message: line}, {Source: cart, Time: at, Level: "error", Message: line}}))
		s.Flush()
		parts, filter := Shard{Store: s, Project: "shop"}, Filter{Expr: x, Project: "shop", From: at.Add(-time.Second), To: at.Add(time.Second)}
		want := inStore(t, parts, filter)
		if len(want) >= defaultRows {
			return
		}
		got := tally(t, filter, []Row{{Source: api, Message: line}, {Source: cart, Message: line, Level: "error"}})
		require.True(t, maps.Equal(want, got), "%q on %q: %v in the store, %v live", text, line, want, got)
	})
}

func BenchmarkLive(b *testing.B) {
	rows := slices.Repeat(append(shopRows(), bankRows()...), 100)
	for _, text := range []string{"level:error | count by name", "status:>=500 | count by path", "name:other | count"} {
		x, err := Parse(text)
		require.NoError(b, err)
		l, err := NewLive(Filter{Expr: x})
		require.NoError(b, err)
		b.Run(text, func(b *testing.B) {
			for b.Loop() {
				if _, err := l.Read(context.Background(), rows); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*len(rows)), "ns/line")
		})
		b.Run(text+" (one line)", func(b *testing.B) {
			for b.Loop() {
				_, _ = l.Read(context.Background(), rows[1:2])
			}
		})
	}
}
