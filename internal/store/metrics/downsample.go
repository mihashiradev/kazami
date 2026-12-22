package metrics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/oklog/ulid/v2"
	"github.com/prometheus/common/model"
	"github.com/prometheus/prometheus/model/labels"
	value64 "github.com/prometheus/prometheus/model/value"
	"github.com/prometheus/prometheus/storage"
	"github.com/prometheus/prometheus/tsdb"
	"github.com/prometheus/prometheus/tsdb/chunkenc"
	"github.com/prometheus/prometheus/tsdb/chunks"
	"github.com/prometheus/prometheus/tsdb/fileutil"
	"github.com/prometheus/prometheus/tsdb/index"
	"github.com/prometheus/prometheus/tsdb/tombstones"
)

// Downsample tells how to thin old points out. The zero value turns it off.
type Downsample struct {
	After time.Duration // how long the original points live
	Step  time.Duration
}

const (
	// ThinDir is the directory with downsampled blocks, inside the directory of the store.
	ThinDir   = "downsampled"
	thinState = "state.json"

	thinDay = 24 * time.Hour
	// Late points may come for a day. After that a day does not change and can be downsampled.
	thinSettle = Window + time.Hour
	// Blocks of days are merged, so that a year is not hundreds of files.
	thinMerge = 10 * thinDay

	chunkPoints = 120
)

// Sets of downsampled points.
const (
	thinMain  = iota // averages of gauges, the last values of counters
	thinPeaks        // maximums of gauges, for max_over_time
	thinSets
)

var thinNames = [thinSets]string{"main", "max"}

// thin keeps downsampled points. They are only blocks on the disk, one for every day in every
// set, so they take no memory for active series.
type thin struct {
	dir string
	log *slog.Logger

	mu     sync.RWMutex
	state  thinInfo
	blocks [thinSets][]*tsdb.Block
}

// thinInfo is what the blocks themselves do not tell.
type thinInfo struct {
	// Until is the end of the last day that has been downsampled, 0 if there are none.
	Until int64 `json:"until"`
	// RawFrom is the end of the original points that have been deleted before their retention.
	RawFrom int64 `json:"rawFrom"`
	// Steps lists when the step changed.
	Steps []thinStep `json:"steps"`
}

type thinStep struct {
	From int64 `json:"from"`
	Step int64 `json:"step"`
}

func openThin(dir string, log *slog.Logger) (*thin, error) {
	t := &thin{dir: dir, log: log}
	raw, err := os.ReadFile(filepath.Join(dir, thinState)) //nolint:gosec // our own file
	if errors.Is(err, fs.ErrNotExist) {
		return t, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &t.state)
	}
	if err != nil {
		return nil, fmt.Errorf("read the state of downsampling: %w", err)
	}
	for set := range t.blocks {
		if err := t.load(set); err != nil {
			return nil, errors.Join(err, t.close())
		}
	}
	return t, nil
}

func (t *thin) set(n int) string { return filepath.Join(t.dir, thinNames[n]) }

// load opens the blocks of a set and removes what a crash has left behind.
func (t *thin) load(set int) error {
	list, err := os.ReadDir(t.set(set))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var drop []string
	merged := map[ulid.ULID]bool{}
	for _, d := range list {
		dir := filepath.Join(t.set(set), d.Name())
		if _, err := ulid.ParseStrict(d.Name()); err != nil {
			drop = append(drop, dir) // an unfinished block
			continue
		}
		b, err := tsdb.OpenBlock(nil, dir, nil, nil)
		if err != nil {
			// The other days are worth showing.
			t.log.Error("a downsampled block cannot be opened", "block", dir, "error", err)
			continue
		}
		t.blocks[set] = append(t.blocks[set], b)
		for _, p := range b.Meta().Compaction.Parents {
			merged[p.ULID] = true
		}
	}
	t.blocks[set] = slices.DeleteFunc(t.blocks[set], func(b *tsdb.Block) bool {
		// A block that is not in the state will be made again.
		if !merged[b.Meta().ULID] && b.MinTime() < t.state.Until {
			return false
		}
		drop = append(drop, b.Dir())
		err = errors.Join(err, b.Close())
		return true
	})
	for _, dir := range drop {
		err = errors.Join(err, os.RemoveAll(dir))
	}
	return err
}

