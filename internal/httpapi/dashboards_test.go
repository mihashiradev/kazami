package httpapi

import (
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/internal/service/live"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

func widgetInput(id, title string) m {
	return m{
		"id": id, "type": "stat", "title": title, "description": "", "w": 3, "h": 2,
		"data":    m{"mode": "promql", "queries": []m{{"expr": "up", "legend": ""}}},
		"options": m{"limit": 10},
	}
}

func dashboardInput(change m) m {
	in := m{
		"title": "Shop", "description": "", "project": nil, "tags": []string{"Prod", "prod "}, "icon": "server", "color": "navy",
		"variables": []m{{"name": "host", "label": "Host", "source": "host", "default": ""}}, "widgets": []m{widgetInput("a", "A"), widgetInput("b", "B")},
	}
	for k, v := range change {
		in[k] = v
	}
	return in
}

func noDashboards(b *client) {
	b.h.t.Helper()
	for _, d := range items(b.ok("GET", "/orgs/acme/dashboards", nil)) {
		b.ok("DELETE", "/orgs/acme/dashboards/"+d["id"].(string), nil)
	}
}

func TestDashboards(t *testing.T) {
	h, b := ready(t)
	starters := items(b.ok("GET", "/orgs/acme/dashboards", nil))
	require.Len(t, starters, 3)
	require.Equal(t, "Усі хости", starters[0]["title"], "in the language of the owner")
	noDashboards(b)

	sub, stop := h.deps.Live.Subscribe(h.value("SELECT id FROM orgs"))
	defer stop()
	d := b.ok("POST", "/orgs/acme/dashboards", dashboardInput(nil))
	require.Equal(t, live.Event{Topic: live.Dashboards}, <-sub.C)
	path := "/orgs/acme/dashboards/" + d.at("id").(string)
	require.Equal(t, []any{"prod"}, d.at("tags"))
	require.Equal(t, []any{"stat", "stat"}, d.at("types"))
	require.Equal(t, false, d.at("favorite"))

	// Order and size: a new version, but nothing in the change log.
	moved := widgetInput("a", "A")
	moved["w"] = 12
	v2 := b.ok("PATCH", path, m{"widgets": []m{widgetInput("b", "B"), moved}}, "If-Match", "1")
	require.InDelta(t, 2, v2.at("version"), 0)
	require.Equal(t, "Shop", v2.at("title"))
	require.Equal(t, "b", v2.at("widgets").([]any)[0].(m)["id"])
	b.do("PATCH", path, m{"title": "Late"}, "If-Match", "1").fails(412, "version_mismatch")
	require.InDelta(t, 2, b.ok("PATCH", path, m{"title": "Shop"}, "If-Match", "2").at("version"), 0, "nothing has changed")
	b.ok("PATCH", path, m{"widgets": []m{widgetInput("b", "B2")}}, "If-Match", "2")
	log := items(b.ok("GET", "/orgs/acme/audit?limit=50", nil))
	require.Equal(t, "updateDashboard", log[0]["action"])
	require.Equal(t, m{"widgets": m{"from": []any{"B", "A"}, "to": []any{"B2"}}}, log[0]["diff"])
	require.Equal(t, "createDashboard", log[1]["action"])

	// Favorites are personal.
	viewer := invite(h, b, "viewer@example.com", "viewer")
	viewer.ok("PUT", path+"/favorite", nil)
	viewer.ok("PUT", path+"/favorite", nil)
	require.Equal(t, true, viewer.ok("GET", path, nil).at("favorite"))
	require.Equal(t, false, b.ok("GET", path, nil).at("favorite"))
	viewer.do("PATCH", path, m{"title": "x"}).fails(403, "forbidden")
	viewer.do("DELETE", path, nil).fails(403, "forbidden")
	viewer.ok("DELETE", path+"/favorite", nil)
	require.Equal(t, false, items(viewer.ok("GET", "/orgs/acme/dashboards", nil))[0]["favorite"])

	b.ok("DELETE", path, nil)
	b.do("GET", path, nil).fails(404, "not_found")
}

func TestDashboardsOfProjects(t *testing.T) {
	h, b := ready(t)
	noDashboards(b)
	shop, blog := newProject(b, "Shop"), newProject(b, "Blog")
	nobody := newRole(b, "Nobody", nil)
	p := invite(h, b, "p@example.com", nobody)
	b.ok("POST", "/orgs/acme/projects/"+shop+"/members", m{"email": "p@example.com", "role": "editor"})
	common := b.ok("POST", "/orgs/acme/dashboards", dashboardInput(m{"title": "Common"})).at("id").(string)
	ours := b.ok("POST", "/orgs/acme/dashboards", dashboardInput(m{"title": "Ours", "project": shop})).at("id").(string)
	theirs := b.ok("POST", "/orgs/acme/dashboards", dashboardInput(m{"title": "Theirs", "project": blog})).at("id").(string)

	seen := items(p.ok("GET", "/orgs/acme/dashboards", nil))
	require.Len(t, seen, 1)
	require.Equal(t, ours, seen[0]["id"])
	for _, id := range []string{common, theirs} {
		p.do("GET", "/orgs/acme/dashboards/"+id, nil).fails(404, "not_found")
		p.do("PATCH", "/orgs/acme/dashboards/"+id, m{"title": "x"}).fails(404, "not_found")
		p.do("PUT", "/orgs/acme/dashboards/"+id+"/favorite", nil).fails(404, "not_found")
	}
	p.ok("PATCH", "/orgs/acme/dashboards/"+ours, m{"title": "Mine"})
	p.do("PATCH", "/orgs/acme/dashboards/"+ours, m{"project": ""}).fails(403, "forbidden")
	p.do("PATCH", "/orgs/acme/dashboards/"+ours, m{"project": blog}).fails(403, "forbidden")
	p.do("POST", "/orgs/acme/dashboards", dashboardInput(nil)).fails(403, "forbidden")
	b.do("POST", "/orgs/acme/dashboards", dashboardInput(m{"project": "nope"})).fails(422, "validation_failed")
	require.Nil(t, b.ok("PATCH", "/orgs/acme/dashboards/"+theirs, m{"project": ""}).at("project"))

	// They are deleted together with the project.
	b.ok("DELETE", "/orgs/acme/projects/"+shop, m{"name": "Shop"})
	b.do("GET", "/orgs/acme/dashboards/"+ours, nil).fails(404, "not_found")
}

func TestWrongDashboards(t *testing.T) {
	_, b := ready(t)
	widget := func(change m) m {
		w := widgetInput("a", "A")
		for k, v := range change {
			w[k] = v
		}
		return m{"widgets": []m{w}}
	}
	long := make([]m, 11)
	for i := range long {
		long[i] = m{"expr": "up", "legend": ""}
	}
	many := make([]m, 61)
	for i := range many {
		many[i] = widgetInput("w"+strconv.Itoa(i), "")
	}
	for field, change := range map[string]m{
		"title":             {"title": " "},
		"icon":              {"icon": "<svg>"},
		"tags":              {"tags": []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11"}},
		"variables":         {"variables": []m{{"name": "window", "label": "", "source": "host", "default": ""}}},
		"widgets":           {"widgets": many},
		"widgets.1.id":      {"widgets": []m{widgetInput("a", ""), widgetInput("a", "")}},
		"widgets.0.type":    widget(m{"type": "iframe"}),
		"widgets.0.w":       widget(m{"w": 13}),
		"widgets.0.options": widget(m{"options": m{"limit": 100000}}),
		"widgets.0.data":    widget(m{"data": m{"mode": "promql", "queries": long}}),
	} {
		res := b.do("POST", "/orgs/acme/dashboards", dashboardInput(change)).fails(422, "validation_failed")
		require.Contains(t, res.at("error", "fields"), field, res.text)
	}
	for _, data := range []m{{"mode": "logs"}, {"mode": "preset"}, {"mode": "preset", "preset": m{"id": "nope"}}, {"mode": "promql"}} {
		b.do("POST", "/orgs/acme/dashboards", dashboardInput(widget(m{"data": data}))).fails(422, "validation_failed")
	}
	b.ok("POST", "/orgs/acme/dashboards", dashboardInput(widget(m{"data": m{"mode": "count", "count": m{"query": "level:error host:$host | count by name every auto", "host": []string{"$host"}}}})))
}

func TestRender(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	_, key := newKey(b, "all", nil)
	_, ofShop := newKey(b, "shop", shop)
	for range 5 {
		h.wait(15 * time.Second)
		h.write(key, sample(h.now(), 10, "__name__", "host_cpu_usage_percent", "instance", "a"), sample(h.now(), 1, "__name__", "speed", "disk", "a.b"), sample(h.now(), 2, "__name__", "speed", "disk", "aXb"))
		h.write(ofShop, sample(h.now(), 30, "__name__", "host_cpu_usage_percent", "instance", "b"))
	}
	render := func(c *client, data, vars m) result {
		return c.do("POST", "/orgs/acme/dashboards/render", m{
			"data": data, "vars": vars, "start": strconv.FormatInt(h.now().Add(-time.Minute).Unix(), 10), "end": strconv.FormatInt(h.now().Unix(), 10), "step": "15",
		})
	}
	series := func(r result) (n int) {
		require.Equal(t, 200, r.code, r.text)
		for _, q := range r.at("queries").([]any) {
			n += len(q.(m)["answer"].(m)["data"].(m)["result"].([]any))
		}
		return n
	}
	promql := func(list ...string) m {
		q := []m{}
		for _, one := range list {
			q = append(q, m{"expr": one, "legend": "x"})
		}
		return m{"mode": "promql", "queries": q}
	}
	res := render(b, m{"mode": "preset", "preset": m{"id": "host_cpu", "project": shop, "split": "avg"}}, nil)
	require.Equal(t, 1, series(res))
	require.Equal(t, `avg(host_cpu_usage_percent{project="`+shop+`"})`, res.at("queries").([]any)[0].(m)["expr"])
	require.Equal(t, 3, series(render(b, promql("host_cpu_usage_percent", "vector(1)"), nil)))
	require.Equal(t, 2, series(render(b, promql(`speed{disk=~"$d"}`), m{"d": "all"})))
	dot := render(b, promql(`speed{disk=~"$d"}`), m{"d": "a.b"})
	require.Equal(t, 1, series(dot), "a dot is a dot")
	require.Equal(t, `speed{disk=~"a\\.b"}`, dot.at("queries").([]any)[0].(m)["resolved"])
	require.Equal(t, 0, series(render(b, promql(`speed{disk="$d"}`), m{"d": `"} or vector(1) or speed{disk="`})))

	bad := render(b, promql("up", "sum("), nil).fails(400, "bad_query")
	require.Equal(t, "B", bad.at("error", "query"))
	render(b, promql("$x"), m{"x": "1 + 1"}).fails(422, "validation_failed")
	render(b, m{"mode": "text"}, nil).fails(422, "validation_failed")

	nobody := newRole(b, "Nobody", nil)
	p := invite(h, b, "p@example.com", nobody)
	render(p, promql("host_cpu_usage_percent"), nil).fails(403, "forbidden")
	b.ok("POST", "/orgs/acme/projects/"+shop+"/members", m{"email": "p@example.com", "role": "viewer"})
	require.Equal(t, 1, series(render(p, promql("host_cpu_usage_percent"), nil)), "only the data of the project")
}

func TestStarterDashboards(t *testing.T) {
	h, b := ready(t)
	titles := func(org string) (out []string) {
		for _, d := range items(b.ok("GET", "/orgs/"+org+"/dashboards", nil)) {
			out = append(out, d["title"].(string))
		}
		return out
	}
	b.ok("POST", "/orgs", m{"name": "Without", "slug": "without", "starters": false})
	require.Empty(t, titles("without"))
	noDashboards(b)
	require.NoError(t, h.deps.Dashboards.Prepare(t.Context()))
	require.Empty(t, titles("acme"), "deleted ones do not come back")

	shop := newProject(b, "Shop")
	w := widgetInput("a", "A")
	w["data"] = m{"mode": "preset", "preset": m{"id": "host_cpu", "project": shop, "host": "all", "split": "series", "by": "", "legend": ""}}
	b.ok("POST", "/orgs/acme/dashboards", dashboardInput(m{"title": "First", "widgets": []m{w}}))
	b.ok("POST", "/orgs/acme/dashboards", dashboardInput(m{"title": "Of a project", "project": shop}))
	b.ok("POST", "/orgs", m{"name": "Copy", "slug": "copy", "copyFrom": "acme"})
	copied := items(b.ok("GET", "/orgs/copy/dashboards", nil))
	require.Len(t, copied, 1)
	require.NotContains(t, b.ok("GET", "/orgs/copy/dashboards/"+copied[0]["id"].(string), nil).text, shop)

	_, err := sqlExec(h, "UPDATE orgs SET dashboards_ready = 0 WHERE slug = 'without'")
	require.NoError(t, err)
	require.NoError(t, h.deps.Dashboards.Prepare(t.Context()))
	require.Len(t, titles("without"), 3)
}

func TestSearch(t *testing.T) {
	h, b := ready(t)
	noStarters(b)
	noDashboards(b)
	shop := newProject(b, "Shop")
	_, one := newAgentKey(b, "one", shop)
	_, two := newAgentKey(b, "two", nil)
	h.reported(one, &agentproto.Report{
		HostId: "h1", Hostname: "web-01", Facts: &agentproto.HostFacts{Os: "Debian 13", Ips: []string{"10.0.0.5"}, DockerVersion: "29"},
		Containers: []*agentproto.Container{{Name: "api", State: "running", Image: "acme/api:1"}, {Name: "job", State: "exited", ExitCode: 1, ComposeProject: "shop-jobs"}},
	})
	h.reported(two, &agentproto.Report{HostId: "h2", Hostname: "web-02", Facts: &agentproto.HostFacts{Os: "Alpine"}})
	b.ok("POST", "/orgs/acme/dashboards", dashboardInput(m{"title": "Вёрстка web", "project": shop}))
	_, key := newKey(b, "otlp", nil)
	h.otlpMetrics(key, map[string]map[string]float64{"web-gateway": {"orders": 3}})

	names := func(c *client, q string) (out []string) {
		for _, it := range items(c.ok("GET", "/orgs/acme/search?q="+url.QueryEscape(q), nil)) {
			out = append(out, it["kind"].(string)+":"+it["title"].(string))
		}
		return out
	}
	require.Equal(t, []string{"dashboard:Вёрстка web", "host:web-01", "host:web-02", "service:api", "service:job", "container:api", "container:job", "source:web-gateway"}, names(b, "WEB"))
	require.Equal(t, []string{"host:web-01"}, names(b, "10.0.0.5"))
	require.Equal(t, []string{"host:web-01"}, names(b, "debian web"))
	require.Equal(t, []string{"service:job", "container:job"}, names(b, "shop-jobs"))
	require.Equal(t, []string{"dashboard:Вёрстка web"}, names(b, "верстка"))
	require.Equal(t, []string{"user:Olha"}, names(b, "owner@"))
	require.Contains(t, names(b, "sho"), "project:Shop")
	found := items(b.ok("GET", "/orgs/acme/search?q=job", nil))
	require.Equal(t, "crit", found[0]["state"])
	require.Equal(t, "web-01", found[0]["host"])

	b.ok("POST", "/orgs/acme/checks", checkInput(m{"name": "Shop site", "target": "https://shop.example.com", "project": shop, "paused": true}))
	require.Equal(t, []string{"check:Shop site"}, names(b, "shop.example"))

	// Without a query: what needs attention.
	require.Empty(t, names(b, ""))
	b.ok("POST", "/orgs/acme/alert-rules", ruleInput(m{"query": "vector(1)", "threshold": 0, "forMs": 0}))
	h.evaluate()
	require.Equal(t, []string{"alert:Load"}, names(b, ""))

	// Everybody finds only what they may see.
	nobody := newRole(b, "Nobody", nil)
	p := invite(h, b, "p@example.com", nobody)
	require.Empty(t, names(p, "web"))
	b.ok("POST", "/orgs/acme/projects/"+shop+"/members", m{"email": "p@example.com", "role": "viewer"})
	require.Equal(t, []string{"dashboard:Вёрстка web", "host:web-01", "service:api", "service:job", "container:api", "container:job"}, names(p, "web"))
	require.Equal(t, []string{"check:Shop site"}, names(p, "shop.example"))
	require.Empty(t, names(p, "owner@"))
}
