package httpapi

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/prometheus/prometheus/prompb"
	"github.com/stretchr/testify/require"
)

func fileWith(list ...any) m { return m{"kazami": "dashboards", "version": 1, "dashboards": list} }

func missingOf(r result) map[string]float64 {
	out := map[string]float64{}
	for _, one := range r.at("missing").([]any) {
		one := one.(m)
		out[one["kind"].(string)+" "+one["name"].(string)] = one["widgets"].(float64)
	}
	return out
}

// A dashboard that has left one hub looks the same on another one.
func TestDashboardFiles(t *testing.T) {
	h, b := ready(t)
	noDashboards(b)
	project := newProject(b, "Shop")
	query := func(expr string) m { return m{"mode": "promql", "queries": []m{{"expr": expr, "legend": "{{host}}"}}} }
	with := func(id, kind string, data, options m) m {
		w := widgetInput(id, strings.ToUpper(id))
		w["type"], w["data"], w["options"] = kind, data, options
		return w
	}
	d := b.ok("POST", "/orgs/acme/dashboards", dashboardInput(m{"project": project, "description": "Sales", "widgets": []m{
		with("a", "stat", query(`load{host="db-01"} / cores{host="db-01"}`), m{"unit": "percent", "thresholds": m{"warn": 80}}),
		with("b", "stat", m{"mode": "preset", "preset": m{"id": "host_cpu", "project": project, "host": "db-01", "split": "series", "by": "", "legend": ""}}, m{}),
		with("c", "table", m{"mode": "count", "count": m{"query": "error name:nginx | count by host", "host": []string{"db-01"}}}, m{}),
		with("d", "logs", m{"mode": "logs"}, m{"host": "db-01", "limit": 20}),
		with("e", "text", m{"mode": "text"}, m{"text": "**db-01**"}),
	}}))
	id := d.at("id").(string)
	res := b.do("GET", "/orgs/acme/dashboards/"+id+"/export", nil)
	require.Equal(t, 200, res.code)
	require.Contains(t, res.text, "\n  \"version\": 1,\n", "a line for every field")
	for _, secret := range []string{id, "createdBy", "favorite", h.value("SELECT id FROM orgs")} {
		require.NotContains(t, res.text, secret)
	}
	var file m
	require.NoError(t, json.Unmarshal([]byte(res.text), &file))
	one := file["dashboards"].([]any)[0].(m)
	require.Equal(t, project, one["project"])
	require.Equal(t, d.at("widgets"), one["widgets"])

	const path = "/orgs/acme/dashboards/import"
	body := func(change m) m {
		in := m{"file": file}
		for k, v := range change {
			in[k] = v
		}
		return in
	}
	count := func() int { return len(items(b.ok("GET", "/orgs/acme/dashboards", nil))) }

	// The same organization knows the project and nothing else. A dry run changes nothing.
	_, key := newKey(b, "metrics", nil)
	h.write(key, sample(h.now(), 1, "__name__", "load", "host", "pg-1"), sample(h.now(), 1, "__name__", "host_cpu_usage_percent", "host", "pg-2"))
	dry := b.ok("POST", path, body(m{"dryRun": true}))
	require.Equal(t, map[string]float64{"host db-01": 4, "source nginx": 1, "metric cores": 1}, missingOf(dry))
	require.Equal(t, []any{"pg-1", "pg-2"}, dry.at("known", "host"))
	got := func(r result) m { return r.at("dashboards").([]any)[0].(m) }
	require.Equal(t, one["widgets"], got(dry)["widgets"], "names without an answer stay")
	require.Equal(t, id, got(dry)["same"].(m)["id"])
	require.Empty(t, got(dry)["id"])
	require.Equal(t, 1, count())
	audits := len(items(b.ok("GET", "/orgs/acme/audit?limit=50", nil)))

	// Answers are in every place where the name was.
	saved := b.ok("POST", path, body(m{"names": m{"host": m{"db-01": "pg-1"}, "source": m{"nginx": "all"}}}))
	copied := b.ok("GET", "/orgs/acme/dashboards/"+got(saved)["id"].(string), nil)
	require.Equal(t, 2, count())
	require.Equal(t, project, copied.at("project"))
	data := func(i int) m { return copied.at("widgets").([]any)[i].(m)["data"].(m) }
	require.Equal(t, `load{host="pg-1"} / cores{host="pg-1"}`, data(0)["queries"].([]any)[0].(m)["expr"])
	require.Equal(t, "pg-1", data(1)["preset"].(m)["host"])
	require.Equal(t, m{"query": "error | count by host", "host": []any{"pg-1"}}, data(2)["count"])
	require.Equal(t, "pg-1", copied.at("widgets").([]any)[3].(m)["options"].(m)["host"])
	require.Equal(t, "**db-01**", copied.at("widgets").([]any)[4].(m)["options"].(m)["text"])
	log := items(b.ok("GET", "/orgs/acme/audit?limit=50", nil))
	require.Len(t, log, audits+1, "a dry run leaves no trace")
	require.Equal(t, "createDashboard", log[0]["action"])

	// The old version is compared with the new one, and nobody loses a change by accident.
	one["description"], one["project"] = "New", nil
	replace := func(version int) result {
		return b.do("POST", path, body(m{"to": []m{{"replace": id, "version": version}}}))
	}
	require.Equal(t, 200, replace(1).code)
	require.Equal(t, 2, count())
	now := b.ok("GET", "/orgs/acme/dashboards/"+id, nil)
	require.Equal(t, "New", now.at("description"))
	require.Equal(t, project, now.at("project"), "it stays where it was")
	require.Equal(t, m{"description": m{"from": "Sales", "to": "New"}}, items(b.ok("GET", "/orgs/acme/audit?limit=50", nil))[0]["diff"])
	replace(1).fails(412, "version_mismatch")
	require.Equal(t, 200, replace(2).code)
	require.InDelta(t, 2, b.ok("GET", "/orgs/acme/dashboards/"+id, nil).at("version"), 0, "nothing has changed")

	// An unknown project becomes the whole organization, or what was chosen.
	one["project"] = "unknown"
	dry = b.ok("POST", path, body(m{"dryRun": true}))
	require.Contains(t, missingOf(dry), "project unknown")
	require.Nil(t, got(dry)["project"])
	require.Equal(t, project, got(b.ok("POST", path, body(m{"dryRun": true, "names": m{"project": m{"unknown": project}}})))["project"])
	require.Equal(t, project, got(b.ok("POST", path, body(m{"dryRun": true, "to": []m{{"project": project}}})))["project"])
	b.do("POST", path, body(m{"to": []m{{"project": "unknown"}}})).fails(422, "validation_failed")

	// All or none: the second one replaces a dashboard that is not there.
	file["dashboards"] = []any{one, one}
	b.do("POST", path, body(m{"to": []m{{}, {"replace": "nothing"}}})).fails(404, "not_found")
	b.do("POST", path, body(m{"to": []m{{"replace": id}, {"replace": id}}})).fails(422, "validation_failed")
	require.Equal(t, 2, count())
	some := b.ok("POST", path, body(m{"to": []m{{"skip": true}}}))
	require.Empty(t, got(some)["id"])
	require.NotEmpty(t, some.at("dashboards").([]any)[1].(m)["id"])
	require.Equal(t, 3, count())

	// The reason why a file is refused is in the language of the person.
	refused := b.do("POST", path, m{"file": m{"panels": []any{}}}, "Accept-Language", "en")
	refused.fails(422, "bad_file")
	require.Equal(t, "This is not a file with Kazami or Grafana dashboards", refused.at("error", "message"))
	b.do("POST", path, m{}).fails(422, "bad_file")
}

