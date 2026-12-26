package version

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRelease(t *testing.T) {
	was := Version
	defer func() { Version = was }()
	for v, want := range map[string]string{
		"1.0.0": "1.0.0", "v1.2.3": "1.2.3", "1.1.0-rc.1": "1.1.0-rc.1", "dev": "", "v1.0.0-5-gabcdef": "", "v1.0.0-dirty": "", "0.0.0-rehearsal": "", "4355b54": "",
	} {
		Version = v
		require.Equal(t, want, Release(), v)
	}
}
