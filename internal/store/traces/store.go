// Package traces keeps the spans of one project in the engine of VictoriaLogs and answers queries.
package traces

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/VictoriaMetrics/VictoriaLogs/lib/logstorage"
	"github.com/cespare/xxhash/v2"

	"github.com/mihashiradev/kazami/internal/store/vlog"
)

// Kinds of spans.
const (
	Server   = "server"
	Client   = "client"
	Producer = "producer"
	Consumer = "consumer"
	Internal = "internal"
)

// Kinds lists them all.
var Kinds = []string{Server, Client, Producer, Consumer, Internal}

// States of spans. A program usually sets none.
const (
	OK    = "ok"
	Error = "error"
)

// Names of fields. An attribute of a span has its own name, an attribute of its program has a prefix,
// so neither hides the other.
const (
	fieldTrace     = "trace_id"
	fieldSpan      = "span_id"
	fieldParent    = "parent_id"
	fieldService   = "service"
	fieldNamespace = "namespace"
	fieldName      = "name"
	fieldKind      = "kind"
	fieldStatus    = "status"
	fieldMessage   = "status_message"
	fieldDuration  = "duration"
	fieldBand      = "band"
	fieldEntry     = "entry"
	fieldHost      = "host"
	fieldContainer = "container"
	fieldScope     = "scope"
	fieldEvents    = "events"
	fieldLinks     = "links"
	fieldDropped   = "dropped"

	attrPrefix     = "attr."
	resourcePrefix = "resource."

	// The index tells when a trace was, so that finding one by its id does not look through all days.
	// It lies in streams of its own, and an id chooses one of them. VictoriaTraces does the same.
	indexStream = "idx"
	indexTrace  = "idx_trace"
	indexFrom   = "idx_from"
	indexTo     = "idx_to"
	indexParts  = 64

	// A row of the index is wider than the spans that it was made of: the next ones come soon.
	padBefore, padAfter = time.Minute, 5 * time.Minute
	// maxKnown limits how many traces the store remembers to have in the index.
	maxKnown = 50_000
)

// Attr is an attribute.
type Attr struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Event is something that has happened inside of a span, an exception for example.
type Event struct {
	Name  string    `json:"name"`
	At    time.Time `json:"at"`
	Attrs []Attr    `json:"attrs"`
}

// Link is a reference to a span of another trace.
type Link struct {
	TraceID string `json:"traceId"`
	SpanID  string `json:"spanId"`
	Attrs   []Attr `json:"attrs"`
}

// Span is a piece of work of one program.
type Span struct {
	TraceID, SpanID, ParentID string
	Service, Namespace        string
	Name, Kind                string
	Start                     time.Time
	Duration                  time.Duration
	Status, Message           string
	Host, Container           string
	Scope                     string // the library that has made it
	// Entry means that the work came to the program from outside: it is a request.
	Entry    bool
	Attrs    []Attr
	Resource []Attr // of the program
	Events   []Event
	Links    []Link
	Dropped  int // attributes, events and links that are not stored
	Store    int // the number of its store in a query over several of them
}

// End is when the work was over.
func (s *Span) End() time.Time { return s.Start.Add(s.Duration) }

// Failed reports whether the work has failed.
func (s *Span) Failed() bool { return s.Status == Error }

// Reserved reports whether an attribute would hide a field of the hub.
func Reserved(name string) bool {
	switch name {
	case "", fieldTrace, fieldSpan, fieldParent, fieldService, fieldNamespace, fieldName, fieldKind, fieldStatus, fieldMessage, fieldDuration, fieldBand, fieldEntry,
		fieldHost, fieldContainer, fieldScope, fieldEvents, fieldLinks, fieldDropped, indexStream, indexTrace, indexFrom, indexTo:
		return true
	}
	return strings.HasPrefix(name, "_") || strings.HasPrefix(name, attrPrefix) || strings.HasPrefix(name, resourcePrefix)
}

// Bands divide durations for graphs: two of them make a doubling, the first one begins at 1 µs.
const bandsPerDouble = 2

// MaxBand is the last band, about an hour.
const MaxBand = 64

// BandOf returns the band of a duration.
func BandOf(d time.Duration) int {
	us := float64(d) / float64(time.Microsecond)
	if us <= 1 {
		return 0
	}
	return min(MaxBand, int(math.Floor(math.Log2(us)*bandsPerDouble+1e-9)))
}

// BandStart is the shortest duration of a band.
func BandStart(band int) time.Duration {
	return time.Duration(math.Exp2(float64(band)/bandsPerDouble) * float64(time.Microsecond))
}

// Options configure a store.
type Options = vlog.Options

// Store holds the spans of one project.
type Store struct {
	*vlog.Store

	mu sync.Mutex
	// What the index has. The old half is thrown away when the new one is full.
	known, old map[string]extent
}

