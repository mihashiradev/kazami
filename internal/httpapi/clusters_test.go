package httpapi

import (
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/mihashiradev/kazami/pkg/agentproto"
)

func (h *hub) cluster(key, host string, r *agentproto.ClusterReport) result {
	h.t.Helper()
	raw, err := proto.Marshal(r)
	require.NoError(h.t, err)
	z, err := zstd.NewWriter(nil)
	require.NoError(h.t, err)
	return h.request(agentproto.PathCluster, key, "application/x-protobuf", z.EncodeAll(raw, nil), "Content-Encoding", "zstd", agentproto.HeaderHost, host)
}

func swarmNode(id string, manager bool, change ...func(*agentproto.ClusterNode)) *agentproto.ClusterNode {
	n := &agentproto.ClusterNode{Id: "node-" + id, Name: id, Manager: manager, State: "ready", Availability: "active", Address: "10.0.0.1", Version: "28.3.2", Cores: 4, MemoryBytes: 8 << 30}
	for _, fn := range change {
		fn(n)
	}
	return n
}

// swarm is a cluster of two managers and a worker. The service api has two containers of three, and
// cache has none at all.
func swarm(change ...func(*agentproto.ClusterReport)) *agentproto.ClusterReport {
	r := &agentproto.ClusterReport{
		Kind: "swarm", Id: "swarm-1", Version: "28.3.2",
		Nodes: []*agentproto.ClusterNode{swarmNode("m1", true, func(n *agentproto.ClusterNode) { n.Leader = true }), swarmNode("m2", true), swarmNode("w1", false)},
		Services: []*agentproto.ClusterService{
			{Id: "s1", Stack: "shop", Name: "api", Mode: "replicated", Image: "shop/api:2", Running: 2, Desired: 3, Nodes: []string{"node-m1", "node-w1"}, Trouble: &agentproto.ClusterTrouble{Reason: "image", Detail: "manifest unknown", Count: 1}},
			{Id: "s2", Stack: "shop", Name: "cache", Mode: "replicated", Image: "redis:8", Desired: 2, Volumes: []string{"shop_cache"}, Trouble: &agentproto.ClusterTrouble{Reason: "no_place", Detail: "insufficient memory", Count: 2}},
			{Id: "s3", Name: "off", Mode: "replicated", Image: "x"},
		},
	}
	for _, fn := range change {
		fn(r)
	}
	return r
}

func swarmHost(id, clusterID string, boxes ...*agentproto.Container) *agentproto.Report {
	return &agentproto.Report{HostId: "id-" + id, Hostname: id, Agent: &agentproto.AgentInfo{Version: "v1"}, Facts: &agentproto.HostFacts{DockerVersion: "28"}, Containers: boxes, Member: &agentproto.Member{Kind: "swarm", NodeId: "node-" + id, ClusterId: clusterID}}
}

func task(stack, service, name string) *agentproto.Container {
	return box(name, "running", 1, func(c *agentproto.Container) { c.Swarm, c.ComposeProject, c.ComposeService = true, stack, service })
}

func clusterOf(b *client) m {
	b.h.t.Helper()
	list := items(b.ok("GET", "/orgs/acme/clusters", nil))
	require.Len(b.h.t, list, 1)
	return list[0]
}

func eventKinds(b *client, id string) (out []string) {
	b.h.t.Helper()
	for _, e := range items(b.ok("GET", "/orgs/acme/clusters/"+id+"/events", nil)) {
		out = append(out, e["kind"].(string)+" "+e["subject"].(string))
	}
	return out
}

func serviceNamed(b *client, name string) m {
	b.h.t.Helper()
	return find(b.h.t, items(b.ok("GET", "/orgs/acme/services", nil)), "name", name)
}

