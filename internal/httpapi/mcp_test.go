package httpapi

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/ptrace"
)

type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}

// assistant connects a program with a language model.
func (h *hub) assistant(token string) *mcp.ClientSession {
	h.t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h.h.ServeHTTP(w, r) }))
	h.t.Cleanup(srv.Close)
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	s, err := c.Connect(h.t.Context(), &mcp.StreamableClientTransport{Endpoint: srv.URL + pathMCP, HTTPClient: &http.Client{Transport: bearer(token)}, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
	require.NoError(h.t, err)
	h.t.Cleanup(func() { _ = s.Close() })
	return s
}

func use(t *testing.T, s *mcp.ClientSession, name string, args m) (text string, failed bool) {
	t.Helper()
	res, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err, name)
	return res.Content[0].(*mcp.TextContent).Text, res.IsError
}

func newAPIToken(b *client, scope string) string {
	b.h.t.Helper()
	return b.ok("POST", "/orgs/acme/api-tokens", m{"name": scope, "scope": scope, "days": 30}).at("token").(string)
}

// contents is everything in the database except the last use of tokens.
func (h *hub) contents() string {
	h.t.Helper()
	raw, err := sql.Open("sqlite", h.path)
	require.NoError(h.t, err)
	defer func() { _ = raw.Close() }()
	read := func(query string) (out []string) {
		rows, err := raw.QueryContext(h.t.Context(), query)
		require.NoError(h.t, err)
		defer func() { _ = rows.Close() }()
		cols, err := rows.Columns()
		require.NoError(h.t, err)
		for rows.Next() {
			row, to := make([]any, len(cols)), make([]any, len(cols))
			for i := range row {
				to[i] = &row[i]
			}
			require.NoError(h.t, rows.Scan(to...))
			out = append(out, fmt.Sprintf("%v", row))
		}
		require.NoError(h.t, rows.Err())
		sort.Strings(out)
		return out
	}
	var b strings.Builder
	for _, name := range read("SELECT name FROM sqlite_master WHERE type = 'table'") {
		name = strings.Trim(name, "[]")
		if name != "api_tokens" {
			fmt.Fprintln(&b, name, read(`SELECT * FROM "`+name+`"`))
		}
	}
	return b.String()
}

func TestMCP(t *testing.T) {
	h, b := ready(t)
	broken(h, b)
	b.do("POST", "/orgs/acme/ai/messages", m{"text": "hello"}).fails(409, "ai_off") // it works without a provider
	_, traced := newKey(b, "traces", nil)
	require.Equal(t, 200, h.spans(traced, 1, h.now().Add(-time.Minute), "api", nil, testSpan{id: 1, name: "GET /cart", kind: ptrace.SpanKindServer, took: 100 * ms, failed: true, more: m{"db": "postgres://app:hunter2@10.1.2.3/shop"}}).code)
	h.flushTraces()
	b.ok("PATCH", "/instance/modules", m{"clusters": true})
	_, agents := newAgentKey(b, "kubernetes", nil)
	require.True(t, h.told(agents, kubeCluster("uid-1")).GetOn())
	s := h.assistant(newAPIToken(b, "admin"))
	require.Contains(t, s.InitializeResult().Instructions, "container_events first")

	list, err := s.ListTools(t.Context(), nil)
	require.NoError(t, err)
	args := map[string]m{
		"promql_query": {"query": `container_memory_rss_bytes{container="api"}`}, "promql_range": {"query": "container_memory_rss_bytes", "from": "-10m"},
		"find_metrics": {}, "logs_search": {"name": []string{"api"}}, "logs_histogram": {"name": "api"}, "logs_count": {"query": "| count, uniq(host) by name every auto"}, "list_hosts": {}, "get_host": {"host": "worker-01"}, "top_processes": {"host": "worker-01", "from": "-1h"},
		"list_containers": {"failing": true}, "get_container": {"host": "worker-01", "name": "api"}, "container_events": {"host": "worker-01", "name": "api"},
		"search_traces": {"service": []string{"api"}, "order": "slow"}, "get_trace": {"id": traceID(1)}, "list_alerts": {}, "alert_history": {}, "list_checks": {}, "get_clusters": {"namespace": "shop"}, "search": {"text": "worker"},
	}
	before, answers := h.contents(), map[string]string{}
	for _, tool := range list.Tools {
		require.True(t, tool.Annotations.ReadOnlyHint, tool.Name)
		require.False(t, *tool.Annotations.DestructiveHint, tool.Name)
		in, ok := args[tool.Name]
		require.True(t, ok, tool.Name)
		text, failed := use(t, s, tool.Name, in)
		require.False(t, failed, "%s: %s", tool.Name, text)
		answers[tool.Name] = text
	}
	require.Len(t, answers, len(args))
	require.Equal(t, before, h.contents(), "even a token of an administrator only reads here")

	require.Contains(t, answers["container_events"], "exit code 137")
	require.Contains(t, answers["promql_query"], "460")
	require.Contains(t, answers["logs_search"], "postgres://app:***@addr-worker-01/shop", "secrets and addresses are hidden")
	require.Contains(t, answers["logs_search"], "Page for the person: https://hub.example.com/logs?from=")
	require.Contains(t, answers["logs_search"], "(Europe/Kyiv)")
	require.Contains(t, answers["search_traces"], traceID(1)+" 100ms, 1, 1; api: GET /cart 100ms; api 100ms")
	require.Contains(t, answers["search_traces"], "Page for the person: https://hub.example.com/traces?from=")
	require.Contains(t, answers["get_trace"], "+0s 100ms own 100ms api [server] GET /cart ERROR no stock")
	require.Contains(t, answers["get_trace"], "exception.type=StockError")
	require.Contains(t, answers["get_trace"], "db=postgres://app:***@", "attributes are hidden like texts of logs")
	require.Contains(t, answers["logs_count"], "api count every 30s:")
	require.Contains(t, answers["logs_count"], "q=%7C+count", "the page shows the same count")

	require.Contains(t, answers["get_clusters"], "shop/api: 1 of 2, image shop/api:2, reason exit: OOMKilled")
	require.Contains(t, answers["get_clusters"], "shop/web: 1 of 1, image shop/web:2, reason image: not found; the update is stuck, the old version works")
	require.Contains(t, answers["get_clusters"], "shop/backup: CronJob, the last run has failed")
	require.Contains(t, answers["get_clusters"], "n2: worker, ready, runs out of disk")
	require.Contains(t, answers["get_clusters"], "The agent may not read jobs")

	for _, name := range []string{"make_chart", "restart_container"} {
		res, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: m{}})
		require.True(t, err != nil || res.IsError, name)
	}
	text, failed := use(t, s, "promql_query", m{"query": "sum("})
	require.True(t, failed, text)
	text, failed = use(t, s, "logs_search", m{"from": "yesterday-ish"})
	require.True(t, failed, text)

	b.ok("PATCH", "/orgs/acme/settings/ai", m{"sendIps": true, "maskSecrets": false})
	text, _ = use(t, s, "logs_search", m{"name": []string{"api"}})
	require.Contains(t, text, "postgres://app:hunter2@10.1.2.3/shop", "the organization decides what models see")
	b.ok("PATCH", "/orgs/acme/settings/ai", m{"sendLogs": false})
	list, err = h.assistant(newAPIToken(b, "read")).ListTools(t.Context(), nil) // a client keeps the list for some minutes
	require.NoError(t, err)
	_, err = s.CallTool(t.Context(), &mcp.CallToolParams{Name: "logs_search"})
	require.ErrorContains(t, err, "unknown tool")
	for _, tool := range list.Tools {
		require.NotContains(t, tool.Name, "logs_")
		require.NotContains(t, tool.Name, "trace")
	}

	b.ok("PATCH", "/instance/modules", m{"checks": false, "clusters": false})
	list, err = h.assistant(newAPIToken(b, "read")).ListTools(t.Context(), nil)
	require.NoError(t, err)
	for _, tool := range list.Tools {
		require.NotContains(t, tool.Name, "check")
		require.NotContains(t, tool.Name, "cluster")
	}
	_, err = s.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_checks"})
	require.ErrorContains(t, err, "unknown tool")
}

