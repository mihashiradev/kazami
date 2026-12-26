package httpapi

import (
	"context"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mihashiradev/kazami/pkg/agentproto"
)

func checkInput(change m) m {
	out := m{"name": "Shop", "kind": "http", "target": "https://shop.example.com", "project": nil, "options": m{}}
	for k, v := range change {
		out[k] = v
	}
	return out
}

// runChecks makes the checks of the hub in the background.
func (h *hub) runChecks() {
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = h.deps.Checks.Run(ctx) }()
	h.t.Cleanup(func() { stop(); <-done })
}

func (b *client) checkState(id, state string) m {
	b.h.t.Helper()
	var c m
	require.Eventually(b.h.t, func() bool {
		c = b.ok("GET", "/orgs/acme/checks/"+id, nil).json()
		return c["state"] == state
	}, 10*time.Second, 20*time.Millisecond, "%s: %v", state, c)
	return c
}

func TestHubChecks(t *testing.T) {
	h, b := ready(t)
	h.runChecks()
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/broken" {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	t.Cleanup(site.Close)

	good := b.ok("POST", "/orgs/acme/checks", checkInput(m{"target": site.URL}))
	require.Contains(t, []any{"new", "up"}, good.at("state"), "it is asked at once, so the answer may be here already")
	bad := b.ok("POST", "/orgs/acme/checks", checkInput(m{"name": "Broken", "target": site.URL + "/broken"}))
	up := b.checkState(good.at("id").(string), "up")
	require.EqualValues(t, 200, up["status"])
	require.Positive(t, up["ms"])
	require.Len(t, up["days"], 1)
	require.Empty(t, up["incidents"])
	down := b.checkState(bad.at("id").(string), "down")
	require.Equal(t, []any{"http", "503"}, []any{down["code"], down["detail"]})
	require.Len(t, down["incidents"], 1)

	// The alert does not wait for the next round of the rules.
	require.Eventually(t, func() bool {
		for _, a := range items(b.ok("GET", "/orgs/acme/alerts", nil)) {
			if ls, _ := a["labels"].(m); ls["check"] == "Broken" && a["state"] == "firing" {
				return ls["alertname"] == "Адреса не відповідає" && ls["kz_check"] == nil
			}
		}
		return false
	}, 10*time.Second, 50*time.Millisecond)
	require.Equal(t, map[string]string{"Shop": "1", "Broken": "0"}, values(b, "probe_success", "check"))
	require.Len(t, values(b, `probe_http_duration_seconds{check="Shop"}`, "phase"), 5)

	// A pause ends the alert, and nothing is asked.
	paused := checkInput(m{"name": "Broken", "target": site.URL + "/broken", "paused": true})
	require.Equal(t, "paused", b.ok("PUT", "/orgs/acme/checks/"+bad.at("id").(string), paused, "If-Match", "1").at("state"))
	b.do("PUT", "/orgs/acme/checks/"+bad.at("id").(string), paused, "If-Match", "1").fails(412, "version_mismatch")
	require.Eventually(t, func() bool {
		return maps.Equal(map[string]string{"Shop": "1"}, values(b, "probe_success", "check"))
	}, 5*time.Second, 20*time.Millisecond, "the end of the series is a moment later than its last point")
	incidents := b.ok("GET", "/orgs/acme/checks/"+bad.at("id").(string), nil).at("incidents").([]any)
	require.NotNil(t, incidents[0].(m)["endedAt"])

	b.ok("DELETE", "/orgs/acme/checks/"+good.at("id").(string), nil)
	require.Eventually(t, func() bool { return len(values(b, "probe_success", "check")) == 0 }, 5*time.Second, 50*time.Millisecond)
	b.do("GET", "/orgs/acme/checks/"+good.at("id").(string), nil).fails(404, "not_found")

	// The form asks once and saves nothing.
	try := b.ok("POST", "/orgs/acme/checks/try", checkInput(m{"name": "", "target": site.URL}))
	require.Equal(t, true, try.at("ok"))
	require.Equal(t, "http", b.ok("POST", "/orgs/acme/checks/try", checkInput(m{"target": site.URL + "/broken"})).at("code"))
	require.Len(t, items(b.ok("GET", "/orgs/acme/checks", nil)), 1)
}

