package httpapi

import (
	"testing"
	"time"

	"github.com/klauspost/compress/snappy"
	"github.com/prometheus/prometheus/prompb"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/mihashiradev/kazami/pkg/agentproto"
)

func kubeHost(uid, id string, boxes ...*agentproto.Container) *agentproto.Report {
	return &agentproto.Report{
		HostId: uid + "-" + id, Hostname: id, Agent: &agentproto.AgentInfo{Version: "v1"}, Facts: &agentproto.HostFacts{DockerVersion: "containerd 2.1"}, Containers: boxes,
		Member: &agentproto.Member{Kind: "kubernetes", NodeId: id, ClusterId: uid, ClusterName: "prod"},
	}
}

func podBox(namespace, service, name, pod string) *agentproto.Container {
	return box(name, "running", 1, func(c *agentproto.Container) {
		c.Pod, c.ComposeProject, c.ComposeService, c.Locked = pod, namespace, service, true
	})
}

func kubeCluster(uid string, change ...func(*agentproto.ClusterReport)) *agentproto.ClusterReport {
	r := &agentproto.ClusterReport{
		Kind: "kubernetes", Id: uid, Name: "prod", Version: "v1.36.4",
		Nodes: []*agentproto.ClusterNode{{Id: "n1", Name: "n1", Manager: true, State: "ready", Tasks: 5}, {Id: "n2", Name: "n2", State: "ready", Pressure: []string{"disk", "magic"}}},
		Services: []*agentproto.ClusterService{
			{Id: "shop/api", Stack: "shop", Name: "api", Mode: "replicated", Kind: "Deployment", Image: "shop/api:2", Running: 1, Desired: 2, Nodes: []string{"n1"}, Trouble: &agentproto.ClusterTrouble{Reason: "exit", Detail: "OOMKilled", Count: 1}},
			{Id: "shop/web", Stack: "shop", Name: "web", Mode: "replicated", Kind: "Deployment", Image: "shop/web:2", Running: 1, Desired: 1, Update: "stuck", Trouble: &agentproto.ClusterTrouble{Reason: "image", Detail: "not found"}},
			{Id: "shop/geo", Stack: "shop", Name: "geo", Mode: "replicated", Kind: "Deployment", Image: "redis:8", Desired: 2, Trouble: &agentproto.ClusterTrouble{Reason: "no_place", Count: 2}},
			{Id: "shop/backup", Stack: "shop", Name: "backup", Mode: "cron", Kind: "CronJob", Image: "x", Job: &agentproto.ClusterJob{Schedule: "0 3 * * *", StartedAtMs: 1_767_000_000_000, Failed: true}},
		},
		Volumes: []*agentproto.ClusterVolume{{Stack: "shop", Name: "data", State: "bound", CapacityBytes: 1 << 30, Class: "local-path", Services: []string{"api"}}},
		Denied:  []string{"jobs"},
	}
	for _, fn := range change {
		fn(r)
	}
	return r
}

