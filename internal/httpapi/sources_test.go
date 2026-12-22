package httpapi

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/klauspost/compress/snappy"
	"github.com/prometheus/prometheus/prompb"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/pmetric"
	"go.opentelemetry.io/collector/pdata/pmetric/pmetricotlp"
)

// otlpMetrics sends gauges of services: service → metric → value.
func (h *hub) otlpMetrics(key string, services map[string]map[string]float64, attrs ...string) result {
	h.t.Helper()
	md := pmetric.NewMetrics()
	for service, list := range services {
		rm := md.ResourceMetrics().AppendEmpty()
		rm.Resource().Attributes().PutStr("service.name", service)
		for i := 0; i+1 < len(attrs); i += 2 {
			rm.Resource().Attributes().PutStr(attrs[i], attrs[i+1])
		}
		for name, v := range list {
			x := rm.ScopeMetrics().AppendEmpty().Metrics().AppendEmpty()
			x.SetName(name)
			p := x.SetEmptyGauge().DataPoints().AppendEmpty()
			p.SetTimestamp(pcommon.NewTimestampFromTime(h.now()))
			p.SetDoubleValue(v)
			p.Attributes().PutStr("pod", service+"-1")
		}
	}
	raw, err := pmetricotlp.NewExportRequestFromMetrics(md).MarshalProto()
	require.NoError(h.t, err)
	return h.request("/otlp/v1/metrics", key, "application/x-protobuf", raw, "User-Agent", "OTel-OTLP-Exporter-Go/1.28.0")
}

func sourceByName(b *client, name string) m {
	b.h.t.Helper()
	return find(b.h.t, items(b.ok("GET", "/orgs/acme/sources", nil)), "name", name)
}

func TestSourcesAreFoundAndBound(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	_, key := newKey(b, "gateway", nil)
	require.Equal(t, 200, h.otlpMetrics(key, map[string]map[string]float64{"checkout": {"orders": 3}, "payments": {"orders": 5}}, "deployment.environment", "production").code)

	checkout := sourceByName(b, "checkout")
	require.Equal(t, "unknown", checkout["state"], "the key has no project")
	require.Equal(t, "otlp", checkout["kind"])
	require.Equal(t, "production", checkout["resource"].(m)["deployment.environment"])
	require.Equal(t, "gateway", checkout["key"].(m)["name"])
	require.Equal(t, "OTel-OTLP-Exporter-Go/1.28.0", checkout["version"])
	require.Len(t, items(b.ok("GET", "/orgs/acme/sources", nil)), 2, "a source is a service")
	require.InDelta(t, 2, checkout["series"], 0, "orders and target_info")

	// The hidden label of the hub is not in answers.
	require.Equal(t, map[string]string{"checkout": "3", "payments": "5"}, values(b, "orders", "job"))
	require.NotContains(t, b.ok("GET", "/orgs/acme/prom/api/v1/labels", nil).text, "kz_")
	require.NotContains(t, b.ok("GET", "/orgs/acme/prom/api/v1/series?match[]=orders", nil).text, "kz_")

	id := checkout["id"].(string)
	bound := b.ok("PATCH", "/orgs/acme/sources/"+id, m{"project": shop, "name": "Checkout", "tags": []string{"env:prod"}})
	require.Equal(t, "ok", bound.at("state"))
	b.do("PATCH", "/orgs/acme/sources/"+id, m{"name": "x"}, "If-Match", "1").fails(412, "version_mismatch")
	h.wait(time.Second)
	h.otlpMetrics(key, map[string]map[string]float64{"checkout": {"orders": 4}})
	require.Equal(t, map[string]string{"": "3", shop: "4"}, values(b, `orders{job="checkout"}`, "project"), "new data goes to the project, the old stays without one")

	fams := b.ok("GET", "/orgs/acme/sources/"+id+"/families", nil)
	f := items(fams)[0]
	require.Equal(t, "orders", f["name"])
	require.InDelta(t, 2, f["series"], 0, "one before the binding, one after")
	require.InDelta(t, 1, f["labels"].(m)["pod"], 0)
}

