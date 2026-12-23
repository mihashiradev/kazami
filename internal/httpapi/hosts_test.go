package httpapi

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/snappy"
	"github.com/prometheus/prometheus/prompb"
	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/service/live"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// metrics sends points of a host as its agent does.
func (h *hub) metrics(key, host string, series ...prompb.TimeSeries) {
	h.t.Helper()
	raw, err := (&prompb.WriteRequest{Timeseries: series}).Marshal()
	require.NoError(h.t, err)
	res := h.request(agentproto.PathMetrics, key, "application/x-protobuf", snappy.Encode(nil, raw), "Content-Encoding", "snappy", agentproto.HeaderHost, host)
	require.Equal(h.t, 204, res.code, res.text)
}

func (h *hub) check() {
	h.t.Helper()
	require.NoError(h.t, h.deps.Hosts.Check(context.Background(), true))
}

func containerList(b *client, query string) map[string]m {
	b.h.t.Helper()
	out := map[string]m{}
	for _, one := range b.ok("GET", "/orgs/acme/containers"+query, nil).at("items").([]any) {
		out[one.(m)["name"].(string)] = one.(m)
	}
	return out
}

// kinds lists the events of a container, the oldest first.
func kinds(b *client, host, name string) (out []string) {
	b.h.t.Helper()
	list := b.ok("GET", "/orgs/acme/hosts/"+host+"/containers/"+name+"/events", nil).at("items").([]any)
	for i := len(list) - 1; i >= 0; i-- {
		out = append(out, list[i].(m)["kind"].(string))
	}
	return out
}

func box(name, state string, started int64, change ...func(*agentproto.Container)) *agentproto.Container {
	c := &agentproto.Container{Name: name, State: state, Id: "id-" + name, Image: "app/" + name + ":1", StartedAtMs: started}
	for _, fn := range change {
		fn(c)
	}
	return c
}

func TestHostStatus(t *testing.T) {
	h, b := ready(t)
	_, key := newAgentKey(b, "agent", nil)
	say := func() {
		h.reported(key, &agentproto.Report{HostId: "h1", Hostname: "web", Facts: &agentproto.HostFacts{Os: "Debian", DockerVersion: "29"}, Containers: []*agentproto.Container{box("api", "running", 1)}})
	}
	say()
	h.check()
	require.Equal(t, map[string]string{"web": "1"}, values(b, `host_up{os="Debian"}`, "host"))
	since := hostList(b)["web"]["statusSince"]

	h.wait(80 * time.Second)
	h.check()
	require.Equal(t, true, hostList(b)["web"]["online"])
	h.wait(11 * time.Second)
	h.check()
	one := hostList(b)["web"]
	require.Equal(t, false, one["online"])
	require.Equal(t, one["lastSeenAt"], one["statusSince"])
	require.Equal(t, map[string]string{"web": "0"}, values(b, "host_up", "host"))
	require.Equal(t, "silent", containerList(b, "")["api"]["state"])

	h.wait(time.Minute)
	say()
	h.check()
	one = hostList(b)["web"]
	require.Equal(t, true, one["online"])
	require.NotEqual(t, since, one["statusSince"])
	require.Equal(t, "ok", containerList(b, "")["api"]["state"])
	require.Equal(t, map[string]string{"web": "1"}, values(b, "host_up", "host"))
}

