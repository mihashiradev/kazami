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
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mihashiradev/kazami/internal/store/metrics"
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

// Options configure a manager.
type Options struct {
	Dir string // the data directory
	Log *slog.Logger
	Now func() time.Time
	// Retention tells how long the metrics of a store live, or ErrUnknown.
	Retention func(ctx context.Context, k Key) (time.Duration, error)
	// Limits of active series.
	ProjectSeries, OrgSeries int
}

// Manager owns all stores of the hub.
type Manager struct {
	o       Options
	opening chan struct{}

	mu      sync.Mutex
	closed  bool
	stores  map[Key]*entry
	orgs    map[string]*metrics.Counter
	errors  uint64
	openers sync.WaitGroup
}

// entry is a store that is open, is being opened, has failed to open or is being closed.
type entry struct {
	ready   chan struct{} // closed when the opening is over
	store   *metrics.Store
	err     error
	retryAt time.Time

	refs      int
	closing   bool
	drained   chan struct{} // closed when nobody uses a closing store
	gone      chan struct{} // closed when the entry is out of the map
	lastWrite time.Time
	lastRead  time.Time
}

// New makes a manager. Nothing is opened yet.
func New(o Options) *Manager {
	return &Manager{o: o, opening: make(chan struct{}, runtime.GOMAXPROCS(0)), stores: map[Key]*entry{}, orgs: map[string]*metrics.Counter{}}
}

func (m *Manager) root() string { return filepath.Join(m.o.Dir, "data") }

func (m *Manager) trash() string { return filepath.Join(m.o.Dir, "trash") }

func (m *Manager) path(k Key) string { return filepath.Join(m.root(), k.Org, k.Store) }

// Ref is a store in use. It cannot be closed before Release.
type Ref struct {
	*metrics.Store
	m    *Manager
	e    *entry
	once sync.Once
}

// Release lets the manager close the store again.
func (r *Ref) Release() {
	r.once.Do(func() {
		r.m.mu.Lock()
		defer r.m.mu.Unlock()
		if r.e.refs--; r.e.refs == 0 && r.e.closing {
			close(r.e.drained)
		}
	})
}

type use int

const (
	reading use = iota
	writing
	keeping // the daily round, it does not make a store look busy
)

// Write opens a store for new data and creates it if needed.
func (m *Manager) Write(ctx context.Context, k Key) (*Ref, error) { return m.acquire(ctx, k, writing) }

// Read opens a store for queries. ErrNoData means that there is nothing to read.
func (m *Manager) Read(ctx context.Context, k Key) (*Ref, error) { return m.acquire(ctx, k, reading) }

func (m *Manager) acquire(ctx context.Context, k Key, why use) (*Ref, error) {
	for {
		m.mu.Lock()
		if m.closed {
			m.mu.Unlock()
			return nil, ErrBusy
		}
		e := m.stores[k]
		if e == nil {
			if why != writing && !exists(filepath.Join(m.path(k), metricsDir)) {
				m.mu.Unlock()
				return nil, ErrNoData
			}
			e = &entry{ready: make(chan struct{}), drained: make(chan struct{}), gone: make(chan struct{})}
			m.stores[k] = e
			m.openers.Add(1)
			// The next request needs the store even if this one gives up.
			go m.open(context.WithoutCancel(ctx), k, e)
		}
		wait := e.ready
		if e.closing {
			wait = e.gone
		}
		m.mu.Unlock()

		select {
		case <-wait:
		case <-ctx.Done():
			return nil, fmt.Errorf("%w: %w", ErrBusy, ctx.Err())
		}

		m.mu.Lock()
		switch now := m.o.Now(); {
		case e.closing:
			m.mu.Unlock()
			continue
		case e.err != nil:
			err := e.err
			if errors.Is(err, ErrUnknown) || !now.Before(e.retryAt) {
				if m.stores[k] == e {
					delete(m.stores, k)
				}
				if !errors.Is(err, ErrUnknown) {
					m.mu.Unlock()
					continue
				}
			}
			m.mu.Unlock()
			return nil, err
		default:
			e.refs++
			switch why {
			case writing:
				e.lastWrite = now
			case reading:
				e.lastRead = now
			}
			m.mu.Unlock()
			return &Ref{Store: e.store, m: m, e: e}, nil
		}
	}
}

func (m *Manager) open(ctx context.Context, k Key, e *entry) {
	defer m.openers.Done()
	m.opening <- struct{}{}
	defer func() { <-m.opening }()

	store, err := m.openStore(ctx, k)
	if err != nil && !errors.Is(err, ErrUnknown) {
		m.o.Log.ErrorContext(ctx, "store cannot be opened", "org_id", k.Org, "store_id", k.Store, "error", err)
		err = fmt.Errorf("%w: %w", ErrBroken, err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil && !errors.Is(err, ErrUnknown) {
		m.errors++
	}
	e.store, e.err, e.retryAt = store, err, m.o.Now().Add(retryAfter)
	close(e.ready)
}

// openStore turns a panic of the engine on broken files into an error: other projects must work.
func (m *Manager) openStore(ctx context.Context, k Key) (s *metrics.Store, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v\n%s", p, debug.Stack())
		}
	}()
	keep, err := m.o.Retention(ctx, k)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(m.path(k), metricsDir)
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
		Log: m.o.Log.With("store_id", k.Store), Now: m.o.Now, Retention: keep, MaxSeries: m.o.ProjectSeries, Org: org,
	})
}

