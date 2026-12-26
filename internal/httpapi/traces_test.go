package httpapi

import (
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/pcommon"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.opentelemetry.io/collector/pdata/ptrace/ptraceotlp"

	"github.com/mihashiradev/kazami/pkg/agentproto"
)

type testSpan struct {
	id, parent byte
	name       string
	kind       ptrace.SpanKind
	after      time.Duration // from the start of the trace
	took       time.Duration
	failed     bool
	more       m // attributes
}

func traceID(n byte) string { return hex.EncodeToString(append(make([]byte, 15), n)) }

// spans sends a part of a trace as a program does.
func (h *hub) spans(key string, trace byte, at time.Time, service string, resource map[string]string, list ...testSpan) result {
	h.t.Helper()
	td := ptrace.NewTraces()
	rs := td.ResourceSpans().AppendEmpty()
	rs.Resource().Attributes().PutStr("service.name", service)
	for k, v := range resource {
		rs.Resource().Attributes().PutStr(k, v)
	}
	scope := rs.ScopeSpans().AppendEmpty()
	scope.Scope().SetName("net/http")
	for _, x := range list {
		s := scope.Spans().AppendEmpty()
		s.SetTraceID(pcommon.TraceID{15: trace})
		s.SetSpanID(pcommon.SpanID{7: x.id})
		if x.parent != 0 {
			s.SetParentSpanID(pcommon.SpanID{7: x.parent})
		}
		s.SetName(x.name)
		s.SetKind(x.kind)
		s.SetStartTimestamp(pcommon.NewTimestampFromTime(at.Add(x.after)))
		s.SetEndTimestamp(pcommon.NewTimestampFromTime(at.Add(x.after + x.took)))
		s.Attributes().PutStr("http.route", "/cart")
		s.Attributes().PutInt("http.response.status_code", 200)
		for k, v := range x.more {
			s.Attributes().PutStr(k, v.(string))
		}
		if x.failed {
			s.Status().SetCode(ptrace.StatusCodeError)
			s.Status().SetMessage("no stock")
			e := s.Events().AppendEmpty()
			e.SetName("exception")
			e.SetTimestamp(pcommon.NewTimestampFromTime(at.Add(x.after)))
			e.Attributes().PutStr("exception.type", "StockError")
		}
	}
	raw, err := ptraceotlp.NewExportRequestFromTraces(td).MarshalProto()
	require.NoError(h.t, err)
	return h.request("/otlp/v1/traces", key, "application/x-protobuf", raw)
}

func (h *hub) flushTraces() {
	h.t.Helper()
	keys, err := h.deps.Stores.Keys()
	require.NoError(h.t, err)
	for _, k := range keys {
		if ref, err := h.deps.Stores.ReadTraces(h.t.Context(), k); err == nil {
			ref.Flush()
			ref.Release()
		}
	}
}

func (h *hub) traceQuery(more m) m {
	out := m{"from": h.now().Add(-time.Hour), "to": h.now()}
	for k, v := range more {
		out[k] = v
	}
	return out
}

const ms = time.Millisecond

