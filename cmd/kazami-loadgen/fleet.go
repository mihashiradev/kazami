package main

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/url"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/klauspost/compress/snappy"
	"github.com/klauspost/compress/zstd"
	"google.golang.org/protobuf/proto"

	"github.com/mihashiradev/kazami/agent/deliver"
	"github.com/mihashiradev/kazami/agent/wire"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	perRequest  = 2000 // samples, as Prometheus does by default
	reportEvery = 30 * time.Second
	lineBytes   = 145 // an average line of makeLine
)

// client is everything that sends with one key: an agent or a program.
type client struct {
	hub  *deliver.Hub
	name string
	seed int
	n    int // series
}

type fleet struct {
	o           options
	s           *stats
	agents      []*client
	senders     []*client
	agentSeries int
	zip         *zstd.Encoder
}

func newFleet(o options, places []place, s *stats) (*fleet, error) {
	zip, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedFastest))
	if err != nil {
		return nil, err
	}
	base, err := url.Parse(o.hub)
	if err != nil {
		return nil, err
	}
	f := &fleet{o: o, s: s, zip: zip}
	add := func(list *[]*client, name, key string, series int) error {
		h, err := deliver.NewHub(deliver.HubOptions{URL: base, Token: key, HostID: name})
		*list = append(*list, &client{hub: h, name: name, seed: len(f.agents) + len(f.senders)*7919, n: series})
		return err
	}
	for i := range o.hosts {
		if err := add(&f.agents, fmt.Sprintf("host-%04d", i), places[i%len(places)].agentKey, 0); err != nil {
			return nil, err
		}
	}
	f.agentSeries = len(f.hostSamples(f.agents[0], time.Now()))
	for left, i := o.series-f.agentSeries*o.hosts, 0; left > 0; left, i = left-o.perSender, i+1 {
		if err := add(&f.senders, fmt.Sprintf("shop-%04d", i), places[i%len(places)].sourceKey, min(left, o.perSender)); err != nil {
			return nil, err
		}
	}
	return f, nil
}

func (f *fleet) series() int {
	n := f.agentSeries * len(f.agents)
	for _, c := range f.senders {
		n += c.n
	}
	return n
}

// Values are functions of time, so that the past and the present make one line.
func noise(seed int, at time.Time) float64 {
	x := uint64(seed)*0x9E3779B97F4A7C15 ^ uint64(at.Unix())*0xBF58476D1CE4E5B9 //nolint:gosec // a hash
	x ^= x >> 31
	x *= 0x94D049BB133111EB
	return float64((x^x>>29)%1000) / 1000
}

func counter(seed int, at time.Time) float64 {
	speed := float64(seed%97) / 3
	return float64(int64(float64(at.Unix()-1_700_000_000)*speed + noise(seed, at)*speed*5))
}

func gauge(seed int, at time.Time, top float64) float64 {
	level := float64(seed%71) / 100
	return float64(int((level+noise(seed, at)*0.25)*top*10)) / 10
}

func containerName(n int) string {
	return [...]string{"web", "api", "worker", "postgres", "redis", "nginx", "queue", "cron", "search", "mailer"}[n%10] + "-" + strconv.Itoa(n/10+1)
}

func containerImage(n int) string { return "ghcr.io/shop/" + containerName(n) + ":2.14.0" }

const compose = "shop"

