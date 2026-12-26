package probe

import (
	"context"
	"hash/fnv"
	"sync"
	"time"
)

// Job is a check that has to be made again and again.
type Job struct {
	ID string
	// Version grows with every change of the check.
	Version int64
	Every   time.Duration
	Check
}

// Runner makes many checks, each at its own interval.
type Runner struct {
	Way
	// Done gets every result.
	Done func(ctx context.Context, j Job, r Result)
	// AtOnce is how many checks may run at the same time.
	AtOnce int

	mu      sync.Mutex
	slots   chan struct{}
	running map[string]runningJob
	wg      sync.WaitGroup
}

type runningJob struct {
	Job
	stop context.CancelFunc
}

// a person waits for the first result of a new check, but a hundred of them must not come at once.
const newAtOnce = 10

// Set takes the whole list of checks. They run until ctx is done or the next list has no such check.
func (r *Runner) Set(ctx context.Context, list []Job) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.running == nil {
		r.running, r.slots = map[string]runningJob{}, make(chan struct{}, r.AtOnce)
	}
	want := make(map[string]Job, len(list))
	for _, j := range list {
		want[j.ID] = j
	}
	for id, old := range r.running {
		if j, ok := want[id]; !ok || j != old.Job {
			old.stop()
			delete(r.running, id)
		}
	}
	news := len(want) - len(r.running)
	for id, j := range want {
		if _, ok := r.running[id]; ok {
			continue
		}
		var wait time.Duration
		if news > newAtOnce {
			h := fnv.New32a()
			_, _ = h.Write([]byte(id))
			wait = time.Duration(int64(h.Sum32()) * int64(time.Millisecond) % int64(j.Every))
		}
		run, stop := context.WithCancel(ctx)
		r.running[id] = runningJob{j, stop}
		r.wg.Go(func() { r.loop(run, j, wait) })
	}
}

// Wait returns when all checks have stopped.
func (r *Runner) Wait() { r.wg.Wait() }

func (r *Runner) loop(ctx context.Context, j Job, wait time.Duration) {
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return
	case <-t.C:
	}
	tick := time.NewTicker(j.Every)
	defer tick.Stop()
	for {
		select {
		case r.slots <- struct{}{}:
		case <-ctx.Done():
			return
		}
		res := r.Run(ctx, j.Check)
		<-r.slots
		if ctx.Err() != nil {
			return // the check was interrupted, so its result means nothing
		}
		r.Done(ctx, j, res)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
