package mcpclient

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ListTools returns every tool the server exposes (following pagination),
// filtered by the server's allowedTools/disabledTools globs.
func (s *Session) ListTools(ctx context.Context) ([]*mcp.Tool, error) {
	var out []*mcp.Tool
	cursor := ""
	for {
		res, err := s.ClientSession.ListTools(ctx, &mcp.ListToolsParams{Cursor: cursor})
		if err != nil {
			return nil, err
		}
		for _, t := range res.Tools {
			if s.Server.ToolAllowed(t.Name) {
				out = append(out, t)
			}
		}
		if res.NextCursor == "" {
			break
		}
		cursor = res.NextCursor
	}
	return out, nil
}

// FindTool returns the named tool if it exists and passes the filter.
func (s *Session) FindTool(ctx context.Context, name string) (*mcp.Tool, error) {
	tools, err := s.ListTools(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range tools {
		if t.Name == name {
			return t, nil
		}
	}
	return nil, fmt.Errorf("tool %q not found on server %q", name, s.Server.Name)
}

// CallTool invokes a tool. rawArgs is the JSON arguments object (may be empty).
func (s *Session) CallTool(ctx context.Context, name, rawArgs string) (*mcp.CallToolResult, error) {
	var args any
	if strings.TrimSpace(rawArgs) != "" {
		if err := json.Unmarshal([]byte(rawArgs), &args); err != nil {
			return nil, fmt.Errorf("invalid JSON arguments: %w", err)
		}
	}
	if !s.Server.ToolAllowed(name) {
		return nil, fmt.Errorf("tool %q is filtered out by config on server %q", name, s.Server.Name)
	}
	return s.ClientSession.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
}

// ResultText concatenates the textual content of a tool result, which is the
// common case for agent shell-outs.
func ResultText(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}
