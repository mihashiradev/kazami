package ai

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mihashiradev/kazami/internal/service/telemetry"
)

const (
	maxFound = 30  // traces
	maxSpans = 120 // of a trace in an answer
	maxTold  = 12  // attributes of a span
)

type traceArgs struct {
	Query            string
	Service, Project names
	Name, Status     string
	MinMs            float64 `json:"min_ms"`
	Order            string
	From, To         string
	Limit            int
}

func took(ns int64) string {
	switch d := time.Duration(ns); {
	case d >= time.Second:
		return d.Round(10 * time.Millisecond).String()
	case d >= time.Millisecond:
		return d.Round(10 * time.Microsecond).String()
	default:
		return d.String()
	}
}

func (s *Service) toolTraces(ctx context.Context, r *run, in traceArgs) (string, Step, error) {
	step := Step{Kind: "traces", Link: &Link{Path: "/traces", Query: map[string]string{}}}
	var text []string
	put := func(name, value string) {
		if value != "" {
			step.Link.Query[name] = value
			text = append(text, value)
		}
	}
	put("service", strings.Join(in.Service, ","))
	put("name", in.Name)
	put("status", in.Status)
	put("project", strings.Join(in.Project, ","))
	put("q", in.Query)
	if in.MinMs > 0 {
		step.Link.Query["min"] = strconv.FormatFloat(in.MinMs, 'f', -1, 64)
		text = append(text, "≥ "+step.Link.Query["min"]+" ms")
	}
	if in.Order != telemetry.SlowFirst {
		in.Order = telemetry.NewFirst
	} else {
		step.Link.Query["sort"] = in.Order
	}
	step.Text = strings.Join(text, " · ")
	from, to, err := r.span(in.From, in.To, time.Hour)
	if err != nil {
		return "", step, err
	}
	step.Link.Query["from"], step.Link.Query["to"] = strconv.FormatInt(from.UnixMilli(), 10), strconv.FormatInt(to.UnixMilli(), 10)
	limit := 20
	if in.Limit > 0 {
		limit = min(in.Limit, maxFound)
	}
	q := telemetry.TraceQuery{TraceChoice: telemetry.TraceChoice{Query: in.Query, Service: in.Service, Name: in.Name, Status: in.Status, Project: in.Project, MinMs: in.MinMs}, From: from, To: to}
	page, err := s.o.Telemetry.SearchTraces(ctx, r.m, q, in.Order, time.Time{}, limit)
	if err != nil {
		return "", step, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "From %s to %s, traces: %d\nStart, id, duration of the whole trace, spans, spans with errors, the request that fits, time that services have worked themselves:\n", r.at(from), r.at(to), len(page.Traces))
	for _, t := range page.Traces {
		shares := make([]string, 0, 5)
		for _, x := range t.Services[:min(len(t.Services), 5)] {
			shares = append(shares, x.Service+" "+took(x.OwnNs))
		}
		fmt.Fprintf(&b, "%s %s %s, %d, %d; %s: %s %s; %s\n", r.at(t.Start), t.ID, took(t.DurationNs), t.Spans, t.Errors,
			t.Found.Service, clip(t.Found.Name, 120), took(t.Found.DurationNs), strings.Join(shares, ", "))
	}
	if page.Next != nil {
		b.WriteString("There are more of them: narrow the query or the period\n")
	}
	notes(&b, page.Warnings)
	return b.String(), step, nil
}

// toolTrace tells a trace as a tree. The attributes are only for the spans that matter: with errors and
// those that have worked the longest.
func (s *Service) toolTrace(ctx context.Context, r *run, in struct{ ID string }) (string, Step, error) {
	step := Step{Kind: "trace", Text: in.ID}
	t, err := s.o.Telemetry.Trace(ctx, r.m, in.ID)
	if err != nil {
		return "", step, err
	}
	step.Text, step.Link = t.ID, &Link{Path: "/traces/" + t.ID}
	order := make([]int, len(t.Spans))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		x, y := &t.Spans[a], &t.Spans[b]
		if fx, fy := x.Status == "error", y.Status == "error"; fx != fy {
			if fx {
				return -1
			}
			return 1
		}
		return cmp.Compare(y.OwnNs, x.OwnNs)
	})
	shown, told := map[int]bool{}, map[int]bool{}
	for n, i := range order {
		shown[i], told[i] = n < maxSpans, n < 15
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Start %s, duration %s, spans %d, with errors %d\nSpans as a tree: start after the beginning, duration, own time without the spans inside, service, name\n", r.at(t.Start), took(t.DurationNs), len(t.Spans), t.Errors)
	for i := range t.Spans {
		x := &t.Spans[i]
		if !shown[i] {
			continue
		}
		pad := strings.Repeat("  ", min(x.Depth, 20))
		fmt.Fprintf(&b, "%s+%s %s own %s %s [%s] %s", pad, took(x.OffsetNs), took(x.DurationNs), took(x.OwnNs), x.Service, x.Kind, clip(x.Name, 160))
		if x.Gap {
			b.WriteString(" (its parent is not here)")
		}
		if x.Status == "error" {
			b.WriteString(" ERROR " + clip(oneLine(x.Message), 300))
		}
		b.WriteString("\n")
		if !told[i] {
			continue
		}
		var facts []string
		if x.Container != "" || x.Host != "" {
			facts = append(facts, "at="+strings.Trim(x.Host+"/"+x.Container, "/"))
		}
		for n, name := range slices.Sorted(maps.Keys(x.Attrs)) {
			if n == maxTold {
				facts = append(facts, "…")
				break
			}
			facts = append(facts, name+"="+clip(oneLine(x.Attrs[name]), 200))
		}
		if len(facts) > 0 {
			fmt.Fprintf(&b, "%s  %s\n", pad, strings.Join(facts, "; "))
		}
		for _, e := range x.Events[:min(len(x.Events), 5)] {
			fmt.Fprintf(&b, "%s  event +%s %s", pad, took(e.OffsetNs), clip(e.Name, 80))
			for _, name := range slices.Sorted(maps.Keys(e.Attrs)) {
				fmt.Fprintf(&b, " %s=%s", name, clip(oneLine(e.Attrs[name]), 400))
			}
			b.WriteString("\n")
		}
	}
	if len(t.Spans) > maxSpans {
		fmt.Fprintf(&b, "%d short spans without errors are left out\n", len(t.Spans)-maxSpans)
	}
	if t.Cut {
		b.WriteString("The trace has more spans than the hub shows\n")
	}
	notes(&b, t.Warnings)
	return b.String(), step, nil
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