func TestCheckForm(t *testing.T) {
	h, b := ready(t)
	for field, in := range map[string]m{
		"name":           {"name": " "},
		"target":         {"target": "ftp://x"},
		"kind":           {"kind": "smtp"},
		"options.status": {"options": m{"status": "ok"}},
		"options.record": {"kind": "dns", "target": "example.com", "options": m{"record": "SOA"}},
		"intervalS":      {"intervalS": 600},
		"project":        {"project": "nothing"},
		"host":           {"host": "nobody"},
	} {
		res := b.do("POST", "/orgs/acme/checks", checkInput(in))
		require.Contains(t, []int{422, 403}, res.code, "%s: %s", field, res.text)
		if res.code == 422 {
			require.Contains(t, res.at("error", "fields"), field, res.text)
		}
	}
	require.Equal(t, "https://shop.example.com", b.ok("POST", "/orgs/acme/checks", checkInput(m{"target": "shop.example.com"})).at("target"))
	require.Contains(t, b.do("POST", "/orgs/acme/checks", checkInput(nil)).fails(422, "validation_failed").at("error", "fields"), "name")

	// Hosts whose owner has forbidden it, or whose agent is too old, are not offered.
	_, key := newAgentKey(b, "agent", nil)
	h.reported(key, &agentproto.Report{HostId: "h1", Hostname: "old"})
	h.reported(key, &agentproto.Report{HostId: "h2", Hostname: "shut", Agent: &agentproto.AgentInfo{Checks: agentproto.ChecksOff}})
	require.Equal(t, "off", hostList(b)["shut"]["checks"])
	for _, host := range []string{"old", "shut"} {
		b.do("POST", "/orgs/acme/checks", checkInput(m{"name": host, "host": host})).fails(422, "validation_failed")
	}
}