func TestClusters(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	_, key := newAgentKey(b, "agent", shop)
	workers := func() *agentproto.ReportResponse {
		return h.reported(key, swarmHost("w1", "", task("shop", "api", "shop_api.2")))
	}
	first := func() *agentproto.ReportResponse {
		return h.reported(key, swarmHost("m1", "swarm-1", task("shop", "api", "shop_api.1")))
	}
	second := func() *agentproto.ReportResponse { return h.reported(key, swarmHost("m2", "swarm-1")) }

	// Off by default: nobody is asked, nothing is shown and nothing is kept.
	require.Equal(t, false, b.ok("GET", "/me", nil).at("org", "clusters"))
	require.Nil(t, first().GetConfig().GetCluster())
	require.Equal(t, 200, h.cluster(key, "id-m1", swarm()).code)
	b.do("GET", "/orgs/acme/clusters", nil).fails(409, "clusters_off")
	rules := func() (n int) {
		for _, r := range items(b.ok("GET", "/orgs/acme/alert-rules", nil)) {
			if tpl, _ := r["template"].(string); len(tpl) > 8 && tpl[:8] == "cluster/" {
				n++
			}
		}
		return n
	}
	require.Zero(t, rules(), "rules sleep")

	b.ok("PATCH", "/instance/modules", m{"clusters": true})
	require.Equal(t, true, b.ok("GET", "/me", nil).at("org", "clusters"))
	require.Equal(t, 8, rules())
	require.Empty(t, items(b.ok("GET", "/orgs/acme/clusters", nil)))

	// A worker alone knows nothing about the cluster, and the page says so.
	require.True(t, workers().GetConfig().GetCluster().GetOn())
	require.False(t, workers().GetConfig().GetCluster().GetSpeak())
	require.Equal(t, []any{"w1"}, b.ok("GET", "/orgs/acme/clusters", nil).at("lost"))
	require.Equal(t, 409, h.cluster(key, "id-w1", swarm()).code, "a worker cannot speak for the cluster")

	// The hub listens to one manager.
	require.True(t, first().GetConfig().GetCluster().GetSpeak())
	require.Equal(t, 200, h.cluster(key, "id-m1", swarm()).code)
	require.False(t, second().GetConfig().GetCluster().GetSpeak())
	require.Equal(t, 200, h.cluster(key, "id-m2", swarm(func(r *agentproto.ClusterReport) { r.Services = nil })).code, "it did not know yet that it is not needed")

	c := clusterOf(b)
	id := c["id"].(string)
	require.Equal(t, []any{"swarm", "swarm", "28.3.2", shop, "partial", "m1"}, []any{c["name"], c["kind"], c["version"], c["project"], c["state"], c["speaker"]})
	nodes, services := c["nodes"].([]any), c["services"].([]any)
	require.Len(t, nodes, 3)
	require.Equal(t, []any{"m1", "manager", true}, []any{nodes[0].(m)["host"], nodes[0].(m)["role"], nodes[0].(m)["leader"]})
	require.Equal(t, "w1", nodes[2].(m)["host"])
	require.Empty(t, b.ok("GET", "/orgs/acme/clusters", nil).at("lost"))
	require.Len(t, services, 3)

	// A service knows how many containers it needs, and the one without any is seen as well.
	api, cache := serviceNamed(b, "api"), serviceNamed(b, "cache")
	require.Equal(t, []any{"partial", 2.0, 3.0}, []any{api["state"], api["running"], api["total"]})
	require.Equal(t, []any{"down", 0.0, 2.0, "redis", "shop"}, []any{cache["state"], cache["running"], cache["total"], cache["type"], cache["stack"]})
	require.Empty(t, cache["containers"])
	require.Equal(t, api["id"], services[0].(m)["id"])
	require.Equal(t, cache["id"], services[1].(m)["id"])
	require.Equal(t, "no_place", services[1].(m)["trouble"].(m)["reason"])
	require.Equal(t, cache["id"], b.ok("GET", "/orgs/acme/services/"+cache["id"].(string), nil).at("id"))
	require.Equal(t, "cluster", items(b.ok("GET", "/orgs/acme/search?q=swarm", nil))[0]["kind"])

	// A moment without a container is not an event, a minute is.
	tick := func(change ...func(*agentproto.ClusterReport)) {
		first()
		second()
		workers()
		require.Equal(t, 200, h.cluster(key, "id-m1", swarm(change...)).code)
	}
	healthy := func(r *agentproto.ClusterReport) {
		for _, s := range r.GetServices() {
			s.Running, s.Trouble = s.GetDesired(), nil
		}
	}
	tick()
	require.Empty(t, eventKinds(b, id))
	h.wait(time.Minute)
	tick()
	require.ElementsMatch(t, []string{"service_short shop_api", "service_short shop_cache"}, eventKinds(b, id))
	h.wait(30 * time.Second)
	tick(healthy, func(r *agentproto.ClusterReport) {
		r.Services[0].Image = "shop/api:3"
		r.Services = r.GetServices()[:2]
		r.Nodes[2].Availability = "drain"
	})
	require.NotContains(t, eventKinds(b, id), "service_full shop_api", "it may crash again in a moment")
	h.wait(45 * time.Second)
	tick(healthy, func(r *agentproto.ClusterReport) {
		r.Services[0].Image = "shop/api:3"
		r.Services = r.GetServices()[:2]
		r.Nodes[2].Availability = "drain"
	})
	require.Subset(t, eventKinds(b, id), []string{"service_full shop_api", "service_full shop_cache", "service_updated shop_api", "service_removed off", "node_drain w1"})
	require.Equal(t, "ok", clusterOf(b)["state"])
	require.Equal(t, map[string]string{"m1": "1", "m2": "1", "w1": "1"}, values(b, `cluster_node_ready{cluster="swarm",host!=""}`, "host"))
	require.Equal(t, map[string]string{"api": "3", "cache": "2"}, values(b, `cluster_service_replicas_running{namespace="shop"}`, "service"))

	// The managers have lost each other. What was known stays.
	require.Equal(t, 200, h.cluster(key, "id-m1", &agentproto.ClusterReport{Kind: "swarm", Id: "swarm-1", Problem: "no_leader"}).code)
	c = clusterOf(b)
	require.Equal(t, []any{"down", "no_leader"}, []any{c["state"], c["problem"]})
	require.Len(t, c["nodes"], 3)

	// The speaker is silent, so another manager is asked.
	h.wait(61 * time.Second)
	require.True(t, second().GetConfig().GetCluster().GetSpeak())
	require.Equal(t, 200, h.cluster(key, "id-m2", swarm(healthy)).code)
	require.Equal(t, "m2", clusterOf(b)["speaker"])
	h.wait(4 * time.Minute)
	require.Equal(t, "silent", clusterOf(b)["state"])

	// Names, rights and the end.
	stranger := invite(h, b, "stranger@example.com", newRole(b, "Stranger", m{}))
	require.Empty(t, stranger.do("GET", "/orgs/acme/clusters", nil).json()["items"])
	stranger.do("GET", "/orgs/acme/clusters/"+id+"/events", nil).fails(404, "not_found")
	viewer := invite(h, b, "viewer@example.com", "viewer")
	require.Len(t, items(viewer.ok("GET", "/orgs/acme/clusters", nil)), 1)
	viewer.do("PATCH", "/orgs/acme/clusters/"+id, m{"name": "x"}).fails(403, "forbidden")
	b.do("PATCH", "/orgs/acme/clusters/"+id, m{"name": " "}).fails(422, "validation_failed")
	b.ok("PATCH", "/orgs/acme/clusters/"+id, m{"name": "Shop  prod"})
	require.Equal(t, "Shop prod", clusterOf(b)["name"])
	require.Equal(t, "renameCluster", items(b.ok("GET", "/orgs/acme/audit?limit=1", nil))[0]["action"])
	b.ok("DELETE", "/orgs/acme/clusters/"+id, nil)
	require.Empty(t, items(b.ok("GET", "/orgs/acme/clusters", nil)))
	require.Equal(t, 200, h.cluster(key, "id-m2", swarm()).code)
	require.NotEqual(t, id, clusterOf(b)["id"], "an agent has told about it again")

	b.ok("PATCH", "/instance/modules", m{"clusters": false})
	require.Equal(t, "3", h.value("SELECT count(*) FROM hosts WHERE node_id = '' AND cluster_id IS NULL"))
	require.Nil(t, first().GetConfig().GetCluster())
	_, err := proto.Marshal(first())
	require.NoError(t, err)
}

