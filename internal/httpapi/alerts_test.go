package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/prometheus/prompb"
	"github.com/stretchr/testify/require"

	send "github.com/mihashiradev/kazami/internal/notify"
	"github.com/mihashiradev/kazami/internal/service/alerts"
	"github.com/mihashiradev/kazami/internal/service/notify"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// restartAlerts replaces the services of alerts by new ones, which know only what is in the database.
func (h *hub) restartAlerts() {
	h.t.Helper()
	h.jobs.Wait()
	sender := h.deps.Notify.Sender
	h.deps.Notify = notify.New(h.deps.Core, h.deps.Live)
	h.deps.Notify.Sender = sender
	h.deps.Alerts = alerts.New(h.deps.Core, alerts.Options{
		Telemetry: h.deps.Telemetry, Notify: h.deps.Notify, Bus: h.deps.Live, Registry: prometheus.NewRegistry(), Dir: filepath.Dir(h.path), Disk: h.disk, Refusals: h.deps.Ingest.Refusals, Lines: h.deps.Ingest.Watch,
	})
	require.NoError(h.t, h.deps.Alerts.Load(context.Background()))
	h.h = New(h.deps)
}

// evaluate does what the hub does every few seconds: rules, messages, queue.
func (h *hub) evaluate() {
	h.t.Helper()
	h.jobs.Wait() // new rules are checked in the background
	require.NoError(h.t, h.deps.Alerts.EvaluateAll(context.Background()))
	require.NoError(h.t, h.deps.Alerts.CountAll(context.Background()))
	h.sendDue()
}

func (h *hub) sendDue() {
	h.t.Helper()
	h.deps.Notify.PlanAll(context.Background())
	var wg sync.WaitGroup
	require.NoError(h.t, h.deps.Notify.SendDue(context.Background(), &wg))
	wg.Wait()
}

// hook is a service that gets webhooks.
type hook struct {
	*httptest.Server
	mu   sync.Mutex
	code int
	got  []send.HookBody
}

func newHook(t *testing.T) *hook {
	t.Helper()
	k := &hook{code: 200}
	k.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body send.HookBody
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		k.mu.Lock()
		defer k.mu.Unlock()
		if k.code == 200 {
			k.got = append(k.got, body)
		}
		w.WriteHeader(k.code)
	}))
	t.Cleanup(k.Close)
	return k
}

func (k *hook) answer(code int) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.code = code
}

// take returns the kinds and alerts of new messages.
func (k *hook) take() []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	out := []string{}
	for _, b := range k.got {
		out = append(out, b.Kind+" "+b.Alert.Labels["host"])
	}
	k.got = nil
	return out
}

func channelInput(url string) m {
	return m{"type": "webhook", "name": "Hook", "config": m{"url": url}, "secret": "shared-secret", "enabled": true, "sendResolved": true, "lang": "en"}
}

// hookFor adds a channel with a webhook and sends everything there.
func (b *client) hookFor(url string) (id string) {
	b.h.t.Helper()
	id = b.ok("POST", "/orgs/acme/channels", channelInput(url)).at("id").(string)
	b.ok("PUT", "/orgs/acme/routes/default", routeInput(id))
	return id
}

func routeInput(channels ...string) m {
	return m{"name": "", "matchers": []m{}, "channels": channels, "continue": false, "groupBy": []string{"alertname"}, "waitMs": 0, "repeatMs": 3_600_000, "enabled": true}
}

func ruleInput(change m) m {
	in := m{
		"name": "Load", "project": nil, "query": "load", "op": ">", "threshold": 90, "forMs": 60_000, "severity": "warning", "summary": "{{host}}: {{value}}",
		"labels": []m{{"key": "team", "value": "ops"}}, "enabled": true,
	}
	for k, v := range change {
		in[k] = v
	}
	return in
}

// noStarters deletes the starter rules, so that they do not get in the way.
func noStarters(b *client) {
	b.h.t.Helper()
	for _, r := range items(b.ok("GET", "/orgs/acme/alert-rules", nil)) {
		if r["builtIn"] == false {
			b.ok("DELETE", "/orgs/acme/alert-rules/"+r["id"].(string), nil)
		}
	}
}

// own lists the alerts that are not about the hub itself.
func own(b *client) []m {
	b.h.t.Helper()
	out := []m{}
	for _, a := range items(b.ok("GET", "/orgs/acme/alerts", nil)) {
		if !strings.HasPrefix(a["rule"].(string), "hub-") {
			out = append(out, a)
		}
	}
	return out
}

func onlyHost(list []string, host string) []string {
	out := []string{}
	for _, one := range list {
		if strings.HasSuffix(one, " "+host) {
			out = append(out, one)
		}
	}
	return out
}

