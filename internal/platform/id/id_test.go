package id

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNew(t *testing.T) {
	last := ""
	for range 10_000 {
		next := New()
		require.Len(t, next, 26)
		require.Greater(t, next, last)
		require.Less(t, next, Max)
		last = next
	}
}
