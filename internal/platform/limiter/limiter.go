// Package limiter counts attempts per key in a sliding window.
package limiter

import (
	"sync"
	"time"
)

// Limiter allows a number of attempts per key within a window. The state is in
// memory: a restart of the hub clears it, which an attacker cannot cause.
type Limiter struct {
	max    int
	window time.Duration
	now    func() time.Time

	mu      sync.Mutex
	hits    map[string][]time.Time
	sweepAt time.Time
}

// New makes a limiter. now is the clock, time.Now if nil.
func New(limit int, window time.Duration, now func() time.Time) *Limiter {
	if now == nil {
		now = time.Now
	}
	return &Limiter{max: limit, window: window, now: now, hits: map[string][]time.Time{}}
}

// Take records an attempt. If there were too many, it is not recorded and
// retryAfter tells when the next one is possible.
func (l *Limiter) Take(key string) (retryAfter time.Duration, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)
	recent := l.recent(key, now)
	if len(recent) >= l.max {
		return recent[0].Add(l.window).Sub(now), false
	}
	l.hits[key] = append(recent, now)
	return 0, true
}

// Refund forgets the last attempt: it was successful and must not count.
func (l *Limiter) Refund(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if h := l.hits[key]; len(h) > 1 {
		l.hits[key] = h[:len(h)-1]
	} else {
		delete(l.hits, key)
	}
}

// Reset forgets all attempts of a key.
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}

func (l *Limiter) recent(key string, now time.Time) []time.Time {
	h := l.hits[key]
	for len(h) > 0 && !h[0].After(now.Add(-l.window)) {
		h = h[1:]
	}
	return h
}

// sweep drops idle keys once per window, so the map does not grow forever.
func (l *Limiter) sweep(now time.Time) {
	if now.Before(l.sweepAt) {
		return
	}
	l.sweepAt = now.Add(l.window)
	for key := range l.hits {
		if h := l.recent(key, now); len(h) == 0 {
			delete(l.hits, key)
		}
	}
}