func TestAgentChecks(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	_, key := newAgentKey(b, "agent", shop)
	report := func(results ...*agentproto.CheckResult) []*agentproto.CheckTarget {
		return h.reported(key, &agentproto.Report{HostId: "h1", Hostname: "web", Agent: &agentproto.AgentInfo{Checks: agentproto.ChecksOn}, Checks: results}).GetConfig().GetChecks()
	}
	require.Empty(t, report())
	id := b.ok("POST", "/orgs/acme/checks", checkInput(m{"name": "Admin", "kind": "tcp", "target": "10.0.0.5:443", "host": "web", "project": shop, "options": m{"tls": true}})).at("id").(string)
	list := report()
	require.Len(t, list, 1)
	require.Equal(t, []any{id, "tcp", "10.0.0.5:443", uint32(30), true}, []any{list[0].GetId(), list[0].GetKind(), list[0].GetTarget(), list[0].GetIntervalS(), list[0].GetTls()})

	version := list[0].GetVersion()
	from, to := h.now().Add(-80*24*time.Hour), h.now().Add(10*24*time.Hour)
	result := func(ago time.Duration, code, detail string) *agentproto.CheckResult {
		r := &agentproto.CheckResult{Id: id, Version: version, AtMs: h.now().Add(-ago).UnixMilli(), TookUs: 25_000, Code: code, Detail: detail}
		if code == "" {
			r.CertFromMs, r.CertToMs = from.UnixMilli(), to.UnixMilli()
		}
		return r
	}
	first := []*agentproto.CheckResult{result(90*time.Second, "", ""), result(60*time.Second, "timeout", ""), result(30*time.Second, "refused", "<b>"), result(0, "", "")}
	report(append(first, &agentproto.CheckResult{Id: "stranger", Version: 1, AtMs: h.now().UnixMilli()})...)
	c := b.checkState(id, "up")
	require.Equal(t, "web", c["host"])
	require.EqualValues(t, 25, c["ms"])
	require.Len(t, c["incidents"], 1)
	incident := c["incidents"].([]any)[0].(m)
	require.Equal(t, "timeout", incident["code"])
	require.NotNil(t, incident["endedAt"])
	require.NotNil(t, c["cert"])
	total := func() (good, all float64) {
		for _, d := range b.ok("GET", "/orgs/acme/checks/"+id, nil).at("days").([]any) {
			good, all = good+d.(m)["good"].(float64), all+d.(m)["total"].(float64)
		}
		return good, all
	}
	good, all := total()
	require.Equal(t, []float64{2, 4}, []float64{good, all})
	report(first...) // the answer of the hub was lost
	good, all = total()
	require.Equal(t, []float64{2, 4}, []float64{good, all})

	// Ten days are left of ninety, and that is an alert.
	alert := func(name string) (out m) {
		for _, a := range items(b.ok("GET", "/orgs/acme/alerts", nil)) {
			if ls, _ := a["labels"].(m); ls["check"] == "Admin" && ls["alertname"] == name && a["state"] == "firing" {
				out = a
			}
		}
		return out
	}
	h.evaluate()
	require.NotNil(t, alert("Сертифікат скоро закінчиться"))
	require.Equal(t, shop, alert("Сертифікат скоро закінчиться")["labels"].(m)["project"])
	require.Nil(t, alert("Адреса не відповідає"))
	h.wait(30 * time.Second)
	report(result(0, "timeout", ""))
	require.Eventually(t, func() bool { return alert("Адреса не відповідає") != nil }, 5*time.Second, 50*time.Millisecond)
	h.evaluate()
	require.NotNil(t, alert("Сертифікат скоро закінчиться"), "the certificate of a site that is down still ends")

	// A silent agent knows nothing about the address.
	h.wait(10 * time.Minute)
	require.NoError(t, h.deps.Hosts.Check(t.Context(), true))
	c = b.ok("GET", "/orgs/acme/checks/"+id, nil).json()
	require.Equal(t, []any{"unknown", "host_silent"}, []any{c["state"], c["problem"]})

	// Results of the address before the change are not taken for those of the new one.
	b.ok("PUT", "/orgs/acme/checks/"+id, checkInput(m{"name": "Admin", "kind": "tcp", "target": "10.0.0.6:443", "host": "web", "project": shop}))
	list = report(result(0, "", ""))
	require.Equal(t, "10.0.0.6:443", list[0].GetTarget())
	require.Equal(t, "new", b.ok("GET", "/orgs/acme/checks/"+id, nil).at("state"))

	// People see the checks of their projects and need the right on sources to change them.
	blog := newProject(b, "Blog")
	member := invite(h, b, "ed@example.com", newRole(b, "Nobody", nil))
	member.do("GET", "/orgs/acme/checks", nil).fails(403, "forbidden")
	b.ok("POST", "/orgs/acme/projects/"+blog+"/members", m{"email": "ed@example.com", "role": "admin"})
	require.Empty(t, items(member.ok("GET", "/orgs/acme/checks", nil)))
	member.do("GET", "/orgs/acme/checks/"+id, nil).fails(404, "not_found")
	member.do("POST", "/orgs/acme/checks", checkInput(m{"project": blog, "host": "web"})).fails(403, "forbidden")
	member.do("POST", "/orgs/acme/checks", checkInput(nil)).fails(403, "forbidden")
	member.ok("POST", "/orgs/acme/checks", checkInput(m{"project": blog}))
	member.do("GET", "/orgs/acme/status-pages", nil).fails(403, "forbidden")

	// Checks outlive their project.
	b.ok("DELETE", "/orgs/acme/projects/"+blog, m{"name": "Blog"})
	require.Len(t, items(b.ok("GET", "/orgs/acme/checks", nil)), 2)
}

// ruleNames are the names of the rules that people see.
func ruleNames(b *client) (out []string) {
	for _, r := range items(b.ok("GET", "/orgs/acme/alert-rules", nil)) {
		out = append(out, r["name"].(string))
	}
	return out
}