func TestContainerLife(t *testing.T) {
	h, b := ready(t)
	_, key := newAgentKey(b, "agent", nil)
	say := func(list ...*agentproto.Container) {
		h.t.Helper()
		h.wait(30 * time.Second)
		h.reported(key, &agentproto.Report{HostId: "h1", Hostname: "web", Facts: &agentproto.HostFacts{DockerVersion: "29"}, Containers: list})
	}
	state := func(name string) any { h.t.Helper(); return containerList(b, "?host=web")[name]["state"] }
	health := func(v string) func(*agentproto.Container) { return func(c *agentproto.Container) { c.Health = v } }

	h.reported(key, &agentproto.Report{HostId: "h1", Hostname: "web", Agent: &agentproto.AgentInfo{Problems: []*agentproto.Problem{{Code: agentproto.ProblemDocker, Detail: "not connected yet"}}}})
	say(box("old", "running", 1))
	require.Empty(t, kinds(b, "web", "old"), "what was there before the agent is no news")

	full := box("api", "running", 100, health("starting"), func(c *agentproto.Container) {
		c.ComposeProject, c.ComposeService, c.RestartPolicy, c.Networks = "shop", "api", "always", []string{"shop_default"}
		c.Ports = []*agentproto.Port{{Container: 80, Host: 8080, HostIp: "0.0.0.0", Protocol: "tcp"}}
	})
	say(box("old", "running", 1), full)
	c := b.ok("GET", "/orgs/acme/hosts/web/containers/api", nil).json()
	require.Equal(t, "ok", c["state"])
	require.Equal(t, "shop", c["compose"])
	require.Equal(t, []any{m{"container": 80.0, "host": 8080.0, "hostIp": "0.0.0.0", "protocol": "tcp"}}, c["ports"])

	say(box("old", "running", 1), box("api", "running", 100, health("unhealthy")))
	require.Equal(t, "unhealthy", state("api"))
	require.Equal(t, 1.0, hostList(b)["web"]["containers"].(m)["failing"])
	say(box("old", "running", 1), box("api", "running", 100, health("healthy")))
	require.Equal(t, "ok", state("api"))

	// It fails, somebody starts it again and stops it.
	say(box("old", "running", 1), box("api", "exited", 100, func(c *agentproto.Container) { c.ExitCode, c.FinishedAtMs, c.LastLine = 1, 200, "no database" }))
	require.Equal(t, "exited", state("api"))
	require.Equal(t, "no database", containerList(b, "")["api"]["lastLine"])
	say(box("old", "running", 1), box("api", "running", 300, func(c *agentproto.Container) { c.FinishedAtMs = 200 }))
	say(box("old", "running", 1), box("api", "exited", 300, func(c *agentproto.Container) { c.ExitCode, c.FinishedAtMs, c.Stopped = 137, 400, true }))
	require.Equal(t, "stopped", state("api"))
	// The agent was restarted and does not remember who stopped it.
	say(box("old", "running", 1), box("api", "exited", 300, func(c *agentproto.Container) { c.ExitCode, c.FinishedAtMs = 137, 400 }))
	require.Equal(t, "stopped", state("api"))
	require.Equal(t, []string{"create", "health", "health", "die", "start", "stop"}, kinds(b, "web", "api"))

	// A restart loop.
	loop := func(n uint32) *agentproto.Container {
		return box("old", "running", int64(1000+n), func(c *agentproto.Container) { c.RestartCount, c.FinishedAtMs, c.OomKilled = n, int64(999+n), true })
	}
	say(loop(1))
	require.Equal(t, "ok", state("old"))
	say(loop(3))
	require.Equal(t, "restarting", state("old"))
	require.Equal(t, 3.0, containerList(b, "")["old"]["restarts"])
	require.Equal(t, []string{"oom", "restart", "oom", "restart"}, kinds(b, "web", "old"))
	h.wait(11 * time.Minute)
	say(loop(3))
	require.Equal(t, "ok", state("old"))
	require.Equal(t, 3.0, containerList(b, "")["old"]["restarts"], "in the last hour")

	// Without Docker nothing is known, and nothing is removed.
	h.reported(key, &agentproto.Report{HostId: "h1", Hostname: "web", Agent: &agentproto.AgentInfo{Problems: []*agentproto.Problem{{Code: agentproto.ProblemDocker, Detail: "no socket"}}}})
	require.Equal(t, "silent", state("old"))
	require.Equal(t, m{"running": 1.0, "total": 1.0, "failing": 0.0}, hostList(b)["web"]["containers"])
}

