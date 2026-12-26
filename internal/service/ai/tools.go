package ai

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/i18n"
	"github.com/mihashiradev/kazami/internal/llm"
	"github.com/mihashiradev/kazami/internal/service/alerts"
	"github.com/mihashiradev/kazami/internal/service/checks"
	"github.com/mihashiradev/kazami/internal/service/hosts"
	"github.com/mihashiradev/kazami/internal/service/telemetry"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// Step is what the model has looked at.
type Step struct {
	Kind string `json:"kind" enum:"metrics,catalog,logs,histogram,count,traces,trace,hosts,host,containers,container,events,alerts,history,checks,clusters,search,chart"`
	Text string `json:"text" description:"The query or the name of what was looked at, may be empty"`
	Link *Link  `json:"link"`
}

const (
	maxResult   = 16_000 // bytes of an answer of a tool
	maxSeries   = 20
	maxPoints   = 60
	maxLines    = 100
	maxCounted  = 100 // groups
	maxLine     = 600
	maxCharts   = 4
	chartLines  = 8
	chartPoints = 120
	minStep     = 15 * time.Second
	maxHosts    = 200
	maxEvents   = 60
	maxNames    = 80
)

// names reads a list that some models write as one string.
type names []string

func (n *names) UnmarshalJSON(raw []byte) error {
	var one string
	if json.Unmarshal(raw, &one) == nil {
		*n = nil
		for _, s := range strings.Split(one, ",") {
			if s = strings.TrimSpace(s); s != "" {
				*n = append(*n, s)
			}
		}
		return nil
	}
	return json.Unmarshal(raw, (*[]string)(n))
}

type obj = map[string]any

func str(text string) obj { return obj{"type": "string", "description": text} }

func list(text string, enum ...string) obj {
	items := obj{"type": "string"}
	if len(enum) > 0 {
		items["enum"] = enum
	}
	return obj{"type": "array", "items": items, "description": text}
}

const timeHelp = `"now", "-30m", "-6h", "-7d" or "2006-01-02 15:04" in the time zone of the person`

var logFilter = obj{
	"query": str(`Words that all have to be in the line, "a phrase", prefix*, -without or /regexp/. Empty means any line`),
	"level": list("Only these levels", "error", "warn", "info", "debug"), "host": list("Names of hosts"),
	"name": list("Names of containers, services and files; journald is the log of a system, also of its kernel"), "project": list("Short names of projects"),
	"from": str("Start: " + timeHelp + ". An hour ago by default"), "to": str("End, now by default"),
}

const countHelp = `A search and steps after |, like: level:error | count by name. The search has words, field:value, field:=value and field:>=500, before | it may be empty. ` +
	`Functions: count, count(field), uniq(field), sum, avg, min, max and p1…p99 of a field with numbers, durations or sizes, up to 5 with commas. Then: by field, field; every 5m or every auto for steps of time; | top 10 field; | sort by avg(took) asc; | limit 20. ` +
	`Usual fields: level, type, project, host, name, message. Others come from JSON and key=value in lines, look at a few lines first to know their names. Examples: | p95(duration_ms), count by path; status:>=500 | count by name every auto`

func with(more obj, base obj) obj {
	for k, v := range base {
		if _, ok := more[k]; !ok {
			more[k] = v
		}
	}
	return more
}

// tool is an ability of the model. All of them only read, with the rights of the person who asks.
type tool struct {
	llm.Tool
	logs bool // needs the permission to send logs
	// traces means that the tool is of no use while the hub does not take traces.
	traces   bool
	checks   bool // it is about checks of addresses
	clusters bool
	run      func(s *Service, ctx context.Context, r *run, args []byte) (string, Step, error)
}

// def makes a tool with typed arguments.
func def[In any](name, text string, properties obj, required []string, fn func(s *Service, ctx context.Context, r *run, in In) (string, Step, error)) tool {
	return tool{
		Tool: llm.Tool{Name: name, Description: text, Properties: properties, Required: required},
		run: func(s *Service, ctx context.Context, r *run, args []byte) (string, Step, error) {
			var in In
			if err := json.Unmarshal(args, &in); err != nil {
				return "", Step{}, fmt.Errorf("the arguments are wrong: %w", err)
			}
			return fn(s, ctx, r, in)
		},
	}
}

func forLogs(t tool) tool {
	t.logs = true
	return t
}

// Spans have queries, addresses and texts of errors inside, just like logs.
func forTraces(t tool) tool {
	t.logs, t.traces = true, true
	return t
}

func forChecks(t tool) tool {
	t.checks = true
	return t
}

func forClusters(t tool) tool {
	t.clusters = true
	return t
}

