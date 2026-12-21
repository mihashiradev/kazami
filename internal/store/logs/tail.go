package logs

import (
	"slices"
	"sync"
	"sync/atomic"
)

// waiting is how many batches a slow reader may leave unread.
const waiting = 64

// Tail gives new lines to those who watch them right now, without the store.
type Tail struct {
	mu     sync.Mutex
	subs   map[*Watch]struct{}
	closed bool
}

// Fresh is a line that has just been written.
type Fresh struct {
	Line
	Project string // empty if there is none
}

// Watch is one reader of new lines.
type Watch struct {
	// C gets lines of a batch in the order of their time. It is closed when the hub stops.
	C      chan []Fresh
	missed atomic.Int64

	stores map[string]string
	source Source
}

// Missed returns how many lines did not fit since the last call.
func (w *Watch) Missed() int64 { return w.missed.Swap(0) }

// NewTail makes a tail that nobody watches.
func NewTail() *Tail { return &Tail{subs: map[*Watch]struct{}{}} }

// Watch begins to give new lines of a source until stop is called. stores are the projects by
// the names of the stores where the reader may look.
func (t *Tail) Watch(stores map[string]string, source Source) (w *Watch, stop func()) {
	w = &Watch{C: make(chan []Fresh, waiting), stores: stores, source: source}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		close(w.C)
		return w, func() {}
	}
	t.subs[w] = struct{}{}
	return w, func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		delete(t.subs, w)
	}
}

// Publish gives lines that have just been written to a store to everybody who watches their
// source. It never waits.
func (t *Tail) Publish(store, batch string, rows []Row) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for w := range t.subs {
		project, ok := w.stores[store]
		if !ok {
			continue
		}
		var lines []Fresh
		for _, r := range rows {
			if r.Source == w.source {
				lines = append(lines, Fresh{Line{Row: r, Batch: batch}, project})
			}
		}
		if len(lines) == 0 {
			continue
		}
		slices.SortFunc(lines, func(a, b Fresh) int { return a.before(b.Line) })
		select {
		case w.C <- lines:
		default:
			w.missed.Add(int64(len(lines)))
		}
	}
}

// Close ends all watches.
func (t *Tail) Close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.closed = true
	for w := range t.subs {
		close(w.C)
	}
	clear(t.subs)
}
