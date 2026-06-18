package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadOverrideAndValidate(t *testing.T) {
	dir := t.TempDir()
	cfg := writeFile(t, dir, "c.json", `{
		"mcpServers": {
			"local":  {"command": "echo", "args": ["hi"]},
			"remote": {"url": "https://example.com/mcp"}
		}
	}`)

	c, err := Load(cfg, dir, false)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := len(c.Servers); got != 2 {
		t.Fatalf("want 2 servers, got %d", got)
	}
	if s, _ := c.Get("remote"); !s.IsRemote() {
		t.Error("remote should be remote")
	}
	if s, _ := c.Get("local"); s.IsRemote() {
		t.Error("local should be stdio")
	}
}

func TestValidateXOR(t *testing.T) {
	dir := t.TempDir()
	cfg := writeFile(t, dir, "c.json", `{"mcpServers": {"bad": {"command": "x", "url": "https://y"}}}`)
	if _, err := Load(cfg, dir, false); err == nil {
		t.Fatal("expected error for command+url both set")
	}
}

func TestEnvSubstitution(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MY_TOKEN", "secret123")
	cfg := writeFile(t, dir, "c.json", `{
		"mcpServers": {"r": {"url": "https://x", "headers": {"Authorization": "Bearer ${MY_TOKEN}"}}}
	}`)
	c, err := Load(cfg, dir, true)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	s, _ := c.Get("r")
	if got := s.Headers["Authorization"]; got != "Bearer secret123" {
		t.Errorf("substitution failed: %q", got)
	}
}

func TestStrictEnvMissing(t *testing.T) {
	dir := t.TempDir()
	cfg := writeFile(t, dir, "c.json", `{"mcpServers": {"r": {"url": "https://x/${NOPE_UNSET_VAR}"}}}`)
	if _, err := Load(cfg, dir, true); err == nil {
		t.Fatal("expected strict-env error for missing var")
	}
}

func TestProjectFindWalksUp(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, ".mcp.json", `{"mcpServers": {"x": {"command": "echo"}}}`)
	sub := filepath.Join(dir, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := findProjectConfig(sub); got == "" {
		t.Fatal("expected to find .mcp.json walking up from subdir")
	}
}

func TestToolFilter(t *testing.T) {
	s := &Server{AllowedTools: []string{"read_*"}, DisabledTools: []string{"read_secret"}}
	cases := map[string]bool{"read_file": true, "read_secret": false, "write_file": false, "READ_DIR": true}
	for tool, want := range cases {
		if got := s.ToolAllowed(tool); got != want {
			t.Errorf("ToolAllowed(%q) = %v, want %v", tool, got, want)
		}
	}
}

func TestAuthModeAlias(t *testing.T) {
	s := &Server{Auth: &Auth{Mode: "cloudflare"}}
	if s.AuthMode() != AuthOAuth {
		t.Errorf("cloudflare alias should map to oauth, got %q", s.AuthMode())
	}
	bare := &Server{}
	if bare.AuthMode() != AuthAuto {
		t.Errorf("no auth block should be auto, got %q", bare.AuthMode())
	}
}