func TestRemovedContainers(t *testing.T) {
	h, b := ready(t)
	_, key := newAgentKey(b, "agent", nil)
	say := func(list ...*agentproto.Container) {
		h.t.Helper()
		h.reported(key, &agentproto.Report{HostId: "h1", Hostname: "web", Facts: &agentproto.HostFacts{DockerVersion: "29"}, Containers: list})
	}
	bad := box("bad", "exited", 1, func(c *agentproto.Container) { c.ExitCode, c.FinishedAtMs = 2, 5 })
	say(box("good", "running", 1), bad, box("job", "exited", 1))
	require.Len(t, containerList(b, ""), 3)
	say()
	list := containerList(b, "")
	require.Len(t, list, 1)
	require.Equal(t, "exited", list["bad"]["state"])
	require.NotNil(t, list["bad"]["removedAt"])
	require.NotNil(t, b.ok("GET", "/orgs/acme/hosts/web/containers/good", nil).at("removedAt"), "the page still opens")
	require.Equal(t, []string{"remove"}, kinds(b, "web", "good"))
	b.do("GET", "/orgs/acme/hosts/web/containers/none", nil).fails(404, "container_not_found")

	h.wait(24*time.Hour + time.Minute)
	b.login(ownerEmail, ownerPassword)
	require.Empty(t, containerList(b, ""))
	say(box("good", "running", 9)) // it is back under the same name
	require.Equal(t, []string{"remove", "create"}, kinds(b, "web", "good"))
	require.Nil(t, containerList(b, "")["good"]["removedAt"])
}

func TestMovedAndRenamedHosts(t *testing.T) {
	h, b := ready(t)
	shop, blog := newProject(b, "Shop"), newProject(b, "Blog")
	_, key := newAgentKey(b, "agent", shop)
	say := func(key, name string) *agentproto.ReportResponse {
		return h.reported(key, &agentproto.Report{HostId: "h1", Hostname: name})
	}
	say(key, "web")
	require.Equal(t, 204, h.hostWrite(key, "h1").code)

	require.Equal(t, blog, b.ok("PATCH", "/orgs/acme/hosts/web", m{"project": blog}).at("project"))
	require.Equal(t, 204, h.hostWrite(key, "h1").code)
	require.Empty(t, say(key, "web").GetWarnings())
	require.Equal(t, blog, hostList(b)["web"]["project"], "the choice of a person is stronger than the key")
	require.Equal(t, map[string]string{"blog": "7"}, values(b, "host_load1", "project"), "it is counted once")
	require.Equal(t, map[string]string{"shop": "7", "blog": "7"}, values(b, "max_over_time(host_load1[5m])", "project"), "the old data stays")
	b.ok("PATCH", "/orgs/acme/hosts/web", m{"project": nil})
	say(key, "web")
	require.Nil(t, hostList(b)["web"]["project"])
	b.do("PATCH", "/orgs/acme/hosts/web", m{"project": "nope"}).fails(422, "validation_failed")

	// An agent that got another key was set up anew.
	_, other := newAgentKey(b, "other", shop)
	say(other, "web")
	require.Equal(t, shop, hostList(b)["web"]["project"])

	// Old links work after a new name, until another host takes the old one.
	say(other, "db")
	require.Equal(t, "db", b.ok("GET", "/orgs/acme/hosts/web", nil).at("name"))
	h.reported(other, &agentproto.Report{HostId: "h2", Hostname: "web"})
	require.Equal(t, "web", b.ok("GET", "/orgs/acme/hosts/web", nil).at("name"))

	// Moving needs the right in both projects.
	ed := invite(h, b, "ed@example.com", newRole(b, "Nobody", nil))
	b.ok("POST", "/orgs/acme/projects/"+shop+"/members", m{"email": "ed@example.com", "role": "editor"})
	ed.do("PATCH", "/orgs/acme/hosts/db", m{"project": blog}).fails(403, "forbidden")
	ed.do("PATCH", "/orgs/acme/hosts/db", m{"project": nil}).fails(403, "forbidden")
	b.ok("PATCH", "/orgs/acme/hosts/db", m{"project": blog})
	ed.do("GET", "/orgs/acme/hosts/db", nil).fails(404, "not_found")
	ed.do("PATCH", "/orgs/acme/hosts/db", m{"project": shop}).fails(404, "not_found")
	ed.do("GET", "/orgs/acme/containers?host=db", nil).fails(404, "not_found")
	require.Contains(t, hostList(ed), "web")
}

