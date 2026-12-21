// Package supervisor runs background services and restarts them when they fail.
package supervisor

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"
)

const (
	defaultMinBackoff = time.Second
	defaultMaxBackoff = time.Minute
)

// Service is a background job. It must return when ctx is done. Returning nil
// means the job is finished; an error or a panic means it will be restarted.
type Service func(ctx context.Context) error

// Supervisor owns a group of services that live until Stop.
type Supervisor struct {
	ctx    context.Context
	cancel context.CancelFunc
	log    *slog.Logger
	wg     sync.WaitGroup

	minBackoff, maxBackoff time.Duration
}

// New returns a supervisor with no services. Services outlive ctx cancellation:
// the hub first drains HTTP requests, which may rely on them, and then calls Stop.
func New(ctx context.Context, log *slog.Logger) *Supervisor {
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	return &Supervisor{
		ctx: ctx, cancel: cancel, log: log,
		minBackoff: defaultMinBackoff, maxBackoff: defaultMaxBackoff,
	}
}

// Go starts a service. It must not be called after Stop.
func (s *Supervisor) Go(name string, run Service) {
	s.wg.Go(func() { s.supervise(name, run) })
}

// Stop cancels all services and waits for them until ctx is done.
func (s *Supervisor) Stop(ctx context.Context) error {
	s.cancel()
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("background services did not stop: %w", ctx.Err())
	}
}

func (s *Supervisor) supervise(name string, run Service) {
	log := s.log.With("service", name)
	backoff := s.minBackoff
	for {
		started := time.Now()
		err := protect(s.ctx, run)
		if s.ctx.Err() != nil || err == nil {
			log.Debug("service stopped")
			return
		}
		// A service that had been healthy for a while starts over with a short delay.
		if time.Since(started) >= s.maxBackoff {
			backoff = s.minBackoff
		}
		log.Error("service failed, restarting", "error", err, "retry_in", backoff.String())
		select {
		case <-s.ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, s.maxBackoff)
	}
}

func protect(ctx context.Context, run Service) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v\n%s", p, debug.Stack())
		}
	}()
	return run(ctx)
}
