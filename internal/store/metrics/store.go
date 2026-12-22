// Package metrics keeps the metrics of one project in a Prometheus TSDB and answers
// PromQL queries over the stores of several projects.
package metrics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"

	"github.com/oklog/ulid/v2"
	"github.com/prometheus/prometheus/model/labels"
	value64 "github.com/prometheus/prometheus/model/value"
	"github.com/prometheus/prometheus/storage"
	"github.com/prometheus/prometheus/tsdb"
	"github.com/prometheus/prometheus/tsdb/chunks"
	"github.com/prometheus/prometheus/tsdb/wlog"
	"github.com/prometheus/prometheus/util/compression"
)

const (
	// Window is how late a point may come: agents send their buffer after a break.
	Window = 24 * time.Hour

	minBlock = 2 * time.Hour
	maxBlock = 54 * time.Hour

	// A store with standard buffers takes about 5 MB, with small ones 0.6 MB.
	smallStore       = 50_000 // series
	smallStripes     = 1024
	smallWriteBuffer = 64 << 10

	// One commit holds the lock of the log, so a large request is written in parts.
	commitEvery = 10_000
)

// Reason says why a point was not written.
type Reason string

// Reasons of the store.
const (
	TooOld      Reason = "too_old"
	SeriesLimit Reason = "series_limit"
	OrgLimit    Reason = "org_series_limit"
	Duplicate   Reason = "duplicate"
	Invalid     Reason = "invalid"
)

// Point is a value at a time in Unix milliseconds.
type Point struct {
	T int64
	V float64
}

// Series is a set of points with the same labels, in the order of time.
type Series struct {
	Labels labels.Labels
	Points []Point
}

// Counter counts the active series of all stores of an organization.
type Counter struct {
	n     atomic.Int64
	limit int64
}

// NewCounter makes a counter with a limit.
func NewCounter(limit int) *Counter { return &Counter{limit: int64(limit)} }

// Keep is how long points live.
type Keep struct {
	For        time.Duration
	Downsample Downsample
}

// Options configure a store.
type Options struct {
	Log       *slog.Logger
	Now       func() time.Time
	Keep      Keep
	MaxSeries int
	Org       *Counter
}

// Store is the TSDB of one project.
type Store struct {
	db       *tsdb.DB
	thin     *thin
	now      func() time.Time
	keep     atomic.Pointer[Keep]
	guard    *guard
	unsynced atomic.Bool // there are points that a power cut would destroy
}

// Open opens or creates a store in a directory. After a crash it reads the log first.
func Open(dir string, o Options) (*Store, error) {
	s := &Store{now: o.Now, guard: &guard{limit: int64(o.MaxSeries), org: o.Org}}
	s.SetKeep(o.Keep)

	before, err := inspect(dir)
	if err == nil {
		s.thin, err = openThin(filepath.Join(dir, ThinDir), o.Log)
	}
	if err != nil {
		return nil, fmt.Errorf("open metrics: %w", err)
	}
	opts := tsdb.DefaultOptions()
	opts.MinBlockDuration = minBlock.Milliseconds()
	opts.MaxBlockDuration = maxBlock.Milliseconds()
	opts.OutOfOrderTimeWindow = Window.Milliseconds()
	opts.WALCompression = compression.Snappy
	opts.NoLockfile = true // the whole data directory has a lock
	opts.SeriesLifecycleCallback = s.guard
	opts.BlocksToDelete = s.expired
	if before < smallStore {
		opts.StripeSize = smallStripes
		opts.HeadChunksWriteBufferSize = smallWriteBuffer
	}
	db, err := tsdb.Open(dir, o.Log, nil, opts, nil)
	if err != nil {
		s.guard.release()
		return nil, fmt.Errorf("open metrics: %w", errors.Join(err, s.thin.close()))
	}
	s.db = db
	s.guard.on.Store(true)
	return s, nil
}

// Close writes everything to disk and releases the memory.
func (s *Store) Close() error {
	err := errors.Join(s.db.Close(), s.thin.close())
	s.guard.release()
	return err
}

// SetKeep changes how long points live. Blocks are deleted by the next Maintain
// or by the store itself within a minute.
func (s *Store) SetKeep(k Keep) { s.keep.Store(&k) }

func (s *Store) cutoff() int64 { return s.now().Add(-s.keep.Load().For).UnixMilli() }

// rawCutoff is where the original points end. Points that are not downsampled yet stay.
func (s *Store) rawCutoff() int64 {
	cutoff := s.cutoff()
	if d := s.keep.Load().Downsample; d.After > 0 {
		cutoff = max(cutoff, min(s.now().Add(-d.After).UnixMilli(), s.thin.info().Until))
	}
	return cutoff
}

