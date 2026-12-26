// Package containers follows the containers of a machine: their state and their metrics.
package containers

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/mihashiradev/kazami/agent/docker"
	"github.com/mihashiradev/kazami/agent/wire"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	listEvery    = 30 * time.Second
	inspectEvery = 5 * time.Minute
	// settle gathers the events of one action: a restart makes four of them.
	settle     = 300 * time.Millisecond
	retryAfter = 5 * time.Second
	callLimit  = 20 * time.Second
	parallel   = 8
	maxLine    = 300 // characters of the last line of a failed container
)

// Events that change what we know. Checks of health also make others, very often.
var actions = []string{"create", "start", "restart", "stop", "die", "oom", "health_status", "pause", "unpause", "rename", "update", "destroy"}

// Container is what is known about a container.
type Container struct {
	docker.Summary
	docker.Details
	Restarts, OOMKills uint64 // seen by the agent itself

	crashes uint32 // tasks of Swarm or pods that failed in this place before
	counted bool   // it is in the crashes of its place

	stopped  bool   // by somebody, not by itself
	lastLine string // before the last failure
	lineOf   time.Time

	inspected time.Time
	cpu       uint64
	cpuAt     time.Time
	load      *float64 // percent, when it was measured the last time
}

// Running reports whether the container works now.
func (c *Container) Running() bool { return c.Summary.State == "running" }

// Engine is where containers come from: Docker, Podman or the pods of a node of Kubernetes.
type Engine interface {
	Version(ctx context.Context) (string, error)
	List(ctx context.Context) ([]docker.Summary, error)
	Inspect(ctx context.Context, id string) (docker.Details, error)
	Stats(ctx context.Context, id string) (docker.Stats, error)
	Events(ctx context.Context, actions []string, ready func(), fn func(docker.Event)) error
	LastLine(ctx context.Context, id string, tty bool) (string, error)
}

// Tracker keeps the list of containers.
type Tracker struct {
	docker Engine
	log    *slog.Logger
	// Changed is called after every change of the list.
	Changed func()

	mu      sync.Mutex
	list    map[string]*Container
	crashes map[string]uint32 // by the place of a service
	version string
	err     error
}

// New makes a tracker.
func New(d Engine, log *slog.Logger) *Tracker {
	return &Tracker{docker: d, log: log, Changed: func() {}, list: map[string]*Container{}, crashes: map[string]uint32{}, err: errors.New("not connected yet")}
}

// Run follows the engine until ctx is done.
func (t *Tracker) Run(ctx context.Context) error {
	for ctx.Err() == nil {
		err := t.follow(ctx)
		if ctx.Err() != nil {
			return nil
		}
		t.mu.Lock()
		fresh := t.err == nil || t.err.Error() != err.Error()
		t.err = err
		if fresh {
			clear(t.list) // it would be outdated
		}
		t.mu.Unlock()
		if fresh {
			t.log.Warn("the engine of containers is not available, they are not visible", "error", err)
			t.Changed()
		}
		select {
		case <-ctx.Done():
		case <-time.After(retryAfter):
		}
	}
	return nil
}

// follow works until the connection breaks.
func (t *Tracker) follow(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	version, err := t.docker.Version(ctx)
	if err != nil {
		return err
	}
	ready, events, broken := make(chan struct{}), make(chan docker.Event, 256), make(chan error, 1)
	go func() {
		broken <- t.docker.Events(ctx, actions, func() { close(ready) }, func(e docker.Event) {
			select {
			case events <- e:
			case <-ctx.Done():
			}
		})
	}()
	select {
	case <-ready: // the list is read after this, so no change is lost
	case err := <-broken:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := t.refresh(ctx, nil); err != nil {
		return err
	}
	t.mu.Lock()
	t.version, t.err = version, nil
	t.mu.Unlock()
	t.log.Info("connected to the engine of containers", "version", version)
	t.Changed()

	tick := time.NewTicker(listEvery)
	defer tick.Stop()
	dirty := map[string]bool{}
	var due <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-broken:
			if err == nil {
				err = errors.New("the connection was closed")
			}
			return err
		case e := <-events:
			t.count(e)
			dirty[e.Actor.ID] = true
			if due == nil {
				due = time.After(settle)
			}
			continue
		case <-due:
		case <-tick.C:
		}
		due = nil
		changed := len(dirty) > 0
		if err := t.refresh(ctx, dirty); err != nil {
			return err
		}
		clear(dirty)
		if changed {
			t.Changed()
		}
	}
}

func (t *Tracker) count(e docker.Event) {
	t.mu.Lock()
	defer t.mu.Unlock()
	c := t.list[e.Actor.ID]
	if c == nil {
		return
	}
	switch e.Action {
	case "oom":
		c.OOMKills++
	case "restart":
		c.Restarts++
	case "stop":
		c.stopped = true
	case "start":
		c.stopped = false
	}
}

