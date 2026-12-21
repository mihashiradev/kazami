package telemetry

import (
	"context"
	"sync"
	"time"
)

const (
	keepAnswer  = 5 * time.Second
	keepAnswers = 256
	keepPoints  = 200_000
)

// flight computes an answer once for all who ask the same at the same time, and keeps it for a
// few seconds: several tabs of a dashboard ask the same things.
type flight struct {
	now func() time.Time
	mu  sync.Mutex
	all map[string]*trip
}

type trip struct {
	done    chan struct{}
	cancel  context.CancelFunc
	waiting int
	until   time.Time // zero while the answer is not ready
	answer  Answer
	err     error
}

func newFlight(now func() time.Time) *flight { return &flight{now: now, all: map[string]*trip{}} }

func (f *flight) do(ctx context.Context, key string, work func(context.Context) (Answer, error)) (Answer, error) {
	f.mu.Lock()
	t := f.all[key]
	if t != nil && !t.until.IsZero() && !f.now().Before(t.until) {
		t = nil
	}
	if t == nil {
		run, cancel := context.WithCancel(context.WithoutCancel(ctx))
		t = &trip{done: make(chan struct{}), cancel: cancel}
		f.all[key] = t
		go func() {
			defer cancel()
			answer, err := work(run)
			f.finish(key, t, answer, err)
		}()
	}
	t.waiting++
	f.mu.Unlock()

	select {
	case <-t.done:
		return t.answer, t.err
	case <-ctx.Done():
		f.mu.Lock()
		defer f.mu.Unlock()
		if t.waiting--; t.waiting == 0 && t.until.IsZero() {
			t.cancel() // nobody needs it any more
			if f.all[key] == t {
				delete(f.all, key)
			}
		}
		return Answer{}, ctx.Err()
	}
}

func (f *flight) finish(key string, t *trip, answer Answer, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now()
	t.answer, t.err, t.until = answer, err, now.Add(keepAnswer)
	close(t.done)
	if f.all[key] != t {
		return
	}
	if err != nil || answer.points() > keepPoints {
		delete(f.all, key)
		return
	}
	for k, old := range f.all {
		if !old.until.IsZero() && (!now.Before(old.until) || len(f.all) > keepAnswers && old != t) {
			delete(f.all, k)
		}
	}
}