// A machine that was taken out of its cluster and turned off is not a trouble.
func TestLeavingCluster(t *testing.T) {
	h, b := ready(t)
	b.ok("PATCH", "/instance/modules", m{"clusters": true})
	_, key := newAgentKey(b, "agent", nil)
	names := func() []string {
		var out []string
		for name := range hostList(b) {
			out = append(out, name)
		}
		return out
	}
	h.reported(key, swarmHost("m1", "swarm-1"))
	h.reported(key, swarmHost("w1", ""))
	require.Equal(t, 200, h.cluster(key, "id-m1", swarm()).code)
	without := func(r *agentproto.ClusterReport) { r.Nodes = r.GetNodes()[:2] }

	// Its agent has started again and does not know yet that the hub asks about clusters.
	restarted := swarmHost("w1", "")
	restarted.Member = nil
	h.reported(key, restarted)
	require.Equal(t, "w1", clusterOf(b)["nodes"].([]any)[2].(m)["host"])

	require.Equal(t, 200, h.cluster(key, "id-m1", swarm(without)).code)
	h.check()
	require.Len(t, names(), 2, "it still works")
	h.wait(2 * time.Minute)
	h.reported(key, swarmHost("m1", "swarm-1"))
	require.Equal(t, 200, h.cluster(key, "id-m1", swarm(without)).code)
	h.check()
	require.Equal(t, []string{"m1"}, names())
	require.Contains(t, eventKinds(b, clusterOf(b)["id"].(string)), "node_removed w1")

	// It may come back with the same key.
	h.reported(key, swarmHost("w1", ""))
	require.Len(t, names(), 2)

	// A host that a person has removed may not.
	b.ok("DELETE", "/orgs/acme/hosts/w1", nil)
	require.Equal(t, 410, h.report(key, swarmHost("w1", "")).code)

	// Leaving is told by the machine itself too. A silent machine that is still in the cluster stays.
	h.reported(key, swarmHost("m2", "swarm-1"))
	require.Equal(t, 200, h.cluster(key, "id-m1", swarm(without)).code)
	out := swarmHost("m2", "")
	out.Member = &agentproto.Member{}
	h.reported(key, out)
	h.wait(2 * time.Minute)
	h.check()
	require.Equal(t, []string{"m1"}, names(), "m1 is silent as well, but nobody has taken it out")
}