func TestDashboardFileRights(t *testing.T) {
	h, b := ready(t)
	noDashboards(b)
	shop, blog := newProject(b, "Shop"), newProject(b, "Blog")
	b.ok("POST", "/orgs/acme/dashboards", dashboardInput(m{"title": "Common"}))
	b.ok("POST", "/orgs/acme/dashboards", dashboardInput(m{"title": "Shop", "project": shop}))
	secret := b.ok("POST", "/orgs/acme/dashboards", dashboardInput(m{"title": "Blog", "project": blog})).at("id").(string)
	titles := func(c *client) (out []string) {
		for _, d := range c.ok("GET", "/orgs/acme/dashboards/export", nil).at("dashboards").([]any) {
			out = append(out, d.(m)["title"].(string))
		}
		return out
	}
	require.ElementsMatch(t, []string{"Common", "Shop", "Blog"}, titles(b))

	viewer := invite(h, b, "viewer@example.com", "viewer")
	require.Len(t, titles(viewer), 3)
	const path = "/orgs/acme/dashboards/import"
	in := m{"file": fileWith(dashboardInput(m{"project": blog}))}
	viewer.do("POST", path, in).fails(403, "forbidden")

	// Someone who works in one project sees only it, and dashboards arrive there.
	member := invite(h, b, "member@example.com", newRole(b, "Nobody", m{}))
	b.ok("POST", "/orgs/acme/projects/"+shop+"/members", m{"email": "member@example.com", "role": "editor"})
	require.Equal(t, []string{"Shop"}, titles(member))
	member.do("GET", "/orgs/acme/dashboards/"+secret+"/export", nil).fails(404, "not_found")
	res := member.ok("POST", path, in)
	require.Equal(t, shop, res.at("dashboards").([]any)[0].(m)["project"])
	require.Contains(t, missingOf(res), "project "+blog, "it is not told whether there is such a project")
	require.Equal(t, []any{shop}, res.at("known", "project"))
	in["to"] = []m{{"replace": secret}}
	member.do("POST", path, in).fails(404, "not_found")
	in["to"] = []m{{"project": ""}}
	member.do("POST", path, in).fails(422, "validation_failed")
}