var tools = []tool{
	def("promql_query", "Evaluates a PromQL query at one moment. Best for present values, tops and counts.",
		obj{"query": str("PromQL"), "time": str("Moment: " + timeHelp + ". Now by default")}, []string{"query"}, (*Service).toolQuery),
	def("promql_range", "Evaluates a PromQL query over a period. Gives min, max, average, last value and up to 60 points of every series.",
		obj{"query": str("PromQL"), "from": str("Start: " + timeHelp), "to": str("End, now by default")}, []string{"query", "from"}, (*Service).toolRange),
	def("find_metrics", "Lists names, types and units of metrics that have data now. Use it when you are not sure of a name.",
		obj{"text": str("A part of the name or of the description, empty for all")}, nil, (*Service).toolMetrics),
	forLogs(def("logs_search", "Finds lines of logs, the newest first, up to 100.",
		with(obj{"limit": obj{"type": "integer", "description": "50 by default"}}, logFilter), nil, (*Service).toolLogs)),
	forLogs(def("logs_histogram", "Counts lines of logs over time by level. Cheap: use it first to see when something began.",
		with(obj{}, logFilter), nil, (*Service).toolHistogram)),
	forLogs(def("logs_count", "Counts lines of logs and numbers in them: tops, sums, averages and percentiles by any field, also over time. Use it instead of reading many lines.",
		with(obj{"query": str(countHelp)}, logFilter), []string{"query"}, (*Service).toolCount)),
	forTraces(def("search_traces", "Finds traces: the ways of requests through services. Shows how long every one took and which services spent the time. Start here for slow or failed requests.",
		obj{
			"service": list("Only these services"), "name": str("The whole name of a span, like GET /cart"),
			"status": obj{"type": "string", "enum": []string{"error", "ok"}, "description": "Only spans that end so"}, "min_ms": obj{"type": "number", "description": "The shortest duration in milliseconds"},
			"query": str(`Conditions about attributes that all have to fit: http.response.status_code:>=500 db.system:postgres* -http.route:/health, exception.type:*. A word alone is a part of the name of a span`),
			"order": obj{"type": "string", "enum": []string{"new", "slow"}, "description": "New ones first by default"}, "project": list("Short names of projects"),
			"from": str("Start: " + timeHelp + ". An hour ago by default"), "to": str("End, now by default"), "limit": obj{"type": "integer", "description": "20 by default, up to 30"},
		}, nil, (*Service).toolTraces)),
	forTraces(def("get_trace", "Tells one trace as a tree of spans with their own time, errors and attributes. Lines of logs may have its id in the field trace_id.",
		obj{"id": str("Id of the trace, 32 hexadecimal digits")}, []string{"id"}, (*Service).toolTrace)),
	def("list_hosts", "Lists hosts with their state, load and problems.", obj{}, nil, (*Service).toolHosts),
	def("get_host", "Describes a host: hardware, system, addresses, agent, present load, and its containers.",
		obj{"host": str("Name of the host")}, []string{"host"}, (*Service).toolHost),
	def("top_processes", "Tells which programs took the processor and the memory of a host in a period: name, how many of them, container or unit of systemd. Use it to find who made a spike: give the time of the spike.",
		obj{
			"host": str("Name of the host"), "container": str("Only processes of this container"),
			"from": str("Start: " + timeHelp + ". Five minutes ago by default"), "to": str("End, now by default"),
		}, []string{"host"}, (*Service).toolProcesses),
	def("list_containers", "Lists containers with their state, restarts and load.",
		obj{"host": str("Name of a host, empty for all"), "failing": obj{"type": "boolean", "description": "Only those with problems"}}, nil, (*Service).toolContainers),
	def("get_container", "Describes a container: state, exit code, whether memory ran out, restarts, limits, image, ports.",
		obj{"host": str("Name of the host"), "name": str("Name of the container")}, []string{"host", "name"}, (*Service).toolContainer),
	def("container_events", "Lists what has happened to a container: starts, failures with exit codes, lack of memory, health. Use it for every question about restarts.",
		obj{"host": str("Name of the host"), "name": str("Name of the container")}, []string{"host", "name"}, (*Service).toolEvents),
	def("list_alerts", "Lists alerts that are on now.", obj{}, nil, (*Service).toolAlerts),
	def("alert_history", "Lists when alerts fired and ended, and what people did about them.",
		obj{"from": str("Start: " + timeHelp + ". A day ago by default")}, nil, (*Service).toolHistory),
	forChecks(def("list_checks", "Lists sites, ports and other addresses that Kazami asks whether they answer: state, reason of a failure, response time, availability over 30 days, end of the certificate.",
		obj{"failing": obj{"type": "boolean", "description": "Only those that do not answer"}}, nil, (*Service).toolChecks)),
	forClusters(def("get_clusters", "Tells the state of clusters, Docker Swarm and Kubernetes: machines, services with the running and the needed number of containers, why something does not start, stuck updates, jobs, volumes and last events. Start here for every question about a cluster, a pod or a namespace.",
		obj{"cluster": str("Name of a cluster, empty for all"), "namespace": str("Only services and volumes of this namespace or stack")}, nil, (*Service).toolClusters)),
	def("search", "Finds hosts, containers, services, checks, dashboards and projects by a part of the name. Use it when you do not know on which host something runs.",
		obj{"text": str("At least two letters")}, []string{"text"}, (*Service).toolSearch),
	def(makeChart, "Shows a chart to the person above your answer. You get only a summary of it. Use it for one or two charts that prove the main point.",
		obj{
			"title": str("Short title in the language of the person"), "query": str("PromQL"), "legend": str("Names of lines, like {{host}}"),
			"from": str("Start: " + timeHelp), "to": str("End, now by default"),
			"threshold": obj{"type": "number", "description": "A limit to draw, in the units of the query"}, "threshold_label": str("Its name in the language of the person"),
		}, []string{"title", "query", "from"}, (*Service).toolChart),
}

// toolsFor lists the tools that the settings allow.
func toolsFor(sendLogs, traces, checks, clusters bool) (out []llm.Tool) {
	for _, t := range tools {
		if (sendLogs || !t.logs) && (traces || !t.traces) && (checks || !t.checks) && (clusters || !t.clusters) {
			out = append(out, t.Tool)
		}
	}
	return out
}