func TestKubernetes(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	_, key := newAgentKey(b, "agent", shop)
	node := func(uid, id string, boxes ...*agentproto.Container) {
		h.reported(key, kubeHost(uid, id, boxes...))
	}
	api := podBox("shop", "api", "shop_api.1", "api-7d9f8c-x2x5k")

	// While clusters are off the host is a usual one. Its services have the names that they will keep.
	node("uid-1", "n1", api)
	before := serviceNamed(b, "api")
	require.Equal(t, []any{"shop", "ok", 1.0, true, false}, []any{before["stack"], before["state"], before["total"], before["kubernetes"], before["swarm"]})
	b.do("GET", "/orgs/acme/clusters", nil).fails(409, "clusters_off")
	require.False(t, h.told(key, kubeCluster("uid-1")).GetOn())
	b.ok("PATCH", "/instance/modules", m{"clusters": true})

	// Nodes have told about the cluster, and the agent of the cluster has not.
	node("uid-1", "n1", api)
	c := clusterOf(b)
	id := c["id"].(string)
	require.Equal(t, []any{"prod", "kubernetes", "silent", "no_agent", shop}, []any{c["name"], c["kind"], c["state"], c["problem"], c["project"]})
	require.Equal(t, "n1", c["nodes"].([]any)[0].(m)["host"])
	require.Empty(t, b.ok("GET", "/orgs/acme/clusters", nil).at("lost"), "this is about Swarm")

	require.True(t, h.told(key, kubeCluster("uid-1")).GetOn())
	node("uid-1", "n2")
	c = clusterOf(b)
	require.Equal(t, []any{id, "partial", "", "", "v1.36.4"}, []any{c["id"], c["state"], c["problem"], c["speaker"], c["version"]})
	require.Equal(t, []any{"jobs"}, c["denied"])
	require.Equal(t, []any{"disk"}, c["nodes"].([]any)[1].(m)["pressure"])
	require.Equal(t, "n2", c["nodes"].([]any)[1].(m)["host"], "it is found by the name of the node")

	// The service keeps its address, knows how many pods it needs, and the one without pods is seen.
	now, web, geo := serviceNamed(b, "api"), c["services"].([]any)[1].(m), serviceNamed(b, "geo")
	require.Equal(t, []any{before["id"], "partial", 1.0, 2.0}, []any{now["id"], now["state"], now["running"], now["total"]})
	require.Equal(t, []any{"down", 0.0, 2.0, "redis"}, []any{geo["state"], geo["running"], geo["total"], geo["type"]})
	require.Equal(t, []any{true, "image", 0.0}, []any{web["stuck"], web["trouble"].(m)["reason"], web["trouble"].(m)["count"]})
	cron := c["services"].([]any)[3].(m)
	require.Equal(t, []any{"cron", "CronJob", "0 3 * * *", true}, []any{cron["mode"], cron["kind"], cron["job"].(m)["schedule"], cron["job"].(m)["failed"]})
	for _, s := range items(b.ok("GET", "/orgs/acme/services", nil)) {
		require.NotEqual(t, "backup", s["name"], "nothing works between the runs")
	}
	volume := c["volumes"].([]any)[0].(m)
	require.Equal(t, []any{"data", "shop", "bound", now["id"]}, []any{volume["name"], volume["stack"], volume["state"], volume["services"].([]any)[0].(m)["id"]})
	box := items(b.ok("GET", "/orgs/acme/containers", nil))[0]
	require.Equal(t, []any{"api-7d9f8c-x2x5k", "shop", "kubernetes", now["id"]}, []any{box["pod"], box["compose"], box["blocked"], box["serviceId"]})
	b.do("PUT", "/orgs/acme/services/"+now["id"].(string)+"/joined", m{"joined": true})
	require.Equal(t, false, serviceNamed(b, "api")["joined"])

	// Another cluster with the same names in it is another one.
	node("uid-2", "n1", api)
	require.True(t, h.told(key, kubeCluster("uid-2")).GetOn())
	all := items(b.ok("GET", "/orgs/acme/clusters", nil))
	require.Len(t, all, 2)
	require.Equal(t, "prod-2", all[1]["name"])
	require.Equal(t, "n1-2", all[1]["nodes"].([]any)[0].(m)["host"], "both have a node n1")
	require.Equal(t, "n1", all[0]["nodes"].([]any)[0].(m)["host"])
	found := map[any]bool{}
	for _, s := range items(b.ok("GET", "/orgs/acme/services", nil)) {
		if s["name"] == "api" {
			found[s["id"]] = true
		}
	}
	require.Len(t, found, 2)

	// All metrics of a node have the name of the cluster, whatever the sender says.
	h.fromNode(key, "uid-1-n1", sample(h.now(), 5, "__name__", "container_cpu_usage_percent", "container", "shop_api.1", "namespace", "shop", "cluster", "forged"))
	require.Equal(t, map[string]string{"prod": "5"}, values(b, `container_cpu_usage_percent{host="n1"}`, "cluster"))
	b.ok("PATCH", "/orgs/acme/clusters/"+id, m{"name": "main"})
	h.wait(15 * time.Second) // the old series end a millisecond later
	h.fromNode(key, "uid-1-n1", sample(h.now(), 6, "__name__", "container_cpu_usage_percent", "container", "shop_api.1", "namespace", "shop"))
	require.Equal(t, map[string]string{"main": "6"}, values(b, `container_cpu_usage_percent{host="n1"}`, "cluster"))

	h.check()
	require.Equal(t, map[string]string{"main": "1"}, values(b, `host_up{host="n1"}`, "cluster"))

	// An agent in Docker on the same machine sends everything for the second time.
	require.Empty(t, all[0]["twice"])
	twin := kubeHost("uid-1", "n1", api)
	twin.Facts.BootTimeMs = 1_767_000_000_000
	h.reported(key, twin)
	twin.HostId, twin.Member = "docker-n1", nil
	twin.Facts.BootTimeMs += 300
	h.reported(key, twin)
	for _, c := range items(b.ok("GET", "/orgs/acme/clusters", nil)) {
		if c["id"] == id {
			require.Equal(t, []any{"n1"}, c["twice"])
		}
	}

	// A key of another project cannot take a living cluster away.
	_, other := newAgentKey(b, "other", newProject(b, "Other"))
	require.Equal(t, 403, h.cluster(other, "", kubeCluster("uid-1")).code)

	// Turned off, it takes nothing from the host, and its services keep their addresses.
	b.ok("PATCH", "/instance/modules", m{"clusters": false})
	node("uid-1", "n1", api)
	b.ok("GET", "/orgs/acme/services/"+now["id"].(string), nil)
	restarted := kubeHost("uid-1", "n1", api)
	restarted.Member = nil // the agent does not see the cluster yet
	h.reported(key, restarted)
	b.ok("GET", "/orgs/acme/services/"+now["id"].(string), nil)
}

