package hosts

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/mihashiradev/kazami/internal/service/core"
)

const (
	// Agents send metrics every 15 seconds, in a shorter time there may be nothing at all.
	minProcessWindow = time.Minute
	maxProcessWindow = 31 * 24 * time.Hour
	maxProcessLines  = 60
)

// Processes tells what loaded a host.
type Processes struct {
	State string        `json:"state" enum:",on,args,off" description:"What the agent collects: args is with the arguments of programs, off if the owner of the machine forbade it, empty if the agent is too old"`
	From  time.Time     `json:"from" description:"At least a minute before the end"`
	To    time.Time     `json:"to"`
	Items []ProcessLine `json:"items" description:"The most loaded first. Agents send only processes that are noticeable, so the list is not all processes"`
}

// ProcessLine is all processes with one name in one place.
type ProcessLine struct {
	Process   string   `json:"process" description:"Name of the program, \"other\" for the rest when a host has too many names in a day"`
	Command   string   `json:"command" description:"With arguments, if the owner of the machine allowed them"`
	Container string   `json:"container" description:"Empty if it works outside of containers"`
	Service   string   `json:"service" description:"Service of the container or unit of systemd, kernel for threads of the kernel"`
	Count     int      `json:"count" description:"The most processes at one moment"`
	CPU       float64  `json:"cpu" description:"Average over the whole time, 100 is one core"`
	CPUMax    float64  `json:"cpuMax"`
	Memory    float64  `json:"memory" description:"Bytes, the most over the time"`
	Read      *float64 `json:"read" description:"Bytes per second from disks, null if the agent has no right to know it"`
	Write     *float64 `json:"write" description:"Bytes per second to disks"`
}

// Processes tells which programs took the processor and the memory of a host in a period, of one
// container if its name is given.
func (s *Service) Processes(ctx context.Context, m *core.Membership, name, container string, from, to time.Time) (Processes, error) {
	h, err := s.see(ctx, s.Store.Read(), m, name)
	if err != nil {
		return Processes{}, err
	}
	if now := s.Now(); to.After(now) {
		to = now
	}
	span := min(max(to.Sub(from), minProcessWindow), maxProcessWindow)
	out := Processes{State: h.Processes, From: to.Add(-span).UTC(), To: to.UTC(), Items: []ProcessLine{}}
	window := fmt.Sprintf("[%ds]", int64(math.Ceil(span.Seconds())))
	filter := fmt.Sprintf("host=%q", h.Name)
	// How many times the agent has looked at processes: a program that was in the list for a minute of
	// an hour did not load the processor for the whole hour.
	times, err := s.telemetry.At(ctx, m, fmt.Sprintf("sum(count_over_time(kazami_agent_collect_duration_seconds{collector=\"processes\",%s}%s))", filter, window), to)
	if err != nil || len(times) == 0 {
		return out, err
	}
	total := max(1, times[0].V)
	if container != "" {
		filter += fmt.Sprintf(",container=%q", container)
	}
	lines := map[string]*ProcessLine{}
	for _, part := range []struct {
		metric, over string
		put          func(l *ProcessLine, v float64)
	}{
		{"cpu_percent", "sum", func(l *ProcessLine, v float64) { l.CPU = v / total }},
		{"cpu_percent", "max", func(l *ProcessLine, v float64) { l.CPUMax = v }},
		{"memory_bytes", "max", func(l *ProcessLine, v float64) { l.Memory = v }},
		{"count", "max", func(l *ProcessLine, v float64) { l.Count = int(math.Ceil(v)) }},
		{"disk_read_bytes_per_second", "sum", func(l *ProcessLine, v float64) { v /= total; l.Read = &v }},
		{"disk_written_bytes_per_second", "sum", func(l *ProcessLine, v float64) { v /= total; l.Write = &v }},
	} {
		// The host may have moved to another project meanwhile, so there may be two series.
		found, err := s.telemetry.At(ctx, m, fmt.Sprintf("%s by (process, command, container, service) (%s_over_time(host_process_%s{%s}%s))", part.over, part.over, part.metric, filter, window), to)
		if err != nil {
			return out, err
		}
		for _, v := range found {
			key := fmt.Sprintf("%q", []string{v.Labels["process"], v.Labels["command"], v.Labels["container"], v.Labels["service"]})
			if lines[key] == nil {
				lines[key] = &ProcessLine{Process: v.Labels["process"], Command: v.Labels["command"], Container: v.Labels["container"], Service: v.Labels["service"]}
			}
			part.put(lines[key], v.V)
		}
	}
	for _, l := range lines {
		out.Items = append(out.Items, *l)
	}
	slices.SortFunc(out.Items, func(a, b ProcessLine) int {
		return cmp.Or(cmp.Compare(b.CPU, a.CPU), cmp.Compare(b.Memory, a.Memory), cmp.Compare(a.Process, b.Process))
	})
	if len(out.Items) > maxProcessLines { // the top of the processor and the top of memory
		rest := slices.Clone(out.Items[maxProcessLines/2:])
		slices.SortStableFunc(rest, func(a, b ProcessLine) int { return cmp.Compare(b.Memory, a.Memory) })
		out.Items = append(out.Items[:maxProcessLines/2], rest[:maxProcessLines/2]...)
	}
	return out, nil
}
