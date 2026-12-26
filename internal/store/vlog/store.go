// Package vlog keeps rows with fields in the engine of VictoriaLogs, a directory for every day. Logs
// and traces of a project are two such stores.
package vlog

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/VictoriaMetrics/VictoriaLogs/lib/logstorage"

	"github.com/mihashiradev/kazami/internal/platform/selftrace"
)

const (
	// Ahead is how far in the future a row may be.
	Ahead = 10 * time.Minute

	flushEvery = 5 * time.Second
	// minFree is how much space must stay on the disk. Below it a store takes no new rows.
	minFree = 1 << 30

	partitions = "partitions"
	dayFormat  = "20060102"

	// A store that crashes the hub every time it is opened would not let the other projects work.
	guardFile   = "opening"
	maxCrashes  = 3
	guardPeriod = 30 * time.Second
	guardPause  = time.Hour // before trying once more

	// Time is the field with the time of a row.
	Time = "_time"
)

// Errors.
var (
	// ErrFull means that the disk is almost full.
	ErrFull = errors.New("there is not enough free space")
	// ErrCrashes means that the hub has died several times while it was opening the store.
	ErrCrashes = errors.New("the hub has crashed several times while opening this data")
	ErrTimeout = errors.New("the query took too long")
	ErrHeavy   = errors.New("the query needs too much memory")
	ErrBusy    = errors.New("too many queries at once")
)

// Options configure a store.
type Options struct {
	Now       func() time.Time
	Retention time.Duration
}

// Store holds rows of one kind and one project.
type Store struct {
	dir       string
	retention time.Duration
	db        *logstorage.Storage
	calm      *time.Timer
}

// Open opens or creates a store in a directory. The engine panics on broken files.
func Open(dir string, o Options) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if err := DropOld(dir, o.Now(), o.Retention); err != nil {
		return nil, err
	}
	if err := dropSnapshots(dir); err != nil {
		return nil, err
	}
	calm, err := guard(dir, o.Now())
	if err != nil {
		return nil, err
	}
	return &Store{dir: dir, retention: o.Retention, calm: calm, db: logstorage.MustOpenStorage(dir, &logstorage.StorageConfig{
		Retention: o.Retention, FlushInterval: flushEvery, MinFreeDiskSpaceBytes: minFree,
	})}, nil
}

// guard counts openings that did not end well. The timer forgets them when the store has worked
// for a while.
func guard(dir string, now time.Time) (*time.Timer, error) {
	path := filepath.Join(dir, guardFile)
	raw, err := os.ReadFile(path) //nolint:gosec // our own file
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	n, _ := strconv.Atoi(string(raw)) // a broken file counts as nothing
	if n >= maxCrashes {
		if info, err := os.Stat(path); err != nil || now.Sub(info.ModTime()) < guardPause {
			return nil, fmt.Errorf("%w; the next try is in an hour, or delete the file %s", ErrCrashes, path)
		}
		n = maxCrashes - 1
	}
	if err := os.WriteFile(path, []byte(strconv.Itoa(n+1)), 0o600); err != nil {
		return nil, err
	}
	return time.AfterFunc(guardPeriod, func() { _ = os.Remove(path) }), nil
}

// Close writes everything to the disk.
func (s *Store) Close() error {
	s.db.MustClose()
	if s.calm.Stop() {
		_ = os.Remove(filepath.Join(s.dir, guardFile))
	}
	return nil
}

// Retention is how long rows live. The engine cannot change it, the store has to be opened again.
func (s *Store) Retention() time.Duration { return s.retention }

// DropOld deletes days that are past the retention from a store that is not open. An open one
// does it by itself every hour.
func DropOld(dir string, now time.Time, keep time.Duration) error {
	days, err := Days(dir)
	if err != nil {
		return err
	}
	var errs []error
	oldest := now.Add(-keep).UTC().Truncate(24 * time.Hour)
	for _, day := range days {
		if day.Before(oldest) {
			errs = append(errs, os.RemoveAll(filepath.Join(dir, partitions, day.Format(dayFormat))))
		}
	}
	return errors.Join(errs...)
}

// Days lists the days that a store has rows of.
func Days(dir string) ([]time.Time, error) {
	list, err := os.ReadDir(filepath.Join(dir, partitions))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []time.Time
	for _, d := range list {
		if day, err := time.Parse(dayFormat, d.Name()); err == nil {
			out = append(out, day)
		}
	}
	return out, nil
}