// told sends the report of a cluster and reads the answer.
func (h *hub) told(key string, r *agentproto.ClusterReport) *agentproto.ClusterResponse {
	h.t.Helper()
	res := h.cluster(key, "", r)
	require.Equal(h.t, 200, res.code, res.text)
	out := &agentproto.ClusterResponse{}
	require.NoError(h.t, proto.Unmarshal([]byte(res.text), out))
	return out
}

func TestKubernetesNotes(t *testing.T) {
	h, b := ready(t)
	b.ok("PATCH", "/instance/modules", m{"clusters": true})
	_, key := newAgentKey(b, "agent", newProject(b, "Shop"))
	require.Zero(t, h.told(key, kubeCluster("uid-1")).GetNotesAtMs())
	at := h.now().Add(-time.Minute).UnixMilli()
	withNotes := func(r *agentproto.ClusterReport) {
		r.Notes = []*agentproto.ClusterNote{
			{AtMs: at - 1000, Reason: "FailedScheduling", Message: "0/2 nodes are available", Object: "Pod/geo-1", Pod: "geo-1", Stack: "shop", Service: "geo", Count: 1},
			{AtMs: at, Reason: "BackOff", Message: "Back-off restarting failed container", Object: "Pod/api-1", Pod: "api-1", Stack: "shop", Service: "api", Node: "n1", Count: 7},
		}
	}
	for range 2 { // the agent repeats what the hub has not confirmed
		h.told(key, kubeCluster("uid-1", withNotes))
	}
	require.Equal(t, at, h.told(key, kubeCluster("uid-1")).GetNotesAtMs(), "an agent that has started again does not repeat them")
	var lines []m
	require.Eventually(t, func() bool {
		lines = nil
		for _, l := range b.ok("POST", "/orgs/acme/logs/search", m{"type": []string{"cluster"}, "from": h.now().Add(-time.Hour), "to": h.now().Add(time.Minute), "limit": 10}).at("lines").([]any) {
			lines = append(lines, l.(m))
		}
		return len(lines) == 2
	}, 10*time.Second, 50*time.Millisecond)
	require.Equal(t, []any{"cluster", "prod", "warn", "BackOff: Back-off restarting failed container"}, []any{lines[0]["type"], lines[0]["name"], lines[0]["level"], lines[0]["message"]})
	attrs := lines[0]["attrs"].(m)
	require.Equal(t, []any{"shop", "api", "api-1", "n1", "7"}, []any{attrs["namespace"], attrs["service"], attrs["pod"], attrs["node"], attrs["count"]})
}

// fromNode writes metrics as the agent of a host does.
func (h *hub) fromNode(key, host string, series ...prompb.TimeSeries) {
	h.t.Helper()
	raw, err := (&prompb.WriteRequest{Timeseries: series}).Marshal()
	require.NoError(h.t, err)
	require.Equal(h.t, 204, h.request(agentproto.PathMetrics, key, "application/x-protobuf", snappy.Encode(nil, raw), "Content-Encoding", "snappy", agentproto.HeaderHost, host).code)
}

