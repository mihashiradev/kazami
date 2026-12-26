package agent

import (
	"context"
	"runtime"
	"runtime/metrics"
	"slices"
	"strconv"
	"time"

	"github.com/klauspost/compress/snappy"

	"github.com/mihashiradev/kazami/agent/containers"
	"github.com/mihashiradev/kazami/agent/deliver"
	"github.com/mihashiradev/kazami/agent/hoststat"
	"github.com/mihashiradev/kazami/agent/kube"
	"github.com/mihashiradev/kazami/agent/processes"
	"github.com/mihashiradev/kazami/agent/smart"
	"github.com/mihashiradev/kazami/agent/wire"
	"github.com/mihashiradev/kazami/internal/version"
)

// runMetrics reads everything at equal intervals.
func (a *agent) runMetrics(ctx context.Context) error {
	common := wire.Labels("os", a.host.Facts().GetOs(), "arch", runtime.GOARCH)
	described := time.Time{}
	next := time.Now().Add(firstMetrics)
	for {
		t := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			t.Stop()
			return nil
		case <-t.C:
		}
		at := time.Now()
		samples := a.collect(ctx)
		if ctx.Err() != nil {
			return nil
		}
		var meta []wire.Meta
		if time.Since(described) > metaEvery {
			described = at
			meta = slices.Concat(hoststat.Meta, smart.Meta, containers.Meta, processes.Meta, selfMeta)
			if a.node != nil {
				meta = append(meta, kube.Meta...)
			}
		}
		for part := range slices.Chunk(samples, maxSeries) {
			a.metricsOut.Push(snappy.Encode(nil, wire.Metrics(at.UnixMilli(), common, part, meta)), nil)
			meta = nil
		}
		// A slow reading does not move the next ones, unless it took more than the whole interval.
		step := seconds(a.remote.Load().GetMetricsIntervalS(), defaultMetrics)
		if next = next.Add(step); !next.After(time.Now()) {
			next = time.Now().Add(step)
		}
	}
}

func (a *agent) collect(ctx context.Context) []wire.Sample {
	var spent []wire.Sample
	timed := func(name string, read func() ([]wire.Sample, error)) ([]wire.Sample, error) {
		started := time.Now()
		out, err := read()
		spent = append(spent, wire.Sample{
			Name: "kazami_agent_collect_duration_seconds", Value: time.Since(started).Seconds(), Labels: wire.Labels("collector", name),
		})
		return out, err
	}
	host, hostErr := timed("host", a.host.Collect)
	boxes, boxErr := timed("containers", func() ([]wire.Sample, error) { return a.boxes.Collect(ctx) })
	var busy []wire.Sample
	var busyErr error
	if a.processes != nil {
		busy, busyErr = timed("processes", a.processes.Collect)
	}
	var volumes []wire.Sample
	if a.node != nil {
		volumes, _ = a.node.Volumes(ctx) // an error is the same as that of containers
	}
	text := ""
	for _, err := range []error{hostErr, boxErr, busyErr} {
		if err != nil {
			text += err.Error() + "\n"
		}
	}
	if old := a.metrics.Load(); ctx.Err() == nil && (old == nil && text != "" || old != nil && *old != text) {
		if text != "" {
			a.log.Warn("some metrics are not read", "error", text)
		}
		a.metrics.Store(&text)
	}
	var disks []wire.Sample
	if a.smart != nil {
		disks = a.smart.Samples()
	}
	return slices.Concat(host, boxes, busy, volumes, disks, spent, a.self())
}

// self is how the agent itself feels.
func (a *agent) self() []wire.Sample {
	var out []wire.Sample
	add := func(name string, v float64, labels ...string) {
		out = append(out, wire.Sample{Name: "kazami_agent_" + name, Value: v, Labels: wire.Labels(labels...)})
	}
	add("info", 1, "version", version.Version)
	memory := []metrics.Sample{{Name: "/memory/classes/total:bytes"}, {Name: "/memory/classes/heap/released:bytes"}}
	metrics.Read(memory)
	add("memory_bytes", float64(memory[0].Value.Uint64()-memory[1].Value.Uint64()))
	if a.disk != nil {
		size, dropped := a.disk.Stats()
		add("buffer_bytes", float64(size))
		add("dropped_total", float64(dropped), "kind", "buffer")
	}
	for kind, q := range map[string]*deliver.Queue{"metrics": a.metricsOut, "logs": a.logsOut} {
		s := q.Stats()
		add("dropped_total", float64(s.Dropped), "kind", kind)
		for code, n := range s.Errors {
			add("send_errors_total", float64(n), "kind", kind, "code", strconv.Itoa(code))
		}
	}
	sent, dropped := a.logs.Lines()
	add("log_lines_total", float64(sent), "status", "sent")
	add("log_lines_total", float64(dropped), "status", "dropped")
	return out
}

var selfMeta = []wire.Meta{
	{Name: "kazami_agent_info", Type: wire.Gauge, Help: "Version of the agent"},
	{Name: "kazami_agent_memory_bytes", Type: wire.Gauge, Help: "Memory of the agent"},
	{Name: "kazami_agent_buffer_bytes", Type: wire.Gauge, Help: "Data that waits on the disk until the hub takes it"},
	{Name: "kazami_agent_dropped_total", Type: wire.Counter, Help: "Batches lost because there was no place for them"},
	{Name: "kazami_agent_send_errors_total", Type: wire.Counter, Help: "Failed requests by HTTP status, 0 if there was no answer"},
	{Name: "kazami_agent_log_lines_total", Type: wire.Counter, Help: "Log records sent, and lines dropped by the speed limit"},
	{Name: "kazami_agent_collect_duration_seconds", Type: wire.Gauge, Help: "How long the last reading took"},
}