// use runs a tool. Whatever goes wrong is an answer too: the model can try another way.
func (s *Service) use(ctx context.Context, r *run, call llm.Call) llm.Result {
	out := llm.Result{ID: call.ID, Name: call.Name}
	i := slices.IndexFunc(tools, func(t tool) bool { return t.Name == call.Name })
	if i < 0 || tools[i].logs && !r.setup.settings.SendLogs || tools[i].checks && !s.Checks.On() || tools[i].clusters && !s.Clusters.On() {
		out.Text, out.Error = "there is no such tool", true
		return out
	}
	text, step, err := tools[i].run(s, ctx, r, []byte(r.mask.show(string(call.Args))))
	if step.Kind != "" {
		r.change(func(m *Message) { m.Steps = append(m.Steps, step) })
	}
	if err != nil {
		text, out.Error = s.explain(ctx, call.Name, err), true
	}
	out.Text = r.mask.hide(clip(text, maxResult))
	return out
}

// explain says in words what is wrong with a use of a tool.
func (s *Service) explain(ctx context.Context, name string, err error) string {
	var known *apperr.Error
	if !errors.As(err, &known) {
		var bad badTime
		if errors.As(err, &bad) || strings.HasPrefix(err.Error(), "the arguments are wrong") {
			return err.Error()
		}
		if ctx.Err() == nil {
			s.Log.WarnContext(ctx, "a tool of Kazami AI failed", "tool", name, "error", err)
		}
		return "it did not work because of an error of the hub"
	}
	if known.Permission != "" {
		return "the person who asks may not read this (" + known.Permission + ")"
	}
	text := i18n.T(i18n.EN, known.Message)
	for field, m := range known.Fields {
		text += "; " + field + ": " + i18n.T(i18n.EN, m)
	}
	return text
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "… (cut)"
}

func short(v float64) string {
	switch a := math.Abs(v); {
	case math.IsNaN(v) || math.IsInf(v, 0) || a >= 1e15:
		return strconv.FormatFloat(v, 'g', 4, 64)
	case v == math.Trunc(v) || a >= 1e4:
		return strconv.FormatFloat(v, 'f', 0, 64)
	case a >= 100:
		return strconv.FormatFloat(v, 'f', 1, 64)
	case a >= 1:
		return strconv.FormatFloat(v, 'f', 2, 64)
	}
	return strconv.FormatFloat(v, 'g', 3, 64)
}