func TestTraces(t *testing.T) {
	h, owner := ready(t)
	shop, bank := newProject(owner, "Shop"), newProject(owner, "Bank")
	_, shopKey := newKey(owner, "shop", shop)
	_, bankKey := newKey(owner, "bank", bank)
	_, agent := newAgentKey(owner, "agent", bank)
	box := box("pay-1", "running", 1, func(c *agentproto.Container) { c.Id = "0123456789abcdef0123" })
	h.reported(agent, reportOf("web-01", box))

	at := h.now().Add(-10 * time.Minute)
	require.Equal(t, 200, h.spans(shopKey, 1, at, "web", nil,
		testSpan{id: 1, name: "GET /cart", kind: ptrace.SpanKindServer, took: 100 * ms},
		testSpan{id: 2, parent: 1, name: "POST", kind: ptrace.SpanKindClient, after: 10 * ms, took: 80 * ms}).code)
	require.Equal(t, 200, h.spans(bankKey, 1, at, "pay", map[string]string{"host.name": "0123456789ab", "service.namespace": "bank"},
		testSpan{id: 3, parent: 2, name: "POST /pay", kind: ptrace.SpanKindServer, after: 20 * ms, took: 60 * ms, failed: true}).code)
	require.Equal(t, 200, h.spans(shopKey, 2, at.Add(time.Minute), "web", nil, testSpan{id: 1, name: "GET /", kind: ptrace.SpanKindServer, took: 5 * ms}).code)
	old := h.spans(shopKey, 3, h.now().Add(-30*24*time.Hour), "web", nil, testSpan{id: 1, name: "GET /", kind: ptrace.SpanKindServer})
	require.Equal(t, 200, old.code)
	require.Contains(t, old.text, "too_old: 1")
	h.flushTraces()

	// A person who sees everything.
	found := owner.ok("POST", "/orgs/acme/traces/search", h.traceQuery(nil))
	list := found.at("traces").([]any)
	require.Len(t, list, 2)
	require.Nil(t, found.at("next"))
	require.Equal(t, traceID(2), list[0].(m)["id"])
	first := list[1].(m)
	require.Equal(t, traceID(1), first["id"])
	require.InDelta(t, 3, first["spans"], 0)
	require.InDelta(t, 1, first["errors"], 0)
	require.Equal(t, "GET /cart", first["root"].(m)["name"])
	failed := owner.ok("POST", "/orgs/acme/traces/search", h.traceQuery(m{"status": "error", "minMs": 50, "query": "exception.type:x"}))
	require.Empty(t, failed.at("traces"))
	failed = owner.ok("POST", "/orgs/acme/traces/search", h.traceQuery(m{"status": "error", "minMs": 50, "query": "http.route:/ca*", "project": []string{bank}, "order": "slow"}))
	require.InDelta(t, 3, failed.at("traces").([]any)[0].(m)["spans"], 0, "a trace is shown whole")
	owner.do("POST", "/orgs/acme/traces/search", h.traceQuery(m{"query": "duration:>fast"})).fails(400, "bad_query")

	full := owner.ok("GET", "/orgs/acme/traces/"+traceID(1), nil)
	spans := full.at("spans").([]any)
	require.Len(t, spans, 3)
	require.InDelta(t, 100*ms, full.at("durationNs"), 0)
	pay := spans[2].(m)
	require.Equal(t, []any{"web-01", "pay-1", "no stock", bank, false}, []any{pay["host"], pay["container"], pay["message"], pay["project"], pay["gap"]}, "the hub knows the container by its id")
	require.InDelta(t, 2, pay["depth"], 0)
	require.InDelta(t, 20*ms, spans[1].(m)["ownNs"], 0)
	require.Equal(t, "StockError", pay["events"].([]any)[0].(m)["attrs"].(m)["exception.type"])
	owner.do("GET", "/orgs/acme/traces/"+traceID(9), nil).fails(404, "trace_not_found")
	owner.do("GET", "/orgs/acme/traces/nope", nil).fails(404, "trace_not_found")

	hist := owner.ok("POST", "/orgs/acme/traces/histogram", h.traceQuery(m{"buckets": 60}))
	require.InDelta(t, 3, hist.at("spans"), 0)
	require.InDelta(t, 1, hist.at("errors"), 0)
	ops := items(owner.ok("POST", "/orgs/acme/traces/operations", h.traceQuery(m{"service": []string{"pay"}})))
	require.Len(t, ops, 1)
	require.Equal(t, "POST /pay", ops[0]["name"])

	// A person of one project sees only its part, and is not told whose the rest is.
	nobody := newRole(owner, "Nobody", m{})
	owner.ok("POST", "/orgs/acme/invites", m{"emails": []string{"dev@example.com"}, "role": nobody, "projects": []m{{"id": bank, "role": "viewer"}}})
	dev := h.client()
	dev.ok("POST", "/invites/"+strings.TrimPrefix(h.mail.Next().Link(), "https://hub.example.com/invite/"), m{"name": "Dev", "password": guestPassword})
	dev.signedIn()
	list = dev.ok("POST", "/orgs/acme/traces/search", h.traceQuery(nil)).at("traces").([]any)
	require.Len(t, list, 1)
	require.Nil(t, list[0].(m)["root"])
	require.InDelta(t, 1, list[0].(m)["spans"], 0)
	part := dev.ok("GET", "/orgs/acme/traces/"+traceID(1), nil)
	require.Len(t, part.at("spans"), 1)
	require.Equal(t, true, part.at("spans").([]any)[0].(m)["gap"])
	require.NotContains(t, part.text, shop)
	dev.do("GET", "/orgs/acme/traces/"+traceID(2), nil).fails(404, "trace_not_found")
	dev.do("PATCH", "/instance/modules", m{"traces": false}).fails(403, "forbidden")

	// The source knows about its traces.
	h.deps.Ingest.WriteCounts(t.Context())
	src := items(owner.ok("GET", "/orgs/acme/sources", nil))
	require.Len(t, src, 2)
	require.Equal(t, []any{"traces"}, src[0]["signals"])

	// Turned off: programs hear that nobody needs traces, and what is stored stays.
	owner.ok("PATCH", "/instance/modules", m{"traces": false})
	require.Equal(t, 404, h.spans(shopKey, 4, h.now(), "web", nil, testSpan{id: 1, name: "GET /", kind: ptrace.SpanKindServer}).code)
	require.Equal(t, false, owner.ok("GET", "/instance/status", nil).at("traces"))
	require.Equal(t, false, owner.ok("GET", "/me", nil).at("org", "traces"))
	owner.ok("GET", "/orgs/acme/traces/"+traceID(1), nil)
	owner.ok("DELETE", "/instance/traces", nil)
	owner.do("GET", "/orgs/acme/traces/"+traceID(1), nil).fails(404, "trace_not_found")
	owner.ok("PATCH", "/instance/modules", m{"traces": true})
	require.Equal(t, 200, h.spans(shopKey, 4, h.now(), "web", nil, testSpan{id: 1, name: "GET /", kind: ptrace.SpanKindServer}).code)
}