// refresh reads the list, and the details of what is new or has changed.
func (t *Tracker) refresh(ctx context.Context, dirty map[string]bool) error {
	ctx, cancel := context.WithTimeout(ctx, callLimit)
	defer cancel()
	rows, err := t.docker.List(ctx)
	if err != nil {
		return err
	}
	t.mu.Lock()
	next := make(map[string]*Container, len(rows))
	var look []*Container
	for _, r := range rows {
		if infra(r.Image, r.Name()) {
			continue
		}
		one := &Container{Summary: r}
		if old := t.list[r.ID]; old != nil {
			*one = *old
			one.Summary = r
		}
		next[r.ID] = one
		old := t.list[r.ID]
		if old == nil || dirty[r.ID] || old.Summary.State != r.State || time.Since(one.inspected) > inspectEvery {
			look = append(look, one)
		}
	}
	t.mu.Unlock()
	each(look, func(c *Container) {
		d, err := t.docker.Inspect(ctx, c.ID)
		if err == nil {
			c.Details, c.inspected = d, time.Now()
			t.explain(ctx, c)
		} else if !errors.Is(err, docker.ErrNotFound) && ctx.Err() == nil {
			t.log.Warn("a container cannot be read", "container", c.Name(), "error", err)
		}
	})
	t.mu.Lock()
	defer t.mu.Unlock()
	for id, c := range next {
		if old := t.list[id]; old != nil { // counted while we were reading
			c.OOMKills, c.Restarts, c.stopped, c.cpu, c.cpuAt, c.load = old.OOMKills, old.Restarts, old.stopped, old.cpu, old.cpuAt, old.load
		}
	}
	t.replaced(next)
	t.list = next
	return ctx.Err()
}

// failed reports whether the container ended with an error by itself.
func (c *Container) failed() bool {
	return !c.Running() && c.ExitCode() != 0 && !c.Stopped()
}

// ExitCode is the code of the last run.
func (c *Container) ExitCode() int32 { return c.Details.State.ExitCode }

// Stopped reports whether somebody stopped the container. 143 is how a program ends when it is
// asked to stop: the agent may not have been there at that moment.
func (c *Container) Stopped() bool {
	return !c.Running() && (c.stopped || c.Details.State.StoppedByUser || c.ExitCode() == 143)
}

// explain finds the last line that a failed container wrote. It is one line and not a log, so it
// does not wait until the hub turns logs on. The owner can forbid it as well.
func (t *Tracker) explain(ctx context.Context, c *Container) {
	end := c.Details.State.FinishedAt
	if !c.failed() || c.NoLogs() || c.lineOf.Equal(end) {
		return
	}
	line, err := t.docker.LastLine(ctx, c.ID, c.Config.Tty)
	if err != nil {
		return // the exit code still tells something
	}
	c.lastLine, c.lineOf = wire.Clip(line, maxLine), end
}

// each runs fn for all items, several at once.
func each[T any](items []T, fn func(T)) {
	var wg sync.WaitGroup
	slots := make(chan struct{}, parallel)
	for _, item := range items {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			fn(item)
		})
	}
	wg.Wait()
}

// All returns copies of all containers by name, the version of the engine and why it is not available.
func (t *Tracker) All() ([]Container, string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]Container, 0, len(t.list))
	for _, c := range t.list {
		one := *c
		if one.placed() {
			one.crashes = t.crashes[one.Name()]
		}
		out = append(out, one)
	}
	slices.SortFunc(out, func(a, b Container) int { return cmp.Compare(a.Name(), b.Name()) })
	if t.err != nil {
		return out, "", t.err
	}
	return out, t.version, nil
}

// Report describes a container for the hub.
func (c *Container) Report() *agentproto.Container {
	ms := func(t time.Time) int64 {
		if t.Unix() <= 0 { // the engine writes year 1 when there is no time
			return 0
		}
		return t.UnixMilli()
	}
	out := &agentproto.Container{
		Id: c.ID, Name: c.Name(), Image: c.Image, ImageId: c.ImageID, State: c.Summary.State,
		ExitCode: c.ExitCode(), StartedAtMs: ms(c.Details.State.StartedAt), FinishedAtMs: ms(c.Details.State.FinishedAt),
		RestartCount: c.RestartCount + c.crashes, RestartPolicy: c.HostConfig.RestartPolicy.Name, OomKilled: c.Details.State.OOMKilled,
		ComposeProject: c.Compose(), ComposeService: c.Service(), Swarm: c.Swarm(), Locked: c.NoActions(),
		MemoryLimitBytes: uint64(max(0, c.HostConfig.Memory)),
	}
	if h := c.health(); h != "none" {
		out.Health = h
	}
	if c.Pod != nil {
		out.Pod, out.Locked = c.Pod.Name, true // the cluster decides what works
	}
	out.ScrapePort, out.ScrapePath = c.Scrape()
	out.Type = c.Type()
	out.Stopped = c.Stopped()
	if c.failed() {
		out.LastLine = c.lastLine
	}
	for _, p := range c.Ports {
		out.Ports = append(out.Ports, &agentproto.Port{Container: p.PrivatePort, Host: p.PublicPort, HostIp: p.IP, Protocol: p.Type})
	}
	for name := range c.NetworkSettings.Networks {
		out.Networks = append(out.Networks, name)
	}
	slices.Sort(out.Networks)
	return out
}