// expired chooses blocks to delete. The rule of Prometheus counts from the newest block, so
// the data of a project that has gone silent would stay forever; this one counts from now.
func (s *Store) expired(blocks []*tsdb.Block) map[ulid.ULID]struct{} {
	cutoff, raw := s.cutoff(), s.rawCutoff()
	out := map[ulid.ULID]struct{}{}
	var early []ulid.ULID // those whose place the downsampled points take
	var end int64
	for _, b := range blocks {
		switch m := b.Meta(); {
		case m.Compaction.Deletable || m.MaxTime <= cutoff:
			out[m.ULID] = struct{}{}
		case m.MaxTime <= raw:
			early = append(early, m.ULID)
			end = max(end, m.MaxTime)
		}
	}
	if len(early) == 0 {
		return out
	}
	// Queries have to know about it before the blocks are gone.
	if err := s.thin.change(func(i *thinInfo) { i.RawFrom = max(i.RawFrom, end) }); err != nil {
		s.thin.log.Error("downsampled metrics cannot replace the original ones", "error", err)
		return out
	}
	for _, id := range early {
		out[id] = struct{}{}
	}
	return out
}

// Maintain downsamples old points, merges blocks and deletes the expired ones.
func (s *Store) Maintain(ctx context.Context) error {
	if err := s.thinOut(ctx); err != nil {
		return err
	}
	if err := s.db.Compact(ctx); err != nil {
		return err
	}
	// It also looks for expired blocks, Compact does that only after a merge.
	return s.db.CompactOOOHead(ctx)
}

// Expired reports that there is nothing worth keeping. Data that has not got into a block yet
// cannot be deleted from the log, so the owner of the store deletes it as a whole.
func (s *Store) Expired() bool {
	cutoff := s.cutoff()
	return s.db.Head().MaxTime() <= cutoff && s.thin.newest() <= cutoff &&
		!slices.ContainsFunc(s.db.Blocks(), func(b *tsdb.Block) bool { return b.Meta().MaxTime > cutoff })
}

// Series is the number of active series: those with points in the last hours.
func (s *Store) Series() int { return int(s.guard.n.Load()) }

// Append writes points. What cannot be written is counted by reason; an error means that
// nothing is known about the rest and the sender has to repeat the request.
func (s *Store) Append(ctx context.Context, series []Series) (map[Reason]int, error) {
	b := batch{ctx: ctx, db: s.db, rejected: map[Reason]int{}}
	for _, one := range series {
		if err := b.add(one); err != nil {
			return b.rejected, errors.Join(fmt.Errorf("write metrics: %w", err), b.cancel())
		}
	}
	if err := b.commit(); err != nil {
		return b.rejected, fmt.Errorf("write metrics: %w", err)
	}
	s.unsynced.Store(true)
	return b.rejected, nil
}

// End marks the series that have a value of a label as finished: queries stop seeing them at once,
// not in five minutes. It is for data that goes to another store from now on.
func (s *Store) End(ctx context.Context, name, value string) error {
	idx, err := s.db.Head().Index()
	if err != nil {
		return err
	}
	defer func() { _ = idx.Close() }()
	p, err := idx.Postings(ctx, name, value)
	if err != nil {
		return err
	}
	// The last point may have come in this very millisecond.
	end := []Point{{s.now().UnixMilli() + 1, math.Float64frombits(value64.StaleNaN)}}
	var list []Series
	var b labels.ScratchBuilder
	for p.Next() {
		if err := idx.Series(p.At(), &b, nil); err == nil { // else it was removed meanwhile
			list = append(list, Series{Labels: b.Labels(), Points: end})
		}
	}
	if err := p.Err(); err != nil {
		return err
	}
	_, err = s.Append(ctx, list)
	return err
}

// Unsynced reports whether there is something for Sync.
func (s *Store) Unsynced() bool { return s.unsynced.Load() }

// Sync makes the disk keep what has been written so far. The log of Prometheus survives a crash
// of the process, but the system itself writes it to the disk only in half a minute.
func (s *Store) Sync() error {
	if !s.unsynced.Swap(false) {
		return nil
	}
	var errs []error
	for _, name := range []string{"wal", wlog.WblDirName} { // points in the order of time, and late ones
		dir := filepath.Join(s.db.Dir(), name)
		// Only the last file changes: the previous ones are synced when they are finished.
		_, last, err := wlog.Segments(dir)
		if errors.Is(err, os.ErrNotExist) || err == nil && last < 0 {
			continue
		}
		if err == nil {
			err = syncFile(wlog.SegmentName(dir, last))
		}
		errs = append(errs, err)
	}
	err := errors.Join(errs...)
	if err != nil {
		s.unsynced.Store(true)
		return fmt.Errorf("sync metrics: %w", err)
	}
	return nil
}