func TestClusterAlerts(t *testing.T) {
	h, b := ready(t)
	b.ok("PATCH", "/instance/modules", m{"clusters": true})
	_, key := newAgentKey(b, "agent", nil)
	step := func(w1 bool, change ...func(*agentproto.ClusterReport)) {
		h.wait(15 * time.Second)
		h.reported(key, swarmHost("m1", "swarm-1"))
		if w1 {
			h.reported(key, swarmHost("w1", ""))
		}
		require.Equal(t, 200, h.cluster(key, "id-m1", swarm(change...)).code)
		h.check()
		h.evaluate()
	}
	firing := func() []string {
		out := []string{}
		for _, a := range items(b.ok("GET", "/orgs/acme/alerts", nil)) {
			if a["state"] == "firing" {
				ls := a["labels"].(m)
				who, _ := ls["service"].(string)
				if who == "" {
					who, _ = ls["node"].(string)
				}
				if who == "" {
					who, _ = ls["host"].(string)
				}
				out = append(out, a["severity"].(string)+" "+who)
			}
		}
		return out
	}
	for range 12 { // three minutes
		step(true)
	}
	require.ElementsMatch(t, []string{"critical cache", "critical api"}, firing(), "one has no place, the other one no image")
	cause := func(service string) m {
		for _, a := range items(b.ok("GET", "/orgs/acme/alerts", nil)) {
			if a["labels"].(m)["service"] == service {
				return a["cause"].(m)
			}
		}
		return nil
	}
	require.Equal(t, m{"reason": "no_place", "code": 0.0, "detail": "insufficient memory", "line": ""}, cause("cache"))
	require.Equal(t, "image", cause("api")["reason"])
	for range 12 {
		step(true)
	}
	require.Len(t, firing(), 2, "nobody is told about the same trouble twice")

	// The machine is off together with its agent: one alert is enough.
	down := func(r *agentproto.ClusterReport) {
		r.Nodes[2].State, r.Services = "down", nil
	}
	for range 24 {
		step(false, down)
	}
	require.Equal(t, []string{"critical w1"}, firing())

	b.ok("PATCH", "/instance/modules", m{"clusters": false})
	h.evaluate()
	require.Equal(t, []string{"critical w1"}, firing(), "the host is silent whatever clusters are")
}

// Organizations that are older than clusters get their rules once, also those that have others.
func TestOldOrganizationsGetClusterRules(t *testing.T) {
	h, b := ready(t)
	b.ok("PATCH", "/instance/modules", m{"clusters": true})
	count := func() string { return h.value("SELECT count(*) FROM alert_rules WHERE template LIKE 'cluster/%'") }
	require.Equal(t, "8", count())
	_, err := sqlExec(h, "DELETE FROM alert_rules WHERE template LIKE 'cluster/%'")
	require.NoError(t, err)
	require.NoError(t, h.deps.Alerts.Prepare(t.Context()))
	require.Equal(t, "0", count(), "deleted rules do not come back")
	_, err = sqlExec(h, "UPDATE orgs SET clusters_ready = 0")
	require.NoError(t, err)
	for range 2 {
		require.NoError(t, h.deps.Alerts.Prepare(t.Context()))
		require.Equal(t, "8", count())
	}

	// Who had clusters before Kubernetes gets only the new ones, and what they have deleted stays deleted.
	_, err = sqlExec(h, "DELETE FROM alert_rules WHERE template IN ('cluster/image', 'cluster/update', 'cluster/volume', 'cluster/job', 'cluster/node')")
	require.NoError(t, err)
	_, err = sqlExec(h, "UPDATE orgs SET kubernetes_ready = 0")
	require.NoError(t, err)
	for range 2 {
		require.NoError(t, h.deps.Alerts.Prepare(t.Context()))
		require.Equal(t, "7", count())
	}
}
