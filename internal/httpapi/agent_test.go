package httpapi

import (
	"testing"
	"time"

	"github.com/klauspost/compress/snappy"
	"github.com/klauspost/compress/zstd"
	"github.com/prometheus/prometheus/prompb"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/mihashiradev/kazami/pkg/agentproto"
)

func newAgentKey(b *client, name string, project any) (id, secret string) {
	b.h.t.Helper()
	res := b.ok("POST", "/orgs/acme/ingest-keys", m{"kind": "agent", "name": name, "project": project})
	return res.at("id").(string), res.at("token").(string)
}

func (h *hub) report(key string, r *agentproto.Report) result {
	h.t.Helper()
	raw, err := proto.Marshal(r)
	require.NoError(h.t, err)
	z, err := zstd.NewWriter(nil)
	require.NoError(h.t, err)
	return h.request(agentproto.PathReport, key, "application/x-protobuf", z.EncodeAll(raw, nil), "Content-Encoding", "zstd")
}

// reported sends a report that must be accepted.
func (h *hub) reported(key string, r *agentproto.Report) *agentproto.ReportResponse {
	h.t.Helper()
	res := h.report(key, r)
	require.Equal(h.t, 200, res.code, res.text)
	require.NotEmpty(h.t, res.header.Get(agentproto.HeaderBoot))
	out := &agentproto.ReportResponse{}
	require.NoError(h.t, proto.Unmarshal([]byte(res.text), out))
	return out
}

func (h *hub) hostWrite(key, host string) result {
	h.t.Helper()
	raw, err := (&prompb.WriteRequest{Timeseries: []prompb.TimeSeries{sample(h.now(), 7, "__name__", "host_load1", "host", "fake")}}).Marshal()
	require.NoError(h.t, err)
	return h.request(agentproto.PathMetrics, key, "application/x-protobuf", snappy.Encode(nil, raw), "Content-Encoding", "snappy", agentproto.HeaderHost, host)
}

func hostList(b *client) map[string]m {
	b.h.t.Helper()
	out := map[string]m{}
	for _, one := range b.ok("GET", "/orgs/acme/hosts", nil).at("items").([]any) {
		out[one.(m)["name"].(string)] = one.(m)
	}
	return out
}

func TestAgentLife(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	id, key := newAgentKey(b, "agent: web-01", shop)
	seen := "/orgs/acme/ingest-keys/" + id + "/first-seen"
	require.Nil(t, b.ok("GET", seen, nil).at("usedAt"))

	// Metrics of a host that has not introduced itself cannot be placed.
	require.Equal(t, 409, h.hostWrite(key, "h1").code)

	res := h.reported(key, &agentproto.Report{
		HostId: "h1", Hostname: "Web_01.", Tags: []string{"nginx", " eu ", "nginx"}, ProjectHint: "other",
		Facts:      &agentproto.HostFacts{Os: "Debian", Kernel: "6.12", Arch: "amd64", CpuCores: 4, MemoryBytes: 8 << 30, Ips: []string{"10.0.0.5"}, DockerVersion: "29.1", BootTimeMs: 1_700_000_000_000},
		Containers: []*agentproto.Container{{Name: "api", State: "running"}, {Name: "job", State: "exited"}},
		Agent:      &agentproto.AgentInfo{Version: "1.0.0", Problems: []*agentproto.Problem{{Code: agentproto.ProblemJournal, Detail: "no journal"}}},
	})
	require.Equal(t, "web-01", res.GetHost())
	require.Equal(t, uint32(15), res.GetConfig().GetMetricsIntervalS())
	require.Equal(t, uint32(30), res.GetConfig().GetReportIntervalS())
	require.False(t, res.GetConfig().GetLogs().GetContainers(), "the hub cannot store logs yet")
	require.Len(t, res.GetWarnings(), 1) // KAZAMI_PROJECT is ignored

	first := b.ok("GET", seen, nil)
	require.Equal(t, "web-01", first.at("host"))
	require.Nil(t, first.at("metricsAt"))
	require.Equal(t, 204, h.hostWrite(key, "h1").code)
	require.NotNil(t, b.ok("GET", seen, nil).at("metricsAt"))
	require.Equal(t, map[string]string{"web-01": "7"}, values(b, `host_load1{project="shop",exported_host="fake"}`, "host"))

	one := hostList(b)["web-01"]
	require.Equal(t, true, one["online"])
	require.Equal(t, shop, one["project"])
	require.Equal(t, []any{"nginx", "eu"}, one["tags"])
	require.Equal(t, m{"running": 1.0, "total": 2.0, "failing": 0.0}, one["containers"])
	require.Equal(t, []any{m{"code": "journal", "detail": "no journal"}}, one["problems"])
	h.wait(89 * time.Second)
	h.check()
	require.Equal(t, true, hostList(b)["web-01"]["online"])
	h.wait(2 * time.Second)
	h.check()
	require.Equal(t, false, hostList(b)["web-01"]["online"])

	// A project with hosts cannot be deleted. A removed host does not count.
	b.do("DELETE", "/orgs/acme/projects/"+shop, m{"name": "Shop"}).fails(409, "project_has_hosts")
	b.ok("DELETE", "/orgs/acme/hosts/web-01", nil)
	require.Empty(t, hostList(b))
	require.Equal(t, 410, h.hostWrite(key, "h1").code)
	require.Equal(t, 410, h.report(key, &agentproto.Report{HostId: "h1", Hostname: "web-01"}).code)
	b.do("DELETE", "/orgs/acme/hosts/web-01", nil).fails(404, "not_found")

	// A new key brings the host back.
	h.wait(time.Second)
	_, fresh := newAgentKey(b, "again", shop)
	h.reported(fresh, &agentproto.Report{HostId: "h1", Hostname: "web-01"})
	require.Equal(t, 204, h.hostWrite(fresh, "h1").code)
	require.Contains(t, hostList(b), "web-01")
}

