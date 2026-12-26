package httpapi

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/pmetric"
	"go.opentelemetry.io/collector/pdata/pmetric/pmetricotlp"

	"github.com/mihashiradev/kazami/internal/presets"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// serviceList lists services by "stack/name@hosts".
func serviceList(b *client) map[string]m {
	b.h.t.Helper()
	out := map[string]m{}
	for _, s := range items(b.ok("GET", "/orgs/acme/services", nil)) {
		out[fmt.Sprint(s["stack"], "/", s["name"], "@", s["hosts"])] = s
	}
	return out
}

func part(name, project, service string, change ...func(*agentproto.Container)) *agentproto.Container {
	return box(name, "running", 1, append([]func(*agentproto.Container){func(c *agentproto.Container) { c.ComposeProject, c.ComposeService = project, service }}, change...)...)
}

// requestsOf writes how many requests a program has answered: a half with 200 and a half with 500.
func (h *hub) requestsOf(key, name string, n int64, resource ...string) {
	h.t.Helper()
	md := pmetric.NewMetrics()
	rm := md.ResourceMetrics().AppendEmpty()
	rm.Resource().Attributes().PutStr("service.name", name)
	for i := 0; i+1 < len(resource); i += 2 {
		rm.Resource().Attributes().PutStr(resource[i], resource[i+1])
	}
	x := rm.ScopeMetrics().AppendEmpty().Metrics().AppendEmpty()
	x.SetName("http.server.request.duration")
	x.SetUnit("s")
	hist := x.SetEmptyHistogram()
	hist.SetAggregationTemporality(pmetric.AggregationTemporalityCumulative)
	for _, code := range []string{"200", "500"} {
		p := hist.DataPoints().AppendEmpty()
		p.SetTimestamp(pcommon.NewTimestampFromTime(h.now()))
		p.Attributes().PutStr("http.response.status_code", code)
		p.SetCount(uint64(n))
		p.BucketCounts().FromRaw([]uint64{0, uint64(n), 0})
		p.ExplicitBounds().FromRaw([]float64{0.1, 0.2})
		p.SetSum(float64(n) * 0.15)
	}
	raw, err := pmetricotlp.NewExportRequestFromMetrics(md).MarshalProto()
	require.NoError(h.t, err)
	require.Equal(h.t, 200, h.request("/otlp/v1/metrics", key, "application/x-protobuf", raw).code)
}

func inSwarm(c *agentproto.Container) { c.Swarm = true }