func labels(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		if k != "__name__" {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for i, k := range keys {
		keys[i] = k + "=" + strconv.Quote(m[k])
	}
	return m["__name__"] + "{" + strings.Join(keys, ", ") + "}"
}

// value reads a pair of time and value.
func value(pair []any) (at int64, v float64) {
	if len(pair) != 2 {
		return 0, math.NaN()
	}
	t, _ := pair[0].(float64)
	text, _ := pair[1].(string)
	v, err := strconv.ParseFloat(text, 64)
	if err != nil {
		v = math.NaN()
	}
	return int64(math.Round(t * 1000)), v
}

func notes(b *strings.Builder, warnings []telemetry.Warning) {
	for _, w := range warnings {
		switch w.Code {
		case telemetry.NoMatch:
			fmt.Fprintf(b, "Note: nothing sends %s\n", w.Detail)
		case telemetry.WindowSmall:
			b.WriteString("Note: the window of rate is too small, use at least [2m]\n")
		case telemetry.ProjectUnavailable:
			fmt.Fprintf(b, "Note: the data of the project %s cannot be read now\n", w.Detail)
		case telemetry.DiskFull:
			b.WriteString("Note: the disk of the hub is full, new logs and traces are not stored\n")
		}
	}
}

func unix(t time.Time) string { return strconv.FormatFloat(float64(t.UnixMilli())/1000, 'f', 3, 64) }

const stamp = "2006-01-02 15:04:05"

func (r *run) at(t time.Time) string { return t.In(r.links.loc).Format(stamp) }

func (s *Service) toolQuery(ctx context.Context, r *run, in struct{ Query, Time string }) (string, Step, error) {
	step := Step{Kind: "metrics", Text: in.Query, Link: metricsLink(in.Query, time.Time{}, time.Time{})}
	at, err := r.links.when(in.Time, r.links.now)
	if err != nil {
		return "", step, err
	}
	a, err := s.o.Telemetry.Instant(ctx, r.m, in.Query, unix(at))
	if err != nil {
		return "", step, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "At %s, unit: %s, series: %d\n", r.at(at), a.Kazami.Unit, len(a.Data.Result))
	for i, row := range a.Data.Result {
		if i == 50 {
			fmt.Fprintf(&b, "… and %d more, narrow the query or use topk\n", len(a.Data.Result)-i)
			break
		}
		_, v := value(row.Value)
		fmt.Fprintf(&b, "%s %s\n", labels(row.Metric), short(v))
	}
	notes(&b, a.Kazami.Warnings)
	return b.String(), step, nil
}

// span reads a period.
func (r *run) span(from, to string, ago time.Duration) (start, end time.Time, err error) {
	if end, err = r.links.when(to, r.links.now); err != nil {
		return start, end, err
	}
	if start, err = r.links.when(from, end.Add(-ago)); err == nil && !start.Before(end) {
		err = badTime(from)
	}
	return start, end, err
}

func stepOf(from, to time.Time, points int) time.Duration {
	return max(minStep, (to.Sub(from)/time.Duration(points) + time.Second - 1).Truncate(time.Second))
}

func (s *Service) toolRange(ctx context.Context, r *run, in struct{ Query, From, To string }) (string, Step, error) {
	from, to, err := r.span(in.From, in.To, time.Hour)
	step := Step{Kind: "metrics", Text: in.Query, Link: metricsLink(in.Query, from, to)}
	if err != nil {
		return "", step, err
	}
	every := stepOf(from, to, maxPoints)
	a, err := s.o.Telemetry.Range(ctx, r.m, in.Query, unix(from), unix(to), every.String())
	if err != nil {
		return "", step, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "From %s to %s, a point every %s, unit: %s, series: %d. \"-\" means no data. Peaks between points are not seen: max_over_time finds them.\n", r.at(from), r.at(to), every, a.Kazami.Unit, len(a.Data.Result))
	for i, row := range a.Data.Result {
		if i == maxSeries {
			fmt.Fprintf(&b, "… and %d more, narrow the query or use topk\n", len(a.Data.Result)-i)
			break
		}
		values, sum := grid(row.Values, from, every, int(to.Sub(from)/every)+1), summary(row.Values)
		fmt.Fprintf(&b, "%s min %s, max %s at %s, avg %s, last %s\n ", labels(row.Metric), short(sum.min), short(sum.max), r.at(time.UnixMilli(sum.maxAt)), short(sum.avg), short(sum.last))
		for _, v := range values {
			if v == nil {
				b.WriteString(" -")
			} else {
				b.WriteString(" " + short(*v))
			}
		}
		b.WriteString("\n")
	}
	notes(&b, a.Kazami.Warnings)
	return b.String(), step, nil
}

type stats struct {
	min, max, avg, last float64
	maxAt               int64
}

func summary(pairs [][]any) stats {
	out, sum, n := stats{min: math.NaN(), max: math.NaN(), avg: math.NaN(), last: math.NaN()}, 0.0, 0
	for _, p := range pairs {
		at, v := value(p)
		if math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		if n == 0 || v < out.min {
			out.min = v
		}
		if n == 0 || v > out.max {
			out.max, out.maxAt = v, at
		}
		out.last, sum, n = v, sum+v, n+1
	}
	if n > 0 {
		out.avg = sum / float64(n)
	}
	return out
}

// grid puts the points of a series on their places, so that gaps are seen.
func grid(pairs [][]any, from time.Time, step time.Duration, n int) []*float64 {
	out := make([]*float64, n)
	for _, p := range pairs {
		at, v := value(p)
		i := int(math.Round(float64(at-from.UnixMilli()) / float64(step.Milliseconds())))
		if i >= 0 && i < n && !math.IsNaN(v) && !math.IsInf(v, 0) {
			out[i] = &v
		}
	}
	return out
}

func (s *Service) toolMetrics(ctx context.Context, r *run, in struct{ Text string }) (string, Step, error) {
	step := Step{Kind: "catalog", Text: in.Text, Link: &Link{Path: "/metrics"}}
	all, _, err := s.o.Telemetry.Catalog(ctx, r.m, telemetry.List{})
	if err != nil {
		return "", step, err
	}
	var b strings.Builder
	n, text := 0, strings.ToLower(in.Text)
	for _, m := range all {
		if !strings.Contains(strings.ToLower(m.Name+" "+m.Help), text) {
			continue
		}
		if n++; n <= maxNames {
			fmt.Fprintf(&b, "%s (%s, unit: %s) %s\n", m.Name, m.Type, m.Unit, clip(m.Help, 120))
		}
	}
	if n > maxNames {
		fmt.Fprintf(&b, "… and %d more\n", n-maxNames)
	}
	return fmt.Sprintf("Metrics: %d\n%s", n, b.String()), step, nil
}

type logArgs struct {
	Query                      string
	Level, Host, Name, Project names
	From, To                   string
	Limit                      int
}

func (r *run) logQuery(in logArgs, kind string) (telemetry.LogQuery, Step, error) {
	step := Step{Kind: kind, Link: &Link{Path: "/logs", Query: map[string]string{}}}
	var text []string
	for _, f := range []struct {
		name   string
		values names
	}{{"level", in.Level}, {"host", in.Host}, {"name", in.Name}, {"project", in.Project}} {
		if len(f.values) > 0 {
			step.Link.Query[f.name] = strings.Join(f.values, ",")
			text = append(text, strings.Join(f.values, ", "))
		}
	}
	if in.Query != "" {
		step.Link.Query["q"] = in.Query
		text = append(text, in.Query)
	}
	step.Text = strings.Join(text, " · ")
	from, to, err := r.span(in.From, in.To, time.Hour)
	step.Link.Query["from"], step.Link.Query["to"] = strconv.FormatInt(from.UnixMilli(), 10), strconv.FormatInt(to.UnixMilli(), 10)
	return telemetry.LogQuery{Query: in.Query, Level: in.Level, Host: in.Host, Name: in.Name, Project: in.Project, From: from, To: to}, step, err
}

func (s *Service) toolLogs(ctx context.Context, r *run, in logArgs) (string, Step, error) {
	q, step, err := r.logQuery(in, "logs")
	if err != nil {
		return "", step, err
	}
	limit := 50
	if in.Limit > 0 {
		limit = min(in.Limit, maxLines)
	}
	page, err := s.o.Telemetry.SearchLogs(ctx, r.m, q, limit)
	if err != nil {
		return "", step, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "From %s to %s, lines: %d, the newest first\n", r.at(q.From), r.at(q.To), len(page.Lines))
	for _, l := range page.Lines {
		where := l.Name
		if l.Host != "" {
			where = l.Host + "/" + l.Name
		}
		fmt.Fprintf(&b, "%s %s %s: %s\n", r.at(l.Time), strings.ToUpper(l.Level), where, clip(strings.Join(strings.Fields(l.Message), " "), maxLine))
	}
	if page.Next != nil {
		fmt.Fprintf(&b, "There are older lines too: for them set to=%q\n", r.at(*page.Next))
	}
	notes(&b, page.Warnings)
	return b.String(), step, nil
}

func (s *Service) toolHistogram(ctx context.Context, r *run, in logArgs) (string, Step, error) {
	q, step, err := r.logQuery(in, "histogram")
	if err != nil {
		return "", step, err
	}
	h, err := s.o.Telemetry.LogHistogram(ctx, r.m, q, 30)
	if err != nil {
		return "", step, err
	}
	var b strings.Builder
	var total [4]int64
	for i, c := range h.Counts {
		if c == [4]int64{} {
			continue
		}
		for k := range c {
			total[k] += c[k]
		}
		fmt.Fprintf(&b, "%s %d %d %d %d\n", r.at(h.From.Add(time.Duration(i)*time.Duration(h.StepMs)*time.Millisecond)), c[0], c[1], c[2], c[3])
	}
	return fmt.Sprintf("From %s to %s, step %s. In total: %d errors, %d warnings, %d info, %d debug.\nStart of the step, errors, warnings, info, debug (empty steps are left out):\n%s",
		r.at(q.From), r.at(q.To), time.Duration(h.StepMs)*time.Millisecond, total[0], total[1], total[2], total[3], b.String()), step, nil
}

func (s *Service) toolCount(ctx context.Context, r *run, in logArgs) (string, Step, error) {
	q, step, err := r.logQuery(in, "count")
	if err != nil {
		return "", step, err
	}
	_, east := q.To.In(r.links.loc).Zone() // days begin at the midnight of the person
	found, err := s.o.Telemetry.LogStats(ctx, r.m, q, east/60)
	if err != nil {
		return "", step, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "From %s to %s, groups: %d\n", r.at(q.From), r.at(q.To), len(found.Groups))
	columns := slices.Clone(found.By)
	for _, f := range found.Functions {
		name := f.Name
		if f.Unit != "none" {
			name += ", " + f.Unit
		}
		columns = append(columns, name)
	}
	if found.StepMs == 0 {
		b.WriteString(strings.Join(columns, " | ") + "\n")
	}
	for i, g := range found.Groups {
		if i == maxCounted {
			fmt.Fprintf(&b, "… and %d more groups\n", len(found.Groups)-i)
			break
		}
		cells := make([]string, len(g.By))
		for k, v := range g.By {
			cells[k] = clip(strings.Join(strings.Fields(v), " "), 120)
		}
		if found.StepMs == 0 {
			for _, v := range g.Values {
				cells = append(cells, opt(v[0], ""))
			}
			b.WriteString(strings.Join(cells, " | ") + "\n")
			continue
		}
		for k, values := range g.Values {
			fmt.Fprintf(&b, "%s %s every %s:", strings.Join(cells, " | "), columns[len(g.By)+k], time.Duration(found.StepMs)*time.Millisecond)
			for n, v := range values[:min(len(values), 2*maxPoints)] {
				if v != nil && *v != 0 {
					fmt.Fprintf(&b, " %s=%s", r.at(found.From.Add(time.Duration(int64(n)*found.StepMs)*time.Millisecond)), short(*v))
				}
			}
			b.WriteString("\n")
		}
	}
	if found.StepMs > 0 {
		b.WriteString("Steps with zero or without values are left out.\n")
	}
	if found.More {
		b.WriteString("There are more groups, these are the first ones.\n")
	}
	notes(&b, found.Warnings)
	return b.String(), step, nil
}

func opt(v *float64, unit string) string {
	if v == nil {
		return "?"
	}
	return short(*v) + unit
}

func megabytes(v *float64) string {
	if v == nil {
		return "?"
	}
	return short(*v/(1<<20)) + " MiB"
}

func hostLine(r *run, h hosts.Host) string {
	var b strings.Builder
	state := "online"
	if !h.Online {
		state = "OFFLINE since " + r.at(h.LastSeenAt)
	}
	fmt.Fprintf(&b, "%s: %s, CPU %s, memory %s, disk %s, load %s of %d cores, containers %d/%d running, %d failing", h.Name, state,
		opt(h.Metrics.CPU, "%"), opt(h.Metrics.Memory, "%"), opt(h.Metrics.Disk, "%"), opt(h.Metrics.Load, ""), h.CPUCores,
		h.Containers.Running, h.Containers.Total, h.Containers.Failing)
	if h.Project != nil {
		b.WriteString(", project " + *h.Project)
	}
	for _, p := range h.Problems {
		fmt.Fprintf(&b, ", problem of the agent: %s %s", p.Code, p.Detail)
	}
	return b.String()
}

func (s *Service) toolHosts(ctx context.Context, r *run, _ struct{}) (string, Step, error) {
	step := Step{Kind: "hosts", Link: &Link{Path: "/hosts"}}
	all, err := s.o.Hosts.List(ctx, r.m)
	if err != nil {
		return "", step, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Hosts: %d\n", len(all))
	for i, h := range all {
		if i == maxHosts {
			fmt.Fprintf(&b, "… and %d more\n", len(all)-i)
			break
		}
		b.WriteString(hostLine(r, h) + "\n")
	}
	return b.String(), step, nil
}

func containerLine(r *run, c hosts.Container) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s/%s: %s, CPU %s, memory %s of %s, restarts in the last hour: %d", c.Host, c.Name, c.State,
		opt(c.Metrics.CPU, "%"), megabytes(c.Metrics.Memory), megabytes(c.Metrics.MemoryLimit), c.Restarts)
	if c.State == hosts.StateExited || c.State == hosts.StateRestarting {
		fmt.Fprintf(&b, ", exit code %d", c.ExitCode)
	}
	if c.OOMKilled {
		b.WriteString(", killed for lack of memory")
	}
	if c.FinishedAt != nil && c.State != hosts.StateOK {
		b.WriteString(", ended at " + r.at(*c.FinishedAt))
	}
	if c.RemovedAt != nil {
		b.WriteString(", removed")
	}
	return b.String()
}

