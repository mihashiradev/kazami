package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/plog"
	"go.opentelemetry.io/collector/pdata/plog/plogotlp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

	"github.com/mihashiradev/kazami/internal/ingest"
	"github.com/mihashiradev/kazami/internal/programs"
	"github.com/mihashiradev/kazami/internal/store/logs"
	"github.com/mihashiradev/kazami/internal/store/manager"
	"github.com/mihashiradev/kazami/pkg/agentproto"
)

// logData makes a request with lines of one source. Every line is "level text".
func logData(at time.Time, resource map[string]string, lines ...string) plog.Logs {
	ld := plog.NewLogs()
	rl := ld.ResourceLogs().AppendEmpty()
	for k, v := range resource {
		rl.Resource().Attributes().PutStr(k, v)
	}
	all := rl.ScopeLogs().AppendEmpty().LogRecords()
	for i, text := range lines {
		level, message, _ := strings.Cut(text, " ")
		r := all.AppendEmpty()
		r.SetTimestamp(pcommon.NewTimestampFromTime(at.Add(time.Duration(i) * time.Millisecond)))
		r.SetSeverityText(level)
		r.Body().SetStr(message)
	}
	return ld
}

func (h *hub) flushLogs() {
	h.t.Helper()
	orgs := strings.Split(h.value("SELECT group_concat(id) FROM orgs"), ",")
	for _, org := range orgs {
		stores := strings.Split(h.value("SELECT coalesce(group_concat(store_id), '') FROM projects WHERE org_id = '"+org+"'"), ",")
		for _, store := range append(stores, manager.Unbound) {
			if ref, err := h.deps.Stores.ReadLogs(context.Background(), manager.Key{Org: org, Store: store}); err == nil {
				ref.Flush()
				ref.Release()
			}
		}
	}
}

// otlpLogs sends logs as a program does.
func (h *hub) otlpLogs(key string, ld plog.Logs, headers ...string) result {
	h.t.Helper()
	raw, err := plogotlp.NewExportRequestFromLogs(ld).MarshalProto()
	require.NoError(h.t, err)
	z, err := zstd.NewWriter(nil)
	require.NoError(h.t, err)
	return h.request(agentproto.PathLogs, key, "application/x-protobuf", z.EncodeAll(raw, nil), append([]string{"Content-Encoding", "zstd"}, headers...)...)
}

// agentLogs sends logs of a container as an agent does.
func (h *hub) agentLogs(key, batch string, at time.Time, name string, lines ...string) result {
	h.t.Helper()
	return h.otlpLogs(key, logData(at, map[string]string{"kazami.source": "container", "container.name": name, "container.image.name": "app/" + name + ":1", "compose.project": "shop", "host.name": "fake"}, lines...),
		agentproto.HeaderHost, "h1", agentproto.HeaderBatch, batch)
}

// around is a query for everything near the present.
func (h *hub) around(change m) m {
	now := h.now().Truncate(time.Millisecond)
	q := m{"from": now.Add(-time.Hour), "to": now.Add(time.Minute)}
	for k, v := range change {
		q[k] = v
	}
	return q
}

func (h *hub) messages(b *client, change m) []string {
	h.t.Helper()
	out := []string{}
	for _, l := range b.ok("POST", "/orgs/acme/logs/search", h.around(change)).at("lines").([]any) {
		out = append(out, l.(m)["message"].(string))
	}
	return out
}

func facet(res result, name string) map[string]float64 {
	out := map[string]float64{}
	for _, v := range res.at(name, "values").([]any) {
		out[v.(m)["value"].(string)] = v.(m)["count"].(float64)
	}
	return out
}