func TestServices(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	_, key := newAgentKey(b, "agent", shop)
	say := func(host string, list ...*agentproto.Container) {
		h.t.Helper()
		h.reported(key, reportOf(host, list...))
	}
	first := []*agentproto.Container{
		part("shop-api-1", "shop", "api"), part("shop-api-2", "shop", "api"), part("shop-db-1", "shop", "db"), box("redis", "running", 1),
		part("mesh_proxy.1", "mesh", "proxy", inSwarm),
	}
	say("web-01", first...)
	say("web-02", part("shop-api-1", "shop", "api"), part("mesh_proxy.2", "mesh", "proxy", inSwarm))
	at := h.now()
	h.metrics(key, "web-01", sample(at, 10, "__name__", "container_cpu_usage_percent", "container", "shop-api-1"), sample(at, 5, "__name__", "container_cpu_usage_percent", "container", "shop-api-2"))

	h.wait(15 * time.Second)

	// The same Compose on two hosts is two services, a service of Swarm is one.
	list := serviceList(b)
	require.Len(t, list, 5)
	api, other, proxy := list["shop/api@[web-01]"], list["shop/api@[web-02]"], list["mesh/proxy@[web-01 web-02]"]
	require.Equal(t, "ok", api["state"])
	require.InDelta(t, 2, api["total"], 0)
	require.InDelta(t, 1, api["twins"], 0)
	require.InDelta(t, 15, api["metrics"].(m)["cpu"], 0)
	require.Equal(t, "shop", api["project"])
	require.Equal(t, true, proxy["swarm"])
	require.InDelta(t, 0, proxy["twins"], 0)
	require.Equal(t, "ok", list["/redis@[web-01]"]["state"])
	require.Equal(t, api["id"], containerList(b, "?host=web-01")["shop-api-2"]["serviceId"])
	require.Equal(t, other["id"], b.ok("GET", "/orgs/acme/hosts/web-02/containers/shop-api-1", nil).at("serviceId"))
	b.do("GET", "/orgs/acme/services/nope", nil).fails(404, "service_not_found")

	// A person joins them, and old addresses still work. So they do when the services are split.
	id := func(s m) string { return "/orgs/acme/services/" + s["id"].(string) }
	b.do("PATCH", id(proxy), m{"joined": true}).fails(422, "validation_failed")
	joined := b.ok("PATCH", id(other), m{"joined": true}).json()
	require.Equal(t, []any{"web-01", "web-02"}, joined["hosts"])
	require.InDelta(t, 3, joined["total"], 0)
	require.Equal(t, true, joined["joined"])
	for _, one := range []m{api, other, joined} {
		require.Equal(t, joined["id"], b.ok("GET", id(one), nil).at("id"))
	}
	require.Len(t, serviceList(b), 4)
	say("web-02", part("shop-api-1", "shop", "api"), part("mesh_proxy.2", "mesh", "proxy", inSwarm), part("shop-db-1", "shop", "db"))
	require.InDelta(t, 1, serviceList(b)["shop/db@[web-02]"]["twins"], 0, "only the service that was asked for is joined")
	split := b.ok("PATCH", id(joined), m{"joined": false}).json()
	require.Equal(t, api["id"], split["id"])
	require.Equal(t, api["id"], b.ok("GET", id(joined), nil).at("id"))
	require.Equal(t, other["id"], b.ok("GET", id(other), nil).at("id"))

	// How its containers do.
	fail := func(c *agentproto.Container) { c.State, c.ExitCode, c.FinishedAtMs = "exited", 1, h.now().UnixMilli() }
	stop := func(c *agentproto.Container) { c.State, c.Stopped, c.FinishedAtMs = "exited", true, 5 }
	state := func(boxes ...*agentproto.Container) []any {
		h.t.Helper()
		h.wait(time.Second)
		say("web-01", boxes...)
		s := b.ok("GET", id(api), nil).json()
		return []any{s["state"], s["running"], s["total"]}
	}
	one := func(change ...func(*agentproto.Container)) *agentproto.Container {
		return part("shop-api-1", "shop", "api", change...)
	}
	two := part("shop-api-2", "shop", "api")
	require.Equal(t, []any{"partial", 1.0, 2.0}, state(one(fail), two))
	require.Equal(t, []any{"ok", 1.0, 1.0}, state(one(stop), two))
	require.Equal(t, []any{"ok", 1.0, 1.0}, state(two), "a removed container is not counted")
	require.Equal(t, []any{"down", 0.0, 1.0}, state(one(fail)))
	happened := items(b.ok("GET", id(joined)+"/events", nil))
	require.Equal(t, []any{"web-01", "shop-api-1", "die"}, []any{happened[0]["host"], happened[0]["container"], happened[0]["kind"]})
	b.do("GET", "/orgs/acme/services/nope/events", nil).fails(404, "service_not_found")
	require.Equal(t, []any{"partial", 0.0, 1.0}, state(one(func(c *agentproto.Container) { c.Health = "unhealthy" })))
	require.Equal(t, []any{"stopped", 0.0, 1.0}, state(one(stop)))
	h.wait(5 * time.Minute)
	h.check()
	require.Equal(t, "silent", b.ok("GET", id(proxy), nil).at("state"))

	// They are found by search, and only by those who may see their hosts.
	found := items(b.ok("GET", "/orgs/acme/search?q=proxy", nil))
	require.Equal(t, "service", found[0]["kind"])
	require.Equal(t, proxy["id"], found[0]["id"])
}