// Full reports whether there is too little space for new rows.
func (s *Store) Full() bool { return s.db.IsReadOnly() }

// Fits reports whether the store keeps rows of this time.
func (s *Store) Fits(at, now time.Time) bool {
	return at.After(now.Add(-s.retention)) && !at.After(now.Add(Ahead))
}

// Flush makes everything written so far visible to queries.
func (s *Store) Flush() { s.db.DebugFlush() }

// Writer collects rows for a store.
type Writer struct {
	s    *Store
	rows *logstorage.LogRows
}

// Write calls fill with a writer and stores its rows. stream names the fields that rows are kept
// together by, open those that are not looked up as a whole. Rows can be found in about a second,
// and they are on the disk in a few seconds.
func (s *Store) Write(stream, open []string, fill func(w *Writer)) error {
	if s.Full() {
		return ErrFull
	}
	w := &Writer{s, logstorage.GetLogRows(stream, nil, open, nil, "")}
	defer logstorage.PutLogRows(w.rows)
	fill(w)
	s.db.MustAddRows(w.rows)
	return nil
}

// Add takes a row. The fields may be used again after it returns.
func (w *Writer) Add(at time.Time, fields []logstorage.Field) {
	w.rows.MustAdd(logstorage.TenantID{}, at.UnixNano(), fields, -1)
	if w.rows.NeedFlush() {
		w.s.db.MustAddRows(w.rows)
		w.rows.ResetKeepSettings()
	}
}

// Block is a part of an answer. Values are not valid after the callback returns.
type Block struct {
	Rows int
	// Column returns the values of a field, empty ones if there is no such field.
	Column func(name string) []string
	All    []logstorage.BlockColumn
}

// Run calls each for every block of the answer, one at a time. It tells how many rows it has looked at.
func (s *Store) Run(ctx context.Context, workers int, query string, from, to time.Time, each func(b Block)) (rows uint64, err error) {
	ctx, end := selftrace.Step(ctx, "logsql", query)
	defer func() { end(err) }()
	q, err := logstorage.ParseQuery(fmt.Sprintf("options(concurrency=%d) %s", workers, query))
	if err != nil {
		return 0, fmt.Errorf("query %q: %w", query, err) // a mistake of the hub
	}
	q.AddTimeFilter(from.UnixNano(), to.UnixNano())
	var stats logstorage.QueryStats
	qctx := logstorage.NewQueryContext(ctx, &stats, []logstorage.TenantID{{}}, q, false, nil)
	var mu sync.Mutex
	err = s.RunQuery(qctx, func(_ uint, block *logstorage.DataBlock) {
		mu.Lock()
		defer mu.Unlock()
		n := block.RowsCount()
		none := make([]string, n)
		each(Block{n, func(name string) []string {
			if c := block.GetColumnByName(name); c != nil {
				return c.Values
			}
			return none
		}, block.GetColumns(false)})
	})
	if ctx.Err() != nil {
		return 0, Stopped(ctx) // the engine returns a part of the answer without an error
	}
	if err != nil && strings.Contains(err.Error(), "not enough memory") {
		return 0, ErrHeavy
	}
	return stats.RowsProcessed, err
}

// RunQuery runs a query that has been prepared.
func (s *Store) RunQuery(qctx *logstorage.QueryContext, write logstorage.WriteDataBlockFunc) error {
	return s.db.RunQuery(qctx, write)
}

// Stopped tells why a context has ended.
func Stopped(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return ErrTimeout
	}
	return ctx.Err()
}

// Slots limit how many queries run at once.
type Slots chan struct{}

const slotWait = 10 * time.Second

// Take waits for a slot.
func (s Slots) Take(ctx context.Context) (release func(), err error) {
	wait := time.NewTimer(slotWait)
	defer wait.Stop()
	select {
	case s <- struct{}{}:
		return func() { <-s }, nil
	case <-ctx.Done():
		return nil, Stopped(ctx)
	case <-wait.C:
		return nil, ErrBusy
	}
}

// Quote makes a string for the language of the engine.
func Quote(s string) string { return strconv.Quote(s) }

// QuoteAll makes a list of strings.
func QuoteAll(list []string) string {
	out := make([]string, len(list))
	for i, v := range list {
		out[i] = Quote(v)
	}
	return strings.Join(out, ",")
}
