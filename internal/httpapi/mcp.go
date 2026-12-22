package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mihashiradev/kazami/internal/apperr"
	"github.com/mihashiradev/kazami/internal/llm"
	"github.com/mihashiradev/kazami/internal/service/ai"
	"github.com/mihashiradev/kazami/internal/version"
)

const (
	pathMCP    = "/mcp"
	maxBodyMCP = 256 << 10
	toolsTTL   = 5 * time.Minute
)

type mcpKey struct{}

// mcp serves the Model Context Protocol: programs with a language model, like Claude or Cursor, read
// the data of the organization of an API token. There are no sessions: every request brings the token.
func (a *api) mcp() http.Handler {
	protocol := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		tools, _ := r.Context().Value(mcpKey{}).(*ai.Outside)
		return a.mcpServer(tools)
	}, &mcp.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true, Logger: a.Log, MaxRequestBodyBytes: maxBodyMCP, PropagateRequestCancellation: true,
		// It is against pages that reach a server without a password through the browser. Here nothing
		// works without a token, and the hub behind a proxy on the same machine has a public name.
		DisableLocalhostProtection: true,
	})
	rt := route{access: tokenOrg}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := &call{w: w, r: r, client: a.clientOf(r)}
		err := a.admit(rt, c)
		if err == nil {
			var tools *ai.Outside
			if tools, err = a.AI.Outside(r.Context(), c.who, c.org); err == nil {
				rc := http.NewResponseController(w)
				_ = rc.SetReadDeadline(time.Now().Add(bodyTimeout)) // tests do not support it
				defer func() { _ = rc.SetReadDeadline(time.Time{}) }()
				w.Header().Set("Cache-Control", "no-store")
				protocol.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), mcpKey{}, tools)))
				return
			}
		}
		var known *apperr.Error
		if errors.As(err, &known) && known.Status == http.StatusUnauthorized {
			w.Header().Set("WWW-Authenticate", "Bearer")
		}
		a.fail(w, r, err)
	})
}

func (a *api) mcpServer(tools *ai.Outside) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "kazami", Title: "Kazami", Version: version.Version, WebsiteURL: a.PublicURL.String()}, &mcp.ServerOptions{
		Instructions: ai.OutsideHelp, Logger: a.Log, Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{}},
		SetCacheable: func(_ context.Context, _ mcp.Request, c *mcp.Cacheable) {
			c.TTLMs, c.CacheScope = int(toolsTTL.Milliseconds()), "private" // the list depends on the organization
		},
	})
	for _, t := range tools.Tools() {
		s.AddTool(mcpTool(t), func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			text, ok, err := tools.Use(ctx, t.Name, req.Params.Arguments)
			if err != nil {
				a.Log.ErrorContext(ctx, "a tool of MCP failed", "tool", t.Name, "error", err)
				text = "it did not work because of an error of the hub"
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}, IsError: !ok}, nil
		})
	}
	return s
}

func mcpTool(t llm.Tool) *mcp.Tool {
	schema := map[string]any{"type": "object", "properties": t.Properties, "additionalProperties": false}
	if len(t.Required) > 0 {
		schema["required"] = t.Required
	}
	raw, _ := json.Marshal(schema) // plain values always encode
	no := false
	return &mcp.Tool{
		Name: t.Name, Description: t.Description, InputSchema: json.RawMessage(raw),
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, DestructiveHint: &no, OpenWorldHint: &no},
	}
}