func (t *thin) close() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	var errs []error
	for set := range t.blocks {
		for _, b := range t.blocks[set] {
			errs = append(errs, b.Close())
		}
		t.blocks[set] = nil
	}
	return errors.Join(errs...)
}

func (t *thin) info() thinInfo {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.state
}

// change writes the state to the disk first.
func (t *thin) change(edit func(*thinInfo)) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	next := t.state
	next.Steps = slices.Clone(next.Steps)
	edit(&next)
	raw, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(t.dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(t.dir, thinState)
	if err := writeSynced(path+".tmp", raw); err != nil {
		return err
	}
	if err := fileutil.Replace(path+".tmp", path); err != nil {
		return err
	}
	t.state = next
	return nil
}

func writeSynced(path string, raw []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600) //nolint:gosec // a file of our own directory
	if err != nil {
		return err
	}
	_, err = f.Write(raw)
	return errors.Join(err, f.Sync(), f.Close())
}

// step is the longest step of the days between two moments.
func (i thinInfo) step(from, to int64) (longest time.Duration) {
	for n, s := range i.Steps {
		if s.From <= to && (n == len(i.Steps)-1 || i.Steps[n+1].From > from) {
			longest = max(longest, time.Duration(s.Step)*time.Millisecond)
		}
	}
	return longest
}

// newest is the end of the last block, 0 if there are none.
func (t *thin) newest() (end int64) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	for set := range t.blocks {
		for _, b := range t.blocks[set] {
			end = max(end, b.MaxTime())
		}
	}
	return end
}

func (t *thin) add(set int, dir string) error {
	b, err := tsdb.OpenBlock(nil, dir, nil, nil)
	if err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.blocks[set] = append(t.blocks[set], b)
	return nil
}

// remove takes blocks away. Queries that read them now finish first.
func (t *thin) remove(set int, gone func(*tsdb.Block) bool) error {
	t.mu.Lock()
	var list []*tsdb.Block
	t.blocks[set] = slices.DeleteFunc(t.blocks[set], func(b *tsdb.Block) bool {
		if gone(b) {
			list = append(list, b)
			return true
		}
		return false
	})
	t.mu.Unlock()
	var errs []error
	for _, b := range list {
		errs = append(errs, b.Close(), os.RemoveAll(b.Dir()))
	}
	return errors.Join(errs...)
}

// queriers opens the blocks of a set between two moments, both included.
func (t *thin) queriers(set int, mint, maxt int64) (out []storage.Querier, err error) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	for _, b := range t.blocks[set] {
		if !b.OverlapsClosedInterval(mint, maxt) {
			continue
		}
		q, err := tsdb.NewBlockQuerier(b, mint, maxt)
		if err != nil {
			for _, open := range out {
				_ = open.Close()
			}
			return nil, err
		}
		out = append(out, q)
	}
	return out, nil
}

func floorTo(t int64, d time.Duration) int64 { return t - t%d.Milliseconds() }

// oldestRaw is the time of the first original point, MaxInt64 if there are none.
func (s *Store) oldestRaw() int64 {
	oldest := min(s.db.Head().MinTime(), s.db.Head().MinOOOTime())
	for _, b := range s.db.Blocks() {
		oldest = min(oldest, b.MinTime())
	}
	return oldest
}

