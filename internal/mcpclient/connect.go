// Package mcpclient is the only package that imports the official go-sdk. It
// builds stdio and Streamable-HTTP transports from config and manages session
// lifecycle, keeping SDK churn contained behind a small surface.
package mcpclient

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"

	"github.com/griffnb/mcp-cli/internal/config"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Version is stamped into the client Implementation; overridden at build time.
var Version = "dev"

// Session wraps a connected MCP client session plus the server it belongs to.
type Session struct {
	*mcp.ClientSession
	Server *config.Server
}

// Connect dials the server described by s and returns an initialized session.
// httpClient, when non-nil, is used for remote transports (this is where the
// auth RoundTripper is injected); a nil client falls back to a default.
func Connect(ctx context.Context, s *config.Server, httpClient *http.Client) (*Session, error) {
	client := mcp.NewClient(&mcp.Implementation{Name: "mcp-cli", Version: Version}, nil)

	transport, err := buildTransport(ctx, s, httpClient)
	if err != nil {
		return nil, err
	}

	cs, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return nil, fmt.Errorf("connecting to %q: %w", s.Name, err)
	}
	return &Session{ClientSession: cs, Server: s}, nil
}

func buildTransport(ctx context.Context, s *config.Server, httpClient *http.Client) (mcp.Transport, error) {
	if s.IsRemote() {
		hc := httpClient
		if hc == nil {
			hc = &http.Client{}
		}
		// Compose static headers on top of whatever transport hc already has.
		if len(s.Headers) > 0 {
			base := hc.Transport
			if base == nil {
				base = http.DefaultTransport
			}
			clone := *hc
			clone.Transport = &headerRoundTripper{base: base, headers: s.Headers}
			hc = &clone
		}
		return &mcp.StreamableClientTransport{Endpoint: s.URL, HTTPClient: hc}, nil
	}

	cmd := exec.CommandContext(ctx, s.Command, s.Args...)
	cmd.Env = os.Environ()
	for k, v := range s.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	// Surface server diagnostics only in debug mode; otherwise stderr noise
	// (banners, logs) would pollute clean output, especially in `list`/`grep`.
	if debugEnabled() {
		cmd.Stderr = os.Stderr
	}
	return &mcp.CommandTransport{Command: cmd}, nil
}

// debugEnabled reports whether MCP_DEBUG is set (truthy).
func debugEnabled() bool {
	v := os.Getenv("MCP_DEBUG")
	return v != "" && v != "0" && v != "false"
}

// headerRoundTripper injects static headers from config on every request.
type headerRoundTripper struct {
	base    http.RoundTripper
	headers map[string]string
}

func (h *headerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	for k, v := range h.headers {
		req.Header.Set(k, v)
	}
	return h.base.RoundTrip(req)
}