func TestPausedRejectedFiltered(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	_, key := newKey(b, "shop", shop)
	send := func(v float64) {
		h.wait(time.Second)
		require.Equal(t, 200, h.otlpMetrics(key, map[string]map[string]float64{"api": {"hits": v, "debug_one": v, "debug_two": v}}).code)
	}
	send(1)
	src := sourceByName(b, "api")
	require.Equal(t, "ok", src["state"], "the key has a project")
	id := src["id"].(string)

	b.ok("PATCH", "/orgs/acme/sources/"+id, m{"paused": true})
	send(2)
	require.Equal(t, map[string]string{"": "1"}, values(b, "hits", "x"), "nothing is written while paused")
	require.Equal(t, "paused", sourceByName(b, "api")["state"])
	b.ok("PATCH", "/orgs/acme/sources/"+id, m{"paused": false, "rules": []m{{"type": "drop_metric", "pattern": "debug_*", "enabled": true}, {"type": "drop_label", "pattern": "pod", "enabled": true}}})
	send(3)
	require.Equal(t, "3", values(b, "hits", "pod")[""], "the label is gone")
	require.Equal(t, map[string]string{"": "1"}, values(b, "debug_one", "x"), "only the old point")
	b.do("PATCH", "/orgs/acme/sources/"+id, m{"rules": []m{{"type": "drop_label", "pattern": "__name__", "enabled": true}}}).fails(422, "validation_failed")

	b.ok("POST", "/orgs/acme/sources/"+id+"/reject", nil)
	send(4)
	require.Equal(t, map[string]string{"": "3"}, values(b, "hits", "x"))
	require.Equal(t, "rejected", sourceByName(b, "api")["state"])
	b.ok("POST", "/orgs/acme/sources/restore", nil)
	send(5)
	require.Equal(t, map[string]string{"": "5"}, values(b, "hits", "x"))

	b.ok("DELETE", "/orgs/acme/sources/"+id, nil)
	send(6)
	require.NotEqual(t, id, sourceByName(b, "api")["id"], "a program that keeps sending appears again")
}

func TestRemoteWriteSources(t *testing.T) {
	h, b := ready(t)
	_, key := newKey(b, "prom", nil)
	write := func(agent string, cluster string) {
		req := sample(h.now(), 1, "__name__", "up", "job", "node", "cluster", cluster)
		res := h.writeAs(key, agent, req)
		require.Equal(t, 204, res.code, res.text)
	}
	write("Prometheus/2.53.1", "eu")
	write("Prometheus/2.53.1", "us")
	write("Alloy/v1.4.0 (linux)", "eu")
	names := map[string]string{}
	for _, s := range items(b.ok("GET", "/orgs/acme/sources", nil)) {
		names[s["name"].(string)] = s["version"].(string)
	}
	require.Equal(t, map[string]string{"eu": "Alloy/v1.4.0", "us": "Prometheus/2.53.1"}, map[string]string{"us": names["us"], "eu": names["eu"]})
	require.Len(t, names, 2, "eu of Prometheus and eu of Alloy are two programs with one name")

	// Descriptions come in requests without series: no new source for them.
	raw, err := (&prompb.WriteRequest{Metadata: []prompb.MetricMetadata{{Type: prompb.MetricMetadata_GAUGE, MetricFamilyName: "up", Help: "Is it alive"}}}).Marshal()
	require.NoError(t, err)
	require.Equal(t, 204, h.request("/api/v1/write", key, "application/x-protobuf", snappy.Encode(nil, raw), "Content-Encoding", "snappy", "User-Agent", "Prometheus/2.53.1").code)
	require.Equal(t, 204, h.request("/api/v1/write", key, "application/x-protobuf", snappy.Encode(nil, raw), "Content-Encoding", "snappy", "User-Agent", "Prometheus/3.0.0").code)
	require.Len(t, items(b.ok("GET", "/orgs/acme/sources", nil)), 3)
}

