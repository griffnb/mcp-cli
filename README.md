# mcp-cli

A portable, single-binary gateway to [Model Context Protocol](https://modelcontextprotocol.io) servers, built for AI coding agents (and humans) to shell out to MCP tools without loading full tool schemas into a context window.

A Go rewrite of the original TypeScript/Bun `mcp-cli`, adding:

- **A fully-static binary** (~8 MB, no runtime) for Linux, macOS, and Windows.
- **Automatic OAuth** for remote servers — point it at a Cloudflare Access-protected Worker or an [MCP Server Portal](https://developers.cloudflare.com/cloudflare-one/access-controls/ai-controls/mcp-portals/) and it runs the standard MCP OAuth 2.1 browser flow once, then refreshes silently.
- **A single multiplexing daemon** that keeps every server session (stdio children + HTTP/OAuth) warm across invocations.

## Install

```bash
curl -fsSL https://raw.githubusercontent.com/griffnb/mcp-cli/main/install.sh | bash
```

Or `go install github.com/griffnb/mcp-cli/cmd/mcp-cli@latest`.

## Configuration

mcp-cli reads the **same config Claude Code uses** — no separate file to maintain:

- Project scope: `.mcp.json` at the project root (walked up from the cwd).
- User scope: the `mcpServers` block in `~/.claude.json`.

Project entries override user entries. Override discovery with `-c/--config <path>` or `$MCP_CONFIG_PATH`.

```jsonc
{
  "mcpServers": {
    "github":  { "command": "npx", "args": ["-y", "github-mcp"], "env": { "TOKEN": "${GH_TOKEN}" } },
    "company": { "url": "https://team.example.com/mcp" }   // Cloudflare/OAuth: auto-detected, zero config
  }
}
```

Per-server extensions (ignored by Claude Code): `allowedTools` / `disabledTools` glob filters (disabled wins), and an optional `auth` block:

```jsonc
"internal": {
  "url": "https://internal.example.com/mcp",
  "auth": { "mode": "oauth", "scopes": ["mcp:read"], "clientId": "pre-registered", "tokenStore": "file" }
}
```

`mode` accepts `oauth` (or `cloudflare` as an alias), `none`, or `header`. Auto-detection (the default) tries unauthenticated and runs OAuth on a `401`, so Cloudflare servers need nothing extra.

### Legacy `mcp-remote` configs

The many copy-paste configs that bridge a remote server through Node —

```jsonc
"civitas": { "command": "npx", "args": ["-y", "mcp-remote@latest", "https://mcp.example.com/mcp"] }
```

— work **unchanged**. mcp-cli recognizes the `mcp-remote` (and `mcp-remote-client`) bridge pattern (via `npx`/`bunx`/`pnpm dlx`/global, with or without a pinned `@version`), extracts the URL and any `--header` values, and connects to it as a native remote server doing its own OAuth — no Node, no `mcp-remote`. Anything it can't confidently parse is left to run as a normal stdio command.

## Commands

```
mcp-cli                       # list configured servers and their tools
mcp-cli info <server> [tool]  # server details, or a tool's input schema
mcp-cli grep "<glob>"         # search tools across all servers (*, ?, **)
mcp-cli call <server> <tool> '{json}'   # call a tool (also: server/tool, or args on stdin)

mcp-cli login <server>        # authenticate to a remote server (browser)
mcp-cli logout <server>       # delete stored tokens
mcp-cli auth status [server]  # show token state

mcp-cli daemon start|stop|status
```

`--json` emits raw JSON for piping to `jq`. Exit codes: `0` ok, `1` client/usage, `2` server/tool error, `3` network.

## Authentication

For a remote MCP server behind OAuth (Cloudflare Access, MCP Portals, or any spec-compliant server), the first `call`/`info` opens a browser for consent, stores the token under `~/.config/mcp/tokens/` (mode `0600`), and refreshes it automatically thereafter. Pre-authenticate non-interactively-blocked agents with `mcp-cli login <server>`. Use `--no-browser` to print the URL instead of opening one (headless/SSH).

## Daemon

A single background daemon holds all live sessions and routes every request, so repeated calls reuse warm stdio children and cached tokens (sub-10ms after the first call). It is spawned automatically and idles out after `MCP_DAEMON_TIMEOUT` seconds. Set `MCP_NO_DAEMON=1` to always connect directly.

## Environment

`MCP_CONFIG_PATH`, `MCP_TIMEOUT`, `MCP_CONCURRENCY`, `MCP_MAX_RETRIES`, `MCP_RETRY_DELAY`, `MCP_NO_DAEMON`, `MCP_DAEMON_TIMEOUT`, `MCP_DEBUG`, `MCP_STRICT_ENV`, `NO_COLOR`.
