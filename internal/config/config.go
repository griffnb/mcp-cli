// Package config loads MCP server definitions from the same files Claude Code
// uses: the project-scoped .mcp.json and the user-scoped ~/.claude.json. There
// is intentionally no bespoke config format — both use the {"mcpServers": {...}}
// shape, so the binary sees exactly what Claude Code sees.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// AuthMode controls how a remote server is authenticated.
type AuthMode string

const (
	// AuthAuto is the default: try unauthenticated, run OAuth on a 401.
	AuthAuto AuthMode = ""
	// AuthOAuth forces the OAuth 2.1 flow.
	AuthOAuth AuthMode = "oauth"
	// AuthNone disables auth entirely (only static headers are sent).
	AuthNone AuthMode = "none"
	// AuthHeader uses only the static headers (alias for none, kept explicit).
	AuthHeader AuthMode = "header"
)

// Auth is the optional per-server override block. It is never required:
// a bare url server auto-detects OAuth on a 401. Claude Code ignores this
// unknown key, so adding it keeps the file compatible.
type Auth struct {
	Mode       AuthMode `json:"mode,omitempty"`
	Scopes     []string `json:"scopes,omitempty"`
	ClientID   string   `json:"clientId,omitempty"`
	TokenStore string   `json:"tokenStore,omitempty"` // "file" | "keychain"
}

// normalizedMode resolves aliases ("cloudflare" -> oauth) to a canonical mode.
func (a *Auth) normalizedMode() AuthMode {
	if a == nil {
		return AuthAuto
	}
	switch strings.ToLower(string(a.Mode)) {
	case "cloudflare", "oauth":
		return AuthOAuth
	case "none":
		return AuthNone
	case "header":
		return AuthHeader
	default:
		return AuthAuto
	}
}

// Server is a single MCP server definition. A server is either stdio
// (Command set) or remote (URL set), never both.
type Server struct {
	Name string `json:"-"`

	// stdio transport
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`

	// remote transport
	Type    string            `json:"type,omitempty"` // "http" | "sse" (informational)
	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`

	// filtering + auth (mcp-cli extensions; ignored by Claude Code)
	AllowedTools  []string `json:"allowedTools,omitempty"`
	DisabledTools []string `json:"disabledTools,omitempty"`
	Auth          *Auth    `json:"auth,omitempty"`
}

// IsRemote reports whether the server uses an HTTP transport.
func (s *Server) IsRemote() bool { return s.URL != "" }

// AuthMode returns the resolved auth mode for the server.
func (s *Server) AuthMode() AuthMode { return s.Auth.normalizedMode() }

// Validate enforces the command-XOR-url rule.
func (s *Server) Validate() error {
	switch {
	case s.Command == "" && s.URL == "":
		return fmt.Errorf("server %q: must set either \"command\" (stdio) or \"url\" (remote)", s.Name)
	case s.Command != "" && s.URL != "":
		return fmt.Errorf("server %q: cannot set both \"command\" and \"url\"", s.Name)
	}
	return nil
}

// Config is the merged set of servers.
type Config struct {
	Servers map[string]*Server
	// Sources lists the files that contributed, lowest precedence first.
	Sources []string
}

// rawFile is the on-disk shape of .mcp.json and the user file.
type rawFile struct {
	MCPServers map[string]*Server `json:"mcpServers"`
	// projects[cwd].mcpServers, present in ~/.claude.json
	Projects map[string]struct {
		MCPServers map[string]*Server `json:"mcpServers"`
	} `json:"projects,omitempty"`
}

// Get returns a server by name.
func (c *Config) Get(name string) (*Server, bool) {
	s, ok := c.Servers[name]
	return s, ok
}

// Names returns the server names sorted for stable output.
func (c *Config) Names() []string {
	names := make([]string, 0, len(c.Servers))
	for n := range c.Servers {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Load resolves config. If override is non-empty it is the only file read
// (used by -c/--config and $MCP_CONFIG_PATH). Otherwise it merges, lowest
// precedence first: ~/.claude.json mcpServers, ~/.claude.json projects[cwd],
// then the nearest project .mcp.json (walking up from startDir). Later sources
// win on name conflicts. strictEnv controls ${VAR} substitution behavior.
func Load(override, startDir string, strictEnv bool) (*Config, error) {
	cfg := &Config{Servers: map[string]*Server{}}

	if override != "" {
		if err := cfg.mergeFile(override, startDir, false); err != nil {
			return nil, err
		}
		if len(cfg.Servers) == 0 {
			return nil, fmt.Errorf("no servers found in %s", override)
		}
		return cfg.finalize(strictEnv)
	}

	home, _ := os.UserHomeDir()
	if home != "" {
		userFile := filepath.Join(home, ".claude.json")
		_ = cfg.mergeFile(userFile, startDir, true) // user file is optional
	}

	if projFile := findProjectConfig(startDir); projFile != "" {
		if err := cfg.mergeFile(projFile, startDir, false); err != nil {
			return nil, err
		}
	}

	if len(cfg.Servers) == 0 {
		return nil, fmt.Errorf("no MCP servers found in .mcp.json or ~/.claude.json (use -c to point at a config file)")
	}
	return cfg.finalize(strictEnv)
}

// mergeFile reads one file and merges its servers. When useProjects is true,
// it also merges projects[startDir].mcpServers (the ~/.claude.json case).
// optional files that don't exist are skipped without error when reading the
// user file; the project file is required by the caller.
func (c *Config) mergeFile(path, startDir string, useProjects bool) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) && useProjects {
			return nil
		}
		return fmt.Errorf("reading %s: %w", path, err)
	}
	var raw rawFile
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("parsing %s: %w", path, err)
	}
	for name, s := range raw.MCPServers {
		s.Name = name
		c.Servers[name] = s
	}
	if useProjects {
		abs, _ := filepath.Abs(startDir)
		if p, ok := raw.Projects[abs]; ok {
			for name, s := range p.MCPServers {
				s.Name = name
				c.Servers[name] = s
			}
		}
	}
	c.Sources = append(c.Sources, path)
	return nil
}

// finalize rewrites legacy mcp-remote bridges to native remote servers,
// validates, and applies ${VAR} substitution.
func (c *Config) finalize(strictEnv bool) (*Config, error) {
	for _, s := range c.Servers {
		normalizeLegacyRemote(s)
		if err := s.Validate(); err != nil {
			return nil, err
		}
		if err := substituteServer(s, strictEnv); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// findProjectConfig walks up from dir looking for .mcp.json.
func findProjectConfig(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	for {
		candidate := filepath.Join(abs, ".mcp.json")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return ""
		}
		abs = parent
	}
}
