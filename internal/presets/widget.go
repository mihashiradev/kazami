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
	ID      string `json:"id" enum:"host_cpu,host_mem,host_disk,host_load,host_net,host_gpu,host_up,proc_cpu,proc_mem,ctr_cpu,ctr_mem,ctr_mem_limit,ctr_restarts,ctr_up,log_errors,log_levels,svc_rps,svc_5xx,svc_p95"`
	Project string `json:"project" description:"Short name of a project, \"all\" or empty for all"`
	Host    string `json:"host" description:"Name of a host, a variable like $host, \"all\" or empty for all"`
	Split   string `json:"split" enum:"series,by,sum,avg,max" description:"series: as they are; by: group by a label; sum, avg, max: one value"`
	By      string `json:"by" enum:",host,project,container,service,source,process" description:"The label for the split \"by\""`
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

	// What the hub counts from traces.
	spanCalls    = "traces_spanmetrics_calls_total"
	spanDuration = "traces_spanmetrics_duration_seconds"
	spanFailed   = `status_code="STATUS_CODE_ERROR"`
)

// asked is the rate of requests: what services measure themselves, and what the hub has counted from
// traces for the services that do not. The names of metrics have an end like _count.
func asked(own, ownMatch, spans, spansMatch string) string {
	rate := func(name, match string) string {
		if match != "" {
			match += ","
		}
		return "rate(" + name + "{" + match + "$filter}[$window])"
	}
	return rate(own, ownMatch) + " or (" + rate(spans, spansMatch) + " unless on (project, job) " + rate(requests+"_count", "") + ")"
}

var (
	askedAll     = asked(requests+"_count", "", spanCalls, "")
	askedFailed  = asked(requests+"_count", code5xx, spanCalls, spanFailed)
	askedBuckets = asked(requests+"_bucket", "", spanDuration+"_bucket", "")
)

// Requests is the query for the rate of requests by some labels, like "project, job".
func Requests(by, window string) string { return plain("sum by ("+by+") ("+askedAll+")", window) }

// Failed counts the requests that a service has not managed.
func Failed(by, window string) string { return plain("sum by ("+by+") ("+askedFailed+")", window) }

// Latency is the time that 95% of requests fit in.
func Latency(by, window string) string {
	return plain("histogram_quantile(0.95, sum by (le, "+by+") ("+askedBuckets+"))", window)
}

func plain(expr, window string) string {
	return tidy(strings.NewReplacer("$filter", "", "$window", window).Replace(expr))
}

var widgets = map[string]widget{
	"host_cpu":  {expr: `host_cpu_usage_percent{$filter}`},
	"host_mem":  {expr: `host_memory_usage_percent{$filter}`},
	"host_disk": {expr: `host_disk_usage_percent{$filter}`},
	"host_load": {expr: `host_load1{$filter} / host_cpu_cores{$filter}`},
	"host_net":  {expr: `sum by (host, project) (rate(host_network_receive_bytes_total{$filter}[$window]))`},
	"host_gpu":  {expr: `host_gpu_usage_percent{$filter}`},
	"host_up":   {expr: `host_up{$filter}`, agg: "sum"},

	// Agents send only the processes at the top.
	"proc_cpu": {expr: `host_process_cpu_percent{$filter}`},
	"proc_mem": {expr: `host_process_memory_bytes{$filter}`},

	"ctr_cpu":       {expr: `container_cpu_usage_percent{$filter}`},
	"ctr_mem":       {expr: `container_memory_rss_bytes{$filter}`},
	"ctr_mem_limit": {expr: `container_memory_rss_bytes{$filter} / container_memory_limit_bytes{$filter} * 100`},
	"ctr_restarts":  {expr: `increase(container_restarts_total{$filter}[1h])`},
	"ctr_up":        {expr: `container_up{$filter}`, agg: "sum"},

	"log_errors": {expr: `rate(log_lines_total{level="error",$filter}[$window])`},
	"log_levels": {expr: `sum by (level) (rate(log_lines_total{$filter}[$window]))`, fixed: true},

	// Names of OpenTelemetry for HTTP servers, as the hub stores them.
	"svc_rps": {grouped: func(by string) string {
		return "sum" + by + " (" + askedAll + ")"
	}},
	"svc_5xx": {grouped: func(by string) string {
		all := "sum" + by + " (" + askedAll + ")"
		return fmt.Sprintf(`(sum%s (%s) or %s * 0) / %s * 100`, by, askedFailed, all, all)
	}},
	"svc_p95": {grouped: func(by string) string {
		by = strings.TrimSuffix(strings.TrimPrefix(by, " by ("), ")")
		if by != "" {
			by = ", " + by
		}
		return fmt.Sprintf(`histogram_quantile(0.95, sum by (le%s) (%s))`, by, askedBuckets)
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