func TestLogsOfAgent(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	_, key := newAgentKey(b, "agent", shop)
	at := h.now().Add(-time.Minute)
	require.Equal(t, 409, h.agentLogs(key, "B1", at, "api", "info early").code, "the host has not introduced itself")
	conf := h.reported(key, &agentproto.Report{HostId: "h1", Hostname: "web-01"}).GetConfig().GetLogs()
	require.True(t, conf.GetContainers())
	require.True(t, conf.GetJournal())

	res := h.agentLogs(key, "B1", at, "api", "info started", "error Connection refused by db", "WARN slow request path=/pay", "debug tick")
	require.Equal(t, 200, res.code, res.text)
	require.NotEmpty(t, res.header.Get(agentproto.HeaderBoot))
	require.Equal(t, 200, h.agentLogs(key, "B1", at, "api", "info started").code, "the same batch again")
	system := logData(at, map[string]string{"kazami.source": "system"}, "info Started docker.service")
	system.ResourceLogs().At(0).ScopeLogs().At(0).LogRecords().At(0).Attributes().PutStr("unit", "docker.service")
	require.Equal(t, 200, h.otlpLogs(key, system, agentproto.HeaderHost, "h1", agentproto.HeaderBatch, "B2").code)
	h.flushLogs()

	page := b.ok("POST", "/orgs/acme/logs/search", h.around(m{"level": []string{"error"}}))
	require.Nil(t, page.at("next"))
	line := page.at("lines").([]any)[0].(m)
	require.Equal(t, at.Add(time.Millisecond).UTC().Format(time.RFC3339Nano), line["time"])
	want := m{"id": "B1-1", "level": "error", "message": "Connection refused by db", "type": "container", "host": "web-01", "name": "api", "project": shop,
		"attrs": m{"image": "app/api:1", "compose": "shop", "service": "api"}, "traceId": ""}
	for k, v := range want {
		require.Equal(t, v, line[k], k)
	}
	require.Equal(t, []string{"tick", "slow request path=/pay", "Connection refused by db", "started"}, h.messages(b, m{"name": []string{"api"}}))
	require.Equal(t, []string{"Connection refused by db"}, h.messages(b, m{"query": "connection host:web-01"}))
	require.Equal(t, m{"unit": "docker.service"}, b.ok("POST", "/orgs/acme/logs/search", h.around(m{"type": []string{"system"}})).at("lines").([]any)[0].(m)["attrs"])

	terms := b.ok("POST", "/orgs/acme/logs/search", h.around(m{"query": `slow -tick /pa./`})).at("terms").([]any)
	require.Equal(t, []any{m{"kind": "word", "any": []any{"slow", "Slow", "SLOW"}}, m{"kind": "regexp", "any": []any{"pa."}}}, terms)

	facets := b.ok("POST", "/orgs/acme/logs/facets", h.around(m{"level": []string{"error", "warn"}}))
	require.EqualValues(t, 2, facets.at("lines"))
	require.Equal(t, map[string]float64{"error": 1, "warn": 1, "info": 2, "debug": 1}, facet(facets, "level"))
	require.Equal(t, map[string]float64{"api": 2}, facet(facets, "name"))
	require.Equal(t, map[string]float64{shop: 2}, facet(facets, "project"))

	q := h.around(m{"buckets": 61})
	hist := b.ok("POST", "/orgs/acme/logs/histogram", q)
	require.EqualValues(t, 60_000, hist.at("stepMs"))
	sum := [4]float64{}
	for _, c := range hist.at("counts").([]any) {
		for i, n := range c.([]any) {
			sum[i] += n.(float64)
		}
	}
	require.Equal(t, [4]float64{1, 1, 2, 1}, sum)

	params := url.Values{"project": {shop}, "type": {"container"}, "host": {"web-01"}, "name": {"api"}, "id": {"B1-1"}, "time": {line["time"].(string)}, "n": {"1"}}
	near := b.ok("GET", "/orgs/acme/logs/context?"+params.Encode(), nil).at("items").([]any)
	require.Len(t, near, 3)
	require.Equal(t, "started", near[0].(m)["message"])
	b.do("GET", "/orgs/acme/logs/context?id=x&time=y", nil).fails(422, "validation_failed")

	// The hub counts lines in the metrics of the project.
	h.deps.Ingest.WriteCounts(t.Context())
	h.wait(15 * time.Second)
	h.agentLogs(key, "B3", h.now(), "api", "error again")
	h.deps.Ingest.WriteCounts(t.Context())
	require.Equal(t, map[string]string{"error": "2"}, values(b, `log_lines_total{host="web-01",source="api",type="container",level="error",project="`+shop+`"}`, "level"))

	// People choose what is collected.
	require.Equal(t, m{"containers": true, "system": true, "files": []any{}}, hostList(b)["web-01"]["logs"])
	b.ok("PUT", "/orgs/acme/hosts/web-01/logs", m{"containers": true, "system": false})
	conf = h.reported(key, &agentproto.Report{HostId: "h1", Hostname: "web-01"}).GetConfig().GetLogs()
	require.True(t, conf.GetContainers())
	require.False(t, conf.GetJournal())
	require.Contains(t, b.ok("GET", "/orgs/acme/audit", nil).text, "hostLogs")

	usage := b.ok("GET", "/orgs/acme/projects/"+shop+"/usage", nil)
	require.EqualValues(t, 14, usage.at("logsRetentionDays"))
	require.Positive(t, b.ok("GET", "/orgs/acme/settings/retention", nil).at("logsBytes"))
}

