// Package logs reads the logs of containers and of the system.
package logs

import (
	"context"
	"log/slog"
	"maps"
	"path"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"

	"github.com/mihashiradev/kazami/agent/containers"
	"github.com/mihashiradev/kazami/agent/docker"
	"github.com/mihashiradev/kazami/agent/wire"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	saveEvery  = 5 * time.Second
	checkEvery = 5 * time.Second
	// old lines are read as fast as the limit allows, new ones above the limit are dropped.
	old = time.Minute

	prefixContainer = "ctr:"
	keyJournal      = "journal"
	keyFile         = "file:"
)

// Engine gives the logs of containers.
type Engine interface {
	Logs(ctx context.Context, id string, tty, follow bool, since time.Time, fn func(docker.Line) error) error
}

// Options are what the collector works with.
type Options struct {
	Docker     Engine
	Containers *containers.Tracker
	Positions  *Positions
	// Push sends a request with logs. The second argument is called when it cannot be lost.
	Push func(body []byte, saved func())
	// HostRoot is where the root of the machine is mounted.
	HostRoot string
	// Folders are the folders of the machine whose files may be read.
	Folders []string
	HostID  string
	// Changed is called when the state of files is another one.
	Changed func()
	Log     *slog.Logger
}

// Collector reads the logs that the hub asks for.
type Collector struct {
	Options
	batch  *batcher
	config atomic.Pointer[agentproto.LogConfig]
	wake   chan struct{}

	dropped atomic.Uint64

	mu       sync.Mutex
	active   map[string]context.CancelFunc
	done     map[string]time.Time // which run of a container has been read to the end
	problems map[string]string
	status   []*agentproto.LogFilesStatus
	found    []string // files that look like logs
}

// New makes a collector that does nothing until Apply.
func New(o Options) *Collector {
	c := &Collector{Options: o, wake: make(chan struct{}, 1), active: map[string]context.CancelFunc{}, done: map[string]time.Time{}, problems: map[string]string{}}
	c.batch = newBatcher(o.Push, o.Positions)
	c.config.Store(&agentproto.LogConfig{})
	return c
}

// Apply sets what to collect.
func (c *Collector) Apply(conf *agentproto.LogConfig) {
	if conf != nil {
		c.config.Store(conf)
		c.Wake()
	}
}

// Wake makes the collector look at the list of containers now.
func (c *Collector) Wake() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// Run collects logs until ctx is done.
func (c *Collector) Run(ctx context.Context) error {
	var wg sync.WaitGroup
	defer func() {
		wg.Wait()
		c.batch.tick()
		c.save()
	}()
	wg.Go(func() { c.batch.run(ctx) })
	if len(c.Folders) > 0 {
		wg.Go(func() { c.discover(ctx) })
	}
	check, save := time.NewTicker(checkEvery), time.NewTicker(saveEvery)
	defer check.Stop()
	defer save.Stop()
	for {
		c.reconcile(ctx, &wg)
		select {
		case <-ctx.Done():
			return nil
		case <-check.C:
		case <-c.wake:
		case <-save.C:
			c.save()
		}
	}
}

func (c *Collector) save() {
	if err := c.Positions.Save(); err != nil {
		c.Log.Warn("positions of logs are not saved, lines may repeat after a restart", "error", err)
	}
}

// Problems returns what cannot be read, by code.
func (c *Collector) Problems() map[string]string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return maps.Clone(c.problems)
}

func (c *Collector) problem(code string, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err == nil {
		delete(c.problems, code)
	} else {
		c.problems[code] = err.Error()
	}
}

// Lines returns the number of records that were sent and lines that were dropped by the limit.
func (c *Collector) Lines() (sent, dropped uint64) {
	c.batch.mu.Lock()
	defer c.batch.mu.Unlock()
	return c.batch.sent, c.dropped.Load()
}