// A pod that falls gives one alert, and it tells why: the exit code and what the program wrote last.
func TestKubernetesAlerts(t *testing.T) {
	h, b := ready(t)
	b.ok("PATCH", "/instance/modules", m{"clusters": true})
	_, key := newAgentKey(b, "agent", nil)
	broken := func(r *agentproto.ClusterReport) {
		r.Services = []*agentproto.ClusterService{
			{Id: "shop/api", Stack: "shop", Name: "api", Mode: "replicated", Image: "shop/api:2", Desired: 1, Failures: 1, Trouble: &agentproto.ClusterTrouble{Reason: "exit", Detail: "exit 3", Count: 1}},
			{Id: "shop/web", Stack: "shop", Name: "web", Mode: "replicated", Image: "shop/web:2", Running: 1, Desired: 1, Update: "stuck", Trouble: &agentproto.ClusterTrouble{Reason: "image", Detail: "not found"}},
			{Id: "shop/backup", Stack: "shop", Name: "backup", Mode: "cron", Image: "x", Job: &agentproto.ClusterJob{Schedule: "0 3 * * *", Failed: true}},
			{Id: "shop/off", Stack: "shop", Name: "off", Mode: "cron", Image: "x", Job: &agentproto.ClusterJob{Schedule: "0 3 * * *", Failed: true, Suspended: true}},
			{Id: "shop/sick", Stack: "shop", Name: "sick", Mode: "replicated", Image: "x", Desired: 1, Trouble: &agentproto.ClusterTrouble{Reason: "health", Detail: "Readiness probe failed", Count: 1}},
		}
	}
	crashed := podBox("shop", "api", "shop_api.1", "api-1")
	crashed.State, crashed.ExitCode, crashed.LastLine, crashed.FinishedAtMs = "restarting", 3, "panic: no database", h.now().UnixMilli()
	job := podBox("shop", "backup", "shop_backup.1", "backup-1")
	job.State, job.OomKilled, job.ExitCode, job.FinishedAtMs = "exited", true, 137, h.now().UnixMilli()
	sick := podBox("shop", "sick", "shop_sick.1", "sick-1")
	sick.Health = "unhealthy"
	for range 26 { // six and a half minutes
		h.wait(15 * time.Second)
		h.reported(key, kubeHost("uid-1", "n1", crashed, job, sick))
		at := h.now()
		h.fromNode(key, "uid-1-n1",
			sample(at, 0, "__name__", "container_health_ok", "container", "shop_sick.1", "namespace", "shop", "service", "sick"),
			sample(at, 95, "__name__", "cluster_volume_used_bytes", "namespace", "shop", "volume", "data"), sample(at, 100, "__name__", "cluster_volume_capacity_bytes", "namespace", "shop", "volume", "data"),
			sample(at, 95, "__name__", "cluster_volume_used_bytes", "namespace", "shop", "volume", "folder", "disk", "node"), sample(at, 100, "__name__", "cluster_volume_capacity_bytes", "namespace", "shop", "volume", "folder", "disk", "node"))
		h.told(key, kubeCluster("uid-1", broken))
		h.evaluate()
	}
	got := map[string]m{}
	for _, a := range items(b.ok("GET", "/orgs/acme/alerts", nil)) {
		if a["state"] != "firing" {
			continue
		}
		ls := a["labels"].(m)
		who, _ := ls["service"].(string)
		if who == "" {
			who, _ = ls["volume"].(string)
		}
		require.Nil(t, got[who], "%s has two alerts", who)
		got[who], _ = a["cause"].(m)
		if got[who] == nil {
			got[who] = m{}
		}
	}
	require.Equal(t, map[string]m{
		"api":    {"reason": "exit", "code": 3.0, "detail": "", "line": "panic: no database"},
		"web":    {"reason": "image", "code": 0.0, "detail": "not found", "line": ""},
		"backup": {"reason": "oom", "code": 0.0, "detail": "", "line": ""},
		"sick":   {"reason": "health", "code": 0.0, "detail": "Readiness probe failed", "line": ""},
		"data":   {},
	}, got)
	require.Equal(t, "1", h.value("SELECT count(*) FROM alert_events WHERE note = 'panic: no database'"))
}
