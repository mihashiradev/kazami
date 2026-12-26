package ingest

import (
	"bytes"
	"compress/gzip"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/snappy"
	"github.com/klauspost/compress/zstd"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/prometheus/model/labels"
	"github.com/prometheus/prometheus/model/value"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/pmetric"

	"github.com/mihashiradev/kazami/internal/service/core"
	"github.com/mihashiradev/kazami/internal/store/metrics"
)

func TestStamp(t *testing.T) {
	l := func(pairs ...string) (out []labels.Label) {
		for i := 0; i < len(pairs); i += 2 {
			out = append(out, labels.Label{Name: pairs[i], Value: pairs[i+1]})
		}
		return out
	}
	got, ok := stamp(l("__name__", "up", "job", "api", "empty", "", "kz_source", "forged"), "p1", "", "", "")
	require.True(t, ok)
	require.Equal(t, `{__name__="up", job="api", project="p1"}`, got.String())

	// A sender cannot write into a foreign project, and nothing is lost.
	got, ok = stamp(l("__name__", "up", "project", "p2", "exported_project", "x"), "p1", "", "", "")
	require.True(t, ok)
	require.Equal(t, `{__name__="up", exported_exported_project="p2", exported_project="x", project="p1"}`, got.String())
	got, ok = stamp(l("__name__", "up", "project", "p2"), "", "", "", "")
	require.True(t, ok)
	require.Equal(t, `{__name__="up", exported_project="p2"}`, got.String())

	// Only the hub knows the name of a host with an agent. Other programs name their hosts themselves.
	got, ok = stamp(l("__name__", "up", "host", "h2"), "p1", "h1", "", "")
	require.True(t, ok)
	require.Equal(t, `{__name__="up", exported_host="h2", host="h1", project="p1"}`, got.String())
	got, ok = stamp(l("__name__", "up", "host", "h2"), "p1", "", "", "")
	require.True(t, ok)
	require.Equal(t, `{__name__="up", host="h2", project="p1"}`, got.String())

	many := l("__name__", "up")
	for i := range maxLabels {
		many = append(many, labels.Label{Name: "l" + strings.Repeat("x", i), Value: "1"})
	}
	for name, bad := range map[string][]labels.Label{
		"no name": l("job", "api"), "long value": l("__name__", "up", "a", strings.Repeat("x", maxLabelValue+1)),
		"not text": l("__name__", "up", "a", "\xff"), "twice": l("__name__", "up", "a", "1", "a", "2"), "many": many,
	} {
		_, ok := stamp(bad, "p1", "", "", "")
		require.False(t, ok, name)
	}
}

func TestRateLimits(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	s := New(&core.Core{Now: func() time.Time { return now }}, Options{Registry: prometheus.NewRegistry()})
	a, b, c, other := &key{id: "a", org: "1"}, &key{id: "b", org: "1"}, &key{id: "c", org: "1"}, &key{id: "d", org: "2"}
	require.NoError(t, s.allow(a, keyBurst))
	var busy *BusyError
	require.ErrorAs(t, s.allow(a, keyRate*3), &busy)
	require.Equal(t, 3*time.Second, busy.After)
	now = now.Add(3 * time.Second)
	require.NoError(t, s.allow(a, keyRate*3))

	// The keys of an organization share its own limit.
	require.NoError(t, s.allow(b, keyBurst))
	require.ErrorAs(t, s.allow(c, keyBurst), &busy)
	require.NoError(t, s.allow(other, keyBurst))
	// More than a burst at once also passes, otherwise the sender would repeat it for ever.
	now = now.Add(time.Hour)
	require.NoError(t, s.allow(a, keyBurst*2))
}

func TestSecret(t *testing.T) {
	require.Equal(t, "kz_ing_x", secret("Bearer kz_ing_x"))
	require.Equal(t, "kz_ing_x", secret("bearer  kz_ing_x"))
	require.Equal(t, "kz_ing_x", secret("Basic YW55Omt6X2luZ194")) // any:kz_ing_x
	require.Empty(t, secret("Digest kz_ing_x"))
	require.Empty(t, secret(""))
}

func TestUnpack(t *testing.T) {
	text := []byte(strings.Repeat("kazami ", 100))
	var gz bytes.Buffer
	z := gzip.NewWriter(&gz)
	_, _ = z.Write(text)
	require.NoError(t, z.Close())
	zw, err := zstd.NewWriter(nil)
	require.NoError(t, err)
	for encoding, raw := range map[string][]byte{"": text, "snappy": snappy.Encode(nil, text), "gzip": gz.Bytes(), "zstd": zw.EncodeAll(text, nil)} {
		got, err := unpack(encoding, raw)
		require.NoError(t, err, encoding)
		require.Equal(t, text, got, encoding)
	}
	_, err = unpack("br", text)
	require.ErrorIs(t, err, errEncoding)

	// Small requests that become huge.
	bomb := make([]byte, maxUnpacked+1)
	gz.Reset()
	z = gzip.NewWriter(&gz)
	_, _ = z.Write(bomb)
	require.NoError(t, z.Close())
	for encoding, raw := range map[string][]byte{"snappy": snappy.Encode(nil, bomb), "gzip": gz.Bytes(), "zstd": zw.EncodeAll(bomb, nil)} {
		_, err := unpack(encoding, raw)
		require.ErrorIs(t, err, errTooLarge, encoding)
	}
}

