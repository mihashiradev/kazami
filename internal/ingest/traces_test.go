package ingest

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.opentelemetry.io/collector/pdata/ptrace/ptraceotlp"

	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/internal/store/metrics"
	"github.com/mihashiradev/kazami/internal/store/traces"
)

// Names with ids inside do not fill the store of metrics.
func TestSpanNamesAreLimited(t *testing.T) {
	s := &Service{requests: map[manager.Key]*spanCounts{}, counted: map[countedKey]time.Time{}}
	src, now := &source{id: "s", store: manager.Key{Org: "o", Store: "p"}, project: "p"}, time.Now()
	for i := range 3 * maxSpanNames {
		s.countSpans(src, []traces.Span{{Service: "api", Name: fmt.Sprint("GET /", i), Kind: traces.Server}, {Service: "api", Name: "select", Kind: traces.Client}}, now)
	}
	names, total := map[string]bool{}, 0.0
	s.requestSeries(now, func(_ manager.Key, one metrics.Series) {
		if one.Labels.Get("__name__") == MetricSpanCalls {
			names[one.Labels.Get("span_name")] = true
			total += one.Points[len(one.Points)-1].V
		}
	})
	require.Len(t, names, maxSpanNames+1)
	require.True(t, names[otherNames])
	require.InDelta(t, 3*maxSpanNames, total, 0, "requests to others are not requests to this service")

	later := now.Add(countIdle + time.Second)
	s.requestSeries(later, func(manager.Key, metrics.Series) { t.Error("nobody has asked for a long time") })
	require.Empty(t, s.requests)
}

func TestSpansOf(t *testing.T) {
	rs := ptrace.NewResourceSpans()
	rs.Resource().Attributes().PutStr("service.name", "api")
	rs.Resource().Attributes().PutStr("os.type", "linux")
	spans := rs.ScopeSpans().AppendEmpty().Spans()
	at := time.Now()
	one := spans.AppendEmpty()
	one.SetTraceID(pcommon.TraceID{1})
	one.SetSpanID(pcommon.SpanID{1})
	one.SetStartTimestamp(pcommon.NewTimestampFromTime(at))
	one.SetEndTimestamp(pcommon.NewTimestampFromTime(at.Add(-time.Second))) // clocks jump
	for i := range maxSpanAttrs + 5 {
		one.Attributes().PutStr(fmt.Sprint("k", i), strings.Repeat("x", 2*maxAttrValue))
	}
	for range maxEvents + 3 {
		one.Events().AppendEmpty().Attributes().PutStr("exception.stacktrace", strings.Repeat("y", 2*maxTrouble))
	}
	one.Links().AppendEmpty()
	spans.AppendEmpty().SetName("without ids")

	list, refused := spansOf(rs, spot{"web-01", "api-1"})
	require.Equal(t, 1, refused)
	require.Len(t, list, 1)
	got := list[0]
	require.Zero(t, got.Duration)
	require.True(t, got.Entry)
	require.Equal(t, traces.Internal, got.Kind)
	require.Equal(t, "web-01/api-1", got.Host+"/"+got.Container)
	require.Equal(t, []traces.Attr{{Name: "os.type", Value: "linux"}}, got.Resource)
	require.Len(t, got.Attrs, maxSpanAttrs)
	require.LessOrEqual(t, len(got.Attrs[0].Value), maxAttrValue)
	inside := 0
	for _, e := range got.Events {
		inside += sizeOf(e.Attrs)
	}
	require.LessOrEqual(t, inside, maxInside)
	require.Equal(t, 5+maxEvents+3-len(got.Events)+1, got.Dropped)
}

// The check of the shape lets through everything that a request may have inside.
func TestTracesShape(t *testing.T) {
	td := ptrace.NewTraces()
	rs := td.ResourceSpans().AppendEmpty()
	rs.Resource().Attributes().PutStr("a", "b")
	ss := rs.ScopeSpans().AppendEmpty()
	ss.Scope().Attributes().PutStr("a", "b")
	one := ss.Spans().AppendEmpty()
	one.Attributes().PutEmptySlice("list").AppendEmpty().SetInt(1)
	one.Events().AppendEmpty().Attributes().PutEmptyMap("map").PutStr("a", "b")
	one.Links().AppendEmpty().Attributes().PutStr("a", "b")
	one.Status().SetMessage("x")
	raw, err := ptraceotlp.NewExportRequestFromTraces(td).MarshalProto()
	require.NoError(t, err)
	require.Equal(t, 23, parts(t, raw, tracesShape))
}