// start runs a reader once.
func (c *Collector) start(ctx context.Context, wg *sync.WaitGroup, key string, read func(context.Context)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.active[key] != nil {
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	c.active[key] = cancel
	wg.Go(func() {
		defer func() {
			cancel()
			c.mu.Lock()
			delete(c.active, key)
			c.mu.Unlock()
		}()
		read(ctx)
	})
}

func (c *Collector) stop(keep func(key string) bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, cancel := range c.active {
		if !keep(key) {
			cancel()
		}
	}
}

func excluded(name string, patterns []string) bool {
	for _, p := range patterns {
		if ok, _ := path.Match(p, name); ok {
			return true
		}
	}
	return false
}

// reconcile starts and stops readers according to the settings and the list of containers.
func (c *Collector) reconcile(ctx context.Context, wg *sync.WaitGroup) {
	conf := c.config.Load()
	if ctx.Err() != nil {
		return
	}
	since := time.Time{}
	if conf.GetContainers() || conf.GetJournal() {
		since = c.Positions.Begin(time.Now())
	}
	if conf.GetJournal() {
		c.start(ctx, wg, keyJournal, func(ctx context.Context) { c.system(ctx, since) })
	}
	files := len(conf.GetFiles()) > 0 && len(c.Folders) > 0
	if files {
		c.start(ctx, wg, keyFiles, c.follow)
	}
	keep := func(key string) bool { return key == keyJournal && conf.GetJournal() || key == keyFiles && files }
	all, _, err := c.Containers.All()
	wanted := map[string]bool{}
	if conf.GetContainers() && err == nil {
		for _, one := range all {
			if one.NoLogs() || excluded(one.Name(), conf.GetExcludeContainers()) {
				continue
			}
			wanted[prefixContainer+one.ID] = true
			run := one.Details.State.StartedAt
			c.mu.Lock()
			read := c.done[one.ID].Equal(run)
			c.mu.Unlock()
			if run.Year() > 1 && !read {
				c.start(ctx, wg, prefixContainer+one.ID, func(ctx context.Context) { c.container(ctx, one, since, conf.GetLinesPerSecond()) })
			}
		}
	}
	if err != nil && conf.GetContainers() { // the containers are still there, only the connection is not
		c.stop(func(key string) bool { return keep(key) || strings.HasPrefix(key, prefixContainer) })
		return
	}
	c.stop(func(key string) bool { return wanted[key] || keep(key) })
	if conf.GetContainers() {
		known := map[string]bool{}
		for _, one := range all {
			known[one.ID] = true
		}
		c.Positions.Keep(func(key string) bool {
			id, ok := strings.CutPrefix(key, prefixContainer)
			return !ok || known[id]
		})
		c.mu.Lock()
		maps.DeleteFunc(c.done, func(id string, _ time.Time) bool { return !known[id] })
		c.mu.Unlock()
	}
}

// container follows the log of one container until it stops.
func (c *Collector) container(ctx context.Context, one containers.Container, since time.Time, limit uint32) {
	key := prefixContainer + one.ID
	if at := c.Positions.Time(key); at.After(since) {
		since = at
	}
	resource := []wire.Label{
		{Name: "kazami.source", Value: "container"}, {Name: "host.id", Value: c.HostID},
		{Name: "container.id", Value: one.ID}, {Name: "container.name", Value: one.Name()}, {Name: "container.image.name", Value: one.Image},
		{Name: "compose.project", Value: one.Compose()}, {Name: "compose.service", Value: one.Service()},
	}
	if one.Pod != nil {
		resource = append(resource, wire.Label{Name: "k8s.pod.name", Value: one.Pod.Name})
	}
	var mu sync.Mutex
	streams := [2]*joiner{}
	for i, name := range []string{"stdout", "stderr"} {
		emit := func(r wire.Record, mark string) {
			// The other stream may hold an older line that is not sent yet.
			if o := streams[1-i]; o.open && o.first.UnixNano() < r.TimeNs {
				mark = strconv.FormatInt(o.first.UnixNano()-1, 10)
			}
			c.batch.add(key, resource, r, mark)
		}
		streams[i] = &joiner{emit: emit, attrs: []wire.Label{{Name: "log.iostream", Value: name}}}
		defer c.batch.watch(streams[i], &mu)()
	}
	speed := rate.NewLimiter(rate.Inf, 0)
	if limit > 0 {
		speed = rate.NewLimiter(rate.Limit(limit), int(limit)*5)
	}
	err := c.Docker.Logs(ctx, one.ID, one.Config.Tty, true, since, func(l docker.Line) error {
		if !l.Time.After(since) { // the engine includes the moment itself
			return nil
		}
		if !speed.Allow() {
			if time.Since(l.Time) < old {
				c.dropped.Add(1)
				return nil
			}
			if err := speed.Wait(ctx); err != nil {
				return err
			}
		}
		j := streams[0]
		if l.Stderr {
			j = streams[1]
		}
		mu.Lock()
		defer mu.Unlock()
		j.add(l.Time, l.Text, l.Partial, strconv.FormatInt(l.Time.UnixNano(), 10))
		return nil
	})
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		c.Log.Warn("the log of a container is not readable", "container", one.Name(), "error", err)
		if strings.Contains(err.Error(), "does not support reading") {
			c.problem(agentproto.ProblemLogs, err)
			err = nil // nothing will change until the container is made anew
		}
	}
	if err == nil {
		c.mu.Lock()
		c.done[one.ID] = one.Details.State.StartedAt
		c.mu.Unlock()
	}
}
