package httpapi

import (
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSavedQueries(t *testing.T) {
	h, owner := ready(t)
	shop, lab := newProject(owner, "Shop"), newProject(owner, "Lab")
	in := func(name string, change m) m {
		out := m{"name": name, "personal": false, "project": nil, "view": "bars", "choice": m{"query": "level:error | count by name", "host": []string{"web-01"}}}
		for k, v := range change {
			out[k] = v
		}
		return out
	}
	names := func(b *client) (out []any) {
		for _, one := range items(b.ok("GET", "/orgs/acme/logs/queries", nil)) {
			out = append(out, one["name"])
		}
		return out
	}
	const path = "/orgs/acme/logs/queries"
	all := owner.ok("POST", path, in("  For   all ", nil))
	require.Equal(t, "For all", all.at("name"))
	require.Equal(t, m{"query": "level:error | count by name", "host": []any{"web-01"}}, all.at("choice"))
	ofShop := owner.ok("POST", path, in("Of the shop", m{"project": shop})).at("id").(string)
	mine := owner.ok("POST", path, in("Mine", m{"personal": true, "project": shop}))
	require.Nil(t, mine.at("project"))
	require.Len(t, names(owner), 3)

	owner.do("POST", path, in(" ", nil)).fails(422, "validation_failed")
	owner.do("POST", path, in("x", m{"project": "none"})).fails(422, "validation_failed")
	owner.do("POST", path, in("x", m{"view": "<b>"})).fails(422, "validation_failed")
	owner.do("POST", path, in("x", m{"choice": m{"query": "| nonsense"}})).fails(400, "bad_query")

	// Others see what belongs to all and to their projects, never personal queries.
	ann := invite(h, owner, "ann@example.com", newRole(owner, "Nobody", nil))
	ann.do("GET", path, nil).fails(403, "forbidden")
	owner.ok("POST", "/orgs/acme/projects/"+lab+"/members", m{"email": "ann@example.com", "role": "viewer"})
	require.Empty(t, names(ann))
	owner.ok("POST", "/orgs/acme/projects/"+shop+"/members", m{"email": "ann@example.com", "role": "viewer"})
	require.Equal(t, []any{"Of the shop"}, names(ann))
	ann.do("POST", path, in("x", m{"project": shop})).fails(403, "forbidden")
	ann.do("PUT", path+"/"+ofShop, in("x", m{"project": shop})).fails(403, "forbidden")
	ann.do("PUT", path+"/"+ofShop, in("x", m{"personal": true})).fails(403, "forbidden")
	ann.do("DELETE", path+"/"+ofShop, nil).fails(403, "forbidden")
	ann.do("DELETE", path+"/"+mine.at("id").(string), nil).fails(404, "not_found")
	hers := ann.ok("POST", path, in("Hers", m{"personal": true})).at("id").(string)
	require.Len(t, names(ann), 2)
	require.Len(t, names(owner), 3)
	owner.do("PUT", path+"/"+hers, in("x", nil)).fails(404, "not_found")
	ann.do("PUT", path+"/"+hers, in("Hers", nil)).fails(403, "forbidden") // she may not share it
	ann.ok("PUT", path+"/"+hers, in("Still hers", m{"personal": true}))
	require.Contains(t, names(ann), "Still hers")

	owner.ok("PUT", path+"/"+ofShop, in("Of the lab", m{"project": lab}))
	owner.ok("DELETE", path+"/"+all.at("id").(string), nil)
	require.ElementsMatch(t, []any{"Mine", "Of the lab"}, names(owner))
	log := owner.ok("GET", "/orgs/acme/audit", nil).text
	require.Contains(t, log, "updateLogQuery")
	require.NotContains(t, log, "Mine", "nobody has to know about personal queries")
	require.NotContains(t, log, "Still hers")
}

// grown tells how much a counter has grown in the last hour, by the values of a label.
func grown(b *client, name, label string) map[string]float64 {
	b.h.t.Helper()
	res := b.ok("GET", "/orgs/acme/prom/api/v1/query?query="+url.QueryEscape(name+"[1h]")+"&time="+strconv.FormatInt(b.h.now().Unix()+1, 10), nil)
	out := map[string]float64{}
	for _, s := range res.at("data", "result").([]any) {
		points := s.(m)["values"].([]any)
		value := func(i int) float64 {
			v, err := strconv.ParseFloat(points[i].([]any)[1].(string), 64)
			require.NoError(b.h.t, err)
			return v
		}
		of, _ := s.(m)["metric"].(m)[label].(string)
		out[of] += value(len(points)-1) - value(0)
	}
	return out
}

// A metric made of new lines says the same as a count of these lines.
func TestMetricFromLogs(t *testing.T) {
	h, owner := ready(t)
	shop, lab := newProject(owner, "Shop"), newProject(owner, "Lab")
	_, key := newKey(owner, "shop", shop)
	_, other := newKey(owner, "lab", lab)
	const path = "/orgs/acme/logs/metrics"
	in := func(name, query string, change m) m {
		out := m{"name": name, "project": shop, "choice": m{"query": query}}
		for k, v := range change {
			out[k] = v
		}
		return out
	}
	made := owner.ok("POST", path, in("log_errors_total", "level:error | count by name, @user.id", nil))
	require.Equal(t, "counter", made.at("type"))
	require.Equal(t, []any{"name", "field_user_id"}, made.at("labels"))
	owner.ok("POST", path, in("log_bytes_total", "| sum(size)", nil))
	owner.ok("POST", path, in("log_seconds", "| p95(took) by path", nil))

	owner.do("POST", path, in("log_errors_total", "| count", nil)).fails(422, "validation_failed")
	owner.ok("POST", path, in("log_errors_total", "| count", m{"project": lab}))
	for _, name := range []string{"", "1st", "with space", "host_cpu", "log_lines_total", "up"} {
		owner.do("POST", path, in(name, "| count", nil)).fails(422, "validation_failed")
	}
	for query, text := range map[string]string{"error": "|", "| count every 5m": "every", "| count, max(x)": "max(x)", "| uniq(user)": "uniq(user)", "project:x | count": "project", "| top 5 path": "limit"} {
		require.Contains(t, owner.do("POST", path, in("other", query, nil)).fails(400, "bad_query").text, text)
	}
	require.Len(t, items(owner.ok("GET", path, nil)), 4)

	send := func(key, name string, lines ...string) {
		require.Equal(t, 200, h.otlpLogs(key, logData(h.now(), map[string]string{"service.name": name}, lines...)).code)
	}
	h.deps.Ingest.WriteCounts(t.Context())
	for range 5 {
		h.wait(15 * time.Second)
		send(key, "api", `error {"user.id":"7","size":"2KB","took":"100ms","path":"/a"}`, `error {"user.id":"8","size":100,"took":"2s","path":"/a"}`, "info nothing")
		send(key, "web", `error {"user.id":"7"}`, "error no user here")
		send(other, "api", "error of another project")
		h.deps.Ingest.WriteCounts(t.Context())
	}
	h.flushLogs()
	count := func(query string) map[string]float64 {
		out := map[string]float64{}
		for _, g := range owner.ok("POST", "/orgs/acme/logs/stats", h.around(m{"query": query, "project": []string{shop}})).at("groups").([]any) {
			by := ""
			if list := g.(m)["by"].([]any); len(list) > 0 {
				by = list[0].(string)
			}
			out[by] += g.(m)["values"].([]any)[0].([]any)[0].(float64)
		}
		return out
	}
	ofShop := `{project="` + shop + `"}`
	require.Equal(t, map[string]float64{"api": 10, "web": 5}, grown(owner, "log_errors_total"+ofShop, "name"))
	require.Equal(t, count("level:error | count by name, @user.id"), grown(owner, "log_errors_total"+ofShop, "name"))
	require.Equal(t, count("| sum(size)"), grown(owner, "log_bytes_total", ""))
	require.Equal(t, map[string]float64{"": 5}, grown(owner, `log_errors_total{project="`+lab+`"}`, ""))

	h.wait(time.Minute)
	h.deps.Ingest.WriteCounts(t.Context())
	res := owner.ok("GET", "/orgs/acme/prom/api/v1/query?query=log_seconds&time="+strconv.FormatInt(h.now().Unix(), 10), nil)
	require.Contains(t, res.text, `"path":"/a"`)
	require.Contains(t, res.text, `"2"`)
	require.Contains(t, owner.ok("GET", "/orgs/acme/prom/api/v1/metadata?metric=log_seconds", nil).text, `"unit":"seconds"`)

	// Rights are the ones of patterns.
	ann := invite(h, owner, "ann@example.com", newRole(owner, "Nobody", nil))
	owner.ok("POST", "/orgs/acme/projects/"+shop+"/members", m{"email": "ann@example.com", "role": "viewer"})
	require.Len(t, items(ann.ok("GET", path, nil)), 3)
	id := made.at("id").(string)
	ann.do("DELETE", path+"/"+id, nil).fails(403, "forbidden")
	ann.do("POST", path, in("x", "| count", nil)).fails(403, "forbidden")

	owner.ok("DELETE", path+"/"+id, nil)
	send(key, "api", `error {"user.id":"7"}`)
	h.wait(15 * time.Second)
	h.deps.Ingest.WriteCounts(t.Context())
	require.Equal(t, map[string]float64{"api": 10, "web": 5}, grown(owner, "log_errors_total"+ofShop, "name"), "the points stay and do not grow")
	require.Contains(t, owner.ok("GET", "/orgs/acme/audit", nil).text, "removeLogMetric")
}

func countRule(query string, change m) m {
	out := m{
		"name": "Slow", "project": nil, "kind": "count", "query": query, "op": ">", "threshold": 2, "forMs": 0, "severity": "critical", "summary": "", "labels": []m{}, "enabled": true,
		"log": m{"windowMs": 300_000, "name": []string{}},
	}
	for k, v := range change {
		out[k] = v
	}
	return out
}

func TestAlertOnCount(t *testing.T) {
	h, b := ready(t)
	noStarters(b)
	hook := newHook(t)
	b.hookFor(hook.URL)
	shop := newProject(b, "Shop")
	_, key := newKey(b, "shop", shop)
	send := func(lines ...string) {
		require.Equal(t, 200, h.otlpLogs(key, logData(h.now().Add(-time.Second), map[string]string{"service.name": "api"}, lines...)).code)
		h.flushLogs()
	}
	send(`info {"took":"3s","path":"/pay"}`, `info {"took":"100ms","path":"/home"}`)
	h.wait(20 * time.Minute)

	seen := b.ok("POST", "/orgs/acme/alert-rules/preview", m{"kind": "count", "query": "| p95(took) by path", "op": ">", "threshold": 2, "log": m{"windowMs": 300_000}})
	require.EqualValues(t, 1, seen.at("fired"))
	require.EqualValues(t, 300_000, seen.at("stepMs"))
	require.Equal(t, "seconds", seen.at("unit"))
	require.EqualValues(t, 0, seen.at("total"), "it is over")

	r := b.ok("POST", "/orgs/acme/alert-rules", countRule("| p95(took) by path", nil))
	require.Equal(t, "count", r.at("kind"))
	h.evaluate()
	require.Empty(t, own(b))
	h.wait(30 * time.Second)
	send(`info {"took":"3s","path":"/pay"}`, `info {"took":"100ms","path":"/home"}`)
	h.evaluate()
	list := own(b)
	require.Len(t, list, 1)
	require.InDelta(t, 3, list[0]["value"], 0)
	require.Equal(t, "/pay", list[0]["labels"].(m)["path"])
	page := b.ok("GET", "/orgs/acme/alerts/"+list[0]["id"].(string), nil)
	require.Equal(t, "count", page.at("kind"))
	require.NotNil(t, page.at("chart"))
	hook.mu.Lock()
	require.Len(t, hook.got, 1)
	link, err := url.Parse(hook.got[0].Alert.URL)
	hook.mu.Unlock()
	require.NoError(t, err)
	require.Equal(t, "/logs", link.Path)
	require.Equal(t, "| p95(took) by path", link.Query().Get("q"))

	send(`info {"took":"1s","path":"/pay"}`, `info {"took":"1s","path":"/home"}`)
	h.wait(5 * time.Minute)
	send(`info {"took":"1s","path":"/pay"}`)
	h.evaluate()
	require.Empty(t, own(b))

	// No lines at all is a reason too, and a rule of a project looks only there.
	b.ok("PUT", "/orgs/acme/alert-rules/"+r.at("id").(string), countRule("| count", m{"op": "<", "threshold": 1, "project": shop}))
	h.evaluate()
	require.Empty(t, own(b))
	h.wait(6 * time.Minute)
	h.evaluate()
	require.Len(t, own(b), 1)
	send("info again")
	h.wait(2 * time.Second)
	h.evaluate()
	require.Empty(t, own(b))

	for query, text := range map[string]string{"error": "|", "| count every 5m": "every", "| count, max(x)": "max(x)", "| top 5 path": "limit"} {
		require.Contains(t, b.do("POST", "/orgs/acme/alert-rules", countRule(query, nil)).fails(400, "bad_query").text, text)
	}
	b.do("POST", "/orgs/acme/alert-rules", countRule("| count", m{"op": ""})).fails(422, "validation_failed")
	b.do("POST", "/orgs/acme/alert-rules", countRule("| count", m{"log": m{"windowMs": 1}})).fails(422, "validation_failed")
}