// The whole way of an alert: load on a host, pending, firing, a message, a restart, an acknowledgement, a
// silence, the end.
func TestAlertFromStartToEnd(t *testing.T) {
	h, b := ready(t)
	noStarters(b)
	hook := newHook(t)
	b.hookFor(hook.URL)
	_, key := newKey(b, "all", nil)
	step := func(v float64) {
		h.wait(30 * time.Second)
		h.write(key, sample(h.now(), v, "__name__", "load", "host", "web"))
		h.evaluate()
	}
	step(10)
	rule := b.ok("POST", "/orgs/acme/alert-rules", ruleInput(nil)).at("id").(string)
	step(50)
	require.Empty(t, own(b))

	step(95)
	list := own(b)
	require.Len(t, list, 1)
	require.Equal(t, "pending", list[0]["status"])
	require.Equal(t, m{"host": "web", "team": "ops", "alertname": "Load", "severity": "warning"}, list[0]["labels"])
	require.Empty(t, onlyHost(hook.take(), "web"))
	step(96)
	step(97)
	list = own(b)
	require.Equal(t, "firing", list[0]["status"])
	require.InDelta(t, 97, list[0]["value"], 0)
	id := list[0]["id"].(string)
	require.Equal(t, []string{"fired web"}, onlyHost(hook.take(), "web"))

	h.restartAlerts()
	h.evaluate()
	step(98)
	require.Equal(t, id, own(b)[0]["id"])
	require.Equal(t, "firing", own(b)[0]["state"])
	require.Empty(t, onlyHost(hook.take(), "web"), "a restart must not tell the same again")

	h.wait(time.Hour)
	step(98)
	require.Equal(t, []string{"repeated web"}, onlyHost(hook.take(), "web"))
	b.login(ownerEmail, ownerPassword) // the session has been idle for an hour

	b.ok("POST", "/orgs/acme/alerts/"+id+"/ack", m{"note": "looking"})
	require.Equal(t, "acked", own(b)[0]["status"])
	require.Equal(t, "looking", own(b)[0]["ack"].(m)["note"])
	h.restartAlerts()
	h.wait(time.Hour)
	step(98)
	b.login(ownerEmail, ownerPassword)
	require.Equal(t, "acked", own(b)[0]["status"], "it is remembered")
	require.Empty(t, onlyHost(hook.take(), "web"), "somebody works on it")

	now := h.now()
	silence := b.ok("POST", "/orgs/acme/silences", m{
		"matchers": []m{{"label": "host", "op": "=", "value": "web"}}, "startsAt": now, "endsAt": now.Add(time.Hour), "comment": "works",
	}).at("id").(string)
	require.Equal(t, "silenced", own(b)[0]["status"])
	require.Equal(t, silence, own(b)[0]["silence"])
	b.ok("DELETE", "/orgs/acme/silences/"+silence, nil)
	require.Equal(t, "acked", own(b)[0]["status"])
	require.Len(t, items(b.ok("GET", "/orgs/acme/silences", nil)), 1, "it stays in the list as an old one")
	h.wait(time.Second)
	b.ok("DELETE", "/orgs/acme/silences/"+silence, nil)
	require.Empty(t, items(b.ok("GET", "/orgs/acme/silences", nil)))

	d := b.ok("GET", "/orgs/acme/alerts/"+id, nil)
	require.Equal(t, "load", d.at("query"))
	require.NotNil(t, d.at("chart"))
	step(20)
	require.Empty(t, own(b))
	require.Equal(t, []string{"resolved web"}, onlyHost(hook.take(), "web"))

	var kinds []string
	for _, e := range items(b.ok("GET", "/orgs/acme/alert-events", nil)) {
		if e["rule"] == rule || e["alert"] == "" {
			kinds = append(kinds, e["kind"].(string))
		}
	}
	require.Equal(t, []string{"resolved", "unsilenced", "silenced", "acked", "fired"}, kinds)
	page := b.ok("GET", "/orgs/acme/alert-events?limit=1", nil)
	require.Equal(t, "resolved", items(page)[0]["kind"])
	require.Equal(t, "unsilenced", items(b.ok("GET", "/orgs/acme/alert-events?limit=1&cursor="+page.at("nextCursor").(string), nil))[0]["kind"])
	b.do("GET", "/orgs/acme/alerts/"+id, nil).fails(404, "not_found")
	require.Len(t, items(b.ok("GET", "/orgs/acme/alert-events?who=people", nil)), 3)
	require.Empty(t, items(b.ok("GET", "/orgs/acme/alert-events?project=shop", nil)))
	require.Len(t, items(b.ok("GET", "/orgs/acme/deliveries?alert="+id, nil)), 3, "fired, repeated, resolved")
	require.Empty(t, items(b.ok("GET", "/orgs/acme/deliveries?alert=other", nil)))
}