type extent struct{ from, to int64 } // of starts, nanoseconds

// Open opens or creates a store in a directory. The engine panics on broken files.
func Open(dir string, o Options) (*Store, error) {
	if err := checkSchema(dir); err != nil {
		return nil, err
	}
	s, err := vlog.Open(dir, o)
	if err != nil {
		return nil, err
	}
	return &Store{Store: s, known: map[string]extent{}, old: map[string]extent{}}, nil
}

// schema is the version of the names of fields and of the index. A hub that is older than the data must
// not write to it.
const (
	schema     = 1
	schemaFile = "schema"
)

func checkSchema(dir string) error {
	path := filepath.Join(dir, schemaFile)
	raw, err := os.ReadFile(path) //nolint:gosec // our own file
	if errors.Is(err, fs.ErrNotExist) {
		return errors.Join(os.MkdirAll(dir, 0o700), os.WriteFile(path, []byte(strconv.Itoa(schema)), 0o600))
	}
	if err != nil {
		return err
	}
	if n, err := strconv.Atoi(string(raw)); err == nil && n > schema {
		return fmt.Errorf("traces were written by a newer version of the hub (schema %d, known %d)", n, schema)
	}
	return nil
}

func partOf(trace string) string {
	return strconv.FormatUint(xxhash.Sum64String(trace)%indexParts, 10)
}

type indexRow struct {
	trace string
	at    int64
	extent
}

// index tells which rows the index needs for new spans.
func (s *Store) index(spans []Span) []indexRow {
	seen := map[string]extent{}
	for i := range spans {
		at := spans[i].Start.UnixNano()
		e, ok := seen[spans[i].TraceID]
		if !ok {
			e = extent{at, at}
		}
		seen[spans[i].TraceID] = extent{min(e.from, at), max(e.to, at)}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []indexRow
	for trace, e := range seen {
		have, ok := s.known[trace]
		if !ok {
			have, ok = s.old[trace]
		}
		if ok && have.from <= e.from && e.to <= have.to {
			continue
		}
		at := e.from
		e.from, e.to = e.from-int64(padBefore), e.to+int64(padAfter)
		if ok {
			e.from, e.to = min(e.from, have.from), max(e.to, have.to)
		}
		if len(s.known) >= maxKnown {
			s.old, s.known = s.known, map[string]extent{}
		}
		s.known[trace] = e
		out = append(out, indexRow{trace, at, e})
	}
	return out
}

// Write stores spans. They can be found in about a second, and they are on the disk in a few seconds.
func (s *Store) Write(spans []Span) error {
	if s.Full() {
		return vlog.ErrFull
	}
	rows := s.index(spans)
	return s.Store.Write([]string{fieldService, indexStream}, []string{fieldEvents, fieldLinks, fieldMessage}, func(w *vlog.Writer) {
		var f []logstorage.Field
		add := func(name, value string) {
			if value != "" {
				f = append(f, logstorage.Field{Name: name, Value: value})
			}
		}
		for i := range spans {
			one := &spans[i]
			f = f[:0]
			add(fieldService, one.Service)
			add(fieldNamespace, one.Namespace)
			add(fieldName, one.Name)
			add(fieldKind, one.Kind)
			add(fieldTrace, one.TraceID)
			add(fieldSpan, one.SpanID)
			add(fieldParent, one.ParentID)
			add(fieldStatus, one.Status)
			add(fieldMessage, one.Message)
			add(fieldDuration, strconv.FormatInt(int64(one.Duration), 10))
			add(fieldBand, strconv.Itoa(BandOf(one.Duration)))
			add(fieldHost, one.Host)
			add(fieldContainer, one.Container)
			add(fieldScope, one.Scope)
			if one.Entry {
				add(fieldEntry, "1")
			}
			if one.Dropped > 0 {
				add(fieldDropped, strconv.Itoa(one.Dropped))
			}
			for _, a := range one.Attrs {
				if Reserved(a.Name) {
					a.Name = attrPrefix + a.Name
				}
				add(a.Name, a.Value)
			}
			for _, a := range one.Resource {
				add(resourcePrefix+a.Name, a.Value)
			}
			if len(one.Events) > 0 {
				raw, _ := json.Marshal(one.Events) // texts and times always encode
				add(fieldEvents, string(raw))
			}
			if len(one.Links) > 0 {
				raw, _ := json.Marshal(one.Links)
				add(fieldLinks, string(raw))
			}
			w.Add(one.Start, f)
		}
		for _, r := range rows {
			f = f[:0]
			add(indexStream, partOf(r.trace))
			add(indexTrace, r.trace)
			add(indexFrom, strconv.FormatInt(r.from, 10))
			add(indexTo, strconv.FormatInt(r.to, 10))
			w.Add(time.Unix(0, r.at), f)
		}
	})
}