func TestServiceOfOTLP(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	_, agent := newAgentKey(b, "agent", shop)
	_, key := newKey(b, "apps", shop)
	const docker = "0123456789ab"
	api := part("shop-api-1", "shop", "api", func(c *agentproto.Container) { c.Id = docker + "cdef0123456789" })
	h.reported(agent, reportOf("web-01", api, part("shop-web-1", "shop", "web")))

	// send writes the requests of a program: 60 in a minute, a half of them have failed.
	send := func(name string, resource ...string) {
		h.t.Helper()
		for _, n := range []int64{0, 60} {
			h.requestsOf(key, name, n, resource...)
			h.wait(time.Minute)
		}
	}
	send("checkout", "service.instance.id", "a", "service.version", "2.1")
	list := serviceList(b)
	require.Len(t, list, 3)
	alone := list["/checkout@[]"]
	require.Equal(t, "otlp", alone["origin"])
	require.Equal(t, "ok", alone["state"])
	require.Equal(t, []any{m{"name": "a", "version": "2.1"}}, alone["instances"])
	require.InDelta(t, 50, alone["requests"].(m)["errors"], 0.1)
	require.Greater(t, alone["requests"].(m)["rate"], 0.0)
	require.Equal(t, map[string]string{"checkout": "1"}, values(b, `count by (service) (target_info{job="checkout"})`, "service"))

	// The graphs of its page say the same.
	graph := func(preset, legend string) map[string]string {
		h.t.Helper()
		i := slices.IndexFunc(presets.All, func(p presets.Preset) bool { return p.ID == preset })
		require.Equal(t, legend, presets.All[i].Legend)
		return values(b, "round("+strings.NewReplacer("$filter", `job="checkout"`, "$window", "5m").Replace(presets.All[i].Expr)+", 0.01)", legend)
	}
	require.Equal(t, map[string]string{"2xx": "0.4", "5xx": "0.4"}, graph("svc_codes", "code"))
	require.Equal(t, map[string]string{"": "50"}, graph("svc_errors", ""))
	require.Equal(t, map[string]string{"p50": "0.15", "p95": "0.2"}, graph("svc_latency", "quantile"))
	require.Empty(t, graph("svc_cpu", "instance"))
	require.Empty(t, graph("svc_mem", "instance"))

	// The id of its container tells whose data it is.
	send("orders", "host.name", docker)
	list = serviceList(b)
	require.Len(t, list, 3)
	linked := list["shop/api@[web-01]"]
	require.Equal(t, "container", linked["origin"])
	require.NotNil(t, linked["requests"].(m)["rate"])
	src := linked["sources"].([]any)[0].(m)
	require.Equal(t, "orders", src["job"])

	// A person knows better, and the hub does not change it.
	link := func(source m, service any) m {
		return b.ok("PUT", "/orgs/acme/sources/"+source["id"].(string)+"/service", m{"service": service}).json()
	}
	require.Equal(t, "otlp", link(src, "")["origin"])
	send("orders", "host.name", docker)
	require.Len(t, serviceList(b), 4)
	require.Equal(t, "web", link(src, list["shop/web@[web-01]"]["id"])["name"])
	require.Len(t, serviceList(b), 3)
	b.do("PUT", "/orgs/acme/sources/"+src["id"].(string)+"/service", m{"service": alone["id"]}).fails(422, "validation_failed")

	// Without its containers the program is a service of its own again.
	h.reported(agent, reportOf("web-01", api))
	require.Equal(t, "otlp", serviceList(b)["/orders@[]"]["origin"])
	h.wait(15 * time.Minute)
	require.Equal(t, "silent", serviceList(b)["/orders@[]"]["state"])
}

func TestServiceLabel(t *testing.T) {
	h, b := ready(t)
	_, agent := newAgentKey(b, "agent", newProject(b, "Shop"))
	h.reported(agent, reportOf("web-01", part("shop-api-1", "shop", "api")))
	lines := func(name string, more ...string) {
		h.t.Helper()
		about := map[string]string{"kazami.source": "container", "container.name": name}
		for i := 0; i+1 < len(more); i += 2 {
			about[more[i]] = more[i+1]
		}
		require.Equal(t, 200, h.otlpLogs(agent, logData(h.now(), about, "info it works"), agentproto.HeaderHost, "web-01", agentproto.HeaderBatch, name).code)
	}
	lines("shop-api-1", "compose.project", "shop", "compose.service", "api")
	lines("redis")
	h.deps.Ingest.WriteCounts(t.Context())
	require.Equal(t, map[string]string{"api": "1"}, values(b, `log_lines_total{source="shop-api-1",compose="shop"}`, "service"))
	require.Equal(t, map[string]string{"redis": "1"}, values(b, `log_lines_total{source="redis"}`, "service"))
	h.flushLogs()
	require.Equal(t, []string{"it works"}, h.messages(b, m{"query": "service:redis"}))
}

func TestWhatMenuShows(t *testing.T) {
	_, b := ready(t)
	require.Equal(t, "services", b.ok("GET", "/orgs/acme", nil).at("workloads"))
	require.Equal(t, "containers", b.ok("PATCH", "/orgs/acme", m{"workloads": "containers"}).at("workloads"))
	b.do("PATCH", "/orgs/acme", m{"workloads": "pods"}).fails(422, "validation_failed")
}
