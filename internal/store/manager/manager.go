// Package manager opens the stores of projects when they are needed, closes the idle ones and
// deletes what has outlived its retention.
package manager

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mihashiradev/kazami/internal/store/logs"
	"github.com/mihashiradev/kazami/internal/store/metrics"
	"github.com/mihashiradev/kazami/internal/store/traces"
	"github.com/mihashiradev/kazami/internal/store/vlog"
)

const (
	idleWrite  = time.Hour
	idleRead   = 10 * time.Minute
	retryAfter = time.Minute // before opening a broken store again

	tidyEvery = time.Minute
	// A power cut destroys what came after the last sync. Agents repeat the last 30 seconds.
	syncEvery     = 5 * time.Second
	maintainEvery = 24 * time.Hour
	trashFor      = 24 * time.Hour

	metricsDir = "metrics"
	logsDir    = "logs"
	tracesDir  = "traces"
)

// Unbound is the store of an organization for data that belongs to no project.
const Unbound = "_unbound"

// Errors.
var (
	// ErrBusy means that the store is being closed or opened; the sender should repeat.
	ErrBusy = errors.New("the store is busy")
	// ErrNoData means that nothing has been written to the project yet.
	ErrNoData = errors.New("the store does not exist yet")
	// ErrUnknown means that the project has been deleted.
	ErrUnknown = errors.New("there is no such project")
	// ErrBroken means that the store cannot be opened.
	ErrBroken = errors.New("the store cannot be opened")
)

// Key names a store. Org and Store are ids that are never used again.
type Key struct{ Org, Store string }

func (k Key) String() string { return k.Org + "/" + k.Store }

// Keep is how long the data of a store lives.
type Keep struct {
	Metrics      metrics.Keep
	Logs, Traces time.Duration
}

// Options configure a manager.
type Options struct {
	Dir string // the data directory
	Log *slog.Logger
	Now func() time.Time
	// Retention tells how long the data of a store lives, or ErrUnknown.
	Retention func(ctx context.Context, k Key) (Keep, error)
	// Limits of active series.
	ProjectSeries, OrgSeries int
}

// Manager owns all stores of the hub. The metrics, the logs and the traces of a project are three stores.
type Manager struct {
	o       Options
	metrics *pool[*metrics.Store]
	logs    *pool[*logs.Store]
	traces  *pool[*traces.Store]

	mu   sync.Mutex
	orgs map[string]*metrics.Counter
}

// New makes a manager. Nothing is opened yet.
func New(o Options) *Manager {
	m := &Manager{o: o, orgs: map[string]*metrics.Counter{}}
	opening := make(chan struct{}, runtime.GOMAXPROCS(0))
	m.metrics = &pool[*metrics.Store]{kind: metricsDir, log: o.Log, now: o.Now, path: m.path, engine: m.openMetrics, opening: opening, stores: map[Key]*entry[*metrics.Store]{}}
	m.logs = &pool[*logs.Store]{kind: logsDir, log: o.Log, now: o.Now, path: m.path, engine: m.openLogs, opening: opening, stores: map[Key]*entry[*logs.Store]{}}
	m.traces = &pool[*traces.Store]{kind: tracesDir, log: o.Log, now: o.Now, path: m.path, engine: m.openTraces, opening: opening, stores: map[Key]*entry[*traces.Store]{}}
	return m
}

func (m *Manager) root() string { return filepath.Join(m.o.Dir, "data") }

func (m *Manager) trash() string { return filepath.Join(m.o.Dir, "trash") }

func (m *Manager) path(k Key) string { return filepath.Join(m.root(), k.Org, k.Store) }

// Ref is a store of metrics in use. It cannot be closed before Release.
type Ref struct {
	*metrics.Store
	*lease
}

// LogRef is a store of logs in use.
type LogRef struct {
	*logs.Store
	*lease
}

// TraceRef is a store of traces in use.
type TraceRef struct {
	*traces.Store
	*lease
}

func (m *Manager) ref(ctx context.Context, k Key, why use) (*Ref, error) {
	s, l, err := m.metrics.acquire(ctx, k, why)
	if err != nil {
		return nil, err
	}
	return &Ref{s, l}, nil
}

func (m *Manager) logRef(ctx context.Context, k Key, why use) (*LogRef, error) {
	s, l, err := m.logs.acquire(ctx, k, why)
	if err != nil {
		return nil, err
	}
	return &LogRef{s, l}, nil
}

func (m *Manager) traceRef(ctx context.Context, k Key, why use) (*TraceRef, error) {
	s, l, err := m.traces.acquire(ctx, k, why)
	if err != nil {
		return nil, err
	}
	return &TraceRef{s, l}, nil
}

// Write opens the metrics of a project for new data and creates the store if needed.
func (m *Manager) Write(ctx context.Context, k Key) (*Ref, error) { return m.ref(ctx, k, writing) }

