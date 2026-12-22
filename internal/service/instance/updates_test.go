package instance

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		latest, current string
		want            bool
	}{
		{"1.0.1", "1.0.0", true},
		{"1.10.0", "1.9.0", true},
		{"1.0.0", "v1.0.0-rc.1", true},
		{"1.0.0", "1.0.0", false},
		{"1.0.0", "1.1.0", false},
		{"1.0.0", "dev", false},
		{"1.0.0", "af8e23f", false},
		{"1.0.0", "v0.9.0-3-gaf8e23f", true},
		{"", "1.0.0", false},
	} {
		require.Equal(t, c.want, newer(c.latest, c.current), "%s over %s", c.latest, c.current)
	}
}