// hostSamples are what an agent sends: the names and labels are the same as those of a real one.
func (f *fleet) hostSamples(c *client, at time.Time) []wire.Sample {
	out := make([]wire.Sample, 0, 60+f.o.containers*12)
	seed := c.seed * 1000
	add := func(name string, v float64, labels ...string) {
		out = append(out, wire.Sample{Name: name, Value: v, Labels: wire.Labels(labels...)})
	}
	next := func() int { seed++; return seed }
	for _, name := range []string{"host_cpu_usage_percent", "host_memory_usage_percent"} {
		add(name, gauge(next(), at, 100))
	}
	for _, mode := range []string{"user", "system", "idle", "iowait", "nice", "irq", "softirq", "steal"} {
		add("host_cpu_seconds_total", counter(next(), at), "mode", mode)
	}
	add("host_cpu_cores", 8)
	add("host_memory_total_bytes", 32<<30)
	add("host_uptime_seconds", float64(at.Unix()-1_700_000_000))
	for _, name := range []string{"host_memory_used_bytes", "host_memory_cached_bytes", "host_memory_buffers_bytes", "host_memory_apps_bytes", "host_swap_used_bytes"} {
		add(name, gauge(next(), at, 1<<30))
	}
	for _, name := range []string{"host_load1", "host_load5", "host_load15"} {
		add(name, gauge(next(), at, 8))
	}
	for _, disk := range []string{"/", "/var/lib/docker", "/data"} {
		for _, name := range []string{"host_disk_used_bytes", "host_disk_total_bytes", "host_disk_usage_percent"} {
			add(name, gauge(next(), at, 80), "device", "sda", "mount", disk, "fstype", "ext4")
		}
	}
	for _, name := range []string{"host_disk_read_bytes_total", "host_disk_written_bytes_total", "host_disk_io_time_seconds_total"} {
		add(name, counter(next(), at), "device", "sda")
	}
	for _, dev := range []string{"eth0", "wg0"} {
		for _, name := range []string{"host_network_receive_bytes_total", "host_network_transmit_bytes_total", "host_network_receive_errors_total", "host_network_transmit_errors_total"} {
			add(name, counter(next(), at)*1000, "device", dev)
		}
	}
	for i := range f.o.containers {
		labels := wire.Labels("container", containerName(i), "image", containerImage(i), "compose", compose)
		box := func(name string, v float64) {
			out = append(out, wire.Sample{Name: "container_" + name, Value: v, Labels: labels})
		}
		box("up", 1)
		box("health_ok", 1)
		box("restarts_total", 0)
		box("oom_kills_total", 0)
		box("cpu_usage_percent", gauge(next(), at, 100))
		box("memory_rss_bytes", gauge(next(), at, 256<<20))
		box("memory_limit_bytes", 1<<30)
		for _, name := range []string{"cpu_seconds_total", "network_receive_bytes_total", "network_transmit_bytes_total", "disk_read_bytes_total", "disk_written_bytes_total"} {
			box(name, counter(next(), at))
		}
	}
	return out
}

var (
	paths   = []string{"/", "/api/cart", "/api/orders", "/api/products", "/api/search", "/api/users", "/login", "/checkout"}
	codes   = []string{"200", "201", "204", "301", "400", "404", "500", "503"}
	buckets = []string{"0.005", "0.01", "0.025", "0.05", "0.1", "0.25", "0.5", "1", "2.5", "5", "10", "+Inf"}
)

// programSamples are series from..to of a program: requests, a histogram and many gauges.
func programSamples(c *client, at time.Time, from, to int, out []wire.Sample) []wire.Sample {
	for i := from; i < to; i++ {
		instance := "10.0.0." + strconv.Itoa(i/500) + ":9100"
		k := i % 500
		labels := []wire.Label{{Name: "job", Value: c.name}, {Name: "instance", Value: instance}}
		seed := c.seed*10_000 + i
		switch {
		case k < 128: // 8 paths, 8 codes, 2 methods
			labels = append(labels, wire.Label{Name: "path", Value: paths[k%8]}, wire.Label{Name: "code", Value: codes[k/8%8]}, wire.Label{Name: "method", Value: [...]string{"GET", "POST"}[k/64]})
			out = append(out, wire.Sample{Name: "app_requests_total", Labels: labels, Value: counter(seed, at)})
		case k < 416: // 24 histograms of 12 buckets
			h := (k - 128) / 12
			le := (k - 128) % 12
			labels = append(labels, wire.Label{Name: "path", Value: paths[h%8]}, wire.Label{Name: "method", Value: [...]string{"GET", "POST", "PUT"}[h/8]}, wire.Label{Name: "le", Value: buckets[le]})
			out = append(out, wire.Sample{Name: "app_request_seconds_bucket", Labels: labels, Value: counter(c.seed*10_000+h, at) * float64(le+1)})
		default:
			out = append(out, wire.Sample{Name: "app_state_" + strconv.Itoa(k-416), Labels: labels, Value: gauge(seed, at, 1000)})
		}
	}
	return out
}

