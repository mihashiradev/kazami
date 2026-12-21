package logs

import (
	"context"
	"sync"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/mihashiradev/kazami/agent/wire"
)

const (
	batchBytes = 1 << 20
	batchEvery = time.Second
)

// batcher gathers records of all sources into requests.
type batcher struct {
	push      func(body []byte, saved func())
	positions *Positions
	zip       *zstd.Encoder

	mu      sync.Mutex
	records map[string]*pile // by key of the source
	size    int
	marks   map[string]string
	joiners map[*joiner]*sync.Mutex
	sent    uint64
}

type pile struct {
	resource []wire.Label
	records  []wire.Record
}

func newBatcher(push func([]byte, func()), positions *Positions) *batcher {
	zip, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1), zstd.WithLowerEncoderMem(true), zstd.WithWindowSize(1<<20))
	if err != nil {
		panic(err) // the options are right
	}
	return &batcher{
		push: push, positions: positions, zip: zip,
		records: map[string]*pile{}, marks: map[string]string{}, joiners: map[*joiner]*sync.Mutex{},
	}
}

// add takes a record. mark is the new position in the log of the source.
func (b *batcher) add(key string, resource []wire.Label, r wire.Record, mark string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.marks[key] = mark
	if r.Body == "" { // an empty line has a position but is not worth sending
		return
	}
	p := b.records[key]
	if p == nil {
		p = &pile{resource: resource}
		b.records[key] = p
	}
	p.records = append(p.records, r)
	b.size += len(r.Body) + 100
	b.sent++
	if b.size >= batchBytes {
		b.flush()
	}
}

// flush sends everything, the lock is held.
func (b *batcher) flush() {
	marks := b.marks
	if len(marks) == 0 {
		return
	}
	b.marks = map[string]string{}
	if len(b.records) == 0 {
		b.positions.Set(marks)
		return
	}
	var body []byte
	for _, p := range b.records {
		body = append(body, wire.Logs(p.resource, p.records)...) // messages of protobuf are joined like this
	}
	clear(b.records)
	b.size = 0
	b.push(b.zip.EncodeAll(body, nil), func() { b.positions.Set(marks) })
}

// watch ends the records of a joiner when its source is quiet. The caller holds mu while it adds lines.
func (b *batcher) watch(j *joiner, mu *sync.Mutex) (stop func()) {
	b.mu.Lock()
	b.joiners[j] = mu
	b.mu.Unlock()
	return func() {
		b.mu.Lock()
		delete(b.joiners, j)
		b.mu.Unlock()
		mu.Lock()
		j.flush()
		mu.Unlock()
	}
}

func (b *batcher) tick() {
	b.mu.Lock()
	watched := make(map[*joiner]*sync.Mutex, len(b.joiners))
	for j, mu := range b.joiners {
		watched[j] = mu
	}
	b.mu.Unlock()
	for j, mu := range watched {
		mu.Lock()
		j.flushQuiet()
		mu.Unlock()
	}
	b.mu.Lock()
	b.flush()
	b.mu.Unlock()
}

func (b *batcher) run(ctx context.Context) {
	t := time.NewTicker(batchEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			b.tick()
		}
	}
}
