package limiter

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLimiter(t *testing.T) {
	now := time.Unix(1000, 0)
	l := New(3, time.Minute, func() time.Time { return now })
	take := func(key string) bool { _, ok := l.Take(key); return ok }

	require.True(t, take("a"))
	now = now.Add(20 * time.Second)
	require.True(t, take("a"))
	require.True(t, take("a"))
	wait, ok := l.Take("a")
	require.False(t, ok)
	require.Equal(t, 40*time.Second, wait)
	require.True(t, take("b"), "keys are independent")

	// The window slides: only the first attempt is forgotten.
	now = now.Add(40 * time.Second)
	require.True(t, take("a"))
	require.False(t, take("a"))

	l.Refund("a")
	require.True(t, take("a"))
	l.Reset("a")
	require.True(t, take("a"))
	l.Refund("a")
	l.Refund("nobody")

	now = now.Add(2 * time.Minute)
	require.True(t, take("c"))
	require.Len(t, l.hits, 1, "idle keys are dropped")
}