// post repeats a request like an agent does. It returns an error only if the time is over.
func (f *fleet) post(ctx context.Context, c *client, kind, path, encoding string, body []byte, headers ...string) error {
	var pause deliver.Pause
	for {
		started := time.Now()
		_, err := c.hub.Post(ctx, path, encoding, body, headers...)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		f.s.sent(kind, time.Since(started), len(body), err)
		if err == nil {
			return nil
		}
		if status := deliver.StatusOf(err); status/100 == 4 && status != 429 {
			return nil // the data is wrong, it is counted as an error
		}
		wait(ctx, pause.After(err))
	}
}

func (f *fleet) hostMetrics(ctx context.Context, c *client, at time.Time) error {
	list := f.hostSamples(c, at)
	body := snappy.Encode(nil, wire.Metrics(at.UnixMilli(), wire.Labels("os", "Debian GNU/Linux 13 (trixie)", "arch", "amd64"), list, nil))
	err := f.post(ctx, c, "agent metrics", agentproto.PathMetrics, "snappy", body)
	if err == nil {
		f.s.points.Add(int64(len(list)))
	}
	return err
}

func (f *fleet) programMetrics(ctx context.Context, c *client, at time.Time) error {
	for from := 0; from < c.n; from += perRequest {
		list := programSamples(c, at, from, min(c.n, from+perRequest), nil)
		body := snappy.Encode(nil, wire.Metrics(at.UnixMilli(), nil, list, nil))
		if err := f.post(ctx, c, "remote write", agentproto.PathMetrics, "snappy", body, agentproto.HeaderHost, ""); err != nil {
			return err
		}
		f.s.points.Add(int64(len(list)))
	}
	return nil
}

func (f *fleet) report(ctx context.Context, c *client, started time.Time) error {
	r := &agentproto.Report{
		HostId: c.name, Hostname: c.name,
		Facts: &agentproto.HostFacts{Os: "Debian GNU/Linux 13 (trixie)", Kernel: "6.12.41", Arch: "amd64", CpuModel: "AMD EPYC 7763", CpuCores: 8, MemoryBytes: 32 << 30, Ips: []string{"10.1.2.3"}, DockerVersion: "29.1.2", BootTimeMs: started.Add(-240 * time.Hour).UnixMilli()},
		Agent: &agentproto.AgentInfo{Version: "load", StartedAtMs: started.UnixMilli()},
	}
	for i := range f.o.containers {
		r.Containers = append(r.Containers, &agentproto.Container{
			Id: c.name + "-" + strconv.Itoa(i), Name: containerName(i), Image: containerImage(i), State: "running", Health: "healthy", StartedAtMs: started.Add(-time.Hour).UnixMilli(),
			RestartPolicy: "always", ComposeProject: compose, ComposeService: containerName(i), Networks: []string{"shop_default"}, MemoryLimitBytes: 1 << 30,
			Ports: []*agentproto.Port{{Container: 8080, Host: uint32(8000 + i), HostIp: "0.0.0.0", Protocol: "tcp"}},
		})
	}
	raw, err := proto.Marshal(r)
	if err != nil {
		return err
	}
	return f.post(ctx, c, "report", agentproto.PathReport, "zstd", f.zip.EncodeAll(raw, nil))
}

func makeLine(r *rand.Rand) (wire.Severity, string) {
	switch n := r.IntN(1000); {
	case n < 700:
		return wire.Unset, fmt.Sprintf(`10.0.%d.%d - - "GET /api/products?page=%d&sort=price HTTP/1.1" 200 %d "https://shop.example.com/" "Mozilla/5.0" rt=0.%03d request_id=%016x`, r.IntN(4), r.IntN(250), r.IntN(50), r.IntN(24000), r.IntN(200), r.Uint64())
	case n < 980:
		return wire.Info, fmt.Sprintf("INFO processing job id=%016x type=report.generate queue=default attempt=1 customer=%d duration=%dms result=ok next=mail.send trace=%016x", r.Uint64(), r.IntN(90000), r.IntN(900), r.Uint64())
	case n < 995:
		return wire.Warn, fmt.Sprintf("WARN slow request path=/v1/invoices duration=%dms customer=%d", r.IntN(3000), r.IntN(90000))
	default:
		return wire.Error, fmt.Sprintf("ERROR upstream timeout path=/v1/payments after=5000ms request_id=%016x", r.Uint64())
	}
}

