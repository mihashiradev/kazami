// Package presets holds the queries behind the graphs of the UI, so that pages, dashboards and
// alert rules count things in the same way.
package presets

// Preset is a graph.
type Preset struct {
	ID string `json:"id"`
	// Expr has places for values: $filter is a list of matchers such as host="web-01", and $window is
	// a time that is long enough for the step of the graph.
	Expr string `json:"expr" description:"PromQL. $filter stands for matchers like host=\"web-01\", $window for the window of rate"`
	Unit string `json:"unit" enum:"none,percent,bytes,bytes_rate,seconds,celsius,per_sec"`
	// Legend is the label that names a series, empty if there is one series.
	Legend string `json:"legend" description:"The label that names series, empty if there is only one"`
}

// All lists the presets. Ids are used by the UI and by saved dashboards: do not change them.
var All = []Preset{
	{"host_up", `host_up{$filter}`, "none", "host"},
	{"host_cpu", `host_cpu_usage_percent{$filter}`, "percent", "host"},
	{"host_mem", `host_memory_usage_percent{$filter}`, "percent", "host"},
	{"host_disk", `host_disk_usage_percent{$filter}`, "percent", "mount"},
	{"host_load", `host_load1{$filter} / host_cpu_cores{$filter}`, "none", "host"},
	{"host_net", `sum by (host) (rate(host_network_receive_bytes_total{$filter}[$window]))`, "bytes_rate", "host"},

	{"host_cpu_modes", `sum by (mode) (rate(host_cpu_seconds_total{$filter,mode!="idle"}[$window])) / scalar(sum(rate(host_cpu_seconds_total{$filter}[$window]))) * 100`, "percent", "mode"},
	{"host_load_avg", `label_replace(host_load1{$filter}, "minutes", "1", "", "") or label_replace(host_load5{$filter}, "minutes", "5", "", "") or label_replace(host_load15{$filter}, "minutes", "15", "", "")`, "none", "minutes"},
	{"host_mem_kinds", `label_replace(host_memory_apps_bytes{$filter}, "kind", "apps", "", "") or label_replace(host_memory_cached_bytes{$filter}, "kind", "cache", "", "") or label_replace(host_memory_buffers_bytes{$filter}, "kind", "buffers", "", "")`, "bytes", "kind"},
	{"host_swap", `host_swap_used_bytes{$filter}`, "bytes", ""},
	{"host_disk_io", `label_replace(sum(rate(host_disk_read_bytes_total{$filter}[$window])), "way", "read", "", "") or label_replace(sum(rate(host_disk_written_bytes_total{$filter}[$window])), "way", "write", "", "")`, "bytes_rate", "way"},
	{"host_traffic", `label_replace(sum(rate(host_network_receive_bytes_total{$filter}[$window])), "way", "in", "", "") or label_replace(sum(rate(host_network_transmit_bytes_total{$filter}[$window])), "way", "out", "", "")`, "bytes_rate", "way"},
	{"host_tcp", `host_tcp_connections{$filter}`, "none", "state"},
	{"host_temp", `host_temperature_celsius{$filter}`, "celsius", "sensor"},
	{"host_disk_temp", `host_disk_temperature_celsius{$filter}`, "celsius", "device"},
	{"host_fans", `host_fan_rpm{$filter}`, "none", "sensor"},
	{"host_battery", `host_battery_percent{$filter}`, "percent", "battery"},
	{"host_gpu", `host_gpu_usage_percent{$filter}`, "percent", "gpu"},
	{"host_gpu_mem", `host_gpu_memory_used_bytes{$filter}`, "bytes", "gpu"},
	{"host_gpu_temp", `host_gpu_temperature_celsius{$filter}`, "celsius", "gpu"},
	{"host_gpu_power", `host_gpu_power_watts{$filter}`, "none", "gpu"},
	{"host_procs", `host_processes{$filter}`, "none", "state"},

	{"ctr_up", `container_up{$filter}`, "none", "container"},
	{"ctr_cpu", `container_cpu_usage_percent{$filter}`, "percent", "container"},
	{"ctr_mem", `container_memory_rss_bytes{$filter}`, "bytes", "container"},
	{"ctr_mem_limit", `container_memory_rss_bytes{$filter} / container_memory_limit_bytes{$filter} * 100`, "percent", "container"},
	{"ctr_restarts", `increase(container_restarts_total{$filter}[1h])`, "none", "container"},
	{"ctr_traffic", `label_replace(sum(rate(container_network_receive_bytes_total{$filter}[$window])), "way", "in", "", "") or label_replace(sum(rate(container_network_transmit_bytes_total{$filter}[$window])), "way", "out", "", "")`, "bytes_rate", "way"},
	{"ctr_disk_io", `label_replace(sum(rate(container_disk_read_bytes_total{$filter}[$window])), "way", "read", "", "") or label_replace(sum(rate(container_disk_written_bytes_total{$filter}[$window])), "way", "write", "", "")`, "bytes_rate", "way"},

	// Programs send their metrics once a minute, so the window must be longer.
	// A service that measures nothing itself has ok and error instead of codes: the hub counts its traces.
	{"svc_codes", `sum by (code) (label_replace(label_replace(label_replace(` + askedAll + `, "code", "ok", "status_code", "STATUS_CODE_(UNSET|OK)"), "code", "error", "status_code", "STATUS_CODE_ERROR"), "code", "${1}xx", "http_response_status_code", "(.).."))`, "per_sec", "code"},
	{"svc_errors", `(sum(` + askedFailed + `) or sum(` + askedAll + `) * 0) / sum(` + askedAll + `) * 100`, "percent", ""},
	{"svc_latency", `label_replace(histogram_quantile(0.95, sum by (le) (` + askedBuckets + `)), "quantile", "p95", "", "") or label_replace(histogram_quantile(0.5, sum by (le) (` + askedBuckets + `)), "quantile", "p50", "", "")`, "seconds", "quantile"},
	// 100% is one core. Every language has its own names, and a program sends one of them.
	{"svc_cpu", `(sum by (instance) (rate(process_cpu_time_seconds_total{$filter}[$window])) or sum by (instance) (rate(jvm_cpu_time_seconds_total{$filter}[$window])) or sum by (instance) (rate(dotnet_process_cpu_time_seconds_total{$filter}[$window]))) * 100`, "percent", "instance"},
	{"svc_mem", `sum by (instance) (process_memory_usage_bytes{$filter}) or sum by (instance) (jvm_memory_used_bytes{$filter}) or sum by (instance) (go_memory_used_bytes{$filter}) or sum by (instance) (dotnet_process_memory_working_set_bytes{$filter})`, "bytes", "instance"},
}
