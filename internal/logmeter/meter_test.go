package logmeter

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/store/logs"
	"github.com/mihashiradev/kazami/internal/store/manager"
)

const every = 15 * time.Second

var store = manager.Key{Org: "o", Store: "s"}

func rule(t testing.TB, query string, labels ...string) Rule {
	t.Helper()
	x, err := logs.Parse(query)
	require.NoError(t, err)
	live, err := logs.NewLive(logs.Filter{Expr: x})
	require.NoError(t, err)
	return Rule{ID: "r", Store: store, Project: "shop", Name: "m", Count: live, Call: x.Stats.Calls[0], Labels: labels, Same: query}
}

func line(message string) logs.Row {
	return logs.Row{Source: logs.Source{Type: "service", Name: "api"}, Level: "info", Message: message}
}

// points lists what has been written: the labels with the values.
func points(m *Meter, now time.Time) map[string][]float64 {
	out := map[string][]float64{}
	for _, s := range m.Take(now, every)[store].Series {
		key := s.Labels.String()
		for _, p := range s.Points {
			out[key] = append(out[key], p.V)
		}
	}
	return out
}

func TestCounter(t *testing.T) {
	m, now := New(), time.Unix(1_800_000_000, 0)
	m.Set("o", []Rule{rule(t, "| count")})
	name := `{__name__="m", project="shop"}`
	require.Equal(t, map[string][]float64{name: {0, 0}}, points(m, now), "nothing has happened, and it is known")
	m.See(t.Context(), store, []logs.Row{line("a"), line("b")}, now)
	m.See(t.Context(), manager.Key{Org: "o", Store: "other"}, []logs.Row{line("a")}, now)
	require.Equal(t, map[string][]float64{name: {2}}, points(m, now.Add(every)))
	m.Set("o", []Rule{rule(t, "| count")})
	require.Equal(t, map[string][]float64{name: {2}}, points(m, now.Add(3*idle)), "the same rule goes on")
	m.Set("o", []Rule{rule(t, "a | count")})
	require.Equal(t, map[string][]float64{name: {0, 0}}, points(m, now), "another one starts again")
	m.Set("o", nil)
	require.Empty(t, points(m, now))
	require.Empty(t, m.orgs)
}

func TestCounterByField(t *testing.T) {
	m, now := New(), time.Unix(1_800_000_000, 0)
	m.Set("o", []Rule{rule(t, "| sum(size) by path", "path")})
	require.Empty(t, points(m, now))
	m.See(t.Context(), store, []logs.Row{line("path=/a size=2KB"), line("path=/b size=5"), line("path=/b size=-9")}, now)
	a, b := `{__name__="m", path="/a", project="shop"}`, `{__name__="m", path="/b", project="shop"}`
	got := points(m, now)
	require.Len(t, got[a], 2)
	require.Zero(t, got[a][0])
	require.Positive(t, got[a][1])
	m.See(t.Context(), store, []logs.Row{line("path=/a size=1")}, now.Add(idle))
	require.NotContains(t, points(m, now.Add(idle+time.Minute)), b, "a series without lines ends")
}

func TestGaugeOfEveryMinute(t *testing.T) {
	m, now := New(), time.Unix(1_800_000_000, 0).Truncate(time.Minute)
	m.Set("o", []Rule{rule(t, "| p95(took)")})
	var rows []logs.Row
	for i := range 100 {
		rows = append(rows, line(fmt.Sprintf("took=%dms", i+1)))
	}
	m.See(t.Context(), store, rows, now.Add(time.Second))
	require.Empty(t, points(m, now.Add(30*time.Second)), "the minute goes on")
	m.See(t.Context(), store, rows[:1], now.Add(70*time.Second))
	found := m.Take(now.Add(75*time.Second), every)[store]
	require.Len(t, found.Series, 1)
	require.Equal(t, now.Add(time.Minute).UnixMilli(), found.Series[0].Points[0].T)
	require.InDelta(t, 0.096, found.Series[0].Points[0].V, 1e-9)
	require.Equal(t, []Meta{{"m", "gauge", "seconds", "Counted in the lines of logs: p95(took)"}}, found.Meta)
	require.Len(t, points(m, now.Add(2*time.Minute)), 1)
	require.Empty(t, points(m, now.Add(3*time.Minute)), "no lines, no value")
}

func TestLimits(t *testing.T) {
	m, now := New(), time.Unix(1_800_000_000, 0)
	m.Set("o", []Rule{rule(t, "| count by n", "n")})
	var rows []logs.Row
	for i := range MaxSeries + 5 {
		rows = append(rows, line(fmt.Sprintf("n=%d", i)))
	}
	m.See(t.Context(), store, rows, now)
	require.Equal(t, State{Series: MaxSeries, Full: true}, m.State(store, "r"))
	require.Len(t, points(m, now), MaxSeries)

	m.Set("o", []Rule{rule(t, "| p50(v)")})
	rows = rows[:0]
	for i := range keepOne * 3 {
		rows = append(rows, line(fmt.Sprintf("v=%d", i)))
	}
	m.See(t.Context(), store, rows, now)
	for _, v := range points(m, now.Add(time.Minute)) {
		require.InDelta(t, keepOne*1.5, v[0], keepOne*0.15, "a sample is close to the truth")
	}
}