// restart forgets everything that ingestion keeps in memory.
func (h *hub) restart() {
	h.deps.Ingest = ingest.New(h.deps.Core, ingest.Options{Registry: prometheus.NewRegistry(), Hosts: h.deps.Hosts, Logs: logs.NewEngine(), Meter: h.deps.Telemetry.Meter})
	h.h = New(h.deps)
}

// After a restart the hub does not know which of the last lines it has.
func TestRepeatedLogs(t *testing.T) {
	h, b := ready(t)
	_, key := newAgentKey(b, "agent", nil)
	h.reported(key, &agentproto.Report{HostId: "h1", Hostname: "web-01"})
	at := h.now().Add(-time.Minute)
	require.Equal(t, 200, h.agentLogs(key, "B1", at, "api", "info one", "info two").code)
	h.flushLogs()
	h.restart()
	body := logData(at, map[string]string{"kazami.source": "container", "container.name": "api"}, "info one", "info two", "info three")
	for range 2 {
		require.Equal(t, 200, h.otlpLogs(key, body, agentproto.HeaderHost, "h1", agentproto.HeaderBatch, "B1", agentproto.HeaderReplay, "1").code)
	}
	h.flushLogs()
	require.Equal(t, []string{"three", "two", "one"}, h.messages(b, nil))
}