// Read opens the metrics for queries. ErrNoData means that there is nothing to read.
func (m *Manager) Read(ctx context.Context, k Key) (*Ref, error) { return m.ref(ctx, k, reading) }

// Open returns the metrics of a project only if the store is open already, nil otherwise.
func (m *Manager) Open(k Key) *Ref {
	s, l := m.metrics.peek(k)
	if l == nil {
		return nil
	}
	return &Ref{s, l}
}

// OpenLogs is Open for logs.
func (m *Manager) OpenLogs(k Key) *LogRef {
	s, l := m.logs.peek(k)
	if l == nil {
		return nil
	}
	return &LogRef{s, l}
}

// End finishes the series that have a value of a label, see metrics.Store.End. A store that is
// not open has had no data lately, so there is nothing to finish.
func (m *Manager) End(ctx context.Context, k Key, name, value string) error {
	ref := m.Open(k)
	if ref == nil {
		return nil
	}
	defer ref.Release()
	return ref.End(ctx, name, value)
}

// Broken is a store that could not be opened.
type Broken struct {
	Key
	Kind string // metrics, logs or traces
}

// Broken lists the stores that could not be opened.
func (m *Manager) Broken() (out []Broken) {
	for _, k := range m.metrics.broken() {
		out = append(out, Broken{k, metricsDir})
	}
	for _, k := range m.logs.broken() {
		out = append(out, Broken{k, logsDir})
	}
	for _, k := range m.traces.broken() {
		out = append(out, Broken{k, tracesDir})
	}
	return out
}

// WriteLogs is Write for logs.
func (m *Manager) WriteLogs(ctx context.Context, k Key) (*LogRef, error) {
	return m.logRef(ctx, k, writing)
}

// ReadLogs is Read for logs.
func (m *Manager) ReadLogs(ctx context.Context, k Key) (*LogRef, error) {
	return m.logRef(ctx, k, reading)
}

// WriteTraces is Write for traces.
func (m *Manager) WriteTraces(ctx context.Context, k Key) (*TraceRef, error) {
	return m.traceRef(ctx, k, writing)
}

// ReadTraces is Read for traces.
func (m *Manager) ReadTraces(ctx context.Context, k Key) (*TraceRef, error) {
	return m.traceRef(ctx, k, reading)
}

func (m *Manager) openMetrics(ctx context.Context, k Key, dir string) (*metrics.Store, error) {
	keep, err := m.o.Retention(ctx, k)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	m.mu.Lock()
	org := m.orgs[k.Org]
	if org == nil {
		org = metrics.NewCounter(m.o.OrgSeries)
		m.orgs[k.Org] = org
	}
	m.mu.Unlock()
	return metrics.Open(dir, metrics.Options{
		Log: m.o.Log.With("store_id", k.Store), Now: m.o.Now, Keep: keep.Metrics, MaxSeries: m.o.ProjectSeries, Org: org,
	})
}

func (m *Manager) openLogs(ctx context.Context, k Key, dir string) (*logs.Store, error) {
	keep, err := m.o.Retention(ctx, k)
	if err != nil {
		return nil, err
	}
	return logs.Open(dir, logs.Options{Now: m.o.Now, Retention: keep.Logs})
}

func (m *Manager) openTraces(ctx context.Context, k Key, dir string) (*traces.Store, error) {
	keep, err := m.o.Retention(ctx, k)
	if err != nil {
		return nil, err
	}
	return traces.Open(dir, traces.Options{Now: m.o.Now, Retention: keep.Traces})
}

// Drop takes the data of a deleted project away. The files stay in the trash for a day.
func (m *Manager) Drop(ctx context.Context, k Key) error {
	return m.metrics.shut(ctx, k, nil, func() error {
		return m.logs.shut(ctx, k, nil, func() error {
			return m.traces.shut(ctx, k, nil, func() error { return m.discard(k) })
		})
	})
}

// DropTraces deletes the traces of all projects at once.
func (m *Manager) DropTraces(ctx context.Context) error {
	keys, err := m.onDisk()
	if err != nil {
		return err
	}
	var errs []error
	for _, k := range keys {
		if dir := m.traces.dir(k); exists(dir) {
			errs = append(errs, m.traces.shut(ctx, k, nil, func() error { return os.RemoveAll(dir) }))
		}
		_ = os.Remove(m.path(k)) // only if it is empty
	}
	return errors.Join(errs...)
}

// DropOrg does the same with all data of a deleted organization.
func (m *Manager) DropOrg(ctx context.Context, org string) error {
	keys, err := m.onDisk()
	if err != nil {
		return err
	}
	for _, k := range keys {
		if k.Org == org {
			if err := m.Drop(ctx, k); err != nil {
				return err
			}
		}
	}
	return nil
}

