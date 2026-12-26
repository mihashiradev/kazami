package httpapi

import (
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/snappy"
	"github.com/prometheus/prometheus/prompb"
	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// reads makes a report of an agent that has exporters.
func reads(host string, types []string, boxes ...*agentproto.Container) *agentproto.Report {
	r := reportOf(host, boxes...)
	r.Agent.Types = types
	return r
}

// typedWrite sends what an agent has read from a program: one reading.
func (h *hub) typedWrite(key, host, source, job string, values map[string]float64) {
	h.t.Helper()
	var list []prompb.TimeSeries
	for name, v := range values {
		list = append(list, sample(h.now(), v, "__name__", name, "job", job))
	}
	raw, err := (&prompb.WriteRequest{Timeseries: list}).Marshal()
	require.NoError(h.t, err)
	require.Equal(h.t, 204, h.request(agentproto.PathMetrics, key, "application/x-protobuf", snappy.Encode(nil, raw), "Content-Encoding", "snappy", agentproto.HeaderHost, host, agentproto.HeaderSource, source).code)
}

func TestProgramsOfTypes(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	_, key := newAgentKey(b, "agent", shop)
	image := func(name string) func(*agentproto.Container) {
		return func(c *agentproto.Container) { c.Image = name }
	}
	boxes := []*agentproto.Container{part("shop-db-1", "shop", "db", image("postgres:18")), part("shop-own-1", "shop", "own", image("my/base:1")), part("shop-exp-1", "shop", "exp", image("x/redis_exporter:1")), part("shop-cache-1", "shop", "cache", image("valkey/valkey:8"))}
	say := func(types ...string) *agentproto.ReportResponse {
		h.t.Helper()
		return h.reported(key, reads("db-01", types, boxes...))
	}
	say()
	require.Empty(t, hostList(b)["db-01"]["programs"])
	list := serviceList(b)
	db, own, cache := list["shop/db@[db-01]"], list["shop/own@[db-01]"], list["shop/cache@[db-01]"]
	require.Equal(t, []any{"postgres", false, "", "redis"}, []any{db["type"], db["typeChosen"], own["type"], cache["type"]})
	require.Empty(t, db["numbers"])

	// What the hub accepts.
	add := func(name string, change m) result {
		t.Helper()
		scrape := m{"url": "postgres://x/shop", "type": "postgres", "host": "db-01", "container": "shop-db-1", "intervalS": 15, "auth": "basic", "username": "kazami", "secret": "s3cret"}
		for k, v := range change {
			scrape[k] = v
		}
		return b.do("POST", "/orgs/acme/sources", m{"kind": "scrape", "name": name, "project": shop, "scrape": scrape})
	}
	require.Contains(t, add("db", nil).fails(422, "validation_failed").text, "update it", "the agent is too old")
	say("redis")
	require.Contains(t, add("db", nil).fails(422, "validation_failed").text, "no exporter")
	say(agentproto.Types...)
	require.Equal(t, []any{"postgres", "mysql", "redis", "nginx"}, hostList(b)["db-01"]["programs"])
	for _, bad := range []m{
		{"url": "http://x/"}, {"url": "postgres://x/shop?sslmode=disable"}, {"url": "postgres://u:p@x/shop"}, {"url": "postgres://x/a/b"}, {"type": "oracle"}, {"host": "", "container": ""},
		{"type": "nginx", "url": "http://x/", "tls": true}, {"secretFile": "../key"}, {"secretFile": "a/b"}, {"type": "", "url": "http://x/", "secretFile": "db"}, {"secret": "a\nb"}, {"type": "redis", "url": "redis://x/1"},
	} {
		add("db", bad).fails(422, "validation_failed")
	}
	id := add("db", nil).at("id").(string)
	src := func() m { return b.ok("GET", "/orgs/acme/sources/"+id, nil).at("scrape").(m) }
	require.Equal(t, []any{"postgres://db:5432/shop", "postgres", "shop/db"}, []any{src()["url"], src()["type"], src()["container"]})

	// Only an agent that knows the type gets it. It reports more often until the first reading.
	answer := say(agentproto.Types...).GetConfig()
	require.Len(t, answer.GetScrapes(), 1)
	require.Equal(t, []any{"postgres", "s3cret"}, []any{answer.GetScrapes()[0].GetType(), answer.GetScrapes()[0].GetSecret()})
	require.EqualValues(t, 5, answer.GetReportIntervalS())
	require.Empty(t, say("redis").GetConfig().GetScrapes())
	said := func(code string) *agentproto.AgentConfig {
		h.t.Helper()
		h.wait(5 * time.Second)
		r := reads("db-01", agentproto.Types, boxes...)
		r.Scrapes = []*agentproto.ScrapeStatus{{Id: id, AtMs: h.now().UnixMilli(), Code: code, DurationMs: 5, Samples: 100}}
		return h.reported(key, r).GetConfig()
	}
	require.EqualValues(t, 5, said("password").GetReportIntervalS())
	path := "/orgs/acme/services/" + db["id"].(string)
	source := b.ok("GET", path, nil).at("sources").([]any)[0].(m)
	require.Equal(t, []any{"password", "postgres", "db-01", id}, []any{source["code"], source["type"], source["host"], source["id"]})
	require.EqualValues(t, 30, said("").GetReportIntervalS())

	// The password does not go to another server, and a file is instead of it.
	change := func(scrape m) result {
		t.Helper()
		body := m{"url": "postgres://x/shop", "type": "postgres", "host": "db-01", "container": "shop-db-1", "intervalS": 15, "auth": "basic", "username": "kazami"}
		for k, v := range scrape {
			body[k] = v
		}
		return b.do("PATCH", "/orgs/acme/sources/"+id, m{"scrape": body})
	}
	require.Equal(t, 200, change(m{"tls": true}).code)
	require.Contains(t, change(nil).fails(422, "validation_failed").text, "password", "it would go without encryption")
	change(m{"tls": true, "container": "shop-own-1"}).fails(422, "validation_failed")
	require.Equal(t, 200, change(m{"secretFile": "shop-db"}).code)
	require.Equal(t, []any{"shop-db", false}, []any{src()["secretFile"], src()["hasSecret"]})
	one := said("").GetScrapes()[0]
	require.Equal(t, []any{"shop-db", ""}, []any{one.GetSecretFile(), one.GetSecret()})

	// Its numbers.
	for i := range 14 {
		h.typedWrite(key, "db-01", id, "db", map[string]float64{
			"pg_up": 1, "pg_stat_activity_count": 7, "pg_settings_max_connections": 100, "pg_stat_database_xact_commit": float64(i * 150), "pg_stat_database_xact_rollback": 0,
			"pg_stat_database_blks_hit": float64(i * 90), "pg_stat_database_blks_read": float64(i * 10), "pg_database_size_bytes": 5000,
		})
		h.wait(15 * time.Second)
	}
	said("")
	require.Len(t, serviceList(b)["shop/db@[db-01]"]["numbers"], 2, "the list shows the first two")
	numbers := map[string]m{}
	for _, n := range b.ok("GET", path, nil).at("numbers").([]any) {
		numbers[n.(m)["key"].(string)] = n.(m)
	}
	require.Equal(t, []any{7.0, 100.0}, []any{numbers["conn"]["value"], numbers["conn"]["max"]})
	require.InDelta(t, 10, numbers["tps"]["value"], 1.5)
	require.InDelta(t, 90, numbers["hit"]["value"], 0.01)
	require.Nil(t, numbers["hit"]["max"])
	require.InDelta(t, 5000, numbers["size"]["value"], 0)

	// A person knows better what a program is.
	ownPath := "/orgs/acme/services/" + own["id"].(string)
	b.do("PATCH", ownPath, m{"type": "oracle"}).fails(422, "validation_failed")
	require.Equal(t, []any{"mysql", true}, func() []any {
		p := b.ok("PATCH", ownPath, m{"type": "mysql"}).json()
		return []any{p["type"], p["typeChosen"]}
	}())
	require.Equal(t, "", b.ok("PATCH", path, m{"type": "none"}).at("type"))
	require.Equal(t, "postgres", b.ok("PATCH", path, m{"type": "auto"}).at("type"))
	boxes[1].Type = "redis"
	say(agentproto.Types...)
	require.Equal(t, "mysql", b.ok("GET", ownPath, nil).at("type"), "the choice wins over the label")
	require.Equal(t, "redis", b.ok("PATCH", ownPath, m{"type": "auto"}).at("type"))

	// An exporter that people already have.
	exporter := b.ok("POST", "/orgs/acme/sources", m{"kind": "scrape", "name": "cache-exporter", "project": shop, "scrape": m{"url": "http://x:9121/metrics", "host": "db-01", "container": "shop-exp-1", "intervalS": 15}}).at("id").(string)
	linkPath := "/orgs/acme/sources/" + exporter + "/service"
	b.do("PUT", "/orgs/acme/sources/"+id+"/service", m{"service": cache["id"]}).fails(422, "validation_failed")
	linked := b.ok("PUT", linkPath, m{"service": cache["id"]}).json()
	require.Equal(t, exporter, linked["sources"].([]any)[0].(m)["id"])
	h.typedWrite(key, "db-01", exporter, "cache-exporter", map[string]float64{"redis_memory_used_bytes": 10, "redis_memory_max_bytes": 40})
	h.wait(15 * time.Second)
	mem := serviceList(b)["shop/cache@[db-01]"]["numbers"].([]any)[0].(m)
	require.Equal(t, []any{"mem", 10.0, 40.0}, []any{mem["key"], mem["value"], mem["max"]})
	require.Empty(t, b.ok("PUT", linkPath, m{"service": ""}).at("sources"))
	require.Len(t, serviceList(b)["shop/exp@[db-01]"]["sources"], 1, "it is about its own container again")
}

func TestProgramWithoutContainer(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	_, key := newAgentKey(b, "agent", shop)
	h.reported(key, reads("db-01", agentproto.Types))
	id := b.ok("POST", "/orgs/acme/sources", m{"kind": "scrape", "name": "main-db", "project": shop, "scrape": m{"url": "mysql://127.0.0.1", "type": "mysql", "host": "db-01", "intervalS": 15}}).at("id").(string)
	state := func() []any {
		t.Helper()
		p := serviceList(b)["/main-db@[db-01]"]
		return []any{p["origin"], p["type"], p["state"], p["running"]}
	}
	require.Equal(t, []any{"program", "mysql", "silent", 0.0}, state())
	said := func(code string) {
		h.wait(5 * time.Second)
		r := reads("db-01", agentproto.Types)
		r.Scrapes = []*agentproto.ScrapeStatus{{Id: id, AtMs: h.now().UnixMilli(), Code: code}}
		h.reported(key, r)
	}
	for code, want := range map[string]string{"": "ok", "grant": "ok", "refused": "down", "password": "silent"} {
		said(code)
		require.Equal(t, want, state()[2], code)
	}
	said("")
	path := "/orgs/acme/services/" + serviceList(b)["/main-db@[db-01]"]["id"].(string)
	b.do("PATCH", path, m{"type": "redis"}).fails(422, "validation_failed")
	require.Empty(t, items(b.ok("GET", path+"/events", nil)))
	b.ok("PATCH", "/orgs/acme/sources/"+id, m{"paused": true})
	require.Equal(t, "stopped", state()[2])
	require.Less(t, b.do("DELETE", "/orgs/acme/sources/"+id, nil).code, 300)
	require.Empty(t, serviceList(b))
}

func TestTemplateRules(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	set := func(on bool, names ...string) result {
		return b.do("PUT", "/orgs/acme/alert-rules/templates", m{"project": shop, "templates": names, "enabled": on})
	}
	mine := func() map[string]m {
		out := map[string]m{}
		for _, r := range items(b.ok("GET", "/orgs/acme/alert-rules", nil)) {
			if name, _ := r["template"].(string); name != "" && !strings.HasPrefix(name, "check/") {
				out[name] = r
			}
		}
		return out
	}
	set(true).fails(422, "validation_failed")
	set(true, "postgres/nope").fails(422, "validation_failed")
	b.do("PUT", "/orgs/acme/alert-rules/templates", m{"project": "nope", "templates": []string{"postgres/down"}, "enabled": true}).fails(422, "validation_failed")
	require.Empty(t, items(set(false, "redis/down")), "there is nothing to turn off")

	// Every ready rule works, and there is one of each.
	made := items(set(true, "postgres/down", "postgres/connections", "postgres/longQuery", "postgres/cacheLow", "postgres/deadlocks", "mysql/down", "mysql/connections", "mysql/slow", "mysql/cacheLow",
		"redis/down", "redis/memory", "redis/evicted", "redis/cacheLow", "nginx/down", "nginx/dropped"))
	require.Len(t, made, 15)
	for _, r := range made {
		require.Equal(t, "", r["lastError"], r["template"])
		require.NotContains(t, r["name"], "alerts.type")
	}
	set(true, "postgres/down")
	require.Len(t, mine(), 15)
	down := mine()["postgres/down"]
	require.Equal(t, []any{"shop", true, "critical"}, []any{down["project"], down["enabled"], down["severity"]})
	set(false, "postgres/down")
	require.Equal(t, false, mine()["postgres/down"]["enabled"])

	// What a person has changed stays.
	id := "/orgs/acme/alert-rules/" + down["id"].(string)
	b.ok("PUT", id, m{"name": "DB!", "project": shop, "query": "pg_up", "op": "==", "threshold": 0, "forMs": 0, "severity": "warning", "summary": "", "labels": []any{}, "enabled": false})
	set(true, "postgres/down")
	down = mine()["postgres/down"]
	require.Equal(t, []any{"DB!", true, "pg_up"}, []any{down["name"], down["enabled"], down["query"]})
	_ = h
}
