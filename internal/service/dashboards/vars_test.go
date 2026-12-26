package dashboards

import (
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/presets"
	"github.com/mihashiradev/kazami/internal/store/metrics"
)

func TestSubstitute(t *testing.T) {
	vars := map[string]string{
		"host": "web-01", "dot": "db.eu", "all": "all", "evil": `x"} or vector(1) or up{host="`, "slash": `a\`, "tick": "a`b", "metric": "host_load1", "time": "10m",
	}
	for _, c := range []struct{ query, want string }{
		{`up{host=~"$host"}`, `up{host=~"web-01"}`},
		{`up{host="$host", x="a"}`, `up{host="web-01", x="a"}`},
		{`up{host=~"$dot"}`, `up{host=~"db\\.eu"}`},
		{`up{host="$dot"}`, `up{host="db.eu"}`},
		{`up{host=~"$all"}`, `up{host=~".*"}`},
		{`up{host = "$all"}`, `up{host =~".*"}`},
		{`up{host!="$all"}`, `up{host!~".*"}`},
		{`up{host=~"$host-.*|x"}`, `up{host=~"web-01-.*|x"}`},
		{`up{host='$evil'}`, `up{host='x"} or vector(1) or up{host="'}`},
		{`up{host="$evil"}`, `up{host="x\"} or vector(1) or up{host=\""}`},
		{`up{host=~"$evil"}`, `up{host=~"x\"\\} or vector\\(1\\) or up\\{host=\""}`},
		{`up{host="$slash"}`, `up{host="a\\"}`},
		{"up{host=~`$dot`}", "up{host=~`db\\.eu`}"},
		{`$metric + rate(x[$time]) + rate(y[$window])`, `host_load1 + rate(x[10m]) + rate(y[300s])`},
		{`label_replace(up, "a", "$1", "b", "(.*)$")`, `label_replace(up, "a", "$1", "b", "(.*)$")`},
		{`up{host="$other"} + $other`, `up{host="$other"} + $other`},
		{"up # it's $host\n+ up{host=\"$host\"}", "up # it's $host\n+ up{host=\"web-01\"}"},
		{`up{a="\"$host"}`, `up{a="\"web-01"}`},
		{`up{a="`, `up{a="`},
	} {
		got, err := substitute(c.query, withPeriod(vars, 5*time.Minute, time.Hour))
		require.NoError(t, err, c.query)
		require.Equal(t, c.want, got)
	}
	for _, query := range []string{`$evil`, `sum by ($dot) (up)`, "up{host=~`$tick`}"} {
		_, err := substitute(query, withPeriod(vars, time.Minute, time.Hour))
		var e *apperr.Error
		require.ErrorAs(t, err, &e, query)
		require.Equal(t, 422, e.Status)
	}
}

// Whatever comes in a variable, a query stays the same query with another value.
func FuzzSubstitute(f *testing.F) {
	for _, v := range []string{"web-01", `"} or up{a="`, `\`, "`", "a\nb", "$host", "'", "#", ".*|x"} {
		f.Add(v)
	}
	e := metrics.NewEngine(slog.New(slog.DiscardHandler), 1, 0)
	f.Fuzz(func(t *testing.T, value string) {
		for _, query := range []string{`up{host="$v"}`, `up{host=~"$v"}`, `up{host!~'$v'}`, "up{host=`$v`}"} {
			text, err := substitute(query, map[string]string{"v": value})
			if err != nil {
				continue
			}
			x, err := e.Parse(text)
			require.NoError(t, err, text)
			sel := x.Selectors()
			require.Len(t, sel, 1, text)
			require.Len(t, sel[0].Matchers, 2, text) // the name and the host
			for _, m := range sel[0].Matchers {
				if m.Name == "host" && value != varAll && value != "" {
					require.Equal(t, query != `up{host!~'$v'}`, m.Matches(value), text)
				}
			}
		}
	})
}

func TestStartersAreValid(t *testing.T) {
	e := metrics.NewEngine(slog.New(slog.DiscardHandler), 1, 0)
	for _, lang := range []i18n.Lang{i18n.RU, i18n.UK, i18n.EN} {
		for _, in := range starters(func(key string) string { return i18n.T(lang, apperr.M("dashboards.starter."+key)) }) {
			raw, err := json.Marshal(in)
			require.NoError(t, err)
			var back DashboardInput
			require.NoError(t, json.Unmarshal(raw, &back))
			require.NoError(t, back.check(), in.Title)
			for _, w := range back.Widgets {
				require.NotContains(t, w.Title, "dashboards.starter")
				queries := w.Data.Queries
				if w.Data.Preset != nil {
					queries = []Query{{Expr: w.Data.Preset.Expr()}}
				}
				for _, q := range queries {
					text, err := substitute(q.Expr, withPeriod(map[string]string{"host": "web-01"}, time.Minute, time.Hour))
					require.NoError(t, err)
					_, err = e.Parse(text)
					require.NoError(t, err, text)
				}
			}
		}
	}
}

func TestMovingIsNotAChange(t *testing.T) {
	a := []Widget{{ID: "a", Title: "A", W: 3, H: 3}, {ID: "b", Title: "B", W: 3, H: 3, Data: Data{Preset: &presets.Widget{ID: "host_cpu"}}}}
	b := []Widget{a[1], a[0]}
	b[0].W = 6
	require.True(t, sameContent(a, b))
	b[0].Title = "C"
	require.False(t, sameContent(a, b))
	require.Equal(t, []string{"C"}, titles(b, a))
}
