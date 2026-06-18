package config

import "testing"

func TestNormalizeLegacyRemote(t *testing.T) {
	cases := []struct {
		name        string
		in          *Server
		wantURL     string
		wantStdio   bool // true => should remain a stdio command (not rewritten)
		wantHeaders map[string]string
	}{
		{
			name:    "npx -y mcp-remote url",
			in:      &Server{Command: "npx", Args: []string{"-y", "mcp-remote", "https://mcp.example.com/mcp"}},
			wantURL: "https://mcp.example.com/mcp",
		},
		{
			name:    "pinned version",
			in:      &Server{Command: "npx", Args: []string{"-y", "mcp-remote@latest", "https://mcp.example.com/mcp"}},
			wantURL: "https://mcp.example.com/mcp",
		},
		{
			name:    "bunx",
			in:      &Server{Command: "bunx", Args: []string{"mcp-remote", "https://mcp.example.com/mcp", "9000"}},
			wantURL: "https://mcp.example.com/mcp",
		},
		{
			name:    "pnpm dlx",
			in:      &Server{Command: "pnpm", Args: []string{"dlx", "mcp-remote", "https://mcp.example.com/mcp"}},
			wantURL: "https://mcp.example.com/mcp",
		},
		{
			name:        "with headers and transport flag",
			in:          &Server{Command: "npx", Args: []string{"-y", "mcp-remote", "https://mcp.example.com/mcp", "--header", "Authorization: Bearer xyz", "--transport", "http-only"}},
			wantURL:     "https://mcp.example.com/mcp",
			wantHeaders: map[string]string{"Authorization": "Bearer xyz"},
		},
		{
			name:      "real stdio server untouched",
			in:        &Server{Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-everything"}},
			wantStdio: true,
		},
		{
			name:      "bridge without url left as stdio",
			in:        &Server{Command: "npx", Args: []string{"-y", "mcp-remote"}},
			wantStdio: true,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := c.in
			normalizeLegacyRemote(s)
			if c.wantStdio {
				if s.IsRemote() {
					t.Errorf("expected stdio to be preserved, got url=%q", s.URL)
				}
				return
			}
			if s.URL != c.wantURL {
				t.Errorf("url = %q, want %q", s.URL, c.wantURL)
			}
			if s.Command != "" {
				t.Errorf("command should be cleared, got %q", s.Command)
			}
			for k, v := range c.wantHeaders {
				if s.Headers[k] != v {
					t.Errorf("header %q = %q, want %q", k, s.Headers[k], v)
				}
			}
		})
	}
}