func TestMCPRights(t *testing.T) {
	h, b := ready(t)
	broken(h, b)
	shop := newProject(b, "Shop")
	require.NotEmpty(t, shop)

	open := func(headers ...string) result {
		req := httptest.NewRequest("POST", "https://hub.example.com"+pathMCP, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		for i := 0; i < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}
		return b.send(req, func(*http.Cookie) bool { return true })
	}
	res := open()
	res.fails(401, "unauthorized") // the cookies of the browser do not count
	require.Equal(t, "Bearer", res.header.Get("WWW-Authenticate"))
	open("Authorization", "Bearer kz_api_wrong").fails(401, "unauthorized")
	require.Equal(t, 404, b.open("/.well-known/oauth-protected-resource").code, "not a page of the UI")

	token := newAPIToken(b, "read")
	require.Contains(t, open("Authorization", "Bearer "+token).text, `"promql_query"`)
	req := httptest.NewRequest("GET", "https://hub.example.com"+pathMCP, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	require.Equal(t, 405, b.send(req, func(*http.Cookie) bool { return false }).code)
	listen := httptest.NewRequest("POST", "https://hub.example.com"+pathMCP, strings.NewReader(
		`{"jsonrpc":"2.0","id":1,"method":"subscriptions/listen","params":{"notifications":{"toolsListChanged":true},"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"x","version":"1"},"io.modelcontextprotocol/clientCapabilities":{}}}}`))
	for k, v := range map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream", "Authorization": "Bearer " + token, "MCP-Protocol-Version": "2026-07-28", "Mcp-Method": "subscriptions/listen"} {
		listen.Header.Set(k, v)
	}
	require.Contains(t, b.send(listen, func(*http.Cookie) bool { return false }).text, `"resultType":"complete"`, "there is nothing to wait for, so the connection ends")

	// A token has no more rights than the person who made it: here a role that sees only alerts.
	ed := invite(h, b, "ed@example.com", newRole(b, "Alerts", m{"alerts": "read", "org": "write"}))
	s := h.assistant(newAPIToken(ed, "admin"))
	for name, args := range map[string]m{"list_hosts": {}, "get_host": {"host": "worker-01"}, "promql_query": {"query": "up"}, "logs_search": {}} {
		text, failed := use(t, s, name, args)
		require.True(t, failed, "%s: %s", name, text)
		require.NotContains(t, text, "10.1.2.3")
	}
	_, failed := use(t, s, "list_alerts", nil)
	require.False(t, failed)

	// The allowlist of addresses holds here too.
	b.ok("PATCH", "/orgs/acme/settings/security", m{"ipAllowlist": []string{b.ip}})
	_, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_alerts"})
	require.Error(t, err)
}
