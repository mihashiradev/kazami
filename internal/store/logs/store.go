// Package logs keeps the logs of one project in the engine of VictoriaLogs and answers queries.
package logs

import (
	"strconv"
	"time"

	"github.com/VictoriaMetrics/VictoriaLogs/lib/logstorage"

	"github.com/mihashiradev/kazami/internal/store/vlog"
)

// Types of sources.
const (
	Container = "container"
	System    = "system"
	Program   = "service"
	File      = "file"
	// Cluster are the warnings of Kubernetes. The name of the source is that of the cluster.
	Cluster = "cluster"
)

// Types lists them all.
var Types = []string{Container, System, Program, File, Cluster}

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

// Ahead is how far in the future a line may be.
const Ahead = vlog.Ahead

// Names of fields that belong to the hub.
const (
	fieldTime    = vlog.Time
	fieldMessage = "_msg"
	fieldTrace   = "trace_id"
	fieldSpan    = "span_id"
	fieldBatch   = "kz_batch"
	fieldNumber  = "kz_n"
)

// Errors of the storage and of queries.
var (
	ErrFull    = vlog.ErrFull
	ErrTimeout = vlog.ErrTimeout
	ErrHeavy   = vlog.ErrHeavy
	ErrBusy    = vlog.ErrBusy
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

// Program tells which service has written the line, and its project of Compose or stack of Swarm, or its
// namespace of Kubernetes.
func (r *Row) Program() (service, compose, namespace string) {
	switch r.Type {
	case Program, File:
		return r.Name, "", ""
	case Container, Cluster:
		for _, a := range r.Shared {
			switch a.Name {
			case "service":
				service = a.Value
			case "compose":
				compose = a.Value
			case "namespace":
				namespace = a.Value
			}
		}
	}
	return service, compose, namespace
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
type Options = vlog.Options

// Store holds the logs of one project.
type Store struct{ *vlog.Store }

// Open opens or creates a store in a directory. The engine panics on broken files.
func Open(dir string, o Options) (*Store, error) {
	s, err := vlog.Open(dir, o)
	if err != nil {
		return nil, err
	}
	return &Store{s}, nil
}

var streamFields = []string{Type, Host, Name}

// Write stores lines of a batch. They can be found in about a second, and they are on the disk in
// a few seconds.
func (s *Store) Write(batch string, rows []Row) error {
	return s.Store.Write(streamFields, []string{fieldMessage}, func(w *vlog.Writer) {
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
			w.Add(r.Time, fields)
		}
	})
}