func failing(c hosts.Container) bool {
	return c.State == hosts.StateUnhealthy || c.State == hosts.StateRestarting || c.State == hosts.StateExited || c.Restarts > 0
}

func (s *Service) toolContainers(ctx context.Context, r *run, in struct {
	Host    string
	Failing bool
},
) (string, Step, error) {
	step := Step{Kind: "containers", Text: in.Host, Link: &Link{Path: "/containers"}}
	if in.Host != "" {
		step.Link = hostLink(in.Host)
	}
	all, err := s.o.Hosts.Containers(ctx, r.m, in.Host)
	if err != nil {
		return "", step, err
	}
	total := len(all)
	if in.Failing {
		all = slices.DeleteFunc(all, func(c hosts.Container) bool { return !failing(c) })
	}
	// Those with problems must not fall behind the cut.
	slices.SortStableFunc(all, func(a, b hosts.Container) int { return cmp.Compare(order(a), order(b)) })
	var b strings.Builder
	fmt.Fprintf(&b, "Containers: %d of %d\n", len(all), total)
	for i, c := range all {
		if i == maxHosts {
			fmt.Fprintf(&b, "… and %d more, ask about one host\n", len(all)-i)
			break
		}
		b.WriteString(containerLine(r, c) + "\n")
	}
	return b.String(), step, nil
}