func TestLogsOverOTLP(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	_, key := newKey(b, "sdk", shop)
	now := h.now()
	require.Equal(t, 401, h.otlpLogs("kz_ing_wrong", logData(now, nil, "info x")).code)

	ld := logData(now.Add(-time.Second), map[string]string{"service.name": "payments", "host.name": "vm-1", "deployment.environment": "prod"}, " provider timeout", "Fatal crash")
	r := ld.ResourceLogs().At(0).ScopeLogs().At(0).LogRecords().At(0)
	r.SetSeverityNumber(plog.SeverityNumberError2)
	r.SetTraceID(pcommon.TraceID{0x4b, 0xf9, 0x2f})
	r.Attributes().PutInt("order", 7)
	r.Attributes().PutStr("host", "spoof")
	old := ld.ResourceLogs().At(0).ScopeLogs().At(0).LogRecords().AppendEmpty()
	old.SetTimestamp(pcommon.NewTimestampFromTime(now.Add(-20 * 24 * time.Hour)))
	old.Body().SetStr("ancient")
	res := h.otlpLogs(key, ld)
	require.Equal(t, 200, res.code)
	answer := plogotlp.NewExportResponse()
	require.NoError(t, answer.UnmarshalProto([]byte(res.text)))
	require.EqualValues(t, 1, answer.PartialSuccess().RejectedLogRecords())
	require.Contains(t, answer.PartialSuccess().ErrorMessage(), "too_old: 1")
	h.flushLogs()

	lines := b.ok("POST", "/orgs/acme/logs/search", h.around(m{"query": "trace_id:4bf92f00000000000000000000000000"})).at("lines").([]any)
	require.Len(t, lines, 1)
	line := lines[0].(m)
	require.Equal(t, "service", line["type"])
	require.Equal(t, "vm-1", line["host"])
	require.Equal(t, "payments", line["name"])
	require.Equal(t, "error", line["level"])
	require.Equal(t, m{"order": "7", "attr.host": "spoof", "deployment.environment": "prod"}, line["attrs"])
	require.Equal(t, []string{"crash", "provider timeout"}, h.messages(b, m{"level": []string{"error"}}))

	// gRPC and JSON lead to the same place.
	srv := h.deps.Ingest.GRPC()
	ln, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // a local test listener
	require.NoError(t, err)
	go func() { _ = srv.Serve(ln) }()
	defer srv.Stop()
	conn, err := grpc.NewClient(ln.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	ctx := metadata.AppendToOutgoingContext(t.Context(), "authorization", "Bearer "+key)
	_, err = plogotlp.NewGRPCClient(conn).Export(ctx, plogotlp.NewExportRequestFromLogs(logData(now, nil, "info over grpc")))
	require.NoError(t, err)
	raw, err := plogotlp.NewExportRequestFromLogs(logData(now, nil, "info in json")).MarshalJSON()
	require.NoError(t, err)
	require.Equal(t, 200, h.request("/otlp/v1/logs", key, "application/json", raw).code)
	h.flushLogs()
	require.ElementsMatch(t, []string{"over grpc", "in json"}, h.messages(b, m{"name": []string{"unknown_service"}}))
}

func TestLogFiles(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	_, key := newAgentKey(b, "agent", shop)
	say := func(change func(*agentproto.Report)) *agentproto.AgentConfig {
		r := &agentproto.Report{HostId: "h1", Hostname: "web-01", Agent: &agentproto.AgentInfo{}}
		change(r)
		return h.reported(key, r).GetConfig()
	}
	host := func() m { return hostList(b)["web-01"] }
	say(func(*agentproto.Report) {})
	require.Equal(t, m{"state": "", "folders": []any{}, "found": []any{}, "status": []any{}}, host()["logAccess"], "the agent is too old")

	const path = "/orgs/acme/hosts/web-01/logs"
	set := func(files any) result {
		return b.do("PUT", path, m{"containers": true, "system": true, "files": files})
	}
	nginx := m{"path": "/var/log/nginx/*.log", "name": "nginx"}
	for _, bad := range []any{
		[]m{{"path": "nginx.log", "name": "x"}}, []m{{"path": "/var/log/../../etc/shadow", "name": "x"}}, []m{{"path": "/var/log/[a", "name": "x"}}, []m{{"path": "/*/*/*/*.log", "name": "x"}},
		[]m{{"path": "/var/log/a\nb", "name": "x"}}, []m{{"path": "/var/log/a.log", "name": " "}}, []m{nginx, nginx}, slices.Repeat([]m{nginx}, 21),
	} {
		set(bad).fails(422, "validation_failed")
	}
	require.Contains(t, set([]m{nginx, nginx}).text, "files.1.path")
	require.Equal(t, 200, set([]m{nginx, {"path": " /srv/shop/app.log ", "name": "shop"}}).code)
	b.ok("PUT", path, m{"containers": true, "system": false})
	require.Len(t, host()["logs"].(m)["files"], 2, "without a list the files stay")

	told := func(r *agentproto.Report) {
		r.Agent.LogFiles, r.Agent.LogFolders, r.Agent.FoundLogs = agentproto.LogFilesOn, []string{"/var/log"}, []string{"/var/log/app.log", "bad\nname"}
	}
	conf := say(told)
	require.EqualValues(t, 5, conf.GetReportIntervalS(), "a person is waiting")
	files := conf.GetLogs().GetFiles()
	require.Len(t, files, 2)
	require.Equal(t, []string{"/srv/shop/app.log", "shop"}, []string{files[1].GetPath(), files[1].GetName()})
	conf = say(func(r *agentproto.Report) {
		told(r)
		r.LogFiles = []*agentproto.LogFilesStatus{{Path: "/var/log/nginx/*.log", Files: 2}, {Path: "/srv/shop/app.log", Code: agentproto.LogFilesForbidden}}
	})
	require.EqualValues(t, 30, conf.GetReportIntervalS())
	require.Equal(t, m{
		"state": "on", "folders": []any{"/var/log"}, "found": []any{"/var/log/app.log"},
		"status": []any{m{"path": "/var/log/nginx/*.log", "files": 2.0, "code": ""}, m{"path": "/srv/shop/app.log", "files": 0.0, "code": "forbidden"}},
	}, host()["logAccess"])

	// Lines of files are a source of their own.
	ld := plog.NewLogs()
	res := ld.ResourceLogs().AppendEmpty()
	for name, v := range map[string]string{"kazami.source": "file", "host.id": "h1", "kazami.log.name": "nginx", "log.file.path": "/var/log/nginx/access.log"} {
		res.Resource().Attributes().PutStr(name, v)
	}
	r := res.ScopeLogs().AppendEmpty().LogRecords().AppendEmpty()
	r.SetTimestamp(pcommon.NewTimestampFromTime(h.now()))
	usual := programs.Find("nginx").Logs.Patterns[0]
	r.Body().SetStr(usual.Example)
	raw, err := (&plog.ProtoMarshaler{}).MarshalLogs(ld)
	require.NoError(t, err)
	require.Equal(t, 200, h.request(agentproto.PathLogs, key, "application/x-protobuf", raw, agentproto.HeaderHost, "h1", agentproto.HeaderBatch, "F1").code)
	h.flushLogs()
	line := b.ok("POST", "/orgs/acme/logs/search", h.around(m{"type": []string{"file"}})).at("lines").([]any)[0].(m)
	require.Equal(t, []any{"file", "web-01", "nginx", m{"file": "/var/log/nginx/access.log"}}, []any{line["type"], line["host"], line["name"], line["attrs"]})
	h.deps.Ingest.WriteCounts(t.Context())
	require.Equal(t, map[string]string{"nginx": "1"}, values(b, `log_lines_total{type="file",project="`+shop+`"}`, "service"))

	// The description of nginx knows how to read this line.
	b.ok("POST", "/orgs/acme/logs/patterns", m{"project": shop, "type": "file", "name": "nginx", "pattern": usual.Pattern})
	require.Len(t, h.messages(b, m{"query": "status:>=500 method:GET path:/cart*"}), 1)
	require.Empty(t, h.messages(b, m{"query": "status:<500"}))
	require.Contains(t, b.ok("GET", "/orgs/acme/audit", nil).text, "nginx: /var/log/nginx/*.log")
}

func TestLogRights(t *testing.T) {
	h, owner := ready(t)
	shop, lab := newProject(owner, "Shop"), newProject(owner, "Lab")
	at := h.now().Add(-time.Minute)
	for i, project := range []any{shop, lab, nil} {
		_, key := newKey(owner, fmt.Sprint("k", i), project)
		require.Equal(t, 200, h.otlpLogs(key, logData(at.Add(time.Duration(i)*time.Second), map[string]string{"service.name": "app"}, fmt.Sprint("info from ", project))).code)
	}
	h.flushLogs()
	fromShop, fromLab := "from "+shop, "from "+lab
	require.Equal(t, []string{"from <nil>", fromLab, fromShop}, h.messages(owner, nil))
	require.Equal(t, []string{"from <nil>"}, h.messages(owner, m{"project": []string{"-"}}))
	require.Equal(t, []string{fromLab, fromShop}, h.messages(owner, m{"query": "-project:-"}))
	require.Equal(t, []string{fromLab}, h.messages(owner, m{"query": "project:" + lab}))
	require.Empty(t, h.messages(owner, m{"query": "project:" + lab, "project": []string{shop}}))
	require.Equal(t, map[string]float64{shop: 1, lab: 1, "-": 1}, facet(owner.ok("POST", "/orgs/acme/logs/facets", h.around(m{"project": []string{lab}})), "project"))

	ann := invite(h, owner, "ann@example.com", newRole(owner, "Nobody", nil))
	ann.do("POST", "/orgs/acme/logs/search", h.around(nil)).fails(403, "forbidden")
	owner.ok("POST", "/orgs/acme/projects/"+shop+"/members", m{"email": "ann@example.com", "role": "viewer"})
	require.Equal(t, []string{fromShop}, h.messages(ann, nil))
	require.Empty(t, h.messages(ann, m{"project": []string{lab}}))
	require.Equal(t, map[string]float64{shop: 1}, facet(ann.ok("POST", "/orgs/acme/logs/facets", h.around(nil)), "project"))
	ann.do("GET", "/orgs/acme/logs/context?project="+lab+"&id=B-1&time=2026-01-01T00:00:00Z", nil).fails(404, "not_found")

	for query, code := range map[string]string{"/(/": "bad_query", strings.Repeat("a ", 60): "bad_query"} {
		owner.do("POST", "/orgs/acme/logs/search", h.around(m{"query": query})).fails(400, code)
	}
	owner.do("POST", "/orgs/acme/logs/search", m{"from": h.now(), "to": h.now().Add(-time.Hour)}).fails(422, "validation_failed")

	// Pages of several stores together have every line once.
	_, key := newKey(owner, "many", shop)
	_, other := newKey(owner, "more", lab)
	for i, k := range []string{key, other} {
		lines := []string{}
		for n := range 40 {
			lines = append(lines, fmt.Sprintf("info many %d-%d", i, n))
		}
		require.Equal(t, 200, h.otlpLogs(k, logData(at, map[string]string{"service.name": "many"}, lines...)).code)
	}
	h.flushLogs()
	seen, q := map[string]bool{}, h.around(m{"name": []string{"many"}, "limit": 7})
	for range 30 {
		page := owner.ok("POST", "/orgs/acme/logs/search", q)
		for _, l := range page.at("lines").([]any) {
			require.False(t, seen[l.(m)["message"].(string)])
			seen[l.(m)["message"].(string)] = true
		}
		if q["to"] = page.at("next"); q["to"] == nil {
			break
		}
	}
	require.Len(t, seen, 80)
}

func TestLogTail(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	_, key := newAgentKey(b, "agent", shop)
	h.reported(key, &agentproto.Report{HostId: "h1", Hostname: "web-01"})

	srv := httptest.NewServer(h.h)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	open := func(name string) (next func() tailEvent) {
		req, err := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/v1/orgs/acme/logs/tail?type=container&host=web-01&name="+name, nil)
		require.NoError(t, err)
		for _, k := range b.cookies {
			req.AddCookie(k)
		}
		res, err := srv.Client().Do(req)
		require.NoError(t, err)
		t.Cleanup(func() { _ = res.Body.Close() })
		require.Equal(t, 200, res.StatusCode)
		lines := bufio.NewScanner(res.Body)
		lines.Buffer(nil, 1<<20)
		return func() (e tailEvent) {
			for lines.Scan() {
				if text, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
					require.NoError(t, json.Unmarshal([]byte(text), &e))
					return e
				}
			}
			require.Fail(t, "the stream has ended")
			return e
		}
	}
	next := open("api")
	require.Empty(t, next().Lines)
	h.agentLogs(key, "B1", h.now(), "other", "info not this")
	h.agentLogs(key, "B2", h.now(), "api", "info this", "error and this")
	e := next()
	require.Len(t, e.Lines, 2)
	require.Equal(t, "and this", e.Lines[1].Message)
	require.Equal(t, shop, *e.Lines[1].Project)
	require.Equal(t, "B2-1", e.Lines[1].ID)

	flood := make([]string, 500)
	for i := range flood {
		flood[i] = fmt.Sprint("info ", i)
	}
	h.agentLogs(key, "B3", h.now(), "api", flood...)
	e = next()
	require.Equal(t, int64(500), e.Dropped+int64(len(e.Lines)))
	require.LessOrEqual(t, len(e.Lines), tailRate)
	require.Equal(t, "499", e.Lines[len(e.Lines)-1].Message, "the newest ones are shown")
}