// thinOut downsamples the days that cannot change any more, merges the blocks of days and deletes
// those that are past the retention.
func (s *Store) thinOut(ctx context.Context) error {
	d := s.keep.Load().Downsample
	cutoff := s.cutoff()
	if d.After > 0 && d.Step > 0 {
		from := s.thin.info().Until
		if from == 0 {
			from = s.oldestRaw()
		}
		// A store that has no points at all starts from the infinity and ends at once.
		from = floorTo(max(from, cutoff), thinDay)
		last := s.now().Add(-thinSettle).UnixMilli()
		for ; from <= last-thinDay.Milliseconds(); from += thinDay.Milliseconds() {
			if err := s.thinDay(ctx, from, d.Step); err != nil {
				return fmt.Errorf("downsample metrics: %w", err)
			}
		}
		if err := s.mergeThin(ctx); err != nil {
			return fmt.Errorf("merge downsampled metrics: %w", err)
		}
	}
	var errs []error
	for set := range thinSets {
		errs = append(errs, s.thin.remove(set, func(b *tsdb.Block) bool { return b.MaxTime() <= cutoff }))
	}
	return errors.Join(errs...)
}

// thinDay writes the blocks of one day.
func (s *Store) thinDay(ctx context.Context, from int64, step time.Duration) (err error) {
	to := from + thinDay.Milliseconds()
	// The end of the day before tells whether a counter goes on or begins.
	before := from - (step + lookback).Milliseconds()
	q, err := s.db.Querier(before, to-1)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, q.Close()) }()
	everything := labels.MustNewMatcher(labels.MatchEqual, "", "")

	// An index begins with the list of all its texts.
	seen := map[string]struct{}{}
	set := q.Select(ctx, false, &storage.SelectHints{Start: before, End: to - 1, Func: "series"}, everything)
	for set.Next() {
		set.At().Labels().Range(func(l labels.Label) {
			for _, text := range [2]string{l.Name, l.Value} {
				if _, ok := seen[text]; !ok {
					seen[strings.Clone(text)] = struct{}{}
				}
			}
		})
	}
	if err := set.Err(); err != nil {
		return err
	}
	symbols := make([]string, 0, len(seen))
	for text := range seen {
		symbols = append(symbols, text)
	}
	slices.Sort(symbols)

	var out [thinSets]*blockWriter
	defer func() {
		for _, w := range out {
			if w != nil {
				w.abort() // nothing after finish
			}
		}
	}()
	for n := range out {
		if out[n], err = newBlockWriter(ctx, s.thin.set(n), symbols, from, to); err != nil {
			return err
		}
	}
	var it chunkenc.Iterator
	var r reducer
	set = q.Select(ctx, true, &storage.SelectHints{Start: before, End: to - 1}, everything)
	for set.Next() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		series := set.At()
		ls := series.Labels()
		r.start(isCounter(ls.Get(model.MetricNameLabel)), step.Milliseconds())
		it = series.Iterator(it)
		for kind := it.Next(); kind != chunkenc.ValNone; kind = it.Next() {
			if kind != chunkenc.ValFloat {
				continue
			}
			if t, v := it.At(); t < from {
				r.recall(t, v)
			} else {
				r.add(t, v)
			}
		}
		if err := it.Err(); err != nil {
			return err
		}
		r.finish()
		if err := errors.Join(out[thinMain].add(ls, r.main), out[thinPeaks].add(ls, r.peaks)); err != nil {
			return err
		}
	}
	if err := set.Err(); err != nil {
		return err
	}
	var dirs [thinSets]string
	for n, w := range out {
		if dirs[n], err = w.finish(); err != nil {
			return err
		}
	}
	// The blocks count only after this. Until then the original points answer.
	ms := step.Milliseconds()
	for n, dir := range dirs {
		if dir != "" {
			if err := s.thin.add(n, dir); err != nil {
				return err
			}
		}
	}
	return s.thin.change(func(i *thinInfo) {
		i.Until = to
		if len(i.Steps) == 0 || i.Steps[len(i.Steps)-1].Step != ms {
			i.Steps = append(i.Steps, thinStep{from, ms})
		}
	})
}