// shut closes a store and then calls after, while nobody can open the store again.
func (m *Manager) shut(ctx context.Context, k Key, only func(*entry) bool, after func() error) error {
	m.mu.Lock()
	e := m.stores[k]
	for e != nil && e.closing {
		m.mu.Unlock()
		select {
		case <-e.gone:
		case <-ctx.Done():
			return ctx.Err()
		}
		m.mu.Lock()
		e = m.stores[k]
	}
	if e != nil {
		// Wait for the opening: an entry has no store before that.
		m.mu.Unlock()
		select {
		case <-e.ready:
		case <-ctx.Done():
			return ctx.Err()
		}
		m.mu.Lock()
		if m.stores[k] != e || e.closing {
			m.mu.Unlock()
			return m.shut(ctx, k, only, after)
		}
	}
	if e == nil || only != nil && !only(e) {
		if only != nil {
			m.mu.Unlock()
			return nil
		}
		ready := make(chan struct{})
		close(ready)
		e = &entry{ready: ready, drained: make(chan struct{}), gone: make(chan struct{})}
		m.stores[k] = e
	}
	e.closing = true
	if e.refs == 0 {
		close(e.drained)
	}
	m.mu.Unlock()

	<-e.drained // queries have a timeout, so this ends
	var err error
	if e.store != nil {
		err = e.store.Close()
	}
	if after != nil {
		err = errors.Join(err, after())
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.stores, k)
	close(e.gone)
	return err
}

// Drop takes the data of a deleted project away. The files stay in the trash for a day.
func (m *Manager) Drop(ctx context.Context, k Key) error {
	return m.shut(ctx, k, nil, func() error { return m.discard(k) })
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
	m.mu.Lock()
	var list []*Ref
	for _, e := range m.stores {
		if e.store != nil && !e.closing && e.store.Unsynced() {
			e.refs++
			list = append(list, &Ref{Store: e.store, m: m, e: e})
		}
	}
	m.mu.Unlock()
	for _, r := range list {
		if err := r.Sync(); err != nil {
			m.o.Log.ErrorContext(ctx, "new metrics are not on the disk yet", "error", err)
		}
		r.Release()
	}
}

// CloseIdle closes the stores that nobody writes to or reads from.
func (m *Manager) CloseIdle(ctx context.Context) {
	now := m.o.Now()
	idle := func(e *entry) bool {
		return e.store != nil && e.refs == 0 && now.Sub(e.lastWrite) >= idleWrite && now.Sub(e.lastRead) >= idleRead
	}
	m.mu.Lock()
	var list []Key
	for k, e := range m.stores {
		if !e.closing && idle(e) {
			list = append(list, k)
		}
	}
	m.mu.Unlock()
	for _, k := range list {
		if err := m.shut(ctx, k, idle, nil); err != nil {
			m.o.Log.ErrorContext(ctx, "store did not close well", "store_id", k.Store, "error", err)
		}
	}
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
	ref, err := m.acquire(ctx, k, keeping)
	if errors.Is(err, ErrNoData) {
		return nil
	}
	if err != nil {
		return err
	}
	ref.SetRetention(keep)
	err = ref.Maintain(ctx)
	ref.Release()
	if err != nil {
		return err
	}
	// A project that has gone silent loses its last data here.
	expired := func(e *entry) bool { return e.store != nil && e.refs == 0 && e.store.Expired() }
	if err := m.shut(ctx, k, expired, func() error { return m.remove(k) }); err != nil {
		return err
	}
	m.CloseIdle(ctx) // it was opened only for this
	return nil
}

func (m *Manager) remove(k Key) error {
	if err := os.RemoveAll(filepath.Join(m.path(k), metricsDir)); err != nil {
		return err
	}
	_ = os.Remove(m.path(k)) // only if it is empty
	_ = os.Remove(filepath.Join(m.root(), k.Org))
	return nil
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

// Size is the space that a store takes on disk, or a whole organization if k has no store.
func (m *Manager) Size(k Key) (int64, error) {
	var total int64
	err := filepath.WalkDir(m.path(k), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			var info fs.FileInfo
			// d.Info() is out of date on Windows while the file is open.
			if info, err = os.Stat(path); err == nil {
				total += info.Size()
			}
		}
		if errors.Is(err, fs.ErrNotExist) {
			return nil // a merge has just removed it
		}
		return err
	})
	return total, err
}

// Stats describes the stores that are open now.
type Stats struct {
	Open   int
	Series int
	Errors uint64 // failed openings since the start
}

// Stats counts open stores and their active series.
func (m *Manager) Stats() Stats {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := Stats{Errors: m.errors}
	for _, e := range m.stores {
		if e.store != nil && !e.closing {
			out.Open++
			out.Series += e.store.Series()
		}
	}
	return out
}

// Close closes all stores. New requests get ErrBusy.
func (m *Manager) Close(ctx context.Context) error {
	m.mu.Lock()
	m.closed = true
	m.mu.Unlock()
	m.openers.Wait()
	m.mu.Lock()
	keys := make([]Key, 0, len(m.stores))
	for k := range m.stores {
		keys = append(keys, k)
	}
	m.mu.Unlock()

	errs := make([]error, len(keys))
	var wg sync.WaitGroup
	for i, k := range keys {
		wg.Go(func() {
			m.opening <- struct{}{} // not all at once: every store writes to the disk
			defer func() { <-m.opening }()
			errs[i] = m.shut(ctx, k, nil, nil)
		})
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
		return errors.Join(errs...)
	case <-ctx.Done():
		return fmt.Errorf("stores did not close in time: %w", ctx.Err())
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
