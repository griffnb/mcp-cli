package mcpclient

import (
	"context"
	"encoding/json"

	"github.com/griffnb/mcp-cli/internal/proto"
)

// ListToolDTOs lists tools as transport-neutral DTOs.
func (s *Session) ListToolDTOs(ctx context.Context) ([]proto.Tool, error) {
	tools, err := s.ListTools(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]proto.Tool, len(tools))
	for i, t := range tools {
		var schema json.RawMessage
		if t.InputSchema != nil {
			if b, err := json.Marshal(t.InputSchema); err == nil {
				schema = b
			}
		}
		out[i] = proto.Tool{Name: t.Name, Title: t.Title, Description: t.Description, InputSchema: schema}
	}
	return out, nil
}

// CallToolDTO calls a tool and returns a transport-neutral result.
func (s *Session) CallToolDTO(ctx context.Context, tool, rawArgs string) (proto.CallResult, error) {
	res, err := s.CallTool(ctx, tool, rawArgs)
	if err != nil {
		return proto.CallResult{}, err
	}
	raw, _ := json.Marshal(res)
	return proto.CallResult{
		Text:    ResultText(res),
		Raw:     raw,
		IsError: res.IsError,
	}, nil
}

// Instructions returns the server's initialization instructions.
func (s *Session) Instructions() string {
	return s.InitializeResult().Instructions
}
