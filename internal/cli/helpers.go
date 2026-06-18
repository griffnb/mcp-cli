package cli

import (
	"fmt"
	"strings"
)

// parseServerTool accepts both "server tool" (two args) and "server/tool"
// (one arg) forms, returning the server and tool (tool may be empty).
func parseServerTool(args []string) (server, tool string) {
	switch len(args) {
	case 1:
		if s, t, ok := strings.Cut(args[0], "/"); ok {
			return s, t
		}
		return args[0], ""
	default:
		// args[0] may itself be "server/tool"; a trailing arg wins as the tool.
		server = args[0]
		if s, t, ok := strings.Cut(server, "/"); ok {
			server, tool = s, t
		}
		if args[1] != "" {
			tool = args[1]
		}
		return server, tool
	}
}

func errUnknownServer(name string) error {
	return fmt.Errorf("unknown server %q (run `mcp-cli` to list configured servers)", name)
}

func errToolFailed(tool string) error {
	return fmt.Errorf("tool %q returned an error result", tool)
}

func errStdioNoAuth(name string) error {
	return fmt.Errorf("server %q is a local stdio server; OAuth login does not apply", name)
}

// firstLine returns the first line of s, for compact one-line summaries.
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
