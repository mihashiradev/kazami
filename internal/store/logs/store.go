// Package logs keeps the logs of one project in the engine of VictoriaLogs and answers queries.
package logs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/VictoriaMetrics/VictoriaLogs/lib/logstorage"
)

// Types of sources.
const (
	Container = "container"
	System    = "system"
	Program   = "service"
	File      = "file"
)

// Types lists them all.
var Types = []string{Container, System, Program, File}

// Fields that lines are filtered and counted by. A project is a store, so this field is only in
// queries.
const (
	Level   = "level"
	Type    = "type"
	Host    = "host"
	Name    = "name"
	Project = "project"
)

// Journal is the name of the source with the log of a system.
const Journal = "journald"

// Levels of lines, from the most important one.
var Levels = []string{"error", "warn", "info", "debug"}

const (
	// Ahead is how far in the future a line may be.
	Ahead = 10 * time.Minute

	flushEvery = 5 * time.Second
	// minFree is how much space must stay on the disk. Below it a store takes no new lines.
	minFree = 1 << 30

	partitions = "partitions"
	dayFormat  = "20060102"

	// A store that crashes the hub every time it is opened would not let the other projects work.
	guardFile   = "opening"
	maxCrashes  = 3
	guardPeriod = 30 * time.Second
	guardPause  = time.Hour // before trying once more

	// Names of fields that belong to the hub.
	fieldTime    = "_time"
	fieldMessage = "_msg"
	fieldTrace   = "trace_id"
	fieldSpan    = "span_id"
	fieldBatch   = "kz_batch"
	fieldNumber  = "kz_n"
)

// Errors.
var (
	// ErrFull means that the disk is almost full.
	ErrFull = errors.New("there is not enough free space for logs")
	// ErrCrashes means that the hub has died several times while it was opening the store.
	ErrCrashes = errors.New("the hub has crashed several times while opening these logs")
)

// Source is where lines come from: a container, the log of a system, a service or files of a host.
type Source struct {
	Type string
	Host string // empty for services that do not name it
	Name string
}

// Attr is an additional field of a line.
type Attr struct{ Name, Value string }

// Row is a line of a log. Its batch and number identify it.
type Row struct {
	Source
	Number  int
	Time    time.Time
	Level   string
	Message string
	TraceID string
	SpanID  string
	Attrs   []Attr
	// Shared are more attributes, the same for many rows. They have other names than Attrs.
	Shared []Attr
}

// Program tells which service has written the line, and its project of Compose or stack of Swarm.
func (r *Row) Program() (service, compose string) {
	switch r.Type {
	case Program, File:
		return r.Name, ""
	case Container:
		for _, a := range r.Shared {
			switch a.Name {
			case "service":
				service = a.Value
			case "compose":
				compose = a.Value
			}
		}
	}
	return service, compose
}

// Reserved reports whether an attribute would hide a field of the hub.
func Reserved(name string) bool {
	switch name {
	case "", fieldTime, fieldMessage, Level, Type, Host, Name, fieldTrace, fieldSpan, fieldBatch, fieldNumber, "_stream", "_stream_id":
		return true
	}
	return false
}

// Options configure a store.
type Options struct {
	Now       func() time.Time
	Retention time.Duration
}

// Store holds the logs of one project.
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

// Retention is how long lines live. The engine cannot change it, the store has to be opened again.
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

// Days lists the days that a store has lines of.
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

// Full reports whether there is too little space for new lines.
func (s *Store) Full() bool { return s.db.IsReadOnly() }

// Fits reports whether the store keeps lines of this time.
func (s *Store) Fits(at, now time.Time) bool {
	return at.After(now.Add(-s.retention)) && !at.After(now.Add(Ahead))
}

var streamFields = []string{Type, Host, Name}

// Write stores lines of a batch. They can be found in about a second, and they are on the disk in
// a few seconds.
func (s *Store) Write(batch string, rows []Row) error {
	if s.Full() {
		return ErrFull
	}
	lr := logstorage.GetLogRows(streamFields, nil, []string{fieldMessage}, nil, "")
	defer logstorage.PutLogRows(lr)
	var fields []logstorage.Field
	for _, r := range rows {
		fields = append(fields[:0],
			logstorage.Field{Name: Type, Value: r.Type}, logstorage.Field{Name: Host, Value: r.Host}, logstorage.Field{Name: Name, Value: r.Name},
			logstorage.Field{Name: Level, Value: r.Level}, logstorage.Field{Name: fieldMessage, Value: r.Message},
			logstorage.Field{Name: fieldTrace, Value: r.TraceID}, logstorage.Field{Name: fieldSpan, Value: r.SpanID},
			logstorage.Field{Name: fieldBatch, Value: batch}, logstorage.Field{Name: fieldNumber, Value: strconv.Itoa(r.Number)},
		)
		for _, list := range [][]Attr{r.Shared, r.Attrs} {
			for _, a := range list {
				fields = append(fields, logstorage.Field{Name: a.Name, Value: a.Value})
			}
		}
		lr.MustAdd(logstorage.TenantID{}, r.Time.UnixNano(), fields, -1)
		if lr.NeedFlush() {
			s.db.MustAddRows(lr)
			lr.ResetKeepSettings()
		}
	}
	s.db.MustAddRows(lr)
	return nil
}

// Flush makes everything written so far visible to queries.
func (s *Store) Flush() { s.db.DebugFlush() }