func TestChecksOff(t *testing.T) {
	h, b := ready(t)
	h.runChecks()
	k := newHook(t)
	b.hookFor(k.URL)
	var asked atomic.Int64
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(site.Close)

	_, key := newAgentKey(b, "agent", nil)
	report := func(results ...*agentproto.CheckResult) []*agentproto.CheckTarget {
		return h.reported(key, &agentproto.Report{HostId: "h1", Hostname: "web", Agent: &agentproto.AgentInfo{Checks: agentproto.ChecksOn}, Checks: results}).GetConfig().GetChecks()
	}
	report()
	id := b.ok("POST", "/orgs/acme/checks", checkInput(m{"target": site.URL})).at("id").(string)
	mine := b.ok("POST", "/orgs/acme/checks", checkInput(m{"name": "Admin", "kind": "tcp", "target": "10.0.0.5:443", "host": "web"})).at("id").(string)
	b.ok("POST", "/orgs/acme/status-pages", m{"slug": "shop", "title": "Shop", "enabled": true, "checks": []m{{"id": id, "name": "Website"}}})
	require.Len(t, report(), 1)
	// People may have rules of their own about checks.
	b.ok("POST", "/orgs/acme/alert-rules", ruleInput(m{"name": "Own", "query": "probe_success", "op": "==", "threshold": 0, "forMs": 0}))
	b.checkState(id, "down")
	var told []string
	require.Eventually(t, func() bool {
		h.evaluate()
		told = append(told, k.take()...)
		return len(told) == 2
	}, 5*time.Second, 20*time.Millisecond)
	require.Len(t, items(b.ok("GET", "/orgs/acme/alerts", nil)), 2)
	require.Contains(t, ruleNames(b), "Адреса не відповідає")
	require.Contains(t, b.ok("GET", "/orgs/acme/search?q=Shop", nil).text, id)
	state := b.ok("GET", "/instance/status", nil)
	require.Equal(t, []any{true, 2.0, 1.0}, []any{state.at("checks"), state.at("checksWorking"), state.at("statusPages")})
	b.ok("GET", "/status/shop", nil)

	b.ok("PATCH", "/instance/modules", m{"checks": false}, "Accept-Language", "uk")
	require.Equal(t, false, b.ok("GET", "/me", nil).at("org", "checks"))
	require.Empty(t, items(b.ok("GET", "/orgs/acme/alerts", nil)))
	require.NotContains(t, ruleNames(b), "Адреса не відповідає")
	require.Contains(t, ruleNames(b), "Own")
	require.NotContains(t, b.ok("GET", "/orgs/acme/search?q=Shop", nil).text, id)
	h.client().do("GET", "/status/shop", nil).fails(503, "checks_off")
	h.client().do("GET", "/status/nothing", nil).fails(404, "not_found")
	b.do("POST", "/orgs/acme/checks", checkInput(m{"name": "New"})).fails(409, "checks_off")
	b.do("POST", "/orgs/acme/checks/try", checkInput(m{"target": site.URL})).fails(409, "checks_off")
	b.do("PUT", "/orgs/acme/alert-rules/templates", m{"project": nil, "templates": []string{"check/down"}, "enabled": true}).fails(409, "checks_off")

	// Nobody asks, and what an agent has not known about yet changes nothing.
	require.Empty(t, report(&agentproto.CheckResult{Id: mine, Version: 1, AtMs: h.now().UnixMilli(), TookUs: 100}))
	require.Eventually(t, func() bool { return len(values(b, "probe_success", "check")) == 0 }, 5*time.Second, 20*time.Millisecond)
	before := asked.Load()
	h.wait(time.Minute)
	time.Sleep(300 * time.Millisecond)
	require.Equal(t, before, asked.Load())
	for range 6 {
		h.evaluate()
	}
	require.Empty(t, k.take(), "nobody is told that the site is well again")
	events := items(b.ok("GET", "/orgs/acme/alert-events", nil))
	for _, e := range events[:2] {
		require.Equal(t, []any{"resolved", "Перевірки вимкнено на цьому хабі"}, []any{e["kind"], e["note"]})
	}
	c := b.ok("GET", "/orgs/acme/checks/"+id, nil)
	require.Equal(t, "paused", c.at("state"))
	require.Len(t, c.at("days"), 1, "the history stays")
	require.NotNil(t, c.at("incidents").([]any)[0].(m)["endedAt"])

	b.ok("PATCH", "/instance/modules", m{"checks": true})
	require.Contains(t, ruleNames(b), "Адреса не відповідає")
	b.checkState(id, "down")
	require.Len(t, b.ok("GET", "/orgs/acme/checks/"+id, nil).at("incidents"), 2, "the pause is not a part of an incident")
	require.Len(t, report(), 1)
	require.Eventually(t, func() bool {
		h.evaluate()
		return len(items(b.ok("GET", "/orgs/acme/alerts", nil))) == 2
	}, 5*time.Second, 20*time.Millisecond)
	h.client().ok("GET", "/status/shop", nil)
}

