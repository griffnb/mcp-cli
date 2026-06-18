package config

import (
	"path"
	"slices"
	"strings"
)

// normalizeLegacyRemote rewrites a stdio server that is really an `mcp-remote`
// (or compatible) bridge into a native remote server, so the binary does the
// OAuth itself instead of spawning Node. This makes the many copy-paste
// `npx -y mcp-remote <url>` configs in the wild work unchanged.
//
// It is conservative: it only rewrites when it can both identify the bridge
// package AND extract an http(s) URL. Otherwise the server is left as-is and
// runs as a normal stdio command.
func normalizeLegacyRemote(s *Server) {
	if s.Command == "" || s.URL != "" {
		return
	}
	if !isRemoteBridge(s.Command, s.Args) {
		return
	}
	url, headers := parseBridgeArgs(s.Args)
	if url == "" {
		return // can't find the endpoint; leave it to run as stdio
	}

	s.URL = url
	s.Command = ""
	s.Args = nil
	s.Env = nil // env was for the bridge process; irrelevant to a direct connection
	if len(headers) > 0 {
		if s.Headers == nil {
			s.Headers = map[string]string{}
		}
		for k, v := range headers {
			if _, ok := s.Headers[k]; !ok {
				s.Headers[k] = v
			}
		}
	}
}

// isRemoteBridge reports whether command+args invoke a known remote-MCP stdio
// bridge (mcp-remote / mcp-remote-client), however it's launched (npx, bunx,
// pnpm dlx, a global binary, npm: specifier, pinned @version, .cmd shim).
func isRemoteBridge(command string, args []string) bool {
	return isBridgePackage(command) || slices.ContainsFunc(args, isBridgePackage)
}

func isBridgePackage(tok string) bool {
	tok = strings.TrimPrefix(tok, "npm:")
	tok = path.Base(tok)
	tok = strings.TrimSuffix(tok, ".cmd")
	tok = strings.TrimSuffix(tok, ".exe")
	if i := strings.LastIndexByte(tok, '@'); i > 0 { // strip @version (not a scope)
		tok = tok[:i]
	}
	switch tok {
	case "mcp-remote", "mcp-remote-client":
		return true
	}
	return false
}

// parseBridgeArgs extracts the target URL and any --header values from an
// mcp-remote argument list. Other flags (callback port, --transport, --host,
// --allow-http, npx flags) are ignored — the native client negotiates those.
func parseBridgeArgs(args []string) (url string, headers map[string]string) {
	headers = map[string]string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--header" && i+1 < len(args):
			addHeader(headers, args[i+1])
			i++
		case strings.HasPrefix(a, "--header="):
			addHeader(headers, strings.TrimPrefix(a, "--header="))
		case url == "" && (strings.HasPrefix(a, "https://") || strings.HasPrefix(a, "http://")):
			url = a
		}
	}
	if len(headers) == 0 {
		headers = nil
	}
	return url, headers
}

// addHeader parses a "Name: Value" or "Name:Value" header spec.
func addHeader(h map[string]string, spec string) {
	name, value, ok := strings.Cut(spec, ":")
	if !ok {
		return
	}
	name = strings.TrimSpace(name)
	value = strings.TrimSpace(value)
	if name != "" {
		h[name] = value
	}
}