func (f *fleet) logs(ctx context.Context, c *client, r *rand.Rand, lines int) error {
	piles := map[int][]wire.Record{}
	bytes := 0
	now := time.Now()
	for i := range lines {
		level, text := makeLine(r)
		box := min(r.IntN(f.o.containers), r.IntN(f.o.containers)) // some write more than others
		piles[box] = append(piles[box], wire.Record{TimeNs: now.Add(time.Duration(i-lines) * time.Millisecond).UnixNano(), Severity: level, Body: text, Attrs: wire.Labels("log.iostream", "stdout")})
		bytes += len(text)
	}
	var body []byte
	for box, records := range piles {
		body = append(body, wire.Logs(wire.Labels("kazami.source", "container", "host.id", c.name, "container.id", c.name+"-"+strconv.Itoa(box), "container.name", containerName(box),
			"container.image.name", containerImage(box), "compose.project", compose, "compose.service", containerName(box)), records)...)
	}
	err := f.post(ctx, c, "logs", agentproto.PathLogs, "zstd", f.zip.EncodeAll(body, nil), agentproto.HeaderBatch, strconv.FormatInt(now.UnixNano(), 36))
	if err == nil {
		f.s.lines.Add(int64(lines))
		f.s.lineBytes.Add(int64(bytes))
	}
	return err
}

// hello sends the first reports: the hub takes data of an agent only if it knows the host.
func (f *fleet) hello(ctx context.Context) error {
	return f.together(ctx, func(jobs chan<- func() error) {
		for _, c := range f.agents {
			jobs <- func() error { return f.report(ctx, c, time.Now()) }
		}
	})
}

// past sends metrics between two moments. Every client sends its points in the order of time.
func (f *fleet) past(ctx context.Context, from, to time.Time) error {
	for at := from; at.Before(to); at = at.Add(f.o.historyStep) {
		err := f.together(ctx, func(jobs chan<- func() error) {
			for _, c := range f.agents {
				jobs <- func() error { return f.hostMetrics(ctx, c, at) }
			}
			for _, c := range f.senders {
				jobs <- func() error { return f.programMetrics(ctx, c, at) }
			}
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// together runs jobs at the same time and waits for all of them.
func (f *fleet) together(ctx context.Context, give func(chan<- func() error)) error {
	jobs := make(chan func() error)
	var wg sync.WaitGroup
	for range 2 * runtime.NumCPU() {
		wg.Go(func() {
			for job := range jobs {
				_ = job() // an error means that ctx is done
			}
		})
	}
	give(jobs)
	close(jobs)
	wg.Wait()
	return ctx.Err()
}

// every runs a job at equal intervals. The clients start at different moments, as real ones do.
func (f *fleet) every(ctx context.Context, kind string, step time.Duration, job func(at time.Time) error) {
	next := time.Now().Add(time.Duration(rand.Float64() * float64(step))) //nolint:gosec // not a secret
	for {
		wait(ctx, time.Until(next))
		if ctx.Err() != nil || job(next) != nil {
			return
		}
		if next = next.Add(step); time.Now().After(next) {
			f.s.late(kind)
			next = time.Now()
		}
	}
}

// live sends everything in real time until ctx is done.
func (f *fleet) live(ctx context.Context, wg *sync.WaitGroup) {
	started := time.Now()
	perSecond := f.o.logsPerDay * 1e9 / 86400 / lineBytes / float64(len(f.agents))
	for _, c := range f.agents {
		wg.Go(func() {
			f.every(ctx, "report", reportEvery, func(time.Time) error { return f.report(ctx, c, started) })
		})
		wg.Go(func() {
			f.every(ctx, "agent metrics", f.o.interval, func(at time.Time) error { return f.hostMetrics(ctx, c, at) })
		})
		if perSecond > 0 {
			r, owed := rand.New(rand.NewPCG(uint64(c.seed), 1)), 0.0 //nolint:gosec // not a secret
			wg.Go(func() {
				f.every(ctx, "logs", time.Second, func(time.Time) error {
					owed += perSecond * (0.5 + r.Float64())
					n := int(owed)
					owed -= float64(n)
					if n == 0 {
						return nil
					}
					return f.logs(ctx, c, r, n)
				})
			})
		}
	}
	for _, c := range f.senders {
		wg.Go(func() {
			f.every(ctx, "remote write", f.o.interval, func(at time.Time) error { return f.programMetrics(ctx, c, at) })
		})
	}
}
