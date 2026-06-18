package config

import "github.com/griffnb/mcp-cli/internal/glob"

// ToolAllowed applies the server's allowedTools/disabledTools globs to a tool
// name. disabledTools takes precedence. An empty allowedTools means "all
// allowed"; a non-empty allowedTools means "only matching tools".
func (s *Server) ToolAllowed(tool string) bool {
	for _, pat := range s.DisabledTools {
		if glob.Match(pat, tool) {
			return false
		}
	}
	if len(s.AllowedTools) == 0 {
		return true
	}
	for _, pat := range s.AllowedTools {
		if glob.Match(pat, tool) {
			return true
		}
	}
	return false
}