func TestLogStats(t *testing.T) {
	h, owner := ready(t)
	shop, lab := newProject(owner, "Shop"), newProject(owner, "Lab")
	at := h.now().Add(-10 * time.Minute).Truncate(time.Minute)
	for project, lines := range map[string][]string{
		shop: {`error {"path":"/cart","status":500,"duration_ms":20}`, `info {"path":"/cart","status":200,"duration_ms":40}`, `error path=/pay status=502 took=2s`, `info 10.0.0.1 - "GET /home" 503`},
		lab:  {`error path=/pay status=500 duration_ms=100`},
	} {
		_, key := newKey(owner, project, project)
		require.Equal(t, 200, h.otlpLogs(key, logData(at, map[string]string{"service.name": "app-" + project}, lines...)).code)
	}
	h.flushLogs()
	count := func(b *client, query string, change m) result {
		q := h.around(change)
		q["query"] = query
		return b.ok("POST", "/orgs/acme/logs/stats", q)
	}
	groups := func(res result) map[string]float64 {
		out := map[string]float64{}
		for _, g := range res.at("groups").([]any) {
			by := []string{}
			for _, v := range g.(m)["by"].([]any) {
				by = append(by, v.(string))
			}
			out[strings.Join(by, " ")] = g.(m)["values"].([]any)[0].([]any)[0].(float64)
		}
		return out
	}
	require.Equal(t, map[string]float64{"app-" + shop: 2, "app-" + lab: 1}, groups(count(owner, "level:error | count by name", nil)))
	require.Equal(t, map[string]float64{shop: 4, lab: 1}, groups(count(owner, "| count by project", nil)))
	require.Equal(t, map[string]float64{"/pay": 2, "/cart": 1}, groups(count(owner, "status:>=500 | top 10 path", nil)))
	res := count(owner, "| p95(duration_ms), max(took) by path every 5m", m{"utcOffset": 120})
	require.EqualValues(t, 300_000, res.at("stepMs"))
	require.Equal(t, "p95(duration_ms), max(took) by path every 5m", res.at("steps"))
	require.Equal(t, []any{
		m{"name": "p95(duration_ms)", "fn": "p95", "field": "duration_ms", "unit": "seconds"}, m{"name": "max(took)", "fn": "max", "field": "took", "unit": "seconds"},
	}, res.at("functions"))
	var pay m
	for _, g := range res.at("groups").([]any) {
		if g.(m)["by"].([]any)[0] == "/pay" {
			pay = g.(m)
		}
	}
	var known []float64
	for _, one := range pay["values"].([]any) {
		for _, v := range one.([]any) {
			if v != nil {
				known = append(known, v.(float64))
			}
		}
	}
	require.Equal(t, []float64{0.1, 2}, known)

	for query, text := range map[string]string{"| stats count()": "stats", "| avg(level)": "avg(level)", "| count every 1s": "1s", "x": "|"} {
		q := h.around(m{"query": query})
		require.Contains(t, owner.do("POST", "/orgs/acme/logs/stats", q).fails(400, "bad_query").text, text)
	}

	// A pattern works at once, for old lines too, and only in its project.
	in := m{"project": shop, "type": "service", "name": "app-" + shop, "pattern": `<ip> - "<method> <path>" <status>`}
	saved := owner.ok("POST", "/orgs/acme/logs/patterns", in)
	require.Equal(t, []any{"ip", "method", "path", "status"}, saved.at("fields"))
	require.Equal(t, map[string]float64{"/pay": 2, "/cart": 1, "/home": 1}, groups(count(owner, "status:>=500 | top 10 path", nil)))
	require.Equal(t, []string{`10.0.0.1 - "GET /home" 503`}, h.messages(owner, m{"query": "status:=503"}))
	fields := owner.ok("POST", "/orgs/acme/logs/fields", h.around(m{"query": "status:503"}))
	require.Equal(t, "pattern", find(t, items(fields), "name", "method")["from"])

	owner.do("POST", "/orgs/acme/logs/patterns", m{"project": shop, "type": "service", "name": "x", "pattern": "<a><b>"}).fails(422, "validation_failed")
	owner.do("POST", "/orgs/acme/logs/patterns", m{"project": "none", "type": "service", "name": "x", "pattern": "<a> x"}).fails(422, "validation_failed")

	// People count and see only what they may read, and a viewer changes nothing.
	ann := invite(h, owner, "ann@example.com", newRole(owner, "Nobody", nil))
	ann.do("POST", "/orgs/acme/logs/stats", h.around(m{"query": "| count"})).fails(403, "forbidden")
	owner.ok("POST", "/orgs/acme/projects/"+lab+"/members", m{"email": "ann@example.com", "role": "viewer"})
	require.Equal(t, map[string]float64{lab: 1}, groups(count(ann, "| count by project", nil)))
	require.Empty(t, ann.ok("GET", "/orgs/acme/logs/patterns", nil).at("items"))
	id := saved.at("id").(string)
	ann.do("DELETE", "/orgs/acme/logs/patterns/"+id, nil).fails(404, "not_found")
	owner.ok("POST", "/orgs/acme/projects/"+shop+"/members", m{"email": "ann@example.com", "role": "viewer"})
	require.Equal(t, false, find(t, items(ann.ok("GET", "/orgs/acme/logs/patterns", nil)), "id", id)["canEdit"])
	ann.do("PUT", "/orgs/acme/logs/patterns/"+id, m{"pattern": "<a> x"}).fails(403, "forbidden")

	owner.ok("PUT", "/orgs/acme/logs/patterns/"+id, m{"pattern": `<ip> - "<verb> <path>" <status>`})
	require.Equal(t, map[string]float64{"GET": 1}, groups(count(owner, "| count by verb", nil)))
	owner.ok("DELETE", "/orgs/acme/logs/patterns/"+id, nil)
	require.Empty(t, groups(count(owner, "| count by verb", nil)))
}
