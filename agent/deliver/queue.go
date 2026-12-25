package deliver

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/mihashiradev/kazami/internal/platform/id"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

const (
	maxMemory = 1 << 20 // more waits on the disk
	// Without a disk everything waits in the memory, but not much of it.
	maxMemoryOnly = 8 << 20
	// idle is how often a queue without data looks whether the hub was restarted.
	idle = 5 * time.Second
	// soon is when to repeat after the hub has not recognized the host: a report is on its way.
	soon = 2 * time.Second
)

// Batch is a request that must reach the hub.
type Batch struct {
	ID   string
	Body []byte
	// Source is set if the data belongs to a source and not to the machine itself.
	Source string
	// Replay means that the hub may have it already.
	Replay bool
	// saved is called once the batch cannot be lost by a crash of the agent.
	saved func()
}

// Kind is what a queue carries.
type Kind struct {
	Name, Path, Encoding string
	// Window limits the memory for accepted batches.
	Window int
}

// Queue sends batches of one kind in order.
type Queue struct {
	kind   Kind
	hub    *Hub
	disk   *Disk // nil if there is none
	replay time.Duration
	log    *slog.Logger
	// Unknown is called when the hub does not know the host.
	Unknown func()

	mu      sync.Mutex
	memory  []*Batch
	bytes   int
	failing bool // the hub does not take data now, so new data goes to the disk
	stats   Stats
	wake    chan struct{}

	window []accepted // only Run uses it
	held   int
}

// accepted is a batch that the hub has taken but may still lose.
type accepted struct {
	*Batch
	boot string
	at   time.Time
}

// Stats tells how the delivery goes.
type Stats struct {
	Errors   map[int]uint64 // by HTTP status, 0 if there was no answer
	Dropped  uint64         // batches
	Rejected string         // the last batch that the hub refused
	at       time.Time
}

// NewQueue makes a queue.
func NewQueue(kind Kind, hub *Hub, disk *Disk, replay time.Duration, log *slog.Logger) *Queue {
	return &Queue{
		kind: kind, hub: hub, disk: disk, replay: replay, log: log.With("queue", kind.Name), Unknown: func() {},
		failing: true, stats: Stats{Errors: map[int]uint64{}}, wake: make(chan struct{}, 1),
	}
}

// Push takes a body for delivery and never waits. saved, if set, is called once it cannot be
// lost by a crash of the agent.
func (q *Queue) Push(body []byte, saved func()) {
	if saved == nil {
		saved = func() {}
	}
	q.push(&Batch{ID: id.New(), Body: body, saved: saved})
}

// PushFrom is Push for the data of a source.
func (q *Queue) PushFrom(source string, body []byte) {
	q.push(&Batch{ID: id.New(), Body: body, Source: source, saved: func() {}})
}