// mergeThin joins the days of a finished period into one block.
func (s *Store) mergeThin(ctx context.Context) error {
	until := s.thin.info().Until
	var merger *tsdb.LeveledCompactor
	for set := range thinSets {
		periods := map[int64][]*tsdb.Block{}
		s.thin.mu.RLock()
		for _, b := range s.thin.blocks[set] {
			start := floorTo(b.MinTime(), thinMerge)
			if start+thinMerge.Milliseconds() <= until {
				periods[start] = append(periods[start], b)
			}
		}
		s.thin.mu.RUnlock()
		for _, list := range periods {
			if len(list) < 2 {
				continue
			}
			if merger == nil {
				var err error
				if merger, err = tsdb.NewLeveledCompactor(ctx, nil, s.thin.log, []int64{thinMerge.Milliseconds()}, nil, nil); err != nil {
					return err
				}
			}
			slices.SortFunc(list, func(a, b *tsdb.Block) int { return int((a.MinTime() - b.MinTime()) / 1000) })
			dirs := make([]string, len(list))
			for i, b := range list {
				dirs[i] = b.Dir()
			}
			ids, err := merger.Compact(s.thin.set(set), dirs, list)
			if err != nil {
				return err
			}
			for _, id := range ids {
				if err := s.thin.add(set, filepath.Join(s.thin.set(set), id.String())); err != nil {
					return err
				}
			}
			// Between these two steps queries see the same points twice, which does no harm.
			if err := s.thin.remove(set, func(b *tsdb.Block) bool { return slices.Contains(list, b) }); err != nil {
				return err
			}
		}
	}
	return nil
}

// isCounter tells by the name whether a metric only grows. The hub does not keep the types.
func isCounter(name string) bool {
	for _, end := range []string{"_total", "_bucket", "_count", "_sum"} {
		if strings.HasSuffix(name, end) {
			return true
		}
	}
	return false
}

// reducer thins out the points of one series.
type reducer struct {
	counter bool
	step    int64
	main    []Point
	peaks   []Point

	bucket int64
	n      int // points since the last written one
	usable int // those of them that are numbers
	sum    float64
	peak   float64
	last   Point
	begun  bool // there is a value to compare the next one of a counter with
}

func (r *reducer) start(counter bool, step int64) {
	*r = reducer{counter: counter, step: step, main: r.main[:0], peaks: r.peaks[:0]}
}

// recall takes a point of the previous day, which is written there already.
func (r *reducer) recall(t int64, v float64) {
	r.last, r.begun = Point{t, v}, !value64.IsStaleNaN(v)
}

func (r *reducer) add(t int64, v float64) {
	if value64.IsStaleNaN(v) { // the series ends here
		r.flush()
		r.main = append(r.main, Point{t, v})
		if !r.counter {
			r.peaks = append(r.peaks, Point{t, v})
		}
		r.begun = false
		return
	}
	if bucket := t / r.step; bucket != r.bucket {
		r.flush()
		r.bucket = bucket
	}
	if r.counter {
		// The first value and both sides of a reset are kept, otherwise growth would be lost.
		reset := r.begun && v < r.last.V
		if reset {
			r.flush()
		}
		if !r.begun || reset {
			r.main = append(r.main, Point{t, v})
			r.last, r.begun, r.n = Point{t, v}, true, 0
			return
		}
	}
	r.n++
	r.last = Point{t, v}
	if !math.IsNaN(v) {
		r.sum += v
		if r.usable++; r.usable == 1 || v > r.peak {
			r.peak = v
		}
	}
}

