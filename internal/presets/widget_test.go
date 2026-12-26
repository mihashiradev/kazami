package presets

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/store/metrics"
)

func TestWidgets(t *testing.T) {
	e := metrics.NewEngine(slog.New(slog.DiscardHandler), 1, 0)
	for id := range widgets {
		for _, split := range append(Splits, "") {
			for _, w := range []Widget{{ID: id, Split: split, By: "host"}, {ID: id, Split: split, Project: "shop", Host: "web-01"}, {ID: id, Split: split, By: "service", Project: "all", Host: `a"b`}} {
				expr := w.Expr()
				_, err := e.Parse(strings.ReplaceAll(expr, "$window", "5m"))
				require.NoError(t, err, "%+v: %s", w, expr)
				require.NotContains(t, expr, "$filter")
			}
		}
	}
	for want, w := range map[string]Widget{
		`host_cpu_usage_percent`:                                   {ID: "host_cpu", Split: "series"},
		`avg(host_cpu_usage_percent{project="shop",host="web"})`:   {ID: "host_cpu", Split: "avg", Project: "shop", Host: "web"},
		`sum by (process) (host_process_memory_bytes{host="web"})`: {ID: "proc_mem", Split: "by", By: "process", Host: "web"},
		`sum by (project) (host_up)`:                               {ID: "host_up", Split: "by", By: "project"},
		`sum(host_up{project="shop"})`:                             {ID: "host_up", Project: "shop"},
		`container_cpu_usage_percent{host=~"$host"}`:               {ID: "ctr_cpu", Host: "$host"},
		`sum(rate(log_lines_total{level="error"}[$window]))`:       {ID: "log_errors", Split: "sum"},
		`sum by (job) (rate(http_server_request_duration_seconds_count[$window]) or (rate(traces_spanmetrics_calls_total[$window]) unless on (project, job) rate(http_server_request_duration_seconds_count[$window])))`: {ID: "svc_rps", Split: "by", By: "service"},
		`sum by (level) (rate(log_lines_total{host="web"}[$window]))`: {ID: "log_levels", Split: "sum", Host: "web"},
	} {
		require.Equal(t, want, w.Expr())
	}
}