func TestSilencedAlertIsNotSent(t *testing.T) {
	h, b := ready(t)
	noStarters(b)
	hook := newHook(t)
	channel := b.hookFor(hook.URL)
	_, key := newKey(b, "all", nil)
	now := h.now()
	b.ok("POST", "/orgs/acme/silences", m{"matchers": []m{{"label": "host", "op": "=~", "value": "w.*"}}, "startsAt": now, "endsAt": now.Add(10 * time.Minute), "comment": "works"})
	h.write(key, sample(h.now(), 95, "__name__", "load", "host", "web"), sample(h.now(), 95, "__name__", "load", "host", "db"))
	b.ok("POST", "/orgs/acme/alert-rules", ruleInput(m{"forMs": 0}))
	h.evaluate()
	got := hook.take()
	require.Contains(t, got, "fired db")
	require.NotContains(t, got, "fired web")
	logged := items(b.ok("GET", "/orgs/acme/deliveries?channel="+channel+"&status=silenced", nil))
	require.Len(t, logged, 1, "it is written once")
	require.Equal(t, "web", logged[0]["alerts"].([]any)[0].(m)["labels"].(m)["host"])

	h.wait(11 * time.Minute)
	h.write(key, sample(h.now(), 95, "__name__", "load", "host", "web"), sample(h.now(), 95, "__name__", "load", "host", "db"))
	h.evaluate()
	require.Contains(t, hook.take(), "fired web", "the silence is over and the trouble is not")
}

func TestQueueTriesAgain(t *testing.T) {
	h, b := ready(t)
	noStarters(b)
	hook := newHook(t)
	hook.answer(503)
	channel := b.hookFor(hook.URL)
	_, key := newKey(b, "all", nil)
	put := func(v float64) { h.write(key, sample(h.now(), v, "__name__", "load", "host", "web")) }
	put(95)
	b.ok("POST", "/orgs/acme/alert-rules", ruleInput(m{"forMs": 0}))
	h.evaluate()
	log := func(status string) []m {
		return items(b.ok("GET", "/orgs/acme/deliveries?channel="+channel+"&status="+status, nil))
	}
	require.Len(t, log("queued"), 1)
	require.Contains(t, log("queued")[0]["error"], "503")
	require.Contains(t, find(t, items(b.ok("GET", "/orgs/acme/channels", nil)), "id", channel)["lastError"], "503")

	h.wait(time.Minute)
	put(1)
	hook.answer(200)
	h.restartAlerts()
	h.evaluate() // the queue is in the database
	for range 5 {
		h.wait(2 * time.Second)
		h.sendDue()
	}
	require.Equal(t, []string{"fired web", "resolved web"}, onlyHost(hook.take(), "web"), "in the order of events")
	require.Empty(t, log("queued"))
	require.Empty(t, find(t, items(b.ok("GET", "/orgs/acme/channels", nil)), "id", channel)["lastError"])

	hook.answer(400)
	put(95)
	h.evaluate()
	h.wait(2 * time.Second)
	h.sendDue()
	require.Len(t, log("error"), 1, "there is no use to repeat a wrong request")
}

func TestRules(t *testing.T) {
	h, b := ready(t)
	list := items(b.ok("GET", "/orgs/acme/alert-rules", nil))
	starters := 0
	for _, r := range list {
		if r["builtIn"] == false {
			starters++
			b.ok("PUT", "/orgs/acme/alert-rules/"+r["id"].(string), ruleInput(m{"name": r["name"], "query": r["query"], "op": r["op"], "threshold": r["threshold"], "enabled": false}))
		} else {
			b.do("DELETE", "/orgs/acme/alert-rules/"+r["id"].(string), nil).fails(404, "not_found")
		}
	}
	require.Equal(t, 9, starters)
	require.Len(t, list, 15)

	bad := func(change m, field string) {
		t.Helper()
		require.Contains(t, b.do("POST", "/orgs/acme/alert-rules", ruleInput(change)).fails(422, "validation_failed").at("error", "fields"), field)
	}
	bad(m{"name": " "}, "name")
	bad(m{"op": "~"}, "op")
	bad(m{"severity": "awful"}, "severity")
	bad(m{"labels": []m{{"key": "severity", "value": "x"}}}, "labels")
	bad(m{"project": "nope"}, "project")
	require.GreaterOrEqual(t, b.do("POST", "/orgs/acme/alert-rules", ruleInput(m{"query": "sum("})).code, 400)

	one := b.ok("POST", "/orgs/acme/alert-rules", ruleInput(nil))
	at := "/orgs/acme/alert-rules/" + one.at("id").(string)
	require.InDelta(t, 2, b.ok("PUT", at, ruleInput(m{"threshold": 80}), "If-Match", "1").at("version"), 0)
	b.do("PUT", at, ruleInput(nil), "If-Match", "1").fails(412, "version_mismatch")

	hook := newHook(t)
	b.hookFor(hook.URL)
	_, key := newKey(b, "all", nil)
	h.write(key, sample(h.now(), 95, "__name__", "load", "host", "web"))
	b.ok("PUT", at, ruleInput(m{"forMs": 0}))
	h.evaluate()
	require.Len(t, own(b), 1)
	require.Equal(t, []string{"fired web"}, onlyHost(hook.take(), "web"))
	b.ok("PUT", at, ruleInput(m{"forMs": 0, "enabled": false}))
	require.Empty(t, own(b))
	h.wait(2 * time.Minute)
	h.evaluate()
	require.Empty(t, onlyHost(hook.take(), "web"), "nobody is told that the trouble is over")

	p := b.ok("POST", "/orgs/acme/alert-rules/preview", m{"query": "load", "op": ">", "threshold": 90, "forMs": 0})
	require.InDelta(t, 1, p.at("total"), 0)
	require.Len(t, p.at("series"), 1)
	b.do("POST", "/orgs/acme/alert-rules/preview", m{"query": "load", "op": "?", "threshold": 90, "forMs": 0}).fails(422, "validation_failed")
}

