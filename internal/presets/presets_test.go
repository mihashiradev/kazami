package presets

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/store/metrics"
)

func TestPresets(t *testing.T) {
	e := metrics.NewEngine(slog.New(slog.DiscardHandler), 1, 0)
	ids := map[string]bool{}
	for _, p := range All {
		require.False(t, ids[p.ID], p.ID)
		ids[p.ID] = true
		_, err := e.Parse(strings.NewReplacer("$filter", `host="web-01"`, "$window", "1m").Replace(p.Expr))
		require.NoError(t, err, p.ID)
		require.Contains(t, p.Expr, "$filter")
	}
}
