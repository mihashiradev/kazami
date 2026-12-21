package wire

import (
	"math"
	"testing"

	"github.com/prometheus/prometheus/prompb"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/plog/plogotlp"
)

func TestMetrics(t *testing.T) {
	raw := Metrics(1_700_000_000_123, []Label{{"os", "linux"}, {"empty", ""}}, []Sample{
		{Name: "a", Value: -1.5, Labels: []Label{{"mount", "/"}}}, {Name: "nan", Value: math.NaN()}, {Name: "b", Value: 0},
	}, []Meta{{Name: "a", Type: Gauge, Help: "About a"}})
	var got prompb.WriteRequest
	require.NoError(t, got.Unmarshal(raw))
	require.Equal(t, prompb.WriteRequest{
		Timeseries: []prompb.TimeSeries{
			{Labels: []prompb.Label{{Name: "__name__", Value: "a"}, {Name: "os", Value: "linux"}, {Name: "mount", Value: "/"}}, Samples: []prompb.Sample{{Value: -1.5, Timestamp: 1_700_000_000_123}}},
			{Labels: []prompb.Label{{Name: "__name__", Value: "b"}, {Name: "os", Value: "linux"}}, Samples: []prompb.Sample{{Timestamp: 1_700_000_000_123}}},
		},
		Metadata: []prompb.MetricMetadata{{Type: prompb.MetricMetadata_GAUGE, MetricFamilyName: "a", Help: "About a"}},
	}, got)
}

func TestLogs(t *testing.T) {
	raw := Logs([]Label{{"host.id", "h1"}, {"none", ""}}, []Record{
		{TimeNs: 5, Severity: Error, Body: "boom\n  at x", Attrs: []Label{{"log.iostream", "stderr"}}}, {TimeNs: 6, Body: ""},
	})
	req := plogotlp.NewExportRequest()
	require.NoError(t, req.UnmarshalProto(raw))
	require.Equal(t, 2, req.Logs().LogRecordCount())
	res := req.Logs().ResourceLogs().At(0)
	require.Equal(t, map[string]any{"host.id": "h1"}, res.Resource().Attributes().AsRaw())
	one := res.ScopeLogs().At(0).LogRecords().At(0)
	require.Equal(t, "boom\n  at x", one.Body().Str())
	require.Equal(t, "error", one.SeverityText())
	require.EqualValues(t, 17, one.SeverityNumber())
	require.EqualValues(t, 5, one.Timestamp())
	require.Equal(t, map[string]any{"log.iostream": "stderr"}, one.Attributes().AsRaw())
}