func first(r result, list string) m { return r.at(list).([]any)[0].(m) }

// A dashboard of Grafana comes through the same import, with a word about every panel.
func TestGrafanaImport(t *testing.T) {
	h, b := ready(t)
	noDashboards(b)
	_, key := newKey(b, "all", nil)
	h.write(key, []prompb.TimeSeries{
		sample(h.now(), 5, "__name__", "node_uname_info", "job", "node", "instance", "web-1:9100"),
		sample(h.now(), 5, "__name__", "node_uname_info", "job", "node", "instance", "db-1:9100"),
		sample(h.now(), 5, "__name__", "node_uname_info", "job", "edge", "instance", "pi:9100"),
		sample(h.now(), 5, "__name__", "node_load1", "job", "node", "instance", "web-1:9100"),
	}...)
	file := m{
		"title": "Node", "schemaVersion": 41, "links": []any{},
		"templating": m{"list": []m{
			{"name": "job", "type": "query", "query": m{"query": "label_values(node_uname_info, job)"}},
			{"name": "node", "type": "query", "query": `label_values(node_uname_info{job="$job"}, instance)`, "includeAll": true},
		}},
		"panels": []m{
			{"type": "timeseries", "title": "Load of $node", "gridPos": m{"x": 0, "y": 0, "w": 12, "h": 8}, "targets": []m{{"expr": `node_load1{instance="$node"}`, "legendFormat": "{{instance}}"}, {"expr": "not a query"}}},
			{"type": "timeseries", "title": "Memory", "gridPos": m{"x": 12, "y": 0, "w": 12, "h": 8}, "targets": []m{{"expr": `node_memory_Active_bytes{instance="$node"}`}}},
			{"type": "logs", "title": "Logs", "datasource": m{"type": "loki"}, "gridPos": m{"x": 0, "y": 8, "w": 24, "h": 8}, "targets": []m{{"expr": `{job="x"}`}}},
		},
	}
	const path = "/orgs/acme/dashboards/import"
	dry := b.ok("POST", path, m{"file": file, "dryRun": true})
	require.Equal(t, []any{
		m{"title": "Load of $node", "type": "timeseries", "widget": "w1", "result": "partial", "notes": []any{m{"code": "query", "name": "B", "text": ""}}},
		m{"title": "Memory", "type": "timeseries", "widget": "w2", "result": "full", "notes": []any{}},
		m{"title": "Logs", "type": "logs", "widget": "", "result": "none", "notes": []any{m{"code": "type", "name": "logs", "text": ""}}},
	}, first(dry, "dashboards")["grafana"].(m)["panels"])
	require.Equal(t, map[string]float64{"metric node_memory_Active_bytes": 1}, missingOf(dry))
	require.Empty(t, b.ok("GET", "/orgs/acme/dashboards", nil).at("items"))

	id := first(b.ok("POST", path, m{"file": file}), "dashboards")["id"].(string)
	d := b.ok("GET", "/orgs/acme/dashboards/"+id, nil)
	require.Equal(t, m{"name": "node", "label": "", "source": "label", "default": "all", "labelName": "instance", "match": `node_uname_info{job="$job"}`}, d.at("variables").([]any)[1])

	values := func(label, match string, vars m) any {
		return b.ok("POST", "/orgs/acme/dashboards/values", m{"label": label, "match": match, "vars": vars}).at("values")
	}
	require.Equal(t, []any{"edge", "node"}, values("job", "node_uname_info", nil))
	require.Equal(t, []any{"db-1:9100", "web-1:9100"}, values("instance", `node_uname_info{job="$job"}`, m{"job": "node"}))
	require.Equal(t, []any{"db-1:9100", "pi:9100", "web-1:9100"}, values("instance", `node_uname_info{job="$job"}`, m{"job": "all"}))
	require.Equal(t, []any{}, values("instance", `node_uname_info{job="$job"}`, m{"job": `"} or up{x="`}), "a value stays inside its string")
	b.do("POST", "/orgs/acme/dashboards/values", m{"label": "a-b"}).fails(422, "validation_failed")
	require.Equal(t, 400, b.do("POST", "/orgs/acme/dashboards/values", m{"label": "job", "match": "rate("}).code)
}
