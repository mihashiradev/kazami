package ingest

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/prometheus/prompb"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/plog"
	"go.opentelemetry.io/collector/pdata/plog/plogotlp"
	"go.opentelemetry.io/collector/pdata/pmetric"
	"go.opentelemetry.io/collector/pdata/pmetric/pmetricotlp"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// parts returns how many parts the hub counts in a message.
func parts(t *testing.T, raw []byte, of *shape) int {
	t.Helper()
	left := maxParts
	require.NoError(t, walk(raw, of, &left, maxDepth))
	return maxParts - left
}

func inside(number protowire.Number, raw []byte) []byte {
	return protowire.AppendBytes(protowire.AppendTag(nil, number, protowire.BytesType), raw)
}

func TestPartsAreCountedBeforeDecoding(t *testing.T) {
	md := pmetric.NewMetrics()
	rm := md.ResourceMetrics().AppendEmpty()    // 1, with a resource 2, a scope 3 and the list of the scope 4
	rm.Resource().Attributes().PutStr("a", "b") // a pair and a value: 6
	ms := rm.ScopeMetrics().AppendEmpty().Metrics()
	ms.AppendEmpty().SetEmptyGauge().DataPoints().AppendEmpty().Attributes().PutStr("a", "b") // a metric, a gauge, a point, a pair, a value: 11
	h := ms.AppendEmpty().SetEmptyHistogram().DataPoints().AppendEmpty()                      // 14
	h.Exemplars().AppendEmpty().FilteredAttributes().PutStr("a", "b")                         // 17
	list := h.Attributes().PutEmptySlice("list")                                              // a pair, a value, a list: 20
	list.AppendEmpty().SetInt(1)
	list.AppendEmpty().SetEmptyMap().PutInt("x", 1) // 2 values, a map, a pair, a value: 25
	ms.AppendEmpty().SetEmptyExponentialHistogram().DataPoints().AppendEmpty()
	ms.AppendEmpty().SetEmptySummary().DataPoints().AppendEmpty().QuantileValues().AppendEmpty()
	raw, err := pmetricotlp.NewExportRequestFromMetrics(md).MarshalProto()
	require.NoError(t, err)
	require.Equal(t, 25+5+4, parts(t, raw, metricsShape), "an exponential histogram has two lists of buckets")

	ld := plog.NewLogs()
	rows := ld.ResourceLogs().AppendEmpty().ScopeLogs().AppendEmpty().LogRecords()
	for range 10 {
		rows.AppendEmpty().Attributes().PutStr("a", "b") // a line, a body, a pair, a value
	}
	raw, err = plogotlp.NewExportRequestFromLogs(ld).MarshalProto()
	require.NoError(t, err)
	require.Equal(t, 4+40, parts(t, raw, logsShape))

	raw, err = (&prompb.WriteRequest{
		Timeseries: []prompb.TimeSeries{{Labels: make([]prompb.Label, 3), Samples: make([]prompb.Sample, 5), Histograms: make([]prompb.Histogram, 1)}}, Metadata: make([]prompb.MetricMetadata, 2),
	}).Marshal()
	require.NoError(t, err)
	require.Equal(t, 1+3+5+1+2, parts(t, raw, remoteShape))

	raw, err = proto.Marshal(&agentproto.Report{Facts: &agentproto.HostFacts{}, Containers: []*agentproto.Container{{Ports: []*agentproto.Port{{}, {}}}, {}}})
	require.NoError(t, err)
	require.Equal(t, 1+2+2, parts(t, raw, reportShape))
}