func TestProjectRightsOnAlerts(t *testing.T) {
	h, b := ready(t)
	noStarters(b)
	shop, blog := newProject(b, "Shop"), newProject(b, "Blog")
	ed := invite(h, b, "ed@example.com", newRole(b, "Nobody", nil))
	b.ok("POST", "/orgs/acme/projects/"+shop+"/members", m{"email": "ed@example.com", "role": "admin"})
	for _, p := range []string{shop, blog} {
		_, key := newKey(b, p, p)
		h.write(key, sample(h.now(), 95, "__name__", "load", "host", p))
	}
	b.ok("POST", "/orgs/acme/alert-rules", ruleInput(m{"forMs": 0}))
	h.evaluate()
	require.Len(t, own(b), 2)
	list := own(ed)
	require.Len(t, list, 1, "other projects are not visible")
	require.Equal(t, shop, list[0]["project"])
	foreign := find(t, own(b), "project", blog)["id"].(string)
	ed.do("GET", "/orgs/acme/alerts/"+foreign, nil).fails(404, "not_found")
	ed.do("POST", "/orgs/acme/alerts/"+foreign+"/ack", m{}).fails(404, "not_found")
	require.Empty(t, items(ed.ok("GET", "/orgs/acme/alert-rules", nil)), "the rules of the organization are not theirs")
	for _, e := range items(ed.ok("GET", "/orgs/acme/alert-events", nil)) {
		require.Equal(t, shop, e["project"])
	}

	ed.do("POST", "/orgs/acme/alert-rules", ruleInput(nil)).fails(403, "forbidden")
	ed.do("POST", "/orgs/acme/alert-rules", ruleInput(m{"project": blog})).fails(403, "forbidden")
	ed.ok("POST", "/orgs/acme/alert-rules", ruleInput(m{"name": "Mine", "project": shop, "forMs": 0}))
	h.evaluate()
	mine := find(t, own(b), "name", "Mine")
	require.Equal(t, shop, mine["labels"].(m)["host"], "a rule of a project sees only its data")

	quiet := func(ms ...m) result {
		return ed.do("POST", "/orgs/acme/silences", m{"matchers": ms, "startsAt": h.now(), "endsAt": h.now().Add(time.Hour), "comment": "x"})
	}
	quiet(m{"label": "host", "op": "=", "value": shop}).fails(403, "forbidden")
	quiet(m{"label": "project", "op": "=~", "value": shop}).fails(403, "forbidden")
	require.Equal(t, 200, quiet(m{"label": "project", "op": "=", "value": shop}).code)
	ed.do("GET", "/orgs/acme/channels", nil).fails(403, "forbidden")
}

func TestChannelsAndRoutes(t *testing.T) {
	h, b := ready(t)
	noStarters(b)
	hook := newHook(t)
	res := b.ok("POST", "/orgs/acme/channels", channelInput(hook.URL))
	id := res.at("id").(string)
	require.NotContains(t, res.text, "shared-secret")
	require.Equal(t, true, res.at("hasSecret"))
	require.NotContains(t, h.value("SELECT hex(secret) FROM channels"), fmt.Sprintf("%X", "shared-secret"), "sealed")
	in := channelInput(hook.URL)
	delete(in, "secret")
	in["name"] = "Ops"
	require.Equal(t, true, b.ok("PUT", "/orgs/acme/channels/"+id, in, "If-Match", "1").at("hasSecret"), "the saved secret stays")
	b.do("PUT", "/orgs/acme/channels/"+id, in, "If-Match", "1").fails(412, "version_mismatch")

	test := b.ok("POST", "/orgs/acme/channels/test", m{"id": id, "type": "webhook", "config": m{"url": hook.URL}, "lang": "ru"})
	require.Equal(t, true, test.at("ok"))
	hook.answer(404)
	test = b.ok("POST", "/orgs/acme/channels/test", m{"type": "webhook", "config": m{"url": hook.URL}, "lang": "ru"})
	require.Equal(t, false, test.at("ok"))
	require.Contains(t, test.at("error"), "404")
	require.Len(t, items(b.ok("GET", "/orgs/acme/deliveries", nil)), 1, "tests of forms are not in the log")

	route := func(name, label, value string, more bool) string {
		in := routeInput(id)
		in["name"], in["matchers"], in["continue"] = name, []m{{"label": label, "op": "=", "value": value}}, more
		return b.ok("POST", "/orgs/acme/routes", in).at("id").(string)
	}
	first, second := route("Critical", "severity", "critical", true), route("Web", "host", "web", false)
	ids := func() (out []string) {
		for _, r := range items(b.ok("GET", "/orgs/acme/routes", nil)) {
			out = append(out, r["id"].(string))
		}
		return out
	}
	require.Equal(t, []string{first, second, "default"}, ids())
	way := func(labels m) []any {
		return b.ok("POST", "/orgs/acme/routes/simulate", m{"labels": labels}).at("routes").([]any)
	}
	require.Equal(t, []any{first, second}, way(m{"severity": "critical", "host": "web"}))
	require.Equal(t, []any{first, "default"}, way(m{"severity": "critical"}))
	b.ok("POST", "/orgs/acme/routes/reorder", m{"ids": []string{second, first}})
	require.Equal(t, []string{second, first, "default"}, ids())
	require.Equal(t, []any{second}, way(m{"severity": "critical", "host": "web"}))
	b.do("POST", "/orgs/acme/routes/reorder", m{"ids": []string{second}}).fails(412, "version_mismatch")
	b.do("DELETE", "/orgs/acme/routes/default", nil).fails(404, "not_found")
	bad := routeInput("nope")
	bad["repeatMs"] = 1
	fields := b.do("PUT", "/orgs/acme/routes/default", bad).fails(422, "validation_failed").at("error", "fields")
	require.Contains(t, fields, "channels")
	require.Contains(t, fields, "repeatMs")

	b.ok("DELETE", "/orgs/acme/channels/"+id, nil)
	for _, r := range items(b.ok("GET", "/orgs/acme/routes", nil)) {
		require.Empty(t, r["channels"])
	}
}