// Services without metrics of their own get them from traces.
func TestRequestsFromTraces(t *testing.T) {
	h, b := ready(t)
	shop := newProject(b, "Shop")
	_, key := newKey(b, "k", shop)
	send := func(service string, n int, failed bool) {
		h.t.Helper()
		list := make([]testSpan, n)
		for i := range list {
			list[i] = testSpan{id: byte(i + 1), name: "GET /cart", kind: ptrace.SpanKindServer, took: 60 * ms, failed: failed}
		}
		require.Equal(t, 200, h.spans(key, 1, h.now(), service, nil, list...).code)
	}
	for range 5 {
		send("web", 9, false)
		send("web", 3, true)
		send("api", 7, false)
		h.requestsOf(key, "api", 10) // it counts itself
		h.deps.Ingest.WriteCounts(t.Context())
		h.wait(15 * time.Second)
	}
	h.wait(-15 * time.Second)
	require.Equal(t, map[string]string{"STATUS_CODE_UNSET": "45", "STATUS_CODE_ERROR": "15"}, values(b, `traces_spanmetrics_calls_total{service="web",project="`+shop+`"}`, "status_code"))
	require.Equal(t, map[string]string{"0.05": "0", "0.075": "45"}, values(b, `traces_spanmetrics_duration_seconds_bucket{service="web",status_code="STATUS_CODE_UNSET",le=~"0.05|0.075"}`, "le"))
	list := serviceList(b)
	web := list["/web@[]"]["requests"].(m)
	require.InDelta(t, 25, web["errors"], 0.1)
	require.InDelta(t, 0.2, web["rate"], 0.05)
	require.InDelta(t, 0.074, web["latency"], 0.002)
	require.InDelta(t, 0, list["/api@[]"]["requests"].(m)["rate"], 0.01, "its own numbers win")

	// Somebody else counts the requests of a program already, so the hub stops.
	h.metrics(key, "", sample(h.now(), 1, "__name__", "traces_spanmetrics_calls_total", "service", "web", "span_name", "x"))
	send("web", 9, false)
	h.deps.Ingest.WriteCounts(t.Context())
	require.Equal(t, map[string]string{"STATUS_CODE_UNSET": "45", "STATUS_CODE_ERROR": "15"}, values(b, `traces_spanmetrics_calls_total{service="web",span_name="GET /cart"}`, "status_code"))
}