func TestHeavyRequestsAreRefused(t *testing.T) {
	// Two bytes for a point.
	points := bytes.Repeat([]byte{1<<3 | 2, 0}, 1000)
	raw := inside(1, inside(2, inside(2, inside(5, points))))
	require.NoError(t, checkProto(raw, metricsShape, 1004))
	require.ErrorIs(t, checkProto(raw, metricsShape, 1003), errTooLarge)
	require.Error(t, checkProto(raw[:len(raw)-1], metricsShape, 2000), "a torn message")

	// Lists in lists: a decoder that calls itself for every level ends the whole program.
	deep := []byte{}
	for range 1000 {
		deep = inside(5, inside(1, deep))
	}
	raw = inside(1, inside(2, inside(2, inside(5, deep))))
	require.ErrorIs(t, checkProto(raw, logsShape, maxParts), errDepth)

	require.NoError(t, checkJSON([]byte(`{"a":["[[[\"{{{",{}]}`), 3))
	require.ErrorIs(t, checkJSON([]byte(`[{},{},{}]`), 3), errTooLarge)
	require.ErrorIs(t, checkJSON([]byte(strings.Repeat(`{"arrayValue":{"values":[`, 1000)), maxParts), errDepth)
	require.NoError(t, checkJSON([]byte(`"\`), 3))
}

func TestBudget(t *testing.T) {
	slots, parts := budget(0)
	require.Equal(t, []int{16, maxParts}, []int{slots, parts})
	slots, parts = budget(10 << 30)
	require.Equal(t, []int{16, maxParts}, []int{slots, parts})
	slots, parts = budget(512 << 20)
	require.Equal(t, 2, slots)
	require.Less(t, parts, maxParts)
	require.GreaterOrEqual(t, parts, minParts)
}

func TestTranslationDoesNotGrow(t *testing.T) {
	at := pcommon.Timestamp(1_700_000_000_000_000_000)
	md := pmetric.NewMetrics()
	rm := md.ResourceMetrics().AppendEmpty()
	rm.Resource().Attributes().PutStr("service.name", strings.Repeat("x", 1<<20))
	ms := rm.ScopeMetrics().AppendEmpty().Metrics()
	hist := ms.AppendEmpty()
	hist.SetName("h")
	d := hist.SetEmptyHistogram()
	d.SetAggregationTemporality(pmetric.AggregationTemporalityCumulative)
	big := d.DataPoints().AppendEmpty()
	big.SetTimestamp(at)
	big.ExplicitBounds().FromRaw(make([]float64, maxBuckets+1))
	few := d.DataPoints().AppendEmpty()
	few.SetTimestamp(at)
	few.ExplicitBounds().FromRaw([]float64{1})
	for range 3 * maxLabels {
		few.Attributes().PutStr("a"+strings.Repeat("b", few.Attributes().Len()), "v")
	}
	b, err := fromOTLP(md, 100)
	require.NoError(t, err)
	require.Equal(t, 1, b.Rejected[TooManyBuckets])
	for _, one := range b.Series {
		for _, l := range one.Labels {
			require.LessOrEqual(t, len(l.Value), maxLabelValue+1)
		}
		_, ok := stamp(one.Labels, "", "", "", "")
		require.False(t, ok, "what is too long or too much is refused as before")
	}

	// A request of small messages must not give more points than a request may have.
	md = pmetric.NewMetrics()
	e := md.ResourceMetrics().AppendEmpty().ScopeMetrics().AppendEmpty().Metrics().AppendEmpty()
	e.SetName("e")
	x := e.SetEmptyExponentialHistogram()
	x.SetAggregationTemporality(pmetric.AggregationTemporalityCumulative)
	for range 10 {
		x.DataPoints().AppendEmpty().SetTimestamp(at)
	}
	_, err = fromOTLP(md, 200)
	require.ErrorIs(t, err, errTooLarge)
	_, err = fromOTLPParts(md, 1000)
	require.NoError(t, err)
}

func TestLinesShareAttributesOfTheResource(t *testing.T) {
	ld := plog.NewLogs()
	rl := ld.ResourceLogs().AppendEmpty()
	rl.Resource().Attributes().PutStr("service.name", "api")
	rl.Resource().Attributes().PutStr("region", "eu")
	sl := rl.ScopeLogs().AppendEmpty()
	for _, text := range []string{"one", "two", ""} {
		r := sl.LogRecords().AppendEmpty()
		r.Body().SetStr(text)
		if text != "" {
			r.Attributes().PutStr("region", "us")
			r.Attributes().PutStr("user", text)
		}
	}
	rows, refused := fromOTLPLogs(ld, "", "", time.Now())
	require.Zero(t, refused)
	require.Len(t, rows, 2, "a line without a text and attributes says nothing")
	require.Len(t, rows[0].Shared, 1)
	require.Same(t, &rows[0].Shared[0], &rows[1].Shared[0])
	require.Len(t, rows[1].Attrs, 1, "the resource is stronger, as before")
	require.Equal(t, "two", rows[1].Attrs[0].Value)
}