// A channel that does not work is an alert of the hub, which other channels tell about.
func TestChannelsForAnAgent(t *testing.T) {
	h, b := ready(t)
	hook := newHook(t)
	id := b.ok("POST", "/orgs/acme/channels", channelInput(hook.URL)).at("id").(string)
	mail := b.ok("POST", "/orgs/acme/channels", m{"type": "email", "name": "Mail", "config": m{"to": "ops@example.com"}, "enabled": true, "sendResolved": true, "lang": "en"}).at("id").(string)

	list, err := agentproto.DecodeWatch(b.ok("POST", "/orgs/acme/channels/give", m{"channels": []string{id}}).at("value").(string))
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, "webhook", list[0].Type)
	require.Equal(t, hook.URL, list[0].URL)
	require.Equal(t, "shared-secret", list[0].Secret)
	require.Equal(t, "1", h.value("SELECT count(*) FROM audit_log WHERE action = 'giveChannel'"))

	for _, bad := range [][]string{{}, {mail}, {id, "nobody"}} {
		b.do("POST", "/orgs/acme/channels/give", m{"channels": bad}).fails(422, "validation_failed")
	}
	require.Equal(t, "1", h.value("SELECT count(*) FROM audit_log WHERE action = 'giveChannel'"), "nothing was given")
	ed := invite(h, b, "ed@example.com", "editor")
	ed.do("POST", "/orgs/acme/channels/give", m{"channels": []string{id}}).fails(403, "forbidden")
	in := channelInput(hook.URL)
	in["enabled"] = false
	b.ok("PUT", "/orgs/acme/channels/"+id, in)
	b.do("POST", "/orgs/acme/channels/give", m{"channels": []string{id}}).fails(422, "validation_failed")
}

func TestFailingChannelIsAnAlert(t *testing.T) {
	h, b := ready(t)
	noStarters(b)
	broken, good := newHook(t), newHook(t)
	broken.answer(404)
	bad := b.ok("POST", "/orgs/acme/channels", channelInput(broken.URL)).at("id").(string)
	other := b.ok("POST", "/orgs/acme/channels", channelInput(good.URL)).at("id").(string)
	b.ok("PUT", "/orgs/acme/routes/default", routeInput(bad, other))
	b.ok("POST", "/orgs/acme/channels/test", m{"id": bad, "type": "webhook", "config": m{"url": broken.URL}, "lang": "en"})
	for range 4 {
		h.evaluate()
		h.wait(30 * time.Second)
	}
	require.Equal(t, []any{other}, find(t, items(b.ok("GET", "/orgs/acme/alerts", nil)), "rule", "hub-channel")["channels"])
	good.mu.Lock()
	defer good.mu.Unlock()
	found := false
	for _, x := range good.got {
		found = found || x.Alert.Rule == "hub-channel"
	}
	require.True(t, found)
	for _, d := range items(b.ok("GET", "/orgs/acme/deliveries?channel="+bad, nil)) {
		for _, a := range d["alerts"].([]any) {
			require.NotEqual(t, "hub-channel", a.(m)["rule"], "it does not get the news about itself")
		}
	}
}