func (c *Container) health() string {
	if c.Details.State.Health == nil || c.Details.State.Health.Status == "" {
		return "none"
	}
	return c.Details.State.Health.Status
}

// Collect reads the metrics of all containers.
func (t *Tracker) Collect(ctx context.Context) ([]wire.Sample, error) {
	all, _, err := t.Current()
	if err != nil {
		return nil, nil // the report already tells about it
	}
	ctx, cancel := context.WithTimeout(ctx, callLimit)
	defer cancel()
	var mu sync.Mutex
	var out []wire.Sample
	var failed error
	each(all, func(c Container) {
		labels := wire.Labels("container", c.Name(), "image", c.Image, c.stackLabel(), c.Compose(), "service", c.Program())
		var list []wire.Sample
		add := func(name string, v float64) {
			list = append(list, wire.Sample{Name: "container_" + name, Value: v, Labels: labels})
		}
		up, healthy := 0.0, 1.0
		if c.Running() {
			up = 1
		}
		if c.health() == "unhealthy" {
			healthy = 0
		}
		add("up", up)
		add("health_ok", healthy)
		add("restarts_total", float64(uint64(c.RestartCount)+uint64(c.crashes)+c.Restarts))
		add("oom_kills_total", float64(c.OOMKills))
		var err error
		if c.Running() {
			var s docker.Stats
			if s, err = t.docker.Stats(ctx, c.ID); err == nil && s.MemoryStats.Usage+s.CPUStats.CPUUsage.TotalUsage > 0 {
				t.measure(&c, s, add)
			}
		}
		mu.Lock()
		defer mu.Unlock()
		out = append(out, list...)
		if err != nil && !errors.Is(err, docker.ErrNotFound) {
			failed = err
		}
	})
	return out, failed
}

func (t *Tracker) measure(c *Container, s docker.Stats, add func(string, float64)) {
	cpu := s.CPUStats.CPUUsage.TotalUsage
	load := c.load
	if took := s.Read.Sub(c.cpuAt).Seconds(); took != 0 { // kubelet may repeat its last reading
		load = nil
		if !c.cpuAt.IsZero() && took > 0 && cpu >= c.cpu {
			load = new(float64(cpu-c.cpu) / 1e9 / took * 100)
		}
	}
	if load != nil {
		add("cpu_usage_percent", *load)
	}
	t.mu.Lock()
	if now := t.list[c.ID]; now != nil {
		now.cpu, now.cpuAt, now.load = cpu, s.Read, load
	}
	t.mu.Unlock()
	add("cpu_seconds_total", float64(cpu)/1e9)
	add("memory_rss_bytes", float64(s.Memory()))
	if s.MemoryStats.Limit > 0 {
		add("memory_limit_bytes", float64(s.MemoryStats.Limit))
	}
	if len(s.Networks) > 0 { // a container in the network of the machine has none of its own
		var rx, tx uint64
		for _, n := range s.Networks {
			rx, tx = rx+n.RxBytes, tx+n.TxBytes
		}
		add("network_receive_bytes_total", float64(rx))
		add("network_transmit_bytes_total", float64(tx))
	}
	if c.Pod != nil {
		return // kubelet does not count it, and a zero would be a lie
	}
	read, written := s.Disk()
	add("disk_read_bytes_total", float64(read))
	add("disk_written_bytes_total", float64(written))
}

// Meta describes the metrics of this package.
var Meta = []wire.Meta{
	{Name: "container_up", Type: wire.Gauge, Help: "1 if the container runs"},
	{Name: "container_health_ok", Type: wire.Gauge, Help: "0 if the health check of the container fails"},
	{Name: "container_restarts_total", Type: wire.Counter, Help: "How many times the container was restarted"},
	{Name: "container_oom_kills_total", Type: wire.Counter, Help: "How many times the system killed a process of the container because of memory"},
	{Name: "container_cpu_usage_percent", Type: wire.Gauge, Help: "CPU load, 100 is one whole processor"},
	{Name: "container_cpu_seconds_total", Type: wire.Counter, Help: "CPU time of the container"},
	{Name: "container_memory_rss_bytes", Type: wire.Gauge, Help: "Memory of the container without the file cache"},
	{Name: "container_memory_limit_bytes", Type: wire.Gauge, Help: "How much memory the container may use, the memory of the machine if there is no limit"},
	{Name: "container_network_receive_bytes_total", Type: wire.Counter, Help: "Bytes received by the container"},
	{Name: "container_network_transmit_bytes_total", Type: wire.Counter, Help: "Bytes sent by the container"},
	{Name: "container_disk_read_bytes_total", Type: wire.Counter, Help: "Bytes read from disks by the container"},
	{Name: "container_disk_written_bytes_total", Type: wire.Counter, Help: "Bytes written to disks by the container"},
}