func (q *Queue) push(b *Batch) {
	q.mu.Lock()
	q.memory = append(q.memory, b)
	q.bytes += len(b.Body)
	if q.failing || q.bytes > maxMemory {
		q.spill()
	}
	q.mu.Unlock()
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// spill moves everything from the memory to the disk, the lock is held.
func (q *Queue) spill() {
	for q.disk != nil && len(q.memory) > 0 {
		b := q.memory[0]
		if err := q.disk.Append(q.kind.Name, b); err != nil {
			q.log.Warn("data cannot be written to the disk", "error", err)
			break
		}
		b.saved()
		q.shift()
	}
	for q.bytes > maxMemoryOnly {
		q.memory[0].saved() // reading it again would not help
		q.shift()
		q.stats.Dropped++
	}
}

func (q *Queue) shift() {
	q.bytes -= len(q.memory[0].Body)
	q.memory[0] = nil
	q.memory = q.memory[1:]
}

// next takes the oldest batch: what is on the disk is always older. A batch from the disk stays
// there until it is delivered.
func (q *Queue) next() (b *Batch, onDisk bool) {
	if q.disk != nil {
		if b := q.disk.Head(q.kind.Name); b != nil {
			return b, true
		}
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.memory) == 0 {
		return nil, false
	}
	b = q.memory[0]
	q.shift()
	return b, false
}

// putBack returns a batch that has not been delivered.
func (q *Queue) putBack(b *Batch) {
	// The request may have reached the hub even if the answer has not come back.
	b.Replay = true
	q.mu.Lock()
	defer q.mu.Unlock()
	q.memory = append([]*Batch{b}, q.memory...)
	q.bytes += len(b.Body)
}

// Run delivers batches until ctx is done.
func (q *Queue) Run(ctx context.Context) error {
	defer func() {
		q.mu.Lock()
		q.spill()
		q.mu.Unlock()
	}()
	var pause Pause
	for ctx.Err() == nil {
		// First what the previous run of the hub could lose, then what it has not seen.
		if err := q.repeat(ctx); err != nil {
			q.wait(ctx, &pause, err)
			continue
		}
		b, onDisk := q.next()
		if b == nil {
			q.sleep(ctx)
			continue
		}
		err := q.send(ctx, b)
		if err != nil && !useless(StatusOf(err)) {
			if onDisk {
				b.Replay = true
			} else {
				q.putBack(b)
			}
			q.wait(ctx, &pause, err)
			continue
		}
		pause.Reset()
		q.done(b, onDisk, err)
	}
	return nil
}

func (q *Queue) send(ctx context.Context, b *Batch) error {
	headers := []string{agentproto.HeaderBatch, b.ID}
	if b.Replay {
		headers = append(headers, agentproto.HeaderReplay, "1")
	}
	if b.Source != "" {
		headers = append(headers, agentproto.HeaderSource, b.Source)
	}
	_, err := q.hub.Post(ctx, q.kind.Path, q.kind.Encoding, b.Body, headers...)
	return err
}

func (q *Queue) done(b *Batch, onDisk bool, err error) {
	if onDisk {
		q.disk.Done(q.kind.Name, b)
	} else {
		b.saved()
	}
	q.mu.Lock()
	if q.failing {
		q.failing = false
		q.log.Info("the hub takes data")
	}
	if err != nil {
		q.stats.Errors[StatusOf(err)]++
		q.stats.Rejected, q.stats.at = err.Error(), time.Now()
	}
	q.mu.Unlock()
	if err != nil {
		// The hub has written what it could.
		q.log.Warn("the hub refused a part of the data", "error", err)
		return
	}
	q.keep(b)
}

// keep remembers an accepted batch for a while.
func (q *Queue) keep(b *Batch) {
	if q.replay == 0 {
		return
	}
	now, boot := time.Now(), q.hub.Boot()
	b.saved = nil
	q.window = append(q.window, accepted{b, boot, now})
	q.held += len(b.Body)
	// Time stops while the hub does not answer: this is called only after a success.
	for len(q.window) > 0 && (q.held > q.kind.Window || q.window[0].boot == boot && now.Sub(q.window[0].at) > q.replay) {
		q.held -= len(q.window[0].Body)
		q.window[0].Batch = nil
		q.window = q.window[1:]
	}
}

// repeat sends the window again if the hub was restarted.
func (q *Queue) repeat(ctx context.Context) error {
	boot := q.hub.Boot()
	for i := range q.window {
		w := &q.window[i]
		if w.boot == boot {
			continue
		}
		w.Replay = true
		err := q.send(ctx, w.Batch)
		if err != nil && !useless(StatusOf(err)) {
			return err
		}
		// If the hub was restarted again in the meantime, the next round begins anew.
		w.boot, w.at = boot, time.Now()
	}
	return nil
}

func (q *Queue) wait(ctx context.Context, pause *Pause, err error) {
	if ctx.Err() != nil {
		return
	}
	d := pause.After(err)
	unknown := StatusOf(err) == http.StatusConflict
	if unknown {
		q.Unknown()
		d = soon
	}
	q.mu.Lock()
	if !q.failing && !unknown {
		q.log.Warn("the hub does not take data, it waits on the disk", "error", err)
	}
	q.failing = true
	q.stats.Errors[StatusOf(err)]++
	q.spill()
	q.mu.Unlock()
	sleep(ctx, d)
}

func (q *Queue) sleep(ctx context.Context) {
	t := time.NewTimer(idle)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	case <-q.wake:
	}
}

// Stats returns a copy of the counters. An old refusal is forgotten.
func (q *Queue) Stats() Stats {
	q.mu.Lock()
	defer q.mu.Unlock()
	s := q.stats
	s.Errors = map[int]uint64{}
	for k, v := range q.stats.Errors {
		s.Errors[k] = v
	}
	if time.Since(s.at) > 10*time.Minute {
		s.Rejected = ""
	}
	return s
}