func TestPersonalMail(t *testing.T) {
	h, b := ready(t)
	noStarters(b)
	require.Equal(t, false, b.ok("GET", "/me", nil).at("notify", "email"), "off until somebody asks for it")
	shop := newProject(b, "Shop")
	ed := invite(h, b, "ed@example.com", "viewer")
	ed.ok("PATCH", "/me/notify", m{"email": true, "onlyMine": false})
	_, key := newKey(b, "shop", shop)
	h.write(key, sample(h.now(), 95, "__name__", "load", "host", "web"))
	b.ok("POST", "/orgs/acme/alert-rules", ruleInput(m{"forMs": 0}))
	letters := func() (out []string) {
		for !h.mail.Empty() {
			if l := h.mail.Next(); strings.Contains(l.Plain, "host=web") {
				out = append(out, l.To)
			}
		}
		return out
	}
	tell := func() []string {
		for range 3 {
			h.evaluate()
			h.wait(31 * time.Second)
			h.write(key, sample(h.now(), 95, "__name__", "load", "host", "web"))
		}
		return letters()
	}
	require.Equal(t, []string{"ed@example.com"}, tell())
	require.NotContains(t, b.ok("GET", "/orgs/acme/deliveries", nil).text, "user:", "personal messages are nobody's business")

	fresh := func(name, severity string) { // a rule whose alerts nobody has heard of
		b.ok("POST", "/orgs/acme/alert-rules", ruleInput(m{"name": name, "forMs": 0, "severity": severity}))
	}
	ed.ok("PATCH", "/me/notify", m{"onlyMine": true})
	fresh("Second", "warning")
	require.Empty(t, tell(), "they are not in the project")
	b.ok("POST", "/orgs/acme/projects/"+shop+"/members", m{"email": "ed@example.com", "role": "viewer"})
	require.Equal(t, []string{"ed@example.com"}, tell())

	kyiv, err := time.LoadLocation("Europe/Kyiv") // the clock of the organization
	require.NoError(t, err)
	now := h.now().In(kyiv)
	ed.ok("PATCH", "/me/notify", m{"quiet": true, "quietFrom": now.Add(-time.Hour).Format("15:04"), "quietTo": now.Add(time.Hour).Format("15:04")})
	fresh("Third", "warning")
	require.Empty(t, tell(), "quiet hours")
	fresh("Fourth", "critical")
	require.Len(t, tell(), 1, "critical alerts do not wait")
	h.wait(time.Hour)
	require.Len(t, tell(), 1, "what has waited comes in the end")
}

var reCode = regexp.MustCompile(`start=(\S+)`)

func TestTelegramLink(t *testing.T) {
	h, b := ready(t)
	noStarters(b)
	var mu sync.Mutex
	var code string
	var said []m
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body m
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		defer mu.Unlock()
		var res any = true
		switch filepath.Base(r.URL.Path) {
		case "getMe":
			res = m{"id": 1, "username": "acme_bot"}
		case "getUpdates":
			list := []m{}
			if code != "" && body["offset"] == 0.0 {
				list = append(list, m{"update_id": 5, "message": m{"text": "/start " + code, "from": m{"username": "olha"}, "chat": m{"id": 77, "type": "private"}}})
			} else {
				time.Sleep(10 * time.Millisecond)
			}
			res = list
		case "sendMessage":
			said = append(said, body)
		}
		_ = json.NewEncoder(w).Encode(m{"ok": true, "result": res})
	}))
	t.Cleanup(srv.Close)
	h.deps.Notify.Sender.Telegram = srv.URL

	link := func() m { return items(b.ok("GET", "/me/telegram", nil))[0] }
	require.Equal(t, false, link()["ready"])
	b.do("POST", "/me/telegram/acme", nil).fails(409, "no_bot")
	b.ok("POST", "/orgs/acme/channels", m{
		"type": "telegram", "name": "TG", "config": m{"chat": "-100"}, "secret": "123456:" + strings.Repeat("a", 35), "enabled": true, "sendResolved": true, "lang": "en",
	})
	require.Equal(t, true, link()["ready"])
	url := b.ok("POST", "/me/telegram/acme", nil).at("url").(string)
	require.True(t, strings.HasPrefix(url, "https://t.me/acme_bot?start="), url)
	mu.Lock()
	code = reCode.FindStringSubmatch(url)[1]
	mu.Unlock()
	h.jobs.Wait() // the hub stops to listen when nobody waits for the bot
	require.Equal(t, true, link()["linked"])
	require.Equal(t, "olha", link()["username"])
	require.Len(t, said, 1)

	b.ok("PATCH", "/me/notify", m{"telegram": true, "onlyMine": false})
	_, key := newKey(b, "all", nil)
	h.write(key, sample(h.now(), 95, "__name__", "load", "host", "web"))
	b.ok("POST", "/orgs/acme/alert-rules", ruleInput(m{"forMs": 0}))
	for range 3 {
		h.evaluate()
		h.wait(20 * time.Second)
	}
	mu.Lock()
	defer mu.Unlock()
	found := false
	for _, s := range said[1:] {
		found = found || s["chat_id"] == "77" && strings.Contains(s["text"].(string), "web: 95")
	}
	require.True(t, found, "%v", said)
	b.ok("DELETE", "/me/telegram/acme", nil)
	require.Equal(t, false, link()["linked"])
}