func TestScrapeTargets(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	var hits atomic.Int32
	var fail atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if fail.Load() {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		require.Equal(t, "Bearer secret-token", r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		_, _ = fmt.Fprint(w, "# HELP node_load1 Load of a minute.\n# TYPE node_load1 gauge\nnode_load1 0.5\nnode_load1{cpu=\"1\",job=\"own\"} 0.25\n")
	}))
	defer target.Close()
	scrape := m{"url": target.URL + "/metrics", "intervalS": 15, "auth": "bearer", "secret": "secret-token"}

	check := b.ok("POST", "/orgs/acme/sources/check", m{"project": shop, "scrape": scrape})
	require.Equal(t, true, check.at("ok"))
	require.InDelta(t, 2, check.at("samples"), 0)
	require.Empty(t, items(b.ok("GET", "/orgs/acme/sources", nil)), "a check saves nothing")

	res := b.ok("POST", "/orgs/acme/sources", m{"kind": "scrape", "name": "node", "project": shop, "scrape": scrape})
	id := res.at("id").(string)
	require.Equal(t, false, res.at("scrape").(m)["hasSecret"] == false)
	require.NotContains(t, res.text, "secret-token")
	now := b.ok("POST", "/orgs/acme/sources/"+id+"/scrape", nil)
	require.Equal(t, true, now.at("ok"), now.text)
	require.Equal(t, map[string]string{"node": "1"}, values(b, "up", "job"))
	require.Equal(t, map[string]string{"": "0.5", "1": "0.25"}, values(b, "node_load1", "cpu"))
	require.Equal(t, map[string]string{"": "0.5", "own": "0.25"}, values(b, "node_load1", "exported_job"))
	require.Equal(t, "gauge", find(t, items(b.ok("GET", "/orgs/acme/sources/"+id+"/families", nil)), "name", "node_load1")["type"])

	fail.Store(true)
	h.wait(time.Second)
	now = b.ok("POST", "/orgs/acme/sources/"+id+"/scrape", nil)
	require.Equal(t, false, now.at("ok"))
	src := sourceByName(b, "node")
	require.Equal(t, "error", src["state"])
	require.Contains(t, src["scrape"].(m)["lastError"], "503")
	require.Equal(t, map[string]string{"node": "0"}, values(b, "up", "job"))

	in := scrape
	delete(in, "secret")
	fail.Store(false)
	b.ok("PATCH", "/orgs/acme/sources/"+id, m{"scrape": in})
	h.wait(time.Second)
	require.Equal(t, true, b.ok("POST", "/orgs/acme/sources/"+id+"/scrape", nil).at("ok"), "the saved secret stays")
	b.do("POST", "/orgs/acme/sources", m{"kind": "scrape", "name": "x", "project": shop, "scrape": m{"url": "ftp://x", "intervalS": 7}}).fails(422, "validation_failed")
}