func TestPresentValues(t *testing.T) {
	h, b := ready(t)
	_, key := newAgentKey(b, "agent", nil)
	h.reported(key, &agentproto.Report{HostId: "h1", Hostname: "web", Facts: &agentproto.HostFacts{DockerVersion: "29"}, Containers: []*agentproto.Container{box("api", "running", 1)}})
	p := func(name string, v float64, ago time.Duration, pairs ...string) prompb.TimeSeries {
		return sample(h.now().Add(-ago), v, append([]string{"__name__", name}, pairs...)...)
	}
	h.metrics(key, "h1", p("host_network_receive_bytes_total", 0, 50*time.Second, "device", "eth0"), p("host_network_transmit_bytes_total", 0, 50*time.Second, "device", "eth0"))
	h.metrics(key, "h1",
		p("host_cpu_usage_percent", 12, 5*time.Second), p("host_memory_usage_percent", 34, 5*time.Second), p("host_load1", 0.5, 5*time.Second),
		p("host_disk_usage_percent", 90, 5*time.Second, "mount", "/data"), p("host_disk_usage_percent", 40, 5*time.Second, "mount", "/"),
		p("host_temperature_celsius", 55, 5*time.Second, "sensor", "package"), p("host_temperature_celsius", 99, 5*time.Second, "sensor", "nvme"),
		p("host_network_receive_bytes_total", 9000, 5*time.Second, "device", "eth0"), p("host_network_transmit_bytes_total", 900, 5*time.Second, "device", "eth0"),
		p("container_cpu_usage_percent", 7, 5*time.Second, "container", "api"), p("container_memory_rss_bytes", 100, 5*time.Second, "container", "api"), p("container_memory_limit_bytes", 1000, 5*time.Second, "container", "api"),
	)
	got := hostList(b)["web"]["metrics"].(m)
	require.InDelta(t, 9900.0/120, got["network"], 20)
	delete(got, "network")
	require.Equal(t, m{"cpu": 12.0, "memory": 34.0, "disk": 40.0, "load": 0.5, "celsius": 55.0}, got)
	require.Equal(t, 12.0, b.ok("GET", "/orgs/acme/hosts/web", nil).at("metrics", "cpu"))
	require.Equal(t, m{"cpu": 7.0, "memory": 100.0, "memoryLimit": 1000.0}, containerList(b, "")["api"]["metrics"])
	require.Equal(t, 7.0, b.ok("GET", "/orgs/acme/hosts/web/containers/api", nil).at("metrics", "cpu"))

	h.reported(key, &agentproto.Report{HostId: "h1", Hostname: "web", Facts: &agentproto.HostFacts{DockerVersion: "29"}, Containers: []*agentproto.Container{box("api", "exited", 1)}})
	require.Equal(t, m{"cpu": nil, "memory": nil, "memoryLimit": nil}, containerList(b, "")["api"]["metrics"], "stopped")

	h.wait(3 * time.Minute)
	require.Nil(t, hostList(b)["web"]["metrics"].(m)["cpu"], "an old value is not the present one")
	require.NotEmpty(t, b.ok("GET", "/orgs/acme/presets", nil).at("items"))
}