func TestStarterRulesOfNewOrganizations(t *testing.T) {
	_, b := ready(t)
	rules := func(org string) (out []string) {
		for _, r := range items(b.ok("GET", "/orgs/"+org+"/alert-rules", nil)) {
			if r["builtIn"] == false {
				out = append(out, r["name"].(string))
			}
		}
		return out
	}
	b.ok("POST", "/orgs", m{"name": "With", "slug": "with"})
	require.Len(t, rules("with"), 9)
	b.ok("POST", "/orgs", m{"name": "Without", "slug": "without", "starters": false})
	require.Empty(t, rules("without"))
	noStarters(b)
	b.ok("POST", "/orgs/acme/alert-rules", ruleInput(nil))
	b.ok("POST", "/orgs/acme/channels", channelInput("https://example.com/x"))
	b.ok("POST", "/orgs", m{"name": "Copy", "slug": "copy", "copyFrom": "acme"})
	require.Equal(t, []string{"Load"}, rules("copy"))
	copied := items(b.ok("GET", "/orgs/copy/channels", nil))
	require.Len(t, copied, 1)
	require.Equal(t, false, copied[0]["enabled"], "secrets are not copied")
	require.Equal(t, false, copied[0]["hasSecret"])
}

func TestOldOrganizationsGetStarterRulesOnce(t *testing.T) {
	h, b := ready(t)
	noStarters(b)
	require.NoError(t, h.deps.Alerts.Prepare(t.Context()))
	require.Len(t, items(b.ok("GET", "/orgs/acme/alert-rules", nil)), 6, "deleted rules do not come back")
	_, err := sqlExec(h, "DELETE FROM alert_rules") // the rules of clusters sleep, so they are not in the list
	require.NoError(t, err)
	_, err = sqlExec(h, "UPDATE orgs SET alerts_ready = 0")
	require.NoError(t, err)
	require.NoError(t, h.deps.Alerts.Prepare(t.Context()))
	require.Len(t, items(b.ok("GET", "/orgs/acme/alert-rules", nil)), 15)
	noStarters(b)
	_, err = sqlExec(h, "UPDATE orgs SET checks_ready = 0")
	require.NoError(t, err)
	for range 2 {
		require.NoError(t, h.deps.Alerts.Prepare(t.Context()))
		require.Len(t, items(b.ok("GET", "/orgs/acme/alert-rules", nil)), 8, "an organization that is older than checks gets their rules once")
	}
}

// A rule that stops to work keeps its alerts and becomes an alert itself.
func TestFailingRule(t *testing.T) {
	h, b := ready(t)
	noStarters(b)
	_, key := newKey(b, "all", nil)
	put := func(rights ...string) {
		series := []prompb.TimeSeries{sample(h.now(), 10, "__name__", "used", "team", "a")}
		for _, r := range rights {
			series = append(series, sample(h.now(), 5, "__name__", "limit", "team", "a", "zone", r))
		}
		h.write(key, series...)
	}
	put("one")
	id := b.ok("POST", "/orgs/acme/alert-rules", ruleInput(m{"query": "used / on (team) limit", "threshold": 1, "forMs": 0})).at("id").(string)
	h.evaluate()
	require.Len(t, own(b), 1)
	for range 13 {
		h.wait(30 * time.Second)
		put("one", "two") // the match is not clear any more
		h.evaluate()
	}
	require.NotEmpty(t, find(t, items(b.ok("GET", "/orgs/acme/alert-rules", nil)), "id", id)["lastError"])
	require.Len(t, own(b), 1, "nobody knows whether it is over")
	hub := find(t, items(b.ok("GET", "/orgs/acme/alerts", nil)), "rule", "hub-rule")
	require.Equal(t, "firing", hub["state"])
	require.Equal(t, id, hub["labels"].(m)["rule_id"])
}

func TestTooManyAlertsOfOneRule(t *testing.T) {
	h, b := ready(t)
	noStarters(b)
	_, key := newKey(b, "all", nil)
	var series []prompb.TimeSeries
	for i := range 510 {
		series = append(series, sample(h.now(), 95, "__name__", "load", "host", fmt.Sprint("h", i)))
	}
	h.write(key, series...)
	id := b.ok("POST", "/orgs/acme/alert-rules", ruleInput(m{"forMs": 0})).at("id").(string)
	h.evaluate()
	first := own(b)
	require.Len(t, first, 500)
	require.Contains(t, find(t, items(b.ok("GET", "/orgs/acme/alert-rules", nil)), "id", id)["lastError"], "500")
	h.evaluate()
	require.Equal(t, first[0]["id"], own(b)[0]["id"])
}

func TestFullDiskOfHub(t *testing.T) {
	h, b := ready(t)
	noStarters(b)
	h.evaluate()
	require.Empty(t, items(b.ok("GET", "/orgs/acme/alerts", nil)))
	h.full = 90
	h.evaluate()
	alert := items(b.ok("GET", "/orgs/acme/alerts", nil))[0]
	require.Equal(t, "hub-disk", alert["rule"])
	require.Equal(t, "firing", alert["state"])
	require.InDelta(t, 90, alert["value"], 0)
	h.full = 50
	for range 3 {
		h.wait(30 * time.Second)
		h.evaluate()
	}
	require.Empty(t, items(b.ok("GET", "/orgs/acme/alerts", nil)))
}

