// How to connect an AI assistant to the hub over MCP. The token itself is not written to files, so that it does not end up
// in a repository together with the settings.
const json = (x) => JSON.stringify(x, null, 2)
const bearer = (token) => ({ Authorization: `Bearer ${token}` })

export const MCP_CLIENTS = [
  {
    id: 'claude',
    label: 'Claude Code',
    code: (url) => `claude mcp add --transport http kazami ${url} \\\n  --header "Authorization: Bearer $KAZAMI_TOKEN"`,
  },
  {
    id: 'cursor',
    label: 'Cursor',
    file: '~/.cursor/mcp.json',
    code: (url) => json({ mcpServers: { kazami: { url, headers: bearer('${env:KAZAMI_TOKEN}') } } }),
  },
  {
    id: 'vscode',
    label: 'VS Code',
    file: '.vscode/mcp.json',
    // VS Code asks for the token itself on first start and saves it
    code: (url) =>
      json({
        inputs: [{ type: 'promptString', id: 'kazami-token', description: 'Kazami API token', password: true }],
        servers: { kazami: { type: 'http', url, headers: bearer('${input:kazami-token}') } },
      }),
  },
]