func (r *reducer) flush() {
	if r.n == 0 {
		return
	}
	if r.counter {
		r.main = append(r.main, r.last)
	} else {
		// The time of the last point: an average must not be visible before its data.
		avg, peak := math.NaN(), math.NaN()
		if r.usable > 0 {
			avg, peak = r.sum/float64(r.usable), r.peak
		}
		r.main = append(r.main, Point{r.last.T, avg})
		r.peaks = append(r.peaks, Point{r.last.T, peak})
	}
	r.n, r.usable, r.sum, r.peak = 0, 0, 0, 0
}

func (r *reducer) finish() { r.flush() }

// blockWriter writes a block series by series, without keeping them in memory.
type blockWriter struct {
	dir, tmp string
	meta     tsdb.BlockMeta
	chunks   *chunks.Writer
	index    *index.Writer
	ref      storage.SeriesRef
	metas    []chunks.Meta
}

func newBlockWriter(ctx context.Context, parent string, symbols []string, from, to int64) (*blockWriter, error) {
	id := ulid.Make()
	w := &blockWriter{dir: filepath.Join(parent, id.String())}
	w.tmp = w.dir + ".tmp"
	w.meta = tsdb.BlockMeta{ULID: id, MinTime: from, MaxTime: to, Version: 1, Compaction: tsdb.BlockMetaCompaction{Level: 1, Sources: []ulid.ULID{id}}}
	err := os.MkdirAll(w.tmp, 0o700)
	if err == nil {
		w.chunks, err = chunks.NewWriter(filepath.Join(w.tmp, "chunks"))
	}
	if err == nil {
		w.index, err = index.NewWriter(ctx, filepath.Join(w.tmp, "index"))
	}
	for _, text := range symbols {
		if err == nil {
			err = w.index.AddSymbol(text)
		}
	}
	if err != nil {
		w.abort()
		return nil, err
	}
	return w, nil
}

// add writes a series. They come in the order of labels.
func (w *blockWriter) add(ls labels.Labels, points []Point) error {
	if len(points) == 0 {
		return nil
	}
	w.metas = w.metas[:0]
	for part := range slices.Chunk(points, chunkPoints) {
		c := chunkenc.NewXORChunk()
		app, err := c.Appender()
		if err != nil {
			return err
		}
		for _, p := range part {
			app.Append(0, p.T, p.V)
		}
		w.metas = append(w.metas, chunks.Meta{Chunk: c, MinTime: part[0].T, MaxTime: part[len(part)-1].T})
	}
	if err := w.chunks.WriteChunks(w.metas...); err != nil {
		return err
	}
	if err := w.index.AddSeries(w.ref, ls, w.metas...); err != nil {
		return err
	}
	w.ref++
	w.meta.Stats.NumSeries++
	w.meta.Stats.NumChunks += uint64(len(w.metas))
	w.meta.Stats.NumSamples += uint64(len(points))
	w.meta.Stats.NumFloatSamples += uint64(len(points))
	return nil
}

func (w *blockWriter) closeFiles() error {
	var errs []error
	if w.chunks != nil {
		errs = append(errs, w.chunks.Close())
	}
	if w.index != nil {
		errs = append(errs, w.index.Close())
	}
	w.chunks, w.index = nil, nil
	return errors.Join(errs...)
}

// finish makes the block ready and returns its directory, empty if there were no series.
func (w *blockWriter) finish() (string, error) {
	if w.meta.Stats.NumSeries == 0 {
		w.abort()
		return "", nil
	}
	if err := w.closeFiles(); err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(w.meta, "", "\t")
	if err != nil {
		return "", err
	}
	if err := writeSynced(filepath.Join(w.tmp, "meta.json"), raw); err != nil {
		return "", err
	}
	if _, err := tombstones.WriteFile(slog.New(slog.DiscardHandler), w.tmp, tombstones.NewMemTombstones()); err != nil {
		return "", err
	}
	return w.dir, fileutil.Replace(w.tmp, w.dir)
}

// abort removes an unfinished block.
func (w *blockWriter) abort() {
	_ = w.closeFiles()
	_ = os.RemoveAll(w.tmp)
}