// lines prints a batch as "series value".
func lines(b Batch) map[string]float64 {
	out := map[string]float64{}
	for _, s := range b.Series {
		for _, p := range s.Points {
			out[labels.New(s.Labels...).String()] = p.V
		}
	}
	return out
}

func TestTranslate(t *testing.T) {
	at := pcommon.NewTimestampFromTime(time.UnixMilli(1_700_000_000_000))
	md := pmetric.NewMetrics()
	rm := md.ResourceMetrics().AppendEmpty()
	require.NoError(t, rm.Resource().Attributes().FromRaw(map[string]any{
		"service.name": "api", "service.namespace": "shop", "service.instance.id": "i1", "host.name": "web-01", "cloud.region": "eu",
	}))
	add := rm.ScopeMetrics().AppendEmpty().Metrics()

	m := add.AppendEmpty()
	m.SetName("http.server.requests")
	m.SetDescription("Requests")
	sum := m.SetEmptySum()
	sum.SetIsMonotonic(true)
	sum.SetAggregationTemporality(pmetric.AggregationTemporalityCumulative)
	p := sum.DataPoints().AppendEmpty()
	p.SetTimestamp(at)
	p.SetIntValue(7)
	p.Attributes().PutStr("http.method", "GET")
	p.Attributes().PutStr("host", "forged")
	p.Attributes().PutStr("service", "basket")

	m = add.AppendEmpty()
	m.SetName("system.memory.usage")
	m.SetUnit("By")
	g := m.SetEmptyGauge().DataPoints().AppendEmpty()
	g.SetTimestamp(at)
	g.SetDoubleValue(1.5)

	m = add.AppendEmpty()
	m.SetName("latency")
	m.SetUnit("s")
	hist := m.SetEmptyHistogram()
	hist.SetAggregationTemporality(pmetric.AggregationTemporalityCumulative)
	h := hist.DataPoints().AppendEmpty()
	h.SetTimestamp(at)
	h.ExplicitBounds().FromRaw([]float64{0.1, 1})
	h.BucketCounts().FromRaw([]uint64{1, 2, 3})
	h.SetCount(6)
	h.SetSum(9)

	m = add.AppendEmpty()
	m.SetName("delta")
	d := m.SetEmptySum()
	d.SetIsMonotonic(true)
	d.SetAggregationTemporality(pmetric.AggregationTemporalityDelta)
	d.DataPoints().AppendEmpty().SetTimestamp(at)

	b, err := fromOTLP(md, maxParts)
	require.NoError(t, err)
	series := func(name string, more ...string) string {
		return labels.FromStrings(append([]string{"__name__", name, "job", "shop/api", "instance", "i1", "host", "web-01", "service", "api"}, more...)...).String()
	}
	require.Equal(t, map[string]float64{
		series("http_server_requests_total", "http_method", "GET", "exported_service", "basket"): 7,
		series("system_memory_usage_bytes"):            1.5,
		series("latency_seconds_bucket", "le", "0.1"):  1,
		series("latency_seconds_bucket", "le", "1"):    3,
		series("latency_seconds_bucket", "le", "+Inf"): 6,
		series("latency_seconds_sum"):                  9,
		series("latency_seconds_count"):                6,
		series("target_info", "cloud_region", "eu"):    1,
	}, lines(b))
	require.Equal(t, map[metrics.Reason]int{Delta: 1}, b.Rejected)
	require.Contains(t, b.Meta, Meta{Name: "http_server_requests_total", Type: "counter", Help: "Requests"})
	require.EqualValues(t, 1_700_000_000_000, b.Series[0].Points[0].T)
}

func translated(t *testing.T, md pmetric.Metrics) map[string]float64 {
	t.Helper()
	b, err := fromOTLP(md, maxParts)
	require.NoError(t, err)
	return lines(b)
}

func TestTranslateExponential(t *testing.T) {
	md := pmetric.NewMetrics()
	m := md.ResourceMetrics().AppendEmpty().ScopeMetrics().AppendEmpty().Metrics().AppendEmpty()
	m.SetName("size")
	e := m.SetEmptyExponentialHistogram()
	e.SetAggregationTemporality(pmetric.AggregationTemporalityCumulative)
	p := e.DataPoints().AppendEmpty()
	p.SetScale(1) // two buckets for a power of two
	p.SetZeroCount(1)
	p.Positive().SetOffset(0) // (1, 1.41], (1.41, 2], (2, 2.83]
	p.Positive().BucketCounts().FromRaw([]uint64{1, 2, 4})
	p.SetCount(8)
	got := translated(t, md)
	require.EqualValues(t, 1, got[`{__name__="size_bucket", le="1"}`])
	require.EqualValues(t, 4, got[`{__name__="size_bucket", le="2"}`])
	require.EqualValues(t, 8, got[`{__name__="size_bucket", le="4"}`])
	require.EqualValues(t, 8, got[`{__name__="size_bucket", le="+Inf"}`])
	require.EqualValues(t, 8, got[`{__name__="size_count"}`])
	require.NotContains(t, got, `{__name__="size_sum"}`)

	p.SetFlags(pmetric.DefaultDataPointFlags.WithNoRecordedValue(true))
	require.True(t, value.IsStaleNaN(translated(t, md)[`{__name__="size_count"}`]))
	require.True(t, math.IsNaN(stale))
}