func logRule(change m) m {
	cond := m{"words": []string{" connection  refused", "5**"}, "without": []string{}, "level": []string{}, "type": []string{}, "host": []string{}, "name": []string{}, "windowMs": 300_000}
	for k, v := range change {
		cond[k] = v
	}
	return m{
		"name": "Database", "project": nil, "kind": "log", "query": "", "op": "", "threshold": 2, "forMs": 0, "severity": "critical", "summary": "", "labels": []m{}, "enabled": true, "log": cond,
	}
}

// Words in a log become an alert with the line and a link to the place in the log.
func TestAlertOnLogs(t *testing.T) {
	h, b := ready(t)
	noStarters(b)
	hook := newHook(t)
	b.hookFor(hook.URL)
	shop := newProject(b, "Shop")
	_, key := newAgentKey(b, "agent", shop)
	h.reported(key, &agentproto.Report{HostId: "h1", Hostname: "web-01"})
	h.agentLogs(key, "B1", h.now(), "api", "error Connection refused before the rule", "info took 512ms")
	h.flushLogs()

	seen := b.ok("POST", "/orgs/acme/alert-rules/preview-logs", m{"log": logRule(nil)["log"]})
	require.InDelta(t, 1, seen.at("total"), 0)
	require.Equal(t, "Connection refused before the rule", seen.at("lines").([]any)[0].(m)["message"])
	require.Equal(t, []string{"Connection refused before the rule"}, h.messages(b, m{"query": seen.at("query")}))

	r := b.ok("POST", "/orgs/acme/alert-rules", logRule(nil))
	rule := r.at("id").(string)
	require.Equal(t, "log", r.at("kind"))
	require.Equal(t, ">=", r.at("op"))
	require.Equal(t, []any{"connection refused", "5**"}, r.at("log", "words"))
	h.evaluate()
	require.Empty(t, own(b), "only new lines count")

	h.wait(30 * time.Second)
	at := h.now()
	h.agentLogs(key, "B2", at, "api", "info ok", "error Connection refused by db")
	h.agentLogs(key, "B2", at, "api", "info ok", "error Connection refused by db") // sent again
	h.evaluate()
	require.Empty(t, own(b), "one line is not enough")
	h.agentLogs(key, "B3", at, "api", "error GET /pay 503")
	h.agentLogs(key, "B4", at, "other", "error GET /pay 503")
	h.evaluate()
	list := own(b)
	require.Len(t, list, 1)
	require.Equal(t, "firing", list[0]["status"])
	require.InDelta(t, 2, list[0]["value"], 0)
	require.Equal(t, m{"host": "web-01", "container": "api", "service": "api", "compose": "shop", "project": shop, "alertname": "Database", "severity": "critical"}, list[0]["labels"])
	line := list[0]["line"].(m)
	require.Equal(t, "GET /pay 503", line["text"])
	hook.mu.Lock()
	require.Len(t, hook.got, 1)
	got := hook.got[0].Alert
	hook.mu.Unlock()
	require.Equal(t, "GET /pay 503", got.Line.Text)
	link, err := url.Parse(got.URL)
	require.NoError(t, err)
	require.Equal(t, "/logs", link.Path)
	q := link.Query()
	require.Equal(t, line["id"], q.Get("line"))

	h.flushLogs()
	near := b.ok("GET", "/orgs/acme/logs/context?"+url.Values{"project": {q.Get("project")}, "type": {q.Get("type")}, "host": {q.Get("host")}, "name": {q.Get("name")}, "id": {q.Get("line")}, "time": {q.Get("at")}}.Encode(), nil)
	require.Contains(t, near.text, "GET /pay 503", "the link leads to the line")
	hook.take()

	// The hub forgets the counts when it restarts, and does not take this for good news.
	h.restartAlerts()
	h.deps.Ingest.Watch.Set(h.value("SELECT id FROM orgs"), nil)
	h.evaluate()
	require.Equal(t, "GET /pay 503", own(b)[0]["line"].(m)["text"])
	require.Empty(t, hook.take())
	require.Nil(t, b.ok("GET", "/orgs/acme/alerts/"+list[0]["id"].(string), nil).at("chart"))

	h.wait(6 * time.Minute)
	h.evaluate()
	require.Empty(t, own(b))
	require.Equal(t, []string{"resolved web-01"}, hook.take())
	events := items(b.ok("GET", "/orgs/acme/alert-events", nil))
	require.Equal(t, "GET /pay 503", events[1]["note"])

	b.do("POST", "/orgs/acme/alert-rules", logRule(m{"words": []string{" * "}})).fails(422, "validation_failed")
	b.do("POST", "/orgs/acme/alert-rules", logRule(m{"windowMs": 1})).fails(422, "validation_failed")
	off := logRule(nil)
	off["enabled"] = false
	b.ok("PUT", "/orgs/acme/alert-rules/"+rule, off)
	h.evaluate()
	h.agentLogs(key, "B5", h.now(), "api", "error 503", "error 503")
	h.evaluate()
	require.Empty(t, own(b))
}