func order(c hosts.Container) int {
	if failing(c) {
		return 0
	}
	return 1
}

var reUTC = regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?Z`)

// describe writes a thing as JSON with local times.
func (r *run) describe(v any) (string, error) {
	raw, err := json.Marshal(v)
	return reUTC.ReplaceAllStringFunc(string(raw), func(text string) string {
		t, err := time.Parse(time.RFC3339, text)
		if err != nil {
			return text
		}
		return r.at(t)
	}), err
}

func (s *Service) toolHost(ctx context.Context, r *run, in struct{ Host string }) (string, Step, error) {
	step := Step{Kind: "host", Text: in.Host, Link: hostLink(in.Host)}
	h, err := s.o.Hosts.Get(ctx, r.m, in.Host)
	if err != nil {
		return "", step, err
	}
	text, err := r.describe(h)
	if err != nil {
		return "", step, err
	}
	own, _, err := s.toolContainers(ctx, r, struct {
		Host    string
		Failing bool
	}{Host: h.Name})
	return text + "\n" + own, step, err
}

func (s *Service) toolProcesses(ctx context.Context, r *run, in struct{ Host, Container, From, To string }) (string, Step, error) {
	step := Step{Kind: "host", Text: in.Host, Link: hostLink(in.Host)}
	if in.Container != "" {
		step = Step{Kind: "container", Text: in.Host + "/" + in.Container, Link: containerLink(in.Host, in.Container)}
	}
	to, err := r.links.when(in.To, r.links.now)
	if err != nil {
		return "", step, err
	}
	from, err := r.links.when(in.From, to.Add(-5*time.Minute))
	if err != nil {
		return "", step, err
	}
	p, err := s.o.Hosts.Processes(ctx, r.m, in.Host, in.Container, from, to)
	if err != nil {
		return "", step, err
	}
	switch p.State {
	case "":
		return "The agent on this host is too old to know its processes, it has to be updated", step, nil
	case agentproto.ProcessesOff:
		return "The owner of this machine has turned processes off (KAZAMI_PROCESSES=off)", step, nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Processes from %s to %s. cpu is the average over this time, 100%% is one core; memory is the most. Only noticeable ones are known\n", r.at(p.From), r.at(p.To))
	for _, l := range p.Items {
		fmt.Fprintf(&b, "%s x%d", l.Process, l.Count)
		if l.Container != "" {
			fmt.Fprintf(&b, " container=%s", l.Container)
		} else if l.Service != "" {
			fmt.Fprintf(&b, " unit=%s", l.Service)
		}
		fmt.Fprintf(&b, " cpu=%s%% (max %s%%) memory=%s MB", short(l.CPU), short(l.CPUMax), short(l.Memory/(1<<20)))
		if l.Read != nil && l.Write != nil {
			fmt.Fprintf(&b, " read=%s MB/s write=%s MB/s", short(*l.Read/(1<<20)), short(*l.Write/(1<<20)))
		}
		if l.Command != "" && r.setup.settings.SendLogs { // arguments are as private as logs
			fmt.Fprintf(&b, " command: %s", l.Command)
		}
		b.WriteString("\n")
	}
	if len(p.Items) == 0 {
		b.WriteString("Nothing noticeable, or the agent did not collect processes then\n")
	}
	return b.String(), step, nil
}

type containerArgs struct{ Host, Name string }

func (s *Service) toolContainer(ctx context.Context, r *run, in containerArgs) (string, Step, error) {
	step := Step{Kind: "container", Text: in.Host + "/" + in.Name, Link: containerLink(in.Host, in.Name)}
	c, err := s.o.Hosts.Container(ctx, r.m, in.Host, in.Name)
	if err != nil {
		return "", step, err
	}
	if !r.setup.settings.SendLogs {
		c.LastLine = ""
	}
	text, err := r.describe(c)
	if c.Status == "running" {
		text = "It is running, so exitCode and oomKilled say nothing about earlier failures: container_events lists them.\n" + text
	}
	return text, step, err
}

func (s *Service) toolEvents(ctx context.Context, r *run, in containerArgs) (string, Step, error) {
	step := Step{Kind: "events", Text: in.Host + "/" + in.Name, Link: containerLink(in.Host, in.Name)}
	all, err := s.o.Hosts.Events(ctx, r.m, in.Host, in.Name)
	if err != nil {
		return "", step, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Events of the last 30 days: %d, the newest first\n", len(all))
	for i, e := range all {
		if i == maxEvents {
			fmt.Fprintf(&b, "… and %d older ones\n", len(all)-i)
			break
		}
		fmt.Fprintf(&b, "%s %s", r.at(e.At), e.Kind)
		if e.Times > 1 {
			fmt.Fprintf(&b, " ×%d in a row", e.Times)
		}
		failed := e.Kind == "die" || e.Kind == "oom" || e.Kind == "restart"
		if failed {
			fmt.Fprintf(&b, ", exit code %d", e.ExitCode)
		}
		// The detail of a failure is the last line of its log.
		if e.Detail != "" && (!failed || r.setup.settings.SendLogs) {
			b.WriteString(", " + clip(e.Detail, maxLine))
		}
		b.WriteString("\n")
	}
	return b.String(), step, nil
}

// fill puts labels into the text of a rule.
func fill(text string, labels map[string]string, v string) string {
	pairs := []string{"{{value}}", v}
	for k, l := range labels {
		pairs = append(pairs, "{{"+k+"}}", l)
	}
	return strings.NewReplacer(pairs...).Replace(text)
}

func (s *Service) toolAlerts(ctx context.Context, r *run, _ struct{}) (string, Step, error) {
	step := Step{Kind: "alerts", Link: &Link{Path: "/alerts"}}
	all, err := s.o.Alerts.Active(ctx, r.m)
	if err != nil {
		return "", step, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Alerts: %d\n", len(all))
	for i, a := range all {
		if i == maxHosts {
			fmt.Fprintf(&b, "… and %d more\n", len(all)-i)
			break
		}
		fmt.Fprintf(&b, "[%s, %s] %s %s, value %s (%s), since %s: %s", a.Severity, a.Status, a.Name, labels(a.Labels), short(a.Value), a.Unit, r.at(a.Since), fill(a.Summary, a.Labels, short(a.Value)))
		if c := a.Cause; c != nil {
			fmt.Fprintf(&b, ", reason when it fired: %s", c.Reason)
			if c.Code != 0 {
				fmt.Fprintf(&b, ", exit code %d", c.Code)
			}
			if c.Detail != "" {
				b.WriteString(", " + c.Detail)
			}
			if c.Line != "" && r.setup.settings.SendLogs {
				b.WriteString(", the last line was: " + clip(c.Line, maxLine))
			}
		}
		if a.Ack != nil {
			fmt.Fprintf(&b, " (somebody works on it: %s)", a.Ack.Note)
		}
		b.WriteString("\n")
	}
	return b.String(), step, nil
}

func (s *Service) toolChecks(ctx context.Context, r *run, in struct{ Failing bool }) (string, Step, error) {
	step := Step{Kind: "checks", Link: &Link{Path: "/checks"}}
	all, err := s.o.Checks.List(ctx, r.m)
	if err != nil {
		return "", step, err
	}
	if in.Failing {
		all = slices.DeleteFunc(all, func(c checks.Check) bool { return c.State != checks.Down })
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Checks: %d\n", len(all))
	for i, c := range all {
		if i == maxHosts {
			fmt.Fprintf(&b, "… and %d more\n", len(all)-i)
			break
		}
		from := "the hub"
		if c.Host != "" {
			from = "host " + c.Host
		}
		fmt.Fprintf(&b, "[%s] %s: %s %s, asked by %s every %ds", c.State, c.Name, c.Kind, c.Target, from, c.IntervalS)
		switch c.State {
		case checks.Up:
			fmt.Fprintf(&b, ", answers in %s ms", short(c.Ms))
		case checks.Down:
			fmt.Fprintf(&b, ", failure %s", strings.TrimSpace(c.Code+" "+c.Detail))
			if c.Since != nil {
				fmt.Fprintf(&b, " since %s", r.at(*c.Since))
			}
		}
		var good, total int64
		for _, d := range c.Days {
			good, total = good+d.Good, total+d.Total
		}
		if total > 0 {
			fmt.Fprintf(&b, ", available %.2f%% over 30 days", 100*float64(good)/float64(total))
		}
		if c.Cert != nil {
			fmt.Fprintf(&b, ", certificate until %s", r.at(c.Cert.To))
		}
		b.WriteString("\n")
	}
	return b.String(), step, nil
}

func (s *Service) toolHistory(ctx context.Context, r *run, in struct{ From string }) (string, Step, error) {
	step := Step{Kind: "history", Link: &Link{Path: "/alerts", Query: map[string]string{"tab": "history"}}}
	from, _, err := r.span(in.From, "", 24*time.Hour)
	if err != nil {
		return "", step, err
	}
	page, err := s.o.Alerts.Events(ctx, r.m, alerts.EventFilter{Limit: 100})
	if err != nil {
		return "", step, err
	}
	rules, err := s.o.Alerts.Rules(ctx, r.m)
	if err != nil {
		return "", step, err
	}
	names := map[string]string{}
	for _, rule := range rules {
		names[rule.ID] = rule.Name
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Since %s, the newest first\n", r.at(from))
	for _, e := range page.Items {
		if e.At.Before(from) {
			break
		}
		fmt.Fprintf(&b, "%s %s: %s %s", r.at(e.At), e.Kind, cmp.Or(names[e.Rule], "a deleted rule"), labels(e.Labels))
		if e.Value != nil {
			fmt.Fprintf(&b, ", value %s (%s)", short(*e.Value), e.Unit)
		}
		if e.Note != "" {
			b.WriteString(", note: " + e.Note)
		}
		b.WriteString("\n")
	}
	return b.String(), step, nil
}

func (s *Service) toolSearch(ctx context.Context, r *run, in struct{ Text string }) (string, Step, error) {
	step := Step{Kind: "search", Text: in.Text}
	items, err := s.o.Search.Find(ctx, r.who, r.m, in.Text, 20)
	if err != nil {
		return "", step, err
	}
	var b strings.Builder
	n := 0
	for _, i := range items {
		if i.Kind == "user" { // people are nobody's business
			continue
		}
		n++
		fmt.Fprintf(&b, "%s %s", i.Kind, i.Title)
		if i.Host != "" {
			b.WriteString(" on host " + i.Host)
		}
		if i.State != "" {
			b.WriteString(", state " + i.State)
		}
		if i.Detail != "" {
			b.WriteString(", " + i.Detail)
		}
		b.WriteString("\n")
	}
	return fmt.Sprintf("Found: %d\n%s", n, b.String()), step, nil
}

var rePlace = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)

// title names a line of a chart: by the template or by the labels that differ.
func title(legend string, metric map[string]string, differ []string) string {
	if legend != "" {
		return rePlace.ReplaceAllStringFunc(legend, func(p string) string { return metric[rePlace.FindStringSubmatch(p)[1]] })
	}
	var parts []string
	for _, k := range differ {
		if v := metric[k]; v != "" {
			parts = append(parts, v)
		}
	}
	return cmp.Or(strings.Join(parts, " · "), metric["host"], metric["__name__"], "—")
}

func differing(rows []telemetry.Row) (out []string) {
	seen := map[string]map[string]bool{}
	for _, r := range rows {
		for k := range r.Metric {
			seen[k] = map[string]bool{}
		}
	}
	for k, values := range seen {
		for _, r := range rows {
			values[r.Metric[k]] = true
		}
		if len(values) > 1 {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

func (s *Service) toolChart(ctx context.Context, r *run, in struct {
	Title, Query, Legend, From, To string
	Threshold                      *float64
	Label                          string `json:"threshold_label"`
},
) (string, Step, error) {
	from, to, err := r.span(in.From, in.To, time.Hour)
	step := Step{Kind: "chart", Text: in.Title, Link: metricsLink(in.Query, from, to)}
	if err != nil {
		return "", step, err
	}
	if len(r.charts) >= maxCharts {
		return "There are enough charts, now write the answer.", Step{}, nil
	}
	every := stepOf(from, to, chartPoints)
	a, err := s.o.Telemetry.Range(ctx, r.m, in.Query, unix(from), unix(to), every.String())
	if err != nil {
		return "", step, err
	}
	rows := a.Data.Result
	if len(rows) == 0 {
		var b strings.Builder
		b.WriteString("There is no data, so the chart is not shown.\n")
		notes(&b, a.Kazami.Warnings)
		return b.String(), step, nil
	}
	c := Chart{
		Title: in.Title, Query: in.Query, Legend: in.Legend, Unit: a.Kazami.Unit, From: from.UTC(), StepMs: every.Milliseconds(),
		Threshold: in.Threshold, ThresholdLabel: in.Label,
	}
	var b strings.Builder
	fmt.Fprintf(&b, "The chart is shown, unit: %s, a point every %s. Shorter peaks may be missing on it, that does not make other findings wrong.", a.Kazami.Unit, every)
	if len(rows) > chartLines {
		fmt.Fprintf(&b, " Only %d of %d lines fit.", chartLines, len(rows))
		rows = rows[:chartLines]
	}
	b.WriteString("\n")
	differ := differing(rows)
	for _, row := range rows {
		sum := summary(row.Values)
		line := ChartLine{Name: title(in.Legend, row.Metric, differ), Values: grid(row.Values, from, every, int(to.Sub(from)/every)+1)}
		c.Series = append(c.Series, line)
		fmt.Fprintf(&b, "%s: min %s, max %s at %s, last %s\n", line.Name, short(sum.min), short(sum.max), r.at(time.UnixMilli(sum.maxAt)), short(sum.last))
	}
	r.charts = append(r.charts, c)
	r.render("")
	return b.String(), step, nil
}
