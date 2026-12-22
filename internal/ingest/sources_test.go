package ingest

import (
	"testing"
	"time"

	"github.com/prometheus/prometheus/model/labels"
	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/store/metrics"
)

func TestParseSyslog(t *testing.T) {
	now, p := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC), newSyslogParser()
	l, ok := p.parse([]byte("<165>1 2026-12-21T09:59:58Z web-1 nginx 7 ID47 - request slow\n"), now)
	require.True(t, ok)
	require.Equal(t, "web-1", l.row.Host)
	require.Equal(t, "nginx", l.row.Name)
	require.Equal(t, "info", l.row.Level)
	require.Equal(t, "request slow", l.row.Message)
	require.Equal(t, time.Date(2026, 12, 21, 9, 59, 58, 0, time.UTC), l.row.Time)

	l, ok = p.parse([]byte("<11>Dec 21 09:59:00 router dhcpd[12]: lease failed"), now)
	require.True(t, ok)
	require.Equal(t, "error", l.row.Level)
	require.Equal(t, "dhcpd", l.row.Name)
	require.Equal(t, "lease failed", l.row.Message)
	require.Equal(t, now, l.row.Time, "a local time without a zone is not used")

	l, ok = p.parse([]byte("<11>door is open"), now)
	require.True(t, ok)
	require.Equal(t, "error", l.row.Level)
	require.Contains(t, "door is open", l.row.Message)

	l, ok = p.parse([]byte("just text from a cheap device"), now)
	require.True(t, ok, "a line is kept even if it is not syslog")
	require.Equal(t, "just text from a cheap device", l.row.Message)
	_, ok = p.parse([]byte("\r\n"), now)
	require.False(t, ok)
}

func TestFilters(t *testing.T) {
	require.True(t, Matches([]string{"debug_*"}, "debug_x"))
	for _, c := range []struct {
		pattern, name string
		want          bool
	}{
		{"up", "up", true}, {"up", "ups", false}, {"*", "anything", true}, {"a*b*c", "a1b2c", true}, {"a*b*c", "acb", false}, {"ab*ba", "aba", false},
		{"http.*/x", "http.server/x", true}, {"a[1]*", "a[1]b", true}, {"a[1]*", "a1b", false},
	} {
		require.Equal(t, c.want, Matches([]string{c.pattern}, c.name), "%s %s", c.pattern, c.name)
	}
	require.False(t, Matches([]string{"debug_*"}, "x_debug"))
	in := Batch{Series: []Series{
		{Labels: []labels.Label{{Name: "__name__", Value: "debug_x"}}, Points: []metrics.Point{{}, {}}},
		{Labels: []labels.Label{{Name: "__name__", Value: "hits"}, {Name: "pod", Value: "a"}}, Points: []metrics.Point{{}}},
	}}
	filter([]Rule{{Type: DropMetric, Pattern: "debug_*", Enabled: true}, {Type: DropLabel, Pattern: "pod", Enabled: true}, {Type: DropMetric, Pattern: "hits", Enabled: false}}, &in)
	require.Len(t, in.Series, 1)
	require.Equal(t, []labels.Label{{Name: "__name__", Value: "hits"}}, in.Series[0].Labels)
	require.Equal(t, 2, in.Rejected[Filtered])
	require.Zero(t, lost(in.Rejected), "the sender is not told about it")
}

func TestIdentityOfRemoteWrite(t *testing.T) {
	b := Batch{Series: []Series{{Labels: []labels.Label{{Name: "__name__", Value: "up"}, {Name: "cluster", Value: "eu"}}}}}
	id, name := identityRemote("k1", "Prometheus/2.53.1 (linux)", b)
	require.Equal(t, "k1|prometheus|eu", id)
	require.Equal(t, "eu", name)
	b.Series = append(b.Series, Series{Labels: []labels.Label{{Name: "__name__", Value: "go_goroutines"}}})
	id, _ = identityRemote("k1", "Prometheus/2.53.1", b)
	require.Equal(t, "k1|prometheus|", id, "a label of one metric is not a name of the sender")
	id, name = identityRemote("k1", "Alloy/v1.4.0", Batch{})
	require.Equal(t, "k1|alloy|", id)
	require.Equal(t, "alloy", name)
}
