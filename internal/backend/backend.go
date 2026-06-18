// Package backend abstracts "how a tool call is executed" behind one
// interface, implemented two ways: an in-process session Pool (used directly in
// no-daemon mode and inside the daemon itself) and a daemon RPC Client. Commands
// depend only on Backend, so the daemon is transparent to them.
package backend

import (
	"context"

	"github.com/griffnb/mcp-cli/internal/config"
	"github.com/griffnb/mcp-cli/internal/proto"
)

// Backend executes MCP operations for a given server spec.
type Backend interface {
	ListTools(ctx context.Context, s *config.Server) ([]proto.Tool, error)
	Instructions(ctx context.Context, s *config.Server) (string, error)
	CallTool(ctx context.Context, s *config.Server, tool, args string) (proto.CallResult, error)
	Close() error
}
