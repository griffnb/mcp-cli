// Package proto defines the wire types shared between the CLI client and the
// unified daemon, plus the transport-neutral DTOs returned by a Backend. DTOs
// (not go-sdk types) cross the socket so nothing depends on the SDK's
// interface-typed fields surviving a JSON round-trip.
package proto

import "encoding/json"

// Tool is a transport-neutral view of an MCP tool.
type Tool struct {
	Name        string          `json:"name"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
}

// CallResult is a transport-neutral tool-call result: extracted text for human
// output, the raw result JSON for --json, and the error flag.
type CallResult struct {
	Text    string          `json:"text"`
	Raw     json.RawMessage `json:"raw"`
	IsError bool            `json:"isError"`
}

// Method names for daemon RPC.
const (
	MethodPing         = "ping"
	MethodShutdown     = "shutdown"
	MethodListTools    = "listTools"
	MethodInstructions = "instructions"
	MethodCallTool     = "callTool"
)

// Request is one RPC call to the daemon. Server carries the full server spec so
// the daemon can pool sessions by spec hash without loading its own config.
type Request struct {
	Method string          `json:"method"`
	Server json.RawMessage `json:"server,omitempty"` // marshaled config.Server
	Tool   string          `json:"tool,omitempty"`
	Args   string          `json:"args,omitempty"` // raw JSON arguments for callTool
}

// Response is the daemon's reply. Exactly one of the result fields is set
// depending on the method; Error is set on failure with a Code for exit mapping.
type Response struct {
	Error        string      `json:"error,omitempty"`
	Code         int         `json:"code,omitempty"`
	Tools        []Tool      `json:"tools,omitempty"`
	Instructions string      `json:"instructions,omitempty"`
	Call         *CallResult `json:"call,omitempty"`
}