func TestStorageOfHost(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	_, key := newAgentKey(b, "agent", shop)
	h.reported(key, &agentproto.Report{HostId: "h1", Hostname: "nas"})
	h.reported(key, &agentproto.Report{HostId: "h2", Hostname: "vm"})
	require.Empty(t, b.ok("GET", "/orgs/acme/hosts/vm/storage", nil).at("items"))
	p := func(name string, v float64, pairs ...string) prompb.TimeSeries {
		return sample(h.now().Add(-5*time.Second), v, append([]string{"__name__", name}, pairs...)...)
	}
	h.metrics(key, "h1",
		p("host_disk_info", 1, "device", "sda", "model", "WDC", "serial", "W1", "kind", "hdd"), p("host_storage_health", 1, "device", "sda", "kind", "disk"),
		p("host_disk_errors", 8, "device", "sda", "kind", "pending"), p("host_disk_temperature_celsius", 41, "device", "sda"), p("host_disk_power_on_seconds", 3600, "device", "sda"),
		p("host_disk_info", 1, "device", "nvme0n1", "model", "KC3000", "serial", "K1", "kind", "nvme"), p("host_storage_health", 0, "device", "nvme0n1", "kind", "disk"), p("host_disk_wear_percent", 103, "device", "nvme0n1"),
		p("host_disk_info", 1, "device", "sdb", "model", "USB", "kind", "ssd"),
		p("host_storage_health", 0.5, "device", "md0", "kind", "raid"), p("host_raid_missing_disks", 1, "device", "md0", "level", "raid1"), p("host_raid_sync_percent", 12.5, "device", "md0"),
		p("host_storage_health", 1, "device", "tank", "kind", "zfs"),
	)
	items := b.ok("GET", "/orgs/acme/hosts/nas/storage", nil).at("items").([]any)
	var seen []string
	got := map[string]m{}
	for _, i := range items {
		one := i.(m)
		seen = append(seen, one["device"].(string)+" "+one["health"].(string))
		got[one["device"].(string)] = one
	}
	require.Equal(t, []string{"nvme0n1 failed", "md0 degraded", "tank ok", "sda ok", "sdb unknown"}, seen, "those that need attention go first")
	require.Equal(t, m{
		"device": "sda", "kind": "disk", "health": "ok", "model": "WDC", "serial": "W1", "media": "hdd", "celsius": 41.0, "wearPercent": nil,
		"powerOnSeconds": 3600.0, "errors": m{"pending": 8.0}, "missingDisks": nil, "syncPercent": nil,
	}, got["sda"])
	require.Equal(t, 103.0, got["nvme0n1"]["wearPercent"])
	require.Equal(t, []any{"raid", 1.0, 12.5}, []any{got["md0"]["kind"], got["md0"]["missingDisks"], got["md0"]["syncPercent"]})
	ed := invite(h, b, "ed@example.com", newRole(b, "Nobody", nil))
	ed.do("GET", "/orgs/acme/hosts/nas/storage", nil).fails(404, "not_found")
}

func TestEventStream(t *testing.T) {
	h, b := ready(t)
	shop, blog := newProject(b, "Shop"), newProject(b, "Blog")
	ed := invite(h, b, "ed@example.com", newRole(b, "Nobody", nil))
	b.ok("POST", "/orgs/acme/projects/"+shop+"/members", m{"email": "ed@example.com", "role": "viewer"})

	srv := httptest.NewServer(h.h)
	defer srv.Close()
	req, err := http.NewRequestWithContext(t.Context(), "GET", srv.URL+"/api/v1/orgs/acme/events", nil)
	require.NoError(t, err)
	for _, k := range ed.cookies {
		req.AddCookie(k)
	}
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	require.Equal(t, "text/event-stream", res.Header.Get("Content-Type"))
	in := bufio.NewScanner(res.Body)
	next := func() string {
		for in.Scan() {
			if text, ok := strings.CutPrefix(in.Text(), "data: "); ok {
				return text
			}
		}
		return "closed"
	}
	require.JSONEq(t, `{"topic":"","project":""}`, next())

	_, foreign := newAgentKey(b, "blog", blog)
	_, own := newAgentKey(b, "shop", shop)
	h.reported(foreign, &agentproto.Report{HostId: "h1", Hostname: "a"})
	h.reported(own, &agentproto.Report{HostId: "h2", Hostname: "b"})
	require.JSONEq(t, `{"topic":"hosts","project":"shop"}`, next(), "other projects are not visible")
	require.JSONEq(t, `{"topic":"containers","project":"shop"}`, next())
	h.deps.Live.Publish("nobody", live.Event{Topic: live.Hosts})
	h.deps.Live.Close()
	require.Equal(t, "closed", next())
}
