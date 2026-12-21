package supervisor

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

func newTest(t *testing.T) *Supervisor {
	t.Helper()
	return New(t.Context(), slog.New(slog.DiscardHandler))
}

func TestRestartsWithGrowingBackoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newTest(t)
		begin := time.Now()
		var starts []time.Duration
		s.Go("flaky", func(context.Context) error {
			starts = append(starts, time.Since(begin))
			switch len(starts) {
			case 1:
				panic("boom")
			case 5:
				return nil
			}
			return errors.New("failed")
		})
		s.wg.Wait()
		require.Equal(t, []time.Duration{0, time.Second, 3 * time.Second, 7 * time.Second, 15 * time.Second}, starts)
	})
}

func TestBackoffIsCappedAndResets(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newTest(t)
		var gaps []time.Duration
		var failedAt time.Time
		s.Go("flaky", func(context.Context) error {
			if !failedAt.IsZero() {
				gaps = append(gaps, time.Since(failedAt))
			}
			if len(gaps) == 9 {
				return nil
			}
			if len(gaps) == 8 {
				time.Sleep(2 * time.Minute) // healthy for a while
			}
			failedAt = time.Now()
			return errors.New("failed")
		})
		s.wg.Wait()
		require.Equal(t, time.Minute, gaps[7], "capped")
		require.Equal(t, time.Second, gaps[8], "reset after a healthy run")
	})
}

func TestStopCancelsServices(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		parent, cancel := context.WithCancel(t.Context())
		s := New(parent, slog.New(slog.DiscardHandler))
		stopped := false
		s.Go("loop", func(ctx context.Context) error {
			<-ctx.Done()
			stopped = true
			return ctx.Err()
		})
		cancel()
		synctest.Wait()
		require.False(t, stopped, "services must survive until Stop")
		require.NoError(t, s.Stop(t.Context()))
		require.True(t, stopped)
	})
}

func TestStopDuringBackoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newTest(t)
		s.Go("flaky", func(context.Context) error { return errors.New("failed") })
		synctest.Wait()
		begin := time.Now()
		require.NoError(t, s.Stop(t.Context()))
		require.Zero(t, time.Since(begin))
	})
}

func TestStopTimesOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newTest(t)
		release := make(chan struct{})
		s.Go("stuck", func(context.Context) error { <-release; return nil })
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		require.ErrorIs(t, s.Stop(ctx), context.DeadlineExceeded)
		close(release)
	})
}