func syncFile(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0) //nolint:gosec // a file of our own directory
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

// batch is a request that is being written. An appender must always be finished: the store
// waits for it before it merges blocks.
type batch struct {
	ctx      context.Context
	db       *tsdb.DB
	app      storage.Appender // nil between the parts
	pending  int
	rejected map[Reason]int
}

func (b *batch) add(one Series) error {
	var ref storage.SeriesRef
	for i, p := range one.Points {
		if b.app == nil {
			b.app, ref = b.db.Appender(b.ctx), 0
		}
		next, err := b.app.Append(ref, one.Labels, p.T, p.V)
		if err != nil {
			reason, ok := reasonOf(err)
			switch {
			case !ok:
				return err
			case reason == SeriesLimit || reason == OrgLimit || reason == Invalid:
				b.rejected[reason] += len(one.Points) - i // it is about the series, not the point
				return nil
			}
			b.rejected[reason]++
			continue
		}
		ref = next
		if b.pending++; b.pending >= commitEvery {
			if err := b.commit(); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *batch) commit() error {
	if b.app == nil {
		return nil
	}
	app := b.app
	b.app, b.pending = nil, 0
	return app.Commit()
}

func (b *batch) cancel() error {
	if b.app == nil {
		return nil
	}
	return b.app.Rollback()
}

func reasonOf(err error) (Reason, bool) {
	switch {
	case errors.Is(err, errSeriesLimit):
		return SeriesLimit, true
	case errors.Is(err, errOrgLimit):
		return OrgLimit, true
	case errors.Is(err, storage.ErrTooOldSample), errors.Is(err, storage.ErrOutOfBounds), errors.Is(err, storage.ErrOutOfOrderSample):
		return TooOld, true
	case errors.Is(err, storage.ErrDuplicateSampleForTimestamp):
		return Duplicate, true
	case errors.Is(err, tsdb.ErrInvalidSample):
		return Invalid, true
	}
	return "", false
}

var (
	errSeriesLimit = errors.New("too many series in the project")
	errOrgLimit    = errors.New("too many series in the organization")
)

// guard counts the series in memory and refuses new ones above the limits.
type guard struct {
	on    atomic.Bool // off while the log is read: those series were accepted before
	n     atomic.Int64
	limit int64
	org   *Counter
}

// PreCreation implements tsdb.SeriesLifecycleCallback.
func (g *guard) PreCreation(labels.Labels) error {
	switch {
	case !g.on.Load():
		return nil
	case g.n.Load() >= g.limit:
		return errSeriesLimit
	case g.org.n.Load() >= g.org.limit:
		return errOrgLimit
	}
	return nil
}

// PostCreation implements tsdb.SeriesLifecycleCallback.
func (g *guard) PostCreation(labels.Labels) {
	g.n.Add(1)
	g.org.n.Add(1)
}

// PostDeletion implements tsdb.SeriesLifecycleCallback.
func (g *guard) PostDeletion(gone map[chunks.HeadSeriesRef]labels.Labels) {
	g.n.Add(-int64(len(gone)))
	g.org.n.Add(-int64(len(gone)))
}

func (g *guard) release() { g.org.n.Add(-g.n.Swap(0)) }

// inspect checks the blocks before the engine opens them and returns the number of series in
// the largest one. The engine finds broken blocks itself, but then it does not close the files
// it has already opened, and a broken store is tried again and again.
func inspect(dir string) (series uint64, err error) {
	files, _ := filepath.Glob(filepath.Join(dir, "*", "meta.json")) // the pattern is valid
	broken := map[ulid.ULID]error{}
	merged := map[ulid.ULID]bool{}
	for _, f := range files {
		raw, err := os.ReadFile(f) //nolint:gosec // inside the data directory
		var m tsdb.BlockMeta
		if err != nil || json.Unmarshal(raw, &m) != nil {
			continue // the engine skips such a block too
		}
		b, err := tsdb.OpenBlock(nil, filepath.Dir(f), nil, nil)
		if err != nil {
			broken[m.ULID] = err
			continue
		}
		if err := b.Close(); err != nil {
			return 0, err
		}
		series = max(series, m.Stats.NumSeries)
		for _, p := range m.Compaction.Parents {
			merged[p.ULID] = true // it does not matter any more, a larger block has its data
		}
	}
	var errs []error
	for id, err := range broken {
		if !merged[id] {
			errs = append(errs, fmt.Errorf("block %s: %w", id, err))
		}
	}
	return series, errors.Join(errs...)
}
