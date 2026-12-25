package promtext

import (
	"testing"

	"github.com/prometheus/prometheus/model/labels"
	"github.com/stretchr/testify/require"
)

func TestRead(t *testing.T) {
	text := `# HELP http_seconds How long
# TYPE http_seconds histogram
http_seconds_bucket{le="1",job="own",exported_job="older"} 3
http_seconds_bucket{le="+Inf"} 4
# HELP alone Has no type
alone 5 1700000000000
`
	rename := Exported("job")
	got := map[string]float64{}
	var at *int64
	meta, err := Read([]byte(text), "text/plain; version=0.0.4", 10, func(ls labels.Labels, ts *int64, v float64) {
		got[ls.String()] = v
		if ts != nil {
			at = ts
		}
		if ls.Has("job") {
			require.Equal(t, "exported_exported_job", rename(ls, "job"), "a name that is taken is not used")
			require.Equal(t, "le", rename(ls, "le"))
		}
	})
	require.NoError(t, err)
	require.Len(t, got, 3)
	require.InDelta(t, 5, got[`{__name__="alone"}`], 0)
	require.EqualValues(t, 1_700_000_000_000, *at)
	require.Equal(t, []Meta{{"http_seconds", "histogram", "How long"}}, meta)

	none := func(labels.Labels, *int64, float64) {}
	_, err = Read([]byte(text), "", 2, none)
	require.ErrorIs(t, err, ErrTooMany)
	_, err = Read([]byte("<html>top secret</html>"), "text/html", 10, none)
	require.ErrorIs(t, err, ErrFormat)
	require.NotContains(t, err.Error(), "secret")

	_, err = Read([]byte("# TYPE jobs counter\njobs_total 7\n# EOF\n"), "application/openmetrics-text; version=1.0.0", 10, none)
	require.NoError(t, err)
}

func TestInstance(t *testing.T) {
	for raw, want := range map[string]string{
		"http://db:9187/metrics": "db:9187", "http://db/metrics": "db:80", "https://db": "db:443", "http://[::1]/metrics": "[::1]:80", "http://[::1]:9100": "[::1]:9100",
	} {
		require.Equal(t, want, Instance(raw), raw)
	}
}