func (m *Manager) discard(k Key) error {
	if !exists(m.path(k)) {
		return nil
	}
	if err := os.MkdirAll(m.trash(), 0o700); err != nil {
		return err
	}
	name := fmt.Sprintf("%d-%s-%s", m.o.Now().UnixMilli(), k.Org, k.Store)
	if err := os.Rename(m.path(k), filepath.Join(m.trash(), name)); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(m.root(), k.Org)) // only if it is empty
	return nil
}

// Replace puts a directory in the place of a store. The old one goes to the trash and stays there
// for a day. Nobody may use the store.
func (m *Manager) Replace(k Key, from string) error {
	if err := m.discard(k); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(m.path(k)), 0o700); err != nil {
		return err
	}
	return os.Rename(from, m.path(k))
}

// Run closes idle stores and does the daily round until ctx is done.
func (m *Manager) Run(ctx context.Context) error {
	tick := time.NewTicker(tidyEvery)
	defer tick.Stop()
	// The first round is soon after the start: it also removes what a crash left behind.
	next := m.o.Now().Add(tidyEvery)
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
		m.CloseIdle(ctx)
		if m.o.Now().Before(next) {
			continue
		}
		if err := m.Maintain(ctx, ""); err != nil && ctx.Err() == nil {
			m.o.Log.ErrorContext(ctx, "maintenance of stores failed", "error", err)
		}
		next = m.o.Now().Add(maintainEvery)
	}
}

// RunSync writes new points of all stores to the disk every few seconds.
func (m *Manager) RunSync(ctx context.Context) error {
	tick := time.NewTicker(syncEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			m.Sync(ctx)
		}
	}
}

// Sync writes new points of all stores to the disk.
func (m *Manager) Sync(ctx context.Context) {
	m.metrics.each((*metrics.Store).Unsynced, func(_ Key, s *metrics.Store) {
		if err := s.Sync(); err != nil {
			m.o.Log.ErrorContext(ctx, "new metrics are not on the disk yet", "error", err)
		}
	})
}

// CloseIdle closes the stores that nobody writes to or reads from.
func (m *Manager) CloseIdle(ctx context.Context) {
	m.metrics.closeIdle(ctx)
	m.logs.closeIdle(ctx)
	m.traces.closeIdle(ctx)
}

// Maintain applies retention to every store of an organization, or to all if org is empty. Files
// that belong to no project go to the trash.
func (m *Manager) Maintain(ctx context.Context, org string) error {
	keys, err := m.onDisk()
	if err != nil {
		return err
	}
	var errs []error
	for _, k := range keys {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if org != "" && k.Org != org {
			continue
		}
		if err := m.maintain(ctx, k); err != nil {
			errs = append(errs, fmt.Errorf("store %s: %w", k.Store, err))
		}
	}
	return errors.Join(append(errs, m.emptyTrash())...)
}

func (m *Manager) maintain(ctx context.Context, k Key) error {
	keep, err := m.o.Retention(ctx, k)
	if errors.Is(err, ErrUnknown) {
		m.o.Log.InfoContext(ctx, "data without a project goes to the trash", "org_id", k.Org, "store_id", k.Store)
		return m.Drop(ctx, k)
	}
	if err != nil {
		return err
	}
	err = errors.Join(m.maintainMetrics(ctx, k, keep.Metrics), maintainDays(ctx, m.logs, k, keep.Logs), maintainDays(ctx, m.traces, k, keep.Traces))
	m.CloseIdle(ctx)         // some were opened only for this
	_ = os.Remove(m.path(k)) // only if it is empty
	_ = os.Remove(filepath.Join(m.root(), k.Org))
	return err
}

func (m *Manager) maintainMetrics(ctx context.Context, k Key, keep metrics.Keep) error {
	ref, err := m.ref(ctx, k, keeping)
	if errors.Is(err, ErrNoData) {
		return nil
	}
	if err != nil {
		return err
	}
	ref.SetKeep(keep)
	err = ref.Maintain(ctx)
	ref.Release()
	if err != nil {
		return err
	}
	// A project that has gone silent loses its last data here.
	expired := func(e *entry[*metrics.Store]) bool { return e.open && e.refs == 0 && e.store.Expired() }
	return m.metrics.shut(ctx, k, expired, func() error { return os.RemoveAll(m.metrics.dir(k)) })
}

// daily is a store with a directory for every day.
type daily interface {
	Close() error
	Retention() time.Duration
}

// maintainDays deletes old days. An open store does it by itself, but it has to be opened again
// to learn another term.
func maintainDays[S daily](ctx context.Context, p *pool[S], k Key, keep time.Duration) error {
	if !exists(p.dir(k)) {
		return nil
	}
	same := false
	p.each(func(s S) bool { return s.Retention() == keep }, func(one Key, _ S) { same = same || one == k })
	if same {
		return nil
	}
	return p.shut(ctx, k, nil, func() error {
		dir := p.dir(k)
		if err := vlog.DropOld(dir, p.now(), keep); err != nil {
			return err
		}
		days, err := vlog.Days(dir)
		if err == nil && len(days) == 0 {
			err = os.RemoveAll(dir)
		}
		return err
	})
}

