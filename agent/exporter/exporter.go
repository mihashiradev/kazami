// Package exporter reads databases with exporters of Prometheus that come with the agent. An exporter
// is a program of somebody else, so it runs without the rights of the agent, see Guard.
package exporter

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"
)

// Types of programs that need an exporter.
const (
	Postgres = "postgres"
	MySQL    = "mysql"
	Redis    = "redis"
)

var (
	// ErrKernel means that the machine cannot take the rights of the agent away from an exporter.
	ErrKernel = errors.New("the kernel has no Landlock, Linux 5.13 or newer is needed")
	// ErrMissing means that the agent came without this exporter.
	ErrMissing = errors.New("there is no exporter")
	// ErrDown means that the exporter does not work, its log tells why.
	ErrDown = errors.New("the exporter does not work")
)

// Reasons why a database has not given its metrics. A text of the database stays on the machine: it
// may hold names of its users.
var (
	ErrPassword = errors.New("wrong user or password")
	ErrGrant    = errors.New("the user has no right to read statistics")
	ErrDenied   = errors.New("the database does not accept connections from here")
	ErrDatabase = errors.New("there is no such database")
	ErrFull     = errors.New("the database has no free connections")
	ErrTLS      = errors.New("TLS does not work")
	ErrTimeout  = errors.New("no answer in time")
	ErrRefused  = errors.New("nobody listens at the address")
	ErrFailed   = errors.New("the database cannot be read")
	ErrTooBig   = errors.New("the answer is too big")
)

// Target is a database to read.
type Target struct {
	// Addr is an address with a port. Names are resolved before, because the agent checks addresses.
	Addr     string
	User     string
	Password string
	Database string
	TLS      bool // without a check of the certificate: databases make their own
}

const (
	firstPause = 2 * time.Second
	maxPause   = 5 * time.Minute
	// An exporter that has worked for so long is healthy, and the next pause is short again.
	healthy = time.Minute
	// lateWords is how long the log of an exporter may come after its answer.
	lateWords = 300 * time.Millisecond
	// together is how long to wait for other sources before a start.
	together = 200 * time.Millisecond
)

// Set runs one exporter for every type of programs, only while there is something to read.
type Set struct {
	all map[string]*keeper
}

// New makes a set. paths are the files of exporters by type, files that are not there are left out.
func New(paths map[string]string, log *slog.Logger) *Set {
	s := &Set{all: map[string]*keeper{}}
	for name, k := range kinds {
		s.all[name] = &keeper{name: name, kind: k, path: paths[name], log: log.With("exporter", name), targets: map[string][]Target{}}
	}
	return s
}

// Types lists what can be read here.
func (s *Set) Types() (out []string) {
	if !Supported() {
		return nil
	}
	for name, k := range s.all {
		if k.path != "" {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// Use tells which databases belong to a source. An empty list forgets it. The exporter stops when it
// has nothing to read.
func (s *Set) Use(name, source string, list []Target) {
	if k := s.all[name]; k != nil {
		k.use(source, list)
	}
}

// Read returns the metrics of a database that was given to Use. There may be metrics and an error at
// once: a user without some rights still sees a part.
func (s *Set) Read(ctx context.Context, name string, t Target, limit int64) ([]byte, error) {
	k := s.all[name]
	switch {
	case k == nil || k.path == "":
		return nil, ErrMissing
	case !Supported():
		return nil, ErrKernel
	}
	return k.read(ctx, t, limit)
}

// Close stops all exporters.
func (s *Set) Close() {
	for _, k := range s.all {
		k.gate.Lock()
		k.stop()
		k.gate.Unlock()
	}
}

// keeper keeps one exporter running.
type keeper struct {
	name string
	kind kind
	path string
	log  *slog.Logger

	mu      sync.Mutex
	targets map[string][]Target // by the source
	dirty   bool

	// gate lets readings go together, and a restart alone.
	gate    sync.RWMutex
	now     *process
	pause   time.Duration
	retryAt time.Time
}

func (k *keeper) use(source string, list []Target) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if slices.Equal(k.targets[source], list) {
		return
	}
	if k.dirty = true; len(list) > 0 {
		k.targets[source] = list
		return
	}
	delete(k.targets, source)
	if len(k.targets) == 0 {
		go func() {
			k.gate.Lock()
			defer k.gate.Unlock()
			if len(k.wanted()) == 0 {
				k.stop()
			}
		}()
	}
}

// wanted lists all databases without repeats, always in the same order.
func (k *keeper) wanted() []Target {
	k.mu.Lock()
	defer k.mu.Unlock()
	var out []Target
	for _, source := range slices.Sorted(maps.Keys(k.targets)) {
		for _, t := range k.targets[source] {
			if !slices.Contains(out, t) {
				out = append(out, t)
			}
		}
	}
	return out
}

func (k *keeper) stop() {
	if k.now != nil {
		k.now.stop()
		k.now = nil
		k.log.Info("the exporter is stopped")
	}
}

// ready starts the exporter if it does not run, or if it does not know all databases yet.
func (k *keeper) ready() error {
	k.gate.Lock()
	defer k.gate.Unlock()
	k.mu.Lock()
	dirty := k.dirty
	k.dirty = false
	k.mu.Unlock()
	if k.now != nil && k.now.dead() {
		if time.Since(k.now.started) > healthy {
			k.pause = 0
		}
		k.pause = min(max(2*k.pause, firstPause), maxPause)
		k.retryAt = time.Now().Add(k.pause)
		k.log.Error("the exporter has stopped by itself", "said", k.now.lastWords(), "again_in", k.pause.String())
		k.now.clean()
		k.now = nil
	}
	if k.now != nil && !dirty {
		return nil
	}
	if time.Now().Before(k.retryAt) {
		return ErrDown
	}
	// Several sources come together when the agent starts. One start is enough for them.
	time.Sleep(together)
	k.mu.Lock()
	k.dirty = false
	k.mu.Unlock()
	k.stop()
	list := k.wanted()
	if len(list) == 0 {
		return ErrDown // the source was removed a moment ago
	}
	p, err := start(k.path, k.kind, list, k.log)
	if err != nil {
		k.pause = min(max(2*k.pause, firstPause), maxPause)
		k.retryAt = time.Now().Add(k.pause)
		k.log.Error("the exporter does not start", "error", err, "again_in", k.pause.String())
		return cmp.Or(onlyKernel(err), ErrDown)
	}
	k.now = p
	k.log.Info("the exporter is started", "databases", len(list), "pid", p.pid)
	return nil
}

func onlyKernel(err error) error {
	if errors.Is(err, ErrKernel) {
		return ErrKernel
	}
	return nil
}

func (k *keeper) read(ctx context.Context, t Target, limit int64) ([]byte, error) {
	if err := k.ready(); err != nil {
		return nil, err
	}
	k.gate.RLock()
	defer k.gate.RUnlock()
	p := k.now
	if p == nil {
		return nil, ErrDown
	}
	at := time.Now()
	raw, err := p.get(ctx, k.kind.path(t), limit)
	if err != nil {
		if ctx.Err() == nil && p.dead() {
			err = ErrDown
		}
		return nil, err
	}
	if up(raw, k.kind.up) {
		if k.name == Postgres && errors.Is(p.why(k.kind.target(t), at, 0), ErrGrant) {
			return raw, ErrGrant
		}
		return raw, nil
	}
	if why := said(raw); why != "" {
		return nil, reason(why)
	}
	return nil, cmp.Or(p.why(k.kind.target(t), at, lateWords), ErrFailed)
}
