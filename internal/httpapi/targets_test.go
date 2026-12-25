package httpapi

import (
	"testing"
	"time"

	"github.com/klauspost/compress/snappy"
	"github.com/prometheus/prometheus/prompb"
	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// targetWrite sends what an agent has read from a target.
func (h *hub) targetWrite(key, host, source string, v float64) result {
	h.t.Helper()
	at := h.now()
	raw, err := (&prompb.WriteRequest{Timeseries: []prompb.TimeSeries{
		sample(at, v, "__name__", "pg_locks", "job", "Postgres", "container", "db", "host", "fake"), sample(at, 1, "__name__", "up", "job", "Postgres", "container", "db"),
	}}).Marshal()
	require.NoError(h.t, err)
	return h.request(agentproto.PathMetrics, key, "application/x-protobuf", snappy.Encode(nil, raw), "Content-Encoding", "snappy", agentproto.HeaderHost, host, agentproto.HeaderSource, source)
}

func reportOf(host string, boxes ...*agentproto.Container) *agentproto.Report {
	return &agentproto.Report{HostId: host, Hostname: host, Facts: &agentproto.HostFacts{DockerVersion: "29.1"}, Agent: &agentproto.AgentInfo{Version: "1.1.0", Scrape: agentproto.ScrapeOn}, Containers: boxes}
}

func TestAgentReadsTarget(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	other := newProject(b, "Other")
	_, key := newAgentKey(b, "db", shop)
	db := &agentproto.Container{Name: "shop-db-1", State: "running", ComposeProject: "shop", ComposeService: "db"}
	require.Empty(t, h.reported(key, reportOf("db-01", db)).GetConfig().GetScrapes())
	require.Equal(t, "on", hostList(b)["db-01"]["scrape"])

	add := func(scrape m) result {
		scrape["intervalS"] = 15
		return b.do("POST", "/orgs/acme/sources", m{"kind": "scrape", "name": "Postgres", "project": other, "scrape": scrape})
	}
	add(m{"url": "http://x:9187/metrics", "host": "nope"}).fails(422, "validation_failed")
	add(m{"url": "http://x:9187/metrics", "host": "db-01", "container": "nope"}).fails(422, "validation_failed")
	add(m{"url": "http://x:9187/metrics", "container": "shop-db-1"}).fails(422, "validation_failed")
	res := add(m{"url": "http://x:9187/metrics?a=b", "host": "db-01", "container": "shop-db-1", "auth": "basic", "username": "u", "secret": "s3cret"})
	require.Equal(t, 200, res.code/100*100, res.text)
	id := res.at("id").(string)
	one := func() m { return b.ok("GET", "/orgs/acme/sources/"+id, nil).at("scrape").(m) }
	require.Equal(t, "db-01", one()["host"])
	require.Equal(t, "shop/db", one()["container"], "all containers of a service are one program")
	require.Equal(t, "http://db:9187/metrics?a=b", one()["url"])
	require.NotContains(t, res.text, "s3cret")
	b.do("POST", "/orgs/acme/sources/"+id+"/scrape", nil).fails(422, "validation_failed")
	b.do("POST", "/orgs/acme/sources/check", m{"project": shop, "scrape": m{"url": "http://127.0.0.1/", "intervalS": 15, "host": "db-01"}}).fails(422, "validation_failed")

	// The agent gets it with the next report, and only the agent of this host.
	list := h.reported(key, reportOf("db-01", db)).GetConfig().GetScrapes()
	require.Len(t, list, 1)
	require.Equal(t, id, list[0].GetId())
	require.Equal(t, "Postgres", list[0].GetName())
	require.Equal(t, "shop/db", list[0].GetContainer())
	require.Equal(t, "s3cret", list[0].GetSecret())
	require.EqualValues(t, 15, list[0].GetIntervalS())
	_, second := newAgentKey(b, "web", shop)
	require.Empty(t, h.reported(second, reportOf("web-01")).GetConfig().GetScrapes())
	old := reportOf("db-01", db)
	old.Agent.Scrape = agentproto.ScrapeOff
	require.Empty(t, h.reported(key, old).GetConfig().GetScrapes(), "the owner of the machine forbids it")
	add(m{"url": "http://127.0.0.1:1/", "host": "db-01"}).fails(422, "validation_failed")

	// Its metrics belong to the project of the source, with the name of the host.
	require.Equal(t, 204, h.targetWrite(key, "db-01", id, 5).code)
	require.Equal(t, map[string]string{"db-01": "5"}, values(b, `pg_locks{project="other",job="Postgres",exported_host="fake"}`, "host"))
	require.Equal(t, map[string]string{"db-01": "1"}, values(b, `up{container="db"}`, "host"))
	require.Nil(t, hostList(b)["db-01"]["lastMetricsAt"], "the agent itself has not sent metrics")
	h.wait(time.Second)
	require.Equal(t, 204, h.targetWrite(second, "web-01", id, 6).code, "another host cannot write for it, and nothing is repeated")
	require.Equal(t, map[string]string{"db-01": "5"}, values(b, `pg_locks`, "host"))

	// How it goes comes in the reports.
	report := func(code, detail string) m {
		h.wait(time.Second)
		r := reportOf("db-01", db)
		r.Scrapes = []*agentproto.ScrapeStatus{{Id: id, AtMs: h.now().UnixMilli(), DurationMs: 12, Samples: 34, Code: code, Detail: detail}, {Id: "deleted", AtMs: 1}}
		h.reported(key, r)
		return b.ok("GET", "/orgs/acme/sources/"+id, nil).at().(m)
	}
	src := report(agentproto.ScrapeHTTP, "401")
	require.Equal(t, "error", src["state"])
	require.Equal(t, "http", src["scrape"].(m)["lastCode"])
	require.Equal(t, "401", src["scrape"].(m)["lastError"])
	require.InDelta(t, 34, src["scrape"].(m)["lastSamples"], 0)
	require.NotEqual(t, "error", report("", "")["state"])

	// The password is typed again before it goes to another place.
	change := func(scrape m) result {
		scrape["intervalS"] = 30
		return b.do("PATCH", "/orgs/acme/sources/"+id, m{"scrape": scrape})
	}
	same := m{"url": "http://db:9187/metrics", "host": "db-01", "container": "shop/db", "auth": "basic", "username": "u"}
	require.Equal(t, 200, change(same).code)
	change(m{"url": "http://db:9187/metrics", "host": "web-01", "auth": "basic", "username": "u"}).fails(422, "validation_failed")
	change(m{"url": "http://db:9187/metrics", "auth": "basic", "username": "u"}).fails(422, "validation_failed")
	require.EqualValues(t, 30, h.reported(key, reportOf("db-01", db)).GetConfig().GetScrapes()[0].GetIntervalS())

	b.ok("PATCH", "/orgs/acme/sources/"+id, m{"paused": true})
	require.Empty(t, h.reported(key, reportOf("db-01", db)).GetConfig().GetScrapes())
	h.wait(time.Second)
	require.Equal(t, 204, h.targetWrite(key, "db-01", id, 9).code)
	require.Equal(t, map[string]string{"db-01": "5"}, values(b, `pg_locks`, "host"))
	b.ok("PATCH", "/orgs/acme/sources/"+id, m{"paused": false})

	b.ok("DELETE", "/orgs/acme/hosts/db-01", nil)
	require.Equal(t, "host", one()["lastCode"])
	b.ok("DELETE", "/orgs/acme/sources/"+id, nil)
}

func TestLabelsMakeTargets(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	_, key := newAgentKey(b, "db", shop)
	box := func(name string, port uint32, path string) *agentproto.Container {
		return &agentproto.Container{Name: name, State: "running", ComposeProject: "shop", ComposeService: "redis", ScrapePort: port, ScrapePath: path}
	}
	send := func(boxes ...*agentproto.Container) []*agentproto.ScrapeTarget {
		return h.reported(key, reportOf("db-01", boxes...)).GetConfig().GetScrapes()
	}
	list := send(box("shop-redis-1", 9121, ""), box("shop-redis-2", 9121, ""), &agentproto.Container{Name: "plain", State: "running"})
	require.Len(t, list, 1)
	require.Equal(t, "http://redis:9121/metrics", list[0].GetUrl())
	src := sourceByName(b, "redis")
	require.Equal(t, shop, src["project"])
	require.Equal(t, true, src["scrape"].(m)["labeled"])
	require.Len(t, items(b.ok("GET", "/orgs/acme/sources", nil)), 1)
	id := src["id"].(string)

	list = send(box("shop-redis-1", 9122, "/probe?x=1"))
	require.Equal(t, id, list[0].GetId(), "it is still the same source")
	require.Equal(t, "http://redis:9122/probe?x=1", list[0].GetUrl())

	// People choose how often to read it and what it is called, but not another address.
	b.ok("PATCH", "/orgs/acme/sources/"+id, m{"name": "Cache", "scrape": m{"url": "http://127.0.0.1:22/", "intervalS": 60}})
	list = send(box("shop-redis-1", 9122, "/probe?x=1"))
	require.Equal(t, "http://redis:9122/probe?x=1", list[0].GetUrl())
	require.Equal(t, "Cache", list[0].GetName())
	require.EqualValues(t, 60, list[0].GetIntervalS())

	require.Empty(t, send(box("shop-redis-1", 0, "")), "without the label there is no permission")
	require.Len(t, send(box("shop-redis-1", 9122, "")), 1)
	b.ok("POST", "/orgs/acme/sources/"+id+"/reject", nil)
	require.Empty(t, send(box("shop-redis-1", 9122, "")))
	require.Len(t, items(b.ok("GET", "/orgs/acme/sources", nil)), 1)
}