func (m *Manager) onDisk() ([]Key, error) {
	orgs, err := os.ReadDir(m.root())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Key
	for _, o := range orgs {
		list, err := os.ReadDir(filepath.Join(m.root(), o.Name()))
		if err != nil {
			return nil, err
		}
		for _, s := range list {
			out = append(out, Key{o.Name(), s.Name()})
		}
	}
	return out, nil
}

// Keys lists the stores that have data.
func (m *Manager) Keys() ([]Key, error) { return m.onDisk() }

// Parts tells what to copy beside metrics.
type Parts struct{ Logs, Traces bool }

// Snapshot makes a copy of the data of a store in a directory on the same disk, while it is being
// written. The files that do not change are links, so it is quick and takes little space.
func (m *Manager) Snapshot(ctx context.Context, k Key, dir string, with Parts) (err error) {
	defer func() {
		if r := recover(); r != nil { // the engine of logs and traces does not return errors
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	// Deletion of the project waits for the snapshot, but not for its upload.
	ref, err := m.ref(ctx, k, keeping)
	if err == nil {
		err = ref.Snapshot(ctx, filepath.Join(dir, metricsDir))
		ref.Release()
	}
	if err != nil && !errors.Is(err, ErrNoData) {
		return err
	}
	if with.Logs {
		lines, err := m.logRef(ctx, k, keeping)
		if err == nil {
			err = lines.Snapshot(filepath.Join(dir, logsDir))
			lines.Release()
		}
		if err != nil && !errors.Is(err, ErrNoData) {
			return err
		}
	}
	if with.Traces {
		spans, err := m.traceRef(ctx, k, keeping)
		if err == nil {
			err = spans.Snapshot(filepath.Join(dir, tracesDir))
			spans.Release()
		}
		if err != nil && !errors.Is(err, ErrNoData) {
			return err
		}
	}
	return nil
}

func (m *Manager) emptyTrash() error {
	list, err := os.ReadDir(m.trash())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	errs := []error{err}
	for _, d := range list {
		at, _, _ := strings.Cut(d.Name(), "-")
		ms, err := strconv.ParseInt(at, 10, 64)
		if err == nil && m.o.Now().Sub(time.UnixMilli(ms)) >= trashFor {
			errs = append(errs, os.RemoveAll(filepath.Join(m.trash(), d.Name())))
		}
	}
	return errors.Join(errs...)
}

// Sizes is the space that data takes on disk.
type Sizes struct{ Metrics, Logs, Traces int64 }

// Size measures a store, or a whole organization if k has no store.
func (m *Manager) Size(k Key) (Sizes, error) {
	total := map[string]int64{}
	depth := 1 // of the name of the kind in the path
	if k.Store == "" {
		depth = 2
	}
	root := m.path(k)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			var info fs.FileInfo
			// d.Info() is out of date on Windows while the file is open.
			if info, err = os.Stat(path); err == nil {
				parts := strings.Split(strings.TrimPrefix(path, root), string(filepath.Separator))
				if len(parts) > depth {
					total[parts[depth]] += info.Size()
				}
			}
		}
		if errors.Is(err, fs.ErrNotExist) {
			return nil // a merge has just removed it
		}
		return err
	})
	return Sizes{total[metricsDir], total[logsDir], total[tracesDir]}, err
}

// Kind describes stores of one kind.
type Kind struct {
	Open   int
	Errors uint64 // failed openings since the start
}

// Stats describes the stores that are open now.
type Stats struct {
	Metrics, Logs, Traces Kind
	Series                int
}

// Stats counts open stores and their active series.
func (m *Manager) Stats() Stats {
	out := Stats{Metrics: m.metrics.count(), Logs: m.logs.count(), Traces: m.traces.count()}
	m.metrics.each(func(*metrics.Store) bool { return true }, func(_ Key, s *metrics.Store) { out.Series += s.Series() })
	return out
}

// Close closes all stores. New requests get ErrBusy.
func (m *Manager) Close(ctx context.Context) error {
	done := make(chan error, 1)
	go func() {
		var logsErr, tracesErr error
		var wg sync.WaitGroup
		wg.Go(func() { logsErr = m.logs.close(ctx) })
		wg.Go(func() { tracesErr = m.traces.close(ctx) })
		err := m.metrics.close(ctx)
		wg.Wait()
		done <- errors.Join(err, logsErr, tracesErr)
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return fmt.Errorf("stores did not close in time: %w", ctx.Err())
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