func TestStatusPage(t *testing.T) {
	h, b := ready(t)
	_, key := newAgentKey(b, "agent", nil)
	info := &agentproto.AgentInfo{Checks: agentproto.ChecksOn}
	h.reported(key, &agentproto.Report{HostId: "h1", Hostname: "secret-host", Agent: info})
	id := b.ok("POST", "/orgs/acme/checks", checkInput(m{"name": "internal-api", "target": "http://10.0.0.5/private", "host": "secret-host"})).at("id").(string)
	at := h.now()
	h.reported(key, &agentproto.Report{HostId: "h1", Hostname: "secret-host", Agent: info, Checks: []*agentproto.CheckResult{
		{Id: id, Version: 1, AtMs: at.Add(-time.Minute).UnixMilli(), TookUs: 1000}, {Id: id, Version: 1, AtMs: at.UnixMilli(), Code: "http", Detail: "502", Status: 502},
	}})

	page := func(change m) m {
		out := m{"slug": "shop", "title": "Shop", "text": "We are here", "enabled": true, "checks": []m{{"id": id, "name": "Website"}}}
		for k, v := range change {
			out[k] = v
		}
		return out
	}
	stranger := h.client()
	stranger.do("GET", "/status/shop", nil).fails(404, "not_found")
	pageID := b.ok("POST", "/orgs/acme/status-pages", page(nil)).at("id").(string)
	res := stranger.ok("GET", "/status/shop", nil)
	checks := res.at("checks").([]any)
	require.Len(t, checks, 1)
	one := checks[0].(m)
	require.Equal(t, []any{"Website", "down"}, []any{one["name"], one["state"]})
	require.EqualValues(t, 50, one["uptime"])
	require.Len(t, res.at("incidents"), 1)
	for _, secret := range []string{"internal-api", "10.0.0.5", "private", "secret-host", "502", "http", id, pageID, "acme", "Acme"} {
		require.NotContains(t, res.text, secret)
	}

	b.do("POST", "/orgs/acme/status-pages", page(nil)).fails(422, "validation_failed")
	b.do("POST", "/orgs/acme/status-pages", page(m{"slug": "A b"})).fails(422, "validation_failed")
	b.do("POST", "/orgs/acme/status-pages", page(m{"slug": "two", "checks": []m{{"id": "x", "name": "x"}}})).fails(422, "validation_failed")
	b.ok("PUT", "/orgs/acme/status-pages/"+pageID, page(m{"title": "New", "slug": "new"}))
	stranger.do("GET", "/status/shop", nil).fails(404, "not_found")
	require.Equal(t, "New", stranger.ok("GET", "/status/new", nil).at("title"))
	b.ok("PUT", "/orgs/acme/status-pages/"+pageID, page(m{"enabled": false}))
	stranger.do("GET", "/status/shop", nil).fails(404, "not_found")

	b.ok("DELETE", "/orgs/acme/checks/"+id, nil)
	require.Empty(t, items(b.ok("GET", "/orgs/acme/status-pages", nil))[0]["checks"])
	b.ok("DELETE", "/orgs/acme/status-pages/"+pageID, nil)
	require.False(t, strings.Contains(b.ok("GET", "/orgs/acme/status-pages", nil).text, "shop"))
}