func TestSyslog(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	udp, err := net.ListenPacket("udp", "127.0.0.1:0") //nolint:noctx // a local test listener
	require.NoError(t, err)
	tcp, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // a local test listener
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = h.deps.Ingest.ServeSyslog(ctx, udp, tcp); close(done) }()
	defer func() { cancel(); <-done }()

	stamp := h.now().UTC().Format(time.RFC3339)
	conn, err := net.Dial("udp", udp.LocalAddr().String()) //nolint:noctx // a local test connection
	require.NoError(t, err)
	_, err = fmt.Fprintf(conn, "<11>1 %s router-1 dhcpd 42 - - lease failed", stamp)
	require.NoError(t, err)
	_ = conn.Close()
	var src m
	require.Eventually(t, func() bool {
		list := items(b.ok("GET", "/orgs/acme/sources", nil))
		if len(list) == 0 {
			return false
		}
		src = list[0]
		return src["lastSeen"] != nil
	}, 10*time.Second, 50*time.Millisecond)
	require.Equal(t, "syslog", src["kind"])
	require.Equal(t, "unknown", src["state"])
	require.Equal(t, []any{"127.0.0.1/32"}, src["senders"])

	// A source with the network of the sender takes its lines; the unknown one is gone.
	b.ok("POST", "/orgs/acme/sources", m{"kind": "syslog", "name": "Office", "project": shop, "senders": []string{"127.0.0.0/8"}})
	list := items(b.ok("GET", "/orgs/acme/sources", nil))
	require.Len(t, list, 1)
	tc, err := net.Dial("tcp", tcp.Addr().String()) //nolint:noctx // a local test connection
	require.NoError(t, err)
	at := h.now().UTC().Format(time.Stamp)
	line := "<12>" + at + " switch-2 kernel: port 4 down"
	_, err = fmt.Fprintf(tc, "%d %s", len(line), line)
	require.NoError(t, err)
	_, err = fmt.Fprint(tc, "<14>"+at+" switch-2 kernel: port 4 up\n")
	require.NoError(t, err)
	_ = tc.Close()
	require.Eventually(t, func() bool {
		h.flushLogs()
		return len(h.messages(b, m{"project": []string{shop}})) == 2
	}, 10*time.Second, 50*time.Millisecond)
	got := b.ok("POST", "/orgs/acme/logs/search", h.around(m{"project": []string{shop}})).at("lines").([]any)
	first := got[len(got)-1].(m)
	require.Equal(t, "warn", first["level"])
	require.Equal(t, "switch-2", first["host"])
	require.Equal(t, "kernel", first["name"])
	require.Equal(t, "system", first["type"])

	b.ok("PUT", "/orgs/acme/sources/settings", m{"syslogUnknown": false})
	require.Equal(t, m{"syslogHere": true, "syslogUnknown": false}, b.ok("GET", "/orgs/acme/sources/settings", nil).json())
}

func TestSourceRights(t *testing.T) {
	h, b := ready(t)
	shop, blog := newProject(b, "Shop"), newProject(b, "Blog")
	_, free := newKey(b, "free", nil)
	_, own := newKey(b, "shop", shop)
	h.otlpMetrics(free, map[string]map[string]float64{"stray": {"x": 1}})
	h.otlpMetrics(own, map[string]map[string]float64{"api": {"x": 1}})
	ed := invite(h, b, "ed@example.com", newRole(b, "Nobody", nil))
	b.ok("POST", "/orgs/acme/projects/"+shop+"/members", m{"email": "ed@example.com", "role": "admin"})
	list := items(ed.ok("GET", "/orgs/acme/sources", nil))
	require.Len(t, list, 1, "unknown sources need rights in the organization")
	require.Equal(t, "api", list[0]["name"])
	stray := sourceByName(b, "stray")["id"].(string)
	ed.do("PATCH", "/orgs/acme/sources/"+stray, m{"project": shop}).fails(404, "not_found")
	ed.do("PATCH", "/orgs/acme/sources/"+list[0]["id"].(string), m{"project": blog}).fails(403, "forbidden")

	// A deleted project leaves its sources unknown.
	b.ok("PATCH", "/orgs/acme/sources/"+stray, m{"project": blog})
	b.ok("DELETE", "/orgs/acme/projects/"+blog, m{"name": "Blog"})
	require.Equal(t, "unknown", sourceByName(b, "stray")["state"])
	require.True(t, strings.HasPrefix(sourceByName(b, "api")["state"].(string), "ok"))
}

// writeAs sends points as a program with its own User-Agent.
func (h *hub) writeAs(key, agent string, series ...prompb.TimeSeries) result {
	h.t.Helper()
	raw, err := (&prompb.WriteRequest{Timeseries: series}).Marshal()
	require.NoError(h.t, err)
	return h.request("/api/v1/write", key, "application/x-protobuf", snappy.Encode(nil, raw), "Content-Encoding", "snappy", "User-Agent", agent)
}