func TestHostNamesAndProjects(t *testing.T) {
	h, b := ready(t)
	newProject(b, "Shop")
	newProject(b, "Blog")
	_, key := newAgentKey(b, "fleet", nil)
	say := func(id, name, project string) *agentproto.ReportResponse {
		return h.reported(key, &agentproto.Report{HostId: id, Hostname: name, ProjectHint: project})
	}
	require.Equal(t, "web", say("h1", "web", "shop").GetHost())
	twin := say("h2", "web", "nope")
	require.Equal(t, "web-2", twin.GetHost())
	require.Len(t, twin.GetWarnings(), 2)
	require.Equal(t, "web-2", say("h2", "web", "").GetHost(), "the name is stable")
	all := hostList(b)
	require.Equal(t, "shop", all["web"]["project"])
	require.Nil(t, all["web-2"]["project"])
	require.Equal(t, "web", all["web-2"]["hostname"])

	// The data goes where the host belongs, at once after the move.
	require.Equal(t, 204, h.hostWrite(key, "h1").code)
	say("h1", "web", "blog")
	h.wait(time.Second)
	require.Equal(t, 204, h.hostWrite(key, "h1").code)
	require.Equal(t, map[string]string{"shop": "7", "blog": "7"}, values(b, "host_load1", "project"))

	require.Equal(t, "db", say("h2", "db", "").GetHost())
	require.Equal(t, 400, h.report(key, &agentproto.Report{HostId: "h3", Hostname: "___"}).code)
	require.Equal(t, 400, h.report(key, &agentproto.Report{Hostname: "x"}).code)
	require.Equal(t, 400, h.request(agentproto.PathReport, key, "application/x-protobuf", []byte("\xff\xff")).code)
}

func TestAgentKeys(t *testing.T) {
	h, b := ready(t)
	shop, blog := newProject(b, "Shop"), newProject(b, "Blog")
	_, plain := newKey(b, "prometheus", shop)
	id, agent := newAgentKey(b, "agent", shop)

	// A key of another program cannot make up hosts or write in the name of one.
	h.reported(agent, &agentproto.Report{HostId: "h1", Hostname: "web"})
	require.Equal(t, 403, h.report(plain, &agentproto.Report{HostId: "h2", Hostname: "web"}).code)
	require.Equal(t, 403, h.hostWrite(plain, "h1").code)
	require.Equal(t, 401, h.report("kz_ing_wrong", &agentproto.Report{HostId: "h1", Hostname: "web"}).code)

	// An editor of a project manages its hosts and their keys, but not the keys of other programs.
	ed := invite(h, b, "ed@example.com", newRole(b, "Nobody", nil))
	b.ok("POST", "/orgs/acme/projects/"+shop+"/members", m{"email": "ed@example.com", "role": "editor"})
	require.Contains(t, hostList(ed), "web")
	ed.ok("POST", "/orgs/acme/ingest-keys", m{"kind": "agent", "name": "mine", "project": shop})
	ed.do("POST", "/orgs/acme/ingest-keys", m{"kind": "agent", "name": "x", "project": blog}).fails(403, "forbidden")
	ed.do("POST", "/orgs/acme/ingest-keys", m{"name": "x", "project": shop}).fails(403, "forbidden")
	b.do("POST", "/orgs/acme/ingest-keys", m{"kind": "robot", "name": "x"}).fails(422, "validation_failed")

	// A viewer looks at hosts and cannot remove them.
	v := invite(h, b, "v@example.com", "viewer")
	require.Contains(t, hostList(v), "web")
	v.do("DELETE", "/orgs/acme/hosts/web", nil).fails(403, "forbidden")

	b.ok("POST", "/orgs/acme/ingest-keys/"+id+"/revoke", nil)
	require.Equal(t, 401, h.report(agent, &agentproto.Report{HostId: "h1", Hostname: "web"}).code)
}

func TestHostsOfOtherOrgs(t *testing.T) {
	h, b := ready(t)
	_, key := newAgentKey(b, "agent", nil)
	h.reported(key, &agentproto.Report{HostId: "h1", Hostname: "web"})
	b.ok("POST", "/orgs", m{"name": "Other", "slug": "other"})
	b.signedIn()
	require.Empty(t, b.ok("GET", "/orgs/other/hosts", nil).at("items"))
	b.do("DELETE", "/orgs/other/hosts/web", nil).fails(404, "not_found")

	// The same machine may report to both.
	other := b.ok("POST", "/orgs/other/ingest-keys", m{"kind": "agent", "name": "agent"}).at("token").(string)
	require.Equal(t, 409, h.hostWrite(other, "h1").code)
	h.reported(other, &agentproto.Report{HostId: "h1", Hostname: "web"})
	require.Len(t, b.ok("GET", "/orgs/other/hosts", nil).at("items"), 1)
	require.Contains(t, hostList(b), "web")
}
