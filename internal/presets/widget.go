package presets

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mihashiradev/kazami/internal/store/metrics"
)

// Splits are the ways to group the series of a widget.
var Splits = []string{"series", "by", "sum", "avg", "max"}

// Widget is a choice of a ready metric in the wizard of widgets.
type Widget struct {
	ID      string `json:"id" enum:"host_cpu,host_mem,host_disk,host_load,host_net,host_gpu,host_up,ctr_cpu,ctr_mem,ctr_mem_limit,ctr_restarts,ctr_up,log_errors,log_levels,svc_rps,svc_5xx,svc_p95"`
	Project string `json:"project" description:"Short name of a project, \"all\" or empty for all"`
	Host    string `json:"host" description:"Name of a host, a variable like $host, \"all\" or empty for all"`
	Split   string `json:"split" enum:"series,by,sum,avg,max" description:"series: as they are; by: group by a label; sum, avg, max: one value"`
	By      string `json:"by" enum:",host,project,container,service,source" description:"The label for the split \"by\""`
	Legend  string `json:"legend" description:"Names of series, like {{host}}"`
}

type widget struct {
	expr string // $filter as in Preset
	// agg joins series where they mean nothing one by one, and in groups.
	agg string
	// fixed means that the query groups its series itself.
	fixed bool
	// grouped makes the whole query for a grouping like " by (job)": a ratio cannot be summed.
	grouped func(by string) string
}

const (
	requests = "http_server_request_duration_seconds"
	code5xx  = `http_response_status_code=~"5.."`
)

var widgets = map[string]widget{
	"host_cpu":  {expr: `host_cpu_usage_percent{$filter}`},
	"host_mem":  {expr: `host_memory_usage_percent{$filter}`},
	"host_disk": {expr: `host_disk_usage_percent{$filter}`},
	"host_load": {expr: `host_load1{$filter} / host_cpu_cores{$filter}`},
	"host_net":  {expr: `sum by (host, project) (rate(host_network_receive_bytes_total{$filter}[$window]))`},
	"host_gpu":  {expr: `host_gpu_usage_percent{$filter}`},
	"host_up":   {expr: `host_up{$filter}`, agg: "sum"},

	"ctr_cpu":       {expr: `container_cpu_usage_percent{$filter}`},
	"ctr_mem":       {expr: `container_memory_rss_bytes{$filter}`},
	"ctr_mem_limit": {expr: `container_memory_rss_bytes{$filter} / container_memory_limit_bytes{$filter} * 100`},
	"ctr_restarts":  {expr: `increase(container_restarts_total{$filter}[1h])`},
	"ctr_up":        {expr: `container_up{$filter}`, agg: "sum"},

	"log_errors": {expr: `rate(log_lines_total{level="error",$filter}[$window])`},
	"log_levels": {expr: `sum by (level) (rate(log_lines_total{$filter}[$window]))`, fixed: true},

	// Names of OpenTelemetry for HTTP servers, as the hub stores them.
	"svc_rps": {grouped: func(by string) string {
		return fmt.Sprintf(`sum%s (rate(%s_count{$filter}[$window]))`, by, requests)
	}},
	"svc_5xx": {grouped: func(by string) string {
		all := fmt.Sprintf(`sum%s (rate(%s_count{$filter}[$window]))`, by, requests)
		return fmt.Sprintf(`(sum%s (rate(%s_count{%s,$filter}[$window])) or %s * 0) / %s * 100`, by, requests, code5xx, all, all)
	}},
	"svc_p95": {grouped: func(by string) string {
		by = strings.TrimSuffix(strings.TrimPrefix(by, " by ("), ")")
		if by != "" {
			by = ", " + by
		}
		return fmt.Sprintf(`histogram_quantile(0.95, sum by (le%s) (rate(%s_bucket{$filter}[$window])))`, by, requests)
	}},
}

// KnownWidget reports whether there is such a metric.
func KnownWidget(id string) bool { _, ok := widgets[id]; return ok }

// Expr makes the query of a widget. $window and variables of the dashboard stay in it.
func (w Widget) Expr() string {
	var filter []string
	if w.Project != "" && w.Project != "all" {
		filter = append(filter, metrics.ProjectLabel+"="+quote(w.Project))
	}
	if w.Host != "" && w.Host != "all" {
		op := "="
		if strings.HasPrefix(w.Host, "$") {
			op = "=~"
		}
		filter = append(filter, metrics.HostLabel+op+quote(w.Host))
	}
	by := w.By
	if by == "service" {
		by = "job" // what programs call service.name
	}
	def, split := widgets[w.ID], w.Split
	if !slices.Contains(Splits, split) || split == "by" && by == "" {
		split = "series"
	}
	expr := def.expr
	switch {
	case def.fixed:
	case def.grouped != nil && split == "by":
		expr = def.grouped(" by (" + by + ")")
	case def.grouped != nil && split == "series":
		expr = def.grouped(" by (job)")
	case def.grouped != nil && split == "max":
		expr = "max(" + def.grouped(" by (job)") + ")"
	case def.grouped != nil:
		expr = def.grouped("")
	case split == "by" && def.agg == "":
		expr = "sum by (" + by + ") (" + expr + ")"
	case split == "by":
		expr = def.agg + " by (" + by + ") (" + expr + ")"
	case split == "series" && def.agg != "":
		expr = def.agg + "(" + expr + ")"
	case split != "series":
		expr = split + "(" + expr + ")"
	}
	return tidy(strings.ReplaceAll(expr, "$filter", strings.Join(filter, ",")))
}

// tidy removes what an empty filter leaves.
func tidy(expr string) string {
	return strings.NewReplacer("{}", "", ",}", "}").Replace(expr)
}

// quote makes a string of PromQL.
func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(s) + `"`
}
