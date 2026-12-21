package diskusage

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOf(t *testing.T) {
	u, err := Of(t.TempDir())
	require.NoError(t, err)
	require.Positive(t, u.Total)
	require.LessOrEqual(t, u.Free, u.Total)
	require.InDelta(t, 75, Usage{Total: 400, Free: 100}.Percent(), 0.01)
	require.Zero(t, Usage{}.Percent())
	_, err = Of("/no/such/directory")
	require.Error(t, err)
}
